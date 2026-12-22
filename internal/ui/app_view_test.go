package ui

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"rememos/internal/cache"
	"rememos/internal/config"
	"rememos/internal/memos"
)

func sampleMemos() []memos.Memo {
	now := time.Now()
	return []memos.Memo{
		{
			Name:       "memos/1",
			State:      memos.StateNormal,
			CreateTime: now.Add(-15 * time.Minute),
			Content:    "# 今日想法\n\n- [ ] 完成 ReMemos UI 重构\n- [x] 修复并发写崩溃\n\n#个人/文章 #dev/go/ui",
			Visibility: memos.VisibilityPrivate,
			Pinned:     true,
			Tags:       []string{"个人/文章", "dev/go/ui"},
			Attachments: []memos.Attachment{
				{Name: "attachments/img1", Filename: "preview.png", Type: "image/png", Memo: "memos/1"},
			},
		},
		{
			Name:       "memos/2",
			State:      memos.StateNormal,
			CreateTime: now.Add(-26 * time.Hour),
			Content:    "测试代码块与附件展示\n\n```go\nfmt.Println(\"hello\")\n```",
			Visibility: memos.VisibilityPublic,
			Attachments: []memos.Attachment{
				{Name: "attachments/doc1", Filename: "notes.pdf", Type: "application/pdf", Memo: "memos/2"},
			},
		},
	}
}

func TestMainViewLocalFilterCalendarLightboxAndAttachments(t *testing.T) {
	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "memos_pat_test"

	state := NewAppState(cfg, false)
	state.SetGlobalTags(map[string]int{
		"个人":       1,
		"个人/文章":    2,
		"个人/文章/笔记": 1,
		"dev/go":   3,
		"reading":  2,
	})

	tt := ui.NewTester(func() {
		RenderMainView(state, func() {})
	}, 1100, 780)
	t.Cleanup(tt.Close)

	// Simulate concurrent background goroutines posting memo updates.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			items := sampleMemos()
			items = append(items, memos.Memo{
				Name:       fmt.Sprintf("memos/bg-%d", idx),
				State:      memos.StateNormal,
				CreateTime: time.Now(),
				Content:    fmt.Sprintf("并发更新测试 #%d #个人/文章", idx),
				Visibility: memos.VisibilityPrivate,
			})
			state.post(func() {
				state.Loading.Set(false)
				state.SetMemos(items)
				state.User.Set(&memos.User{Username: "bryce", DisplayName: "BryceWG"})
			})
		}()
	}
	wg.Wait()
	tt.Frame()
	tt.Frame()

	// 1. Verify multi-level tags & user bar rendered.
	for _, expected := range []string{"主页", "BryceWG", "个人", "文章", "笔记", "reading"} {
		if !tt.HasText(expected) {
			t.Fatalf("expected %q in main view", expected)
		}
	}

	// 2. Instant local parent tag filtering: clicking "个人" matches "#个人/文章" and never hides sibling tags.
	state.SelectTag("个人")
	tt.Frame()
	if !tt.HasText("reading") || !tt.HasText("dev") {
		t.Fatalf("filtering by one tag must NOT hide sibling tags in sidebar")
	}
	if len(state.Memos.Peek()) == 0 {
		t.Fatalf("expected parent tag '个人' to match child tag '#个人/文章' locally")
	}
	state.ClearFilters()

	// 3. Instant local calendar date filtering.
	todayKey := time.Now().Format("2006-01-02")
	state.SelectDate(todayKey)
	tt.Frame()
	if len(state.Memos.Peek()) == 0 {
		t.Fatalf("expected calendar date %s to match today's memos locally", todayKey)
	}
	state.ClearFilters()

	// 4. Attachments Gallery -> MemoForAttachment -> OpenMemoByID ("查看所在笔记").
	att := memos.Attachment{Name: "attachments/doc1", Filename: "notes.pdf", Type: "application/pdf", Memo: "memos/2"}
	state.Attachments.Set([]memos.Attachment{att})
	state.PageMode.Set(PageAttachments)
	tt.Frame()
	if !tt.HasText("附件库") || !tt.HasText("notes.pdf") || !tt.HasText("查看所在笔记") {
		t.Fatalf("expected attachments gallery with parent memo jump button")
	}
	parent := state.MemoForAttachment(att)
	if parent == nil || parent.Name != "memos/2" {
		t.Fatalf("expected MemoForAttachment to resolve memos/2, got %+v", parent)
	}
	state.OpenMemoByID(parent.Name)
	tt.Frame()
	if state.PageMode.Peek() != PageTimeline || len(state.Memos.Peek()) != 1 || state.Memos.Peek()[0].Name != "memos/2" {
		t.Fatalf("expected OpenMemoByID to focus memos/2 in timeline")
	}

	// 5. In-app Lightbox open & close.
	state.OpenLightbox([]memos.Attachment{
		{Name: "attachments/img1", Filename: "preview.png", Type: "image/png"},
	}, 0)
	tt.Frame()
	if !tt.HasText("preview.png") {
		t.Fatalf("expected lightbox overlay to display filename")
	}
	state.CloseLightbox()
	tt.Frame()
	if state.LightboxBitmap.Peek() != nil {
		t.Fatalf("expected CloseLightbox to release bitmap")
	}

	// 6. Offline mode banner & live font size updates.
	state.OfflineMode.Set(true)
	state.UIFontSize.Set(15)
	state.EditorFontSize.Set(16)
	state.NoteFontSize.Set(17)
	tt.Frame()
	if !tt.HasText("离线模式") {
		t.Fatalf("expected offline mode notice when OfflineMode is true")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("unexpected untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("unexpected owned writes: %v", w)
	}
}

func TestSettingsTabsAndQuickCaptureViews(t *testing.T) {
	state := NewAppState(config.Default(), false)

	ttSettings := ui.NewTester(func() {
		RenderSettingsView(state)
	}, 920, 740)
	t.Cleanup(ttSettings.Close)

	if !ttSettings.HasText("偏好设置") || !ttSettings.HasText("测试连接") {
		t.Fatalf("expected account settings tab")
	}

	state.SettingsTab.Set(TabAppearance)
	ttSettings.Frame()
	if !ttSettings.HasText("界面字号 (UI)") || !ttSettings.HasText("编辑器字号") || !ttSettings.HasText("笔记正文字号") {
		t.Fatalf("expected all 3 font size controls in appearance tab")
	}

	state.SettingsTab.Set(TabEditor)
	ttSettings.Frame()
	if !ttSettings.HasText("保留单换行") {
		t.Fatalf("expected editor preferences tab")
	}

	state.SettingsTab.Set(TabShortcuts)
	ttSettings.Frame()
	if !ttSettings.HasText("全局快速记录快捷键") {
		t.Fatalf("expected shortcuts tab")
	}

	if u := ttSettings.Untracked(); len(u) > 0 {
		t.Errorf("settings view untracked reads: %v", u)
	}
	if w := ttSettings.OwnedWrites(); len(w) > 0 {
		t.Errorf("settings view owned writes: %v", w)
	}

	ttQuick := ui.NewTester(func() {
		RenderQuickCapture(state, func() {})
	}, 540, 290)
	t.Cleanup(ttQuick.Close)

	if !ttQuick.HasText("快速记录") {
		t.Fatalf("expected quick capture header")
	}
	if u := ttQuick.Untracked(); len(u) > 0 {
		t.Errorf("quick capture untracked reads: %v", u)
	}
	if w := ttQuick.OwnedWrites(); len(w) > 0 {
		t.Errorf("quick capture owned writes: %v", w)
	}
}

func TestImageFailureDoesNotPoisonCacheAndLightboxSyncsThumbnail(t *testing.T) {
	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "test_token"
	state := NewAppState(cfg, false)

	att := memos.Attachment{
		Name:     "attachments/test-retry-img",
		Filename: fmt.Sprintf("retry-%d.png", time.Now().UnixNano()),
		Type:     "image/png",
	}
	attURL := state.clientFrom(cfg).AttachmentURL(att)

	// Simulate an initial thumbnail failure: must record cooldown without poisoning imgCache with nil.
	state.markImageFailed(attURL)
	state.putThumbCache(attURL, nil)
	state.imgMu.Lock()
	if _, exists := state.imgCache[attURL]; exists {
		state.imgMu.Unlock()
		t.Fatalf("failed image load must not poison imgCache with nil")
	}
	state.imgMu.Unlock()

	// Make image bytes available in local disk cache (simulating Lightbox downloading successfully).
	cache.WriteImage(attURL, TrayIconPNG())

	// Opening Lightbox decodes the image AND MUST sync the thumbnail cache + bump ImgVer.
	beforeVer := state.ImgVer.Peek()
	state.OpenLightbox([]memos.Attachment{att}, 0)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if state.LightboxBitmap.Peek() != nil && state.ImgVer.Peek() > beforeVer {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if state.LightboxBitmap.Peek() == nil {
		t.Fatalf("expected Lightbox to load bitmap")
	}
	if state.ImgVer.Peek() <= beforeVer {
		t.Fatalf("expected Lightbox load to bump ImgVer so timeline thumbnail refreshes")
	}
	state.CloseLightbox()
	if bmp := state.AttachmentBitmap(attURL); bmp == nil {
		t.Fatalf("expected thumbnail cache to be populated after closing Lightbox")
	}
}

func TestAttachmentsPagination(t *testing.T) {
	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "test_token"
	state := NewAppState(cfg, false)

	atts := make([]memos.Attachment, 30)
	for i := range atts {
		atts[i] = memos.Attachment{
			Name:     fmt.Sprintf("attachments/f%d", i),
			Filename: fmt.Sprintf("file-%d.pdf", i),
			Type:     "application/pdf",
		}
	}
	state.Attachments.Set(atts)
	state.OpenAttachments()

	tt := ui.NewTester(func() {
		RenderMainView(state, func() {})
	}, 1100, 780)
	t.Cleanup(tt.Close)

	if !tt.HasText("显示更多附件 (18 / 30)") {
		t.Fatalf("expected paginated attachments button for 18 / 30 items")
	}
	state.ShowMoreAttachments()
	tt.Frame()
	if tt.HasText("显示更多附件") {
		t.Fatalf("expected ShowMoreAttachments to reveal remaining items")
	}
}

func TestCalendarPageTimelineDisplaySearchTagFocusAndPreview(t *testing.T) {
	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "test_token"
	state := NewAppState(cfg, false)
	state.SetGlobalTags(map[string]int{"个人/文章": 1, "dev/go/ui": 1})
	state.SetMemos(sampleMemos())

	tt := ui.NewTester(func() {
		RenderMainView(state, func() {})
	}, 1200, 820)
	t.Cleanup(tt.Close)

	// 1. Full-page Calendar view
	state.OpenCalendar()
	tt.Frame()
	if !tt.HasText("今天") || !tt.HasText("日历") {
		t.Fatalf("expected full-page calendar view with 今天 and active 日历 pill")
	}

	// 2. Back to timeline + multi-column & sort toggle
	state.PageMode.Set(PageTimeline)
	state.TimelineCols.Set(2)
	state.TimelineFullWidth.Set(true)
	state.SortDesc.Set(false)
	state.ApplyLocalFilter()
	tt.Frame()

	// 3. Mixed #tag + keyword search panel
	state.ShowSearch.Set(true)
	state.SearchQuery.Set("#个人/文章 想法")
	state.ApplyLocalFilter()
	tt.Frame()
	if len(state.Memos.Peek()) != 1 || state.Memos.Peek()[0].Name != "memos/1" {
		t.Fatalf("expected #tag + keyword search to match memos/1, got %d", len(state.Memos.Peek()))
	}
	state.SearchQuery.Set("")
	state.ShowSearch.Set(false)
	state.ApplyLocalFilter()
	tt.Frame()

	// 4. Composer Live Markdown Preview & Focus Mode overlay
	state.Draft.Set("# 测试\n- [ ] 可以\n**123**")
	state.ComposerPreview.Set(true)
	tt.Frame()
	if !tt.HasText("Markdown 实时预览") {
		t.Fatalf("expected live markdown preview pane")
	}
	state.ComposerFocus.Set(true)
	tt.Frame()
	if !tt.HasText("聚焦写作 · Esc 退出") {
		t.Fatalf("expected composer focus mode overlay")
	}
	state.ComposerFocus.Set(false)
	state.ComposerPreview.Set(false)
	tt.Frame()

	// 5. Syncing indicator feedback
	state.Syncing.Set(true)
	tt.Frame()
	if !tt.HasText("同步中") {
		t.Fatalf("expected syncing badge on refresh button")
	}
	state.Syncing.Set(false)
	state.LastSyncedAt.Set("16:45")
	tt.Frame()
	if !tt.HasText("已同步 16:45") {
		t.Fatalf("expected last synced timestamp in sidebar")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("unexpected untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("unexpected owned writes: %v", w)
	}
}

func TestFloatingFocusEditOverlay(t *testing.T) {
	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "test_token"
	state := NewAppState(cfg, false)
	items := sampleMemos()
	state.SetMemos(items)
	target := items[1] // VisibilityPublic

	tt := ui.NewTester(func() {
		RenderMainView(state, func() {})
	}, 1200, 820)
	t.Cleanup(tt.Close)

	// 1. Open floating reading view
	state.OpenReadingView(target)
	tt.Frame()
	if !tt.HasText("编辑") || !tt.HasText("分享图片") {
		t.Fatalf("expected reading overlay header actions")
	}

	// 2. Switch seamlessly into Focus Edit Mode inside the same floating modal
	state.StartReadingEdit(target)
	tt.Frame()
	if state.EditingMemoID.Peek() != target.Name {
		t.Fatalf("expected EditingMemoID=%q, got %q", target.Name, state.EditingMemoID.Peek())
	}
	if state.EditingDraft.Peek() != target.Content {
		t.Fatalf("expected EditingDraft to equal memo content")
	}
	if state.EditingVisibility.Peek() != memos.VisibilityPublic {
		t.Fatalf("expected EditingVisibility=%q, got %q", memos.VisibilityPublic, state.EditingVisibility.Peek())
	}
	if state.ActiveEditorDraft() != state.EditingDraft {
		t.Fatalf("expected ActiveEditorDraft to return EditingDraft while editing")
	}
	if !tt.HasText("聚焦编辑 · Esc 返回阅读") || !tt.HasText("保存修改") {
		t.Fatalf("expected floating focus edit UI controls")
	}

	// 3. Side-by-side live Markdown preview in Focus Edit Mode
	state.ComposerPreview.Set(true)
	state.EditingDraft.Set("# 修改后的标题\n\n---\n\n正文内容")
	tt.Frame()
	if !tt.HasText("Markdown 实时预览") {
		t.Fatalf("expected live markdown preview in focus edit overlay")
	}

	// 4. CancelEdit returns to Reading Mode without dismissing the floating modal
	state.CancelEdit()
	tt.Frame()
	if state.EditingMemoID.Peek() != "" {
		t.Fatalf("expected CancelEdit to clear EditingMemoID")
	}
	if state.ReadingMemo.Peek() == nil || state.ReadingMemo.Peek().Name != target.Name {
		t.Fatalf("expected CancelEdit to keep floating reading modal open")
	}
	if !tt.HasText("分享图片") {
		t.Fatalf("expected reading mode to resume after CancelEdit")
	}

	// 5. OpenFocusEdit opens directly in edit mode, and CloseReadingView clears both
	state.CloseReadingView()
	tt.Frame()
	state.OpenFocusEdit(target)
	tt.Frame()
	if state.ReadingMemo.Peek() == nil || state.EditingMemoID.Peek() != target.Name {
		t.Fatalf("expected OpenFocusEdit to open floating modal directly in edit mode")
	}
	state.CloseReadingView()
	tt.Frame()
	if state.ReadingMemo.Peek() != nil || state.EditingMemoID.Peek() != "" {
		t.Fatalf("expected CloseReadingView to close modal and clear edit state")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("unexpected untracked signal reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("unexpected owned writes: %v", w)
	}
}
