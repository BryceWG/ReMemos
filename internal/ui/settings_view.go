package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"rememos/internal/config"
	"rememos/internal/memos"
	"rememos/internal/version"
)

// RenderSettingsView renders a comprehensive, 4-tab Settings page matching Memos Web ergonomics:
// 账号与连接 / 外观与字号 (live UI, Editor, Note font sizes + preview) / 写作与偏好 / 快捷键与桌面.
func RenderSettingsView(state *AppState) {
	cfg := state.Config.Peek()

	urlSig := ui.NewSignal(cfg.ServerURL)
	tokSig := ui.NewSignal(cfg.AccessToken)
	hideTokSig := ui.NewSignal(true)
	keySig := ui.NewSignal(cfg.GlobalShortcut)
	updateURLSig := ui.NewSignal(cfg.UpdateCheckURL)
	testMsgSig := ui.NewSignal("")
	testOKSig := ui.NewSignal(false)
	formErrSig := ui.NewSignal("")

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(24, 28, 44, 28)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Gap(16)).Children(func() {
				// Page title + return button
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					configured := state.Config.Get().Configured()
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Column().Style(s.Gap(3)).Children(func() {
							ui.Text("偏好设置").Style(s.FontSize(uiSize+6), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text("管理 Memos 连接、主题与字号、写作习惯以及桌面快捷键。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
						})
						if configured {
							ui.Button("返回时间线").Style(styleSecondaryButton, s.FontSize(uiSize)).OnClick(func() {
								state.PageMode.Set(PageTimeline)
							})
						}
					})
				})

				// 4-tab horizontal navigation bar
				ui.Dynamic(func() {
					tab := state.SettingsTab.Get()
					uiSize := float32(state.UIFontSize.Get())
					tabs := []struct {
						id    SettingsTab
						label string
						icon  *ui.SVG
					}{
						{TabAccount, "账号与连接", iconUser},
						{TabAppearance, "外观与字号", iconType},
						{TabEditor, "写作与偏好", iconSliders},
						{TabAI, "AI 助手", iconSparkles},
						{TabShortcuts, "快捷键与桌面", iconKeyboard},
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Gap(6),
						s.Padding(4),
						s.Radius(10),
						s.Background(colorSubtleBg),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
					).Children(func() {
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
								s.Padding(7, 10),
								s.Radius(7),
								s.Gap(6),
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
								state.SettingsTab.Set(item.id)
							}).Children(func() {
								ui.Icon(item.icon).Style(s.Width(14), s.Height(14))
								ui.Text(item.label).Style(s.FontSize(uiSize), s.FontWeight(s.Medium))
							})
						}
					})
				})

				// Active tab body
				ui.Dynamic(func() {
					switch state.SettingsTab.Get() {
					case TabAppearance:
						renderAppearanceTab(state)
					case TabEditor:
						renderEditorPrefsTab(state)
					case TabAI:
						renderAISettingsTab(state)
					case TabShortcuts:
						renderShortcutsTab(state, keySig, updateURLSig)
					default:
						renderAccountTab(state, urlSig, tokSig, hideTokSig, testMsgSig, testOKSig, formErrSig)
					}
				})
			})
		})
	})
}

func renderAccountTab(
	state *AppState,
	urlSig, tokSig *ui.Signal[string],
	hideTokSig *ui.Signal[bool],
	testMsgSig *ui.Signal[string],
	testOKSig *ui.Signal[bool],
	formErrSig *ui.Signal[string],
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		// Current signed-in account summary card (if connected)
		ui.Show(func() bool { return state.User.Get() != nil }, func() {
			ui.Dynamic(func() {
				u := state.User.Get()
				if u == nil {
					return
				}
				uiSize := float32(state.UIFontSize.Get())
				total := state.TotalMemos.Get()
				tagCount := len(state.AllTagCounts.Get())
				ui.Row().Style(
					styleCard,
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
				).Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						name := u.DisplayName
						if name == "" {
							name = u.Username
						}
						ui.Text(fmt.Sprintf("%s (@%s)", name, u.Username)).Style(s.FontSize(uiSize+1), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text(fmt.Sprintf("已同步 %d 条笔记 · %d 个标签 · %s", total, tagCount, state.Config.Get().ServerURL)).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
					})
					ui.Button("打开网页端").Style(styleSecondaryButton, s.FontSize(uiSize-1)).OnClick(func() {
						if srv := state.Config.Peek().ServerURL; srv != "" {
							_ = mygo.Shell.OpenExternal(srv)
						}
					})
				})
			})
		})

		// Server & Token form card
		ui.Column().Style(styleCard, s.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Memos 服务器连接").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("兼容 Memos 26.10+ (/api/*)。请在网页端「设置 → 我的账号 → 访问令牌」生成 PAT。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("服务器地址").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.TextInput(urlSig).
					Placeholder("https://memos.example.com").
					Style(s.Width(s.Fill))
			})

			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text("访问令牌 (Personal Access Token)").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(tokSig).
						Password(hideTokSig).
						Placeholder("memos_pat_...").
						Style(s.Grow(1))
					ui.Dynamic(func() {
						ic := iconEye
						tip := "显示令牌"
						if !hideTokSig.Get() {
							ic = iconEyeOff
							tip = "隐藏令牌"
						}
						ui.ButtonBase().Style(styleSecondaryButton, s.Padding(7)).Label(tip).Tooltip(tip).OnClick(func() {
							hideTokSig.Set(!hideTokSig.Peek())
						}).Children(func() {
							ui.Icon(ic).Style(s.Width(15), s.Height(15))
						})
					})
				})
			})

			// Connection test result banner
			ui.Show(func() bool { return testMsgSig.Get() != "" }, func() {
				ui.Dynamic(func() {
					ok := testOKSig.Get()
					bg := colorDangerBg
					fg := colorDanger
					if ok {
						bg = colorSuccessBg
						fg = colorSuccess
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(9, 12),
						s.Radius(8),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(fg),
					).Children(func() {
						ui.Text(testMsgSig.Get()).Style(s.FontSize(12), s.TextColor(fg))
					})
				})
			})

			// Validation error banner
			ui.Show(func() bool { return formErrSig.Get() != "" }, func() {
				ui.Dynamic(func() {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(9, 12),
						s.Radius(8),
						s.Background(colorDangerBg),
						s.BorderWidth(1),
						s.BorderColor(colorDanger),
					).Children(func() {
						ui.Text(formErrSig.Get()).Style(s.FontSize(12), s.TextColor(colorDanger))
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
				ui.Button("测试连接").Style(styleSecondaryButton, s.FontSize(13)).OnClick(func() {
					formErrSig.Set("")
					testMsgSig.Set("正在测试连接...")
					testOKSig.Set(true)
					state.TestConnection(urlSig.Peek(), tokSig.Peek(), func(ok bool, msg string) {
						testOKSig.Set(ok)
						testMsgSig.Set(msg)
					})
				})

				ui.Button("保存并同步").Style(styleAccentButton, s.FontSize(13)).OnClick(func() {
					formErrSig.Set("")
					if err := state.SaveConnection(urlSig.Peek(), tokSig.Peek()); err != nil {
						formErrSig.Set(err.Error())
					}
				})
			})
		})
	})
}

func renderAppearanceTab(state *AppState) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		// Theme selector card
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				mode := state.Config.Get().Theme
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("界面主题").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("浅色采用 Memos 暖纸石色调，深色采用低对比暖炭黑。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})

				themes := []struct {
					mode  config.ThemeMode
					label string
				}{
					{config.ThemeSystem, "跟随系统"},
					{config.ThemeLight, "浅色 (暖纸)"},
					{config.ThemeDark, "深色 (炭黑)"},
				}
				ui.Row().Style(s.Gap(8)).Children(func() {
					for _, th := range themes {
						item := th
						active := mode == item.mode
						st := styleSecondaryButton
						if active {
							st = styleAccentButton
						}
						ui.Button(item.label).Style(st, s.FontSize(uiSize)).OnClick(func() {
							state.UpdateThemeMode(item.mode)
						})
					}
				})
			})
		})

		// Independent font sizes card (UI / Editor / Note body)
		ui.Column().Style(styleCard, s.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				uiSize := state.UIFontSize.Get()
				edSize := state.EditorFontSize.Get()
				noteSize := state.NoteFontSize.Get()
				preserve := state.PreserveBreaks.Get()

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("字体大小").Style(s.FontSize(float32(uiSize+2)), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text("三项字号相互独立，调整后立即全局生效并自动保存。").Style(s.FontSize(float32(uiSize-1)), s.TextColor(colorTextMuted))
					})
					ui.Button("恢复默认").Style(styleGhostButton, s.FontSize(float32(uiSize-1))).OnClick(func() {
						state.UpdateTypography(13, 14, 14, preserve)
						state.Toast("已恢复默认字号")
					})
				})

				renderFontSizeRow("界面字号 (UI)", "侧边栏、标签树、按钮与日期元信息", uiSize, 11, 18, func(next int) {
					state.UpdateTypography(next, edSize, noteSize, preserve)
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
				renderFontSizeRow("编辑器字号", "顶部输入框、行内编辑与快速记录面板", edSize, 12, 22, func(next int) {
					state.UpdateTypography(uiSize, next, noteSize, preserve)
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))
				renderFontSizeRow("笔记正文字号", "时间线卡片内的 Markdown 正文与列表", noteSize, 12, 22, func(next int) {
					state.UpdateTypography(uiSize, edSize, next, preserve)
				})
			})
		})

		// Live Typography Preview card
		ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				uiSize := state.UIFontSize.Get()
				noteSize := state.NoteFontSize.Get()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("实时效果预览").Style(s.FontSize(float32(uiSize)), s.FontWeight(s.Medium), s.TextColor(colorTextMuted))
					ui.Text(fmt.Sprintf("UI %dpx · 正文 %dpx", uiSize, noteSize)).Style(s.FontSize(11), s.TextColor(colorTextFaint))
				})
				sample := "今天整理了多级标签与字号配置，阅读体验舒服很多。\n\n- [x] 暖纸背景与柔和灰蓝点缀\n- [ ] 试试 `笔记正文字号` 实时调节"
				mdOpts := markdown.Options{
					Theme:              buildMarkdownTheme(noteSize),
					PreserveLineBreaks: state.PreserveBreaks.Get(),
				}
				markdown.View(sample, &mdOpts)
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Button("#个人/随笔").Style(stylePillButton, s.FontSize(float32(uiSize-1)))
					ui.Button("#效率").Style(stylePillButton, s.FontSize(float32(uiSize-1)))
				})
			})
		})
	})
}

func renderFontSizeRow(title, desc string, value, minVal, maxVal int, onChange func(int)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
			ui.Text(desc).Style(s.FontSize(12), s.TextColor(colorTextMuted))
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Button("A-").Style(styleSecondaryButton, s.Padding(4, 10), s.FontSize(12)).OnClick(func() {
				if value > minVal {
					onChange(value - 1)
				}
			})
			ui.Box().Style(
				s.Width(52),
				s.Padding(4, 0),
				s.Radius(7),
				s.Background(colorSubtleBg),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Text(fmt.Sprintf("%d px", value)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colorText))
			})
			ui.Button("A+").Style(styleSecondaryButton, s.Padding(4, 10), s.FontSize(12)).OnClick(func() {
				if value < maxVal {
					onChange(value + 1)
				}
			})
		})
	})
}

func renderEditorPrefsTab(state *AppState) {
	ui.Column().Style(styleCard, s.Gap(16)).Children(func() {
		ui.Dynamic(func() {
			cfg := state.Config.Get()
			uiSize := float32(state.UIFontSize.Get())
			preserve := state.PreserveBreaks.Get()

			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("写作与同步偏好").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text("自定义新笔记的默认可见范围、换行渲染以及每页加载条数。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
			})

			// Default visibility
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Text("新建笔记默认可见性").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				visOpts := []struct {
					v     memos.Visibility
					label string
				}{
					{memos.VisibilityPrivate, "仅自己"},
					{memos.VisibilityProtected, "登录用户可见"},
					{memos.VisibilityPublic, "所有人可见"},
				}
				ui.Row().Style(s.Gap(8)).Children(func() {
					for _, vo := range visOpts {
						item := vo
						st := styleSecondaryButton
						if memos.Visibility(cfg.DefaultVis) == item.v {
							st = styleAccentButton
						}
						ui.Button(item.label).Style(st, s.FontSize(uiSize)).OnClick(func() {
							state.UpdateEditorPrefs(item.v, cfg.PageSize)
						})
					}
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Preserve single line breaks
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("保留单换行").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
					ui.Text("开启后，笔记中的单个回车将直接换行显示（与 Memos 网页端一致）。").Style(s.FontSize(12), s.TextColor(colorTextMuted))
				})
				lbl := "已开启"
				st := styleAccentButton
				if !preserve {
					lbl = "已关闭"
					st = styleSecondaryButton
				}
				ui.Button(lbl).Style(st, s.FontSize(12), s.Padding(5, 12)).OnClick(func() {
					state.UpdateTypography(state.UIFontSize.Peek(), state.EditorFontSize.Peek(), state.NoteFontSize.Peek(), !preserve)
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Auto-collapse height threshold for long memos
			collapseH := state.CollapseHeight.Get()
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("长笔记自动折叠高度").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
					ui.Text("时间线中笔记正文超过此高度时自动折叠，可点击展开全文或在悬浮阅读视图中查看。").Style(s.FontSize(12), s.TextColor(colorTextMuted))
				})
				presets := []struct {
					px    int
					label string
				}{
					{0, "不折叠"},
					{240, "240 px"},
					{360, "360 px"},
					{480, "480 px"},
					{640, "640 px"},
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					for _, pr := range presets {
						item := pr
						st := styleSecondaryButton
						if collapseH == item.px {
							st = styleAccentButton
						}
						ui.Button(item.label).Style(st, s.FontSize(uiSize)).OnClick(func() {
							state.UpdateCollapseHeight(item.px)
						})
					}
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.Button("-").Style(styleSecondaryButton, s.Padding(4, 10), s.FontSize(12)).OnClick(func() {
							if collapseH <= 160 {
								state.UpdateCollapseHeight(0)
							} else {
								state.UpdateCollapseHeight(collapseH - 40)
							}
						})
						ui.Button("+").Style(styleSecondaryButton, s.Padding(4, 10), s.FontSize(12)).OnClick(func() {
							if collapseH == 0 {
								state.UpdateCollapseHeight(240)
							} else {
								state.UpdateCollapseHeight(collapseH + 40)
							}
						})
					})
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Page size selector
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Text("每页加载笔记条数").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
				sizes := []int{20, 30, 50, 100}
				ui.Row().Style(s.Gap(8)).Children(func() {
					for _, sz := range sizes {
						n := sz
						st := styleSecondaryButton
						if cfg.PageSize == n {
							st = styleAccentButton
						}
						ui.Button(fmt.Sprintf("%d 条", n)).Style(st, s.FontSize(uiSize)).OnClick(func() {
							state.UpdateEditorPrefs(memos.Visibility(cfg.DefaultVis), n)
							state.Toast(fmt.Sprintf("每页将加载 %d 条笔记", n))
						})
					}
				})
			})
		})
	})
}

func renderShortcutsTab(state *AppState, keySig, updateURLSig *ui.Signal[string]) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("全局快速记录快捷键").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("在任意应用中按下此组合键，随时呼出悬浮快速记录窗口。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(keySig).
					Placeholder("CmdOrCtrl+Shift+M").
					Style(s.Grow(1))
				ui.Button("应用快捷键").Style(styleAccentButton, s.FontSize(13)).OnClick(func() {
					if err := state.UpdateShortcut(keySig.Peek()); err != nil {
						state.showError("快捷键设置失败: " + err.Error())
						return
					}
					state.Toast("全局快捷键已更新: " + keySig.Peek())
				})
			})

			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				presets := []string{"CmdOrCtrl+Shift+M", "CmdOrCtrl+Alt+M", "Alt+Space"}
				for _, p := range presets {
					preset := p
					ui.Button(preset).Style(styleSecondaryButton, s.FontSize(11), s.Padding(4, 9)).OnClick(func() {
						keySig.Set(preset)
					})
				}
			})
		})

		// In-app keyboard shortcuts cheat sheet
		ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("应用内快捷键").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("编辑、搜索、导航与预览均支持键盘直达。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})

				shortcuts := []struct {
					keys string
					desc string
				}{
					{ui.ShortcutText(ui.Cmd, ui.KeyK) + " / " + ui.ShortcutText(ui.Cmd, ui.KeyF), "打开或关闭搜索面板（支持 #标签 搜索）"},
					{ui.ShortcutText(ui.Cmd, ui.KeyR), "立即同步云端笔记与标签"},
					{ui.ShortcutText(ui.Cmd, ui.KeyB), "编辑器插入加粗 (**文字**)"},
					{ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyL), "编辑器插入待办事项 (- [ ] )"},
					{ui.ShortcutText(ui.Cmd, ui.KeyE), "编辑器插入代码块"},
					{ui.ShortcutText(ui.Cmd, ui.KeyJ), "编辑器插入标签 (#)"},
					{ui.ShortcutText(ui.Cmd, ui.KeyP), "切换 Markdown 实时预览"},
					{ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyF), "切换编辑器聚焦模式"},
					{ui.ShortcutText(ui.Cmd, ui.Key1) + " / 2 / 3 / ,", "切换 时间线 / 日历 / 附件库 / 设置"},
					{"双击笔记卡片", "直接进入行内编辑模式"},
					{"Esc", "关闭图片预览 / 退出聚焦 / 取消编辑"},
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, sc := range shortcuts {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Padding(4, 0),
						).Children(func() {
							ui.Text(sc.desc).Style(s.FontSize(uiSize-1), s.TextColor(colorText))
							ui.Text(sc.keys).Style(
								s.FontSize(11),
								s.FontWeight(s.Medium),
								s.Padding(2, 8),
								s.Radius(6),
								s.Background(colorSubtleBg),
								s.BorderWidth(1),
								s.BorderColor(colorBorder),
								s.TextColor(colorTextMuted),
							)
						})
					}
				})
			})
		})

		// App version & update checker card
		ui.Column().Style(styleCard, s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				uiSize := float32(state.UIFontSize.Get())
				checking := state.CheckingUpdate.Get()
				statusMsg := state.UpdateStatusMsg.Get()
				avail := state.UpdateAvailable.Get()

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("版本与更新").Style(s.FontSize(uiSize+2), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text(fmt.Sprintf("当前版本 v%s · 通过仓库 version.json 检测更新", version.Version)).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
					})
					btnLabel := "立即检查更新"
					if checking {
						btnLabel = "正在检查..."
					}
					ui.Button(btnLabel).Style(styleAccentButton, s.FontSize(uiSize-1)).OnClick(func() {
						if !checking {
							state.CheckForUpdates(true)
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("启动时自动检查更新").Style(s.FontSize(uiSize), s.FontWeight(s.Medium), s.TextColor(colorText))
						ui.Text("开启后将在应用启动时静默检测新版本并在时间线顶部提示。").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
					})
					renderThemeSwitch(state.AutoCheckUpdate, "启动时自动检查更新", func(on bool) {
						state.UpdateAutoCheck(on, updateURLSig.Peek())
					})
				})

				if avail != nil {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(10, 12),
						s.Radius(8),
						s.Gap(6),
						s.Background(colorSubtleBg),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(fmt.Sprintf("发现新版本 v%s", avail.Latest.Version)).Style(s.FontSize(uiSize), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Button("前往下载").Style(styleAccentButton, s.FontSize(uiSize-1), s.Padding(4, 10)).OnClick(func() {
								state.OpenUpdateDownload()
							})
						})
						if strings.TrimSpace(avail.Latest.Notes) != "" {
							ui.Text(avail.Latest.Notes).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
						}
					})
				} else if statusMsg != "" {
					ui.Text(statusMsg).Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				}
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Dynamic(func() {
					uiSize := float32(state.UIFontSize.Get())
					ui.Text("自定义 version.json 地址（可选，留空使用内置仓库）").Style(s.FontSize(uiSize-1), s.TextColor(colorTextMuted))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(updateURLSig).
						Placeholder(version.DefaultUpdateURL()).
						Style(s.Grow(1))
					ui.Button("保存").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
						state.UpdateAutoCheck(state.AutoCheckUpdate.Peek(), updateURLSig.Peek())
						state.Toast("更新源地址已保存")
					})
				})
			})
		})

		// Local config file location & Reveal in Finder/Explorer
		ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
			cfgPath, _ := config.Path()
			ui.Text("本地配置文件").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
			if cfgPath != "" {
				ui.Text(cfgPath).Style(s.FontSize(12), s.TextColor(colorTextMuted))
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("在访达 / 文件管理器中显示").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
					if cfgPath != "" {
						_ = mygo.Shell.RevealItem(cfgPath)
					}
				})
				ui.Button("刷新全部数据").Style(styleSecondaryButton, s.FontSize(12)).OnClick(func() {
					state.ManualRefresh()
				})
			})
		})
	})
}
