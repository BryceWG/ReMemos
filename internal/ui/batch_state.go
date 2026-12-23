package ui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"rememos/internal/memos"
)

const batchConcurrency = 5

// ToggleBatchMode toggles multi-select batch management mode on the timeline.
func (a *AppState) ToggleBatchMode() {
	if a.BatchMode.Peek() {
		a.ExitBatchMode()
		return
	}
	a.EnterBatchMode("")
}

// EnterBatchMode activates batch management mode on the timeline, optionally pre-selecting one memo.
func (a *AppState) EnterBatchMode(initialMemoName string) {
	a.PageMode.Set(PageTimeline)
	a.EditingMemoID.Set("")
	a.BatchMode.Set(true)
	if initialMemoName != "" {
		cur := a.BatchSelected.Peek()
		next := make(map[string]bool, len(cur)+1)
		for k, v := range cur {
			if v {
				next[k] = true
			}
		}
		next[initialMemoName] = true
		a.BatchSelected.Set(next)
	}
}

// ExitBatchMode leaves batch mode and clears selection and any open batch modal.
func (a *AppState) ExitBatchMode() {
	if a.BatchBusy.Peek() {
		a.Toast("批量操作正在执行中，请稍候完成")
		return
	}
	a.BatchModalMode.Set("")
	a.BatchMode.Set(false)
	a.BatchSelected.Set(map[string]bool{})
	a.BatchProgress.Set("")
}

// ToggleBatchSelect toggles selection of a single memo in batch mode.
func (a *AppState) ToggleBatchSelect(memoName string) {
	if memoName == "" || a.BatchBusy.Peek() {
		return
	}
	cur := a.BatchSelected.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		if v {
			next[k] = true
		}
	}
	if next[memoName] {
		delete(next, memoName)
	} else {
		next[memoName] = true
	}
	a.BatchSelected.Set(next)
}

// SelectAllVisible selects every memo currently rendered on the timeline page.
func (a *AppState) SelectAllVisible() {
	if a.BatchBusy.Peek() {
		return
	}
	visible := a.Memos.Peek()
	cur := a.BatchSelected.Peek()
	next := make(map[string]bool, len(cur)+len(visible))
	for k, v := range cur {
		if v {
			next[k] = true
		}
	}
	for _, m := range visible {
		if m.Name != "" {
			next[m.Name] = true
		}
	}
	a.BatchSelected.Set(next)
}

// SelectAllMatched selects every memo matching the active view, tag, date, and search filters.
func (a *AppState) SelectAllMatched() {
	if a.BatchBusy.Peek() {
		return
	}
	matched := a.FilteredMemos()
	next := make(map[string]bool, len(matched))
	for _, m := range matched {
		if m.Name != "" {
			next[m.Name] = true
		}
	}
	a.BatchSelected.Set(next)
}

// InvertBatchSelection flips selection across all memos matching the active filter.
func (a *AppState) InvertBatchSelection() {
	if a.BatchBusy.Peek() {
		return
	}
	matched := a.FilteredMemos()
	cur := a.BatchSelected.Peek()
	next := make(map[string]bool, len(matched))
	for _, m := range matched {
		if m.Name != "" && !cur[m.Name] {
			next[m.Name] = true
		}
	}
	a.BatchSelected.Set(next)
}

// ClearBatchSelection unselects all memos while staying in batch mode.
func (a *AppState) ClearBatchSelection() {
	if a.BatchBusy.Peek() {
		return
	}
	a.BatchSelected.Set(map[string]bool{})
}

// SelectedMemos resolves the currently selected memo objects in current filter order,
// falling back to allMemos/archivedMemos for any selected memo outside the active filter.
func (a *AppState) SelectedMemos() []memos.Memo {
	sel := a.BatchSelected.Peek()
	if len(sel) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(sel))
	out := make([]memos.Memo, 0, len(sel))

	for _, m := range a.FilteredMemos() {
		if sel[m.Name] && !seen[m.Name] {
			seen[m.Name] = true
			out = append(out, m)
		}
	}
	if len(out) < len(sel) {
		a.mu.RLock()
		for _, m := range a.allMemos {
			if sel[m.Name] && !seen[m.Name] {
				seen[m.Name] = true
				out = append(out, m)
			}
		}
		for _, m := range a.archivedMemos {
			if sel[m.Name] && !seen[m.Name] {
				seen[m.Name] = true
				out = append(out, m)
			}
		}
		a.mu.RUnlock()
	}
	return out
}

// SelectedTagCounts returns tags present in the currently selected memos sorted by count desc.
func (a *AppState) SelectedTagCounts() []memos.TagCount {
	return memos.AggregateTags(a.SelectedMemos())
}

// OpenBatchModal opens the batch "tags" or "delete" modal if at least one memo is selected.
func (a *AppState) OpenBatchModal(mode string) {
	if a.BatchBusy.Peek() {
		a.Toast("批量操作正在执行中，请稍候...")
		return
	}
	if len(a.BatchSelected.Peek()) == 0 {
		a.Toast("请先选择至少一条笔记")
		return
	}
	a.BatchModalMode.Set(mode)
}

// CloseBatchModal closes any open batch management modal.
func (a *AppState) CloseBatchModal() {
	if a.BatchBusy.Peek() {
		return
	}
	a.BatchModalMode.Set("")
}

type batchItemOutcome struct {
	updated  *memos.Memo
	deleted  bool
	skipped  bool
	err      error
	origName string
}

// runBatchOperation executes fn concurrently (bounded by batchConcurrency) across selected memos,
// reports live progress, reconciles local caches/tags/embeddings in one consolidated pass, and shows a toast.
func (a *AppState) runBatchOperation(
	label string,
	contentChanged bool,
	fn func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome,
) {
	if a.BatchBusy.Peek() {
		a.Toast("已有批量操作正在执行，请稍候...")
		return
	}
	targets := a.SelectedMemos()
	if len(targets) == 0 {
		a.Toast("请先选择至少一条笔记")
		return
	}

	a.BatchBusy.Set(true)
	a.BatchModalMode.Set("")
	a.BatchProgress.Set(fmt.Sprintf("%s 0 / %d", label, len(targets)))
	client := a.clientFrom(a.Config.Peek())

	a.runAsync(label, func() {
		timeout := time.Duration(len(targets)*3) * time.Second
		if timeout < 30*time.Second {
			timeout = 30 * time.Second
		}
		if timeout > 5*time.Minute {
			timeout = 5 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		sem := make(chan struct{}, batchConcurrency)
		outcomes := make([]batchItemOutcome, len(targets))
		var done atomic.Int64
		var wg sync.WaitGroup

		for i, memo := range targets {
			wg.Add(1)
			go func(idx int, m memos.Memo) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				res := fn(ctx, client, m)
				res.origName = m.Name
				outcomes[idx] = res

				cur := done.Add(1)
				a.post(func() {
					a.BatchProgress.Set(fmt.Sprintf("%s %d / %d", label, cur, len(targets)))
				})
			}(i, memo)
		}
		wg.Wait()

		a.post(func() {
			a.applyBatchOutcomes(label, contentChanged, outcomes)
		})
	})
}

func (a *AppState) applyBatchOutcomes(label string, contentChanged bool, outcomes []batchItemOutcome) {
	updatedMap := make(map[string]memos.Memo)
	deletedSet := make(map[string]bool)
	archivedSet := make(map[string]memos.Memo)
	restoredSet := make(map[string]memos.Memo)

	var succeeded, skipped, failed int
	var firstErr error

	for _, o := range outcomes {
		if o.err != nil {
			failed++
			if firstErr == nil {
				firstErr = o.err
			}
			continue
		}
		if o.skipped {
			skipped++
			continue
		}
		succeeded++
		if o.deleted {
			deletedSet[o.origName] = true
			continue
		}
		if o.updated != nil {
			u := *o.updated
			updatedMap[u.Name] = u
			if u.State == memos.StateArchived {
				archivedSet[u.Name] = u
			} else if u.State == memos.StateNormal {
				restoredSet[u.Name] = u
			}
		}
	}

	if succeeded > 0 {
		a.mu.Lock()
		// Update or remove from allMemos
		nextAll := make([]memos.Memo, 0, len(a.allMemos)+len(restoredSet))
		seenAll := make(map[string]bool, len(a.allMemos))
		for _, m := range a.allMemos {
			if deletedSet[m.Name] {
				continue
			}
			if _, movedToArch := archivedSet[m.Name]; movedToArch {
				continue
			}
			if u, ok := updatedMap[m.Name]; ok {
				nextAll = append(nextAll, u)
			} else {
				nextAll = append(nextAll, m)
			}
			seenAll[m.Name] = true
		}
		for name, u := range restoredSet {
			if !seenAll[name] && !deletedSet[name] {
				nextAll = append(nextAll, u)
			}
		}

		// Update or remove from archivedMemos
		nextArch := make([]memos.Memo, 0, len(a.archivedMemos)+len(archivedSet))
		seenArch := make(map[string]bool, len(a.archivedMemos))
		for _, m := range a.archivedMemos {
			if deletedSet[m.Name] {
				continue
			}
			if _, movedToNormal := restoredSet[m.Name]; movedToNormal {
				continue
			}
			if u, ok := updatedMap[m.Name]; ok {
				nextArch = append(nextArch, u)
			} else {
				nextArch = append(nextArch, m)
			}
			seenArch[m.Name] = true
		}
		for name, u := range archivedSet {
			if !seenArch[name] && !deletedSet[name] {
				nextArch = append(nextArch, u)
			}
		}

		a.allMemos = nextAll
		a.archivedMemos = nextArch
		allCopy := append([]memos.Memo(nil), a.allMemos...)
		a.mu.Unlock()

		// Prune deleted or state-moved memos from current selection
		curSel := a.BatchSelected.Peek()
		nextSel := make(map[string]bool, len(curSel))
		activeView := a.ActiveView.Peek()
		for k, v := range curSel {
			if !v || deletedSet[k] {
				continue
			}
			if activeView != ViewArchived && archivedSet[k].Name != "" {
				continue
			}
			if activeView == ViewArchived && restoredSet[k].Name != "" {
				continue
			}
			nextSel[k] = true
		}
		a.BatchSelected.Set(nextSel)

		a.SetGlobalTags(memos.AggregateTagMap(allCopy))
		a.AllActivity.Set(memos.DailyActivity(allCopy))
		a.TotalMemos.Set(len(allCopy))
		a.ApplyLocalFilter()
		a.persistSnapshotAsync()

		// Sync local vector store embeddings cleanly
		for name := range deletedSet {
			a.removeMemoEmbedding(name)
		}
		for name := range archivedSet {
			a.removeMemoEmbedding(name)
		}
		if contentChanged || len(restoredSet) > 0 {
			a.AutoEmbedPendingMemos()
		}
	}

	a.BatchBusy.Set(false)
	a.BatchProgress.Set("")

	// Build concise summary feedback
	if failed > 0 {
		msg := fmt.Sprintf("%s：成功 %d 条，失败 %d 条", label, succeeded, failed)
		if skipped > 0 {
			msg += fmt.Sprintf("，跳过 %d 条", skipped)
		}
		if firstErr != nil {
			msg += " · " + firstErr.Error()
		}
		a.showError(msg)
		return
	}
	if succeeded == 0 && skipped > 0 {
		a.Toast(fmt.Sprintf("%s：所选 %d 条笔记均无需变更", label, skipped))
		return
	}
	summary := fmt.Sprintf("%s完成 · 更新 %d 条", label, succeeded)
	if skipped > 0 {
		summary += fmt.Sprintf("（跳过 %d 条）", skipped)
	}
	a.Toast(summary)
}

// BatchAddTags appends one or more #tags to all selected memos.
func (a *AppState) BatchAddTags(rawTags string) {
	tags := memos.ParseTagInput(rawTags)
	if len(tags) == 0 {
		a.Toast("请输入至少一个有效标签")
		return
	}
	a.runBatchOperation("批量添加标签", true, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		newContent, changed := memos.AddTagsToContent(m.Content, tags)
		if !changed {
			return batchItemOutcome{skipped: true}
		}
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Content: &newContent})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchRemoveTag removes a tag (and optionally its child tags) from all selected memos.
func (a *AppState) BatchRemoveTag(rawTag string, includeChildren bool) {
	tag := memos.NormalizeTag(rawTag)
	if tag == "" {
		a.Toast("请选择或输入要移除的标签")
		return
	}
	a.runBatchOperation("批量移除标签", true, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		newContent, changed := memos.RemoveTagFromContent(m.Content, tag, includeChildren)
		if !changed {
			return batchItemOutcome{skipped: true}
		}
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Content: &newContent})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchReplaceTag renames/replaces oldTag with newTag (and optionally child tags) across selected memos.
func (a *AppState) BatchReplaceTag(rawOld, rawNew string, includeChildren bool) {
	oldTag := memos.NormalizeTag(rawOld)
	newTag := memos.NormalizeTag(rawNew)
	if oldTag == "" || newTag == "" {
		a.Toast("请填写原标签和新标签")
		return
	}
	if oldTag == newTag {
		a.Toast("新旧标签相同，无需替换")
		return
	}
	a.runBatchOperation("批量替换标签", true, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		newContent, changed := memos.ReplaceTagInContent(m.Content, oldTag, newTag, includeChildren)
		if !changed {
			return batchItemOutcome{skipped: true}
		}
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Content: &newContent})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchSetVisibility updates the visibility of all selected memos.
func (a *AppState) BatchSetVisibility(vis memos.Visibility) {
	label := fmt.Sprintf("批量设为%s", visibilityLabel(vis))
	a.runBatchOperation(label, false, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		if m.Visibility == vis {
			return batchItemOutcome{skipped: true}
		}
		v := vis
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Visibility: &v})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchSetPinned pins or unpins all selected memos.
func (a *AppState) BatchSetPinned(pinned bool) {
	label := "批量置顶"
	if !pinned {
		label = "批量取消置顶"
	}
	a.runBatchOperation(label, false, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		if m.Pinned == pinned {
			return batchItemOutcome{skipped: true}
		}
		p := pinned
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{Pinned: &p})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchSetArchived archives or restores all selected memos.
func (a *AppState) BatchSetArchived(archived bool) {
	targetState := memos.StateNormal
	label := "批量恢复笔记"
	if archived {
		targetState = memos.StateArchived
		label = "批量归档"
	}
	a.runBatchOperation(label, false, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		if m.State == targetState {
			return batchItemOutcome{skipped: true}
		}
		st := targetState
		updated, err := client.UpdateMemo(ctx, m.Name, memos.UpdateMemoRequest{State: &st})
		return batchItemOutcome{updated: updated, err: err}
	})
}

// BatchDelete permanently deletes all selected memos.
func (a *AppState) BatchDelete() {
	a.runBatchOperation("批量删除", false, func(ctx context.Context, client *memos.Client, m memos.Memo) batchItemOutcome {
		err := client.DeleteMemo(ctx, m.Name)
		if err != nil {
			return batchItemOutcome{err: err}
		}
		return batchItemOutcome{deleted: true}
	})
}

// BatchExportMarkdown exports all selected memos into a single Markdown file via native save dialog.
func (a *AppState) BatchExportMarkdown() {
	if a.BatchBusy.Peek() {
		a.Toast("批量操作正在执行中，请稍候...")
		return
	}
	selected := a.SelectedMemos()
	if len(selected) == 0 {
		a.Toast("请先选择至少一条笔记")
		return
	}
	mdContent := memos.FormatMemosAsMarkdown(selected)
	defaultName := fmt.Sprintf("rememos-export-%s.md", time.Now().Format("20060102-150405"))

	a.runAsync("批量导出 Markdown", func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       fmt.Sprintf("导出 %d 条笔记为 Markdown", len(selected)),
			DefaultPath: defaultName,
			Filters: []mygo.FileFilter{
				{Name: "Markdown 文件", Extensions: []string{"md", "markdown"}},
			},
		})
		if err != nil {
			a.post(func() { a.showError("打开保存对话框失败: " + err.Error()) })
			return
		}
		if strings.TrimSpace(savePath) == "" {
			return
		}
		lower := strings.ToLower(savePath)
		if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") {
			savePath += ".md"
		}
		if err := os.WriteFile(savePath, []byte(mdContent), 0o644); err != nil {
			a.post(func() { a.showError("写入 Markdown 文件失败: " + err.Error()) })
			return
		}
		a.post(func() {
			a.Toast(fmt.Sprintf("已导出 %d 条笔记为 Markdown", len(selected)))
		})
	})
}

// sortedTopTags returns up to maxN global tags sorted by frequency desc then name asc.
func sortedTopTags(counts map[string]int, maxN int) []memos.TagCount {
	if len(counts) == 0 {
		return nil
	}
	res := make([]memos.TagCount, 0, len(counts))
	for k, c := range counts {
		res = append(res, memos.TagCount{Tag: k, Count: c})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Count != res[j].Count {
			return res[i].Count > res[j].Count
		}
		return res[i].Tag < res[j].Tag
	})
	if maxN > 0 && len(res) > maxN {
		res = res[:maxN]
	}
	return res
}
