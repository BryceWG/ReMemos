package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"rememos/internal/memos"
)

func visibilityLabel(v memos.Visibility) string {
	switch v {
	case memos.VisibilityPublic:
		return "所有人可见"
	case memos.VisibilityProtected:
		return "登录用户可见"
	default:
		return "仅自己"
	}
}

func visibilityIcon(v memos.Visibility) *ui.SVG {
	switch v {
	case memos.VisibilityPublic:
		return iconGlobe
	case memos.VisibilityProtected:
		return iconUsers
	default:
		return iconLock
	}
}

func buildMemoMenu(state *AppState, m memos.Memo) func(menu *ui.Menu) {
	return func(menu *ui.Menu) {
		pinLabel := "置顶笔记"
		if m.Pinned {
			pinLabel = "取消置顶"
		}
		menu.Item(pinLabel).OnClick(func() { state.TogglePin(m) })
		menu.Item("编辑").OnClick(func() {
			state.EditingMemoID.Set(m.Name)
			state.EditingDraft.Set(m.Content)
		})
		menu.Separator()
		menu.Item("复制 Markdown").OnClick(func() {
			state.CopyText(m.Content, "已复制 Markdown 内容")
		})
		if link := state.clientFrom(state.Config.Peek()).MemoURL(m); link != "" {
			menu.Item("复制笔记链接").OnClick(func() {
				state.CopyText(link, "已复制笔记链接")
			})
			menu.Item("在浏览器中打开").OnClick(func() {
				_ = mygo.Shell.OpenExternal(link)
			})
		}
		menu.Separator()
		archLabel := "归档"
		if m.State == memos.StateArchived {
			archLabel = "恢复到全部笔记"
		}
		menu.Item(archLabel).OnClick(func() { state.ToggleArchive(m) })
		menu.Item("删除").Danger().OnClick(func() { state.Delete(m) })
	}
}

// buildMarkdownTheme creates a Memos-aligned markdown theme respecting live NoteFontSize.
func buildMarkdownTheme(noteSize int) *markdown.Theme {
	return &markdown.Theme{
		FontSize:            float32(noteSize),
		LineHeight:          1.62,
		Text:                colorText,
		Muted:               colorTextMuted,
		Link:                colorAccent,
		Strong:              colorText,
		Code:                colorText,
		CodeBackground:      colorCodeBg,
		CodeBlockBackground: colorCodeBlockBg,
		CodeBlockBorder:     colorBorder,
		Rule:                colorBorder,
		QuoteBar:            colorBorderHover,
		QuoteText:           colorTextMuted,
		TableBorder:         colorBorder,
		Checkbox:            colorAccent,
	}
}

// renderMemoCard draws one authentic Memos 26.10+ card with formatted date header,
// live-sized Markdown body, smart asymmetric image grid (opening in-app Lightbox), and soft blue #tag pills.
func renderMemoCard(state *AppState, m memos.Memo) {
	tags := memos.ExtractTags(m)
	dateLabel := memos.FormatMemoDate(m.Timestamp(), time.Now())
	fullTS := ""
	if !m.Timestamp().IsZero() {
		fullTS = m.Timestamp().Local().Format("2006-01-02 15:04:05")
	}

	var imageAtts []memos.Attachment
	var fileAtts []memos.Attachment
	for _, att := range m.Attachments {
		if att.IsImage() {
			imageAtts = append(imageAtts, att)
		} else {
			fileAtts = append(fileAtts, att)
		}
	}

	menuBuilder := buildMemoMenu(state, m)

	enterEditOnDoubleClick := func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 && state.EditingMemoID.Peek() != m.Name {
			state.EditingMemoID.Set(m.Name)
			state.EditingDraft.Set(m.Content)
		}
	}

	card := ui.Column().Style(
		styleCard,
		s.Hover(s.BorderColor(colorBorderHover)),
	)
	card.ContextMenu(menuBuilder)
	card.OnPointer(enterEditOnDoubleClick)
	card.Children(func() {
		// Header: date label + pin/visibility indicators + ⋯ menu
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				metaSize := uiSize - 1
				if metaSize < 11 {
					metaSize = 11
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					tEl := ui.Text(dateLabel).Style(s.FontSize(metaSize), s.TextColor(colorTextMuted))
					if fullTS != "" {
						tEl.Tooltip(fullTS)
					}
					if m.Visibility != memos.VisibilityPrivate {
						ui.Row().Style(
							s.Gap(4),
							s.Align(s.Center),
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(colorSubtleBg),
							s.TextColor(colorTextMuted),
						).Children(func() {
							ui.Icon(visibilityIcon(m.Visibility)).Style(s.Width(11), s.Height(11))
							ui.Text(visibilityLabel(m.Visibility)).Style(s.FontSize(metaSize - 1))
						})
					}
					if m.Pinned {
						ui.Row().Style(
							s.Gap(3),
							s.Align(s.Center),
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(colorTagBg),
							s.TextColor(colorTagText),
						).Children(func() {
							ui.Icon(iconPin).Style(s.Width(11), s.Height(11))
							ui.Text("置顶").Style(s.FontSize(metaSize - 1))
						})
					}
				})
			})

			moreBtn := ui.ButtonBase().Style(styleIconButton).Label("更多操作").Tooltip("更多操作（双击卡片可快速编辑）").Children(func() {
				ui.Icon(iconMore).Style(s.Width(15), s.Height(15))
			})
			moreBtn.PopoverMenuButton(menuBuilder, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Align: s.End},
			})
		})

		// Body: inline multiline Markdown editor when editing, otherwise live-sized Markdown view
		isEditing := func() bool { return state.EditingMemoID.Get() == m.Name }
		ui.Show(isEditing, func() {
			ui.Dynamic(func() {
				edSize := float32(state.EditorFontSize.Get())
				ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					ui.TextArea(state.EditingDraft).
						Lines(3, 14).
						OnSubmit(func() { state.SaveEdit(m) }).
						Style(s.Width(s.Fill), s.FontSize(edSize))
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill)).Children(func() {
						ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyEnter)+" 保存 · Esc 取消").Style(s.FontSize(11), s.TextColor(colorTextFaint))
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Button("取消").Style(styleGhostButton, s.FontSize(float32(state.UIFontSize.Get()))).OnClick(func() {
								state.EditingMemoID.Set("")
							})
							ui.Button("保存修改").Style(styleAccentButton, s.FontSize(float32(state.UIFontSize.Get()))).OnClick(func() {
								state.SaveEdit(m)
							})
						})
					})
				})
			})
		}, func() {
			ui.Dynamic(func() {
				noteSize := state.NoteFontSize.Get()
				preserve := state.PreserveBreaks.Get()
				mdOpts := markdown.Options{
					Theme:              buildMarkdownTheme(noteSize),
					PreserveLineBreaks: preserve,
					LoadImage:          state.LoadMarkdownImage,
					OnTask: func(line int, checked bool) {
						state.ToggleTask(m, line, checked)
					},
				}
				mdEl := markdown.View(m.Content, &mdOpts)
				mdEl.OnPointer(enterEditOnDoubleClick)
			})
		})

		// Smart image attachment grid (opens in-app Lightbox on click)
		if len(imageAtts) > 0 {
			renderImageAttachmentGrid(state, imageAtts)
		}

		// Non-image file attachments
		if len(fileAtts) > 0 {
			client := state.clientFrom(state.Config.Peek())
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, att := range fileAtts {
					a := att
					attURL := client.AttachmentURL(a)
					ui.ButtonBase().Style(
						s.Gap(5),
						s.Padding(4, 10),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(colorSubtleBg),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(colorText),
						s.Hover(s.Background(colorSubtleHover)),
					).OnClick(func() {
						if attURL != "" {
							_ = mygo.Shell.OpenExternal(attURL)
						}
					}).Children(func() {
						ui.Icon(iconPaperclip).Style(s.Width(12), s.Height(12), s.TextColor(colorTextMuted))
						ui.Text(fmt.Sprintf("%s", a.Filename)).Style(s.FontSize(12))
					})
				}
			})
		}

		// Soft pale-blue #tag pills
		if len(tags) > 0 {
			ui.Dynamic(func() {
				tagFont := float32(state.UIFontSize.Get() - 1)
				if tagFont < 11 {
					tagFont = 11
				}
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, tag := range tags {
						t := tag
						ui.Button("#"+t).Style(stylePillButton, s.FontSize(tagFont)).OnClick(func() {
							state.SelectTag(t)
						})
					}
				})
			})
		}
	})
}

// renderImageTile binds ui.Image to a dedicated per-URL bitmap signal (zero cross-tile invalidation
// or LRU eviction reload loops) and opens the native in-app Lightbox when clicked.
func renderImageTile(state *AppState, client *memos.Client, a memos.Attachment, tileStyle s.Attr, onClick func()) {
	attURL := client.AttachmentURL(a)
	sig := state.ThumbSignal(attURL)
	state.EnsureThumbnail(attURL)

	tile := ui.ButtonBase().Style(
		tileStyle,
		s.Radius(8),
		s.Overflow(s.Clip),
		s.Background(colorSubtleBg),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.BorderColor(colorAccent)),
	).Label(a.Filename).Tooltip("点击预览大图: " + a.Filename).OnClick(onClick)
	tile.OnHover(func(hovering bool) {
		if hovering && sig.Peek() == nil {
			state.EnsureThumbnail(attURL)
		}
	})
	tile.Children(func() {
		ui.Image(func() ui.ImageSource {
			if bmp := sig.Get(); bmp != nil {
				return bmp
			}
			return iconImage
		}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func renderImageAttachmentGrid(state *AppState, imageAtts []memos.Attachment) {
	client := state.clientFrom(state.Config.Peek())
	openIdx := func(i int) func() {
		return func() { state.OpenLightbox(imageAtts, i) }
	}
	switch len(imageAtts) {
	case 1:
		renderImageTile(state, client, imageAtts[0], s.Of(s.Width(s.Fill), s.MaxWidth(480), s.Height(260)), openIdx(0))
	case 2:
		ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			renderImageTile(state, client, imageAtts[0], s.Of(s.Grow(1), s.Height(200)), openIdx(0))
			renderImageTile(state, client, imageAtts[1], s.Of(s.Grow(1), s.Height(200)), openIdx(1))
		})
	case 3:
		// Asymmetric 3-image grid matching Memos web UI: 1 large left + 2 stacked right.
		ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			renderImageTile(state, client, imageAtts[0], s.Of(s.Grow(1.25), s.Height(268)), openIdx(0))
			ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
				renderImageTile(state, client, imageAtts[1], s.Of(s.Width(s.Fill), s.Height(130)), openIdx(1))
				renderImageTile(state, client, imageAtts[2], s.Of(s.Width(s.Fill), s.Height(130)), openIdx(2))
			})
		})
	default:
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			for i, att := range imageAtts {
				renderImageTile(state, client, att, s.Of(s.Width(210), s.Height(150)), openIdx(i))
			}
		})
	}
}
