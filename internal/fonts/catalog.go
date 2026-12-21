package fonts

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Role identifies which functional area of ReMemos uses a font family.
type Role string

const (
	RoleUI     Role = "ui"
	RoleEditor Role = "editor"
	RoleNote   Role = "note"
	RoleCode   Role = "code"
)

// FontSpec describes one curated open-source font available for one-click download & registration.
type FontSpec struct {
	ID          string
	Name        string // Display name in Settings
	Family      string // Registered font family name passed to ui.RegisterFont & style.Font
	Category    string // e.g., "中文楷体", "中文无衬线", "中文衬线", "西文无衬线", "代码等宽"
	License     string
	Description string
	Sample      string
	Roles       []Role
	Monospaced  bool
	FileName    string
	DownloadURL string
}

// Catalog lists curated, high-craft open-source fonts inspired by Incipit's per-role font setup.
var Catalog = []FontSpec{
	{
		ID:          "lxgw-wenkai",
		Name:        "霞鹜文楷 (LXGW WenKai)",
		Family:      "LXGW WenKai",
		Category:    "中文楷体",
		License:     "OFL-1.1",
		Description: "温润雅致的开源中文楷体，长文阅读与随笔记录极具纸感。",
		Sample:      "清风徐来，水波不兴 · Aa 123",
		Roles:       []Role{RoleNote, RoleEditor},
		FileName:    "LXGWWenKai-Regular.ttf",
		DownloadURL: "https://raw.githubusercontent.com/lxgw/LxgwWenKai/main/fonts/TTF/LXGWWenKai-Regular.ttf",
	},
	{
		ID:          "noto-sans-sc",
		Name:        "思源黑体 (Noto Sans SC)",
		Family:      "Noto Sans SC",
		Category:    "中文无衬线",
		License:     "OFL-1.1",
		Description: "Google 与 Adobe 联合打造的现代无衬线中文，界面与正文皆清晰耐看。",
		Sample:      "清晰克制的现代界面排版 · Aa 123",
		Roles:       []Role{RoleUI, RoleNote, RoleEditor},
		FileName:    "NotoSansSC-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/notosanssc/NotoSansSC%5Bwght%5D.ttf",
	},
	{
		ID:          "noto-serif-sc",
		Name:        "思源宋体 (Noto Serif SC)",
		Family:      "Noto Serif SC",
		Category:    "中文衬线",
		License:     "OFL-1.1",
		Description: "经典出版级开源宋体，适合深度阅读、书摘卡片与长篇笔记。",
		Sample:      "纸墨书香，静心阅读 · Aa 123",
		Roles:       []Role{RoleNote, RoleEditor},
		FileName:    "NotoSerifSC-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/notoserifsc/NotoSerifSC%5Bwght%5D.ttf",
	},
	{
		ID:          "inter",
		Name:        "Inter",
		Family:      "Inter",
		Category:    "西文无衬线",
		License:     "OFL-1.1",
		Description: "专为屏幕界面与高密度信息设计的现代无衬线字体，数字与英文极佳。",
		Sample:      "Clean modern interface · 0123456789",
		Roles:       []Role{RoleUI, RoleEditor},
		FileName:    "Inter-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf",
	},
	{
		ID:          "open-sans",
		Name:        "Open Sans",
		Family:      "Open Sans",
		Category:    "西文无衬线",
		License:     "OFL-1.1",
		Description: "温和友好的人文主义无衬线字体，适合中英混排界面与笔记。",
		Sample:      "Structured thoughts & notes · 2026",
		Roles:       []Role{RoleUI, RoleEditor, RoleNote},
		FileName:    "OpenSans-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/opensans/OpenSans%5Bwdth%2Cwght%5D.ttf",
	},
	{
		ID:          "jetbrains-mono",
		Name:        "JetBrains Mono",
		Family:      "JetBrains Mono",
		Category:    "代码等宽",
		License:     "OFL-1.1",
		Description: "开发者首选开源等宽字体，增高 x 字高并清晰区分 0/O 与 1/l/I。",
		Sample:      `func main() { fmt.Println("Hello") }`,
		Roles:       []Role{RoleCode, RoleEditor},
		Monospaced:  true,
		FileName:    "JetBrainsMono-Regular.ttf",
		DownloadURL: "https://raw.githubusercontent.com/JetBrains/JetBrainsMono/master/fonts/ttf/JetBrainsMono-Regular.ttf",
	},
	{
		ID:          "fira-code",
		Name:        "Fira Code",
		Family:      "Fira Code",
		Category:    "代码等宽",
		License:     "OFL-1.1",
		Description: "经典的等宽编程字体，代码与 Markdown 符号排版整齐舒适。",
		Sample:      `const memos = items.filter(x => x != null)`,
		Roles:       []Role{RoleCode, RoleEditor},
		Monospaced:  true,
		FileName:    "FiraCode-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/firacode/FiraCode%5Bwght%5D.ttf",
	},
	{
		ID:          "source-code-pro",
		Name:        "Source Code Pro",
		Family:      "Source Code Pro",
		Category:    "代码等宽",
		License:     "OFL-1.1",
		Description: "Adobe 出品的开源等宽字体，笔画沉稳克制，适合长代码块阅读。",
		Sample:      `SELECT id, content FROM memos LIMIT 20;`,
		Roles:       []Role{RoleCode, RoleEditor},
		Monospaced:  true,
		FileName:    "SourceCodePro-VF.ttf",
		DownloadURL: "https://raw.githubusercontent.com/google/fonts/main/ofl/sourcecodepro/SourceCodePro%5Bwght%5D.ttf",
	},
}

// ByID returns the FontSpec matching id.
func ByID(id string) (FontSpec, bool) {
	for _, f := range Catalog {
		if f.ID == id {
			return f, true
		}
	}
	return FontSpec{}, false
}

// Dir returns the OS-standard directory storing downloaded and imported fonts for ReMemos.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "rememos", "fonts"), nil
}

// IsValidFontData checks whether raw bytes start with a valid TrueType, OpenType, or TTC header.
func IsValidFontData(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	hdr := data[:4]
	return bytes.Equal(hdr, []byte{0x00, 0x01, 0x00, 0x00}) ||
		bytes.Equal(hdr, []byte("OTTO")) ||
		bytes.Equal(hdr, []byte("true")) ||
		bytes.Equal(hdr, []byte("ttcf"))
}

// InstalledPath reports whether a curated font is already downloaded in Dir().
func InstalledPath(spec FontSpec) (string, bool) {
	dir, err := Dir()
	if err != nil {
		return "", false
	}
	return InstalledPathInDir(dir, spec)
}

// InstalledPathInDir checks whether spec exists as a non-empty file inside dir.
func InstalledPathInDir(dir string, spec FontSpec) (string, bool) {
	p := filepath.Join(dir, spec.FileName)
	st, err := os.Stat(p)
	if err != nil || st.IsDir() || st.Size() < 1024 {
		return "", false
	}
	return p, true
}

// LoadInstalled scans Dir() and registers all downloaded curated and user-imported fonts.
func LoadInstalled(register func(data []byte, family string) error) (int, error) {
	dir, err := Dir()
	if err != nil {
		return 0, err
	}
	return LoadInstalledFromDir(dir, register)
}

// LoadInstalledFromDir scans dir and registers every valid .ttf/.otf/.ttc font file.
func LoadInstalledFromDir(dir string, register func(data []byte, family string) error) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	byFile := make(map[string]FontSpec, len(Catalog))
	for _, spec := range Catalog {
		byFile[strings.ToLower(spec.FileName)] = spec
	}
	loaded := 0
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !IsValidFontData(data) {
			continue
		}
		family := ""
		if spec, ok := byFile[strings.ToLower(name)]; ok {
			family = spec.Family
		}
		if err := register(data, family); err == nil {
			loaded++
		}
	}
	return loaded, nil
}

// Download fetches a curated open-source font into Dir() and returns its bytes and saved path.
func Download(ctx context.Context, spec FontSpec, client *http.Client) ([]byte, string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, "", err
	}
	return DownloadToDir(ctx, dir, spec, client)
}

// DownloadToDir downloads spec into dir atomically and validates the font header before saving.
func DownloadToDir(ctx context.Context, dir string, spec FontSpec, client *http.Client) ([]byte, string, error) {
	if strings.TrimSpace(spec.DownloadURL) == "" {
		return nil, "", fmt.Errorf("该字体未配置下载地址")
	}
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.DownloadURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("创建字体下载请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "ReMemos-Desktop")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载字体失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("字体源返回 HTTP %d", resp.StatusCode)
	}
	// Cap at 40 MB for safety (CJK variable fonts can be ~15-25 MB)
	data, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20))
	if err != nil {
		return nil, "", fmt.Errorf("读取字体数据失败: %w", err)
	}
	if !IsValidFontData(data) {
		return nil, "", fmt.Errorf("下载的文件不是有效的 TTF/OTF 字体")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	dest := filepath.Join(dir, spec.FileName)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return nil, "", err
	}
	return data, dest, nil
}

// ImportLocalFile copies a local .ttf/.otf/.ttc file into Dir() and returns its stem name and bytes.
func ImportLocalFile(srcPath string) (string, []byte, error) {
	dir, err := Dir()
	if err != nil {
		return "", nil, err
	}
	return ImportLocalFileToDir(dir, srcPath)
}

// ImportLocalFileToDir validates and copies srcPath into dir.
func ImportLocalFileToDir(dir, srcPath string) (string, []byte, error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
		return "", nil, fmt.Errorf("仅支持导入 .ttf、.otf 或 .ttc 字体文件")
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", nil, fmt.Errorf("读取本地字体失败: %w", err)
	}
	if !IsValidFontData(data) {
		return "", nil, fmt.Errorf("文件内容不是有效的 TrueType/OpenType 字体")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	base := filepath.Base(srcPath)
	dest := filepath.Join(dir, base)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return "", nil, err
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return stem, data, nil
}

// DeleteInstalled removes a downloaded curated font from Dir().
func DeleteInstalled(spec FontSpec) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	p := filepath.Join(dir, spec.FileName)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
