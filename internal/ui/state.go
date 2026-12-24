package ui

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"rememos/internal/ai"
	"rememos/internal/cache"
	"rememos/internal/config"
	"rememos/internal/fonts"
	"rememos/internal/media"
	"rememos/internal/memos"
	"rememos/internal/updater"
	"rememos/internal/vectorstore"
	"rememos/internal/version"
)

// PageMode identifies which primary page is displayed in the main content pane.
type PageMode string

const (
	PageTimeline    PageMode = "timeline"
	PageCalendar    PageMode = "calendar"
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
	TabAI         SettingsTab = "ai"
)

const (
	maxThumbCache       = 160  // Balanced LRU cap for crisp 480px masonry thumbnails
	thumbMaxSide        = 480  // Crisp thumbnail size for wider waterfall columns
	lightboxMaxSide     = 1280 // Crisp display resolution for the single open Lightbox image
	defaultVisiblePage  = 15   // Render 15 timeline cards initially to keep DOM & RAM lean
	defaultAttPage      = 18   // Paginate Attachments Gallery to keep GPU texture memory lean
	maxConcurrentDecode = 2    // Cap concurrent full-image decodes so peak RAM stays flat
	imageRetryCooldown  = 5 * time.Second
)

var uncheckedTaskPattern = regexp.MustCompile(`(?m)^\s*(?:[-*+]|\d+[.)])\s+\[ \]`)

// AppState holds reactive Signals powering both the main window and quick-capture panel.
// Every background goroutine MUST marshal all signal mutations through post() onto the UI thread.
type AppState struct {
	mu        sync.RWMutex
	uiCtx     *ui.Context
	editorTAs map[*ui.Signal[string]]*ui.TextAreaElement

	// Full local-first dataset for instant (<1ms) filtering, calendar lookup, and offline mode.
	allMemos      []memos.Memo
	archivedMemos []memos.Memo

	// Bounded LRU thumbnail cache (URL -> *ui.Bitmap) with decode concurrency limiter.
	imgMu     sync.Mutex
	imgCache  map[string]*ui.Bitmap
	imgSigs   map[string]*ui.Signal[*ui.Bitmap]
	imgOrder  []string
	imgLoad   map[string]bool
	imgFailed map[string]time.Time
	imgSem    chan struct{}
	freeTimer *time.Timer
	ImgVer    *ui.Signal[int]

	Config       *ui.Signal[config.Config]
	DarkMode     *ui.Signal[bool]
	User         *ui.Signal[*memos.User]
	OfflineMode  *ui.Signal[bool]
	Syncing      *ui.Signal[bool]
	LastSyncedAt *ui.Signal[string]

	// Live typography, font families & reading preferences (persist to config.json on change).
	UIFontSize        *ui.Signal[int]
	EditorFontSize    *ui.Signal[int]
	NoteFontSize      *ui.Signal[int]
	PreserveBreaks    *ui.Signal[bool]
	UIFontFamily      *ui.Signal[string]
	EditorFontFamily  *ui.Signal[string]
	NoteFontFamily    *ui.Signal[string]
	CodeFontFamily    *ui.Signal[string]
	FontsVersion      *ui.Signal[int]
	DownloadingFontID *ui.Signal[string]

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
	PageMode          *ui.Signal[PageMode]
	ActiveView        *ui.Signal[ViewFilter]
	ActiveTag         *ui.Signal[string]
	SelectedDate      *ui.Signal[string] // "YYYY-MM-DD" or ""
	FocusedMemoID     *ui.Signal[string] // Non-empty when jumping from Attachments Gallery to a specific memo
	SearchQuery       *ui.Signal[string]
	ShowSearch        *ui.Signal[bool]
	SidebarCollapsed  *ui.Signal[bool]
	CalYear           *ui.Signal[int]
	CalMonth          *ui.Signal[int] // 1..12
	SettingsTab       *ui.Signal[SettingsTab]
	TimelineCols      *ui.Signal[int]    // 1 (列表), 2, 3
	TimelineFullWidth *ui.Signal[bool]   // 全宽显示
	SortBy            *ui.Signal[string] // "create_time" or "update_time"
	SortDesc          *ui.Signal[bool]   // true = 最新优先, false = 最早优先

	// Attachments Gallery page state
	Attachments     *ui.Signal[[]memos.Attachment]
	AttVisibleLimit *ui.Signal[int]
	LoadingAtts     *ui.Signal[bool]
	AttSearchQuery  *ui.Signal[string]
	AttFilter       *ui.Signal[string] // "all", "image", "video", "file"
	AttSortBy       *ui.Signal[string] // "date", "size", "name"
	AttSortDesc     *ui.Signal[bool]
	AttCols         *ui.Signal[int] // 2, 3, or 4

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
	WeatherBusy        *ui.Signal[bool]
	ComposerFocus      *ui.Signal[bool]
	ComposerPreview    *ui.Signal[bool]
	CompressUploads    *ui.Signal[bool]

	// Memo editor state (used in floating Focus Edit modal & inline fallback)
	EditingMemoID     *ui.Signal[string]
	EditingDraft      *ui.Signal[string]
	EditingVisibility *ui.Signal[memos.Visibility]
	EditingSaving     *ui.Signal[bool]

	// Quick capture panel state
	QuickDraft *ui.Signal[string]

	// Long memo auto-collapse, floating reading view & share-as-image modal
	CollapseHeight     *ui.Signal[int]
	ExpandedMemos      *ui.Signal[map[string]bool]
	ReadingMemo        *ui.Signal[*memos.Memo]
	ShareMemo          *ui.Signal[*memos.Memo]
	ShareThemeID       *ui.Signal[string]
	ShareShowDate      *ui.Signal[bool]
	ShareShowTags      *ui.Signal[bool]
	ShareShowWatermark *ui.Signal[bool]
	ShareExportBusy    *ui.Signal[bool]

	// Local vector store & AI assistant state
	vecStore           *vectorstore.Store
	VecStats           *ui.Signal[vectorstore.Stats]
	AIFormatBusy       *ui.Signal[bool]
	AIFormatUndoText   *ui.Signal[string]
	AIFormatUndoTarget *ui.Signal[string]
	AIActionLabel      *ui.Signal[string]
	AITagModalOpen     *ui.Signal[bool]
	AITagTargetMemo    *ui.Signal[*memos.Memo]
	AITagLoading       *ui.Signal[bool]
	AITagError         *ui.Signal[string]
	AITagSuggestions   *ui.Signal[[]ai.TagSuggestion]
	AITagSelected      *ui.Signal[map[string]bool]
	AISearchMode       *ui.Signal[bool]
	AISearchLoading    *ui.Signal[bool]
	AISearchError      *ui.Signal[string]
	AISearchResults    *ui.Signal[[]AISearchHit]
	EmbeddingBusy      *ui.Signal[bool]
	EmbeddingProgress  *ui.Signal[string]

	// Batch management state (multi-select & bulk operations)
	BatchMode      *ui.Signal[bool]
	BatchSelected  *ui.Signal[map[string]bool]
	BatchBusy      *ui.Signal[bool]
	BatchProgress  *ui.Signal[string]
	BatchModalMode *ui.Signal[string] // "", "tags", "delete"

	// In-app update check state (reads repository version.json)
	CheckingUpdate  *ui.Signal[bool]
	UpdateAvailable *ui.Signal[*updater.CheckResult]
	UpdateStatusMsg *ui.Signal[string]
	AutoCheckUpdate *ui.Signal[bool]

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
	vecStore := vectorstore.OpenDefault()
	return &AppState{
		editorTAs:          make(map[*ui.Signal[string]]*ui.TextAreaElement),
		imgCache:           make(map[string]*ui.Bitmap),
		imgSigs:            make(map[string]*ui.Signal[*ui.Bitmap]),
		imgLoad:            make(map[string]bool),
		imgFailed:          make(map[string]time.Time),
		imgSem:             make(chan struct{}, maxConcurrentDecode),
		ImgVer:             ui.NewSignal(0),
		Config:             ui.NewSignalFunc(cfg, nil),
		DarkMode:           ui.NewSignal(initialDark),
		User:               ui.NewSignal[*memos.User](nil),
		OfflineMode:        ui.NewSignal(false),
		Syncing:            ui.NewSignal(false),
		LastSyncedAt:       ui.NewSignal(""),
		UIFontSize:         ui.NewSignal(cfg.UIFontSize),
		EditorFontSize:     ui.NewSignal(cfg.EditorFontSize),
		NoteFontSize:       ui.NewSignal(cfg.NoteFontSize),
		PreserveBreaks:     ui.NewSignal(cfg.ShouldPreserveLineBreaks()),
		UIFontFamily:       ui.NewSignal(cfg.UIFontFamily),
		EditorFontFamily:   ui.NewSignal(cfg.EditorFontFamily),
		NoteFontFamily:     ui.NewSignal(cfg.NoteFontFamily),
		CodeFontFamily:     ui.NewSignal(cfg.CodeFontFamily),
		FontsVersion:       ui.NewSignal(0),
		DownloadingFontID:  ui.NewSignal(""),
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
		SidebarCollapsed:   ui.NewSignal(cfg.SidebarCollapsed),
		CalYear:            ui.NewSignal(now.Year()),
		CalMonth:           ui.NewSignal(int(now.Month())),
		SettingsTab:        ui.NewSignal(TabAccount),
		TimelineCols:       ui.NewSignal(cfg.TimelineCols),
		TimelineFullWidth:  ui.NewSignal(cfg.TimelineFullWidth),
		SortBy:             ui.NewSignal(cfg.SortBy),
		SortDesc:           ui.NewSignal(cfg.ShouldSortDesc()),
		Attachments:        ui.NewSignalFunc[[]memos.Attachment](nil, nil),
		AttVisibleLimit:    ui.NewSignal(defaultAttPage),
		LoadingAtts:        ui.NewSignal(false),
		AttSearchQuery:     ui.NewSignal(""),
		AttFilter:          ui.NewSignal("all"),
		AttSortBy:          ui.NewSignal("date"),
		AttSortDesc:        ui.NewSignal(true),
		AttCols:            ui.NewSignal(3),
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
		WeatherBusy:        ui.NewSignal(false),
		ComposerFocus:      ui.NewSignal(false),
		ComposerPreview:    ui.NewSignal(cfg.ComposerPreview),
		CompressUploads:    ui.NewSignal(cfg.CompressUploads),
		EditingMemoID:      ui.NewSignal(""),
		EditingDraft:       ui.NewSignal(""),
		EditingVisibility:  ui.NewSignal(vis),
		EditingSaving:      ui.NewSignal(false),
		QuickDraft:         ui.NewSignal(""),
		CollapseHeight:     ui.NewSignal(cfg.EffectiveCollapseHeight()),
		ExpandedMemos:      ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		ReadingMemo:        ui.NewSignal[*memos.Memo](nil),
		ShareMemo:          ui.NewSignal[*memos.Memo](nil),
		ShareThemeID:       ui.NewSignal("minimal"),
		ShareShowDate:      ui.NewSignal(true),
		ShareShowTags:      ui.NewSignal(true),
		ShareShowWatermark: ui.NewSignal(true),
		ShareExportBusy:    ui.NewSignal(false),
		vecStore:           vecStore,
		VecStats:           ui.NewSignal(vecStore.Stats()),
		AIFormatBusy:       ui.NewSignal(false),
		AIFormatUndoText:   ui.NewSignal(""),
		AIFormatUndoTarget: ui.NewSignal(""),
		AIActionLabel:      ui.NewSignal("排版"),
		AITagModalOpen:     ui.NewSignal(false),
		AITagTargetMemo:    ui.NewSignal[*memos.Memo](nil),
		AITagLoading:       ui.NewSignal(false),
		AITagError:         ui.NewSignal(""),
		AITagSuggestions:   ui.NewSignalFunc[[]ai.TagSuggestion](nil, nil),
		AITagSelected:      ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		AISearchMode:       ui.NewSignal(false),
		AISearchLoading:    ui.NewSignal(false),
		AISearchError:      ui.NewSignal(""),
		AISearchResults:    ui.NewSignalFunc[[]AISearchHit](nil, nil),
		EmbeddingBusy:      ui.NewSignal(false),
		EmbeddingProgress:  ui.NewSignal(""),
		BatchMode:          ui.NewSignal(false),
		BatchSelected:      ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		BatchBusy:          ui.NewSignal(false),
		BatchProgress:      ui.NewSignal(""),
		BatchModalMode:     ui.NewSignal(""),
		CheckingUpdate:     ui.NewSignal(false),
		UpdateAvailable:    ui.NewSignal[*updater.CheckResult](nil),
		UpdateStatusMsg:    ui.NewSignal(""),
		AutoCheckUpdate:    ui.NewSignal(cfg.ShouldAutoCheckUpdate()),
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
					a.WeatherBusy.Set(false)
					a.EditingSaving.Set(false)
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
	a.AllActivity.Set(memos.DailyActivity(cp))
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

// RegisterEditorTextArea binds a live TextAreaElement to its backing draft signal
// so toolbar inserts and quick-insert actions insert at the current cursor/selection.
func (a *AppState) RegisterEditorTextArea(sig *ui.Signal[string], ta *ui.TextAreaElement) {
	if sig == nil || ta == nil {
		return
	}
	a.mu.Lock()
	if a.editorTAs == nil {
		a.editorTAs = make(map[*ui.Signal[string]]*ui.TextAreaElement)
	}
	a.editorTAs[sig] = ta
	a.mu.Unlock()
}

func (a *AppState) editorTextArea(sig *ui.Signal[string]) *ui.TextAreaElement {
	if sig == nil {
		return nil
	}
	a.mu.RLock()
	ta := a.editorTAs[sig]
	a.mu.RUnlock()
	return ta
}

// InsertAtCursor inserts snippet at the current caret/selection of the TextArea bound to sig.
// When block is true and the caret is not at the start of a line, a leading newline is added.
// Falls back to appending at the end when no mounted TextArea is available.
func (a *AppState) InsertAtCursor(sig *ui.Signal[string], snippet string, block bool) {
	if sig == nil || snippet == "" {
		return
	}
	if ta := a.editorTextArea(sig); ta != nil {
		start, end := ta.TextSelection()
		cur := sig.Peek()
		runes := []rune(cur)
		if start < 0 {
			start = 0
		}
		if start > len(runes) {
			start = len(runes)
		}
		if end < start {
			end = start
		}
		if end > len(runes) {
			end = len(runes)
		}
		insert := snippet
		if block && start > 0 && runes[start-1] != '\n' {
			insert = "\n" + insert
		}
		expected := string(runes[:start]) + insert + string(runes[end:])
		ta.ReplaceText(start, end, insert)
		if sig.Peek() == expected {
			return
		}
	}
	if block {
		appendSnippet(sig, snippet)
	} else {
		appendSnippetInline(sig, snippet)
	}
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

// FilteredMemos returns all locally cached memos matching the active view, tag, date, and search filters,
// sorted identically to the timeline feed (without pagination truncation).
func (a *AppState) FilteredMemos() []memos.Memo {
	view := a.ActiveView.Peek()
	tag := a.ActiveTag.Peek()
	date := a.SelectedDate.Peek()
	focused := a.FocusedMemoID.Peek()
	query := strings.ToLower(strings.TrimSpace(a.SearchQuery.Peek()))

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
		if query != "" && !memoMatchesSearchQuery(m, query) {
			continue
		}
		filtered = append(filtered, m)
	}

	// Sort filtered memos: pinned first, then by SortBy (create_time / update_time) & SortDesc.
	sortBy := a.SortBy.Peek()
	sortDesc := a.SortDesc.Peek()
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Pinned != filtered[j].Pinned {
			return filtered[i].Pinned
		}
		ti := memoSortTime(filtered[i], sortBy)
		tj := memoSortTime(filtered[j], sortBy)
		if sortDesc {
			return ti.After(tj)
		}
		return ti.Before(tj)
	})
	return filtered
}

// ApplyLocalFilter filters the locally cached memos synchronously in <1ms (zero network round-trip).
func (a *AppState) ApplyLocalFilter() {
	limit := a.VisibleLimit.Peek()
	if limit <= 0 {
		limit = defaultVisiblePage
	}
	filtered := a.FilteredMemos()
	a.TotalMatched.Set(len(filtered))
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	a.Memos.Set(filtered)
}

func memoSortTime(m memos.Memo, sortBy string) time.Time {
	if sortBy == "update_time" && !m.UpdateTime.IsZero() {
		return m.UpdateTime
	}
	return m.Timestamp()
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

// memoMatchesSearchQuery supports mixed keyword + #tag tokens (e.g. "#日记/学习 笔记").
func memoMatchesSearchQuery(m memos.Memo, lowerQuery string) bool {
	tokens := strings.Fields(lowerQuery)
	if len(tokens) == 0 {
		return true
	}
	lowerContent := strings.ToLower(m.Content)
	tags := memos.ExtractTags(m)
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "#") {
			wantTag := strings.TrimPrefix(tok, "#")
			if wantTag == "" {
				continue
			}
			found := false
			for _, t := range tags {
				if strings.Contains(strings.ToLower(t), wantTag) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
			continue
		}
		if strings.Contains(lowerContent, tok) {
			continue
		}
		foundTag := false
		for _, t := range tags {
			if strings.Contains(strings.ToLower(t), tok) {
				foundTag = true
				break
			}
		}
		if !foundTag {
			return false
		}
	}
	return true
}

// MonthMemoMap returns all cached normal memos in the given year & month keyed by "YYYY-MM-DD".
func (a *AppState) MonthMemoMap(year, month int) map[string][]memos.Memo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make(map[string][]memos.Memo)
	for _, m := range a.allMemos {
		ts := m.Timestamp().Local()
		if ts.Year() == year && int(ts.Month()) == month {
			key := ts.Format("2006-01-02")
			out[key] = append(out[key], m)
		}
	}
	return out
}

// MemosOnDate returns all cached normal memos written on dateStr ("YYYY-MM-DD").
func (a *AppState) MemosOnDate(dateStr string) []memos.Memo {
	if dateStr == "" {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	var out []memos.Memo
	for _, m := range a.allMemos {
		if m.Timestamp().Local().Format("2006-01-02") == dateStr {
			out = append(out, m)
		}
	}
	return out
}

// ActiveEditorDraft returns EditingDraft when inline editing a memo, otherwise the main composer Draft.
func (a *AppState) ActiveEditorDraft() *ui.Signal[string] {
	if a.EditingMemoID.Peek() != "" {
		return a.EditingDraft
	}
	return a.Draft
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

// FontFamilyForRole returns the currently active font family for the given functional role.
func (a *AppState) FontFamilyForRole(role fonts.Role) string {
	switch role {
	case fonts.RoleUI:
		return a.UIFontFamily.Get()
	case fonts.RoleEditor:
		return a.EditorFontFamily.Get()
	case fonts.RoleNote:
		return a.NoteFontFamily.Get()
	case fonts.RoleCode:
		return a.CodeFontFamily.Get()
	default:
		return ""
	}
}

// UpdateFontFamily sets and persists the font family for a specific functional role (empty = system default).
func (a *AppState) UpdateFontFamily(role fonts.Role, family string) {
	family = strings.TrimSpace(family)
	cfg := a.Config.Peek()
	switch role {
	case fonts.RoleUI:
		cfg.UIFontFamily = family
		a.UIFontFamily.Set(family)
	case fonts.RoleEditor:
		cfg.EditorFontFamily = family
		a.EditorFontFamily.Set(family)
	case fonts.RoleNote:
		cfg.NoteFontFamily = family
		a.NoteFontFamily.Set(family)
	case fonts.RoleCode:
		cfg.CodeFontFamily = family
		a.CodeFontFamily.Set(family)
	default:
		return
	}
	cfg.NormalizeDefaults()
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// ResetFontFamilies resets all four functional font roles back to system defaults.
func (a *AppState) ResetFontFamilies() {
	cfg := a.Config.Peek()
	cfg.UIFontFamily = ""
	cfg.EditorFontFamily = ""
	cfg.NoteFontFamily = ""
	cfg.CodeFontFamily = ""
	cfg.NormalizeDefaults()
	a.UIFontFamily.Set("")
	a.EditorFontFamily.Set("")
	a.NoteFontFamily.Set("")
	a.CodeFontFamily.Set("")
	a.Config.Set(cfg)
	_ = config.Save(cfg)
	a.Toast("已恢复全部字体为系统默认")
}

// DownloadCuratedFont downloads an open-source font from the curated catalog, registers it live,
// and optionally applies it to applyRole.
func (a *AppState) DownloadCuratedFont(spec fonts.FontSpec, applyRole fonts.Role) {
	if a.DownloadingFontID.Peek() != "" {
		a.Toast("正在下载字体，请稍候...")
		return
	}
	a.DownloadingFontID.Set(spec.ID)
	a.runAsync("下载字体 "+spec.Name, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		data, _, err := fonts.Download(ctx, spec, nil)
		a.post(func() {
			a.DownloadingFontID.Set("")
			if err != nil {
				a.showError("下载字体失败: " + err.Error())
				return
			}
			if regErr := ui.RegisterFont(data, spec.Family); regErr != nil {
				a.showError("注册字体失败: " + regErr.Error())
				return
			}
			a.FontsVersion.Set(a.FontsVersion.Peek() + 1)
			if applyRole != "" {
				a.UpdateFontFamily(applyRole, spec.Family)
				a.Toast(fmt.Sprintf("已安装并应用字体「%s」", spec.Name))
			} else {
				a.Toast(fmt.Sprintf("已安装字体「%s」", spec.Name))
			}
		})
	})
}

// ImportLocalFont opens a native file picker for .ttf/.otf/.ttc files, copies the font into
// the local font store, registers it live, and applies it to applyRole.
func (a *AppState) ImportLocalFont(applyRole fonts.Role) {
	a.runAsync("导入本地字体", func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择本地字体文件 (.ttf / .otf / .ttc)",
			Filters: []mygo.FileFilter{
				{Name: "字体文件", Extensions: []string{"ttf", "otf", "ttc"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		family, data, err := fonts.ImportLocalFile(paths[0])
		a.post(func() {
			if err != nil {
				a.showError("导入字体失败: " + err.Error())
				return
			}
			if regErr := ui.RegisterFont(data, family); regErr != nil {
				a.showError("注册字体失败: " + regErr.Error())
				return
			}
			a.FontsVersion.Set(a.FontsVersion.Peek() + 1)
			if applyRole != "" {
				a.UpdateFontFamily(applyRole, family)
			}
			a.Toast(fmt.Sprintf("已导入并应用本地字体「%s」", family))
		})
	})
}

// DeleteCuratedFont removes a downloaded curated font from local disk and clears any role using it.
func (a *AppState) DeleteCuratedFont(spec fonts.FontSpec) {
	if err := fonts.DeleteInstalled(spec); err != nil {
		a.showError("删除字体失败: " + err.Error())
		return
	}
	if a.UIFontFamily.Peek() == spec.Family {
		a.UpdateFontFamily(fonts.RoleUI, "")
	}
	if a.EditorFontFamily.Peek() == spec.Family {
		a.UpdateFontFamily(fonts.RoleEditor, "")
	}
	if a.NoteFontFamily.Peek() == spec.Family {
		a.UpdateFontFamily(fonts.RoleNote, "")
	}
	if a.CodeFontFamily.Peek() == spec.Family {
		a.UpdateFontFamily(fonts.RoleCode, "")
	}
	a.FontsVersion.Set(a.FontsVersion.Peek() + 1)
	a.Toast(fmt.Sprintf("已移除字体「%s」", spec.Name))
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

// SetTimelineCols updates and persists the timeline column count (1, 2, or 3).
func (a *AppState) SetTimelineCols(cols int) {
	cfg := a.Config.Peek()
	cfg.TimelineCols = cols
	if cols > 1 {
		cfg.TimelineFullWidth = true
	}
	cfg.NormalizeDefaults()
	a.TimelineCols.Set(cfg.TimelineCols)
	a.TimelineFullWidth.Set(cfg.TimelineFullWidth)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// SetTimelineFullWidth updates and persists the full-width timeline preference.
func (a *AppState) SetTimelineFullWidth(full bool) {
	cfg := a.Config.Peek()
	cfg.TimelineFullWidth = full
	cfg.NormalizeDefaults()
	a.TimelineFullWidth.Set(cfg.TimelineFullWidth)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// SetSortBy updates and persists the memo sort field (create_time / update_time).
func (a *AppState) SetSortBy(sortBy string) {
	cfg := a.Config.Peek()
	cfg.SortBy = sortBy
	cfg.NormalizeDefaults()
	a.SortBy.Set(cfg.SortBy)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
	a.ApplyLocalFilter()
}

// SetSortDesc updates and persists the memo sort direction (true = newest first).
func (a *AppState) SetSortDesc(desc bool) {
	cfg := a.Config.Peek()
	d := desc
	cfg.SortDesc = &d
	cfg.NormalizeDefaults()
	a.SortDesc.Set(cfg.ShouldSortDesc())
	a.Config.Set(cfg)
	_ = config.Save(cfg)
	a.ApplyLocalFilter()
}

// ToggleComposerPreview toggles and persists live Markdown preview mode.
func (a *AppState) ToggleComposerPreview() {
	next := !a.ComposerPreview.Peek()
	cfg := a.Config.Peek()
	cfg.ComposerPreview = next
	cfg.NormalizeDefaults()
	a.ComposerPreview.Set(next)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// SetCompressUploads toggles and persists automatic image/video compression before upload.
func (a *AppState) SetCompressUploads(enabled bool) {
	cfg := a.Config.Peek()
	cfg.CompressUploads = enabled
	cfg.NormalizeDefaults()
	a.CompressUploads.Set(enabled)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// ToggleSidebar collapses or expands the left sidebar and persists the preference.
func (a *AppState) ToggleSidebar() {
	a.SetSidebarCollapsed(!a.SidebarCollapsed.Peek())
}

// SetSidebarCollapsed sets the left sidebar collapsed state and persists it to config.
func (a *AppState) SetSidebarCollapsed(collapsed bool) {
	cfg := a.Config.Peek()
	cfg.SidebarCollapsed = collapsed
	cfg.NormalizeDefaults()
	a.SidebarCollapsed.Set(collapsed)
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// InsertEditorSnippet inserts a Markdown snippet at the cursor in the active editor.
func (a *AppState) InsertEditorSnippet(snippet string, inline bool) {
	a.InsertAtCursor(a.ActiveEditorDraft(), snippet, !inline)
}

// EffectiveUpdateURL returns the configured version.json URL, or the CI-injected default.
func (a *AppState) EffectiveUpdateURL() string {
	if custom := strings.TrimSpace(a.Config.Peek().UpdateCheckURL); custom != "" {
		return custom
	}
	return version.DefaultUpdateURL()
}

// UpdateAutoCheck updates and persists automatic update checking and optional custom version.json URL.
func (a *AppState) UpdateAutoCheck(enabled bool, customURL string) {
	cfg := a.Config.Peek()
	en := enabled
	cfg.AutoCheckUpdate = &en
	cfg.UpdateCheckURL = strings.TrimSpace(customURL)
	cfg.NormalizeDefaults()
	a.AutoCheckUpdate.Set(cfg.ShouldAutoCheckUpdate())
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// CheckForUpdates fetches the repository's version.json and notifies when a newer version exists.
func (a *AppState) CheckForUpdates(manual bool) {
	if a.CheckingUpdate.Peek() {
		if manual {
			a.Toast("正在检查更新，请稍候...")
		}
		return
	}
	checkURL := a.EffectiveUpdateURL()
	if checkURL == "" {
		if manual {
			a.UpdateStatusMsg.Set("未配置仓库 version.json 地址，请先在设置中填写或使用 GitHub Actions 发布的正式版本。")
			a.Toast("请先配置更新清单地址 (version.json)")
		}
		return
	}
	a.CheckingUpdate.Set(true)
	if manual {
		a.UpdateStatusMsg.Set("正在检查更新...")
	}
	a.runAsync("检查更新", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := updater.Check(ctx, checkURL, version.Version)
		a.post(func() {
			a.CheckingUpdate.Set(false)
			if err != nil {
				if manual {
					a.UpdateStatusMsg.Set("检查更新失败: " + err.Error())
					a.Toast("检查更新失败: " + err.Error())
				}
				return
			}
			if res.HasUpdate {
				a.UpdateAvailable.Set(res)
				a.UpdateStatusMsg.Set(fmt.Sprintf("发现新版本 v%s（当前 v%s）", strings.TrimPrefix(res.Latest.Version, "v"), res.CurrentVersion))
				a.Toast(fmt.Sprintf("发现新版本 ReMemos v%s", strings.TrimPrefix(res.Latest.Version, "v")))
				return
			}
			a.UpdateAvailable.Set(nil)
			msg := fmt.Sprintf("当前已是最新版本 (v%s)", res.CurrentVersion)
			a.UpdateStatusMsg.Set(msg)
			if manual {
				a.Toast(msg)
			}
		})
	})
}

// DismissUpdateBanner hides the timeline update banner for the current session.
func (a *AppState) DismissUpdateBanner() {
	a.UpdateAvailable.Set(nil)
}

// OpenUpdateDownload opens the release download URL in the system browser.
func (a *AppState) OpenUpdateDownload() {
	url := ""
	if res := a.UpdateAvailable.Peek(); res != nil {
		url = strings.TrimSpace(res.Latest.DownloadURL)
	}
	if url == "" {
		url = version.ReleasesURL()
	}
	if url != "" {
		_ = mygo.Shell.OpenExternal(url)
	}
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

// OpenCalendar switches to the full-page monthly Calendar view.
func (a *AppState) OpenCalendar() {
	a.PageMode.Set(PageCalendar)
	a.FocusedMemoID.Set("")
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
	a.scheduleFreeOSMemory()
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
		var thumbBmp *ui.Bitmap
		var evicted []string
		if err == nil {
			a.imgMu.Lock()
			hasThumb := a.imgCache[attURL] != nil
			a.imgMu.Unlock()
			if !hasThumb {
				if decodedThumb, tErr := ui.DecodeBitmapScaled(data, thumbMaxSide); tErr == nil && decodedThumb != nil {
					thumbBmp = decodedThumb
					evicted = a.putThumbCache(attURL, decodedThumb)
				}
			}
		}

		a.post(func() {
			a.LightboxLoading.Set(false)
			if err == nil && a.LightboxOpen.Peek() {
				a.LightboxBitmap.Set(bmp)
			}
			if thumbBmp != nil {
				a.applyThumbSignalUpdates(attURL, thumbBmp, evicted)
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
	if len(snap.Memos) > 0 {
		a.AllActivity.Set(memos.DailyActivity(snap.Memos))
	} else if len(snap.Activity) > 0 {
		a.AllActivity.Set(snap.Activity)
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

// VerifyAndRefresh hydrates immediately from local disk cache, then syncs in the background.
func (a *AppState) VerifyAndRefresh() {
	a.syncFromServer(false)
}

// ManualRefresh triggers an explicit user-initiated sync with clear visual & toast feedback.
func (a *AppState) ManualRefresh() {
	a.syncFromServer(true)
}

func (a *AppState) syncFromServer(manual bool) {
	cfg := a.Config.Peek()
	if !cfg.Configured() {
		a.PageMode.Set(PageSettings)
		return
	}
	if a.Syncing.Peek() {
		if manual {
			a.Toast("正在同步中，请稍候...")
		}
		return
	}
	// Reset any failed image cooldowns and retry only previously failed thumbnails.
	a.imgMu.Lock()
	failedURLs := make([]string, 0, len(a.imgFailed))
	for u := range a.imgFailed {
		failedURLs = append(failedURLs, u)
	}
	clear(a.imgFailed)
	a.imgMu.Unlock()
	for _, u := range failedURLs {
		a.EnsureThumbnail(u)
	}

	hadCache := a.HydrateFromCache()
	if !hadCache {
		a.Loading.Set(true)
	}
	a.Syncing.Set(true)
	a.ErrorMsg.Set("")
	client := a.clientFrom(cfg)

	a.runAsync("全量同步笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		// 1. Fetch current user
		user, userErr := client.GetCurrentUser(ctx)

		// 2. Fetch all normal memos via full cursor pagination for complete local-first filtering, tags, calendar & AI embedding
		allNormal, listErr := fetchAllMemos(ctx, client, memos.StateNormal)
		if listErr != nil {
			a.post(func() {
				a.Loading.Set(false)
				a.Syncing.Set(false)
				if hadCache {
					a.OfflineMode.Set(true)
					a.Toast("同步失败，当前使用本地缓存")
				} else {
					a.showError("同步失败: " + listErr.Error())
				}
			})
			return
		}

		// 3. Fetch stats (full activity timestamps), all archived memos, and attachments
		var stats *memos.UserStats
		if userErr == nil && user != nil && user.Name != "" {
			stats, _ = client.GetUserStats(ctx, user.Name)
		}
		allArchived, archErr := fetchAllMemos(ctx, client, memos.StateArchived)
		attRes, _ := client.ListAttachments(ctx, 100)

		tagCounts := memos.AggregateTagMap(allNormal)
		if len(tagCounts) == 0 && stats != nil && len(stats.TagCount) > 0 {
			tagCounts = stats.TagCount
		}
		activity := memos.DailyActivity(allNormal)
		if len(allNormal) == 0 && stats != nil && len(stats.MemoDisplayTimestamps) > 0 {
			activity = memos.DailyActivityFromTimestamps(stats.MemoDisplayTimestamps)
		}
		totalCount := len(allNormal)

		a.post(func() {
			a.Loading.Set(false)
			a.Syncing.Set(false)
			a.OfflineMode.Set(false)
			a.LastSyncedAt.Set(time.Now().Format("15:04"))
			if user != nil {
				a.User.Set(user)
			}
			a.mu.Lock()
			a.allMemos = allNormal
			if archErr == nil {
				a.archivedMemos = allArchived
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
			if manual {
				a.Toast(fmt.Sprintf("同步完成 · 共 %d 条笔记", totalCount))
			}
			a.AutoEmbedPendingMemos()
		})
	})
}

const maxSyncPages = 200 // Safety ceiling (20,000 memos at page_size=100) to prevent runaway loops

// fetchAllMemos paginates through all memos of a given state until NextPageToken is empty,
// guarding against repeated tokens and deduplicating by memo resource name.
func fetchAllMemos(ctx context.Context, client *memos.Client, state memos.State) ([]memos.Memo, error) {
	var out []memos.Memo
	seenTokens := make(map[string]bool)
	seenNames := make(map[string]bool)
	pageToken := ""

	for page := 0; page < maxSyncPages; page++ {
		res, err := client.ListMemos(ctx, memos.ListMemosOptions{
			PageSize:  100,
			PageToken: pageToken,
			State:     state,
		})
		if err != nil {
			return nil, err
		}
		for _, m := range res.Memos {
			if m.Name != "" {
				if seenNames[m.Name] {
					continue
				}
				seenNames[m.Name] = true
			}
			out = append(out, m)
		}
		nextToken := strings.TrimSpace(res.NextPageToken)
		if nextToken == "" || len(res.Memos) == 0 || seenTokens[nextToken] {
			break
		}
		seenTokens[nextToken] = true
		pageToken = nextToken
	}
	return out, nil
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
	if content == "" && len(pending) == 0 {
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
	if len(pending) > 0 {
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
			}
			a.PendingAttachments.Set(nil)
			a.mu.Lock()
			a.allMemos = append([]memos.Memo{*created}, a.allMemos...)
			allCopy := append([]memos.Memo(nil), a.allMemos...)
			a.mu.Unlock()

			a.SetGlobalTags(memos.AggregateTagMap(allCopy))
			a.AllActivity.Set(memos.DailyActivity(allCopy))
			a.TotalMemos.Set(len(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			a.Toast("笔记已保存")
			a.AutoEmbedSingleMemo(*created)
		})
	})
}

// UploadAttachment uploads a local image/file and attaches it to the active draft or editing memo.
func (a *AppState) UploadAttachment(filePath string) {
	a.UploadAttachments([]string{filePath})
}

// UploadAttachments uploads one or more local files sequentially (images, videos, documents, etc.).
// When editing an existing memo, uploaded attachments are bound directly to that memo;
// otherwise they are appended to PendingAttachments for the new note draft.
func (a *AppState) UploadAttachments(filePaths []string) {
	clean := make([]string, 0, len(filePaths))
	for _, fp := range filePaths {
		if fp = strings.TrimSpace(fp); fp != "" {
			clean = append(clean, fp)
		}
	}
	if len(clean) == 0 {
		return
	}
	targetMemo := a.EditingMemoID.Peek()
	compress := a.CompressUploads.Peek()
	a.Uploading.Set(true)
	a.ErrorMsg.Set("")
	client := a.clientFrom(a.Config.Peek())

	a.runAsync("上传附件", func() {
		uploaded := make([]memos.Attachment, 0, len(clean))
		var firstErr error
		var compressedCount int
		var totalOrigBytes, totalCompBytes int64
		for _, fp := range clean {
			var att *memos.Attachment
			var err error
			var thumbBytes []byte

			if compress {
				cctx, ccancel := context.WithTimeout(context.Background(), 180*time.Second)
				comp := media.CompressFile(cctx, fp)
				ccancel()
				if comp.Compressed {
					uctx, ucancel := context.WithTimeout(context.Background(), 120*time.Second)
					if len(comp.Data) > 0 {
						att, err = client.UploadAttachmentBytes(uctx, comp.Filename, comp.MediaType, comp.Data, targetMemo)
						thumbBytes = comp.Data
					} else if comp.TempPath != "" {
						att, err = client.UploadAttachmentFileForMemo(uctx, comp.TempPath, targetMemo)
					}
					ucancel()
					comp.Cleanup()
					if err == nil {
						compressedCount++
						totalOrigBytes += comp.OriginalSize
						totalCompBytes += comp.CompressedSize
					}
				} else {
					comp.Cleanup()
					uctx, ucancel := context.WithTimeout(context.Background(), 120*time.Second)
					att, err = client.UploadAttachmentFileForMemo(uctx, fp, targetMemo)
					ucancel()
				}
			} else {
				uctx, ucancel := context.WithTimeout(context.Background(), 120*time.Second)
				att, err = client.UploadAttachmentFileForMemo(uctx, fp, targetMemo)
				ucancel()
			}

			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if att.IsImage() {
				if len(thumbBytes) > 0 {
					a.seedLocalThumb(client.AttachmentURL(*att), thumbBytes)
				} else if info, sErr := os.Stat(fp); sErr == nil && info.Size() <= 20*1024*1024 {
					if raw, rErr := os.ReadFile(fp); rErr == nil {
						a.seedLocalThumb(client.AttachmentURL(*att), raw)
					}
				}
			}
			uploaded = append(uploaded, *att)
		}
		a.post(func() {
			a.Uploading.Set(false)
			if len(uploaded) > 0 {
				a.recordUploadedAttachments(targetMemo, uploaded)
			}
			if firstErr != nil {
				if len(uploaded) > 0 {
					a.showError(fmt.Sprintf("已上传 %d/%d 个附件，部分失败: %v", len(uploaded), len(clean), firstErr))
				} else {
					a.showError("上传附件失败: " + firstErr.Error())
				}
				return
			}
			if len(uploaded) == 1 {
				if compressedCount > 0 {
					a.Toast(fmt.Sprintf("已压缩并添加附件: %s (%s → %s)", uploaded[0].Filename, media.FormatBytes(totalOrigBytes), media.FormatBytes(totalCompBytes)))
				} else {
					a.Toast(fmt.Sprintf("已添加附件: %s", uploaded[0].Filename))
				}
			} else if compressedCount > 0 {
				a.Toast(fmt.Sprintf("已添加 %d 个附件（已压缩 %s → %s）", len(uploaded), media.FormatBytes(totalOrigBytes), media.FormatBytes(totalCompBytes)))
			} else {
				a.Toast(fmt.Sprintf("已添加 %d 个附件", len(uploaded)))
			}
		})
	})
}

// UploadAttachmentBytes uploads raw bytes (such as a pasted clipboard screenshot) as an attachment.
func (a *AppState) UploadAttachmentBytes(filename, mediaType string, data []byte) {
	if len(data) == 0 {
		return
	}
	targetMemo := a.EditingMemoID.Peek()
	compress := a.CompressUploads.Peek()
	a.Uploading.Set(true)
	a.ErrorMsg.Set("")
	client := a.clientFrom(a.Config.Peek())

	a.runAsync("上传剪贴板附件", func() {
		uploadName := filename
		uploadType := mediaType
		uploadData := data
		var comp media.Result
		if compress {
			cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
			comp = media.CompressBytes(cctx, filename, mediaType, data)
			ccancel()
			if comp.Compressed && len(comp.Data) > 0 {
				uploadName = comp.Filename
				uploadType = comp.MediaType
				uploadData = comp.Data
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		att, err := client.UploadAttachmentBytes(ctx, uploadName, uploadType, uploadData, targetMemo)
		if err == nil && att.IsImage() {
			a.seedLocalThumb(client.AttachmentURL(*att), uploadData)
		}
		a.post(func() {
			a.Uploading.Set(false)
			if err != nil {
				a.showError("上传附件失败: " + err.Error())
				return
			}
			a.recordUploadedAttachments(targetMemo, []memos.Attachment{*att})
			if comp.Compressed {
				a.Toast(fmt.Sprintf("已压缩并粘贴附件: %s (%s → %s)", att.Filename, media.FormatBytes(comp.OriginalSize), media.FormatBytes(comp.CompressedSize)))
			} else {
				a.Toast(fmt.Sprintf("已粘贴附件: %s", att.Filename))
			}
		})
	})
}

// seedLocalThumb decodes and caches a thumbnail immediately from uploaded image bytes
// so composer previews render without waiting for a network re-download.
func (a *AppState) seedLocalThumb(attURL string, data []byte) {
	if attURL == "" || len(data) == 0 {
		return
	}
	cache.WriteImage(attURL, data)
	decoded, err := ui.DecodeBitmapScaled(data, thumbMaxSide)
	if err != nil || decoded == nil {
		return
	}
	evicted := a.putThumbCache(attURL, decoded)
	a.post(func() {
		a.applyThumbSignalUpdates(attURL, decoded, evicted)
	})
}

func (a *AppState) recordUploadedAttachments(targetMemo string, uploaded []memos.Attachment) {
	if len(uploaded) == 0 {
		return
	}
	if targetMemo == "" {
		list := append(append([]memos.Attachment{}, a.PendingAttachments.Peek()...), uploaded...)
		a.PendingAttachments.Set(list)
		return
	}
	a.mu.Lock()
	var updatedMemo *memos.Memo
	for i := range a.allMemos {
		if a.allMemos[i].Name == targetMemo {
			a.allMemos[i].Attachments = append(a.allMemos[i].Attachments, uploaded...)
			cp := a.allMemos[i]
			updatedMemo = &cp
		}
	}
	for i := range a.archivedMemos {
		if a.archivedMemos[i].Name == targetMemo {
			a.archivedMemos[i].Attachments = append(a.archivedMemos[i].Attachments, uploaded...)
			cp := a.archivedMemos[i]
			updatedMemo = &cp
		}
	}
	a.mu.Unlock()

	if updatedMemo != nil {
		if rm := a.ReadingMemo.Peek(); rm != nil && rm.Name == targetMemo {
			cp := *updatedMemo
			a.ReadingMemo.Set(&cp)
		}
	}
	existingAtts := a.Attachments.Peek()
	mergedAtts := make([]memos.Attachment, 0, len(uploaded)+len(existingAtts))
	mergedAtts = append(mergedAtts, uploaded...)
	mergedAtts = append(mergedAtts, existingAtts...)
	a.Attachments.Set(mergedAtts)
	a.ApplyLocalFilter()
	a.persistSnapshotAsync()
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

// SaveEdit commits edited markdown content (and visibility if changed) for a memo.
func (a *AppState) SaveEdit(m memos.Memo) {
	if a.EditingSaving.Peek() {
		return
	}
	content := strings.TrimSpace(a.EditingDraft.Peek())
	if content == "" {
		a.Toast("笔记内容不能为空")
		return
	}
	req := memos.UpdateMemoRequest{Content: &content}
	if vis := a.EditingVisibility.Peek(); vis != "" && vis != m.Visibility {
		v := vis
		req.Visibility = &v
	}
	a.EditingSaving.Set(true)
	client := a.clientFrom(a.Config.Peek())
	a.runAsync("更新笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, m.Name, req)
		a.post(func() {
			a.EditingSaving.Set(false)
			if err != nil {
				a.showError("更新失败: " + err.Error())
				return
			}
			a.EditingMemoID.Set("")
			if a.AIFormatUndoTarget.Peek() == "edit" {
				a.AIFormatUndoText.Set("")
				a.AIFormatUndoTarget.Set("")
			}
			a.replaceMemo(*updated)
			if rm := a.ReadingMemo.Peek(); rm != nil && rm.Name == updated.Name {
				cp := *updated
				a.ReadingMemo.Set(&cp)
			}
			a.Toast("已保存修改")
			a.AutoEmbedSingleMemo(*updated)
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
			a.AllActivity.Set(memos.DailyActivity(allCopy))
			a.TotalMemos.Set(len(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			if next == memos.StateArchived {
				a.removeMemoEmbedding(m.Name)
				a.Toast("已归档")
			} else {
				a.AutoEmbedSingleMemo(*updated)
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
			a.AllActivity.Set(memos.DailyActivity(allCopy))
			a.TotalMemos.Set(len(allCopy))
			a.ApplyLocalFilter()
			a.persistSnapshotAsync()
			a.removeMemoEmbedding(m.Name)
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

func (a *AppState) putThumbCache(rawURL string, bmp *ui.Bitmap) []string {
	if bmp == nil {
		return nil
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
	var evicted []string
	for len(a.imgOrder) > maxThumbCache {
		evict := a.imgOrder[0]
		a.imgOrder = a.imgOrder[1:]
		delete(a.imgCache, evict)
		delete(a.imgLoad, evict)
		evicted = append(evicted, evict)
	}
	return evicted
}

func (a *AppState) applyThumbSignalUpdates(rawURL string, bmp *ui.Bitmap, evicted []string) {
	a.imgMu.Lock()
	sig := a.imgSigs[rawURL]
	var evictedSigs []*ui.Signal[*ui.Bitmap]
	for _, ev := range evicted {
		if es := a.imgSigs[ev]; es != nil {
			evictedSigs = append(evictedSigs, es)
		}
	}
	a.imgMu.Unlock()
	if sig != nil {
		sig.Set(bmp)
	}
	for _, es := range evictedSigs {
		es.Set(nil)
	}
}

// ThumbSignal returns a dedicated per-URL bitmap signal so updating or evicting
// one thumbnail NEVER triggers unrelated image tiles to re-evaluate or reload.
func (a *AppState) ThumbSignal(rawURL string) *ui.Signal[*ui.Bitmap] {
	a.imgMu.Lock()
	defer a.imgMu.Unlock()
	if sig, ok := a.imgSigs[rawURL]; ok {
		return sig
	}
	sig := ui.NewSignal[*ui.Bitmap](a.imgCache[rawURL])
	a.imgSigs[rawURL] = sig
	return sig
}

func (a *AppState) markImageFailed(rawURL string) {
	a.imgMu.Lock()
	delete(a.imgLoad, rawURL)
	a.imgFailed[rawURL] = time.Now()
	a.imgMu.Unlock()
}

// EnsureThumbnail kicks off a bounded-concurrency background download/decode on cache miss.
// Call this once on tile mount or explicit retry — never inside a reactive ui.Image getter.
func (a *AppState) EnsureThumbnail(rawURL string) {
	if rawURL == "" {
		return
	}
	a.imgMu.Lock()
	if bmp, ok := a.imgCache[rawURL]; ok && bmp != nil {
		sig := a.imgSigs[rawURL]
		a.imgMu.Unlock()
		if sig != nil && sig.Peek() == nil {
			a.post(func() { sig.Set(bmp) })
		}
		return
	}
	if a.imgLoad[rawURL] {
		a.imgMu.Unlock()
		return
	}
	if failedAt, failed := a.imgFailed[rawURL]; failed && time.Since(failedAt) < imageRetryCooldown {
		a.imgMu.Unlock()
		return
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
		// DecodeBitmapScaled downscales immediately to <=300px and drops raw bytes.
		decoded, err := ui.DecodeBitmapScaled(data, thumbMaxSide)
		if err != nil {
			a.markImageFailed(rawURL)
			return
		}
		evicted := a.putThumbCache(rawURL, decoded)
		a.scheduleFreeOSMemory()
		a.post(func() {
			a.applyThumbSignalUpdates(rawURL, decoded, evicted)
		})
	})
}

// AttachmentBitmap returns a downscaled cached thumbnail bitmap if present, or triggers EnsureThumbnail.
func (a *AppState) AttachmentBitmap(rawURL string) *ui.Bitmap {
	if rawURL == "" {
		return nil
	}
	a.imgMu.Lock()
	if bmp, ok := a.imgCache[rawURL]; ok && bmp != nil {
		a.imgMu.Unlock()
		return bmp
	}
	a.imgMu.Unlock()
	a.EnsureThumbnail(rawURL)
	return nil
}

// scheduleFreeOSMemory debounces returning temporary full-res decode buffers back to the OS.
func (a *AppState) scheduleFreeOSMemory() {
	a.imgMu.Lock()
	if a.freeTimer != nil {
		a.freeTimer.Reset(1200 * time.Millisecond)
	} else {
		a.freeTimer = time.AfterFunc(1200*time.Millisecond, func() {
			debug.FreeOSMemory()
		})
	}
	a.imgMu.Unlock()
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
