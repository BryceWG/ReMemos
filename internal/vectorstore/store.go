package vectorstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Entry stores the embedding vector for a single memo.
type Entry struct {
	MemoName    string    `json:"memoName"`
	ContentHash string    `json:"contentHash"`
	Model       string    `json:"model"`
	EmbedImages bool      `json:"embedImages"`
	Dimension   int       `json:"dimension"`
	Vector      []float32 `json:"vector"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// SearchHit pairs a matched memo ID with its cosine similarity score.
type SearchHit struct {
	MemoName string
	Score    float64
}

// Stats summarizes the current vector index.
type Stats struct {
	Count     int
	Dimension int
	Model     string
}

type diskPayload struct {
	Entries map[string]Entry `json:"entries"`
}

// Store is a thread-safe local JSON-backed vector index for memos.
type Store struct {
	mu      sync.RWMutex
	path    string
	entries map[string]Entry
}

// DefaultPath returns the OS-standard path for vectors.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rememos", "vectors.json"), nil
}

// Open loads or initializes the vector store at path.
func Open(path string) (*Store, error) {
	st := &Store{
		path:    path,
		entries: make(map[string]Entry),
	}
	if path == "" {
		return st, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return st, err
	}
	var payload diskPayload
	if err := json.Unmarshal(data, &payload); err == nil && payload.Entries != nil {
		st.entries = payload.Entries
	}
	return st, nil
}

// OpenDefault opens the default user-config vector store.
func OpenDefault() *Store {
	p, err := DefaultPath()
	if err != nil {
		return &Store{entries: make(map[string]Entry)}
	}
	st, err := Open(p)
	if err != nil {
		return &Store{path: p, entries: make(map[string]Entry)}
	}
	return st
}

// HashText computes a stable short SHA-256 hex digest for change detection.
func HashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

// Get retrieves an existing entry by memo name.
func (s *Store) Get(memoName string) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[memoName]
	return e, ok
}

// Upsert saves or updates a memo's embedding vector.
func (s *Store) Upsert(e Entry) {
	if e.MemoName == "" || len(e.Vector) == 0 {
		return
	}
	e.Dimension = len(e.Vector)
	if e.UpdatedAt.IsZero() {
		e.UpdatedAt = time.Now()
	}
	s.mu.Lock()
	s.entries[e.MemoName] = e
	s.mu.Unlock()
}

// Delete removes one memo from the vector index.
func (s *Store) Delete(memoName string) {
	s.mu.Lock()
	delete(s.entries, memoName)
	s.mu.Unlock()
}

// Prune removes entries whose memoName is not present in keepIDs.
func (s *Store) Prune(keepIDs map[string]bool) {
	s.mu.Lock()
	for id := range s.entries {
		if !keepIDs[id] {
			delete(s.entries, id)
		}
	}
	s.mu.Unlock()
}

// Clear empties all stored vectors in memory and on disk.
func (s *Store) Clear() error {
	s.mu.Lock()
	s.entries = make(map[string]Entry)
	p := s.path
	s.mu.Unlock()
	if p == "" {
		return nil
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Save persists the vector index atomically to disk.
func (s *Store) Save() error {
	s.mu.RLock()
	p := s.path
	cp := make(map[string]Entry, len(s.entries))
	for k, v := range s.entries {
		cp[k] = v
	}
	s.mu.RUnlock()
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(diskPayload{Entries: cp})
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Stats returns entry count, representative dimension, and model name.
func (s *Store) Stats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var st Stats
	st.Count = len(s.entries)
	var latest time.Time
	for _, e := range s.entries {
		if e.UpdatedAt.After(latest) || st.Dimension == 0 {
			latest = e.UpdatedAt
			st.Dimension = e.Dimension
			st.Model = e.Model
		}
	}
	return st
}

// Search ranks memos by cosine similarity against queryVec.
// Entries with a different vector dimension are safely skipped.
func (s *Store) Search(queryVec []float32, topK int) []SearchHit {
	if len(queryVec) == 0 {
		return nil
	}
	if topK <= 0 {
		topK = 20
	}
	s.mu.RLock()
	hits := make([]SearchHit, 0, len(s.entries))
	for _, e := range s.entries {
		if len(e.Vector) != len(queryVec) {
			continue
		}
		score := CosineSimilarity(queryVec, e.Vector)
		hits = append(hits, SearchHit{
			MemoName: e.MemoName,
			Score:    score,
		})
	}
	s.mu.RUnlock()

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].MemoName < hits[j].MemoName
	})
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

// CosineSimilarity computes cosine similarity between two equal-length vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
