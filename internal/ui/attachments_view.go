package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rememos/internal/memos"
)

func formatFileSize(bytes int64) string {
	switch {
	case bytes <= 0:
		return ""
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	case bytes < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(bytes)/(1024*1024*1024))
	}
}

func attachmentSortTime(state *AppState, a memos.Attachment) time.Time {
	if !a.CreateTime.IsZero() {
		return a.CreateTime
	}
	if parent := state.MemoForAttachment(a); parent != nil {
		return parent.Timestamp()
	}
	return time.Time{}
}

func clampMediaAspect(w, h int) float32 {
	if w <= 0 || h <= 0 {
		return 4.0 / 3.0
	}
	r := float32(w) / float32(h)
	if r < 0.48 {
		return 0.48
	}
	if r > 2.2 {
		return 2.2
	}
	return r
}

func attachmentMatchesFilter(a memos.Attachment, filter string) bool {
	switch filter {
	case "image":
		return a.IsImage()
	case "video":
		return a.IsVideo()
	case "file":
		return !a.IsImage() && !a.IsVideo()
	default:
		return true
	}
}

func filterAndSortAttachments(state *AppState, atts []memos.Attachment, query, filter, sortBy string, sortDesc bool) []memos.Attachment {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]memos.Attachment, 0, len(atts))
	for _, a := range atts {
		if !attachmentMatchesFilter(a, filter) {
			continue
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(a.Filename), q) ||
				strings.Contains(strings.ToLower(a.Type), q)
			if !matched {
				if parent := state.MemoForAttachment(a); parent != nil {
					if strings.Contains(strings.ToLower(parent.Content), q) {
						matched = true
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, a)
	}

	sort.SliceStable(out, func(i, j int) bool {
		switch sortBy {
		case "size":
			si, sj := out[i].SizeBytes(), out[j].SizeBytes()
			if si != sj {
				if sortDesc {
					return si > sj
				}
				return si < sj
			}
		case "name":
			ni, nj := strings.ToLower(out[i].Filename), strings.ToLower(out[j].Filename)
			if ni != nj {
				if sortDesc {
					return ni > nj
				}
				return ni < nj
			}
		default: // "date"
			ti, tj := attachmentSortTime(state, out[i]), attachmentSortTime(state, out[j])
			if !ti.Equal(tj) {
				if sortDesc {
					return ti.After(tj)
				}
				return ti.Before(tj)
			}
		}
		return strings.ToLower(out[i].Filename) < strings.ToLower(out[j].Filename)
	})
	return out
}

func renderAttachmentsView(state *AppState) {
	attScroll := ui.NewScrollState()
	var lastAttLoad time.Time
	renderElasticScrollView(state, attScroll, func(ev ui.ScrollEvent, st *ui.ScrollState) {
		if ev.DY > 0 && time.Since(lastAttLoad) > 220*time.Millisecond {
			maxY := st.MaxY()
			if maxY > 0 && st.Y() >= maxY-160 {
				filtered := filterAndSortAttachments(
					state,
					state.Attachments.Peek(),
					state.AttSearchQuery.Peek(),
					state.AttFilter.Peek(),
					state.AttSortBy.Peek(),
					state.AttSortDesc.Peek(),
				)
				if state.AttVisibleLimit.Peek() < len(filtered) {
					lastAttLoad = time.Now()
					state.ShowMoreAttachments()
				}
			}
		}
	}, []s.Attr{s.Width(s.Fill), s.Height(s.Fill)}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 26, 40, 26)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1400), s.Gap(14)).Children(func() {
				// Page Header
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					atts := state.Attachments.Get()
					filtered := filterAndSortAttachments(
						state,
						atts,
						state.AttSearchQuery.Get(),
						state.AttFilter.Get(),
						state.AttSortBy.Get(),
						state.AttSortDesc.Get(),
					)
					countText := fmt.Sprintf("%d 项", len(atts))
					if len(filtered) != len(atts) {
						countText = fmt.Sprintf("%d / %d 项", len(filtered), len(atts))
					}

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(iconPaperclip).Style(s.Width(18), s.Height(18), s.TextColor(colorTextMuted))
							ui.Text("附件库").Style(s.FontSize(uiSize+5), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text(countText).Style(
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
				})

				// Search + Type Filter + Sort + Column Count Toolbar
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(10, 14),
					s.Radius(12),
					s.Background(colorCard),
					s.BorderWidth(1),
					s.BorderColor(colorBorder),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Wrap(true),
					s.Gap(10),
				).Children(func() {
					// Search box (isolated from reactive rebuilds to preserve input focus)
					ui.Row().Style(
						s.Grow(1),
						s.MinWidth(200),
						s.MaxWidth(340),
						s.Padding(4, 10),
						s.Radius(8),
						s.Background(colorCanvas),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.Gap(6),
						s.Align(s.Center),
					).Children(func() {
						ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(colorTextFaint))
						ui.TextInput(state.AttSearchQuery).
							Placeholder("搜索文件名、格式或笔记内容...").
							OnChange(func() {
								state.AttVisibleLimit.Set(defaultAttPage)
							}).
							Style(
								s.Grow(1),
								s.FontSize(13),
								s.Background(colorCanvas),
								s.BorderWidth(0),
								s.Padding(2, 0),
							)
						ui.Show(func() bool { return strings.TrimSpace(state.AttSearchQuery.Get()) != "" }, func() {
							ui.ButtonBase().Style(styleIconButton, s.Padding(2)).Label("清空搜索").OnClick(func() {
								state.AttSearchQuery.Set("")
								state.AttVisibleLimit.Set(defaultAttPage)
							}).Children(func() {
								ui.Icon(iconClose).Style(s.Width(12), s.Height(12))
							})
						})
					})

					// Filter pills, sort selector, and column switcher
					ui.Dynamic(func() {
						uiSize := float32(state.UIFontSize.Get())
						btnSize := uiSize - 1
						if btnSize < 11 {
							btnSize = 11
						}
						activeFilter := state.AttFilter.Get()
						sortBy := state.AttSortBy.Get()
						sortDesc := state.AttSortDesc.Get()
						cols := state.AttCols.Get()
						atts := state.Attachments.Get()

						var imgCount, vidCount, fileCount int
						for _, a := range atts {
							switch {
							case a.IsImage():
								imgCount++
							case a.IsVideo():
								vidCount++
							default:
								fileCount++
							}
						}

						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							// Type filters
							filters := []struct {
								id    string
								label string
								count int
							}{
								{"all", "全部", len(atts)},
								{"image", "图片", imgCount},
								{"video", "视频", vidCount},
								{"file", "文件", fileCount},
							}
							ui.Row().Style(s.Gap(4), s.Padding(2), s.Radius(8), s.Background(colorSubtleBg)).Children(func() {
								for _, f := range filters {
									item := f
									active := activeFilter == item.id
									bg := s.Hex("#00000000")
									fg := colorTextMuted
									if active {
										bg = colorCard
										fg = colorText
									}
									lbl := item.label
									if item.count > 0 && item.id != "all" {
										lbl = fmt.Sprintf("%s %d", item.label, item.count)
									}
									attrs := []s.Attr{
										s.Padding(4, 9),
										s.Radius(6),
										s.FontSize(btnSize),
										s.Background(bg),
										s.TextColor(fg),
										s.Hover(s.TextColor(colorText)),
									}
									if active {
										attrs = append(attrs, s.BorderWidth(1), s.BorderColor(colorBorder), s.FontWeight(s.Medium))
									}
									ui.Button(lbl).Style(attrs...).OnClick(func() {
										state.AttFilter.Set(item.id)
										state.AttVisibleLimit.Set(defaultAttPage)
									})
								}
							})

							// Sort dropdown menu
							sortLabel := "最新优先"
							switch {
							case sortBy == "date" && !sortDesc:
								sortLabel = "最早优先"
							case sortBy == "size" && sortDesc:
								sortLabel = "文件最大"
							case sortBy == "size" && !sortDesc:
								sortLabel = "文件最小"
							case sortBy == "name" && !sortDesc:
								sortLabel = "名称 A-Z"
							case sortBy == "name" && sortDesc:
								sortLabel = "名称 Z-A"
							}
							sortBtn := ui.ButtonBase().Style(
								styleSecondaryButton,
								s.Gap(4),
								s.Padding(5, 10),
								s.Align(s.Center),
							).Children(func() {
								ui.Text("排序: " + sortLabel).Style(s.FontSize(btnSize))
								ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(colorTextMuted))
							})
							sortBtn.PopoverMenuButton(func(menu *ui.Menu) {
								menu.Item("时间：最新优先").OnClick(func() {
									state.AttSortBy.Set("date")
									state.AttSortDesc.Set(true)
								})
								menu.Item("时间：最早优先").OnClick(func() {
									state.AttSortBy.Set("date")
									state.AttSortDesc.Set(false)
								})
								menu.Separator()
								menu.Item("大小：从大到小").OnClick(func() {
									state.AttSortBy.Set("size")
									state.AttSortDesc.Set(true)
								})
								menu.Item("大小：从小到大").OnClick(func() {
									state.AttSortBy.Set("size")
									state.AttSortDesc.Set(false)
								})
								menu.Separator()
								menu.Item("名称：A → Z").OnClick(func() {
									state.AttSortBy.Set("name")
									state.AttSortDesc.Set(false)
								})
								menu.Item("名称：Z → A").OnClick(func() {
									state.AttSortBy.Set("name")
									state.AttSortDesc.Set(true)
								})
							}, ui.PopoverMenuButtonOptions{
								Placement: ui.Placement{Align: s.End},
							})

							// Column count selector (2 / 3 / 4 columns)
							ui.Row().Style(s.Gap(2), s.Padding(2), s.Radius(8), s.Background(colorSubtleBg)).Children(func() {
								for _, c := range []int{2, 3, 4} {
									colN := c
									active := cols == colN
									bg := s.Hex("#00000000")
									fg := colorTextMuted
									if active {
										bg = colorCard
										fg = colorText
									}
									attrs := []s.Attr{
										s.Padding(4, 8),
										s.Radius(6),
										s.FontSize(btnSize),
										s.Background(bg),
										s.TextColor(fg),
										s.Hover(s.TextColor(colorText)),
									}
									if active {
										attrs = append(attrs, s.BorderWidth(1), s.BorderColor(colorBorder), s.FontWeight(s.Medium))
									}
									ui.Button(fmt.Sprintf("%d 列", colN)).Style(attrs...).OnClick(func() {
										state.AttCols.Set(colN)
									})
								}
							})
						})
					})
				})

				// Masonry Waterfall Body
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					atts := state.Attachments.Get()
					attLimit := state.AttVisibleLimit.Get()
					loading := state.LoadingAtts.Get()
					query := state.AttSearchQuery.Get()
					filter := state.AttFilter.Get()
					sortBy := state.AttSortBy.Get()
					sortDesc := state.AttSortDesc.Get()
					cols := state.AttCols.Get()
					if cols < 2 {
						cols = 2
					}
					if cols > 4 {
						cols = 4
					}

					if loading && len(atts) == 0 {
						ui.Text("正在加载附件...").Style(s.FontSize(uiSize), s.TextColor(colorTextMuted), s.Padding(24, 0))
						return
					}
					if len(atts) == 0 {
						ui.Column().Style(styleCard, s.Align(s.Center), s.Padding(48, 24), s.Gap(8)).Children(func() {
							ui.Icon(iconImage).Style(s.Width(28), s.Height(28), s.TextColor(colorTextFaint))
							ui.Text("暂无附件").Style(s.FontSize(uiSize+1), s.FontWeight(s.Medium), s.TextColor(colorText))
							ui.Text("在笔记编辑器点击图片按钮、直接粘贴或拖拽文件即可上传。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
						})
						return
					}

					filtered := filterAndSortAttachments(state, atts, query, filter, sortBy, sortDesc)
					if len(filtered) == 0 {
						ui.Column().Style(styleCard, s.Align(s.Center), s.Padding(44, 24), s.Gap(10)).Children(func() {
							ui.Icon(iconSearch).Style(s.Width(26), s.Height(26), s.TextColor(colorTextFaint))
							ui.Text("没有匹配的附件").Style(s.FontSize(uiSize+1), s.FontWeight(s.Medium), s.TextColor(colorText))
							ui.Button("清除筛选与搜索").Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
								state.AttSearchQuery.Set("")
								state.AttFilter.Set("all")
							})
						})
						return
					}

					// Lightbox navigates across all filtered images in current sort order
					var galleryImages []memos.Attachment
					imgIndexByName := make(map[string]int)
					for _, a := range filtered {
						if a.IsImage() {
							imgIndexByName[a.Name] = len(galleryImages)
							galleryImages = append(galleryImages, a)
						}
					}

					visibleAtts := filtered
					if attLimit > 0 && len(visibleAtts) > attLimit {
						visibleAtts = visibleAtts[:attLimit]
					}

					client := state.clientFrom(state.Config.Peek())

					// Height-balanced waterfall distribution using true aspect ratios when cached.
					buckets := make([][]memos.Attachment, cols)
					colHeights := make([]float32, cols)
					for _, a := range visibleAtts {
						minCol := 0
						for c := 1; c < cols; c++ {
							if colHeights[c] < colHeights[minCol] {
								minCol = c
							}
						}
						buckets[minCol] = append(buckets[minCol], a)

						estH := float32(0.45) // footer base
						switch {
						case a.IsImage():
							attURL := client.AttachmentURL(a)
							sig := state.ThumbSignal(attURL)
							if bmp := sig.Peek(); bmp != nil {
								w, h := bmp.Size()
								estH += 1.0 / clampMediaAspect(w, h)
							} else {
								estH += 0.75 // 4:3 placeholder until bitmap arrives
							}
						case a.IsVideo():
							estH += 0.5625 // 16:9
						default:
							estH += 0.38
						}
						colHeights[minCol] += estH
					}

					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(14), s.Align(s.Start)).Children(func() {
						for c := 0; c < cols; c++ {
							colItems := buckets[c]
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(14)).Children(func() {
								for _, att := range colItems {
									renderAttachmentCard(state, client, att, uiSize, galleryImages, imgIndexByName)
								}
							})
						}
					})

					if len(visibleAtts) < len(filtered) {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
							ui.Button(fmt.Sprintf("显示更多附件 (%d / %d)", len(visibleAtts), len(filtered))).
								Style(styleSecondaryButton, s.FontSize(uiSize)).
								OnClick(func() { state.ShowMoreAttachments() })
						})
					}
				})
			})
		})
	})
}

func renderAttachmentCard(
	state *AppState,
	client *memos.Client,
	a memos.Attachment,
	uiSize float32,
	galleryImages []memos.Attachment,
	imgIndexByName map[string]int,
) {
	attURL := client.AttachmentURL(a)
	parentMemo := state.MemoForAttachment(a)
	sizeText := formatFileSize(a.SizeBytes())
	sortTS := attachmentSortTime(state, a)
	dateText := ""
	if !sortTS.IsZero() {
		dateText = memos.FormatMemoDate(sortTS, time.Now())
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Background(colorCard),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Hover(s.BorderColor(colorBorderHover)),
	).Children(func() {
		switch {
		case a.IsImage():
			idx := imgIndexByName[a.Name]
			sig := state.ThumbSignal(attURL)
			state.EnsureThumbnail(attURL)

			ui.Dynamic(func() {
				bmp := sig.Get()
				ratio := float32(4.0 / 3.0)
				if bmp != nil {
					w, h := bmp.Size()
					ratio = clampMediaAspect(w, h)
				}
				tile := ui.ButtonBase().Style(
					s.Width(s.Fill),
					s.AspectRatio(ratio),
					s.Radius(0),
					s.Padding(0),
					s.Background(colorSubtleBg),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Label(a.Filename).Tooltip(a.Filename + " · 点击预览大图").OnClick(func() {
					state.OpenLightbox(galleryImages, idx)
				})
				tile.Children(func() {
					if bmp != nil {
						ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					} else {
						ui.Icon(iconImage).Style(s.Width(24), s.Height(24), s.TextColor(colorTextFaint))
					}
				})
			})

		case a.IsVideo():
			badge := attachmentExtBadge(a)
			ui.Box().Style(
				s.Direction(s.Stacked),
				s.Width(s.Fill),
				s.AspectRatio(16.0/9.0),
				s.Background(s.Hex("#1C1917")),
			).Children(func() {
				ui.ButtonBase().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Padding(0),
					s.Radius(0),
					s.Background(s.Hex("#00000000")),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Label(a.Filename).Tooltip(a.Filename + " · 点击打开视频").OnClick(func() {
					if attURL != "" {
						_ = mygo.Shell.OpenExternal(attURL)
					}
				}).Children(func() {
					ui.Box().Style(
						s.Width(42),
						s.Height(42),
						s.Radius(999),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(s.RGBA(255, 255, 255, 0.24)),
						s.TextColor(s.Hex("#FFFFFF")),
					).Children(func() {
						ui.Icon(iconPlay).Style(s.Width(18), s.Height(18))
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text(badge).Style(
						s.FontSize(10),
						s.FontWeight(s.Semibold),
						s.Padding(2, 6),
						s.Radius(5),
						s.Background(s.RGBA(0, 0, 0, 0.62)),
						s.TextColor(s.Hex("#F5F5F4")),
					)
					if sizeText != "" {
						ui.Text(sizeText).Style(
							s.FontSize(10),
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(s.RGBA(0, 0, 0, 0.62)),
							s.TextColor(s.Hex("#E7E5E4")),
						)
					}
				})
			})

		default:
			badge := attachmentExtBadge(a)
			ui.ButtonBase().Style(
				s.Width(s.Fill),
				s.Height(96),
				s.Radius(0),
				s.Gap(8),
				s.Background(colorSubtleBg),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Hover(s.Background(colorSubtleHover)),
			).Label(a.Filename).Tooltip(a.Filename + " · 点击打开文件").OnClick(func() {
				if attURL != "" {
					_ = mygo.Shell.OpenExternal(attURL)
				}
			}).Children(func() {
				ui.Icon(iconPaperclip).Style(s.Width(22), s.Height(22), s.TextColor(colorTextMuted))
				if badge != "" && badge != "VIDEO" {
					ui.Text(badge).Style(
						s.FontSize(12),
						s.FontWeight(s.Semibold),
						s.Padding(2, 8),
						s.Radius(6),
						s.Background(colorCard),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.TextColor(colorTextMuted),
					)
				}
			})
		}

		// Card Footer
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6)).Children(func() {
			ui.Text(a.Filename).Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText), s.MaxLines(1)).Tooltip(a.Filename)

			metaParts := make([]string, 0, 2)
			if sizeText != "" {
				metaParts = append(metaParts, sizeText)
			}
			if dateText != "" {
				metaParts = append(metaParts, dateText)
			}
			if len(metaParts) > 0 {
				ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(11), s.TextColor(colorTextFaint), s.MaxLines(1))
			}

			if parentMemo != nil {
				snippet := strings.TrimSpace(strings.ReplaceAll(parentMemo.Content, "\n", " "))
				if snippet != "" {
					ui.Text(snippet).Style(s.FontSize(11), s.TextColor(colorTextMuted), s.MaxLines(1))
				}
			}

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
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
