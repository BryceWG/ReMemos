package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"rememos/internal/memos"
)

// titleBarTopHeight returns the safe top drag-bar spacer height so sidebar and icon-rail
// controls sit cleanly underneath the macOS HiddenInset traffic lights with zero overlap.
func titleBarTopHeight(b ui.TitleBar) float32 {
	if b.Bottom <= 0 {
		return 10
	}
	h := b.Bottom + 8
	if h < 40 {
		h = 40
	}
	return h
}

// RenderMainView builds the Memos 26.10+-faithful desktop shell with stacked Focus Mode & Lightbox overlays
// and full keyboard shortcut coverage.
func RenderMainView(state *AppState, onPickFile func()) {
	state.AttachContext(ui.Current())

	// Window-level keyboard shortcuts (Cmd on macOS, Ctrl on Windows)
	toggleSearch := func() {
		next := !state.ShowSearch.Peek()
		state.ShowSearch.Set(next)
		if next {
			state.PageMode.Set(PageTimeline)
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, toggleSearch)
	ui.Shortcut(ui.Cmd, ui.KeyF, toggleSearch)
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() { state.ToggleSidebar() })
	ui.Shortcut(ui.Cmd, ui.KeyR, func() { state.ManualRefresh() })
	ui.Shortcut(ui.Cmd, ui.KeyB, func() { state.InsertAtCursor(state.ActiveEditorDraft(), "**加粗**", false) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() { state.InsertAtCursor(state.ActiveEditorDraft(), "- [ ] ", true) })
	ui.Shortcut(ui.Cmd, ui.KeyE, func() { state.InsertAtCursor(state.ActiveEditorDraft(), "```\n\n```", true) })
	ui.Shortcut(ui.Cmd, ui.KeyJ, func() { state.InsertAtCursor(state.ActiveEditorDraft(), "#", false) })
	ui.Shortcut(ui.Cmd, ui.KeyP, func() { state.ToggleComposerPreview() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyF, func() { state.ComposerFocus.Set(!state.ComposerFocus.Peek()) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyM, func() { state.ToggleBatchMode() })
	ui.Shortcut(ui.Cmd, ui.Key1, func() { state.PageMode.Set(PageTimeline) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { state.OpenCalendar() })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { state.OpenAttachments() })
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { state.OpenSettings(TabAccount) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		switch {
		case state.LightboxOpen.Peek():
			state.CloseLightbox()
		case state.BatchModalMode.Peek() != "":
			state.CloseBatchModal()
		case state.ShareMemo.Peek() != nil:
			state.CloseShareModal()
		case state.AITagModalOpen.Peek():
			state.CloseAITagModal()
		case state.ReadingMemo.Peek() != nil:
			if rm := state.ReadingMemo.Peek(); state.EditingMemoID.Peek() == rm.Name {
				state.CancelEdit()
			} else {
				state.CloseReadingView()
			}
		case state.ComposerFocus.Peek():
			state.ComposerFocus.Set(false)
		case state.EditingMemoID.Peek() != "":
			state.CancelEdit()
		case state.ShowSearch.Peek():
			state.ShowSearch.Set(false)
		case state.BatchMode.Peek():
			state.ExitBatchMode()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if state.LightboxOpen.Peek() {
			state.StepLightbox(-1)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if state.LightboxOpen.Peek() {
			state.StepLightbox(1)
		}
	})

	ui.Dynamic(func() {
		uiFont := state.UIFontFamily.Get()
		_ = state.FontsVersion.Get()
		rootAttrs := []s.Attr{
			s.Direction(s.Stacked),
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(colorCanvas),
			s.TextColor(colorText),
		}
		if uiFont != "" {
			rootAttrs = append(rootAttrs, s.Font(uiFont))
		}
		ui.Box().Style(rootAttrs...).Children(func() {
			// Layer 1: Main desktop layout (full sidebar or narrow icon rail + hairline divider + main content)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(colorCanvas),
				s.TextColor(colorText),
			).Children(func() {
				ui.Show(func() bool { return state.SidebarCollapsed.Get() }, func() {
					renderSidebarRail(state)
				}, func() {
					renderSidebar(state)
				})

				// Hairline vertical divider
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(colorBorder))

				// Main content area
				ui.Column().Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Height(s.Fill),
					s.Background(colorCanvas),
				).Children(func() {
					ui.Dynamic(func() {
						switch state.PageMode.Get() {
						case PageSettings:
							RenderSettingsView(state)
						case PageCalendar:
							renderCalendarView(state)
						case PageAttachments:
							renderAttachmentsView(state)
						default:
							renderTimelineView(state, onPickFile)
						}
					})
				})
			})

			// Layer 2: Floating Command-Palette Search Overlay (Cmd+K / Cmd+F)
			ui.Show(func() bool { return state.ShowSearch.Get() }, func() {
				renderSearchOverlay(state)
			})

			// Layer 3: Composer Focus Mode modal overlay (matching Memos Web focus editor)
			ui.Show(func() bool { return state.ComposerFocus.Get() }, func() {
				renderComposerFocusOverlay(state, onPickFile)
			})

			// Layer 4: Centered Floating Reading View modal for long memos
			ui.Show(func() bool { return state.ReadingMemo.Get() != nil }, func() {
				renderReadingOverlay(state)
			})

			// Layer 5: AI Tag Suggestion confirmation modal
			ui.Show(func() bool { return state.AITagModalOpen.Get() }, func() {
				renderAITagModal(state)
			})

			// Layer 6: Styled Share Card export modal
			ui.Show(func() bool { return state.ShareMemo.Get() != nil }, func() {
				renderShareModal(state)
			})

			// Layer 6.5: Batch Management modals (Tags / Delete Confirmation)
			ui.Show(func() bool { return state.BatchModalMode.Get() != "" }, func() {
				renderBatchModalOverlay(state)
			})

			// Layer 7: In-app full-screen Image Lightbox overlay (always topmost)
			ui.Show(func() bool { return state.LightboxOpen.Get() }, func() {
				renderLightboxOverlay(state)
			})
		})
	})
}

func renderComposerFocusOverlay(state *AppState, onPickFile func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.RGBA(20, 20, 19, 0.45)),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(28, 36),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(920),
			s.Height(s.Fill),
			s.MaxHeight(720),
			s.Background(colorCard),
			s.BorderWidth(1),
			s.BorderColor(colorBorder),
			s.Radius(14),
			s.Padding(18, 22),
			s.Gap(12),
		).Children(func() {
			// Header: "现在" + Preview toggle + Minimize/Exit focus button
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				previewOn := state.ComposerPreview.Get()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("现在").Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorTextMuted))
						ui.Text("聚焦写作 · Esc 退出").Style(s.FontSize(11), s.TextColor(colorTextFaint))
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
						ui.ButtonBase().Style(styleIconButton).Label("退出聚焦").Tooltip("退出聚焦模式 (Esc)").OnClick(func() {
							state.ComposerFocus.Set(false)
						}).Children(func() {
							ui.Icon(iconMinimize).Style(s.Width(15), s.Height(15))
						})
					})
				})
			})

			// Spacious editor body (with optional side-by-side Markdown preview)
			ui.Dynamic(func() {
				edSize := float32(state.EditorFontSize.Get())
				edFont := state.EditorFontFamily.Get()
				_ = state.FontsVersion.Get()
				noteSize := state.NoteFontSize.Get()
				previewOn := state.ComposerPreview.Get()

				ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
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
						ta := ui.TextArea(state.Draft).
							Placeholder("此刻的想法...").
							Lines(12, 32).
							OnPaste(func(text string) bool { return handleEditorPaste(state, text) }).
							OnSubmit(func() {
								state.Publish(state.Draft.Peek(), false)
								state.ComposerFocus.Set(false)
							})
						ta.Style(edAttrs...)
						state.RegisterEditorTextArea(state.Draft, ta)
					})

					if previewOn {
						ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(colorBorder))
						ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
							ui.Dynamic(func() {
								txt := strings.TrimSpace(state.Draft.Get())
								ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2, 4)).Children(func() {
									ui.Text("Markdown 实时预览").Style(s.FontSize(11), s.TextColor(colorTextFaint))
									if txt == "" {
										ui.Text("在左侧输入内容即可实时预览标题、列表、待办与加粗斜体...").Style(s.FontSize(13), s.TextColor(colorTextFaint))
										return
									}
									mdOpts := buildMarkdownOptions(state, noteSize, nil)
									markdown.View(txt, &mdOpts)
								})
							})
						})
					}
				})
			})

			// Pending attachments & footer toolbar
			renderComposerPendingAttachments(state)
			renderComposerToolbar(state, onPickFile, true)
		})
	})
}

func renderLightboxOverlay(state *AppState) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.RGBA(14, 14, 14, 0.90)),
		s.TextColor(s.Hex("#F5F5F4")),
	).Children(func() {
		// Top bar: filename + index counter + actions + close button
		ui.Dynamic(func() {
			items := state.LightboxItems.Get()
			idx := state.LightboxIndex.Get()
			var cur memos.Attachment
			if idx >= 0 && idx < len(items) {
				cur = items[idx]
			}
			attURL := state.clientFrom(state.Config.Peek()).AttachmentURL(cur)

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(16, 20),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Background(s.RGBA(0, 0, 0, 0.35)),
			).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					title := cur.Filename
					if title == "" {
						title = "图片预览"
					}
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Hex("#F5F5F4")), s.MaxLines(1))
					if len(items) > 1 {
						ui.Text(fmt.Sprintf("%d / %d", idx+1, len(items))).Style(
							s.FontSize(12),
							s.Padding(2, 8),
							s.Radius(999),
							s.Background(s.RGBA(255, 255, 255, 0.14)),
							s.TextColor(s.Hex("#E7E5E4")),
						)
					}
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if attURL != "" {
						ui.Button("复制链接").Style(
							s.Padding(5, 10),
							s.Radius(7),
							s.FontSize(12),
							s.Background(s.RGBA(255, 255, 255, 0.12)),
							s.TextColor(s.Hex("#F5F5F4")),
							s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22))),
						).OnClick(func() {
							state.CopyText(attURL, "已复制图片链接")
						})
						ui.Button("浏览器打开").Style(
							s.Padding(5, 10),
							s.Radius(7),
							s.FontSize(12),
							s.Background(s.RGBA(255, 255, 255, 0.12)),
							s.TextColor(s.Hex("#F5F5F4")),
							s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22))),
						).OnClick(func() {
							_ = mygo.Shell.OpenExternal(attURL)
						})
					}
					ui.ButtonBase().Style(
						s.Padding(6),
						s.Radius(8),
						s.Background(s.RGBA(255, 255, 255, 0.14)),
						s.TextColor(s.Hex("#FFFFFF")),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))),
					).Label("关闭预览").Tooltip("关闭预览 (Esc)").OnClick(func() {
						state.CloseLightbox()
					}).Children(func() {
						ui.Icon(iconClose).Style(s.Width(16), s.Height(16))
					})
				})
			})
		})

		// Center stage: [‹] [Full-fit Image] [›]
		ui.Row().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Padding(12, 20, 24, 20),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
		).Children(func() {
			ui.Show(func() bool { return len(state.LightboxItems.Get()) > 1 }, func() {
				ui.ButtonBase().Style(
					s.Width(40),
					s.Height(40),
					s.Radius(999),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.RGBA(255, 255, 255, 0.14)),
					s.TextColor(s.Hex("#FFFFFF")),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))),
				).Label("上一张").OnClick(func() {
					state.StepLightbox(-1)
				}).Children(func() {
					ui.Icon(iconChevronLeft).Style(s.Width(20), s.Height(20))
				})
			})

			ui.ButtonBase().Style(
				s.Grow(1),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Hex("#00000000")),
			).OnClick(func() {
				state.CloseLightbox()
			}).Children(func() {
				ui.Dynamic(func() {
					bmp := state.LightboxBitmap.Get()
					loading := state.LightboxLoading.Get()
					if bmp != nil {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
						return
					}
					if loading {
						ui.Text("正在加载高清大图...").Style(s.FontSize(14), s.TextColor(s.Hex("#D6D3D1")))
						return
					}
					ui.Text("无法加载图片").Style(s.FontSize(14), s.TextColor(s.Hex("#FCA5A5")))
				})
			})

			ui.Show(func() bool { return len(state.LightboxItems.Get()) > 1 }, func() {
				ui.ButtonBase().Style(
					s.Width(40),
					s.Height(40),
					s.Radius(999),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.RGBA(255, 255, 255, 0.14)),
					s.TextColor(s.Hex("#FFFFFF")),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))),
				).Label("下一张").OnClick(func() {
					state.StepLightbox(1)
				}).Children(func() {
					ui.Icon(iconChevronRight).Style(s.Width(20), s.Height(20))
				})
			})
		})
	})
}

func renderSidebar(state *AppState) {
	tlPopoverOpen := ui.NewSignal(false)

	ui.Column().Style(
		s.Width(256),
		s.Height(s.Fill),
		s.Background(colorSidebar),
	).Children(func() {
		// Safe top spacing for macOS HiddenInset traffic lights.
		ui.Dynamic(func() {
			barH := titleBarTopHeight(ui.Current().TitleBar().Get())
			ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(barH))
		})

		// Top Bar: Direct 1-click [🏠 主页] + [◧ 收起] [↻ 刷新/同步中] [📝 写笔记]
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			syncing := state.Syncing.Get()
			lastSynced := state.LastSyncedAt.Get()

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(4, 14, 8, 14),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.ButtonBase().Style(
					s.Gap(6),
					s.Padding(5, 8),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Start),
					s.TextColor(colorText),
					s.Background(s.Hex("#00000000")),
					s.Hover(s.Background(colorSubtleHover)),
				).Label("主页").Tooltip("一键回到主页时间线并清除筛选").OnClick(func() {
					state.ClearFilters()
				}).Children(func() {
					ui.Icon(iconHome).Style(s.Width(16), s.Height(16), s.TextColor(colorText))
					ui.Text("主页").Style(s.FontSize(uiSize+1), s.FontWeight(s.Semibold), s.TextColor(colorText))
				})

				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.ButtonBase().Style(
						s.Padding(6),
						s.Radius(8),
						s.Background(colorCard),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(colorTextMuted),
						s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
					).Label("收起侧边栏").Tooltip("收起为图标栏 (" + ui.ShortcutText(ui.Cmd, ui.KeyBackslash) + ")").OnClick(func() {
						state.ToggleSidebar()
					}).Children(func() {
						ui.Icon(iconPanelLeft).Style(s.Width(14), s.Height(14))
					})

					refreshTip := "同步云端笔记 (" + ui.ShortcutText(ui.Cmd, ui.KeyR) + ")"
					if lastSynced != "" {
						refreshTip = fmt.Sprintf("上次同步 %s · 点击刷新 (%s)", lastSynced, ui.ShortcutText(ui.Cmd, ui.KeyR))
					}
					refBg := colorCard
					refColor := colorTextMuted
					refBorder := colorBorder
					if syncing {
						refreshTip = "正在同步云端数据..."
						refBg = colorTagBg
						refColor = colorTagText
						refBorder = colorTagBg
					}
					ui.ButtonBase().Style(
						s.Gap(4),
						s.Padding(5, 7),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(refBg),
						s.BorderWidth(1),
						s.BorderColor(refBorder),
						s.TextColor(refColor),
						s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
					).Label("刷新同步").Tooltip(refreshTip).OnClick(func() {
						state.ManualRefresh()
					}).Children(func() {
						ui.Icon(iconRefresh).Style(s.Width(14), s.Height(14))
						if syncing {
							ui.Text("同步中").Style(s.FontSize(11), s.FontWeight(s.Medium))
						}
					})

					ui.ButtonBase().Style(
						s.Padding(6),
						s.Radius(8),
						s.Background(colorCard),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(colorTextMuted),
						s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
					).Label("写笔记").Tooltip("打开聚焦写作 (" + ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyF) + ")").OnClick(func() {
						state.PageMode.Set(PageTimeline)
						state.FocusedMemoID.Set("")
						state.ComposerFocus.Set(true)
					}).Children(func() {
						ui.Icon(iconEdit).Style(s.Width(15), s.Height(15))
					})
				})
			})
		})

		// Second Tool Strip:
		// Timeline active: [|\ 时间线 ⌄] (layout/sort popover)  📅  📎   🗂  🔍
		// Calendar active: |\  [📅 日历]  📎   🗂  🔍
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			pageMode := state.PageMode.Get()
			showSearch := state.ShowSearch.Get()

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(2, 14, 10, 14),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				// Timeline button (expands with ⌄ Display Settings popover when on Timeline)
				if pageMode == PageTimeline {
					tlBtn := ui.ButtonBase().Style(
						s.Gap(5),
						s.Padding(5, 9),
						s.Radius(8),
						s.Align(s.Center),
						s.Justify(s.Start),
						s.Background(colorSubtleBg),
						s.TextColor(colorText),
						s.Hover(s.Background(colorSubtleHover)),
					).Tooltip("时间线显示与排序设置").OnClick(func() {
						tlPopoverOpen.Set(!tlPopoverOpen.Peek())
					}).Children(func() {
						ui.Icon(iconTimeline).Style(s.Width(14), s.Height(14), s.TextColor(colorTextMuted))
						ui.Text("时间线").Style(s.FontSize(uiSize), s.FontWeight(s.Medium))
						ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(colorTextMuted))
					})
					ui.Popover(tlBtn, tlPopoverOpen, func(panel ui.Element) {
						renderTimelineDisplayPopover(state, tlPopoverOpen)
					}, ui.Placement{Align: s.Start})
				} else {
					ui.ButtonBase().Style(styleIconButton).Label("时间线").Tooltip("切换到时间线").OnClick(func() {
						state.PageMode.Set(PageTimeline)
					}).Children(func() {
						ui.Icon(iconTimeline).Style(s.Width(15), s.Height(15))
					})
				}

				// Calendar button (expands into [📅 日历] pill when on Calendar page)
				if pageMode == PageCalendar {
					ui.ButtonBase().Style(
						s.Gap(5),
						s.Padding(5, 9),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(colorSubtleBg),
						s.TextColor(colorText),
						s.Hover(s.Background(colorSubtleHover)),
					).Label("日历").Tooltip("点击回到时间线").OnClick(func() {
						state.PageMode.Set(PageTimeline)
					}).Children(func() {
						ui.Icon(iconCalendar).Style(s.Width(14), s.Height(14), s.TextColor(colorText))
						ui.Text("日历").Style(s.FontSize(uiSize), s.FontWeight(s.Medium))
					})
				} else {
					ui.ButtonBase().Style(styleIconButton).Label("日历视图").Tooltip("月历视图 (" + ui.ShortcutText(ui.Cmd, ui.Key2) + ")").OnClick(func() {
						state.OpenCalendar()
					}).Children(func() {
						ui.Icon(iconCalendar).Style(s.Width(15), s.Height(15))
					})
				}

				// Attachments Gallery button
				attStyle := styleIconButton
				if pageMode == PageAttachments {
					attStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
				}
				ui.ButtonBase().Style(attStyle).Label("附件库").Tooltip("附件库 (" + ui.ShortcutText(ui.Cmd, ui.Key3) + ")").OnClick(func() {
					if state.PageMode.Peek() == PageAttachments {
						state.PageMode.Set(PageTimeline)
					} else {
						state.OpenAttachments()
					}
				}).Children(func() {
					ui.Icon(iconPaperclip).Style(s.Width(15), s.Height(15))
				})

				// Batch management mode toggle button
				batchStyle := styleIconButton
				if state.BatchMode.Get() {
					batchStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
				}
				ui.ButtonBase().Style(batchStyle).Label("批量管理").Tooltip("批量管理笔记 (" + ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyM) + ")").OnClick(func() {
					state.ToggleBatchMode()
				}).Children(func() {
					ui.Icon(iconLayers).Style(s.Width(15), s.Height(15))
				})

				// Search toggle button
				searchStyle := styleIconButton
				if showSearch {
					searchStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
				}
				ui.ButtonBase().Style(searchStyle).Label("搜索笔记").Tooltip("搜索笔记 (" + ui.ShortcutText(ui.Cmd, ui.KeyK) + ")").OnClick(func() {
					next := !state.ShowSearch.Peek()
					state.ShowSearch.Set(next)
					if next {
						state.PageMode.Set(PageTimeline)
					}
				}).Children(func() {
					ui.Icon(iconSearch).Style(s.Width(15), s.Height(15))
				})
			})
		})

		// Subtle divider below tool strip
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

		// Scrollable sidebar body: Mini Month Calendar (hidden on Calendar page) + Views + Multi-Level Tag Tree
		renderElasticScrollView(state, nil, nil, []s.Attr{s.Grow(1), s.Width(s.Fill)}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 12, 16, 12), s.Gap(16)).Children(func() {
				ui.Show(func() bool { return state.PageMode.Get() != PageCalendar }, func() {
					renderMonthCalendar(state)
				})
				renderViewsSection(state)
				renderTagTreeSection(state)
			})
		})

		// Bottom User Bar (avatar + username + sync status + ⋯)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			u := state.User.Get()
			offline := state.OfflineMode.Get()
			lastSynced := state.LastSyncedAt.Get()
			display := "未连接"
			initial := "M"
			if u != nil {
				if u.DisplayName != "" {
					display = u.DisplayName
				} else if u.Username != "" {
					display = u.Username
				}
				runes := []rune(display)
				if len(runes) > 0 {
					initial = strings.ToUpper(string(runes[0]))
				}
			}

			userMenu := func(menu *ui.Menu) {
				menu.Item("立即同步云端数据").OnClick(func() { state.ManualRefresh() })
				menu.Item("切换浅色 / 深色").OnClick(func() { state.ToggleTheme() })
				menu.Separator()
				menu.Item("外观与字体设置").OnClick(func() { state.OpenSettings(TabAppearance) })
				menu.Item("AI 助手设置").OnClick(func() { state.OpenSettings(TabAI) })
				menu.Item("快捷键与桌面设置").OnClick(func() { state.OpenSettings(TabShortcuts) })
				menu.Item("账号与连接设置").OnClick(func() { state.OpenSettings(TabAccount) })
				menu.Item("检查更新...").OnClick(func() { state.CheckForUpdates(true) })
				if srv := state.Config.Peek().ServerURL; srv != "" {
					menu.Separator()
					menu.Item("打开网页端 Memos").OnClick(func() {
						_ = mygo.Shell.OpenExternal(srv)
					})
				}
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(9, 14),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.ButtonBase().Style(
					s.Gap(8),
					s.Align(s.Center),
					s.Justify(s.Start),
					s.Padding(3, 6),
					s.Radius(7),
					s.Background(s.Hex("#00000000")),
					s.Hover(s.Background(colorSubtleHover)),
				).OnClick(func() {
					state.OpenSettings(TabAccount)
				}).Children(func() {
					ui.Box().Style(
						s.Width(22),
						s.Height(22),
						s.Radius(999),
						s.Background(colorTagBg),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Text(initial).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colorTagText))
					})
					ui.Column().Style(s.Gap(1)).Children(func() {
						ui.Text(display).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText), s.MaxLines(1))
						if offline {
							ui.Text("离线缓存").Style(s.FontSize(10), s.TextColor(colorTextFaint))
						} else if lastSynced != "" {
							ui.Text("已同步 "+lastSynced).Style(s.FontSize(10), s.TextColor(colorTextFaint))
						}
					})
				})

				moreBtn := ui.ButtonBase().Style(styleIconButton).Label("账号与设置").Tooltip("账号与设置").Children(func() {
					ui.Icon(iconMore).Style(s.Width(15), s.Height(15))
				})
				moreBtn.PopoverMenuButton(userMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
				})
			})
		})
	})
}

// renderSidebarRail renders the compact vertical icon rail when the sidebar is collapsed,
// keeping key navigation and actions cleanly underneath the macOS traffic lights.
func renderSidebarRail(state *AppState) {
	ui.Column().Style(
		s.Width(56),
		s.Height(s.Fill),
		s.Background(colorSidebar),
		s.Align(s.Center),
	).Children(func() {
		// Safe top spacing for macOS HiddenInset traffic lights.
		ui.Dynamic(func() {
			barH := titleBarTopHeight(ui.Current().TitleBar().Get())
			ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(barH))
		})

		railBtn := func(icon *ui.SVG, label, tip string, active bool, onClick func()) {
			st := s.Of(
				s.Width(34),
				s.Height(34),
				s.Radius(8),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Hex("#00000000")),
				s.TextColor(colorTextMuted),
				s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
			)
			if active {
				st = s.Of(st, s.Background(colorTagBg), s.TextColor(colorTagText))
			}
			ui.ButtonBase().Style(st).Label(label).Tooltip(tip).OnClick(onClick).Children(func() {
				ui.Icon(icon).Style(s.Width(16), s.Height(16))
			})
		}

		// Primary controls
		ui.Dynamic(func() {
			syncing := state.Syncing.Get()
			lastSynced := state.LastSyncedAt.Get()
			refreshTip := "同步云端笔记 (" + ui.ShortcutText(ui.Cmd, ui.KeyR) + ")"
			if syncing {
				refreshTip = "正在同步云端数据..."
			} else if lastSynced != "" {
				refreshTip = fmt.Sprintf("上次同步 %s · 点击刷新 (%s)", lastSynced, ui.ShortcutText(ui.Cmd, ui.KeyR))
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(4, 0, 8, 0), s.Align(s.Center)).Children(func() {
				railBtn(iconPanelLeft, "展开侧边栏", "展开侧边栏 ("+ui.ShortcutText(ui.Cmd, ui.KeyBackslash)+")", false, func() {
					state.ToggleSidebar()
				})
				railBtn(iconHome, "主页", "一键回到主页时间线并清除筛选", false, func() {
					state.ClearFilters()
				})
				railBtn(iconRefresh, "刷新同步", refreshTip, syncing, func() {
					state.ManualRefresh()
				})
				railBtn(iconEdit, "写笔记", "打开聚焦写作 ("+ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyF)+")", false, func() {
					state.PageMode.Set(PageTimeline)
					state.FocusedMemoID.Set("")
					state.ComposerFocus.Set(true)
				})
			})
		})

		ui.Box().Style(s.Width(28), s.Height(1), s.Background(colorBorder))

		// Navigation modes & quick tools
		ui.Dynamic(func() {
			pageMode := state.PageMode.Get()
			showSearch := state.ShowSearch.Get()
			batchMode := state.BatchMode.Get()

			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(8, 0), s.Align(s.Center)).Children(func() {
				railBtn(iconTimeline, "时间线", "切换到时间线 ("+ui.ShortcutText(ui.Cmd, ui.Key1)+")", pageMode == PageTimeline, func() {
					state.PageMode.Set(PageTimeline)
				})
				railBtn(iconCalendar, "日历视图", "月历视图 ("+ui.ShortcutText(ui.Cmd, ui.Key2)+")", pageMode == PageCalendar, func() {
					if state.PageMode.Peek() == PageCalendar {
						state.PageMode.Set(PageTimeline)
					} else {
						state.OpenCalendar()
					}
				})
				railBtn(iconPaperclip, "附件库", "附件库 ("+ui.ShortcutText(ui.Cmd, ui.Key3)+")", pageMode == PageAttachments, func() {
					if state.PageMode.Peek() == PageAttachments {
						state.PageMode.Set(PageTimeline)
					} else {
						state.OpenAttachments()
					}
				})
				railBtn(iconLayers, "批量管理", "批量管理笔记 ("+ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyM)+")", batchMode, func() {
					state.ToggleBatchMode()
				})
				railBtn(iconSearch, "搜索笔记", "搜索笔记 ("+ui.ShortcutText(ui.Cmd, ui.KeyK)+")", showSearch, func() {
					next := !state.ShowSearch.Peek()
					state.ShowSearch.Set(next)
					if next {
						state.PageMode.Set(PageTimeline)
					}
				})
			})
		})

		ui.Box().Style(s.Grow(1))
		ui.Box().Style(s.Width(28), s.Height(1), s.Background(colorBorder))

		// Bottom User Avatar Menu
		ui.Dynamic(func() {
			u := state.User.Get()
			display := "未连接"
			initial := "M"
			if u != nil {
				if u.DisplayName != "" {
					display = u.DisplayName
				} else if u.Username != "" {
					display = u.Username
				}
				runes := []rune(display)
				if len(runes) > 0 {
					initial = strings.ToUpper(string(runes[0]))
				}
			}

			userMenu := func(menu *ui.Menu) {
				menu.Item("立即同步云端数据").OnClick(func() { state.ManualRefresh() })
				menu.Item("切换浅色 / 深色").OnClick(func() { state.ToggleTheme() })
				menu.Separator()
				menu.Item("外观与字体设置").OnClick(func() { state.OpenSettings(TabAppearance) })
				menu.Item("AI 助手设置").OnClick(func() { state.OpenSettings(TabAI) })
				menu.Item("快捷键与桌面设置").OnClick(func() { state.OpenSettings(TabShortcuts) })
				menu.Item("账号与连接设置").OnClick(func() { state.OpenSettings(TabAccount) })
				menu.Item("检查更新...").OnClick(func() { state.CheckForUpdates(true) })
				if srv := state.Config.Peek().ServerURL; srv != "" {
					menu.Separator()
					menu.Item("打开网页端 Memos").OnClick(func() {
						_ = mygo.Shell.OpenExternal(srv)
					})
				}
			}

			ui.Box().Style(s.Width(s.Fill), s.Padding(10, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				avatarBtn := ui.ButtonBase().Style(
					s.Width(30),
					s.Height(30),
					s.Radius(999),
					s.Background(colorTagBg),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(colorSubtleHover)),
				).Label("账号与设置").Tooltip(display + " · 账号与设置").Children(func() {
					ui.Text(initial).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colorTagText))
				})
				avatarBtn.PopoverMenuButton(userMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.Start},
				})
			})
		})
	})
}

// renderTimelineDisplayPopover matches Memos Web's Timeline display settings popover:
// column layout (列表 / 2列 / 3列), 全宽显示 toggle, 排序字段 (创建时间/更新时间), 排序方式 (最新优先/最早优先).
func renderTimelineDisplayPopover(state *AppState, open *ui.Signal[bool]) {
	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		btnSize := uiSize - 1
		if btnSize < 11 {
			btnSize = 11
		}
		cols := state.TimelineCols.Get()
		sortBy := state.SortBy.Get()
		sortDesc := state.SortDesc.Get()

		ui.Column().Style(
			s.Width(284),
			s.Padding(12),
			s.Gap(12),
			s.Background(colorCard),
			s.Radius(12),
		).Children(func() {
			// Segmented column selector: 列表 / 2列 / 3列
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(3),
				s.Gap(4),
				s.Radius(9),
				s.Background(colorSubtleBg),
			).Children(func() {
				colOpts := []struct {
					n     int
					label string
				}{
					{1, "列表"},
					{2, "2 列"},
					{3, "3 列"},
				}
				for _, opt := range colOpts {
					o := opt
					active := cols == o.n
					bg := s.Hex("#00000000")
					fg := colorTextMuted
					if active {
						bg = colorCard
						fg = colorText
					}
					attrs := []s.Attr{
						s.Grow(1),
						s.Padding(6, 8),
						s.Radius(7),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(bg),
						s.TextColor(fg),
						s.Hover(s.TextColor(colorText)),
					}
					if active {
						attrs = append(attrs, s.BorderWidth(1), s.BorderColor(colorBorder))
					}
					ui.ButtonBase().Style(attrs...).OnClick(func() {
						state.SetTimelineCols(o.n)
					}).Children(func() {
						ui.Text(o.label).Style(s.FontSize(btnSize), s.FontWeight(s.Medium))
					})
				}
			})

			// 全宽显示 theme-aligned toggle row (monochrome warm-stone pill matching Memos Web)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("全宽显示").Style(s.FontSize(uiSize), s.TextColor(colorText))
				renderThemeSwitch(state.TimelineFullWidth, "全宽显示", func(next bool) {
					state.SetTimelineFullWidth(next)
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// 排序字段: 创建时间 / 更新时间
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("排序").Style(s.FontSize(uiSize), s.TextColor(colorText))
				ui.Row().Style(s.Gap(4)).Children(func() {
					cStyle := styleSecondaryButton
					uStyle := styleSecondaryButton
					if sortBy == "update_time" {
						uStyle = styleAccentButton
					} else {
						cStyle = styleAccentButton
					}
					ui.Button("创建时间").Style(cStyle, s.FontSize(btnSize), s.Padding(4, 9)).OnClick(func() {
						state.SetSortBy("create_time")
					})
					ui.Button("更新时间").Style(uStyle, s.FontSize(btnSize), s.Padding(4, 9)).OnClick(func() {
						state.SetSortBy("update_time")
					})
				})
			})

			// 排序方式: 最新优先 / 最早优先
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("排序方式").Style(s.FontSize(uiSize), s.TextColor(colorText))
				ui.Row().Style(s.Gap(4)).Children(func() {
					nStyle := styleSecondaryButton
					oStyle := styleSecondaryButton
					if sortDesc {
						nStyle = styleAccentButton
					} else {
						oStyle = styleAccentButton
					}
					ui.Button("最新优先").Style(nStyle, s.FontSize(btnSize), s.Padding(4, 9)).OnClick(func() {
						state.SetSortDesc(true)
					})
					ui.Button("最早优先").Style(oStyle, s.FontSize(btnSize), s.Padding(4, 9)).OnClick(func() {
						state.SetSortDesc(false)
					})
				})
			})
		})
	})
}

// renderMonthCalendar renders the compact 7-column sidebar month calendar filtering local memos instantaneously.
func renderMonthCalendar(state *AppState) {
	ui.Dynamic(func() {
		year := state.CalYear.Get()
		month := state.CalMonth.Get()
		activity := state.AllActivity.Get()
		selectedDate := state.SelectedDate.Get()
		uiSize := float32(state.UIFontSize.Get())

		now := time.Now()
		todayKey := now.Format("2006-01-02")

		firstOfMonth := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
		startWeekday := int(firstOfMonth.Weekday())
		gridStart := firstOfMonth.AddDate(0, 0, -startWeekday)

		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, 2)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.ButtonBase().Style(
					s.Padding(2, 4),
					s.Radius(6),
					s.Background(s.Hex("#00000000")),
					s.Hover(s.Background(colorSubtleHover)),
				).Tooltip("点击打开完整月历视图").OnClick(func() {
					state.OpenCalendar()
				}).Children(func() {
					ui.Text(fmt.Sprintf("%d年%d月", year, month)).Style(
						s.FontSize(uiSize),
						s.FontWeight(s.Semibold),
						s.TextColor(colorText),
					)
				})

				ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
					ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("上个月").OnClick(func() {
						state.ShiftMonth(-1)
					}).Children(func() {
						ui.Icon(iconChevronLeft).Style(s.Width(13), s.Height(13))
					})
					ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("下个月").OnClick(func() {
						state.ShiftMonth(1)
					}).Children(func() {
						ui.Icon(iconChevronRight).Style(s.Width(13), s.Height(13))
					})
				})
			})

			weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				for _, wd := range weekdays {
					ui.Box().Style(s.Grow(1), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(wd).Style(s.FontSize(11), s.TextColor(colorTextFaint))
					})
				}
			})

			for week := 0; week < 6; week++ {
				if week == 5 {
					rowFirst := gridStart.AddDate(0, 0, week*7)
					if int(rowFirst.Month()) != month {
						continue
					}
				}
				w := week
				ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for d := 0; d < 7; d++ {
						day := gridStart.AddDate(0, 0, w*7+d)
						inMonth := int(day.Month()) == month
						dateKey := day.Format("2006-01-02")
						count := activity[dateKey]
						isToday := dateKey == todayKey
						isSelected := dateKey == selectedDate

						bg := s.Hex("#00000000")
						fg := colorText
						if !inMonth {
							fg = colorTextFaint
						}
						if count > 0 && inMonth {
							bg, fg = calendarHeatColors(count)
						}
						if isSelected && count == 0 {
							bg = colorSubtleBg
							fg = colorText
						}

						cellAttrs := []s.Attr{
							s.Grow(1),
							s.Height(26),
							s.Radius(7),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(bg),
							s.TextColor(fg),
							s.Hover(s.Background(colorSubtleHover)),
						}
						if isSelected {
							borderCol := colorBorderHover
							if count > 0 {
								borderCol = colorAccentHover
							}
							cellAttrs = append(cellAttrs, s.BorderWidth(2), s.BorderColor(borderCol))
						} else if isToday {
							cellAttrs = append(cellAttrs, s.BorderWidth(1), s.BorderColor(colorText))
						}
						if count >= 4 && inMonth {
							cellAttrs = append(cellAttrs, s.Hover(s.Background(colorAccentHover)))
						}

						tip := dateKey
						if count > 0 {
							tip = fmt.Sprintf("%s · %d 条笔记", dateKey, count)
						}
						dk := dateKey
						ui.ButtonBase().Style(cellAttrs...).Tooltip(tip).OnClick(func() {
							state.SelectDate(dk)
						}).Children(func() {
							weight := s.Regular
							if isToday || count > 0 || isSelected {
								weight = s.Medium
							}
							ui.Text(fmt.Sprintf("%d", day.Day())).Style(s.FontSize(12), s.FontWeight(weight))
						})
					}
				})
			}
		})
	})
}

// calendarHeatColors maps a day's memo count to a 4-step slate-blue intensity ramp.
func calendarHeatColors(count int) (bg, fg s.Color) {
	switch {
	case count >= 7:
		return colorCalL4Bg, colorCalL4Text
	case count >= 4:
		return colorCalL3Bg, colorCalL3Text
	case count >= 2:
		return colorCalL2Bg, colorCalL2Text
	default:
		return colorCalL1Bg, colorCalL1Text
	}
}

func renderViewsSection(state *AppState) {
	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		activeView := state.ActiveView.Get()
		pageMode := state.PageMode.Get()
		activeTag := state.ActiveTag.Get()

		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 6, 4, 6), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("视图").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colorTextFaint))
			})

			items := []struct {
				id    ViewFilter
				label string
				icon  *ui.SVG
			}{
				{ViewTasks, "未完成待办", iconListChecks},
				{ViewAttachments, "含附件", iconPaperclip},
				{ViewPinned, "已置顶", iconPin},
				{ViewArchived, "已归档", iconArchive},
			}
			for _, it := range items {
				item := it
				selected := pageMode == PageTimeline && activeView == item.id && activeTag == ""
				bg := s.Hex("#00000000")
				fg := colorTextMuted
				if selected {
					bg = colorActiveNavBg
					fg = colorText
				}
				ui.ButtonBase().Style(
					s.Width(s.Fill),
					s.Padding(6, 8),
					s.Radius(7),
					s.Gap(8),
					s.Align(s.Center),
					s.Justify(s.Start),
					s.Background(bg),
					s.TextColor(fg),
					s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
				).OnClick(func() {
					if selected {
						state.SelectView(ViewAll)
					} else {
						state.SelectView(item.id)
					}
				}).Children(func() {
					ui.Icon(item.icon).Style(s.Width(14), s.Height(14))
					ui.Text(item.label).Style(s.FontSize(uiSize))
				})
			}
		})
	})
}

// renderTagTreeSection renders a stable multi-level hierarchical tag tree (parent -> child -> grandchild).
func renderTagTreeSection(state *AppState) {
	ui.Dynamic(func() {
		tree := state.TagTree.Get()
		activeTag := state.ActiveTag.Get()
		collapsed := state.CollapsedTags.Get()
		uiSize := float32(state.UIFontSize.Get())

		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			tagHeaderMenu := func(menu *ui.Menu) {
				menu.Item("展开全部标签").OnClick(func() {
					state.CollapsedTags.Set(map[string]bool{})
				})
				menu.Item("折叠全部子标签").OnClick(func() {
					all := make(map[string]bool)
					var walk func([]*memos.TagNode)
					walk = func(nodes []*memos.TagNode) {
						for _, n := range nodes {
							if len(n.Children) > 0 {
								all[n.FullPath] = true
								walk(n.Children)
							}
						}
					}
					walk(state.TagTree.Peek())
					state.CollapsedTags.Set(all)
				})
				menu.Separator()
				menu.Item("立即同步标签").OnClick(func() { state.ManualRefresh() })
			}

			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 6, 4, 6), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("标签").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colorTextFaint))
				btn := ui.ButtonBase().Style(styleIconButton, s.Padding(3)).Label("标签选项").Children(func() {
					ui.Icon(iconMore).Style(s.Width(13), s.Height(13))
				})
				btn.PopoverMenuButton(tagHeaderMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.End},
				})
			})

			if len(tree) == 0 {
				ui.Text("暂无标签").Style(s.FontSize(uiSize-1), s.TextColor(colorTextFaint), s.Padding(4, 8))
				return
			}

			for _, root := range tree {
				renderTagTreeNode(state, root, 0, uiSize, activeTag, collapsed)
			}
		})
	})
}

func renderTagTreeNode(state *AppState, node *memos.TagNode, depth int, uiSize float32, activeTag string, collapsed map[string]bool) {
	hasChildren := len(node.Children) > 0
	isCollapsed := collapsed[node.FullPath]
	isActive := activeTag == node.FullPath

	bg := s.Hex("#00000000")
	fg := colorTextMuted
	iconCol := colorTextFaint
	if isActive {
		bg = colorTagBg
		fg = colorTagText
		iconCol = colorTagText
	}

	padLeft := float32(6 + depth*15)
	fullPath := node.FullPath
	totalCount := node.TotalCount()

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(0, 4, 0, padLeft),
		s.Radius(7),
		s.Background(bg),
		s.Hover(s.Background(colorSubtleHover)),
	).Children(func() {
		if hasChildren {
			chev := iconChevronDown
			if isCollapsed {
				chev = iconChevronRight
			}
			ui.ButtonBase().Style(
				s.Width(18),
				s.Height(24),
				s.Radius(5),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.TextColor(colorTextFaint),
				s.Background(s.Hex("#00000000")),
				s.Hover(s.Background(colorSubtleBg), s.TextColor(colorText)),
			).Label("展开或折叠子标签").OnClick(func() {
				state.ToggleTagExpanded(fullPath)
			}).Children(func() {
				ui.Icon(chev).Style(s.Width(11), s.Height(11))
			})
		} else {
			ui.Box().Style(s.Width(18), s.Height(24))
		}

		ui.ButtonBase().Style(
			s.Grow(1),
			s.Padding(5, 4),
			s.Gap(6),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Background(s.Hex("#00000000")),
			s.TextColor(fg),
		).Tooltip("#" + fullPath).OnClick(func() {
			state.SelectTag(fullPath)
		}).Children(func() {
			ui.Row().Style(s.Grow(1), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Icon(iconTag).Style(s.Width(13), s.Height(13), s.TextColor(iconCol))
				weight := s.Regular
				if isActive {
					weight = s.Medium
				}
				ui.Text(node.Segment).Style(s.FontSize(uiSize), s.FontWeight(weight), s.MaxLines(1))
			})
			ui.Text(fmt.Sprintf("%d", totalCount)).Style(s.FontSize(11), s.TextColor(colorTextFaint))
		})
	})

	if hasChildren && !isCollapsed {
		for _, child := range node.Children {
			renderTagTreeNode(state, child, depth+1, uiSize, activeTag, collapsed)
		}
	}
}

// renderThemeSwitch draws a theme-aligned pill switch matching Memos Web (no bright-blue accent).
func renderThemeSwitch(on *ui.Signal[bool], label string, onChange func(bool)) {
	ui.Dynamic(func() {
		checked := on.Get()
		trackBg := colorSubtleBg
		trackBorder := colorBorder
		thumbBg := colorTextMuted
		justify := s.Start
		if checked {
			trackBg = colorText
			trackBorder = colorText
			thumbBg = colorCard
			justify = s.End
		}
		ui.ButtonBase().Style(
			s.Width(40),
			s.Height(22),
			s.Padding(2),
			s.Radius(999),
			s.Align(s.Center),
			s.Justify(justify),
			s.Background(trackBg),
			s.BorderWidth(1),
			s.BorderColor(trackBorder),
		).Label(label).Role(ui.RoleSwitch).Checked(checked).OnClick(func() {
			next := !on.Peek()
			if onChange != nil {
				onChange(next)
			} else {
				on.Set(next)
			}
		}).Children(func() {
			ui.Box().Style(
				s.Width(16),
				s.Height(16),
				s.Radius(999),
				s.Background(thumbBg),
			)
		})
	})
}

// renderSearchOverlay displays a centered floating command-palette search modal matching Focus Mode.
func renderSearchOverlay(state *AppState) {
	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		// Dimmed clickable backdrop to dismiss the floating search modal
		ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(0),
			s.Background(s.RGBA(20, 20, 19, 0.42)),
		).Label("关闭搜索").OnClick(func() {
			state.ShowSearch.Set(false)
		})

		// Vertically & horizontally centered command palette (matching Focus Mode overlay)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28, 36),
		).Children(func() {
			renderSearchPanelCard(state)
		})
	})
}

func renderSearchPanelCard(state *AppState) {
	card := ui.Column().Style(
		styleCard,
		s.Width(s.Fill),
		s.MaxWidth(700),
		s.Padding(18, 20),
		s.Radius(14),
		s.Gap(12),
	)
	// Absorb pointer events inside the modal card so clicking empty card padding never dismisses it.
	card.OnPointer(func(ui.PointerEvent) {})
	card.Children(func() {
		// Mode switcher: Keyword Search vs AI Semantic Vector Search
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			metaSize := uiSize - 1
			if metaSize < 11 {
				metaSize = 11
			}
			aiMode := state.AISearchMode.Get()
			vecSt := state.VecStats.Get()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Gap(4), s.Padding(3), s.Radius(9), s.Background(colorSubtleBg)).Children(func() {
					kwSt := styleGhostButton
					aiSt := styleGhostButton
					if aiMode {
						aiSt = styleSecondaryButton
					} else {
						kwSt = styleSecondaryButton
					}
					ui.Button("关键词搜索").Style(kwSt, s.FontSize(metaSize), s.Padding(4, 10)).OnClick(func() {
						state.AISearchMode.Set(false)
					})
					ui.ButtonBase().Style(aiSt, s.Gap(4), s.Padding(4, 10), s.Align(s.Center)).OnClick(func() {
						state.AISearchMode.Set(true)
					}).Children(func() {
						ui.Icon(iconSparkles).Style(s.Width(12), s.Height(12))
						ui.Text("AI 语义搜索").Style(s.FontSize(metaSize))
					})
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if aiMode && vecSt.Count > 0 {
						ui.Text(fmt.Sprintf("向量库 %d 条 · %d 维", vecSt.Count, vecSt.Dimension)).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
					}
					ui.ButtonBase().Style(styleIconButton, s.Padding(5)).Label("关闭搜索").Tooltip("关闭悬浮搜索 (Esc)").OnClick(func() {
						state.ShowSearch.Set(false)
					}).Children(func() {
						ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
					})
				})
			})
		})

		// Search input row (rebuilds ONLY when UIFontSize or AISearchMode changes, preserving typing focus)
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(iconSearch).Style(s.Width(18), s.Height(18), s.TextColor(colorTextMuted))
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				aiMode := state.AISearchMode.Get()
				ph := "搜索关键词或输入 #标签（例如 #日记/学习 笔记）..."
				if aiMode {
					ph = "输入自然语言描述要找的笔记内容，按回车执行 AI 语义检索..."
				}
				ui.TextInput(state.SearchQuery).
					Placeholder(ph).
					OnChange(func() {
						if !state.AISearchMode.Peek() {
							state.ApplyLocalFilter()
						}
					}).
					OnSubmit(func() {
						if state.AISearchMode.Peek() {
							state.RunAISearch()
							return
						}
						state.ApplyLocalFilter()
						state.ShowSearch.Set(false)
					}).
					Style(
						s.Grow(1),
						s.FontSize(uiSize+2),
						s.Background(colorCard),
						s.BorderWidth(0),
						s.Padding(4, 2),
					)
			})
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				metaSize := uiSize - 1
				if metaSize < 11 {
					metaSize = 11
				}
				aiMode := state.AISearchMode.Get()
				q := strings.TrimSpace(state.SearchQuery.Get())
				if aiMode {
					lbl := "AI 搜索"
					if state.AISearchLoading.Get() {
						lbl = "检索中..."
					}
					ui.Button(lbl).Style(styleAccentButton, s.FontSize(metaSize), s.Padding(4, 10)).OnClick(func() {
						state.RunAISearch()
					})
					return
				}
				matched := state.TotalMatched.Get()
				if q != "" {
					ui.Text(fmt.Sprintf("%d 条匹配", matched)).Style(
						s.FontSize(metaSize),
						s.Padding(3, 9),
						s.Radius(999),
						s.Background(colorTagBg),
						s.TextColor(colorTagText),
					)
					ui.Button("清空").Style(styleGhostButton, s.FontSize(metaSize), s.Padding(3, 7)).OnClick(func() {
						state.SearchQuery.Set("")
						state.ApplyLocalFilter()
					})
				}
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

		// Reactive body: AI Semantic Search view OR Keyword + Tag Filter view
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			metaSize := uiSize - 1
			if metaSize < 11 {
				metaSize = 11
			}
			smallSize := uiSize - 2
			if smallSize < 10 {
				smallSize = 10
			}
			if state.AISearchMode.Get() {
				vecSt := state.VecStats.Get()
				loading := state.AISearchLoading.Get()
				errMsg := state.AISearchError.Get()
				hits := state.AISearchResults.Get()
				embBusy := state.EmbeddingBusy.Get()
				embProg := state.EmbeddingProgress.Get()

				if errMsg != "" {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(9, 12),
						s.Radius(8),
						s.Background(colorDangerBg),
						s.BorderWidth(1),
						s.BorderColor(colorDanger),
					).Children(func() {
						ui.Text(errMsg).Style(s.FontSize(metaSize), s.TextColor(colorDanger))
					})
				}

				if vecSt.Count == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(18, 0), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text("尚未建立本地向量索引").Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
						if embProg != "" {
							ui.Text(embProg).Style(s.FontSize(metaSize), s.TextColor(colorTagText))
						} else {
							ui.Text("配置 Embedding 模型并嵌入笔记后，即可按语义相似度检索。").Style(s.FontSize(metaSize), s.TextColor(colorTextMuted))
						}
						ui.Row().Style(s.Gap(8)).Children(func() {
							embLbl := "立即嵌入笔记"
							if embBusy {
								embLbl = "嵌入中..."
							}
							ui.Button(embLbl).Style(styleAccentButton, s.FontSize(metaSize)).OnClick(func() {
								state.ReembedAllMemos(false)
							})
							ui.Button("前往 AI 设置").Style(styleSecondaryButton, s.FontSize(metaSize)).OnClick(func() {
								state.ShowSearch.Set(false)
								state.OpenSettings(TabAI)
							})
						})
					})
				} else if loading {
					ui.Box().Style(s.Width(s.Fill), s.Padding(24, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("正在生成查询向量并检索相似笔记...").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted))
					})
				} else if len(hits) == 0 {
					ui.Box().Style(s.Width(s.Fill), s.Padding(22, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("输入描述并按回车开始 AI 语义搜索").Style(s.FontSize(uiSize), s.TextColor(colorTextFaint))
					})
				} else {
					ui.Text(fmt.Sprintf("语义相关结果 (%d)", len(hits))).Style(s.FontSize(metaSize), s.FontWeight(s.Medium), s.TextColor(colorTextMuted))
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							for _, hit := range hits {
								m := hit.Memo
								scorePct := int(hit.Score * 100)
								if scorePct < 0 {
									scorePct = 0
								}
								snippet := calendarSnippet(m)
								dateStr := memos.FormatMemoDate(m.Timestamp(), time.Now())
								ui.ButtonBase().Style(
									s.Width(s.Fill),
									s.Padding(9, 12),
									s.Radius(9),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(10),
									s.Background(s.Hex("#00000000")),
									s.Hover(s.Background(colorSubtleHover)),
								).OnClick(func() {
									state.ShowSearch.Set(false)
									state.OpenReadingView(m)
								}).Children(func() {
									ui.Text(snippet).Style(s.Grow(1), s.FontSize(uiSize), s.TextColor(colorText), s.MaxLines(1))
									ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
										ui.Text(fmt.Sprintf("%d%%", scorePct)).Style(
											s.FontSize(smallSize),
											s.FontWeight(s.Medium),
											s.Padding(2, 7),
											s.Radius(999),
											s.Background(colorTagBg),
											s.TextColor(colorTagText),
										)
										ui.Text(dateStr).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
									})
								})
							}
						})
					})
				}

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("↵ 执行向量检索 · 点击结果打开悬浮阅读视图").Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
					ui.Button("增量更新索引").Style(styleGhostButton, s.FontSize(metaSize), s.Padding(2, 8)).OnClick(func() {
						state.ReembedAllMemos(false)
					})
				})
				return
			}

			activeView := state.ActiveView.Get()
			query := strings.TrimSpace(state.SearchQuery.Get())
			allTags := state.AllTagCounts.Get()
			matchedItems := state.Memos.Get()
			totalMatched := state.TotalMatched.Get()

			// Quick scope pills
			scopes := []struct {
				v     ViewFilter
				label string
			}{
				{ViewAll, "全部"},
				{ViewTasks, "未完成待办"},
				{ViewAttachments, "含附件"},
				{ViewPinned, "已置顶"},
				{ViewArchived, "已归档"},
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("范围").Style(s.FontSize(metaSize), s.FontWeight(s.Medium), s.TextColor(colorTextFaint))
				for _, sc := range scopes {
					item := sc
					st := styleGhostButton
					if activeView == item.v {
						st = stylePillButton
					}
					ui.Button(item.label).Style(st, s.FontSize(metaSize), s.Padding(4, 10)).OnClick(func() {
						state.ActiveView.Set(item.v)
						state.ApplyLocalFilter()
					})
				}
			})

			// Dynamic tag chips filtered by current #token or top tags by count
			if len(allTags) > 0 {
				tagFilter := ""
				for _, tok := range strings.Fields(strings.ToLower(query)) {
					if strings.HasPrefix(tok, "#") {
						tagFilter = strings.TrimPrefix(tok, "#")
					}
				}
				type tagItem struct {
					name  string
					count int
				}
				var candidates []tagItem
				for k, c := range allTags {
					if tagFilter == "" || strings.Contains(strings.ToLower(k), tagFilter) {
						candidates = append(candidates, tagItem{name: k, count: c})
					}
				}
				sort.Slice(candidates, func(i, j int) bool {
					if candidates[i].count != candidates[j].count {
						return candidates[i].count > candidates[j].count
					}
					return candidates[i].name < candidates[j].name
				})
				if len(candidates) > 10 {
					candidates = candidates[:10]
				}
				if len(candidates) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("标签").Style(s.FontSize(metaSize), s.FontWeight(s.Medium), s.TextColor(colorTextFaint))
						for _, cand := range candidates {
							tName := cand.name
							ui.Button(fmt.Sprintf("#%s · %d", tName, cand.count)).
								Style(stylePillButton, s.FontSize(metaSize), s.Padding(3, 9)).
								OnClick(func() {
									insertSearchTag(state.SearchQuery, tName)
									state.ApplyLocalFilter()
								})
						}
					})
				}
			}

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Results header + bounded scrollable preview list
			sectionLabel := "最近笔记"
			if query != "" || activeView != ViewAll {
				sectionLabel = fmt.Sprintf("匹配结果 (%d)", totalMatched)
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(sectionLabel).Style(s.FontSize(metaSize), s.FontWeight(s.Medium), s.TextColor(colorTextMuted))
				if totalMatched > 8 {
					ui.Button(fmt.Sprintf("在时间线查看全部 %d 条", totalMatched)).
						Style(styleGhostButton, s.FontSize(metaSize), s.Padding(2, 8)).
						OnClick(func() {
							state.ApplyLocalFilter()
							state.ShowSearch.Set(false)
						})
				}
			})

			if len(matchedItems) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(22, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("没有找到匹配的笔记").Style(s.FontSize(uiSize), s.TextColor(colorTextFaint))
				})
			} else {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(300)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						limit := len(matchedItems)
						if limit > 8 {
							limit = 8
						}
						for i := 0; i < limit; i++ {
							m := matchedItems[i]
							mName := m.Name
							snippet := calendarSnippet(m)
							dateStr := memos.FormatMemoDate(m.Timestamp(), time.Now())
							tags := memos.ExtractTags(m)
							ui.ButtonBase().Style(
								s.Width(s.Fill),
								s.Padding(9, 12),
								s.Radius(9),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(10),
								s.Background(s.Hex("#00000000")),
								s.Hover(s.Background(colorSubtleHover)),
							).OnClick(func() {
								state.ShowSearch.Set(false)
								state.OpenMemoByID(mName)
							}).Children(func() {
								ui.Text(snippet).Style(s.Grow(1), s.FontSize(uiSize), s.TextColor(colorText), s.MaxLines(1))
								ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									if len(tags) > 0 {
										ui.Text("#"+tags[0]).Style(
											s.FontSize(smallSize),
											s.Padding(2, 7),
											s.Radius(999),
											s.Background(colorTagBg),
											s.TextColor(colorTagText),
										)
									}
									ui.Text(dateStr).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
								})
							})
						}
					})
				})
			}

			// Footer keyboard hints bar
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("↵ 应用筛选到时间线 · 点击结果直达笔记").Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
				ui.Text("Esc 关闭").Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
			})
		})
	})
}

func insertSearchTag(qSig *ui.Signal[string], tag string) {
	cur := strings.TrimSpace(qSig.Peek())
	token := "#" + tag
	if cur == "" {
		qSig.Set(token + " ")
		return
	}
	parts := strings.Fields(cur)
	// Replace trailing partial #token if user was typing a tag
	if len(parts) > 0 && strings.HasPrefix(parts[len(parts)-1], "#") {
		parts[len(parts)-1] = token
		qSig.Set(strings.Join(parts, " ") + " ")
		return
	}
	for _, p := range parts {
		if strings.EqualFold(p, token) {
			return
		}
	}
	qSig.Set(cur + " " + token + " ")
}

func renderTimelineView(state *AppState, onPickFile func()) {
	feedScroll := ui.NewScrollState()
	pullStage := ui.NewSignal(0) // 0: idle, 1: pulling, 2: ready, 3: syncing
	const (
		pullThreshold float32 = 200
		pullDeadzone  float32 = 24
	)

	springReturn := ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.28}}
	springHold := ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.24}}
	wheelPullAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 130 * time.Millisecond, Bounce: 0.2}}
	fadeAnim := ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}

	feedY := ui.NewAnimated(0, springReturn)
	pillY := ui.NewAnimated(-18, springReturn)
	pillScale := ui.NewAnimated(0.72, springReturn)
	pillOpacity := ui.NewAnimated(0, fadeAnim)
	iconRot := ui.NewAnimated(0, ui.Snappy)

	var (
		lastAutoLoad        time.Time
		lastPullTime        time.Time
		lastPullRefresh     time.Time
		lastScrolledAwayAt  time.Time
		pullRefreshStarted  time.Time
		pullAccum           float32
		bottomAccum         float32
		pullGen             int
		pullRefreshing      bool
		gestureStartedAtTop bool
	)

	rubberOffset := func(accum float32) float32 {
		if accum <= 0 {
			return 0
		}
		return ui.Rubberband(accum*0.65, 0, 0, 140)
	}
	bottomRubber := func(accum float32) float32 {
		if accum <= 0 {
			return 0
		}
		return -ui.Rubberband(accum*0.9, 0, 0, 96)
	}
	setPullStage := func(stage int) {
		if pullStage.Peek() != stage {
			pullStage.Set(stage)
		}
	}
	springBackIdle := func() {
		pullAccum = 0
		bottomAccum = 0
		pullGen++
		setPullStage(0)
		iconRot.Stop()
		feedY.Animate(0, springReturn)
		pillY.Animate(-18, springReturn)
		pillScale.Animate(0.72, springReturn)
		pillOpacity.Animate(0, fadeAnim)
		iconRot.Animate(0, springReturn)
	}
	finishPullRefresh := func() {
		if !pullRefreshing {
			return
		}
		pullRefreshing = false
		springBackIdle()
	}
	triggerPullRefresh := func() {
		pullAccum = 0
		bottomAccum = 0
		pullGen++
		pullRefreshing = true
		now := time.Now()
		lastPullRefresh = now
		pullRefreshStarted = now
		setPullStage(3)
		feedY.Animate(50, springHold)
		pillY.Animate(6, springHold)
		pillScale.Animate(1.0, springHold)
		pillOpacity.Animate(1, fadeAnim)
		iconRot.Play([]ui.Keyframe{
			{At: 0, Value: 0},
			{At: 720 * time.Millisecond, Value: 360, Ease: ui.Linear},
		}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
		state.ManualRefresh()
		if !state.Syncing.Peek() {
			// Guard against early return when server is unconfigured.
			finishPullRefresh()
		}
	}

	ui.Watch(func() bool { return state.Syncing.Get() }, func(syncing, prev bool) {
		if prev && !syncing && pullRefreshing {
			const minHold = 300 * time.Millisecond
			if elapsed := time.Since(pullRefreshStarted); elapsed < minHold {
				time.AfterFunc(minHold-elapsed, func() {
					state.post(finishPullRefresh)
				})
			} else {
				finishPullRefresh()
			}
		}
	})

	ui.ScrollView().
		TrackScroll(feedScroll).
		OnScroll(func(ev ui.ScrollEvent) bool {
			y := feedScroll.Y()
			maxY := feedScroll.MaxY()

			// Auto-load more local memos when scrolling near the bottom.
			if ev.DY > 0 && time.Since(lastAutoLoad) > 220*time.Millisecond {
				if maxY > 0 && y >= maxY-160 && len(state.Memos.Peek()) < state.TotalMatched.Peek() {
					lastAutoLoad = time.Now()
					state.ShowMoreLocal()
				}
			}

			if y > 1 {
				gestureStartedAtTop = false
				lastScrolledAwayAt = time.Now()
			}

			if pullRefreshing {
				return false
			}

			switch ev.Phase {
			case ui.ScrollBegan:
				gestureStartedAtTop = y <= 1
			case ui.ScrollEnded:
				if gestureStartedAtTop && pullAccum >= pullThreshold && !state.Syncing.Peek() && time.Since(lastPullRefresh) > 2*time.Second {
					triggerPullRefresh()
				} else if pullAccum > 0 || bottomAccum > 0 {
					springBackIdle()
				}
				gestureStartedAtTop = false
				return false
			case ui.ScrollCanceled:
				if pullAccum > 0 || bottomAccum > 0 {
					springBackIdle()
				}
				gestureStartedAtTop = false
				return false
			}

			if ev.Momentum {
				return false
			}

			// Bottom elastic overscroll when already at the bottom edge.
			if ev.DY > 0 && (maxY <= 0 || y >= maxY-1) {
				if pullAccum > 0 {
					springBackIdle()
				}
				now := time.Now()
				if now.Sub(lastPullTime) > 500*time.Millisecond {
					bottomAccum = 0
				}
				lastPullTime = now
				bottomAccum += ev.DY

				target := bottomRubber(bottomAccum)
				idleDelay := 260 * time.Millisecond
				if ev.Phase == ui.ScrollNoPhase {
					feedY.Animate(target, wheelPullAnim)
					idleDelay = 140 * time.Millisecond
				} else {
					feedY.Jump(target)
				}

				pullGen++
				gen := pullGen
				time.AfterFunc(idleDelay, func() {
					state.post(func() {
						if gen == pullGen && bottomAccum > 0 && !pullRefreshing {
							springBackIdle()
						}
					})
				})
				return false
			}

			if ev.DY > 0 || y > 1 {
				if pullAccum > 0 || bottomAccum > 0 {
					springBackIdle()
				}
				return false
			}

			// Top elastic overscroll & deliberate pull-to-refresh.
			if ev.DY < 0 && y <= 1 {
				if bottomAccum > 0 {
					springBackIdle()
				}
				now := time.Now()
				if now.Sub(lastPullTime) > 650*time.Millisecond {
					pullAccum = 0
				}
				lastPullTime = now

				// Prevent accidental triggers when scrolling back to the top from further down:
				// - Trackpad: gesture must have started while already at the top.
				// - Mouse wheel: require a brief pause after hitting top.
				canTriggerRefresh := !state.Syncing.Peek() && time.Since(lastPullRefresh) > 2*time.Second
				if ev.Phase == ui.ScrollNoPhase {
					if time.Since(lastScrolledAwayAt) < 350*time.Millisecond {
						canTriggerRefresh = false
					}
				} else if !gestureStartedAtTop {
					canTriggerRefresh = false
				}

				prevStage := pullStage.Peek()
				pullAccum += -ev.DY

				offset := rubberOffset(pullAccum)
				if !canTriggerRefresh {
					// Still give gentle elastic top-edge bounce without showing/triggering refresh.
					softOffset := ui.Rubberband(pullAccum*0.5, 0, 0, 56)
					idleDelay := 260 * time.Millisecond
					if ev.Phase == ui.ScrollNoPhase {
						feedY.Animate(softOffset, wheelPullAnim)
						idleDelay = 140 * time.Millisecond
					} else {
						feedY.Jump(softOffset)
					}
					pullGen++
					gen := pullGen
					time.AfterFunc(idleDelay, func() {
						state.post(func() {
							if gen == pullGen && pullAccum > 0 && !pullRefreshing {
								springBackIdle()
							}
						})
					})
					return false
				}

				effective := pullAccum - pullDeadzone
				if effective < 0 {
					effective = 0
				}
				progress := effective / (pullThreshold - pullDeadzone)
				if progress > 1 {
					progress = 1
				}
				opacity := progress * 1.35
				if opacity > 1 {
					opacity = 1
				}
				targetPillY := offset*0.30 - 10
				if targetPillY > 14 {
					targetPillY = 14
				}

				idleDelay := 300 * time.Millisecond
				if ev.Phase == ui.ScrollNoPhase {
					idleDelay = 220 * time.Millisecond
					feedY.Animate(offset, wheelPullAnim)
					pillY.Animate(targetPillY, wheelPullAnim)
					pillScale.Animate(0.76+0.24*progress, wheelPullAnim)
					pillOpacity.Animate(opacity, fadeAnim)
					iconRot.Animate(effective*1.8, wheelPullAnim)
					if pullAccum >= pullThreshold {
						triggerPullRefresh()
						return false
					}
				} else {
					feedY.Jump(offset)
					pillY.Jump(targetPillY)
					pillOpacity.Jump(opacity)
					iconRot.Jump(effective * 1.8)
					if pullAccum >= pullThreshold && prevStage < 2 {
						pillScale.Play([]ui.Keyframe{
							{At: 0, Value: 1.0},
							{At: 85 * time.Millisecond, Value: 1.14, Ease: ui.EaseOut},
							{At: 240 * time.Millisecond, Value: 1.0, Ease: ui.EaseInOut},
						})
					} else if pullAccum < pullThreshold {
						pillScale.Jump(0.76 + 0.24*progress)
					}
				}

				if pullAccum >= pullThreshold {
					setPullStage(2)
				} else if pullAccum >= pullDeadzone {
					setPullStage(1)
				}

				pullGen++
				gen := pullGen
				time.AfterFunc(idleDelay, func() {
					state.post(func() {
						if gen == pullGen && pullAccum > 0 && !pullRefreshing {
							springBackIdle()
						}
					})
				})
			}
			return false
		}).
		Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Direction(s.Stacked), s.Width(s.Fill)).Children(func() {
			// Layer 1 (underneath): Elastic pull-to-refresh pill revealed as the feed pulls down
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.Center),
				s.Padding(12, 0, 0, 0),
				ui.LivePose(ui.AnimatedPose{Y: pillY, Scale: pillScale}),
				ui.LiveOpacity(pillOpacity),
			).Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					stage := pullStage.Get()

					label := "继续下拉刷新..."
					bg := colorSubtleBg
					fg := colorTextMuted
					borderCol := colorBorder
					switch stage {
					case 3:
						label = "正在同步云端笔记..."
						bg = colorTagBg
						fg = colorTagText
						borderCol = colorTagBg
					case 2:
						label = "松开立即刷新"
						bg = colorTagBg
						fg = colorTagText
						borderCol = colorTagBg
					}

					ui.Row().Style(
						s.Gap(6),
						s.Padding(5, 14),
						s.Radius(999),
						s.Align(s.Center),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(borderCol),
						s.TextColor(fg),
					).Children(func() {
						ui.Box().Style(ui.LivePose(ui.AnimatedPose{Rotate: iconRot})).Children(func() {
							ui.Icon(iconRefresh).Style(s.Width(13), s.Height(13))
						})
						ui.Text(label).Style(s.FontSize(uiSize-1), s.FontWeight(s.Medium))
					})
				})
			})

			// Layer 2 (foreground): Timeline feed translated smoothly with rubberband + spring physics
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(colorCanvas),
				ui.LivePose(ui.AnimatedPose{Y: feedY}),
			).Children(func() {
				ui.Dynamic(func() {
					fullWidth := state.TimelineFullWidth.Get()
					cols := state.TimelineCols.Get()
					if cols < 1 {
						cols = 1
					}
					if cols > 3 {
						cols = 3
					}
					maxW := float32(680)
					if fullWidth || cols > 1 {
						maxW = 1400
					}

					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 36, 24)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Gap(12)).Children(func() {
							// Offline notice bar
							ui.Show(func() bool { return state.OfflineMode.Get() }, func() {
								ui.Dynamic(func() {
									uiSize := float32(state.UIFontSize.Get())
									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(8, 14),
										s.Radius(10),
										s.Background(colorSubtleBg),
										s.BorderWidth(1),
										s.BorderColor(colorBorder),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
									).Children(func() {
										ui.Text("离线模式 · 当前正在浏览本地缓存数据").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
										ui.Button("重新连接").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
											state.ManualRefresh()
										})
									})
								})
							})

							// New version available banner
							ui.Show(func() bool { return state.UpdateAvailable.Get() != nil }, func() {
								ui.Dynamic(func() {
									res := state.UpdateAvailable.Get()
									if res == nil {
										return
									}
									uiSize := float32(state.UIFontSize.Get())
									ver := strings.TrimPrefix(res.Latest.Version, "v")
									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(10, 14),
										s.Radius(10),
										s.Background(colorTagBg),
										s.BorderWidth(1),
										s.BorderColor(colorBorder),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(10),
									).Children(func() {
										ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
											ui.Text(fmt.Sprintf("发现新版本 ReMemos v%s（当前 v%s）", ver, res.CurrentVersion)).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorTagText))
											if notes := strings.TrimSpace(res.Latest.Notes); notes != "" {
												ui.Text(notes).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted), s.MaxLines(1))
											}
										})
										ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
											ui.Button("前往下载").Style(styleAccentButton, s.FontSize(uiSize-1), s.Padding(4, 10)).OnClick(func() {
												state.OpenUpdateDownload()
											})
											ui.Button("稍后").Style(styleGhostButton, s.FontSize(uiSize-1), s.Padding(4, 8)).OnClick(func() {
												state.DismissUpdateBanner()
											})
										})
									})
								})
							})

							// Composer card (visible when not in batch mode, archived view, or a single focused memo)
							ui.Show(func() bool {
								return !state.BatchMode.Get() && state.ActiveView.Get() != ViewArchived && state.FocusedMemoID.Get() == ""
							}, func() {
								renderComposer(state, onPickFile)
							})

							// Batch management toolbar (visible when BatchMode is active)
							renderBatchToolbar(state)

							// Active filter chips bar
							renderActiveFiltersBar(state)

							// Error banner
							ui.Show(func() bool { return state.ErrorMsg.Get() != "" }, func() {
								ui.Dynamic(func() {
									msg := state.ErrorMsg.Get()
									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(10, 14),
										s.Radius(10),
										s.Background(colorDangerBg),
										s.BorderWidth(1),
										s.BorderColor(colorDanger),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(10),
									).Children(func() {
										ui.Text(msg).Style(s.FontSize(13), s.TextColor(colorDanger), s.Grow(1))
										ui.Button("关闭").Style(styleGhostButton, s.TextColor(colorDanger)).OnClick(func() {
											state.ErrorMsg.Set("")
										})
									})
								})
							})

							// Memo cards list (1-column list or 2/3-column masonry grid)
							ui.Dynamic(func() {
								items := state.Memos.Get()
								loading := state.Loading.Get()
								uiSize := float32(state.UIFontSize.Get())

								if len(items) == 0 && loading {
									ui.Column().Style(s.Width(s.Fill), s.Padding(44, 0), s.Align(s.Center), s.Gap(8)).Children(func() {
										ui.Text("正在同步笔记...").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted))
									})
									return
								}
								if len(items) == 0 {
									ui.Column().Style(
										s.Width(s.Fill),
										s.Padding(48, 24),
										s.Radius(12),
										s.Background(colorCard),
										s.BorderWidth(1),
										s.BorderColor(colorBorder),
										s.Align(s.Center),
										s.Gap(10),
									).Children(func() {
										ui.Icon(iconBrand).Style(s.Width(28), s.Height(28), s.TextColor(colorTextFaint))
										ui.Text("当前筛选下还没有笔记").Style(s.FontSize(uiSize+1), s.FontWeight(s.Medium), s.TextColor(colorText))
										ui.Text("在上方写下第一条想法，或点击清除筛选查看全部。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
									})
									return
								}

								if cols == 1 {
									ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
										for _, m := range items {
											renderMemoCard(state, m)
										}
									})
									return
								}

								// Multi-column masonry distribution (2 or 3 equal-width columns with Basis(0)+MinWidth(0) so wide inline images never blow out a column)
								buckets := make([][]memos.Memo, cols)
								for i, m := range items {
									buckets[i%cols] = append(buckets[i%cols], m)
								}
								ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Start)).Children(func() {
									for c := 0; c < cols; c++ {
										colItems := buckets[c]
										ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(12)).Children(func() {
											for _, m := range colItems {
												renderMemoCard(state, m)
											}
										})
									}
								})
							})

							// Local pagination footer
							ui.Dynamic(func() {
								shown := len(state.Memos.Get())
								total := state.TotalMatched.Get()
								if shown >= total {
									return
								}
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
									ui.Button(fmt.Sprintf("继续滚动自动加载 · 点击展开更多 (%d / %d)", shown, total)).
										Style(styleGhostButton, s.FontSize(float32(state.UIFontSize.Get()-1)), s.TextColor(colorTextMuted)).
										OnClick(func() { state.ShowMoreLocal() })
								})
							})
						})
					})
				})
			})
		})
	})
}

func renderActiveFiltersBar(state *AppState) {
	ui.Show(func() bool {
		return state.ActiveView.Get() != ViewAll ||
			state.ActiveTag.Get() != "" ||
			state.SelectedDate.Get() != "" ||
			state.FocusedMemoID.Get() != "" ||
			strings.TrimSpace(state.SearchQuery.Get()) != ""
	}, func() {
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			view := state.ActiveView.Get()
			tag := state.ActiveTag.Get()
			date := state.SelectedDate.Get()
			focused := state.FocusedMemoID.Get()
			q := strings.TrimSpace(state.SearchQuery.Get())

			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Gap(6),
				s.Align(s.Center),
				s.Padding(2, 2),
			).Children(func() {
				ui.Text("当前筛选:").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				if focused != "" {
					ui.Button("关联笔记 ×").Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
						state.FocusedMemoID.Set("")
						state.ApplyLocalFilter()
					})
				}
				if view != ViewAll {
					vLabel := map[ViewFilter]string{
						ViewPinned:      "已置顶",
						ViewTasks:       "未完成待办",
						ViewAttachments: "含附件",
						ViewArchived:    "已归档",
					}[view]
					ui.Button(vLabel+" ×").Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
						state.SelectView(ViewAll)
					})
				}
				if tag != "" {
					ui.Button("#"+tag+" ×").Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
						state.SelectTag(tag)
					})
				}
				if date != "" {
					ui.Button("📅 "+date+" ×").Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
						state.SelectDate(date)
					})
				}
				if q != "" {
					ui.Button("搜索: "+q+" ×").Style(stylePillButton, s.FontSize(uiSize-1)).OnClick(func() {
						state.SearchQuery.Set("")
						state.ApplyLocalFilter()
					})
				}
				ui.Button("全部清除").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
					state.ClearFilters()
				})
				if !state.BatchMode.Get() {
					ui.Button("批量管理结果").Style(styleGhostButton, s.FontSize(uiSize-1), s.TextColor(colorTagText)).OnClick(func() {
						state.EnterBatchMode("")
					})
				}
			})
		})
	})
}

func renderComposer(state *AppState, onPickFile func()) {
	ui.Column().Style(styleComposerCard).Children(func() {
		// Top row: editor + top-right [👁 预览] & [⤢ 聚焦] controls
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				edSize := float32(state.EditorFontSize.Get())
				edFont := state.EditorFontFamily.Get()
				_ = state.FontsVersion.Get()
				edAttrs := []s.Attr{
					s.Grow(1),
					s.FontSize(edSize),
					s.Background(colorCard),
					s.BorderWidth(0),
					s.Padding(2, 0),
				}
				if edFont != "" {
					edAttrs = append(edAttrs, s.Font(edFont))
				}
				ta := ui.TextArea(state.Draft).
					Placeholder("此刻的想法...").
					Lines(2, 12).
					OnPaste(func(text string) bool { return handleEditorPaste(state, text) }).
					OnSubmit(func() { state.Publish(state.Draft.Peek(), false) })
				ta.Style(edAttrs...)
				state.RegisterEditorTextArea(state.Draft, ta)
			})

			ui.Dynamic(func() {
				previewOn := state.ComposerPreview.Get()
				pvStyle := styleIconButton
				if previewOn {
					pvStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
				}
				ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
					ui.ButtonBase().Style(pvStyle, s.Padding(5)).Label("Markdown 预览").Tooltip("切换 Markdown 实时预览 (" + ui.ShortcutText(ui.Cmd, ui.KeyP) + ")").OnClick(func() {
						state.ToggleComposerPreview()
					}).Children(func() {
						ui.Icon(iconEye).Style(s.Width(14), s.Height(14))
					})
					ui.ButtonBase().Style(styleIconButton, s.Padding(5)).Label("聚焦模式").Tooltip("聚焦写作模式 (" + ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyF) + ")").OnClick(func() {
						state.ComposerFocus.Set(true)
					}).Children(func() {
						ui.Icon(iconMaximize).Style(s.Width(14), s.Height(14))
					})
				})
			})
		})

		// Live Markdown preview pane when toggled on
		ui.Show(func() bool { return state.ComposerPreview.Get() }, func() {
			ui.Dynamic(func() {
				txt := strings.TrimSpace(state.Draft.Get())
				noteSize := state.NoteFontSize.Get()

				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(10, 12),
					s.Radius(9),
					s.Background(colorCanvas),
					s.BorderWidth(1),
					s.BorderColor(colorBorder),
					s.Gap(6),
				).Children(func() {
					ui.Text("Markdown 实时预览").Style(s.FontSize(11), s.TextColor(colorTextFaint))
					if txt == "" {
						ui.Text("输入标题、列表、待办、**加粗** 或 *斜体* 即可在此实时预览。").Style(s.FontSize(12), s.TextColor(colorTextFaint))
						return
					}
					mdOpts := buildMarkdownOptions(state, noteSize, nil)
					markdown.View(txt, &mdOpts)
				})
			})
		})

		renderComposerPendingAttachments(state)
		renderComposerToolbar(state, onPickFile, false)
	})
}

func attachmentExtBadge(a memos.Attachment) string {
	if idx := strings.LastIndexByte(a.Filename, '.'); idx >= 0 && idx < len(a.Filename)-1 {
		ext := strings.ToUpper(a.Filename[idx+1:])
		if len(ext) <= 5 {
			return ext
		}
	}
	if strings.HasPrefix(strings.ToLower(a.Type), "video/") {
		ext := strings.ToUpper(strings.TrimPrefix(strings.ToLower(a.Type), "video/"))
		if ext == "QUICKTIME" {
			return "MOV"
		}
		if len(ext) <= 5 {
			return ext
		}
	}
	return "VIDEO"
}

func renderComposerPendingAttachments(state *AppState) {
	ui.Show(func() bool { return len(state.PendingAttachments.Get()) > 0 }, func() {
		ui.Dynamic(func() {
			atts := state.PendingAttachments.Get()
			client := state.clientFrom(state.Config.Peek())

			var pendingImages []memos.Attachment
			imgIndexByName := make(map[string]int)
			for _, a := range atts {
				if a.IsImage() {
					imgIndexByName[a.Name] = len(pendingImages)
					pendingImages = append(pendingImages, a)
				}
			}

			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				for _, att := range atts {
					a := att
					attURL := client.AttachmentURL(a)

					if a.IsImage() {
						idx := imgIndexByName[a.Name]
						state.EnsureThumbnail(attURL)
						thumbSig := state.ThumbSignal(attURL)

						ui.Box().Style(
							s.Direction(s.Stacked),
							s.Width(68),
							s.Height(68),
							s.Radius(8),
							s.Overflow(s.Clip),
							s.Background(colorSubtleBg),
							s.BorderWidth(1),
							s.BorderColor(colorBorder),
						).Children(func() {
							ui.ButtonBase().Style(
								s.Width(s.Fill),
								s.Height(s.Fill),
								s.Padding(0),
								s.Radius(0),
								s.Background(s.Hex("#00000000")),
								s.Align(s.Center),
								s.Justify(s.Center),
							).Label("预览图片 " + a.Filename).Tooltip(a.Filename + " · 点击放大预览").OnClick(func() {
								state.OpenLightbox(pendingImages, idx)
							}).Children(func() {
								ui.Dynamic(func() {
									if bmp := thumbSig.Get(); bmp != nil {
										ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
									} else {
										ui.Icon(iconImage).Style(s.Width(20), s.Height(20), s.TextColor(colorTextFaint))
									}
								})
							})

							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(3)).Children(func() {
								ui.ButtonBase().Style(
									s.Width(18),
									s.Height(18),
									s.Radius(999),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Background(s.RGBA(20, 20, 19, 0.72)),
									s.TextColor(s.Hex("#FFFFFF")),
									s.Hover(s.Background(s.RGBA(20, 20, 19, 0.92))),
								).Label("移除附件").Tooltip("移除 " + a.Filename).OnClick(func() {
									state.RemovePendingAttachment(a.Name)
								}).Children(func() {
									ui.Icon(iconClose).Style(s.Width(10), s.Height(10))
								})
							})
						})
						continue
					}

					if a.IsVideo() {
						badge := attachmentExtBadge(a)
						ui.Box().Style(
							s.Direction(s.Stacked),
							s.Width(96),
							s.Height(68),
							s.Radius(8),
							s.Overflow(s.Clip),
							s.Background(s.Hex("#1C1917")),
							s.BorderWidth(1),
							s.BorderColor(colorBorder),
						).Children(func() {
							ui.ButtonBase().Style(
								s.Width(s.Fill),
								s.Height(s.Fill),
								s.Padding(0),
								s.Radius(0),
								s.Background(s.Hex("#00000000")),
								s.Align(s.Center),
								s.Justify(s.Center),
							).Label("视频附件 " + a.Filename).Tooltip(a.Filename + " · 点击打开视频").OnClick(func() {
								if attURL != "" {
									_ = mygo.Shell.OpenExternal(attURL)
								}
							}).Children(func() {
								ui.Box().Style(
									s.Width(28),
									s.Height(28),
									s.Radius(999),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Background(s.RGBA(255, 255, 255, 0.22)),
									s.TextColor(s.Hex("#FFFFFF")),
								).Children(func() {
									ui.Icon(iconPlay).Style(s.Width(12), s.Height(12))
								})
							})

							ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(3)).Children(func() {
									ui.Text(badge).Style(
										s.FontSize(9),
										s.FontWeight(s.Semibold),
										s.Padding(1, 4),
										s.Radius(4),
										s.Background(s.RGBA(0, 0, 0, 0.58)),
										s.TextColor(s.Hex("#F5F5F4")),
									)
									ui.ButtonBase().Style(
										s.Width(18),
										s.Height(18),
										s.Radius(999),
										s.Align(s.Center),
										s.Justify(s.Center),
										s.Background(s.RGBA(20, 20, 19, 0.72)),
										s.TextColor(s.Hex("#FFFFFF")),
										s.Hover(s.Background(s.RGBA(20, 20, 19, 0.92))),
									).Label("移除附件").Tooltip("移除 " + a.Filename).OnClick(func() {
										state.RemovePendingAttachment(a.Name)
									}).Children(func() {
										ui.Icon(iconClose).Style(s.Width(10), s.Height(10))
									})
								})

								ui.Box().Style(
									s.Width(s.Fill),
									s.Padding(2, 5),
									s.Background(s.RGBA(0, 0, 0, 0.58)),
								).Children(func() {
									ui.Text(a.Filename).Style(s.FontSize(9), s.TextColor(s.Hex("#F5F5F4")), s.MaxLines(1))
								})
							})
						})
						continue
					}

					ui.Row().Style(
						s.Gap(6),
						s.Padding(3, 9),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(colorSubtleBg),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
					).Children(func() {
						ui.Icon(iconPaperclip).Style(s.Width(12), s.Height(12), s.TextColor(colorTextMuted))
						ui.Text(a.Filename).Style(s.FontSize(12), s.TextColor(colorText))
						ui.ButtonBase().Style(styleIconButton, s.Padding(2)).Label("移除附件").OnClick(func() {
							state.RemovePendingAttachment(a.Name)
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(11), s.Height(11))
						})
					})
				}
			})
		})
	})
}

func renderComposerToolbar(state *AppState, onPickFile func(), closeFocusOnSave bool) {
	quickInsertOpen := ui.NewSignal(false)

	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		vis := state.DraftVisibility.Get()
		publishing := state.Publishing.Get()
		uploading := state.Uploading.Get()
		weatherBusy := state.WeatherBusy.Get()
		formatBusy := state.AIFormatBusy.Get()
		actionLbl := state.AIActionLabel.Get()
		if actionLbl == "" {
			actionLbl = "排版"
		}
		hasUndo := state.AIFormatUndoText.Get() != "" && state.AIFormatUndoTarget.Get() == "draft"

		visMenu := func(menu *ui.Menu) {
			menu.Item("仅自己 (Private)").OnClick(func() {
				state.DraftVisibility.Set(memos.VisibilityPrivate)
			})
			menu.Item("登录用户可见 (Protected)").OnClick(func() {
				state.DraftVisibility.Set(memos.VisibilityProtected)
			})
			menu.Item("所有人可见 (Public)").OnClick(func() {
				state.DraftVisibility.Set(memos.VisibilityPublic)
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
			s.Padding(4, 0, 0, 0),
		).Children(func() {
			ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
				toolBtn(iconImage, "上传附件", "上传图片或文件附件", func() {
					if onPickFile != nil {
						onPickFile()
					}
				})
				toolBtn(iconCheckSq, "插入待办", "插入待办 ("+ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyL)+")", func() {
					state.InsertAtCursor(state.Draft, "- [ ] ", true)
				})
				toolBtn(iconTag, "插入标签", "插入标签 ("+ui.ShortcutText(ui.Cmd, ui.KeyJ)+")", func() {
					state.InsertAtCursor(state.Draft, "#", false)
				})
				toolBtn(iconBold, "加粗", "插入加粗 ("+ui.ShortcutText(ui.Cmd, ui.KeyB)+")", func() {
					state.InsertAtCursor(state.Draft, "**加粗**", false)
				})
				toolBtn(iconCode, "代码块", "插入代码块 ("+ui.ShortcutText(ui.Cmd, ui.KeyE)+")", func() {
					state.InsertAtCursor(state.Draft, "```\n\n```", true)
				})

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(colorBorder), s.Margin(0, 4))

				renderQuickInsertButton(state, state.Draft, quickInsertOpen)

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

			saveLabel := "保存"
			if publishing {
				saveLabel = "保存中..."
			}
			ui.Button(saveLabel).Style(styleSaveButton, s.FontSize(uiSize)).OnClick(func() {
				state.Publish(state.Draft.Peek(), false)
				if closeFocusOnSave {
					state.ComposerFocus.Set(false)
				}
			})
		})
	})
}

func renderAttachmentsView(state *AppState) {
	attScroll := ui.NewScrollState()
	var lastAttLoad time.Time
	renderElasticScrollView(state, attScroll, func(ev ui.ScrollEvent, st *ui.ScrollState) {
		if ev.DY > 0 && time.Since(lastAttLoad) > 220*time.Millisecond {
			maxY := st.MaxY()
			if maxY > 0 && st.Y() >= maxY-160 && state.AttVisibleLimit.Peek() < len(state.Attachments.Peek()) {
				lastAttLoad = time.Now()
				state.ShowMoreAttachments()
			}
		}
	}, []s.Attr{s.Width(s.Fill), s.Height(s.Fill)}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(24, 28, 40, 28)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(16)).Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					atts := state.Attachments.Get()
					attLimit := state.AttVisibleLimit.Get()
					loading := state.LoadingAtts.Get()

					var galleryImages []memos.Attachment
					imgIndexByName := make(map[string]int)
					for _, a := range atts {
						if a.IsImage() {
							imgIndexByName[a.Name] = len(galleryImages)
							galleryImages = append(galleryImages, a)
						}
					}

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(iconPaperclip).Style(s.Width(18), s.Height(18), s.TextColor(colorTextMuted))
							ui.Text("附件库").Style(s.FontSize(uiSize+5), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text(fmt.Sprintf("%d 项", len(atts))).Style(
								s.FontSize(uiSize-1),
								s.Padding(2, 8),
								s.Radius(999),
								s.Background(colorSubtleBg),
								s.TextColor(colorTextMuted),
							)
						})
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Button("刷新").Style(styleSecondaryButton, s.FontSize(uiSize)).OnClick(func() {
								state.LoadAttachments()
							})
							ui.Button("返回时间线").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
								state.PageMode.Set(PageTimeline)
							})
						})
					})

					if loading && len(atts) == 0 {
						ui.Text("正在加载附件...").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted), s.Padding(24, 0))
						return
					}
					if len(atts) == 0 {
						ui.Column().Style(styleCard, s.Align(s.Center), s.Padding(40, 20), s.Gap(8)).Children(func() {
							ui.Icon(iconImage).Style(s.Width(28), s.Height(28), s.TextColor(colorTextFaint))
							ui.Text("暂无附件").Style(s.FontSize(uiSize+1), s.FontWeight(s.Medium), s.TextColor(colorText))
							ui.Text("在笔记编辑器点击图片按钮或直接拖拽图片到窗口即可上传。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
						})
						return
					}

					visibleAtts := atts
					if attLimit > 0 && len(visibleAtts) > attLimit {
						visibleAtts = visibleAtts[:attLimit]
					}

					client := state.clientFrom(state.Config.Peek())
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12)).Children(func() {
						for _, att := range visibleAtts {
							a := att
							attURL := client.AttachmentURL(a)
							parentMemo := state.MemoForAttachment(a)

							ui.Column().Style(
								s.Width(242),
								s.Background(colorCard),
								s.BorderWidth(1),
								s.BorderColor(colorBorder),
								s.Radius(10),
								s.Overflow(s.Clip),
							).Children(func() {
								if a.IsImage() {
									idx := imgIndexByName[a.Name]
									renderImageTile(state, client, a, s.Of(s.Width(s.Fill), s.Height(140), s.Radius(0), s.BorderWidth(0)), func() {
										state.OpenLightbox(galleryImages, idx)
									})
								} else {
									ui.Box().Style(
										s.Width(s.Fill),
										s.Height(90),
										s.Background(colorSubtleBg),
										s.Align(s.Center),
										s.Justify(s.Center),
									).Children(func() {
										ui.Icon(iconPaperclip).Style(s.Width(24), s.Height(24), s.TextColor(colorTextFaint))
									})
								}
								ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6)).Children(func() {
									ui.Text(a.Filename).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText), s.MaxLines(1))
									if parentMemo != nil {
										snippet := strings.TrimSpace(strings.ReplaceAll(parentMemo.Content, "\n", " "))
										if snippet == "" {
											snippet = memos.FormatMemoDate(parentMemo.Timestamp(), time.Now())
										}
										ui.Text(snippet).Style(s.FontSize(11), s.TextColor(colorTextMuted), s.MaxLines(1))
									}
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										if parentMemo != nil {
											mName := parentMemo.Name
											ui.Button("查看所在笔记").Style(stylePillButton, s.FontSize(11), s.Padding(2, 8)).OnClick(func() {
												state.OpenMemoByID(mName)
											})
										} else {
											ui.Text(a.Type).Style(s.FontSize(11), s.TextColor(colorTextFaint), s.MaxLines(1))
										}
										ui.Row().Style(s.Gap(2)).Children(func() {
											ui.Button("复制链接").Style(styleGhostButton, s.FontSize(11), s.Padding(2, 6)).OnClick(func() {
												state.CopyText(attURL, "已复制附件链接")
											})
										})
									})
								})
							})
						}
					})

					if len(visibleAtts) < len(atts) {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
							ui.Button(fmt.Sprintf("显示更多附件 (%d / %d)", len(visibleAtts), len(atts))).
								Style(styleSecondaryButton, s.FontSize(uiSize)).
								OnClick(func() { state.ShowMoreAttachments() })
						})
					}
				})
			})
		})
	})
}

func appendSnippet(sig *ui.Signal[string], snippet string) {
	cur := sig.Peek()
	if cur != "" && !strings.HasSuffix(cur, "\n") && !strings.HasSuffix(cur, " ") {
		cur += "\n"
	}
	sig.Set(cur + snippet)
}

func appendSnippetInline(sig *ui.Signal[string], snippet string) {
	cur := sig.Peek()
	if cur != "" && !strings.HasSuffix(cur, "\n") && !strings.HasSuffix(cur, " ") {
		cur += " "
	}
	sig.Set(cur + snippet)
}

// RenderQuickCapture renders the floating global-hotkey Quick Capture panel.
func RenderQuickCapture(state *AppState, onClose func()) {
	ui.Dynamic(func() {
		uiFont := state.UIFontFamily.Get()
		_ = state.FontsVersion.Get()
		rootAttrs := []s.Attr{
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(16, 18),
			s.Gap(12),
			s.Background(colorCard),
			s.TextColor(colorText),
			s.BorderWidth(1),
			s.BorderColor(colorBorder),
		}
		if uiFont != "" {
			rootAttrs = append(rootAttrs, s.Font(uiFont))
		}
		ui.Column().Style(rootAttrs...).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Icon(iconZap).Style(s.Width(15), s.Height(15), s.TextColor(colorAccent))
					ui.Text("快速记录").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyEnter)+" 保存").Style(s.FontSize(11), s.TextColor(colorTextFaint))
				})
				ui.ButtonBase().Style(styleIconButton).Label("关闭").OnClick(onClose).Children(func() {
					ui.Icon(iconClose).Style(s.Width(14), s.Height(14))
				})
			})

			ui.Dynamic(func() {
				edSize := float32(state.EditorFontSize.Get())
				edFont := state.EditorFontFamily.Get()
				_ = state.FontsVersion.Get()
				edAttrs := []s.Attr{s.Width(s.Fill), s.Grow(1), s.FontSize(edSize)}
				if edFont != "" {
					edAttrs = append(edAttrs, s.Font(edFont))
				}
				ui.TextArea(state.QuickDraft).
					Placeholder("记下此刻的灵感，支持 #多级/标签 与 Markdown，可直接粘贴图片或文件...").
					Lines(4, 8).
					OnPaste(func(text string) bool { return handleEditorPaste(state, text) }).
					OnSubmit(func() {
						state.Publish(state.QuickDraft.Peek(), true)
						if onClose != nil {
							onClose()
						}
					}).
					Style(edAttrs...)
			})

			renderComposerPendingAttachments(state)

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					vis := state.DraftVisibility.Get()
					uploading := state.Uploading.Get()
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.TextColor(colorTextMuted)).Children(func() {
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(visibilityIcon(vis)).Style(s.Width(12), s.Height(12))
							ui.Text(visibilityLabel(vis)).Style(s.FontSize(12))
						})
						if uploading {
							ui.Text("上传中...").Style(s.FontSize(11), s.TextColor(colorTagText))
						}
					})
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("取消").Style(styleGhostButton).OnClick(onClose)
					ui.Button("保存").Style(styleAccentButton).OnClick(func() {
						state.Publish(state.QuickDraft.Peek(), true)
						if onClose != nil {
							onClose()
						}
					})
				})
			})
		})
	})
}
