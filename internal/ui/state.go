package ui

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"rememos/internal/cache"
	"rememos/internal/config"
	"rememos/internal/memos"
)

// PageMode identifies which primary page is displayed in the main content pane.
type PageMode string

const (
	PageTimeline    PageMode = "timeline"
	PageAttachments PageMode = "attachments"
	PageSettings    PageMode = "settings"
)

// ViewFilter identifies the active timeline view preset.
type ViewFilter string

const (
	ViewAll         ViewFilter = "all"
	ViewPinned      ViewFilter = "pinned"
	ViewTasks       ViewFilter = "tasks"
	ViewAttachments ViewFilter = "attachments"
	ViewArchived    ViewFilter = "archived"
)

// SettingsTab identifies the active tab inside the Settings page.
type SettingsTab string

const (
	TabAccount    SettingsTab = "account"
	TabAppearance SettingsTab = "appearance"
	TabEditor     SettingsTab = "editor"
	TabShortcuts  SettingsTab = "shortcuts"
)

const (
	maxThumbCache       = 120  // Enough for 100+ thumbnails without LRU eviction thrashing
	thumbMaxSide        = 400  // Compact thumbnail dimension (~400KB RGBA vs 48MB full-res)
	lightboxMaxSide     = 1400 // Crisp display resolution for the single open Lightbox image
	defaultVisiblePage  = 20   // Render 20 timeline cards initially to keep DOM & RAM minimal
	defaultAttPage      = 24   // Paginate Attachments Gallery so we never mount 100 images at once
	maxConcurrentDecode = 2    // Cap concurrent full-image decodes so peak RAM stays flat
	imageRetryCooldown  = 5 * time.Second
)

var uncheckedTaskPattern = regexp.MustCompile(`(?m)^\s*(?:[-*+]|\d+[.)])\s+\[ \]`)

// AppState holds reactive Signals powering both the main window and quick-capture panel.
// Every background goroutine MUST marshal all signal mutations through post() onto the UI thread.
type AppState struct {
	mu    sync.RWMutex
	uiCtx *ui.Context

	// Full local-first dataset for instant (<1ms) filtering, calendar lookup, and offline mode.
	allMemos      []memos.Memo
	archivedMemos []memos.Memo

	// Bounded LRU thumbnail cache (URL -> *ui.Bitmap) with decode concurrency limiter.
	imgMu     sync.Mutex
	imgCache  map[string]*ui.Bitmap
	imgOrder  []string
	imgLoad   map[string]bool
	imgFailed map[string]time.Time
	imgSem    chan struct{}
	ImgVer    *ui.Signal[int]

	Config      *ui.Signal[config.Config]
	DarkMode    *ui.Signal[bool]
	User        *ui.Signal[*memos.User]
	OfflineMode *ui.Signal[bool]

	// Live typography & reading preferences (persist to config.json on change).
	UIFontSize     *ui.Signal[int]
	EditorFontSize *ui.Signal[int]
	NoteFontSize   *ui.Signal[int]
	PreserveBreaks *ui.Signal[bool]

	// Visible filtered timeline memos + pagination.
	Memos        *ui.Signal[[]memos.Memo]
	TotalMatched *ui.Signal[int]
	VisibleLimit *ui.Signal[int]
	Loading      *ui.Signal[bool]
	ErrorMsg     *ui.Signal[string]

	// Global stats (independent of active filters so clicking a tag/date NEVER hides other tags).
	AllTagCounts  *ui.Signal[map[string]int]
	TagTree       *ui.Signal[[]*memos.TagNode]
	AllActivity   *ui.Signal[map[string]int]
	TotalMemos    *ui.Signal[int]
	CollapsedTags *ui.Signal[map[string]bool]

	// Navigation & filters
	PageMode      *ui.Signal[PageMode]
	ActiveView    *ui.Signal[ViewFilter]
	ActiveTag     *ui.Signal[string]
	SelectedDate  *ui.Signal[string] // "YYYY-MM-DD" or ""
	FocusedMemoID *ui.Signal[string] // Non-empty when jumping from Attachments Gallery to a specific memo
	SearchQuery   *ui.Signal[string]
	ShowSearch    *ui.Signal[bool]
	CalYear       *ui.Signal[int]
	CalMonth      *ui.Signal[int] // 1..12
	SettingsTab   *ui.Signal[SettingsTab]

	// Attachments Gallery page state
	Attachments     *ui.Signal[[]memos.Attachment]
	AttVisibleLimit *ui.Signal[int]
	LoadingAtts     *ui.Signal[bool]

	// In-app Image Lightbox state
	LightboxOpen    *ui.Signal[bool]
	LightboxItems   *ui.Signal[[]memos.Attachment]
	LightboxIndex   *ui.Signal[int]
	LightboxBitmap  *ui.Signal[*ui.Bitmap]
	LightboxLoading *ui.Signal[bool]

	// Composer state
	Draft              *ui.Signal[string]
	DraftVisibility    *ui.Signal[memos.Visibility]
	PendingAttachments *ui.Signal[[]memos.Attachment]
	Publishing         *ui.Signal[bool]
	Uploading          *ui.Signal[bool]

	// Inline editor state
	EditingMemoID *ui.Signal[string]
	EditingDraft  *ui.Signal[string]

	// Quick capture panel state
	QuickDraft *ui.Signal[string]

	// Callback invoked when the user changes the global shortcut in Settings.
	OnShortcutChange func(oldKey, newKey string) error
}

// NewAppState initializes all UI signals from the loaded config.
func NewAppState(cfg config.Config, initialDark bool) *AppState {
	cfg.NormalizeDefaults()
	vis := memos.Visibility(cfg.DefaultVis)
	if vis == "" {
		vis = memos.VisibilityPrivate
	}
	now := time.Now()
	initialPage := PageTimeline
	if !cfg.Configured() {
		initialPage = PageSettings
	}
	return &AppState{
		imgCache:           make(map[string]*ui.Bitmap),
		imgLoad:            make(map[string]bool),
		imgFailed:          make(map[string]time.Time),
		imgSem:             make(chan struct{}, maxConcurrentDecode),
		ImgVer:             ui.NewSignal(0),
		Config:             ui.NewSignal(cfg),
		DarkMode:           ui.NewSignal(initialDark),
		User:               ui.NewSignal[*memos.User](nil),
		OfflineMode:        ui.NewSignal(false),
		UIFontSize:         ui.NewSignal(cfg.UIFontSize),
		EditorFontSize:     ui.NewSignal(cfg.EditorFontSize),
		NoteFontSize:       ui.NewSignal(cfg.NoteFontSize),
		PreserveBreaks:     ui.NewSignal(cfg.ShouldPreserveLineBreaks()),
		Memos:              ui.NewSignalFunc[[]memos.Memo](nil, nil),
		TotalMatched:       ui.NewSignal(0),
		VisibleLimit:       ui.NewSignal(defaultVisiblePage),
		Loading:            ui.NewSignal(false),
		ErrorMsg:           ui.NewSignal(""),
		AllTagCounts:       ui.NewSignalFunc[map[string]int](map[string]int{}, nil),
		TagTree:            ui.NewSignalFunc[[]*memos.TagNode](nil, nil),
		AllActivity:        ui.NewSignalFunc[map[string]int](map[string]int{}, nil),
		TotalMemos:         ui.NewSignal(0),
		CollapsedTags:      ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		PageMode:           ui.NewSignal(initialPage),
		ActiveView:         ui.NewSignal(ViewAll),
		ActiveTag:          ui.NewSignal(""),
		SelectedDate:       ui.NewSignal(""),
		FocusedMemoID:      ui.NewSignal(""),
		SearchQuery:        ui.NewSignal(""),
		ShowSearch:         ui.NewSignal(false),
		CalYear:            ui.NewSignal(now.Year()),
		CalMonth:           ui.NewSignal(int(now.Month())),
		SettingsTab:        ui.NewSignal(TabAccount),
		Attachments:        ui.NewSignalFunc[[]memos.Attachment](nil, nil),
		AttVisibleLimit:    ui.NewSignal(defaultAttPage),
		LoadingAtts:        ui.NewSignal(false),
		LightboxOpen:       ui.NewSignal(false),
		LightboxItems:      ui.NewSignalFunc[[]memos.Attachment](nil, nil),
		LightboxIndex:      ui.NewSignal(0),
		LightboxBitmap:     ui.NewSignal[*ui.Bitmap](nil),
		LightboxLoading:    ui.NewSignal(false),
		Draft:              ui.NewSignal(""),
		DraftVisibility:    ui.NewSignal(vis),
		PendingAttachments: ui.NewSignalFunc[[]memos.Attachment](nil, nil),
		Publishing:         ui.NewSignal(false),
		Uploading:          ui.NewSignal(false),
		EditingMemoID:      ui.NewSignal(""),
		EditingDraft:       ui.NewSignal(""),
		QuickDraft:         ui.NewSignal(""),
	}
}

// AttachContext binds the main window's UI context so async tasks marshal all signal updates safely.
func (a *AppState) AttachContext(c *ui.Context) {
	a.mu.Lock()
	a.uiCtx = c
	a.mu.Unlock()
}

func (a *AppState) post(fn func()) {
	a.mu.RLock()
	c := a.uiCtx
	a.mu.RUnlock()
	if c != nil {
		c.Post(fn)
		return
	}
	fn()
}

func (a *AppState) runAsync(label string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("rememos async panic (%s): %v", label, r)
				a.post(func() {
					a.Loading.Set(false)
					a.LoadingAtts.Set(false)
					a.Publishing.Set(false)
					a.Uploading.Set(false)
					a.LightboxLoading.Set(false)
					a.showError(fmt.Sprintf("%s时发生内部错误: %v", label, r))
				})
			}
		}()
		fn()
	}()
}

// Toast displays a native floating toast notification on the main window.
func (a *AppState) Toast(msg string) {
	a.mu.RLock()
	c := a.uiCtx
	a.mu.RUnlock()
	if c != nil && msg != "" {
		c.Toast(msg)
	}
}

func (a *AppState) showError(msg string) {
	a.ErrorMsg.Set(msg)
	a.mu.RLock()
	c := a.uiCtx
	a.mu.RUnlock()
	if c != nil && msg != "" {
		c.AddToast(ui.Toast{
			Title:       "操作失败",
			Description: msg,
			Type:        "error",
			Timeout:     5 * time.Second,
		})
	}
}

// SetMemos replaces the local normal-memo dataset and immediately applies active filters.
// It preserves global TagTree when already populated so clicking tags never hides siblings.
func (a *AppState) SetMemos(items []memos.Memo) {
	cp := make([]memos.Memo, len(items))
	copy(cp, items)

	a.mu.Lock()
	a.allMemos = cp
	a.mu.Unlock()

	if len(a.AllTagCounts.Peek()) == 0 {
		if tagMap := memos.AggregateTagMap(cp); len(tagMap) > 0 {
			a.SetGlobalTags(tagMap)
		}
	}
	a.mergeActivityFromMemos(cp)
	a.ApplyLocalFilter()
}

// SetArchivedMemos replaces the cached archived memo dataset.
func (a *AppState) SetArchivedMemos(items []memos.Memo) {
	cp := make([]memos.Memo, len(items))
	copy(cp, items)
	a.mu.Lock()
	a.archivedMemos = cp
	a.mu.Unlock()
	if a.ActiveView.Peek() == ViewArchived {
		a.ApplyLocalFilter()
	}
}

func (a *AppState) mergeActivityFromMemos(items []memos.Memo) {
	act := memos.DailyActivity(items)
	if len(act) == 0 {
		return
	}
	cur := a.AllActivity.Peek()
	merged := make(map[string]int, len(cur)+len(act))
	for k, v := range cur {
		merged[k] = v
	}
	for k, v := range act {
		if v > merged[k] {
			merged[k] = v
		}
	}
	a.AllActivity.Set(merged)
}

// SetGlobalTags updates the global tag map and rebuilds the multi-level hierarchical TagTree.
func (a *AppState) SetGlobalTags(counts map[string]int) {
	cp := make(map[string]int, len(counts))
	for k, v := range counts {
		cp[k] = v
	}
	a.AllTagCounts.Set(cp)
	a.TagTree.Set(memos.BuildTagTree(cp))
}

// ApplyLocalFilter filters the locally cached memos synchronously in <1ms (zero network round-trip).
func (a *AppState) ApplyLocalFilter() {
	view := a.ActiveView.Peek()
	tag := a.ActiveTag.Peek()
	date := a.SelectedDate.Peek()
	focused := a.FocusedMemoID.Peek()
	query := strings.ToLower(strings.TrimSpace(a.SearchQuery.Peek()))
	limit := a.VisibleLimit.Peek()
	if limit <= 0 {
		limit = defaultVisiblePage
	}

	a.mu.RLock()
	var source []memos.Memo
	if focused != "" {
		source = make([]memos.Memo, 0, len(a.allMemos)+len(a.archivedMemos))
		source = append(source, a.allMemos...)
		source = append(source, a.archivedMemos...)
	} else if view == ViewArchived {
		source = a.archivedMemos
	} else {
		source = a.allMemos
	}
	a.mu.RUnlock()

	filtered := make([]memos.Memo, 0, len(source))
	for _, m := range source {
		if focused != "" {
			if m.Name == focused {
				filtered = append(filtered, m)
			}
			continue
		}
		switch view {
		case ViewPinned:
			if !m.Pinned {
				continue
			}
		case ViewTasks:
			if !uncheckedTaskPattern.MatchString(m.Content) {
				continue
			}
		case ViewAttachments:
			if len(m.Attachments) == 0 {
				continue
			}
		}
		if tag != "" && !memoMatchesTag(m, tag) {
			continue
		}
		if date != "" && m.Timestamp().Local().Format("2006-01-02") != date {
			continue
		}
		if query != "" {
			if !strings.Contains(strings.ToLower(m.Content), query) {
				matchedTag := false
				for _, t := range memos.ExtractTags(m) {
					if strings.Contains(strings.ToLower(t), query) {
						matchedTag = true
						break
					}
				}
				if !matchedTag {
					continue
				}
			}
		}
		filtered = append(filtered, m)
	}

	a.TotalMatched.Set(len(filtered))
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	a.Memos.Set(filtered)
}

// memoMatchesTag matches exact tag or any nested child tag (e.g. clicking "个人" matches "个人/文章").
func memoMatchesTag(m memos.Memo, target string) bool {
	prefix := target + "/"
	for _, t := range memos.ExtractTags(m) {
		if t == target || strings.HasPrefix(t, prefix) {
			return true
		}
	}
	return false
}

// ShowMoreLocal expands the number of rendered cards from the local filtered cache.
func (a *AppState) ShowMoreLocal() {
	a.VisibleLimit.Set(a.VisibleLimit.Peek() + defaultVisiblePage)
	a.ApplyLocalFilter()
}

// MemoForAttachment resolves the parent memo owning an attachment (via att.Memo or local scan).
func (a *AppState) MemoForAttachment(att memos.Attachment) *memos.Memo {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if att.Memo != "" {
		for i := range a.allMemos {
			if a.allMemos[i].Name == att.Memo {
				m := a.allMemos[i]
				return &m
			}
		}
		for i := range a.archivedMemos {
			if a.archivedMemos[i].Name == att.Memo {
				m := a.archivedMemos[i]
				return &m
			}
		}
	}
	for i := range a.allMemos {
		for _, ma := range a.allMemos[i].Attachments {
			if ma.Name == att.Name {
				m := a.allMemos[i]
				return &m
			}
		}
	}
	for i := range a.archivedMemos {
		for _, ma := range a.archivedMemos[i].Attachments {
			if ma.Name == att.Name {
				m := a.archivedMemos[i]
				return &m
			}
		}
	}
	return nil
}

// OpenMemoByID jumps directly to a specific memo in the timeline (e.g. from Attachments Gallery).
func (a *AppState) OpenMemoByID(memoName string) {
	if memoName == "" {
		return
	}
	a.FocusedMemoID.Set(memoName)
	a.PageMode.Set(PageTimeline)
	a.VisibleLimit.Set(defaultVisiblePage)
	a.ApplyLocalFilter()
}

func (a *AppState) clientFrom(cfg config.Config) *memos.Client {
	return memos.NewClient(cfg.ServerURL, cfg.AccessToken)
}

// CopyText copies text to the system clipboard and shows a toast.
func (a *AppState) CopyText(text, toastMsg string) {
	a.mu.RLock()
	c := a.uiCtx
	a.mu.RUnlock()
	if c != nil {
		c.WriteClipboard(text)
	} else {
		mygo.Clipboard.WriteText(text)
	}
	if toastMsg != "" {
		a.Toast(toastMsg)
	}
}

// ToggleTheme switches between light and dark mode live and persists the choice.
func (a *AppState) ToggleTheme() {
	if a.DarkMode.Peek() {
		a.UpdateThemeMode(config.ThemeLight)
	} else {
		a.UpdateThemeMode(config.ThemeDark)
	}
}

// UpdateThemeMode applies and persists the chosen theme mode (system/light/dark).
func (a *AppState) UpdateThemeMode(mode config.ThemeMode) {
	cfg := a.Config.Peek()
	cfg.Theme = mode
	ApplyThemeSource(mode)
	switch mode {
	case config.ThemeDark:
		a.DarkMode.Set(true)
	case config.ThemeLight:
		a.DarkMode.Set(false)
	}
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// UpdateTypography updates UI, editor, and note font sizes + line break preference live and saves to config.
func (a *AppState) UpdateTypography(uiSize, editorSize, noteSize int, preserveBreaks bool) {
	cfg := a.Config.Peek()
	cfg.UIFontSize = uiSize
	cfg.EditorFontSize = editorSize
	cfg.NoteFontSize = noteSize
	pb := preserveBreaks
	cfg.PreserveLineBreaks = &pb
	cfg.NormalizeDefaults()

	a.UIFontSize.Set(cfg.UIFontSize)
	a.EditorFontSize.Set(cfg.EditorFontSize)
	a.NoteFontSize.Set(cfg.NoteFontSize)
	a.PreserveBreaks.Set(cfg.ShouldPreserveLineBreaks())
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// UpdateEditorPrefs persists default visibility and page size changes.
func (a *AppState) UpdateEditorPrefs(vis memos.Visibility, pageSize int) {
	cfg := a.Config.Peek()
	cfg.DefaultVis = string(vis)
	cfg.PageSize = pageSize
	cfg.NormalizeDefaults()
	a.Config.Set(cfg)
	a.DraftVisibility.Set(memos.Visibility(cfg.DefaultVis))
	_ = config.Save(cfg)
}

// UpdateShortcut updates the global shortcut live and persists it.
func (a *AppState) UpdateShortcut(newKey string) error {
	newKey = strings.TrimSpace(newKey)
	if newKey == "" {
		return fmt.Errorf("快捷键不能为空")
	}
	cfg := a.Config.Peek()
	prev := cfg.GlobalShortcut
	if a.OnShortcutChange != nil && prev != newKey {
		if err := a.OnShortcutChange(prev, newKey); err != nil {
			return err
		}
	}
	cfg.GlobalShortcut = newKey
	a.Config.Set(cfg)
	return config.Save(cfg)
}

// SelectView activates a sidebar view filter instantaneously from local cache.
func (a *AppState) SelectView(v ViewFilter) {
	a.PageMode.Set(PageTimeline)
	a.FocusedMemoID.Set("")
	a.ActiveView.Set(v)
	a.ActiveTag.Set("")
	a.SelectedDate.Set("")
	a.VisibleLimit.Set(defaultVisiblePage)
	a.ApplyLocalFilter()
}

// SelectTag toggles filtering by a tag path instantaneously from local cache.
func (a *AppState) SelectTag(fullPath string) {
	a.PageMode.Set(PageTimeline)
	a.FocusedMemoID.Set("")
	if a.ActiveTag.Peek() == fullPath {
		a.ActiveTag.Set("")
	} else {
		a.ActiveView.Set(ViewAll)
		a.ActiveTag.Set(fullPath)
	}
	a.VisibleLimit.Set(defaultVisiblePage)
	a.ApplyLocalFilter()
}

// ToggleTagExpanded collapses or expands a parent tag node in the sidebar tree.
func (a *AppState) ToggleTagExpanded(fullPath string) {
	cur := a.CollapsedTags.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if next[fullPath] {
		delete(next, fullPath)
	} else {
		next[fullPath] = true
	}
	a.CollapsedTags.Set(next)
}

// SelectDate toggles filtering by a calendar date ("YYYY-MM-DD") instantaneously from local cache.
func (a *AppState) SelectDate(dateStr string) {
	a.PageMode.Set(PageTimeline)
	a.FocusedMemoID.Set("")
	if a.SelectedDate.Peek() == dateStr {
		a.SelectedDate.Set("")
	} else {
		a.ActiveView.Set(ViewAll)
		a.SelectedDate.Set(dateStr)
	}
	a.VisibleLimit.Set(defaultVisiblePage)
	a.ApplyLocalFilter()
}

// ShiftMonth navigates the sidebar calendar backward or forward by delta months.
func (a *AppState) ShiftMonth(delta int) {
	y := a.CalYear.Peek()
	m := a.CalMonth.Peek() + delta
	for m < 1 {
		m += 12
		y--
	}
	for m > 12 {
		m -= 12
		y++
	}
	a.CalYear.Set(y)
	a.CalMonth.Set(m)
}

// JumpToToday resets the sidebar calendar to the current month.
func (a *AppState) JumpToToday() {
	now := time.Now()
	a.CalYear.Set(now.Year())
	a.CalMonth.Set(int(now.Month()))
}

// ClearFilters resets tag, date, search, focused memo, and view filters instantaneously.
func (a *AppState) ClearFilters() {
	a.PageMode.Set(PageTimeline)
	a.FocusedMemoID.Set("")
	a.ActiveView.Set(ViewAll)
	a.ActiveTag.Set("")
	a.SelectedDate.Set("")
	a.SearchQuery.Set("")
	a.VisibleLimit.Set(defaultVisiblePage)
	a.ApplyLocalFilter()
}

// OpenAttachments switches to the Attachments Gallery page (instant from cache + background refresh).
func (a *AppState) OpenAttachments() {
	a.AttVisibleLimit.Set(defaultAttPage)
	a.PageMode.Set(PageAttachments)
	if len(a.Attachments.Peek()) == 0 {
		a.LoadAttachments()
	}
}

// ShowMoreAttachments expands the number of rendered cards in the Attachments Gallery.
func (a *AppState) ShowMoreAttachments() {
	a.AttVisibleLimit.Set(a.AttVisibleLimit.Peek() + defaultAttPage)
}

// OpenSettings switches to the Settings page at the requested tab.
func (a *AppState) OpenSettings(tab SettingsTab) {
	if tab != "" {
		a.SettingsTab.Set(tab)
	}
	a.PageMode.Set(PageSettings)
}

// OpenLightbox opens the in-app full-screen image viewer for items[index].
func (a *AppState) OpenLightbox(items []memos.Attachment, index int) {
	if len(items) == 0 {
		return
	}
	if index < 0 || index >= len(items) {
		index = 0
	}
	cp := make([]memos.Attachment, len(items))
	copy(cp, items)
	a.LightboxItems.Set(cp)
	a.LightboxIndex.Set(index)
	a.LightboxOpen.Set(true)
	a.loadLightboxBitmap(cp[index])
}

// StepLightbox moves to the previous (-1) or next (+1) image inside the Lightbox.
func (a *AppState) StepLightbox(delta int) {
	items := a.LightboxItems.Peek()
	if len(items) <= 1 {
		return
	}
	idx := (a.LightboxIndex.Peek() + delta + len(items)) % len(items)
	a.LightboxIndex.Set(idx)
	a.loadLightboxBitmap(items[idx])
}

// CloseLightbox closes the image viewer and releases the high-res Lightbox bitmap from RAM.
func (a *AppState) CloseLightbox() {
	a.LightboxOpen.Set(false)
	a.LightboxBitmap.Set(nil)
	a.LightboxLoading.Set(false)
}

func (a *AppState) loadLightboxBitmap(att memos.Attachment) {
	client := a.clientFrom(a.Config.Peek())
	attURL := client.AttachmentURL(att)
	if attURL == "" {
		return
	}
	a.LightboxBitmap.Set(nil)
	a.LightboxLoading.Set(true)

	a.runAsync("加载大图", func() {
		a.imgSem <- struct{}{}
		defer func() { <-a.imgSem }()

		data, ok := cache.ReadImage(attURL)
		if !ok {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			var err error
			data, err = client.DownloadBytes(ctx, attURL)
			if err != nil {
				a.post(func() { a.LightboxLoading.Set(false) })
				return
			}
			cache.WriteImage(attURL, data)
		}
		bmp, err := ui.DecodeBitmapScaled(data, lightboxMaxSide)

		// Populate the thumbnail cache from the same bytes so any previously failed
		// placeholder tile on the timeline or gallery updates immediately when closing Lightbox.
		thumbUpdated := false
		if err == nil {
			a.imgMu.Lock()
			hasThumb := a.imgCache[attURL] != nil
			a.imgMu.Unlock()
			if !hasThumb {
				if thumbBmp, tErr := ui.DecodeBitmapScaled(data, thumbMaxSide); tErr == nil && thumbBmp != nil {
					a.putThumbCache(attURL, thumbBmp)
					thumbUpdated = true
				}
			}
		}

		a.post(func() {
			a.LightboxLoading.Set(false)
			if err == nil && a.LightboxOpen.Peek() {
				a.LightboxBitmap.Set(bmp)
			}
			if thumbUpdated {
				a.ImgVer.Set(a.ImgVer.Peek() + 1)
			}
		})
	})
}

// TestConnection tests serverURL + token against /api/auth/me and invokes onResult on the UI thread.
func (a *AppState) TestConnection(rawURL, token string, onResult func(ok bool, msg string)) {
	norm, err := config.NormalizeServerURL(rawURL)
	if err != nil {
		onResult(false, err.Error())
		return
	}
	if norm == "" {
		onResult(false, "请填写 Memos 服务器地址")
		return
	}
	token = strings.TrimSpace(token)
	if token == "" {
		onResult(false, "请填写访问令牌 (PAT)")
		return
	}
	a.runAsync("测试连接", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		u, err := memos.NewClient(norm, token).GetCurrentUser(ctx)
		a.post(func() {
			if err != nil {
				onResult(false, "连接失败: "+err.Error())
				return
			}
			who := u.DisplayName
			if who == "" {
				who = "@" + u.Username
			}
			if who == "@" || who == "" {
				who = norm
			}
			onResult(true, fmt.Sprintf("连接成功 · %s", who))
		})
	})
}

// SaveConnection validates and persists server URL + access token, then reloads stats and timeline.
func (a *AppState) SaveConnection(rawURL, token string) error {
	norm, err := config.NormalizeServerURL(rawURL)
	if err != nil {
		return err
	}
	if norm == "" {
		return fmt.Errorf("请填写 Memos 服务器地址，例如 https://memos.example.com")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("请填写访问令牌 (PAT)")
	}
	cfg := a.Config.Peek()
	cfg.ServerURL = norm
	cfg.AccessToken = token
	cfg.NormalizeDefaults()
	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	a.Config.Set(cfg)
	a.ErrorMsg.Set("")
	a.PageMode.Set(PageTimeline)
	a.Toast("连接已保存，正在同步笔记...")
	a.VerifyAndRefresh()
	return nil
}

// HydrateFromCache loads the local disk snapshot synchronously/immediately so the app opens fast and works offline.
func (a *AppState) HydrateFromCache() bool {
	cfg := a.Config.Peek()
	if cfg.ServerURL == "" {
		return false
	}
	snap, err := cache.LoadSnapshot(cfg.ServerURL)
	if err != nil || snap == nil {
		return false
	}
	a.mu.Lock()
	a.allMemos = snap.Memos
	a.archivedMemos = snap.ArchivedMemos
	a.mu.Unlock()

	if snap.User != nil {
		a.User.Set(snap.User)
	}
	if len(snap.TagCounts) > 0 {
		a.SetGlobalTags(snap.TagCounts)
	} else if len(snap.Memos) > 0 {
		a.SetGlobalTags(memos.AggregateTagMap(snap.Memos))
	}
	if len(snap.Activity) > 0 {
		a.AllActivity.Set(snap.Activity)
	} else if len(snap.Memos) > 0 {
		a.AllActivity.Set(memos.DailyActivity(snap.Memos))
	}
	if snap.TotalMemos > 0 {
		a.TotalMemos.Set(snap.TotalMemos)
	} else {
		a.TotalMemos.Set(len(snap.Memos))
	}
	if len(snap.Attachments) > 0 {
		a.Attachments.Set(snap.Attachments)
	}
	a.ApplyLocalFilter()
	return len(snap.Memos) > 0
}

func (a *AppState) persistSnapshotAsync() {
	cfg := a.Config.Peek()
	if cfg.ServerURL == "" {
		return
	}
	a.mu.RLock()
	normalCopy := append([]memos.Memo(nil), a.allMemos...)
	archCopy := append([]memos.Memo(nil), a.archivedMemos...)
	a.mu.RUnlock()

	snap := &cache.Snapshot{
		ServerURL:     cfg.ServerURL,
		UpdatedAt:     time.Now(),
		User:          a.User.Peek(),
		Memos:         normalCopy,
		ArchivedMemos: archCopy,
		TagCounts:     a.AllTagCounts.Peek(),
		Activity:      a.AllActivity.Peek(),
		TotalMemos:    a.TotalMemos.Peek(),
		Attachments:   a.Attachments.Peek(),
	}
	go func() {
		_ = cache.SaveSnapshot(snap)
	}()
}

// VerifyAndRefresh hydrates immediately from local disk cache, then syncs all memos, stats,
// archived memos, and attachments from the server in the background (falling back cleanly to offline mode).
func (a *AppState) VerifyAndRefresh() {
	cfg := a.Config.Peek()
	if !cfg.Configured() {
		a.PageMode.Set(PageSettings)
		return
	}
	// Reset any failed image cooldowns so manual refresh retries failed thumbnails immediately.
	a.imgMu.Lock()
	clear(a.imgFailed)
	a.imgMu.Unlock()
	a.ImgVer.Set(a.ImgVer.Peek() + 1)

	hadCache := a.HydrateFromCache()
	if !hadCache {
		a.Loading.Set(true)
	}
	a.ErrorMsg.Set("")
	client := a.clientFrom(cfg)

	a.runAsync("全量同步笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()

		// 1. Fetch current user
		user, userErr := client.GetCurrentUser(ctx)

		// 2. Fetch up to 400 normal memos (paginated in batches of 100) for full local-first filtering & calendar
		var allNormal []memos.Memo
		pageToken := ""
		var listErr error
		for page := 0; page < 4; page++ {
			res, err := client.ListMemos(ctx, memos.ListMemosOptions{
				PageSize:  100,
				PageToken: pageToken,
				State:     memos.StateNormal,
			})
			if err != nil {
				listErr = err
				break
			}
			allNormal = append(allNormal, res.Memos...)
			if res.NextPageToken == "" {
				break
			}
			pageToken = res.NextPageToken
		}

		if listErr != nil {
			a.post(func() {
				a.Loading.Set(false)
				if hadCache {
					a.OfflineMode.Set(true)
					a.Toast("当前处于离线模式，已加载本地缓存")
				} else {
					a.showError("同步失败: " + listErr.Error())
				}
			})
			return
		}

		// 3. Fetch stats (tag counts + full activity timestamps), archived memos, and attachments
		var stats *memos.UserStats
		if userErr == nil && user != nil && user.Name != "" {
			stats, _ = client.GetUserStats(ctx, user.Name)
		}
		archRes, _ := client.ListMemos(ctx, memos.ListMemosOptions{
			PageSize: 100,
			State:    memos.StateArchived,
		})
		attRes, _ := client.ListAttachments(ctx, 100)

		tagCounts := memos.AggregateTagMap(allNormal)
		if stats != nil && len(stats.TagCount) > 0 {
			tagCounts = stats.TagCount
		}
		activity := memos.DailyActivity(allNormal)
		if stats != nil && len(stats.MemoDisplayTimestamps) > 0 {
			for k, v := range memos.DailyActivityFromTimestamps(stats.MemoDisplayTimestamps) {
				if v > activity[k] {
					activity[k] = v
				}
			}
		}
		totalCount := len(allNormal)
		if stats != nil && stats.TotalMemoCount > totalCount {
			totalCount = stats.TotalMemoCount
		}

		a.post(func() {
			a.Loading.Set(false)
			a.OfflineMode.Set(false)
			if user != nil {
				a.User.Set(user)
			}
			a.mu.Lock()
			a.allMemos = allNormal
			if archRes != nil {
				a.archivedMemos = archRes.Memos
			}
			a.mu.Unlock()

			a.SetGlobalTags(tagCounts)
			a.AllActivity.Set(activity)
			a.TotalMemos.Set(totalCount)
			if attRes != nil {
				a.Attachments.Set(attRes.Attachments)
			}
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
		})
	})
}

// LoadStats triggers a lightweight refresh of stats/tags from server.
func (a *AppState) LoadStats() {
	a.VerifyAndRefresh()
}

// LoadAttachments fetches attachments from /api/attachments for the Attachments Gallery page.
func (a *AppState) LoadAttachments() {
	cfg := a.Config.Peek()
	if !cfg.Configured() {
		return
	}
	a.LoadingAtts.Set(true)
	client := a.clientFrom(cfg)
	a.runAsync("加载附件库", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := client.ListAttachments(ctx, 100)
		a.post(func() {
			a.LoadingAtts.Set(false)
			if err != nil {
				if len(a.Attachments.Peek()) > 0 {
					a.OfflineMode.Set(true)
				} else {
					a.showError("加载附件失败: " + err.Error())
				}
				return
			}
			a.Attachments.Set(res.Attachments)
			a.persistSnapshotAsync()
		})
	})
}

// Publish creates a new memo from the main composer or quick-capture panel.
func (a *AppState) Publish(content string, fromQuick bool) {
	content = strings.TrimSpace(content)
	pending := a.PendingAttachments.Peek()
	if content == "" && (fromQuick || len(pending) == 0) {
		return
	}
	if a.Publishing.Peek() {
		return
	}
	a.Publishing.Set(true)
	a.ErrorMsg.Set("")

	req := memos.CreateMemoRequest{
		Content:    content,
		Visibility: a.DraftVisibility.Peek(),
	}
	if !fromQuick && len(pending) > 0 {
		req.Attachments = append([]memos.Attachment{}, pending...)
	}
	client := a.clientFrom(a.Config.Peek())

	a.runAsync("发布笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		created, err := client.CreateMemo(ctx, req)
		a.post(func() {
			a.Publishing.Set(false)
			if err != nil {
				a.showError("发布失败: " + err.Error())
				return
			}
			if fromQuick {
				a.QuickDraft.Set("")
			} else {
				a.Draft.Set("")
				a.PendingAttachments.Set(nil)
			}
			a.mu.Lock()
			a.allMemos = append([]memos.Memo{*created}, a.allMemos...)
			allCopy := append([]memos.Memo(nil), a.allMemos...)
			a.mu.Unlock()

			a.SetGlobalTags(memos.AggregateTagMap(allCopy))
			a.mergeActivityFromMemos(allCopy)
			a.TotalMemos.Set(len(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			a.Toast("笔记已保存")
		})
	})
}

// UploadAttachment uploads a local image/file and attaches it to the pending composer list.
func (a *AppState) UploadAttachment(filePath string) {
	if strings.TrimSpace(filePath) == "" {
		return
	}
	a.Uploading.Set(true)
	a.ErrorMsg.Set("")
	client := a.clientFrom(a.Config.Peek())

	a.runAsync("上传附件", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		att, err := client.UploadAttachmentFile(ctx, filePath)
		a.post(func() {
			a.Uploading.Set(false)
			if err != nil {
				a.showError("上传附件失败: " + err.Error())
				return
			}
			list := append(append([]memos.Attachment{}, a.PendingAttachments.Peek()...), *att)
			a.PendingAttachments.Set(list)
			a.Toast(fmt.Sprintf("已添加附件: %s", att.Filename))
		})
	})
}

// RemovePendingAttachment removes an uploaded attachment from the current draft before publishing.
func (a *AppState) RemovePendingAttachment(name string) {
	list := a.PendingAttachments.Peek()
	out := make([]memos.Attachment, 0, len(list))
	for _, att := range list {
		if att.Name != name {
			out = append(out, att)
		}
	}
	a.PendingAttachments.Set(out)
}

// TogglePin pins or unpins a memo.
func (a *AppState) TogglePin(m memos.Memo) {
	next := !m.Pinned
	client := a.clientFrom(a.Config.Peek())
	a.runAsync("置顶操作", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Pinned: &next})
		a.post(func() {
			if err != nil {
				a.showError("置顶操作失败: " + err.Error())
				return
			}
			a.replaceMemo(*updated)
			if next {
				a.Toast("已置顶")
			} else {
				a.Toast("已取消置顶")
			}
		})
	})
}

// ToggleTask toggles a Markdown task checkbox on line `line` and persists via PATCH.
func (a *AppState) ToggleTask(m memos.Memo, line int, checked bool) {
	updatedContent := memos.ToggleTaskLine(m.Content, line, checked)
	if updatedContent == m.Content {
		return
	}
	optimistic := m
	optimistic.Content = updatedContent
	a.replaceMemo(optimistic)

	client := a.clientFrom(a.Config.Peek())
	a.runAsync("更新待办状态", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Content: &updatedContent})
		a.post(func() {
			if err != nil {
				a.replaceMemo(m)
				a.showError("更新待办失败: " + err.Error())
				return
			}
			a.replaceMemo(*updated)
		})
	})
}

// SaveEdit commits edited markdown content for a memo.
func (a *AppState) SaveEdit(m memos.Memo) {
	content := strings.TrimSpace(a.EditingDraft.Peek())
	if content == "" {
		return
	}
	client := a.clientFrom(a.Config.Peek())
	a.runAsync("更新笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Content: &content})
		a.post(func() {
			if err != nil {
				a.showError("更新失败: " + err.Error())
				return
			}
			a.EditingMemoID.Set("")
			a.replaceMemo(*updated)
			a.Toast("已保存修改")
		})
	})
}

// ToggleArchive archives or restores a memo.
func (a *AppState) ToggleArchive(m memos.Memo) {
	next := memos.StateArchived
	if m.State == memos.StateArchived {
		next = memos.StateNormal
	}
	client := a.clientFrom(a.Config.Peek())
	a.runAsync("归档操作", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{State: &next})
		a.post(func() {
			if err != nil {
				a.showError("归档操作失败: " + err.Error())
				return
			}
			a.mu.Lock()
			if next == memos.StateArchived {
				a.allMemos = removeMemoByName(a.allMemos, m.Name)
				a.archivedMemos = append([]memos.Memo{*updated}, removeMemoByName(a.archivedMemos, m.Name)...)
			} else {
				a.archivedMemos = removeMemoByName(a.archivedMemos, m.Name)
				a.allMemos = append([]memos.Memo{*updated}, removeMemoByName(a.allMemos, m.Name)...)
			}
			allCopy := append([]memos.Memo(nil), a.allMemos...)
			a.mu.Unlock()

			a.SetGlobalTags(memos.AggregateTagMap(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			if next == memos.StateArchived {
				a.Toast("已归档")
			} else {
				a.Toast("已恢复到全部笔记")
			}
		})
	})
}

// Delete removes a memo permanently.
func (a *AppState) Delete(m memos.Memo) {
	client := a.clientFrom(a.Config.Peek())
	a.runAsync("删除笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := client.DeleteMemo(ctx, m.Name)
		a.post(func() {
			if err != nil {
				a.showError("删除失败: " + err.Error())
				return
			}
			a.mu.Lock()
			a.allMemos = removeMemoByName(a.allMemos, m.Name)
			a.archivedMemos = removeMemoByName(a.archivedMemos, m.Name)
			allCopy := append([]memos.Memo(nil), a.allMemos...)
			a.mu.Unlock()

			a.SetGlobalTags(memos.AggregateTagMap(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			a.Toast("已删除笔记")
		})
	})
}

func removeMemoByName(items []memos.Memo, name string) []memos.Memo {
	out := make([]memos.Memo, 0, len(items))
	for _, it := range items {
		if it.Name != name {
			out = append(out, it)
		}
	}
	return out
}

func (a *AppState) putThumbCache(rawURL string, bmp *ui.Bitmap) {
	if bmp == nil {
		return
	}
	a.imgMu.Lock()
	defer a.imgMu.Unlock()
	delete(a.imgFailed, rawURL)
	delete(a.imgLoad, rawURL)
	if _, exists := a.imgCache[rawURL]; !exists {
		a.imgOrder = append(a.imgOrder, rawURL)
	}
	a.imgCache[rawURL] = bmp
	// Evict oldest thumbnails past LRU limit to bound RAM strictly.
	for len(a.imgOrder) > maxThumbCache {
		evict := a.imgOrder[0]
		a.imgOrder = a.imgOrder[1:]
		delete(a.imgCache, evict)
		delete(a.imgLoad, evict)
	}
}

func (a *AppState) markImageFailed(rawURL string) {
	a.imgMu.Lock()
	delete(a.imgLoad, rawURL)
	a.imgFailed[rawURL] = time.Now()
	a.imgMu.Unlock()
}

// AttachmentBitmap returns a downscaled (<=400px) cached thumbnail bitmap from RAM/disk,
// kicking off a bounded-concurrency background download only on cache miss.
func (a *AppState) AttachmentBitmap(rawURL string) *ui.Bitmap {
	if rawURL == "" {
		return nil
	}
	a.imgMu.Lock()
	if bmp, ok := a.imgCache[rawURL]; ok && bmp != nil {
		a.imgMu.Unlock()
		return bmp
	}
	if a.imgLoad[rawURL] {
		a.imgMu.Unlock()
		return nil
	}
	if failedAt, failed := a.imgFailed[rawURL]; failed && time.Since(failedAt) < imageRetryCooldown {
		a.imgMu.Unlock()
		return nil
	}
	a.imgLoad[rawURL] = true
	a.imgMu.Unlock()

	client := a.clientFrom(a.Config.Peek())
	a.runAsync("加载缩略图", func() {
		a.imgSem <- struct{}{}
		defer func() { <-a.imgSem }()

		data, fromDisk := cache.ReadImage(rawURL)
		if !fromDisk {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			var err error
			data, err = client.DownloadBytes(ctx, rawURL)
			if err != nil {
				a.markImageFailed(rawURL)
				return
			}
			cache.WriteImage(rawURL, data)
		}
		// DecodeBitmapScaled downscales immediately to <=400px and drops raw bytes.
		decoded, err := ui.DecodeBitmapScaled(data, thumbMaxSide)
		if err != nil {
			a.markImageFailed(rawURL)
			return
		}
		a.putThumbCache(rawURL, decoded)
		a.post(func() {
			a.ImgVer.Set(a.ImgVer.Peek() + 1)
		})
	})
	return nil
}

// LoadMarkdownImage implements markdown.Options.LoadImage using bounded concurrency + disk cache.
func (a *AppState) LoadMarkdownImage(rawURL string) (ui.ImageSource, error) {
	a.imgMu.Lock()
	if bmp, ok := a.imgCache[rawURL]; ok && bmp != nil {
		a.imgMu.Unlock()
		return bmp, nil
	}
	a.imgMu.Unlock()

	a.imgSem <- struct{}{}
	defer func() { <-a.imgSem }()

	data, fromDisk := cache.ReadImage(rawURL)
	if !fromDisk {
		client := a.clientFrom(a.Config.Peek())
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var err error
		data, err = client.DownloadBytes(ctx, rawURL)
		if err != nil {
			return nil, err
		}
		cache.WriteImage(rawURL, data)
	}
	bmp, err := ui.DecodeBitmapScaled(data, 800)
	if err != nil {
		return nil, err
	}
	a.putThumbCache(rawURL, bmp)
	return bmp, nil
}

func (a *AppState) replaceMemo(updated memos.Memo) {
	a.mu.Lock()
	for i := range a.allMemos {
		if a.allMemos[i].Name == updated.Name {
			a.allMemos[i] = updated
		}
	}
	for i := range a.archivedMemos {
		if a.archivedMemos[i].Name == updated.Name {
			a.archivedMemos[i] = updated
		}
	}
	allCopy := append([]memos.Memo(nil), a.allMemos...)
	a.mu.Unlock()

	a.SetGlobalTags(memos.AggregateTagMap(allCopy))
	a.ApplyLocalFilter()
	a.persistSnapshotAsync()
}
