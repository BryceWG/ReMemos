package ui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestMarkdownThematicBreakRendersVisibleRule(t *testing.T) {
	ruleColor := s.RGB(220, 40, 40)
	bgColor := s.RGB(255, 255, 255)

	mdTheme := &markdown.Theme{
		FontSize:   14,
		LineHeight: 1.5,
		Text:       s.RGB(20, 20, 20),
		Rule:       ruleColor,
	}
	mdOpts := markdown.Options{
		Theme: mdTheme,
		Block: markdownThematicBreakBlock(ruleColor),
	}

	rgba := ui.Render(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(bgColor),
			s.Padding(12),
		).Children(func() {
			mdEl := markdown.View("上文内容\n\n---\n\n下文内容", &mdOpts)
			mdEl.Style(s.Width(s.Fill))
		})
	}, 320, 180, 1.0)

	if rgba == nil {
		t.Fatalf("ui.Render returned nil")
	}

	// Count pixels matching the red horizontal rule across the canvas width.
	b := rgba.Bounds()
	maxRuleRowWidth := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowPixels := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			off := y*rgba.Stride + x*4
			r, g, bl := rgba.Pix[off], rgba.Pix[off+1], rgba.Pix[off+2]
			if r > 180 && g < 80 && bl < 80 {
				rowPixels++
			}
		}
		if rowPixels > maxRuleRowWidth {
			maxRuleRowWidth = rowPixels
		}
	}

	if maxRuleRowWidth < 200 {
		t.Fatalf("expected horizontal rule to span at least 200px, got %dpx", maxRuleRowWidth)
	}
}
