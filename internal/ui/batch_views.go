package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rememos/internal/memos"
)

// renderBatchToolbar draws the compact, high-efficiency batch management action bar
// above the timeline feed whenever BatchMode is active.
func renderBatchToolbar(state *AppState) {
	ui.Show(func() bool { return state.BatchMode.Get() }, func() {
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			metaSize := uiSize - 1
			if metaSize < 11 {
				metaSize = 11
			}
			selMap := state.BatchSelected.Get()
			selCount := len(selMap)
			totalMatched := state.TotalMatched.Get()
			visibleCount := len(state.Memos.Get())
			busy := state.BatchBusy.Get()
			progress := state.BatchProgress.Get()
			isArchivedView := state.ActiveView.Get() == ViewArchived

			visMenu := func(menu *ui.Menu) {
				menu.Item("设为仅自己 (Private)").OnClick(func() {
					state.BatchSetVisibility(memos.VisibilityPrivate)
				})
				menu.Item("设为登录用户可见 (Protected)").OnClick(func() {
					state.BatchSetVisibility(memos.VisibilityProtected)
				})
				menu.Item("设为所有人可见 (Public)").OnClick(func() {
					state.BatchSetVisibility(memos.VisibilityPublic)
				})
			}

			pinMenu := func(menu *ui.Menu) {
				menu.Item("批量置顶").OnClick(func() {
					state.BatchSetPinned(true)
				})
				menu.Item("批量取消置顶").OnClick(func() {
					state.BatchSetPinned(false)
				})
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(12, 16),
				s.Gap(10),
				s.Radius(12),
				s.Background(colorCard),
				s.BorderWidth(1.5),
				s.BorderColor(colorAccent),
			).Children(func() {
				// Row 1: Selection counter + quick selection helpers + Exit button
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Wrap(true),
					s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Row().Style(
							s.Gap(5),
							s.Padding(3, 10),
							s.Radius(999),
							s.Align(s.Center),
							s.Background(colorTagBg),
							s.TextColor(colorTagText),
						).Children(func() {
							ui.Icon(iconLayers).Style(s.Width(13), s.Height(13))
							ui.Text(fmt.Sprintf("已选 %d / %d 条", selCount, totalMatched)).Style(
								s.FontSize(metaSize),
								s.FontWeight(s.Semibold),
							)
						})

						if !busy {
							ui.Button(fmt.Sprintf("全选筛选 (%d)", totalMatched)).
								Style(styleGhostButton, s.FontSize(metaSize), s.Padding(4, 8)).
								OnClick(func() { state.SelectAllMatched() })
							if visibleCount < totalMatched {
								ui.Button(fmt.Sprintf("全选当前页 (%d)", visibleCount)).
									Style(styleGhostButton, s.FontSize(metaSize), s.Padding(4, 8)).
									OnClick(func() { state.SelectAllVisible() })
							}
							ui.Button("反选").
								Style(styleGhostButton, s.FontSize(metaSize), s.Padding(4, 8)).
								OnClick(func() { state.InvertBatchSelection() })
							if selCount > 0 {
								ui.Button("清空").
									Style(styleGhostButton, s.FontSize(metaSize), s.Padding(4, 8)).
									OnClick(func() { state.ClearBatchSelection() })
							}
						}
					})

					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						if busy && progress != "" {
							ui.Text(progress).Style(
								s.FontSize(metaSize),
								s.FontWeight(s.Medium),
								s.TextColor(colorTagText),
							)
						}
						ui.Button("退出批量").
							Style(styleSecondaryButton, s.FontSize(metaSize), s.Padding(4, 10)).
							OnClick(func() { state.ExitBatchMode() })
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

				// Row 2: Batch mutation actions
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Wrap(true),
					s.Gap(6),
				).Children(func() {
					actionBtnStyle := styleSecondaryButton
					if selCount == 0 || busy {
						actionBtnStyle = s.Of(
							s.Padding(6, 11),
							s.Radius(8),
							s.TextColor(colorTextFaint),
							s.Background(colorSubtleBg),
							s.BorderWidth(1),
							s.BorderColor(colorBorder),
						)
					}

					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						// 1. Batch Tag Management
						ui.ButtonBase().Style(actionBtnStyle, s.Gap(5), s.Padding(5, 10), s.Align(s.Center)).
							Tooltip("批量添加、移除或重命名标签").
							OnClick(func() { state.OpenBatchModal("tags") }).
							Children(func() {
								ui.Icon(iconTag).Style(s.Width(13), s.Height(13))
								ui.Text("标签管理").Style(s.FontSize(metaSize))
							})

						// 2. Batch Visibility
						visBtn := ui.ButtonBase().Style(actionBtnStyle, s.Gap(5), s.Padding(5, 10), s.Align(s.Center)).
							Tooltip("批量修改笔记可见性").
							Children(func() {
								ui.Icon(iconLock).Style(s.Width(13), s.Height(13))
								ui.Text("可见性").Style(s.FontSize(metaSize))
								ui.Icon(iconChevronDown).Style(s.Width(11), s.Height(11))
							})
						if selCount > 0 && !busy {
							visBtn.PopoverMenuButton(visMenu, ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{Align: s.Start},
							})
						} else {
							visBtn.OnClick(func() {
								if !busy {
									state.Toast("请先选择至少一条笔记")
								}
							})
						}

						// 3. Batch Pin / Unpin
						pinBtn := ui.ButtonBase().Style(actionBtnStyle, s.Gap(5), s.Padding(5, 10), s.Align(s.Center)).
							Tooltip("批量置顶或取消置顶").
							Children(func() {
								ui.Icon(iconPin).Style(s.Width(13), s.Height(13))
								ui.Text("置顶").Style(s.FontSize(metaSize))
								ui.Icon(iconChevronDown).Style(s.Width(11), s.Height(11))
							})
						if selCount > 0 && !busy {
							pinBtn.PopoverMenuButton(pinMenu, ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{Align: s.Start},
							})
						} else {
							pinBtn.OnClick(func() {
								if !busy {
									state.Toast("请先选择至少一条笔记")
								}
							})
						}

						// 4. Batch Archive / Restore
						archLabel := "归档"
						if isArchivedView {
							archLabel = "恢复笔记"
						}
						ui.ButtonBase().Style(actionBtnStyle, s.Gap(5), s.Padding(5, 10), s.Align(s.Center)).
							Tooltip("批量" + archLabel).
							OnClick(func() { state.BatchSetArchived(!isArchivedView) }).
							Children(func() {
								ui.Icon(iconArchive).Style(s.Width(13), s.Height(13))
								ui.Text(archLabel).Style(s.FontSize(metaSize))
							})

						// 5. Batch Export Markdown
						ui.ButtonBase().Style(actionBtnStyle, s.Gap(5), s.Padding(5, 10), s.Align(s.Center)).
							Tooltip("将所选笔记合并导出为 Markdown 文件").
							OnClick(func() { state.BatchExportMarkdown() }).
							Children(func() {
								ui.Icon(iconDownload).Style(s.Width(13), s.Height(13))
								ui.Text("导出 MD").Style(s.FontSize(metaSize))
							})
					})

					// 6. Batch Delete (Danger action on the right)
					delStyle := s.Of(
						s.Gap(5),
						s.Padding(5, 11),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(colorDangerBg),
						s.BorderWidth(1),
						s.BorderColor(colorDanger),
						s.TextColor(colorDanger),
						s.Hover(s.Background(colorDanger), s.TextColor(s.Hex("#FFFFFF"))),
					)
					if selCount == 0 || busy {
						delStyle = actionBtnStyle
					}
					ui.ButtonBase().Style(delStyle).
						Tooltip("永久删除所选笔记（需二次确认）").
						OnClick(func() { state.OpenBatchModal("delete") }).
						Children(func() {
							ui.Icon(iconTrash).Style(s.Width(13), s.Height(13))
							ui.Text("删除").Style(s.FontSize(metaSize), s.FontWeight(s.Medium))
						})
				})
			})
		})
	})
}

// renderBatchModalOverlay renders either the Batch Tag Management modal or Batch Delete Confirmation modal.
func renderBatchModalOverlay(state *AppState) {
	ui.Dynamic(func() {
		mode := state.BatchModalMode.Get()
		switch mode {
		case "tags":
			renderBatchTagModal(state)
		case "delete":
			renderBatchDeleteModal(state)
		}
	})
}

func renderBatchTagModal(state *AppState) {
	activeTab := ui.NewSignal("add") // "add", "remove", "replace"
	addInput := ui.NewSignal("")
	removeInput := ui.NewSignal("")
	oldTagInput := ui.NewSignal("")
	newTagInput := ui.NewSignal("")
	includeChildren := ui.NewSignal(true)

	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(0),
			s.Background(s.RGBA(20, 20, 19, 0.45)),
		).Label("关闭批量标签弹窗").OnClick(func() {
			state.CloseBatchModal()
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
				s.MaxWidth(540),
				s.Background(colorCard),
				s.BorderWidth(1),
				s.BorderColor(colorBorder),
				s.Radius(14),
				s.Padding(20, 22),
				s.Gap(14),
			)
			card.OnPointer(func(ui.PointerEvent) {})
			card.Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					metaSize := uiSize - 1
					if metaSize < 11 {
						metaSize = 11
					}
					selCount := len(state.BatchSelected.Get())
					tab := activeTab.Get()

					// Modal Header
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(iconTag).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
							ui.Text(fmt.Sprintf("批量标签管理（已选 %d 条）", selCount)).Style(
								s.FontSize(uiSize+2),
								s.FontWeight(s.Semibold),
								s.TextColor(colorText),
							)
						})
						ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("关闭").OnClick(func() {
							state.CloseBatchModal()
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
						})
					})

					// Segmented tabs: 添加标签 / 移除标签 / 重命名替换
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(3),
						s.Gap(4),
						s.Radius(9),
						s.Background(colorSubtleBg),
					).Children(func() {
						tabs := []struct {
							id    string
							label string
						}{
							{"add", "添加标签"},
							{"remove", "移除标签"},
							{"replace", "重命名 / 替换"},
						}
						for _, t := range tabs {
							item := t
							active := tab == item.id
							bg := s.Hex("#00000000")
							fg := colorTextMuted
							if active {
								bg = colorCard
								fg = colorText
							}
							attrs := []s.Attr{
								s.Grow(1),
								s.Padding(6, 10),
								s.Radius(7),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Background(bg),
								s.TextColor(fg),
							}
							if active {
								attrs = append(attrs, s.BorderWidth(1), s.BorderColor(colorBorder))
							}
							ui.ButtonBase().Style(attrs...).OnClick(func() {
								activeTab.Set(item.id)
							}).Children(func() {
								ui.Text(item.label).Style(s.FontSize(metaSize), s.FontWeight(s.Medium))
							})
						}
					})

					// Tab body
					switch tab {
					case "add":
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Text("输入要添加的标签（支持空格或逗号分隔多个标签，自动跳过已有标签）").Style(
								s.FontSize(metaSize),
								s.TextColor(colorTextMuted),
							)
							ui.TextInput(addInput).
								Placeholder("例如：工作/周报 复盘").
								OnSubmit(func() { state.BatchAddTags(addInput.Peek()) }).
								Style(
									s.Width(s.Fill),
									s.FontSize(uiSize),
									s.Padding(8, 10),
									s.Radius(8),
									s.Background(colorCanvas),
									s.BorderWidth(1),
									s.BorderColor(colorBorder),
								)

							topTags := sortedTopTags(state.AllTagCounts.Get(), 16)
							if len(topTags) > 0 {
								ui.Text("常用标签（点击追加）").Style(s.FontSize(metaSize-1), s.TextColor(colorTextFaint))
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
									for _, tc := range topTags {
										tagName := tc.Tag
										ui.Button("#"+tagName).
											Style(stylePillButton, s.FontSize(metaSize-1), s.Padding(3, 9)).
											OnClick(func() {
												cur := strings.TrimSpace(addInput.Peek())
												if cur == "" {
													addInput.Set(tagName)
												} else {
													addInput.Set(cur + " " + tagName)
												}
											})
									}
								})
							}

							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
								ui.Button("取消").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
									state.CloseBatchModal()
								})
								ui.Button("应用添加").Style(styleAccentButton, s.FontSize(uiSize)).OnClick(func() {
									state.BatchAddTags(addInput.Peek())
								})
							})
						})

					case "remove":
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Text("选择或输入要从所选笔记中移除的标签（自动保护代码块内的 # 文本）").Style(
								s.FontSize(metaSize),
								s.TextColor(colorTextMuted),
							)
							ui.TextInput(removeInput).
								Placeholder("例如：待整理").
								OnSubmit(func() { state.BatchRemoveTag(removeInput.Peek(), includeChildren.Peek()) }).
								Style(
									s.Width(s.Fill),
									s.FontSize(uiSize),
									s.Padding(8, 10),
									s.Radius(8),
									s.Background(colorCanvas),
									s.BorderWidth(1),
									s.BorderColor(colorBorder),
								)

							selTags := state.SelectedTagCounts()
							if len(selTags) > 0 {
								if len(selTags) > 16 {
									selTags = selTags[:16]
								}
								ui.Text("所选笔记中的标签（点击填入）").Style(s.FontSize(metaSize-1), s.TextColor(colorTextFaint))
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
									for _, tc := range selTags {
										tagName := tc.Tag
										ui.Button(fmt.Sprintf("#%s · %d", tagName, tc.Count)).
											Style(stylePillButton, s.FontSize(metaSize-1), s.Padding(3, 9)).
											OnClick(func() { removeInput.Set(tagName) })
									}
								})
							}

							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("同时移除其子标签（如 #标签/子项）").Style(s.FontSize(metaSize), s.TextColor(colorText))
								renderThemeSwitch(includeChildren, "同时移除子标签", nil)
							})

							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
								ui.Button("取消").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
									state.CloseBatchModal()
								})
								ui.Button("确认移除").Style(styleAccentButton, s.FontSize(uiSize)).OnClick(func() {
									state.BatchRemoveTag(removeInput.Peek(), includeChildren.Peek())
								})
							})
						})

					case "replace":
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Text("将所选笔记中的旧标签重命名或合并为新标签（若已含目标标签则自动去重）").Style(
								s.FontSize(metaSize),
								s.TextColor(colorTextMuted),
							)
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.TextInput(oldTagInput).
									Placeholder("原标签，例如：工作").
									Style(
										s.Grow(1),
										s.FontSize(uiSize),
										s.Padding(8, 10),
										s.Radius(8),
										s.Background(colorCanvas),
										s.BorderWidth(1),
										s.BorderColor(colorBorder),
									)
								ui.Text("→").Style(s.FontSize(uiSize+1), s.TextColor(colorTextMuted))
								ui.TextInput(newTagInput).
									Placeholder("新标签，例如：项目").
									OnSubmit(func() {
										state.BatchReplaceTag(oldTagInput.Peek(), newTagInput.Peek(), includeChildren.Peek())
									}).
									Style(
										s.Grow(1),
										s.FontSize(uiSize),
										s.Padding(8, 10),
										s.Radius(8),
										s.Background(colorCanvas),
										s.BorderWidth(1),
										s.BorderColor(colorBorder),
									)
							})

							selTags := state.SelectedTagCounts()
							if len(selTags) > 0 {
								if len(selTags) > 12 {
									selTags = selTags[:12]
								}
								ui.Text("点击快速填入原标签").Style(s.FontSize(metaSize-1), s.TextColor(colorTextFaint))
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
									for _, tc := range selTags {
										tagName := tc.Tag
										ui.Button(fmt.Sprintf("#%s · %d", tagName, tc.Count)).
											Style(stylePillButton, s.FontSize(metaSize-1), s.Padding(3, 9)).
											OnClick(func() { oldTagInput.Set(tagName) })
									}
								})
							}

							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text("同步重命名子标签（#旧/子 → #新/子）").Style(s.FontSize(metaSize), s.TextColor(colorText))
								renderThemeSwitch(includeChildren, "同步重命名子标签", nil)
							})

							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
								ui.Button("取消").Style(styleGhostButton, s.FontSize(uiSize)).OnClick(func() {
									state.CloseBatchModal()
								})
								ui.Button("执行替换").Style(styleAccentButton, s.FontSize(uiSize)).OnClick(func() {
									state.BatchReplaceTag(oldTagInput.Peek(), newTagInput.Peek(), includeChildren.Peek())
								})
							})
						})
					}
				})
			})
		})
	})
}

func renderBatchDeleteModal(state *AppState) {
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
		).Label("关闭删除确认弹窗").OnClick(func() {
			state.CloseBatchModal()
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
				s.MaxWidth(480),
				s.Background(colorCard),
				s.BorderWidth(1),
				s.BorderColor(colorDanger),
				s.Radius(14),
				s.Padding(20, 22),
				s.Gap(14),
			)
			card.OnPointer(func(ui.PointerEvent) {})
			card.Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					metaSize := uiSize - 1
					if metaSize < 11 {
						metaSize = 11
					}
					selected := state.SelectedMemos()
					count := len(selected)

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(iconTrash).Style(s.Width(17), s.Height(17), s.TextColor(colorDanger))
							ui.Text(fmt.Sprintf("确认永久删除 %d 条笔记？", count)).Style(
								s.FontSize(uiSize+2),
								s.FontWeight(s.Semibold),
								s.TextColor(colorDanger),
							)
						})
						ui.ButtonBase().Style(styleIconButton, s.Padding(4)).Label("关闭").OnClick(func() {
							state.CloseBatchModal()
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(15), s.Height(15))
						})
					})

					ui.Text("此操作会从 Memos 服务器永久删除所选笔记并清理本地缓存与向量索引，无法撤销。如仅需隐藏，建议先使用「批量归档」。").Style(
						s.FontSize(metaSize),
						s.TextColor(colorTextMuted),
					)

					if count > 0 {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(10, 12),
							s.Radius(9),
							s.Background(colorCanvas),
							s.BorderWidth(1),
							s.BorderColor(colorBorder),
							s.Gap(6),
						).Children(func() {
							previewN := count
							if previewN > 3 {
								previewN = 3
							}
							for i := 0; i < previewN; i++ {
								snippet := strings.TrimSpace(strings.ReplaceAll(selected[i].Content, "\n", " "))
								if snippet == "" {
									snippet = "(无文字内容)"
								}
								ui.Text(fmt.Sprintf("%d. %s", i+1, snippet)).Style(
									s.FontSize(metaSize),
									s.TextColor(colorText),
									s.MaxLines(1),
								)
							}
							if count > 3 {
								ui.Text(fmt.Sprintf("... 以及其余 %d 条笔记", count-3)).Style(
									s.FontSize(metaSize-1),
									s.TextColor(colorTextFaint),
								)
							}
						})
					}

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
						ui.Button("取消").Style(styleSecondaryButton, s.FontSize(uiSize)).OnClick(func() {
							state.CloseBatchModal()
						})
						ui.Button(fmt.Sprintf("永久删除 %d 条", count)).Style(
							s.Padding(7, 16),
							s.Radius(8),
							s.FontSize(uiSize),
							s.FontWeight(s.Medium),
							s.Background(colorDanger),
							s.TextColor(s.Hex("#FFFFFF")),
						).OnClick(func() {
							state.BatchDelete()
						})
					})
				})
			})
		})
	})
}
