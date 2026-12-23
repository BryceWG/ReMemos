package ui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// handleEditorPaste intercepts paste events in note editors so users can paste
// local files (images, videos, documents copied in Finder/Explorer) or raw
// clipboard images (screenshots, copied browser/Preview images) directly as attachments.
// Returns true when the paste was handled as attachment upload(s), false to fall back to text paste.
func handleEditorPaste(state *AppState, pastedText string) bool {
	if state == nil {
		return false
	}
	ctx := ui.Current()
	if ctx == nil {
		state.mu.RLock()
		ctx = state.uiCtx
		state.mu.RUnlock()
	}
	if ctx == nil {
		return false
	}
	cb := ctx.Clipboard()
	formats := cb.Formats()
	if len(formats) == 0 {
		return false
	}

	// 1. Local files copied from Finder / File Explorer (images, videos, audio, PDFs, etc.).
	if slices.Contains(formats, transfer.FileList) || slices.Contains(formats, transfer.URIList) {
		data := cb.Data(transfer.FileList, transfer.URIList)
		if files, err := data.Files(); err == nil && len(files) > 0 {
			validFiles, skippedDirs := filterRegularFiles(files)
			if len(validFiles) > 0 {
				state.UploadAttachments(validFiles)
				return true
			}
			if skippedDirs > 0 {
				state.Toast("暂不支持直接粘贴文件夹，请选择具体文件")
				return true
			}
		}
	}

	// 2. Raw image bytes on clipboard (screenshots, Copy Image in browser/Preview/WeChat).
	if slices.Contains(formats, transfer.PNG) && shouldPasteClipboardImage(pastedText) {
		data := cb.Data(transfer.PNG)
		if pngBytes, err := data.Read(transfer.PNG); err == nil && len(pngBytes) > 0 {
			filename := fmt.Sprintf("paste-%s.png", time.Now().Format("20060102-150405"))
			state.UploadAttachmentBytes(filename, "image/png", pngBytes)
			return true
		}
	}

	return false
}

// shouldPasteClipboardImage distinguishes genuine image copies from rich-text apps
// (such as Excel, Word, or Pages) that place both plain text and a TIFF/PNG preview on the clipboard.
func shouldPasteClipboardImage(pastedText string) bool {
	t := strings.TrimSpace(pastedText)
	if t == "" {
		return true
	}
	// Browsers often place both image/png and the single image URL in text/plain on "Copy Image".
	if !strings.ContainsAny(t, " \t\r\n") {
		lower := strings.ToLower(t)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			return true
		}
	}
	return false
}

func filterRegularFiles(paths []string) (valid []string, skippedDirs int) {
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.IsDir() {
			skippedDirs++
			continue
		}
		valid = append(valid, p)
	}
	return valid, skippedDirs
}
