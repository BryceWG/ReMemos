package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rememos/internal/memos"
)

// RenderMainView builds the Memos 26.10+-faithful desktop shell with stacked in-app Lightbox overlay.
func RenderMainView(state *AppState, onPickFile func()) {
	state.AttachContext(ui.Current())

	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colorCanvas),
		s.TextColor(colorText),
	).Children(func() {
		// Layer 1: Main desktop layout (sidebar + hairline divider + main content)
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(colorCanvas),
			s.TextColor(colorText),
		).Children(func() {
			renderSidebar(state)

			// Hairline vertical divider
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(colorBorder))

			// Main content area
			ui.Column().Style(
				s.Grow(1),
				s.Height(s.Fill),
				s.Background(colorCanvas),
			).Children(func() {
				ui.Dynamic(func() {
					switch state.PageMode.Get() {
					case PageSettings:
						RenderSettingsView(state)
					case PageAttachments:
						renderAttachmentsView(state)
					default:
						renderTimelineView(state, onPickFile)
					}
				})
			})
		})

		// Layer 2: In-app full-screen Image Lightbox overlay
		ui.Show(func() bool { return state.LightboxOpen.Get() }, func() {
			renderLightboxOverlay(state)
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
					).Label("关闭预览").Tooltip("关闭预览").OnClick(func() {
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
			// Previous image button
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

			// Clickable stage around image (click closes Lightbox)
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

			// Next image button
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
	ui.Column().Style(
		s.Width(256),
		s.Height(s.Fill),
		s.Background(colorSidebar),
	).Children(func() {
		// Safe top spacing for macOS HiddenInset traffic lights.
		ui.Dynamic(func() {
			b := ui.Current().TitleBar().Get()
			padTop := b.Bottom + 6
			if padTop < 12 {
				padTop = 12
			}
			ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(padTop))
		})

		// Top Bar: Direct 1-click [🏠 主页] + direct [↻ 刷新] + [📝 写笔记]
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			loading := state.Loading.Get()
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
					refreshTip := "立即同步云端笔记与标签"
					refreshColor := colorTextMuted
					if loading {
						refreshTip = "正在同步..."
						refreshColor = colorAccent
					}
					ui.ButtonBase().Style(
						s.Padding(6),
						s.Radius(8),
						s.Background(colorCard),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(refreshColor),
						s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
					).Label("刷新同步").Tooltip(refreshTip).OnClick(func() {
						state.VerifyAndRefresh()
					}).Children(func() {
						ui.Icon(iconRefresh).Style(s.Width(15), s.Height(15))
					})

					ui.ButtonBase().Style(
						s.Padding(6),
						s.Radius(8),
						s.Background(colorCard),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(colorTextMuted),
						s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
					).Label("写笔记").Tooltip("回到主页写笔记").OnClick(func() {
						state.PageMode.Set(PageTimeline)
						state.FocusedMemoID.Set("")
					}).Children(func() {
						ui.Icon(iconEdit).Style(s.Width(15), s.Height(15))
					})
				})
			})
		})

		// Second Tool Strip: [|\\\ 时间线 ⌄] + 📅 ☑ 📎 🔍
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			activeView := state.ActiveView.Get()
			pageMode := state.PageMode.Get()
			showSearch := state.ShowSearch.Get()

			viewTitle := "时间线"
			switch activeView {
			case ViewTasks:
				viewTitle = "待办"
			case ViewAttachments:
				viewTitle = "含附件"
			case ViewPinned:
				viewTitle = "已置顶"
			case ViewArchived:
				viewTitle = "归档"
			}
			if pageMode == PageAttachments {
				viewTitle = "附件库"
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(2, 14, 10, 14),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(4),
			).Children(func() {
				viewMenu := func(menu *ui.Menu) {
					menu.Item("全部时间线").OnClick(func() { state.SelectView(ViewAll) })
					menu.Item("未完成待办").OnClick(func() { state.SelectView(ViewTasks) })
					menu.Item("含附件笔记").OnClick(func() { state.SelectView(ViewAttachments) })
					menu.Item("已置顶").OnClick(func() { state.SelectView(ViewPinned) })
					menu.Separator()
					menu.Item("已归档").OnClick(func() { state.SelectView(ViewArchived) })
				}
				tlBtn := ui.ButtonBase().Style(
					s.Gap(5),
					s.Padding(5, 9),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Start),
					s.Background(colorSubtleBg),
					s.TextColor(colorText),
					s.Hover(s.Background(colorSubtleHover)),
				).Children(func() {
					ui.Icon(iconTimeline).Style(s.Width(14), s.Height(14), s.TextColor(colorTextMuted))
					ui.Text(viewTitle).Style(s.FontSize(uiSize), s.FontWeight(s.Medium))
					ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(colorTextMuted))
				})
				tlBtn.PopoverMenuButton(viewMenu, ui.PopoverMenuButtonOptions{
					Placement: ui.Placement{Align: s.Start},
				})

				ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
					// Calendar today button
					calBtnStyle := styleIconButton
					if state.SelectedDate.Get() != "" {
						calBtnStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
					}
					ui.ButtonBase().Style(calBtnStyle).Label("回到本月").Tooltip("回到本月 / 清除日期筛选").OnClick(func() {
						state.JumpToToday()
						if state.SelectedDate.Peek() != "" {
							state.SelectedDate.Set("")
							state.ApplyLocalFilter()
						}
					}).Children(func() {
						ui.Icon(iconCalendar).Style(s.Width(15), s.Height(15))
					})

					// Unfinished tasks quick button
					taskStyle := styleIconButton
					if pageMode == PageTimeline && activeView == ViewTasks {
						taskStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
					}
					ui.ButtonBase().Style(taskStyle).Label("未完成待办").Tooltip("未完成待办").OnClick(func() {
						if state.ActiveView.Peek() == ViewTasks && state.PageMode.Peek() == PageTimeline {
							state.SelectView(ViewAll)
						} else {
							state.SelectView(ViewTasks)
						}
					}).Children(func() {
						ui.Icon(iconListChecks).Style(s.Width(15), s.Height(15))
					})

					// Attachments Gallery button
					attStyle := styleIconButton
					if pageMode == PageAttachments {
						attStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
					}
					ui.ButtonBase().Style(attStyle).Label("附件库").Tooltip("附件库").OnClick(func() {
						if state.PageMode.Peek() == PageAttachments {
							state.PageMode.Set(PageTimeline)
						} else {
							state.OpenAttachments()
						}
					}).Children(func() {
						ui.Icon(iconPaperclip).Style(s.Width(15), s.Height(15))
					})

					// Search toggle button
					searchStyle := styleIconButton
					if showSearch {
						searchStyle = s.Of(styleIconButton, s.Background(colorTagBg), s.TextColor(colorTagText))
					}
					ui.ButtonBase().Style(searchStyle).Label("搜索笔记").Tooltip("搜索笔记").OnClick(func() {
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
		})

		// Subtle divider below tool strip
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

		// Scrollable sidebar body: Month Calendar + Views + Multi-Level Tag Tree
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 12, 16, 12), s.Gap(16)).Children(func() {
				renderMonthCalendar(state)
				renderViewsSection(state)
				renderTagTreeSection(state)
			})
		})

		// Bottom User Bar (avatar + username + offline pill if offline + ⋯)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			u := state.User.Get()
			offline := state.OfflineMode.Get()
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
				menu.Item("从云端重新同步").OnClick(func() { state.VerifyAndRefresh() })
				menu.Item("切换浅色 / 深色").OnClick(func() { state.ToggleTheme() })
				menu.Separator()
				menu.Item("外观与字号设置").OnClick(func() { state.OpenSettings(TabAppearance) })
				menu.Item("账号与偏好设置").OnClick(func() { state.OpenSettings(TabAccount) })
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
					ui.Text(display).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText), s.MaxLines(1))
					if offline {
						ui.Text("离线").Style(
							s.FontSize(10),
							s.Padding(1, 5),
							s.Radius(999),
							s.Background(colorSubtleBg),
							s.TextColor(colorTextMuted),
						)
					}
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

// renderMonthCalendar renders a 7-column interactive month calendar filtering local memos instantaneously.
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
		startWeekday := int(firstOfMonth.Weekday()) // 0 = Sunday
		gridStart := firstOfMonth.AddDate(0, 0, -startWeekday)

		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, 2)).Children(func() {
			// Month title + < > controls
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.ButtonBase().Style(
					s.Padding(2, 4),
					s.Radius(6),
					s.Background(s.Hex("#00000000")),
					s.Hover(s.Background(colorSubtleHover)),
				).Tooltip("点击回到本月").OnClick(func() {
					state.JumpToToday()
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

			// Weekday headers: 日 一 二 三 四 五 六
			weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				for _, wd := range weekdays {
					ui.Box().Style(s.Grow(1), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(wd).Style(s.FontSize(11), s.TextColor(colorTextFaint))
					})
				}
			})

			// 6 weeks x 7 days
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
							bg = colorCalHasBg
							fg = colorCalHasText
						}
						if isSelected {
							bg = colorCalSelBg
							fg = colorCalSelText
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
						if isToday && !isSelected {
							cellAttrs = append(cellAttrs, s.BorderWidth(1), s.BorderColor(colorText))
						}
						if isSelected {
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
				// Explicitly Justify(s.Start) to override ButtonBase's default Center alignment.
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
				menu.Item("从云端重新同步").OnClick(func() { state.LoadStats() })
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

func renderTimelineView(state *AppState, onPickFile func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Collapsible top search bar (instant local filtering)
		ui.Show(func() bool {
			return state.ShowSearch.Get() || strings.TrimSpace(state.SearchQuery.Get()) != ""
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Background(colorCanvas)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(12, 24),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.MaxWidth(680), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SearchField(state.SearchQuery).
							Placeholder("本地极速搜索笔记内容或标签...").
							OnSubmit(func() { state.ApplyLocalFilter() }).
							Style(s.Grow(1))
						ui.Button("搜索").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
							state.ApplyLocalFilter()
						})
						ui.ButtonBase().Style(styleIconButton).Label("关闭搜索").OnClick(func() {
							state.ShowSearch.Set(false)
							if state.SearchQuery.Peek() != "" {
								state.SearchQuery.Set("")
								state.ApplyLocalFilter()
							}
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(14), s.Height(14))
						})
					})
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
			})
		})

		// Scrollable centered editorial feed
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 36, 24)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(680), s.Gap(12)).Children(func() {
					// Offline notice bar
					ui.Show(func() bool { return state.OfflineMode.Get() }, func() {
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
							ui.Text("离线模式 · 当前正在浏览本地缓存数据").Style(s.FontSize(12), s.TextColor(colorTextMuted))
							ui.Button("重新连接").Style(styleGhostButton, s.FontSize(12)).OnClick(func() {
								state.VerifyAndRefresh()
							})
						})
					})

					// Composer card (visible when not viewing archived or a single focused memo)
					ui.Show(func() bool {
						return state.ActiveView.Get() != ViewArchived && state.FocusedMemoID.Get() == ""
					}, func() {
						renderComposer(state, onPickFile)
					})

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

					// Memo cards list (paginated to keep DOM & RAM light)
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

						ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
							for _, m := range items {
								renderMemoCard(state, m)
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
							ui.Button(fmt.Sprintf("显示更多笔记 (%d / %d)", shown, total)).
								Style(styleSecondaryButton, s.FontSize(float32(state.UIFontSize.Get()))).
								OnClick(func() { state.ShowMoreLocal() })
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
			})
		})
	})
}

func renderComposer(state *AppState, onPickFile func()) {
	ui.Column().Style(styleComposerCard).Children(func() {
		ui.Dynamic(func() {
			edSize := float32(state.EditorFontSize.Get())
			ui.TextArea(state.Draft).
				Placeholder("此刻的想法...").
				Lines(2, 12).
				OnSubmit(func() { state.Publish(state.Draft.Peek(), false) }).
				Style(
					s.Width(s.Fill),
					s.FontSize(edSize),
					s.Background(colorCard),
					s.BorderWidth(0),
					s.Padding(2, 0),
				)
		})

		ui.Show(func() bool { return len(state.PendingAttachments.Get()) > 0 }, func() {
			ui.Dynamic(func() {
				atts := state.PendingAttachments.Get()
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Width(s.Fill)).Children(func() {
					for _, att := range atts {
						a := att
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

		ui.Dynamic(func() {
			uiSize := float32(state.UIFontSize.Get())
			vis := state.DraftVisibility.Get()
			publishing := state.Publishing.Get()
			uploading := state.Uploading.Get()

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
					// Direct, always-visible 1-click upload & Markdown formatting actions
					toolBtn(iconImage, "上传附件", "上传图片或文件附件", func() {
						if onPickFile != nil {
							onPickFile()
						}
					})
					toolBtn(iconCheckSq, "插入待办", "插入待办事项 (- [ ] )", func() {
						appendSnippet(state.Draft, "- [ ] ")
					})
					toolBtn(iconTag, "插入标签", "插入标签 (#)", func() {
						appendSnippetInline(state.Draft, "#")
					})
					toolBtn(iconBold, "加粗", "插入加粗文本 (**文字**)", func() {
						appendSnippetInline(state.Draft, "**加粗**")
					})
					toolBtn(iconCode, "代码块", "插入代码块", func() {
						appendSnippet(state.Draft, "```\n\n```")
					})

					// Subtle separator before visibility selector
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
					}
				})

				saveLabel := "保存"
				if publishing {
					saveLabel = "保存中..."
				}
				ui.Button(saveLabel).Style(styleSaveButton, s.FontSize(uiSize)).OnClick(func() {
					state.Publish(state.Draft.Peek(), false)
				})
			})
		})
	})
}

func renderAttachmentsView(state *AppState) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(24, 28, 40, 28)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(16)).Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					atts := state.Attachments.Get()
					attLimit := state.AttVisibleLimit.Get()
					loading := state.LoadingAtts.Get()

					// Build image-only slice for Lightbox navigation across the Attachments Gallery.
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
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(16, 18),
		s.Gap(12),
		s.Background(colorCard),
		s.TextColor(colorText),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.Icon(iconZap).Style(s.Width(15), s.Height(15), s.TextColor(colorAccent))
				ui.Text("快速记录").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text("⌘↵ 保存").Style(s.FontSize(11), s.TextColor(colorTextFaint))
			})
			ui.ButtonBase().Style(styleIconButton).Label("关闭").OnClick(onClose).Children(func() {
				ui.Icon(iconClose).Style(s.Width(14), s.Height(14))
			})
		})

		ui.Dynamic(func() {
			edSize := float32(state.EditorFontSize.Get())
			ui.TextArea(state.QuickDraft).
				Placeholder("记下此刻的灵感，支持 #多级/标签 与 Markdown...").
				Lines(4, 8).
				OnSubmit(func() {
					state.Publish(state.QuickDraft.Peek(), true)
					if onClose != nil {
						onClose()
					}
				}).
				Style(s.Width(s.Fill), s.Grow(1), s.FontSize(edSize))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				vis := state.DraftVisibility.Get()
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.TextColor(colorTextMuted)).Children(func() {
					ui.Icon(visibilityIcon(vis)).Style(s.Width(12), s.Height(12))
					ui.Text(visibilityLabel(vis)).Style(s.FontSize(12))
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
}
