package ui

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"rememos/internal/memos"
)

func TestBuildShareCardPNGAllThemes(t *testing.T) {
	m := memos.Memo{
		Name:       "memos/share-test",
		Content:    "## 读书笔记\n\n好的设计是尽可能少的设计。\n\n- 保持克制\n- 注重细节\n\n#设计/思考 #摘录",
		CreateTime: time.Date(2026, 12, 21, 9, 30, 0, 0, time.Local),
		Pinned:     true,
	}
	opts := shareCardOptions{
		ShowDate:      true,
		ShowTags:      true,
		ShowWatermark: true,
		AuthorName:    "Bryce",
		NoteFontSize:  14,
		PreserveBreak: true,
	}

	for _, th := range shareThemes {
		data, err := buildShareCardPNG(m, th, opts, nil, nil)
		if err != nil {
			t.Fatalf("theme %s render failed: %v", th.ID, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("theme %s decode failed: %v", th.ID, err)
		}
		b := img.Bounds()
		if b.Dx() != 1120 {
			t.Fatalf("theme %s width = %d, want 1120 (560@2x)", th.ID, b.Dx())
		}
		if b.Dy() < 200 || b.Dy() >= 8400 {
			t.Fatalf("theme %s cropped height = %d, expected tightly cropped card height", th.ID, b.Dy())
		}
	}
}
