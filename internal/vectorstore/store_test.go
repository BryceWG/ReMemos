package vectorstore

import (
	"path/filepath"
	"testing"
)

func TestStoreSaveSearchAndClear(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vectors.json")
	st, err := Open(p)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	st.Upsert(Entry{MemoName: "memos/1", ContentHash: "h1", Model: "m1", Vector: []float32{1, 0, 0}})
	st.Upsert(Entry{MemoName: "memos/2", ContentHash: "h2", Model: "m1", Vector: []float32{0.8, 0.6, 0}})
	st.Upsert(Entry{MemoName: "memos/3", ContentHash: "h3", Model: "m1", Vector: []float32{0, 1, 0}})
	// Different dimension entry should be safely skipped during search.
	st.Upsert(Entry{MemoName: "memos/4", ContentHash: "h4", Model: "m2", Vector: []float32{1, 0}})

	if err := st.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reloaded, err := Open(p)
	if err != nil {
		t.Fatalf("Reload Open: %v", err)
	}
	if reloaded.Stats().Count != 4 {
		t.Fatalf("expected 4 entries, got %d", reloaded.Stats().Count)
	}

	hits := reloaded.Search([]float32{1, 0, 0}, 5)
	if len(hits) != 3 {
		t.Fatalf("expected 3 same-dim hits, got %d", len(hits))
	}
	if hits[0].MemoName != "memos/1" || hits[1].MemoName != "memos/2" || hits[2].MemoName != "memos/3" {
		t.Fatalf("unexpected hit order: %+v", hits)
	}

	if err := reloaded.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if reloaded.Stats().Count != 0 {
		t.Fatalf("expected 0 entries after Clear, got %d", reloaded.Stats().Count)
	}
}
