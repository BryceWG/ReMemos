package main

import (
	"log"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"rememos/internal/config"
	"rememos/internal/fonts"
	rememosui "rememos/internal/ui"
	"rememos/internal/version"
)

func main() {
	// Aggressive GC + tight 96MB soft heap limit keeps native desktop RAM lean.
	debug.SetGCPercent(35)
	debug.SetMemoryLimit(96 << 20)
	mygo.App.SetName("ReMemos")
	mygo.App.SetVersion(version.Version)

	cfg, err := config.Load()
	if err != nil {
		log.Printf("load config failed, using defaults: %v", err)
	}

	// Safe before App.Run: ensures windows open immediately in the saved light/dark appearance.
	rememosui.ApplyThemeSource(cfg.Theme)

	mygo.App.WhenReady(func() {
		if _, err := fonts.LoadInstalled(ui.RegisterFont); err != nil {
			log.Printf("load installed fonts failed: %v", err)
		}
		state := rememosui.NewAppState(cfg, mygo.Theme.IsDark())

		// Apply our custom app icon to macOS Dock & desktop windows.
		_ = mygo.App.Dock.SetIcon(rememosui.AppIconPNG())

		var mainWin *mygo.Window
		var quickWin *mygo.Window

		showMain := func() {
			if mainWin == nil {
				return
			}
			if mainWin.IsMinimized() {
				mainWin.Restore()
			}
			mainWin.Show()
			mainWin.Focus()
		}

		// Lazily create Quick Capture window on first use so startup does not allocate a second GPU surface.
		toggleQuick := func() {
			if quickWin == nil {
				quickWin = mygo.NewWindow(mygo.WindowOptions{
					Title:     "快速记录 · ReMemos",
					Width:     540,
					Height:    290,
					Panel:     true,
					Frameless: true,
					Content: ui.View(func() {
						rememosui.RenderQuickCapture(state, func() { quickWin.Hide() })
					}),
				})
				_ = quickWin.SetIcon(rememosui.AppIconPNG())
				quickWin.OnClose(func(e *mygo.CloseEvent) {
					if e.Quitting {
						return
					}
					e.PreventDefault()
					quickWin.Hide()
				})
				quickWin.Focus()
				return
			}
			if quickWin.IsVisible() {
				quickWin.Hide()
			} else {
				quickWin.Show()
				quickWin.Focus()
			}
		}

		openWebMemos := func() {
			if srv := strings.TrimSpace(state.Config.Peek().ServerURL); srv != "" {
				_ = mygo.Shell.OpenExternal(srv)
			} else {
				showMain()
				state.OpenSettings(rememosui.TabAccount)
			}
		}

		openFocusComposer := func() {
			showMain()
			state.PageMode.Set(rememosui.PageTimeline)
			state.FocusedMemoID.Set("")
			state.ComposerFocus.Set(true)
		}

		openFloatingSearch := func() {
			showMain()
			state.PageMode.Set(rememosui.PageTimeline)
			state.ShowSearch.Set(true)
		}

		showAbout := func() {
			mygo.App.ShowAboutPanel(mygo.AboutPanelOptions{
				ApplicationName:    "ReMemos",
				ApplicationVersion: "v" + strings.TrimPrefix(version.Version, "v"),
				Copyright:          "轻量原生自托管 Memos 桌面客户端",
			})
		}

		state.OnShortcutChange = func(oldKey, newKey string) error {
			if oldKey != "" {
				mygo.GlobalShortcut.Unregister(oldKey)
			}
			return mygo.GlobalShortcut.Register(newKey, toggleQuick)
		}

		// Open file dialog on a goroutine so it never blocks the UI thread.
		pickFile := func() {
			go func() {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:   mainWin,
					Title:    "选择要上传的图片或附件",
					Multiple: true,
				})
				if err != nil {
					log.Printf("open file dialog failed: %v", err)
					return
				}
				for _, p := range paths {
					state.UploadAttachment(p)
				}
			}()
		}

		mygo.Theme.OnUpdated(func() {
			state.DarkMode.Set(mygo.Theme.IsDark())
		})

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:         "ReMemos",
			Width:         1080,
			Height:        760,
			MinWidth:      820,
			MinHeight:     560,
			TitleBarStyle: mygo.TitleBarHiddenInset,
			StateKey:      "main",
			Content: ui.View(func() {
				rememosui.RenderMainView(state, pickFile)
			}),
		})
		_ = mainWin.SetIcon(rememosui.AppIconPNG())

		// Closing the main window hides it to the menu bar / system tray instead of quitting.
		// Explicit quits (Cmd+Q, menu bar / tray Quit, Dock Quit, OS shutdown) set e.Quitting = true.
		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			e.PreventDefault()
			if mainWin.IsFullScreen() {
				mainWin.SetFullScreen(false)
			}
			mainWin.Hide()
		})

		mygo.App.OnWindowAllClosed(func() {
			// Keep running in the menu bar / system tray until explicitly quit.
		})

		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows {
				showMain()
			}
		})

		mainWin.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				state.UploadAttachment(p)
			}
		})

		// Native Application Menu Bar (macOS top menu bar & Windows/Linux window menu)
		var appMenuItems []*mygo.MenuItem
		if runtime.GOOS == "darwin" {
			appMenuItems = append(appMenuItems, &mygo.MenuItem{
				Label: "ReMemos",
				Submenu: []*mygo.MenuItem{
					{Label: "关于 ReMemos", Click: func(*mygo.MenuItem, *mygo.Window) { showAbout() }},
					{Label: "检查更新...", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.CheckForUpdates(true)
					}},
					mygo.Separator(),
					{Label: "偏好设置...", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.OpenSettings(rememosui.TabAccount)
					}},
					mygo.Separator(),
					{Role: mygo.RoleServices},
					mygo.Separator(),
					{Role: mygo.RoleHide},
					{Role: mygo.RoleHideOthers},
					{Role: mygo.RoleUnhide},
					mygo.Separator(),
					{Role: mygo.RoleQuit},
				},
			})
		}

		fileSubmenu := []*mygo.MenuItem{
			{Label: "快速记录", Click: func(*mygo.MenuItem, *mygo.Window) { toggleQuick() }},
			{Label: "聚焦写作", Accelerator: "CmdOrCtrl+Shift+F", Click: func(*mygo.MenuItem, *mygo.Window) { openFocusComposer() }},
			{Label: "上传图片 / 附件...", Accelerator: "CmdOrCtrl+U", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				pickFile()
			}},
			mygo.Separator(),
			{Label: "立即同步云端", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.ManualRefresh()
			}},
			{Label: "打开网页端 Memos", Click: func(*mygo.MenuItem, *mygo.Window) { openWebMemos() }},
			mygo.Separator(),
			{Label: "偏好设置...", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.OpenSettings(rememosui.TabAccount)
			}},
			{Label: "检查更新...", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.CheckForUpdates(true)
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}
		if runtime.GOOS != "darwin" {
			fileSubmenu = append(fileSubmenu, &mygo.MenuItem{
				Label:       "退出 ReMemos",
				Accelerator: "Ctrl+Q",
				Click:       func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
			})
		}

		appMenuItems = append(appMenuItems,
			&mygo.MenuItem{
				Label:   "笔记",
				Submenu: fileSubmenu,
			},
			&mygo.MenuItem{
				Label: "编辑",
				Submenu: []*mygo.MenuItem{
					{Role: mygo.RoleUndo},
					{Role: mygo.RoleRedo},
					mygo.Separator(),
					{Role: mygo.RoleCut},
					{Role: mygo.RoleCopy},
					{Role: mygo.RolePaste},
					{Role: mygo.RoleSelectAll},
					mygo.Separator(),
					{Label: "插入加粗 (**文字**)", Accelerator: "CmdOrCtrl+B", Click: func(*mygo.MenuItem, *mygo.Window) { state.InsertEditorSnippet("**加粗**", true) }},
					{Label: "插入待办事项 (- [ ])", Accelerator: "CmdOrCtrl+Shift+L", Click: func(*mygo.MenuItem, *mygo.Window) { state.InsertEditorSnippet("- [ ] ", false) }},
					{Label: "插入代码块", Accelerator: "CmdOrCtrl+E", Click: func(*mygo.MenuItem, *mygo.Window) { state.InsertEditorSnippet("```\n\n```", false) }},
					{Label: "插入标签 (#)", Accelerator: "CmdOrCtrl+J", Click: func(*mygo.MenuItem, *mygo.Window) { state.InsertEditorSnippet("#", true) }},
				},
			},
			&mygo.MenuItem{
				Label: "视图",
				Submenu: []*mygo.MenuItem{
					{Label: "时间线", Accelerator: "CmdOrCtrl+1", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.PageMode.Set(rememosui.PageTimeline)
					}},
					{Label: "月历视图", Accelerator: "CmdOrCtrl+2", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.OpenCalendar()
					}},
					{Label: "附件库", Accelerator: "CmdOrCtrl+3", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.OpenAttachments()
					}},
					{Label: "未完成待办", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.SelectView(rememosui.ViewTasks)
					}},
					{Label: "清除筛选并返回主页", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.ClearFilters()
					}},
					mygo.Separator(),
					{Label: "悬浮搜索面板", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) { openFloatingSearch() }},
					{Label: "切换 Markdown 实时预览", Accelerator: "CmdOrCtrl+P", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.ToggleComposerPreview()
					}},
					mygo.Separator(),
					{
						Label: "时间线排版",
						Submenu: []*mygo.MenuItem{
							{Label: "单列列表", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(1) }},
							{Label: "2 列瀑布流", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(2) }},
							{Label: "3 列瀑布流", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(3) }},
							mygo.Separator(),
							{Label: "切换全宽显示", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineFullWidth(!state.TimelineFullWidth.Peek()) }},
						},
					},
					{
						Label: "外观主题",
						Submenu: []*mygo.MenuItem{
							{Label: "跟随系统", Click: func(*mygo.MenuItem, *mygo.Window) { state.UpdateThemeMode(config.ThemeSystem) }},
							{Label: "浅色（暖纸）", Click: func(*mygo.MenuItem, *mygo.Window) { state.UpdateThemeMode(config.ThemeLight) }},
							{Label: "深色（炭黑）", Click: func(*mygo.MenuItem, *mygo.Window) { state.UpdateThemeMode(config.ThemeDark) }},
						},
					},
					mygo.Separator(),
					{Role: mygo.RoleToggleFullScreen},
				},
			},
			&mygo.MenuItem{Role: mygo.RoleWindowMenu},
		)
		mygo.App.SetMenu(mygo.NewMenu(appMenuItems))

		// Rich System Tray / Menu Bar Status Icon
		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "快速记录", Subtitle: cfg.GlobalShortcut, Click: func(*mygo.MenuItem, *mygo.Window) { toggleQuick() }},
			{Label: "聚焦写作", Click: func(*mygo.MenuItem, *mygo.Window) { openFocusComposer() }},
			{Label: "悬浮搜索", Click: func(*mygo.MenuItem, *mygo.Window) { openFloatingSearch() }},
			mygo.Separator(),
			{Label: "打开主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
			{
				Label: "快速跳转",
				Submenu: []*mygo.MenuItem{
					{Label: "全部时间线", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.ClearFilters()
					}},
					{Label: "月历视图", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.OpenCalendar()
					}},
					{Label: "附件库", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.OpenAttachments()
					}},
					mygo.Separator(),
					{Label: "未完成待办", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.SelectView(rememosui.ViewTasks)
					}},
					{Label: "含附件笔记", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.SelectView(rememosui.ViewAttachments)
					}},
					{Label: "已置顶笔记", Click: func(*mygo.MenuItem, *mygo.Window) {
						showMain()
						state.SelectView(rememosui.ViewPinned)
					}},
				},
			},
			{
				Label: "排版与主题",
				Submenu: []*mygo.MenuItem{
					{Label: "单列列表", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(1) }},
					{Label: "2 列瀑布流", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(2) }},
					{Label: "3 列瀑布流", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineCols(3) }},
					{Label: "切换全宽显示", Click: func(*mygo.MenuItem, *mygo.Window) { state.SetTimelineFullWidth(!state.TimelineFullWidth.Peek()) }},
					mygo.Separator(),
					{Label: "切换浅色 / 深色主题", Click: func(*mygo.MenuItem, *mygo.Window) { state.ToggleTheme() }},
				},
			},
			mygo.Separator(),
			{Label: "立即同步云端", Click: func(*mygo.MenuItem, *mygo.Window) { state.ManualRefresh() }},
			{Label: "打开网页端 Memos", Click: func(*mygo.MenuItem, *mygo.Window) { openWebMemos() }},
			{Label: "偏好设置...", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.OpenSettings(rememosui.TabAccount)
			}},
			{Label: "检查更新 (v" + strings.TrimPrefix(version.Version, "v") + ")", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.CheckForUpdates(true)
			}},
			mygo.Separator(),
			{Label: "退出 ReMemos", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})
		if _, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "rememos-tray",
			Icon:           rememosui.TrayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        "ReMemos v" + strings.TrimPrefix(version.Version, "v"),
			Menu:           trayMenu,
		}); err != nil {
			log.Printf("create tray failed: %v", err)
		}

		// macOS Dock context menu
		mygo.App.Dock.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: "快速记录", Click: func(*mygo.MenuItem, *mygo.Window) { toggleQuick() }},
			{Label: "聚焦写作", Click: func(*mygo.MenuItem, *mygo.Window) { openFocusComposer() }},
			{Label: "悬浮搜索", Click: func(*mygo.MenuItem, *mygo.Window) { openFloatingSearch() }},
			mygo.Separator(),
			{Label: "立即同步云端", Click: func(*mygo.MenuItem, *mygo.Window) { state.ManualRefresh() }},
			{Label: "偏好设置...", Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
				state.OpenSettings(rememosui.TabAccount)
			}},
		}))

		shortcut := cfg.GlobalShortcut
		if shortcut == "" {
			shortcut = "CmdOrCtrl+Shift+M"
		}
		if err := mygo.GlobalShortcut.Register(shortcut, toggleQuick); err != nil {
			log.Printf("register global shortcut %q failed: %v", shortcut, err)
		}

		if cfg.Configured() {
			state.VerifyAndRefresh()
		}
		if cfg.ShouldAutoCheckUpdate() {
			state.CheckForUpdates(false)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
