package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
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
		menu.Item("展开阅读视图").OnClick(func() {
			state.OpenReadingView(m)
		})
		menu.Item("分享为图片").OnClick(func() {
			state.OpenShareModal(m)
		})
		menu.Item("AI 推荐标签").OnClick(func() {
			mm := m
			state.RequestAITagSuggestions(&mm)
		})
		menu.Separator()
		pinLabel := "置顶笔记"
		if m.Pinned {
			pinLabel = "取消置顶"
		}
		menu.Item(pinLabel).OnClick(func() { state.TogglePin(m) })
		menu.Item("编辑").OnClick(func() {
			state.OpenFocusEdit(m)
		})
		menu.Item("批量选择此笔记").OnClick(func() {
			state.EnterBatchMode(m.Name)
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

// buildMarkdownTheme creates a Memos-aligned markdown theme respecting live NoteFontSize & font families.
func buildMarkdownTheme(noteSize int, noteFont, codeFont string) *markdown.Theme {
	return &markdown.Theme{
		Font:                noteFont,
		CodeFont:            codeFont,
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

// markdownThematicBreakBlock fixes MyGo's default ThematicBreak renderer whose 1px rule Box
// lacked style.Width(style.Fill) and collapsed to 0px width.
func markdownThematicBreakBlock(ruleColor s.Color) func(*parser.Document, int) bool {
	return func(d *parser.Document, i int) bool {
		if d.Block(i).Kind != parser.ThematicBreak {
			return false
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(ruleColor))
		})
		return true
	}
}

// buildMarkdownOptions builds unified markdown.Options with custom fonts and the horizontal-rule fix.
func buildMarkdownOptions(state *AppState, noteSize int, onTask func(int, bool)) markdown.Options {
	noteFont := state.NoteFontFamily.Get()
	codeFont := state.CodeFontFamily.Get()
	return markdown.Options{
		Theme:              buildMarkdownTheme(noteSize, noteFont, codeFont),
		PreserveLineBreaks: state.PreserveBreaks.Get(),
		LoadImage:          state.LoadMarkdownImage,
		OnTask:             onTask,
		Block:              markdownThematicBreakBlock(colorBorder),
	}
}

func buildPolishMenu(state *AppState) func(*ui.Menu) {
	return func(menu *ui.Menu) {
		presets := state.Config.Peek().AI.EffectivePolishPresets()
		for _, p := range presets {
			preset := p
			menu.Item(preset.Name).OnClick(func() {
				state.PolishActiveDraft(preset)
			})
		}
		menu.Separator()
		menu.Item("管理润色预设...").OnClick(func() {
			state.OpenSettings(TabAI)
		})
	}
}

// estimateMemoBodyHeight estimates the rendered height of a memo's Markdown body
// so long memos auto-collapse cleanly when exceeding the configured CollapseHeight threshold.
func estimateMemoBodyHeight(content string, noteSize, cols int) int {
	if strings.TrimSpace(content) == "" {
		return 0
	}
	charsPerLine := 44
	if cols == 2 {
		charsPerLine = 26
	} else if cols >= 3 {
		charsPerLine = 18
	}
	lineH := float64(noteSize) * 1.68
	total := 0.0
	for _, rawLine := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			total += lineH * 0.55
			continue
		}
		// Inline markdown images take substantial vertical space
		if strings.Contains(trimmed, "![") && strings.Contains(trimmed, "](") {
			total += 220
			continue
		}
		n := utf8.RuneCountInString(trimmed)
		wrapped := (n + charsPerLine - 1) / charsPerLine
		if wrapped < 1 {
			wrapped = 1
		}
		mult := 1.0
		if strings.HasPrefix(trimmed, "#") {
			mult = 1.35
		}
		total += float64(wrapped) * lineH * mult
	}
	return int(total)
}

// renderMemoCard draws one authentic Memos 26.10+ card with formatted date header,
// live-sized Markdown body (with configurable auto-collapse & floating reading view),
// constrained inline images, smart asymmetric image grid, and soft blue #tag pills.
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
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		if state.BatchMode.Peek() {
			state.ToggleBatchSelect(m.Name)
			return
		}
		if ev.Clicks >= 2 && state.EditingMemoID.Peek() != m.Name {
			state.OpenFocusEdit(m)
		}
	}

	card := ui.Column().Style(
		styleCard,
		s.MinWidth(0),
		s.Overflow(s.Clip),
		s.Hover(s.BorderColor(colorBorderHover)),
	)
	card.ContextMenu(menuBuilder)
	card.OnPointer(enterEditOnDoubleClick)
	card.Children(func() {
		// Header: batch checkbox (when in batch mode) + date label + pin/visibility indicators + actions
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				metaSize := uiSize - 1
				if metaSize < 11 {
					metaSize = 11
				}
				batchMode := state.BatchMode.Get()
				selected := batchMode && state.BatchSelected.Get()[m.Name]
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					if batchMode {
						cbBg := colorCanvas
						cbBorder := colorBorderHover
						if selected {
							cbBg = colorAccent
							cbBorder = colorAccent
						}
						ui.ButtonBase().Style(
							s.Width(18),
							s.Height(18),
							s.Radius(5),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(cbBg),
							s.BorderWidth(1.5),
							s.BorderColor(cbBorder),
						).Label("选择此笔记").OnClick(func() {
							state.ToggleBatchSelect(m.Name)
						}).Children(func() {
							if selected {
								ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(colorAccentText))
							}
						})
					}
					tEl := ui.Text(dateLabel).Style(s.FontSize(metaSize), s.TextColor(colorTextMuted))
					if fullTS != "" {
						tEl.Tooltip(fullTS)
					}
					if selected {
						ui.Text("已选").Style(
							s.FontSize(metaSize-1),
							s.FontWeight(s.Medium),
							s.Padding(1, 6),
							s.Radius(5),
							s.Background(colorTagBg),
							s.TextColor(colorTagText),
						)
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

			ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
				ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("分享为图片").Tooltip("将笔记导出为分享图片").OnClick(func() {
					state.OpenShareModal(m)
				}).Children(func() {
					ui.Icon(iconShare).Style(s.Width(13), s.Height(13))
				})
				ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("展开阅读视图").Tooltip("在悬浮阅读视图中打开").OnClick(func() {
					state.OpenReadingView(m)
				}).Children(func() {
					ui.Icon(iconMaximize).Style(s.Width(13), s.Height(13))
				})
				moreBtn := ui.ButtonBase().Style(styleIconButton).Label("更多操作").Tooltip("更多操作（双击卡片可快速编辑）").Children(func() {
					ui.Icon(iconMore).Style(s.Width(15), s.Height(15))
				})
				moreBtn.PopoverMenuButton(menuBuilder, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
				})
			})
		})

		// Body: inline multiline Markdown editor only when editing outside the floating Focus modal
		isEditing := func() bool { return state.EditingMemoID.Get() == m.Name && state.ReadingMemo.Get() == nil }
		ui.Show(isEditing, func() {
			ui.Dynamic(func() {
				edSize := float32(state.EditorFontSize.Get())
				edFont := state.EditorFontFamily.Get()
				uiSize := float32(state.UIFontSize.Get())
				formatBusy := state.AIFormatBusy.Get()
				actionLbl := state.AIActionLabel.Get()
				if actionLbl == "" {
					actionLbl = "排版"
				}
				hasUndo := state.AIFormatUndoText.Get() != "" && state.AIFormatUndoTarget.Get() == "edit"
				ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
					taStyle := []s.Attr{s.Width(s.Fill), s.FontSize(edSize)}
					if edFont != "" {
						taStyle = append(taStyle, s.Font(edFont))
					}
					ta := ui.TextArea(state.EditingDraft).
						Lines(3, 14).
						OnPaste(func(text string) bool { return handleEditorPaste(state, text) }).
						OnSubmit(func() { state.SaveEdit(m) })
					ta.Style(taStyle...)
					state.RegisterEditorTextArea(state.EditingDraft, ta)
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill), s.Wrap(true)).Children(func() {
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.ButtonBase().Style(styleGhostButton, s.Gap(4), s.Padding(3, 8), s.Align(s.Center)).
								Tooltip("AI 标签").
								OnClick(func() { state.RequestAITagSuggestions(nil) }).
								Children(func() {
									ui.Icon(iconSparkles).Style(s.Width(12), s.Height(12))
									ui.Text("AI 标签").Style(s.FontSize(uiSize - 1))
								})
							fmtLbl := "AI 排版"
							if formatBusy && actionLbl == "排版" {
								fmtLbl = "排版中..."
							}
							ui.ButtonBase().Style(styleGhostButton, s.Gap(4), s.Padding(3, 8), s.Align(s.Center)).
								Tooltip("AI 排版").
								OnClick(func() { state.OptimizeActiveDraftFormat() }).
								Children(func() {
									ui.Icon(iconWand).Style(s.Width(12), s.Height(12))
									ui.Text(fmtLbl).Style(s.FontSize(uiSize - 1))
								})
							polLbl := "AI 润色"
							if formatBusy && actionLbl == "润色" {
								polLbl = "润色中..."
							}
							polishBtn := ui.ButtonBase().Style(styleGhostButton, s.Gap(4), s.Padding(3, 8), s.Align(s.Center)).
								Tooltip("AI 润色").
								Children(func() {
									ui.Icon(iconFeather).Style(s.Width(12), s.Height(12))
									ui.Text(polLbl).Style(s.FontSize(uiSize - 1))
									ui.Icon(iconChevronDown).Style(s.Width(10), s.Height(10))
								})
							polishBtn.PopoverMenuButton(buildPolishMenu(state), ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{Align: s.Start},
							})
							if hasUndo {
								ui.Button("撤销"+actionLbl).Style(styleGhostButton, s.FontSize(uiSize-1), s.Padding(3, 7)).OnClick(func() {
									state.UndoAIFormat()
								})
							}
						})
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Button("取消").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
								state.EditingMemoID.Set("")
							})
							ui.Button("保存修改").Style(styleAccentButton, s.FontSize(uiSize)).OnClick(func() {
								state.SaveEdit(m)
							})
						})
					})
				})
			})
		}, func() {
			ui.Dynamic(func() {
				noteSize := state.NoteFontSize.Get()
				uiSize := float32(state.UIFontSize.Get())
				collapseH := state.CollapseHeight.Get()
				cols := state.TimelineCols.Get()
				expandedMap := state.ExpandedMemos.Get()
				isExpanded := expandedMap[m.Name]

				shouldCollapse := collapseH > 0 && estimateMemoBodyHeight(m.Content, noteSize, cols) > collapseH

				mdOpts := buildMarkdownOptions(state, noteSize, func(line int, checked bool) {
					state.ToggleTask(m, line, checked)
				})

				collapseBtnStyle := s.Of(
					s.Gap(4),
					s.Padding(4, 14),
					s.Radius(999),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(colorCard),
					s.BorderWidth(1),
					s.BorderColor(colorBorder),
					s.TextColor(colorTextMuted),
					s.Hover(s.Background(colorSubtleHover), s.BorderColor(colorBorderHover), s.TextColor(colorText)),
				)

				if shouldCollapse && !isExpanded {
					cardFade := s.Hex("#FFFFFF")
					if state.DarkMode.Get() {
						cardFade = s.Hex("#232320")
					}
					fadeMask := ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: s.RGB(0, 0, 0), At: 0},
							{Color: s.RGB(0, 0, 0), At: 0.64},
							{Color: s.Transparent, At: 1},
						},
					}
					bottomGradient := ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: cardFade.Alpha(0), At: 0},
							{Color: cardFade.Alpha(0.76), At: 0.48},
							{Color: cardFade, At: 0.86},
							{Color: cardFade, At: 1},
						},
					}

					ui.Box().Style(s.Direction(s.Stacked), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						clipped := ui.Column().Style(
							s.Width(s.Fill),
							s.MinWidth(0),
							s.MaxHeight(float32(collapseH)),
							s.Overflow(s.Clip),
						)
						clipped.Mask(ui.Mask{Image: fadeMask})
						clipped.Children(func() {
							mdEl := markdown.View(m.Content, &mdOpts)
							mdEl.Style(s.Width(s.Fill), s.MinWidth(0))
							mdEl.OnPointer(enterEditOnDoubleClick)
						})

						ui.Column().Style(
							s.Position(s.Absolute),
							s.Left(0),
							s.Right(0),
							s.Bottom(0),
							s.Height(72),
							ui.GradientFill(bottomGradient),
							s.Align(s.Center),
							s.Justify(s.End),
							s.Padding(0, 0, 2, 0),
						).Children(func() {
							ui.ButtonBase().Style(collapseBtnStyle).Label("展开全文").OnClick(func() {
								state.ToggleMemoExpanded(m.Name)
							}).Children(func() {
								ui.Text("展开").Style(s.FontSize(uiSize-1), s.FontWeight(s.Medium))
								ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12))
							})
						})
					})
				} else {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
						mdEl := markdown.View(m.Content, &mdOpts)
						mdEl.Style(s.Width(s.Fill), s.MinWidth(0))
						mdEl.OnPointer(enterEditOnDoubleClick)

						if shouldCollapse && isExpanded {
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
								ui.ButtonBase().Style(collapseBtnStyle).Label("收起全文").OnClick(func() {
									state.ToggleMemoExpanded(m.Name)
								}).Children(func() {
									ui.Text("收起").Style(s.FontSize(uiSize-1), s.FontWeight(s.Medium))
									ui.Icon(iconChevronUp).Style(s.Width(12), s.Height(12))
								})
							})
						}
					})
				}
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
		s.MinWidth(0),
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
		renderImageTile(state, client, imageAtts[0], s.Of(s.Width(s.Fill), s.MaxWidth(480), s.Height(240)), openIdx(0))
	case 2:
		ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			renderImageTile(state, client, imageAtts[0], s.Of(s.Grow(1), s.Basis(0), s.Height(190)), openIdx(0))
			renderImageTile(state, client, imageAtts[1], s.Of(s.Grow(1), s.Basis(0), s.Height(190)), openIdx(1))
		})
	case 3:
		// Asymmetric 3-image grid matching Memos web UI: 1 large left + 2 stacked right.
		ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			renderImageTile(state, client, imageAtts[0], s.Of(s.Grow(1.25), s.Basis(0), s.Height(258)), openIdx(0))
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8)).Children(func() {
				renderImageTile(state, client, imageAtts[1], s.Of(s.Width(s.Fill), s.Height(125)), openIdx(1))
				renderImageTile(state, client, imageAtts[2], s.Of(s.Width(s.Fill), s.Height(125)), openIdx(2))
			})
		})
	default:
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			for i, att := range imageAtts {
				renderImageTile(state, client, att, s.Of(s.Width(170), s.Height(130)), openIdx(i))
			}
		})
	}
}
