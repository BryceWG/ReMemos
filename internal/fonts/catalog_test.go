package fonts

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func makeFakeTTF(size int) []byte {
	if size < 16 {
		size = 16
	}
	buf := make([]byte, size)
	copy(buf[:4], []byte{0x00, 0x01, 0x00, 0x00})
	return buf
}

func TestCatalogAndHeaderValidation(t *testing.T) {
	if len(Catalog) < 6 {
		t.Fatalf("expected curated catalog entries, got %d", len(Catalog))
	}
	seenID := make(map[string]bool)
	seenFile := make(map[string]bool)
	for _, spec := range Catalog {
		if spec.ID == "" || spec.Family == "" || spec.FileName == "" || spec.DownloadURL == "" {
			t.Fatalf("incomplete FontSpec: %+v", spec)
		}
		if seenID[spec.ID] {
			t.Fatalf("duplicate font ID: %s", spec.ID)
		}
		if seenFile[spec.FileName] {
			t.Fatalf("duplicate font FileName: %s", spec.FileName)
		}
		seenID[spec.ID] = true
		seenFile[spec.FileName] = true
		if got, ok := ByID(spec.ID); !ok || got.Family != spec.Family {
			t.Fatalf("ByID(%q) mismatch: %+v %v", spec.ID, got, ok)
		}
	}

	if !IsValidFontData(makeFakeTTF(2048)) {
		t.Fatalf("expected TTF header to be valid")
	}
	otf := append([]byte("OTTO"), make([]byte, 32)...)
	if !IsValidFontData(otf) {
		t.Fatalf("expected OTF header to be valid")
	}
	if IsValidFontData([]byte("<html>404 Not Found</html>")) {
		t.Fatalf("expected HTML payload to be rejected")
	}
}

func TestDownloadImportAndLoadFromDir(t *testing.T) {
	dir := t.TempDir()
	spec := Catalog[0]
	fakeTTF := makeFakeTTF(2048)

	// Reject non-font response (e.g., HTML error page)
	badClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader([]byte("<html>not a font</html>"))),
			}, nil
		}),
	}
	if _, _, err := DownloadToDir(context.Background(), dir, spec, badClient); err == nil {
		t.Fatalf("expected error for invalid font bytes")
	}

	// Valid download saves atomically and is detected by InstalledPathInDir
	okClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(fakeTTF)),
			}, nil
		}),
	}
	data, dest, err := DownloadToDir(context.Background(), dir, spec, okClient)
	if err != nil {
		t.Fatalf("DownloadToDir failed: %v", err)
	}
	if len(data) != len(fakeTTF) || dest == "" {
		t.Fatalf("unexpected download result: len=%d dest=%q", len(data), dest)
	}
	if p, ok := InstalledPathInDir(dir, spec); !ok || p != dest {
		t.Fatalf("InstalledPathInDir = (%q, %v), want (%q, true)", p, ok, dest)
	}

	// Import a local .otf file
	srcOTF := filepath.Join(t.TempDir(), "MyCustomFont.otf")
	otfData := append([]byte("OTTO"), make([]byte, 2048)...)
	if err := os.WriteFile(srcOTF, otfData, 0o644); err != nil {
		t.Fatalf("write temp otf: %v", err)
	}
	stem, importedData, err := ImportLocalFileToDir(dir, srcOTF)
	if err != nil {
		t.Fatalf("ImportLocalFileToDir failed: %v", err)
	}
	if stem != "MyCustomFont" || len(importedData) != len(otfData) {
		t.Fatalf("unexpected import result: stem=%q len=%d", stem, len(importedData))
	}

	// LoadInstalledFromDir should register both the curated font (with spec.Family) and custom font
	var registered []string
	count, err := LoadInstalledFromDir(dir, func(b []byte, family string) error {
		registered = append(registered, family)
		return nil
	})
	if err != nil || count != 2 {
		t.Fatalf("LoadInstalledFromDir: count=%d err=%v registered=%v", count, err, registered)
	}
	foundCurated := false
	for _, fam := range registered {
		if fam == spec.Family {
			foundCurated = true
		}
	}
	if !foundCurated {
		t.Fatalf("expected curated family %q in %v", spec.Family, registered)
	}
}
