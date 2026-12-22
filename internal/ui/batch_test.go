package ui

import (
	"testing"
	"time"

	"rememos/internal/config"
	"rememos/internal/memos"
)

func newTestBatchState() *AppState {
	st := NewAppState(config.Config{}, false)
	st.VisibleLimit.Set(2) // Smaller than total memos to test SelectAllVisible vs SelectAllMatched
	now := time.Now()
	st.SetMemos([]memos.Memo{
		{Name: "memos/1", State: memos.StateNormal, Content: "第一条 #工作", Visibility: memos.VisibilityPrivate, CreateTime: now},
		{Name: "memos/2", State: memos.StateNormal, Content: "第二条 #工作 #复盘", Visibility: memos.VisibilityPrivate, CreateTime: now.Add(-time.Hour)},
		{Name: "memos/3", State: memos.StateNormal, Content: "第三条 #生活", Visibility: memos.VisibilityPublic, CreateTime: now.Add(-2 * time.Hour)},
	})
	return st
}

func TestBatchSelectionControls(t *testing.T) {
	st := newTestBatchState()

	st.EnterBatchMode("memos/1")
	if !st.BatchMode.Peek() {
		t.Fatal("expected BatchMode to be true")
	}
	if len(st.BatchSelected.Peek()) != 1 || !st.BatchSelected.Peek()["memos/1"] {
		t.Fatalf("expected memos/1 selected, got %v", st.BatchSelected.Peek())
	}

	// SelectAllVisible only selects the 2 visible memos (due to VisibleLimit=2)
	st.SelectAllVisible()
	if got := len(st.BatchSelected.Peek()); got != 2 {
		t.Fatalf("SelectAllVisible: got %d selected, want 2", got)
	}

	// SelectAllMatched selects all 3 matched memos even beyond pagination
	st.SelectAllMatched()
	if got := len(st.BatchSelected.Peek()); got != 3 {
		t.Fatalf("SelectAllMatched: got %d selected, want 3", got)
	}

	// Toggle single memo off
	st.ToggleBatchSelect("memos/2")
	if st.BatchSelected.Peek()["memos/2"] {
		t.Fatal("expected memos/2 to be unselected")
	}

	// InvertBatchSelection flips selection across all matched memos -> only memos/2 selected
	st.InvertBatchSelection()
	sel := st.BatchSelected.Peek()
	if len(sel) != 1 || !sel["memos/2"] {
		t.Fatalf("InvertBatchSelection: expected only memos/2, got %v", sel)
	}

	// SelectedTagCounts reflects only memos/2 (#工作, #复盘)
	tags := st.SelectedTagCounts()
	if len(tags) != 2 {
		t.Fatalf("SelectedTagCounts: got %v, want 2 tags", tags)
	}

	// Clear & Exit
	st.ClearBatchSelection()
	if len(st.BatchSelected.Peek()) != 0 {
		t.Fatal("expected selection cleared")
	}
	st.ExitBatchMode()
	if st.BatchMode.Peek() {
		t.Fatal("expected BatchMode false after exit")
	}
}

func TestApplyBatchOutcomesArchiveAndDelete(t *testing.T) {
	st := newTestBatchState()
	st.EnterBatchMode("")
	st.SelectAllMatched()

	// Archive memos/1 and delete memos/3
	archived := memos.Memo{Name: "memos/1", State: memos.StateArchived, Content: "第一条 #工作", Visibility: memos.VisibilityPrivate}
	updated2 := memos.Memo{Name: "memos/2", State: memos.StateNormal, Content: "第二条 #项目", Visibility: memos.VisibilityPublic, Pinned: true}
	st.applyBatchOutcomes("测试批量", true, []batchItemOutcome{
		{origName: "memos/1", updated: &archived},
		{origName: "memos/2", updated: &updated2},
		{origName: "memos/3", deleted: true},
	})

	if st.TotalMemos.Peek() != 1 {
		t.Fatalf("TotalMemos: got %d, want 1", st.TotalMemos.Peek())
	}
	if len(st.archivedMemos) != 1 || st.archivedMemos[0].Name != "memos/1" {
		t.Fatalf("archivedMemos: got %+v, want memos/1", st.archivedMemos)
	}
	if len(st.allMemos) != 1 || st.allMemos[0].Name != "memos/2" || !st.allMemos[0].Pinned {
		t.Fatalf("allMemos: got %+v, want pinned memos/2", st.allMemos)
	}
	// Deleted (memos/3) and archived (memos/1) should be pruned from selection when in normal view
	sel := st.BatchSelected.Peek()
	if len(sel) != 1 || !sel["memos/2"] {
		t.Fatalf("expected only memos/2 remaining in selection, got %v", sel)
	}
	if st.AllTagCounts.Peek()["项目"] != 1 || st.AllTagCounts.Peek()["工作"] != 0 {
		t.Fatalf("unexpected global tag counts after batch update: %v", st.AllTagCounts.Peek())
	}
}
