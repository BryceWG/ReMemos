package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"rememos/internal/memos"
)

// Snapshot stores a local-first copy of synced Memos data for instant filtering and offline mode.
type Snapshot struct {
	ServerURL     string             `json:"serverUrl"`
	UpdatedAt     time.Time          `json:"updatedAt"`
	User          *memos.User        `json:"user,omitempty"`
	Memos         []memos.Memo       `json:"memos,omitempty"`
	ArchivedMemos []memos.Memo       `json:"archivedMemos,omitempty"`
	TagCounts     map[string]int     `json:"tagCounts,omitempty"`
	Activity      map[string]int     `json:"activity,omitempty"`
	TotalMemos    int                `json:"totalMemos,omitempty"`
	Attachments   []memos.Attachment `json:"attachments,omitempty"`
}

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:12])
}

func baseDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rememos"), nil
}

func snapshotPath(serverURL string) (string, error) {
	dir, err := baseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "snapshot_"+hashKey(serverURL)+".json"), nil
}

// LoadSnapshot reads the cached snapshot for serverURL if present.
func LoadSnapshot(serverURL string) (*Snapshot, error) {
	if serverURL == "" {
		return nil, os.ErrNotExist
	}
	p, err := snapshotPath(serverURL)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// SaveSnapshot atomically persists a snapshot to disk.
func SaveSnapshot(snap *Snapshot) error {
	if snap == nil || snap.ServerURL == "" {
		return nil
	}
	p, err := snapshotPath(snap.ServerURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func imagePath(rawURL string) (string, error) {
	dir, err := baseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "images", hashKey(rawURL)+".bin"), nil
}

// ReadImage returns cached raw image bytes from disk if present.
func ReadImage(rawURL string) ([]byte, bool) {
	if rawURL == "" {
		return nil, false
	}
	p, err := imagePath(rawURL)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

// WriteImage stores raw image bytes in the local disk cache for offline reuse and low RAM usage.
func WriteImage(rawURL string, data []byte) {
	if rawURL == "" || len(data) == 0 {
		return
	}
	p, err := imagePath(rawURL)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, p)
	}
}
