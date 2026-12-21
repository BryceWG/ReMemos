# AGENTS.md — ReMemos Development Guide

This file documents the architecture, invariants, and verification commands for coding agents working in `/Users/bryce/Codespace/rememos`.

## Project Overview

- **Product**: **ReMemos** — a lightweight, native cross-platform desktop client (macOS + Windows, `CGO_ENABLED=0`) for self-hosted **Memos 26.10+** (`/api/*`).
- **Stack**: Go (`go.mod`, `vendor/` vendored) + **MyGo v1.0.0-beta.14** native GPU UI framework (`github.com/egoist/mygo`). No Electron, no WebView, no CGO.
- **Directory Layout**:
  - `main.go` — app entry, GC/memory limits, main & lazy quick-capture windows, native menu bar, system tray, Dock menu, global shortcut, startup sync & update check.
  - `internal/config/` — atomic JSON persistence (`os.UserConfigDir()/rememos/config.json`, `0600`) for server URL, PAT, theme, typography, timeline layout/sort, preview, and update preferences.
  - `internal/memos/` — Memos 26.10+ HTTP client (`/api/auth/me`, `/api/memos`, `/api/users/*/stats`, `/api/attachments`), multi-level tag tree builder, date formatting, task checkbox toggling.
  - `internal/cache/` — local disk JSON snapshot (offline mode + instant startup) and SHA-256 disk cache for image attachments.
  - `internal/assets/` — `//go:embed` PNG assets (`appicon.png` 256px, `tray_template.png` 44px).
  - `internal/version/` — build version & CI-injected GitHub repo slug (`-ldflags`).
  - `internal/updater/` — semantic version comparator & `version.json` HTTP checker.
  - `internal/ui/` — reactive MyGo UI (`state.go`, `theme.go`, `icons.go`, `app_view.go`, `memo_card.go`, `calendar_view.go`, `settings_view.go`, `app_view_test.go`).
  - `assets/` — high-res `appicon.png` (1024px), `appicon.icns` (macOS), `appicon.ico` (Windows).
  - `version.json` + `.github/workflows/release.yml` — single source of truth for versioned GitHub Releases.

## Critical Architectural Invariants

1. **MyGo Reactivity & Threading**:
   - All background goroutines **must** marshal UI signal writes onto the UI thread via `state.post(func() { ... })`.
   - Never write to signals read by the same reactive scope (`OwnedWrites`) and never read signals inside untracked callbacks where reactivity is expected (`Untracked`). Keep `app_view_test.go` passing with zero `Untracked()` and `OwnedWrites()`.
   - When binding `ui.TextInput` / `ui.TextArea` to `UIFontSize` / `EditorFontSize`, wrap only the font-size signal in `ui.Dynamic`—never read the text value signal inside the input's `ui.Dynamic`, or typing will recreate the input and lose focus.
2. **Memory & Thumbnail Caching (Anti-Thrashing)**:
   - `main.go` enforces `debug.SetGCPercent(35)` and `debug.SetMemoryLimit(96 << 20)`.
   - Thumbnails are downscaled to `thumbMaxSide = 300` via `ui.DecodeBitmapScaled`, capped by `maxThumbCache = 180` LRU, and decoded with `maxConcurrentDecode = 2`.
   - **Never** subscribe all image tiles to a single global version signal and call a cache-miss loader inside `ui.Image(func() ...)`. Each tile uses a dedicated per-URL signal (`state.ThumbSignal(url)`) and triggers loading once on mount (`state.EnsureThumbnail(url)`) or hover (`OnHover`).
3. **Typography & Theme Consistency**:
   - Every visible text control (including overlays, popovers, search palette, and buttons) must derive its font size from `state.UIFontSize.Get()`, `state.EditorFontSize.Get()`, or `state.NoteFontSize.Get()`.
   - Custom toggles (e.g., `renderThemeSwitch`) must use theme tokens (`colorText`, `colorCard`, `colorSubtleBg`, `colorBorder`) rather than unstyled bright-blue system controls.
4. **Config Persistence**:
   - Any new user-facing preference added to `AppState` must have a corresponding field in `internal/config/config.go` (`Config`, `Default()`, `NormalizeDefaults()`) and persist via `config.Save(cfg)` when changed.

## Release & Versioning Workflow

- `version.json` at the repo root is the single source of truth for releases (`version`, `releaseDate`, `notes`, `downloadUrl`).
- Pushing a `version.json` change to `main` triggers `.github/workflows/release.yml`, which checks whether tag `v<version>` exists, builds `macOS (arm64 / amd64 .app.zip)` and `Windows (amd64 .zip)` with `-ldflags "-X rememos/internal/version.Version=... -X rememos/internal/version.Repo=${{ github.repository }}"`, generates `checksums.txt`, and publishes a GitHub Release.
- In-app update checks fetch `version.json` from `main` (or a user-configured URL in Settings → 快捷键与桌面 → 版本与更新).

## Verification Commands

Always run tests and cross-platform builds before finishing or committing:

```bash
go test -mod=vendor -v -count=1 ./...
go build -mod=vendor -o /tmp/rememos_mac .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -o /tmp/rememos_win.exe .
```
