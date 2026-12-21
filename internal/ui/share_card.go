package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"rememos/internal/memos"
)

// shareTheme defines one curated visual preset for exporting a memo as a shareable PNG card.
type shareTheme struct {
	ID         string
	Name       string
	OuterFrom  s.Color
	OuterTo    s.Color
	CardBg     s.Color
	CardBorder s.Color
	Text       s.Color
	Muted      s.Color
	Accent     s.Color
	TagBg      s.Color
	TagText    s.Color
	CodeBg     s.Color
	CodeBlock  s.Color
	QuoteBar   s.Color
	Swatch     s.Color
}

var shareThemes = []shareTheme{
	{
		ID:         "minimal",
		Name:       "简约白卡",
		OuterFrom:  s.Hex("#F1EFEA"),
		OuterTo:    s.Hex("#E3DFD6"),
		CardBg:     s.Hex("#FFFFFF"),
		CardBorder: s.Hex("#E7E4DC"),
		Text:       s.Hex("#1F1F1D"),
		Muted:      s.Hex("#73716A"),
		Accent:     s.Hex("#5B82B8"),
		TagBg:      s.Hex("#E6EFF9"),
		TagText:    s.Hex("#3B679E"),
		CodeBg:     s.Hex("#F3F1EC"),
		CodeBlock:  s.Hex("#F7F6F1"),
		QuoteBar:   s.Hex("#C9C4B8"),
		Swatch:     s.Hex("#FFFFFF"),
	},
	{
		ID:         "paper",
		Name:       "暖纸书摘",
		OuterFrom:  s.Hex("#F2E8D5"),
		OuterTo:    s.Hex("#E4D4B7"),
		CardBg:     s.Hex("#FCF8EE"),
		CardBorder: s.Hex("#E5D9C3"),
		Text:       s.Hex("#2D241B"),
		Muted:      s.Hex("#7F6F5B"),
		Accent:     s.Hex("#A05A3C"),
		TagBg:      s.Hex("#F1E4D1"),
		TagText:    s.Hex("#8A4C32"),
		CodeBg:     s.Hex("#F2E9D8"),
		CodeBlock:  s.Hex("#F5EEE0"),
		QuoteBar:   s.Hex("#C9AD88"),
		Swatch:     s.Hex("#F2E8D5"),
	},
	{
		ID:         "midnight",
		Name:       "暗夜极客",
		OuterFrom:  s.Hex("#0F172A"),
		OuterTo:    s.Hex("#1E293B"),
		CardBg:     s.Hex("#161D2C"),
		CardBorder: s.Hex("#2B364C"),
		Text:       s.Hex("#F1F5F9"),
		Muted:      s.Hex("#94A3B8"),
		Accent:     s.Hex("#60A5FA"),
		TagBg:      s.Hex("#1E3049"),
		TagText:    s.Hex("#93C5FD"),
		CodeBg:     s.Hex("#1F293C"),
		CodeBlock:  s.Hex("#111724"),
		QuoteBar:   s.Hex("#475569"),
		Swatch:     s.Hex("#1E293B"),
	},
	{
		ID:         "forest",
		Name:       "翠林薄雾",
		OuterFrom:  s.Hex("#D8EFE5"),
		OuterTo:    s.Hex("#B6DBCD"),
		CardBg:     s.Hex("#FFFFFF"),
		CardBorder: s.Hex("#D4E7DE"),
		Text:       s.Hex("#1B2B24"),
		Muted:      s.Hex("#5B756A"),
		Accent:     s.Hex("#2A7B5F"),
		TagBg:      s.Hex("#E3F3EC"),
		TagText:    s.Hex("#246B52"),
		CodeBg:     s.Hex("#EFF7F3"),
		CodeBlock:  s.Hex("#F4FAF7"),
		QuoteBar:   s.Hex("#9AC9B6"),
		Swatch:     s.Hex("#B6DBCD"),
	},
	{
		ID:         "sunset",
		Name:       "晨曦暖橘",
		OuterFrom:  s.Hex("#FDE2C8"),
		OuterTo:    s.Hex("#F7C2B4"),
		CardBg:     s.Hex("#FFFFFF"),
		CardBorder: s.Hex("#F2D9CE"),
		Text:       s.Hex("#2A1F1B"),
		Muted:      s.Hex("#826A61"),
		Accent:     s.Hex("#C85A32"),
		TagBg:      s.Hex("#FCEBE3"),
		TagText:    s.Hex("#B44E29"),
		CodeBg:     s.Hex("#FAF1EC"),
		CodeBlock:  s.Hex("#FCF6F2"),
		QuoteBar:   s.Hex("#E8AE98"),
		Swatch:     s.Hex("#F7C2B4"),
	},
	{
		ID:         "lavender",
		Name:       "暮色紫罗",
		OuterFrom:  s.Hex("#E5E3FA"),
		OuterTo:    s.Hex("#D1C4F4"),
		CardBg:     s.Hex("#FFFFFF"),
		CardBorder: s.Hex("#DFD8F5"),
		Text:       s.Hex("#221E33"),
		Muted:      s.Hex("#6C6684"),
		Accent:     s.Hex("#6D54B5"),
		TagBg:      s.Hex("#EFEBF9"),
		TagText:    s.Hex("#5B43A0"),
		CodeBg:     s.Hex("#F4F2FA"),
		CodeBlock:  s.Hex("#F8F6FC"),
		QuoteBar:   s.Hex("#B8A9E0"),
		Swatch:     s.Hex("#D1C4F4"),
	},
}

func shareThemeByID(id string) shareTheme {
	for _, th := range shareThemes {
		if th.ID == id {
			return th
		}
	}
	return shareThemes[0]
}

type shareCardOptions struct {
	ShowDate       bool
	ShowTags       bool
	ShowWatermark  bool
	AuthorName     string
	NoteFontSize   int
	NoteFontFamily string
	CodeFontFamily string
	PreserveBreak  bool
}

// OpenShareModal opens the share-as-image preview & export dialog for a memo.
func (a *AppState) OpenShareModal(m memos.Memo) {
	cp := m
	a.ShareMemo.Set(&cp)
}

// CloseShareModal closes the share-as-image dialog.
func (a *AppState) CloseShareModal() {
	a.ShareMemo.Set(nil)
}

func (a *AppState) currentShareOptions() shareCardOptions {
	author := "ReMemos"
	if u := a.User.Peek(); u != nil {
		if strings.TrimSpace(u.DisplayName) != "" {
			author = strings.TrimSpace(u.DisplayName)
		} else if strings.TrimSpace(u.Username) != "" {
			author = "@" + strings.TrimSpace(u.Username)
		}
	}
	noteSize := a.NoteFontSize.Peek()
	if noteSize < 13 {
		noteSize = 14
	}
	return shareCardOptions{
		ShowDate:       a.ShareShowDate.Peek(),
		ShowTags:       a.ShareShowTags.Peek(),
		ShowWatermark:  a.ShareShowWatermark.Peek(),
		AuthorName:     author,
		NoteFontSize:   noteSize,
		NoteFontFamily: a.NoteFontFamily.Peek(),
		CodeFontFamily: a.CodeFontFamily.Peek(),
		PreserveBreak:  a.PreserveBreaks.Peek(),
	}
}

func (a *AppState) shareAttachmentBitmaps(m memos.Memo) []*ui.Bitmap {
	client := a.clientFrom(a.Config.Peek())
	var out []*ui.Bitmap
	for _, att := range m.Attachments {
		if !att.IsImage() {
			continue
		}
		if url := client.AttachmentURL(att); url != "" {
			if bmp := a.AttachmentBitmap(url); bmp != nil {
				out = append(out, bmp)
			}
		}
	}
	return out
}

// buildShareCardPNG renders the memo share card offscreen at 2x Retina resolution and encodes PNG.
func buildShareCardPNG(m memos.Memo, theme shareTheme, opts shareCardOptions, images []*ui.Bitmap, loadImg func(string) (ui.ImageSource, error)) ([]byte, error) {
	const cardWidth = 560
	const maxCanvasHeight = 4200
	const scale = float32(2.0)
	const sentinelR, sentinelG, sentinelB = uint8(255), uint8(0), uint8(254)

	rgba := ui.Render(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(s.RGB(sentinelR, sentinelG, sentinelB)),
			s.Align(s.Stretch),
			s.Justify(s.Start),
		).Children(func() {
			renderShareCardGraphic(m, theme, opts, images, loadImg, 0)
		})
	}, cardWidth, maxCanvasHeight, scale)

	cropped := cropBottomSentinel(rgba, sentinelR, sentinelG, sentinelB)
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// cropBottomSentinel trims the unused sentinel backdrop below the rendered card.
func cropBottomSentinel(img *image.RGBA, sr, sg, sb uint8) image.Image {
	if img == nil {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return img
	}
	lastY := 0
	for y := h - 1; y >= 0; y-- {
		rowStart := y * img.Stride
		hasCardPixel := false
		for x := 0; x < w; x++ {
			off := rowStart + x*4
			if img.Pix[off] != sr || img.Pix[off+1] != sg || img.Pix[off+2] != sb {
				hasCardPixel = true
				break
			}
		}
		if hasCardPixel {
			lastY = y
			break
		}
	}
	if lastY <= 0 {
		return img
	}
	return img.SubImage(image.Rect(0, 0, w, lastY+1))
}

func renderShareCardGraphic(m memos.Memo, theme shareTheme, opts shareCardOptions, images []*ui.Bitmap, loadImg func(string) (ui.ImageSource, error), outerRadius float32) {
	outerGrad := ui.LinearGradient{
		From:  theme.OuterFrom,
		To:    theme.OuterTo,
		Angle: 135,
	}
	tags := memos.ExtractTags(m)
	dateText := ""
	if !m.Timestamp().IsZero() {
		dateText = m.Timestamp().Local().Format("2006-01-02 15:04")
	}
	wordCount := utf8.RuneCountInString(strings.TrimSpace(m.Content))

	mdTheme := &markdown.Theme{
		Font:                opts.NoteFontFamily,
		CodeFont:            opts.CodeFontFamily,
		FontSize:            float32(opts.NoteFontSize),
		LineHeight:          1.68,
		Text:                theme.Text,
		Muted:               theme.Muted,
		Link:                theme.Accent,
		Strong:              theme.Text,
		Code:                theme.Text,
		CodeBackground:      theme.CodeBg,
		CodeBlockBackground: theme.CodeBlock,
		CodeBlockBorder:     theme.CardBorder,
		Rule:                theme.CardBorder,
		QuoteBar:            theme.QuoteBar,
		QuoteText:           theme.Muted,
		TableBorder:         theme.CardBorder,
		Checkbox:            theme.Accent,
	}
	mdOpts := markdown.Options{
		Theme:              mdTheme,
		PreserveLineBreaks: opts.PreserveBreak,
		LoadImage:          loadImg,
		Block:              markdownThematicBreakBlock(theme.CardBorder),
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(28),
		s.Radius(outerRadius),
		ui.GradientFill(outerGrad),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.CardBg),
			s.BorderWidth(1),
			s.BorderColor(theme.CardBorder),
			s.Radius(14),
			s.Padding(24, 26),
			s.Gap(14),
		).Children(func() {
			if opts.ShowDate && dateText != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(4), s.Height(14), s.Radius(999), s.Background(theme.Accent))
						ui.Text(dateText).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Muted))
					})
					if m.Pinned {
						ui.Text("置顶").Style(
							s.FontSize(10),
							s.Padding(2, 7),
							s.Radius(999),
							s.Background(theme.TagBg),
							s.TextColor(theme.TagText),
						)
					}
				})
			}

			mdEl := markdown.View(m.Content, &mdOpts)
			mdEl.Style(s.Width(s.Fill), s.MinWidth(0))

			if len(images) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					for i, bmp := range images {
						if i >= 4 {
							break
						}
						tileH := float32(180)
						tileW := s.Fill
						if len(images) >= 2 {
							tileH = 140
							tileW = 216
						}
						ui.Box().Style(
							s.Width(tileW),
							s.Height(tileH),
							s.Radius(10),
							s.Overflow(s.Clip),
							s.BorderWidth(1),
							s.BorderColor(theme.CardBorder),
						).Children(func() {
							ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
						})
					}
				})
			}

			if opts.ShowTags && len(tags) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, t := range tags {
						ui.Text("#"+t).Style(
							s.FontSize(12),
							s.Padding(3, 9),
							s.Radius(999),
							s.Background(theme.TagBg),
							s.TextColor(theme.TagText),
						)
					}
				})
			}

			if opts.ShowWatermark {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.CardBorder))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(opts.AuthorName).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Muted))
						ui.Text("·").Style(s.FontSize(12), s.TextColor(theme.Muted))
						ui.Text("ReMemos").Style(s.FontSize(11), s.TextColor(theme.Muted))
					})
					ui.Text(fmt.Sprintf("%d 字", wordCount)).Style(s.FontSize(11), s.TextColor(theme.Muted))
				})
			}
		})
	})
}

// CopyShareImage renders the current share card to PNG and places it directly on the system clipboard.
func (a *AppState) CopyShareImage() {
	mp := a.ShareMemo.Peek()
	if mp == nil || a.ShareExportBusy.Peek() {
		return
	}
	m := *mp
	theme := shareThemeByID(a.ShareThemeID.Peek())
	opts := a.currentShareOptions()
	images := a.shareAttachmentBitmaps(m)

	a.ShareExportBusy.Set(true)
	pngBytes, err := buildShareCardPNG(m, theme, opts, images, a.LoadMarkdownImage)
	a.ShareExportBusy.Set(false)
	if err != nil {
		a.showError("生成分享图片失败: " + err.Error())
		return
	}
	if err := mygo.Clipboard.WriteImage(pngBytes); err != nil {
		a.showError("复制到剪贴板失败: " + err.Error())
		return
	}
	a.Toast("已复制分享图片到剪贴板")
}

// SaveShareImage renders the current share card to PNG, opens a native save dialog, and optionally copies to clipboard.
func (a *AppState) SaveShareImage(alsoCopy bool) {
	mp := a.ShareMemo.Peek()
	if mp == nil || a.ShareExportBusy.Peek() {
		return
	}
	m := *mp
	theme := shareThemeByID(a.ShareThemeID.Peek())
	opts := a.currentShareOptions()
	images := a.shareAttachmentBitmaps(m)

	a.ShareExportBusy.Set(true)
	pngBytes, err := buildShareCardPNG(m, theme, opts, images, a.LoadMarkdownImage)
	if err != nil {
		a.ShareExportBusy.Set(false)
		a.showError("生成分享图片失败: " + err.Error())
		return
	}

	ts := time.Now().Format("20060102-150405")
	if !m.Timestamp().IsZero() {
		ts = m.Timestamp().Local().Format("20060102-150405")
	}
	defaultName := fmt.Sprintf("rememos-%s-%s.png", theme.ID, ts)

	a.runAsync("保存分享图片", func() {
		defer a.post(func() { a.ShareExportBusy.Set(false) })
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "保存笔记分享图片",
			DefaultPath: defaultName,
			Filters: []mygo.FileFilter{
				{Name: "PNG 图片", Extensions: []string{"png"}},
			},
		})
		if err != nil {
			a.post(func() { a.showError("打开保存对话框失败: " + err.Error()) })
			return
		}
		if strings.TrimSpace(savePath) == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(savePath), ".png") {
			savePath += ".png"
		}
		if err := os.WriteFile(savePath, pngBytes, 0o644); err != nil {
			a.post(func() { a.showError("写入图片文件失败: " + err.Error()) })
			return
		}
		var clipErr error
		if alsoCopy {
			clipErr = mygo.Clipboard.WriteImage(pngBytes)
		}
		a.post(func() {
			if alsoCopy && clipErr == nil {
				a.Toast("图片已保存并复制到剪贴板")
			} else if alsoCopy && clipErr != nil {
				a.Toast("图片已保存（复制到剪贴板失败）")
			} else {
				a.Toast("分享图片已保存")
			}
		})
	})
}

// renderShareModal displays the themed share-card preview and export controls.
func renderShareModal(state *AppState) {
	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(0),
			s.Background(s.RGBA(20, 20, 19, 0.48)),
		).Label("关闭分享预览").OnClick(func() {
			state.CloseShareModal()
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(24, 32),
		).Children(func() {
			card := ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(760),
				s.Height(s.Fill),
				s.MaxHeight(780),
				s.Background(colorCard),
				s.BorderWidth(1),
				s.BorderColor(colorBorder),
				s.Radius(14),
				s.Padding(18, 22),
				s.Gap(12),
			)
			card.OnPointer(func(ui.PointerEvent) {})
			card.Children(func() {
				ui.Dynamic(func() {
					mp := state.ShareMemo.Get()
					if mp == nil {
						return
					}
					m := *mp
					uiSize := float32(state.UIFontSize.Get())
					metaSize := uiSize - 1
					if metaSize < 11 {
						metaSize = 11
					}
					themeID := state.ShareThemeID.Get()
					theme := shareThemeByID(themeID)
					showDate := state.ShareShowDate.Get()
					showTags := state.ShareShowTags.Get()
					showWatermark := state.ShareShowWatermark.Get()
					busy := state.ShareExportBusy.Get()
					opts := shareCardOptions{
						ShowDate:       showDate,
						ShowTags:       showTags,
						ShowWatermark:  showWatermark,
						AuthorName:     state.currentShareOptions().AuthorName,
						NoteFontSize:   state.NoteFontSize.Get(),
						NoteFontFamily: state.NoteFontFamily.Get(),
						CodeFontFamily: state.CodeFontFamily.Get(),
						PreserveBreak:  state.PreserveBreaks.Get(),
					}
					images := state.shareAttachmentBitmaps(m)

					// Header
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(iconShare).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
							ui.Text("分享笔记为图片").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
						})
						ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("关闭").Tooltip("关闭 (Esc)").OnClick(func() {
							state.CloseShareModal()
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
						})
					})

					// Theme preset selector + display toggles
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
						for _, th := range shareThemes {
							preset := th
							selected := preset.ID == theme.ID
							borderCol := colorBorder
							bg := colorSubtleBg
							fg := colorTextMuted
							if selected {
								borderCol = colorAccent
								bg = colorTagBg
								fg = colorTagText
							}
							ui.ButtonBase().Style(
								s.Gap(6),
								s.Padding(5, 10),
								s.Radius(8),
								s.Align(s.Center),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(borderCol),
								s.TextColor(fg),
								s.Hover(s.BorderColor(colorBorderHover), s.TextColor(colorText)),
							).OnClick(func() {
								state.ShareThemeID.Set(preset.ID)
							}).Children(func() {
								ui.Box().Style(
									s.Width(12),
									s.Height(12),
									s.Radius(999),
									s.Background(preset.Swatch),
									s.BorderWidth(1),
									s.BorderColor(colorBorderHover),
								)
								ui.Text(preset.Name).Style(s.FontSize(metaSize), s.FontWeight(s.Medium))
							})
						}
					})

					// Option pills (Date / Tags / Watermark)
					togglePill := func(label string, active bool, onToggle func()) {
						bg := colorSubtleBg
						fg := colorTextMuted
						border := colorBorder
						if active {
							bg = colorCard
							fg = colorText
							border = colorBorderHover
						}
						ui.ButtonBase().Style(
							s.Gap(5),
							s.Padding(3, 9),
							s.Radius(7),
							s.Align(s.Center),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(border),
							s.TextColor(fg),
						).OnClick(onToggle).Children(func() {
							mark := "○"
							if active {
								mark = "✓"
							}
							ui.Text(mark).Style(s.FontSize(metaSize - 1))
							ui.Text(label).Style(s.FontSize(metaSize))
						})
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("卡片元素").Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
						togglePill("显示时间", showDate, func() { state.ShareShowDate.Set(!state.ShareShowDate.Peek()) })
						togglePill("显示标签", showTags, func() { state.ShareShowTags.Set(!state.ShareShowTags.Peek()) })
						togglePill("显示落款与字数", showWatermark, func() { state.ShareShowWatermark.Set(!state.ShareShowWatermark.Peek()) })
					})

					// Live scrollable WYSIWYG preview stage
					ui.ScrollView().Style(
						s.Grow(1),
						s.Width(s.Fill),
						s.Radius(12),
						s.Background(colorCanvas),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(18, 20)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560)).Children(func() {
								renderShareCardGraphic(m, theme, opts, images, state.LoadMarkdownImage, 16)
							})
						})
					})

					// Footer action buttons: Copy, Save PNG, Save & Copy
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
						ui.Text("2× 高清 PNG 导出").Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							copyLbl := "复制到剪贴板"
							saveLbl := "保存图片"
							bothLbl := "保存并复制"
							if busy {
								copyLbl = "导出中..."
								saveLbl = "导出中..."
								bothLbl = "导出中..."
							}
							ui.ButtonBase().Style(styleSecondaryButton, s.Gap(5), s.Align(s.Center)).OnClick(func() {
								state.CopyShareImage()
							}).Children(func() {
								ui.Icon(iconCopy).Style(s.Width(13), s.Height(13))
								ui.Text(copyLbl).Style(s.FontSize(metaSize))
							})
							ui.ButtonBase().Style(styleSecondaryButton, s.Gap(5), s.Align(s.Center)).OnClick(func() {
								state.SaveShareImage(false)
							}).Children(func() {
								ui.Icon(iconDownload).Style(s.Width(13), s.Height(13))
								ui.Text(saveLbl).Style(s.FontSize(metaSize))
							})
							ui.ButtonBase().Style(styleAccentButton, s.Gap(5), s.Align(s.Center)).OnClick(func() {
								state.SaveShareImage(true)
							}).Children(func() {
								ui.Icon(iconShare).Style(s.Width(13), s.Height(13))
								ui.Text(bothLbl).Style(s.FontSize(metaSize))
							})
						})
					})
				})
			})
		})
	})
}
