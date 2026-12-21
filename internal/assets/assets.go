package assets

import _ "embed"

// AppIconPNG is the 256x256 transparent PNG app icon embedded for Dock / Window / Taskbar display.
//
//go:embed appicon.png
var AppIconPNG []byte

// TrayIconPNG is the 44x44 monochrome template PNG icon embedded for the macOS menu bar & system tray.
//
//go:embed tray_template.png
var TrayIconPNG []byte
