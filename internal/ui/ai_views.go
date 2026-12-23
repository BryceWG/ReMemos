package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"rememos/internal/ai"
	"rememos/internal/config"
	"rememos/internal/memos"
)

// renderReadingOverlay displays a centered floating modal for both comfortable reading
// and full-featured Focus Mode editing of an existing memo (matching the top composer's Focus Mode).
func renderReadingOverlay(state *AppState) {
	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		// Dimmed clickable backdrop
		ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(0),
			s.Background(s.RGBA(20, 20, 19, 0.45)),
		).Label("关闭聚焦视图").OnClick(func() {
			state.CloseReadingView()
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28, 36),
		).Children(func() {
			ui.Dynamic(func() {
				mp := state.ReadingMemo.Get()
				if mp == nil {
					return
				}
				m := *mp
				isEditing := state.EditingMemoID.Get() == m.Name
				dateLabel := memos.FormatMemoDate(m.Timestamp(), time.Now())
				fullTS := ""
				if !m.Timestamp().IsZero() {
					fullTS = m.Timestamp().Local().Format("2006-01-02 15:04:05")
				}

				maxW := float32(840)
				if isEditing {
					maxW = 920
				}

				card := ui.Column().Style(
					s.Width(s.Fill),
					s.MaxWidth(maxW),
					s.Height(s.Fill),
					s.MaxHeight(760),
					s.Background(colorCard),
					s.BorderWidth(1),
					s.BorderColor(colorBorder),
					s.Radius(14),
					s.Padding(18, 24),
					s.Gap(12),
				)
				card.OnPointer(func(ui.PointerEvent) {})
				card.Children(func() {
					if isEditing {
						renderReadingEditMode(state, m, dateLabel, fullTS)
						return
					}
					renderReadingViewMode(state, m, dateLabel, fullTS)
				})
			})
		})
	})
}

func renderReadingViewMode(state *AppState, m memos.Memo, dateLabel, fullTS string) {
	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		noteSize := state.NoteFontSize.Get()
		tags := memos.ExtractTags(m)
		var imageAtts []memos.Attachment
		var fileAtts []memos.Attachment
		for _, att := range m.Attachments {
			if att.IsImage() {
				imageAtts = append(imageAtts, att)
			} else {
				fileAtts = append(fileAtts, att)
			}
		}

		// Header bar
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconBookOpen).Style(s.Width(15), s.Height(15), s.TextColor(colorTextMuted))
				tEl := ui.Text(dateLabel).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
				if fullTS != "" {
					tEl.Tooltip(fullTS)
				}
				if m.Visibility != memos.VisibilityPrivate {
					ui.Text(visibilityLabel(m.Visibility)).Style(
						s.FontSize(11),
						s.Padding(2, 7),
						s.Radius(5),
						s.Background(colorSubtleBg),
						s.TextColor(colorTextMuted),
					)
				}
				if m.Pinned {
					ui.Text("置顶").Style(
						s.FontSize(11),
						s.Padding(2, 7),
						s.Radius(5),
						s.Background(colorTagBg),
						s.TextColor(colorTagText),
					)
				}
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.ButtonBase().Style(styleGhostButton, s.Gap(4), s.Padding(4, 9), s.Align(s.Center)).
					Tooltip("将当前笔记导出为分享图片").
					OnClick(func() {
						state.OpenShareModal(m)
					}).
					Children(func() {
						ui.Icon(iconShare).Style(s.Width(13), s.Height(13))
						ui.Text("分享图片").Style(s.FontSize(uiSize - 1))
					})
				ui.ButtonBase().Style(styleGhostButton, s.Gap(4), s.Padding(4, 9), s.Align(s.Center)).
					Tooltip("AI 标签").
					OnClick(func() {
						mm := m
						state.RequestAITagSuggestions(&mm)
					}).
					Children(func() {
						ui.Icon(iconSparkles).Style(s.Width(13), s.Height(13))
						ui.Text("AI 标签").Style(s.FontSize(uiSize - 1))
					})
				ui.Button("编辑").Style(styleSecondaryButton, s.FontSize(uiSize-1), s.Padding(4, 10)).Tooltip("在当前聚焦视图中完整编辑（双击正文也可进入）").OnClick(func() {
					state.StartReadingEdit(m)
				})
				ui.Button("复制").Style(styleGhostButton, s.FontSize(uiSize-1), s.Padding(4, 9)).OnClick(func() {
					state.CopyText(m.Content, "已复制 Markdown 内容")
				})
				ui.ButtonBase().Style(styleIconButton, s.Padding(5)).Label("关闭阅读视图").Tooltip("关闭 (Esc)").OnClick(func() {
					state.CloseReadingView()
				}).Children(func() {
					ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
				})
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

		// Scrollable full memo body (double-click enters Focus Edit Mode seamlessly)
		enterFocusEditOnDoubleClick := func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
				state.StartReadingEdit(m)
			}
		}
		renderElasticScrollView(state, nil, nil, []s.Attr{s.Grow(1), s.Width(s.Fill)}, func() {
			body := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(14), s.Padding(4, 2, 12, 2))
			body.OnPointer(enterFocusEditOnDoubleClick)
			body.Children(func() {
				mdOpts := buildMarkdownOptions(state, noteSize+1, func(line int, checked bool) {
					state.ToggleTask(m, line, checked)
				})
				mdEl := markdown.View(m.Content, &mdOpts)
				mdEl.Style(s.Width(s.Fill), s.MinWidth(0))
				mdEl.OnPointer(enterFocusEditOnDoubleClick)

				if len(imageAtts) > 0 {
					renderImageAttachmentGrid(state, imageAtts)
				}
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
								ui.Text(a.Filename).Style(s.FontSize(12))
							})
						}
					})
				}
				if len(tags) > 0 {
					ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
						for _, tag := range tags {
							t := tag
							ui.Button("#"+t).Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
								state.CloseReadingView()
								state.SelectTag(t)
							})
						}
					})
				}
			})
		})
	})
}

func renderReadingEditMode(state *AppState, m memos.Memo, dateLabel, fullTS string) {
	// Header: date + Focus Edit hint + live Markdown preview toggle + close
	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		previewOn := state.ComposerPreview.Get()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconEdit).Style(s.Width(15), s.Height(15), s.TextColor(colorTextMuted))
				tEl := ui.Text(dateLabel).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
				if fullTS != "" {
					tEl.Tooltip(fullTS)
				}
				ui.Text("聚焦编辑 · Esc 返回阅读").Style(s.FontSize(11), s.TextColor(colorTextFaint))
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				pvStyle := styleGhostButton
				if previewOn {
					pvStyle = stylePillButton
				}
				ui.ButtonBase().Style(pvStyle, s.Gap(4), s.Padding(4, 9), s.Align(s.Center)).
					Tooltip("切换实时 Markdown 预览 (" + ui.ShortcutText(ui.Cmd, ui.KeyP) + ")").
					OnClick(func() { state.ToggleComposerPreview() }).
					Children(func() {
						ui.Icon(iconEye).Style(s.Width(13), s.Height(13))
						ui.Text("预览").Style(s.FontSize(12))
					})
				ui.ButtonBase().Style(styleIconButton, s.Padding(5)).Label("关闭聚焦编辑").Tooltip("关闭弹窗").OnClick(func() {
					state.CloseReadingView()
				}).Children(func() {
					ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
				})
			})
		})
	})

	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

	// Spacious full-height editor + optional side-by-side live Markdown preview.
	// Note: this Dynamic intentionally does NOT read state.EditingDraft so typing never rebuilds TextArea or loses focus.
	ui.Dynamic(func() {
		edSize := float32(state.EditorFontSize.Get())
		edFont := state.EditorFontFamily.Get()
		_ = state.FontsVersion.Get()
		noteSize := state.NoteFontSize.Get()
		previewOn := state.ComposerPreview.Get()

		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				edAttrs := []s.Attr{
					s.Width(s.Fill),
					s.Grow(1),
					s.FontSize(edSize + 1),
					s.Background(colorCard),
					s.BorderWidth(0),
					s.Padding(2, 0),
				}
				if edFont != "" {
					edAttrs = append(edAttrs, s.Font(edFont))
				}
				ta := ui.TextArea(state.EditingDraft).
					Placeholder("编辑笔记内容...").
					Lines(12, 32).
					OnPaste(func(text string) bool { return handleEditorPaste(state, text) }).
					OnSubmit(func() { state.SaveEdit(m) })
				ta.Style(edAttrs...)
				state.RegisterEditorTextArea(state.EditingDraft, ta)
			})

			if previewOn {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(colorBorder))
				ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						txt := strings.TrimSpace(state.EditingDraft.Get())
						ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(2, 4)).Children(func() {
							ui.Text("Markdown 实时预览").Style(s.FontSize(11), s.TextColor(colorTextFaint))
							if txt == "" {
								ui.Text("在左侧输入内容即可实时预览标题、列表、待办、分割线与加粗斜体...").Style(s.FontSize(13), s.TextColor(colorTextFaint))
								return
							}
							mdOpts := buildMarkdownOptions(state, noteSize, nil)
							mdEl := markdown.View(txt, &mdOpts)
							mdEl.Style(s.Width(s.Fill), s.MinWidth(0))
						})
					})
				})
			}
		})
	})

	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

	// Full formatting, AI & visibility footer toolbar (mirrors renderComposerToolbar)
	renderEditFocusToolbar(state, m)
}

func renderEditFocusToolbar(state *AppState, m memos.Memo) {
	quickInsertOpen := ui.NewSignal(false)

	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		vis := state.EditingVisibility.Get()
		if vis == "" {
			vis = m.Visibility
		}
		saving := state.EditingSaving.Get()
		uploading := state.Uploading.Get()
		weatherBusy := state.WeatherBusy.Get()
		formatBusy := state.AIFormatBusy.Get()
		actionLbl := state.AIActionLabel.Get()
		if actionLbl == "" {
			actionLbl = "排版"
		}
		hasUndo := state.AIFormatUndoText.Get() != "" && state.AIFormatUndoTarget.Get() == "edit"

		visMenu := func(menu *ui.Menu) {
			menu.Item("仅自己 (Private)").OnClick(func() {
				state.EditingVisibility.Set(memos.VisibilityPrivate)
			})
			menu.Item("登录用户可见 (Protected)").OnClick(func() {
				state.EditingVisibility.Set(memos.VisibilityProtected)
			})
			menu.Item("所有人可见 (Public)").OnClick(func() {
				state.EditingVisibility.Set(memos.VisibilityPublic)
			})
		}

		toolBtn := func(icon *ui.SVG, label, tip string, onClick func()) {
			ui.ButtonBase().Style(
				s.Width(28),
				s.Height(28),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Hex("#00000000")),
				s.TextColor(colorTextMuted),
				s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
			).Label(label).Tooltip(tip).OnClick(onClick).Children(func() {
				ui.Icon(icon).Style(s.Width(15), s.Height(15))
			})
		}

		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Wrap(true),
			s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Gap(3), s.Align(s.Center), s.Wrap(true)).Children(func() {
				toolBtn(iconCheckSq, "插入待办", "插入待办 ("+ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyL)+")", func() {
					state.InsertAtCursor(state.EditingDraft, "- [ ] ", true)
				})
				toolBtn(iconTag, "插入标签", "插入标签 ("+ui.ShortcutText(ui.Cmd, ui.KeyJ)+")", func() {
					state.InsertAtCursor(state.EditingDraft, "#", false)
				})
				toolBtn(iconBold, "加粗", "插入加粗 ("+ui.ShortcutText(ui.Cmd, ui.KeyB)+")", func() {
					state.InsertAtCursor(state.EditingDraft, "**加粗**", false)
				})
				toolBtn(iconCode, "代码块", "插入代码块 ("+ui.ShortcutText(ui.Cmd, ui.KeyE)+")", func() {
					state.InsertAtCursor(state.EditingDraft, "```\n\n```", true)
				})

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(colorBorder), s.Margin(0, 4))

				renderQuickInsertButton(state, state.EditingDraft, quickInsertOpen)

				toolBtn(iconSparkles, "AI 标签", "AI 标签", func() {
					state.RequestAITagSuggestions(nil)
				})
				fmtTip := "AI 排版"
				if formatBusy {
					fmtTip = "正在处理..."
				}
				toolBtn(iconWand, "AI 排版", fmtTip, func() {
					state.OptimizeActiveDraftFormat()
				})
				polishBtn := ui.ButtonBase().Style(
					s.Gap(2),
					s.Height(28),
					s.Padding(0, 6),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Hex("#00000000")),
					s.TextColor(colorTextMuted),
					s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
				).Label("AI 润色").Tooltip("AI 润色").Children(func() {
					ui.Icon(iconFeather).Style(s.Width(14), s.Height(14))
					ui.Icon(iconChevronDown).Style(s.Width(10), s.Height(10), s.TextColor(colorTextFaint))
				})
				polishBtn.PopoverMenuButton(buildPolishMenu(state), ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.Start},
				})
				if formatBusy {
					ui.Text(actionLbl+"中...").Style(s.FontSize(uiSize-1), s.TextColor(colorTagText))
				} else if hasUndo {
					ui.Button("撤销"+actionLbl).Style(styleGhostButton, s.FontSize(uiSize-1), s.Padding(3, 7)).OnClick(func() {
						state.UndoAIFormat()
					})
				}

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(colorBorder), s.Margin(0, 4))

				visBtn := ui.ButtonBase().Style(
					s.Gap(5),
					s.Padding(5, 8),
					s.Radius(7),
					s.Align(s.Center),
					s.Background(s.Hex("#00000000")),
					s.TextColor(colorTextMuted),
					s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
				).Children(func() {
					ui.Icon(visibilityIcon(vis)).Style(s.Width(13), s.Height(13))
					ui.Text(visibilityLabel(vis)).Style(s.FontSize(uiSize))
					ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(colorTextFaint))
				})
				visBtn.PopoverMenuButton(visMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.Start},
				})
				if uploading {
					ui.Text("上传中...").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				} else if weatherBusy {
					ui.Text("获取天气中...").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("取消").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
					state.CancelEdit()
				})
				saveLabel := "保存修改"
				if saving {
					saveLabel = "保存中..."
				}
				ui.Button(saveLabel).Style(styleSaveButton, s.FontSize(uiSize)).Tooltip("保存修改 (" + ui.ShortcutText(ui.Cmd, ui.KeyEnter) + ")").OnClick(func() {
					state.SaveEdit(m)
				})
			})
		})
	})
}

// renderAITagModal renders the confirmation dialog where users review and pick AI-suggested tags
// before inserting them into the draft or memo.
func renderAITagModal(state *AppState) {
	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(0),
			s.Background(s.RGBA(20, 20, 19, 0.42)),
		).Label("关闭标签建议").OnClick(func() {
			state.CloseAITagModal()
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28, 36),
		).Children(func() {
			card := ui.Column().Style(
				styleCard,
				s.Width(s.Fill),
				s.MaxWidth(520),
				s.Padding(18, 20),
				s.Radius(14),
				s.Gap(12),
			)
			card.OnPointer(func(ui.PointerEvent) {})
			card.Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					loading := state.AITagLoading.Get()
					errMsg := state.AITagError.Get()
					sugs := state.AITagSuggestions.Get()
					sel := state.AITagSelected.Get()
					target := state.AITagTargetMemo.Get()

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
							ui.Icon(iconSparkles).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
							ui.Text("AI 标签建议").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
						})
						ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("关闭").OnClick(func() {
							state.CloseAITagModal()
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
						})
					})

					ui.Text("已参考你的现有标签体系生成建议，点击勾选需要插入的标签：").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))

					if loading {
						ui.Box().Style(s.Width(s.Fill), s.Padding(24, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text("正在分析笔记并生成标签建议...").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted))
						})
					} else if errMsg != "" {
						ui.Box().Style(
							s.Width(s.Fill),
							s.Padding(10, 12),
							s.Radius(8),
							s.Background(colorDangerBg),
							s.BorderWidth(1),
							s.BorderColor(colorDanger),
						).Children(func() {
							ui.Text(errMsg).Style(s.FontSize(uiSize-1), s.TextColor(colorDanger))
						})
					} else if len(sugs) > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
							for _, sg := range sugs {
								item := sg
								checked := sel[item.Tag]
								bg := colorSubtleBg
								fg := colorTextMuted
								border := colorBorder
								if checked {
									bg = colorTagBg
									fg = colorTagText
									border = colorTagText
								}
								ui.ButtonBase().Style(
									s.Gap(6),
									s.Padding(6, 11),
									s.Radius(999),
									s.Align(s.Center),
									s.Background(bg),
									s.BorderWidth(1),
									s.BorderColor(border),
									s.TextColor(fg),
								).OnClick(func() {
									state.ToggleAITagSelection(item.Tag)
								}).Children(func() {
									mark := "○"
									if checked {
										mark = "✓"
									}
									ui.Text(mark).Style(s.FontSize(uiSize-1), s.FontWeight(s.Bold))
									ui.Text("#"+item.Tag).Style(s.FontSize(uiSize), s.FontWeight(s.Medium))
									badge := "新"
									if item.Existing {
										badge = "已有"
									}
									ui.Text(badge).Style(
										s.FontSize(10),
										s.Padding(1, 5),
										s.Radius(4),
										s.Background(colorCard),
										s.TextColor(colorTextMuted),
									)
								})
							}
						})
					}

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
					selectedCount := 0
					for _, sg := range sugs {
						if sel[sg.Tag] {
							selectedCount++
						}
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Button("重新生成").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
							state.RequestAITagSuggestions(target)
						})
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Button("取消").Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
								state.CloseAITagModal()
							})
							confirmLabel := fmt.Sprintf("插入选中标签 (%d)", selectedCount)
							ui.Button(confirmLabel).Style(styleAccentButton, s.FontSize(uiSize-1)).OnClick(func() {
								state.ApplySelectedAITags()
							})
						})
					})
				})
			})
		})
	})
}

// renderAISettingsTab renders the Settings -> AI 助手 tab for configuring OpenAI-compatible
// Chat & Embedding providers, fetching model lists, image embedding, and vector store actions.
func renderAISettingsTab(state *AppState) {
	cfg := state.Config.Peek().AI

	chatProviderSig := ui.NewSignal(cfg.Chat.Provider)
	chatBaseURLSig := ui.NewSignal(cfg.Chat.BaseURL)
	chatKeySig := ui.NewSignal(cfg.Chat.APIKey)
	chatHideKeySig := ui.NewSignal(true)
	chatModelSig := ui.NewSignal(cfg.Chat.Model)
	chatModelsSig := ui.NewSignalFunc[[]string](nil, nil)
	chatFetchMsgSig := ui.NewSignal("")

	embedReuseSig := ui.NewSignal(cfg.ShouldReuseChatKey())
	embedProviderSig := ui.NewSignal(cfg.Embedding.Provider)
	embedBaseURLSig := ui.NewSignal(cfg.Embedding.BaseURL)
	embedKeySig := ui.NewSignal(cfg.Embedding.APIKey)
	embedHideKeySig := ui.NewSignal(true)
	embedModelSig := ui.NewSignal(cfg.Embedding.Model)
	embedModelsSig := ui.NewSignalFunc[[]string](nil, nil)
	embedFetchMsgSig := ui.NewSignal("")
	embedImagesSig := ui.NewSignal(cfg.EmbedImages)

	editingPresetIDSig := ui.NewSignal("")
	presetNameSig := ui.NewSignal("")
	presetPromptSig := ui.NewSignal("")

	saveCurrent := func() {
		reuse := embedReuseSig.Peek()
		next := config.AIConfig{
			Chat: config.AIProviderConfig{
				Provider: chatProviderSig.Peek(),
				BaseURL:  chatBaseURLSig.Peek(),
				APIKey:   chatKeySig.Peek(),
				Model:    chatModelSig.Peek(),
			},
			Embedding: config.AIProviderConfig{
				Provider: embedProviderSig.Peek(),
				BaseURL:  embedBaseURLSig.Peek(),
				APIKey:   embedKeySig.Peek(),
				Model:    embedModelSig.Peek(),
			},
			EmbedReuseChatKey: &reuse,
			EmbedImages:       embedImagesSig.Peek(),
			PolishPresets:     state.Config.Peek().AI.EffectivePolishPresets(),
		}
		if err := state.SaveAIConfig(next); err != nil {
			state.showError("保存 AI 配置失败: " + err.Error())
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		// Card 1: Chat Model (OpenAI-compatible)
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				prov := chatProviderSig.Get()

				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("对话模型（OpenAI 兼容接口）").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("用于智能标签建议、Markdown 排版优化、多风格 AI 润色以及可选的图片内容描述。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, p := range ai.Presets {
						preset := p
						st := styleSecondaryButton
						if prov == preset.ID {
							st = styleAccentButton
						}
						ui.Button(preset.Name).Style(st, s.FontSize(uiSize-1), s.Padding(4, 10)).OnClick(func() {
							chatProviderSig.Set(preset.ID)
							if preset.BaseURL != "" {
								chatBaseURLSig.Set(preset.BaseURL)
							}
						})
					}
				})
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("API Base URL").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.TextInput(chatBaseURLSig).Placeholder("https://api.openai.com/v1").Style(s.Width(s.Fill))
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("API Key").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(chatKeySig).Password(chatHideKeySig).Placeholder("sk-...").Style(s.Grow(1))
					ui.Dynamic(func() {
						ic := iconEye
						if !chatHideKeySig.Get() {
							ic = iconEyeOff
						}
						ui.ButtonBase().Style(styleSecondaryButton, s.Padding(7)).Label("显示或隐藏 Key").OnClick(func() {
							chatHideKeySig.Set(!chatHideKeySig.Peek())
						}).Children(func() {
							ui.Icon(ic).Style(s.Width(15), s.Height(15))
						})
					})
				})
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("默认对话模型").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(chatModelSig).Placeholder("例如 gpt-4o-mini / deepseek-chat").Style(s.Grow(1))
					ui.Button("拉取模型列表").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
						chatFetchMsgSig.Set("正在拉取模型列表...")
						state.FetchAIModels(chatBaseURLSig.Peek(), chatKeySig.Peek(), func(models []string, err error) {
							if err != nil {
								chatFetchMsgSig.Set("拉取失败: " + err.Error())
								return
							}
							chatModelsSig.Set(models)
							chatFetchMsgSig.Set(fmt.Sprintf("已获取 %d 个模型，点击下方选择：", len(models)))
						})
					})
				})
			})

			ui.Dynamic(func() {
				msg := chatFetchMsgSig.Get()
				models := chatModelsSig.Get()
				cur := chatModelSig.Get()
				if msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(colorTextMuted))
				}
				if len(models) > 0 {
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(130)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							for _, m := range models {
								id := m
								st := styleSecondaryButton
								if cur == id {
									st = styleAccentButton
								}
								ui.Button(id).Style(st, s.FontSize(11), s.Padding(3, 8)).OnClick(func() {
									chatModelSig.Set(id)
								})
							}
						})
					})
				}
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button("保存对话模型配置").Style(styleAccentButton, s.FontSize(13)).OnClick(saveCurrent)
			})
		})

		// Card 2: Embedding Model & Vector Store Management
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Embedding 向量模型与 AI 搜索").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("使用 OpenAI /embeddings 接口（不发送 dimensions 参数，自动适配服务端返回维度）。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("复用对话模型的接口地址与 API Key").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
					ui.Text("关闭后可为 Embedding 单独指定供应商和密钥。").Style(s.FontSize(12), s.TextColor(colorTextMuted))
				})
				renderThemeSwitch(embedReuseSig, "复用对话模型接口", func(on bool) {
					embedReuseSig.Set(on)
				})
			})

			ui.Show(func() bool { return !embedReuseSig.Get() }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Dynamic(func() {
						uiSize := float32(state.UIFontSize.Get())
						prov := embedProviderSig.Get()
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							for _, p := range ai.Presets {
								preset := p
								st := styleSecondaryButton
								if prov == preset.ID {
									st = styleAccentButton
								}
								ui.Button(preset.Name).Style(st, s.FontSize(uiSize-1), s.Padding(4, 10)).OnClick(func() {
									embedProviderSig.Set(preset.ID)
									if preset.BaseURL != "" {
										embedBaseURLSig.Set(preset.BaseURL)
									}
								})
							}
						})
					})

					ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
						ui.Text("Embedding API Base URL").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
						ui.TextInput(embedBaseURLSig).Placeholder("https://api.openai.com/v1").Style(s.Width(s.Fill))
					})

					ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
						ui.Text("Embedding API Key").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(embedKeySig).Password(embedHideKeySig).Placeholder("sk-...").Style(s.Grow(1))
							ui.Dynamic(func() {
								ic := iconEye
								if !embedHideKeySig.Get() {
									ic = iconEyeOff
								}
								ui.ButtonBase().Style(styleSecondaryButton, s.Padding(7)).Label("显示或隐藏 Key").OnClick(func() {
									embedHideKeySig.Set(!embedHideKeySig.Peek())
								}).Children(func() {
									ui.Icon(ic).Style(s.Width(15), s.Height(15))
								})
							})
						})
					})
				})
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("Embedding 模型").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(embedModelSig).Placeholder("例如 text-embedding-3-small / BAAI/bge-m3").Style(s.Grow(1))
					ui.Button("拉取模型列表").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
						base := embedBaseURLSig.Peek()
						key := embedKeySig.Peek()
						if embedReuseSig.Peek() {
							base = chatBaseURLSig.Peek()
							key = chatKeySig.Peek()
						}
						embedFetchMsgSig.Set("正在拉取模型列表...")
						state.FetchAIModels(base, key, func(models []string, err error) {
							if err != nil {
								embedFetchMsgSig.Set("拉取失败: " + err.Error())
								return
							}
							embedModelsSig.Set(models)
							embedFetchMsgSig.Set(fmt.Sprintf("已获取 %d 个模型，点击下方选择：", len(models)))
						})
					})
				})
			})

			ui.Dynamic(func() {
				msg := embedFetchMsgSig.Get()
				models := embedModelsSig.Get()
				cur := embedModelSig.Get()
				if msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(colorTextMuted))
				}
				if len(models) > 0 {
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(130)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							for _, m := range models {
								id := m
								st := styleSecondaryButton
								if cur == id {
									st = styleAccentButton
								}
								ui.Button(id).Style(st, s.FontSize(11), s.Padding(3, 8)).OnClick(func() {
									embedModelSig.Set(id)
								})
							}
						})
					})
				}
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("嵌入附件图片内容（可选）").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
					ui.Text("开启后，嵌入笔记时会附加图片描述（需对话模型支持视觉，否则回退为文件名）。").Style(s.FontSize(12), s.TextColor(colorTextMuted))
				})
				renderThemeSwitch(embedImagesSig, "嵌入附件图片", func(on bool) {
					embedImagesSig.Set(on)
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Vector store stats & actions
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				st := state.VecStats.Get()
				busy := state.EmbeddingBusy.Get()
				prog := state.EmbeddingProgress.Get()

				statusLine := "当前向量库为空"
				if st.Count > 0 {
					statusLine = fmt.Sprintf("已索引 %d 条笔记 · 向量维度 %d · 模型 %s", st.Count, st.Dimension, st.Model)
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text("本地向量库状态").Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
					ui.Text(statusLine).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
					if prog != "" {
						ui.Text(prog).Style(s.FontSize(uiSize-1), s.TextColor(colorTagText))
					}
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
						incLabel := "增量嵌入新笔记"
						if busy {
							incLabel = "嵌入中..."
						}
						ui.Button(incLabel).Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
							saveCurrent()
							state.ReembedAllMemos(false)
						})
						ui.Button("重新嵌入全部").Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
							saveCurrent()
							state.ReembedAllMemos(true)
						})
						ui.Button("清除向量库").Style(styleGhostButton, s.FontSize(uiSize-1), s.TextColor(colorDanger)).OnClick(func() {
							state.ClearVectorStore()
						})
					})
					ui.Button("保存 Embedding 配置").Style(styleAccentButton, s.FontSize(13)).OnClick(saveCurrent)
				})
			})
		})

		// Card 3: AI Polish Prompt Presets
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				presets := state.Config.Get().AI.EffectivePolishPresets()
				editingID := editingPresetIDSig.Get()

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("AI 润色预设（Prompt 模板）").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text("在编辑器点击「AI 润色」即可一键触发对应风格，自动保留 #标签、链接与代码块。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
					})
					ui.Button("恢复默认预设").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
						editingPresetIDSig.Set("")
						presetNameSig.Set("")
						presetPromptSig.Set("")
						_ = state.SavePolishPresets(config.DefaultPolishPresets())
					})
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for idx, p := range presets {
						item := p
						i := idx
						borderCol := colorBorder
						if editingID == item.ID {
							borderCol = colorAccent
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 12),
							s.Radius(9),
							s.Background(colorSubtleBg),
							s.BorderWidth(1),
							s.BorderColor(borderCol),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(10),
						).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Text(item.Name).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
								ui.Text(item.Prompt).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted), s.MaxLines(2))
							})
							ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
								ui.Button("编辑").Style(styleSecondaryButton, s.FontSize(uiSize-1), s.Padding(3, 9)).OnClick(func() {
									editingPresetIDSig.Set(item.ID)
									presetNameSig.Set(item.Name)
									presetPromptSig.Set(item.Prompt)
								})
								if len(presets) > 1 {
									ui.Button("删除").Style(styleGhostButton, s.FontSize(uiSize-1), s.Padding(3, 8), s.TextColor(colorDanger)).OnClick(func() {
										next := make([]config.PolishPreset, 0, len(presets)-1)
										for j, cur := range presets {
											if j != i {
												next = append(next, cur)
											}
										}
										if editingPresetIDSig.Peek() == item.ID {
											editingPresetIDSig.Set("")
											presetNameSig.Set("")
											presetPromptSig.Set("")
										}
										_ = state.SavePolishPresets(next)
									})
								}
							})
						})
					}
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					title := "新增润色预设"
					if editingPresetIDSig.Get() != "" {
						title = "编辑润色预设"
					}
					ui.Text(title).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
				})
				ui.TextInput(presetNameSig).Placeholder("预设名称，例如：学术严谨 / 社交媒体 / 极简摘要").Style(s.Width(s.Fill))
				ui.TextArea(presetPromptSig).Placeholder("输入润色要求（Prompt），例如：将文字改写得更凝练有节奏感，保留核心观点...").Lines(3, 6).Style(s.Width(s.Fill))
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					editingID := editingPresetIDSig.Get()
					btnLabel := "新增预设"
					if editingID != "" {
						btnLabel = "保存修改"
					}
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
						if editingID != "" {
							ui.Button("取消编辑").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
								editingPresetIDSig.Set("")
								presetNameSig.Set("")
								presetPromptSig.Set("")
							})
						}
						ui.Button(btnLabel).Style(styleAccentButton, s.FontSize(uiSize-1)).OnClick(func() {
							name := strings.TrimSpace(presetNameSig.Peek())
							prompt := strings.TrimSpace(presetPromptSig.Peek())
							if name == "" || prompt == "" {
								state.Toast("请填写预设名称和润色 Prompt")
								return
							}
							cur := append([]config.PolishPreset(nil), state.Config.Peek().AI.EffectivePolishPresets()...)
							if editingID != "" {
								for i := range cur {
									if cur[i].ID == editingID {
										cur[i].Name = name
										cur[i].Prompt = prompt
										break
									}
								}
							} else {
								cur = append(cur, config.PolishPreset{
									ID:     fmt.Sprintf("custom-%d", time.Now().UnixNano()),
									Name:   name,
									Prompt: prompt,
								})
							}
							if err := state.SavePolishPresets(cur); err != nil {
								state.showError("保存润色预设失败: " + err.Error())
								return
							}
							editingPresetIDSig.Set("")
							presetNameSig.Set("")
							presetPromptSig.Set("")
						})
					})
				})
			})
		})
	})
}
