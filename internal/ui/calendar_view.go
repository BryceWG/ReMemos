package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rememos/internal/memos"
)

// renderCalendarView renders the Memos 26.10+-faithful full-width monthly Calendar page:
// clean header ("2026年12月 ⌄" + "< > 今天"), seamless 7-column bordered month grid with
// out-of-month tinting, dark Today badge, inline memo previews, and bottom day/month summary.
func renderCalendarView(state *AppState) {
	renderElasticScrollView(state, nil, nil, []s.Attr{s.Width(s.Fill), s.Height(s.Fill)}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20, 26, 36, 26), s.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				year := state.CalYear.Get()
				month := state.CalMonth.Get()
				selectedDate := state.SelectedDate.Get()
				uiSize := float32(state.UIFontSize.Get())
				_ = state.AllActivity.Get()
				_ = state.TotalMemos.Get()

				monthMemos := state.MonthMemoMap(year, month)
				monthTotal := 0
				for _, list := range monthMemos {
					monthTotal += len(list)
				}

				now := time.Now()
				todayKey := now.Format("2006-01-02")

				// Header row: [2026年12月 ⌄]   ...   [<] [>] [今天]
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					monthMenu := func(menu *ui.Menu) {
						for m := 1; m <= 12; m++ {
							mm := m
							menu.Item(fmt.Sprintf("%d年%d月", year, mm)).OnClick(func() {
								state.CalMonth.Set(mm)
							})
						}
						menu.Separator()
						menu.Item(fmt.Sprintf("%d年 (上一年)", year-1)).OnClick(func() {
							state.CalYear.Set(year - 1)
						})
						menu.Item(fmt.Sprintf("%d年 (下一年)", year+1)).OnClick(func() {
							state.CalYear.Set(year + 1)
						})
					}
					monthBtn := ui.ButtonBase().Style(
						s.Gap(6),
						s.Padding(4, 8),
						s.Radius(7),
						s.Align(s.Center),
						s.Background(s.Hex("#00000000")),
						s.TextColor(colorText),
						s.Hover(s.Background(colorSubtleHover)),
					).Children(func() {
						ui.Text(fmt.Sprintf("%d年%d月", year, month)).Style(
							s.FontSize(uiSize+7),
							s.FontWeight(s.Semibold),
							s.TextColor(colorText),
						)
						ui.Icon(iconChevronDown).Style(s.Width(13), s.Height(13), s.TextColor(colorTextFaint))
					})
					monthBtn.PopoverMenuButton(monthMenu, ui.PopoverMenuButtonOptions{
						Placement: ui.Placement{Align: s.Start},
					})

					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.ButtonBase().Style(styleIconButton, s.Padding(6)).Label("上个月").Tooltip("上个月").OnClick(func() {
							state.ShiftMonth(-1)
						}).Children(func() {
							ui.Icon(iconChevronLeft).Style(s.Width(15), s.Height(15))
						})
						ui.ButtonBase().Style(styleIconButton, s.Padding(6)).Label("下个月").Tooltip("下个月").OnClick(func() {
							state.ShiftMonth(1)
						}).Children(func() {
							ui.Icon(iconChevronRight).Style(s.Width(15), s.Height(15))
						})
						ui.Button("今天").Style(styleGhostButton, s.FontSize(uiSize), s.TextColor(colorText)).OnClick(func() {
							state.JumpToToday()
							state.SelectedDate.Set(todayKey)
						})
					})
				})

				// Weekday headers (left-aligned above each column, matching Memos Web)
				weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
				ui.Row().Style(s.Width(s.Fill), s.Padding(2, 2, 0, 2)).Children(func() {
					for _, wd := range weekdays {
						ui.Box().Style(s.Grow(1), s.Padding(0, 8)).Children(func() {
							ui.Text(wd).Style(s.FontSize(12), s.TextColor(colorTextMuted))
						})
					}
				})

				// Seamless bordered 7-column month grid
				firstOfMonth := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
				startWeekday := int(firstOfMonth.Weekday())
				gridStart := firstOfMonth.AddDate(0, 0, -startWeekday)

				numWeeks := 5
				if int(gridStart.AddDate(0, 0, 35).Month()) == month {
					numWeeks = 6
				}

				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(10),
					s.BorderWidth(1),
					s.BorderColor(colorBorder),
					s.Overflow(s.Clip),
					s.Background(colorBorder),
					s.Gap(1),
				).Children(func() {
					for week := 0; week < numWeeks; week++ {
						w := week
						ui.Row().Style(s.Width(s.Fill), s.Gap(1), s.Background(colorBorder)).Children(func() {
							for d := 0; d < 7; d++ {
								day := gridStart.AddDate(0, 0, w*7+d)
								inMonth := int(day.Month()) == month
								dateKey := day.Format("2006-01-02")
								dayMemos := monthMemos[dateKey]
								isToday := dateKey == todayKey
								isSelected := dateKey == selectedDate

								cellBg := colorCard
								if !inMonth {
									cellBg = colorCanvas
								}
								if isSelected {
									if len(dayMemos) > 0 {
										cellBg = colorCalHasBg
									} else {
										cellBg = colorSubtleBg
									}
								}

								dk := dateKey
								ui.ButtonBase().Style(
									s.Grow(1),
									s.Height(112),
									s.Padding(8, 9),
									s.Radius(0),
									s.Direction(s.Vertical),
									s.Align(s.Stretch),
									s.Justify(s.Start),
									s.Gap(5),
									s.Background(cellBg),
									s.Overflow(s.Clip),
									s.Hover(s.Background(colorSubtleHover)),
								).OnClick(func() {
									if state.SelectedDate.Peek() == dk {
										state.SelectedDate.Set("")
									} else {
										state.SelectedDate.Set(dk)
									}
								}).Children(func() {
									// Day number (dark pill for Today, matching Memos Web) + memo count
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										if isToday {
											ui.Box().Style(
												s.Padding(2, 7),
												s.Radius(6),
												s.Background(colorText),
											).Children(func() {
												ui.Text(fmt.Sprintf("%d", day.Day())).Style(
													s.FontSize(12),
													s.FontWeight(s.Semibold),
													s.TextColor(colorCard),
												)
											})
										} else {
											numColor := colorText
											if !inMonth {
												numColor = colorTextFaint
											}
											ui.Text(fmt.Sprintf("%d", day.Day())).Style(
												s.FontSize(12),
												s.FontWeight(s.Regular),
												s.TextColor(numColor),
											)
										}

										if len(dayMemos) > 0 {
											ui.Text(fmt.Sprintf("%d 条", len(dayMemos))).Style(
												s.FontSize(10),
												s.FontWeight(s.Medium),
												s.Padding(1, 5),
												s.Radius(999),
												s.Background(colorTagBg),
												s.TextColor(colorTagText),
											)
										}
									})

									// Inline previews of up to 3 memos for that day
									for i, m := range dayMemos {
										if i >= 3 {
											break
										}
										snippet := calendarSnippet(m)
										ui.Box().Style(
											s.Width(s.Fill),
											s.Padding(2, 5),
											s.Radius(4),
											s.Background(colorSubtleBg),
										).Children(func() {
											ui.Text(snippet).Style(s.FontSize(11), s.TextColor(colorTextMuted), s.MaxLines(1))
										})
									}
								})
							}
						})
					}
				})

				// Bottom footer: empty month notice OR selected day's full memos
				if monthTotal == 0 && selectedDate == "" {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(10, 0)).Children(func() {
						ui.Text(fmt.Sprintf("%d年%d月 没有备忘录", year, month)).Style(s.FontSize(uiSize), s.TextColor(colorTextMuted))
					})
					return
				}

				if selectedDate != "" {
					dayList := state.MemosOnDate(selectedDate)
					ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(6, 0, 0, 0)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text(selectedDate).Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
								ui.Text(fmt.Sprintf("%d 条备忘录", len(dayList))).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
							})
							ui.Row().Style(s.Gap(6)).Children(func() {
								if len(dayList) > 0 {
									sel := selectedDate
									ui.Button("在时间线中打开").Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
										state.PageMode.Set(PageTimeline)
										state.FocusedMemoID.Set("")
										state.ActiveView.Set(ViewAll)
										state.SelectedDate.Set(sel)
										state.VisibleLimit.Set(defaultVisiblePage)
										state.ApplyLocalFilter()
									})
								}
								ui.Button("收起").Style(styleGhostButton, s.FontSize(uiSize-1)).OnClick(func() {
									state.SelectedDate.Set("")
								})
							})
						})

						if len(dayList) == 0 {
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(14, 0)).Children(func() {
								ui.Text(selectedDate+" 没有备忘录").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted))
							})
						} else {
							ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
								for _, m := range dayList {
									renderMemoCard(state, m)
								}
							})
						}
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
						ui.Text(fmt.Sprintf("%d年%d月 共 %d 条备忘录 · 点击任意日期查看详情", year, month, monthTotal)).Style(
							s.FontSize(uiSize-1),
							s.TextColor(colorTextMuted),
						)
					})
				}
			})
		})
	})
}

func calendarSnippet(m memos.Memo) string {
	txt := strings.TrimSpace(m.Content)
	if idx := strings.IndexByte(txt, '\n'); idx >= 0 {
		txt = strings.TrimSpace(txt[:idx])
	}
	txt = strings.TrimLeft(txt, "#-*[] ")
	if txt == "" {
		if len(m.Attachments) > 0 {
			return "[附件] " + m.Attachments[0].Filename
		}
		return "笔记"
	}
	return txt
}
