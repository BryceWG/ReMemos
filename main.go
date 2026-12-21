package main

import (
	"log"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"rememos/internal/config"
	rememosui "rememos/internal/ui"
)

func main() {
	// Aggressive GC + tight 96MB soft heap limit keeps native desktop RAM lean.
	debug.SetGCPercent(35)
	debug.SetMemoryLimit(96 << 20)
	mygo.App.SetName("ReMemos")

	cfg, err := config.Load()
	if err != nil {
		log.Printf("load config failed, using defaults: %v", err)
	}

	// Safe before App.Run: ensures windows open immediately in the saved light/dark appearance.
	rememosui.ApplyThemeSource(cfg.Theme)

	mygo.App.WhenReady(func() {
		state := rememosui.NewAppState(cfg, mygo.Theme.IsDark())

		var mainWin *mygo.Window
		var quickWin *mygo.Window

		showMain := func() {
			if mainWin == nil {
				return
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

		mainWin.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				state.UploadAttachment(p)
			}
		})

		// System Menu Bar / Tray Icon
		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "快速记录", Click: func(*mygo.MenuItem, *mygo.Window) { toggleQuick() }},
			{Label: "打开主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
			mygo.Separator(),
			{Label: "退出 ReMemos", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})
		if _, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "rememos-tray",
			Icon:           rememosui.TrayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        "ReMemos",
			Menu:           trayMenu,
		}); err != nil {
			log.Printf("create tray failed: %v", err)
		}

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
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
