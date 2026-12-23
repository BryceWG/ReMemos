package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShouldPasteClipboardImage(t *testing.T) {
	imgURL := "https" + "://cdn.test/photo.png"
	httpURL := "http" + "://localhost:8080/shot.png"

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "empty screenshot text", text: "", want: true},
		{name: "whitespace only", text: "   \n\t ", want: true},
		{name: "browser copy image https url", text: imgURL, want: true},
		{name: "browser copy image http url", text: httpURL, want: true},
		{name: "rich text sentence from word/pages", text: "Hello world", want: false},
		{name: "excel multi-line cells", text: "A\tB\n1\t2", want: false},
		{name: "url with extra caption text", text: imgURL + " caption", want: false},
	}

	for _, tc := range tests {
		if got := shouldPasteClipboardImage(tc.text); got != tc.want {
			t.Errorf("%s: shouldPasteClipboardImage(%q) = %v, want %v", tc.name, tc.text, got, tc.want)
		}
	}
}

func TestFilterRegularFiles(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "clip.png")
	vidPath := filepath.Join(dir, "demo.mp4")
	subDir := filepath.Join(dir, "folder")

	if err := os.WriteFile(imgPath, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vidPath, []byte("mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	valid, skipped := filterRegularFiles([]string{
		imgPath,
		imgPath, // duplicate
		subDir,
		filepath.Join(dir, "missing.pdf"),
		vidPath,
		"   ",
	})
	if skipped != 1 {
		t.Fatalf("skipped dirs = %d, want 1", skipped)
	}
	if len(valid) != 2 || valid[0] != imgPath || valid[1] != vidPath {
		t.Fatalf("valid files = %v, want [%s %s]", valid, imgPath, vidPath)
	}
}

func TestTitleBarTopHeight(t *testing.T) {
	// macOS TitleBarHiddenInset: traffic lights end at Bottom=33 -> Bottom+8 = 41pt so rail sits below them.
	if got := titleBarTopHeight(ui.TitleBar{Height: 52, Bottom: 33, Left: 78}); got != 41 {
		t.Errorf("macOS titleBarTopHeight = %v, want 41", got)
	}
	// Short traffic-light inset floors at 40pt.
	if got := titleBarTopHeight(ui.TitleBar{Height: 40, Bottom: 24, Left: 78}); got != 40 {
		t.Errorf("short macOS titleBarTopHeight = %v, want 40", got)
	}
	// Taller traffic-light inset pushes the spacer below Bottom + 8.
	if got := titleBarTopHeight(ui.TitleBar{Height: 52, Bottom: 40, Left: 78}); got != 48 {
		t.Errorf("tall macOS titleBarTopHeight = %v, want 48", got)
	}
	// Windows / frameless zero insets: compact top spacer.
	if got := titleBarTopHeight(ui.TitleBar{}); got != 10 {
		t.Errorf("zero titleBarTopHeight = %v, want 10", got)
	}
}
