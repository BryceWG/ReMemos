package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ThemeMode controls light, dark, or system-following appearance.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// Config persists local desktop client settings on disk.
type Config struct {
	ServerURL          string    `json:"serverUrl"`
	AccessToken        string    `json:"accessToken"`
	Theme              ThemeMode `json:"theme"`
	GlobalShortcut     string    `json:"globalShortcut"`
	DefaultVis         string    `json:"defaultVisibility"`
	PageSize           int       `json:"pageSize"`
	UIFontSize         int       `json:"uiFontSize"`
	EditorFontSize     int       `json:"editorFontSize"`
	NoteFontSize       int       `json:"noteFontSize"`
	PreserveLineBreaks *bool     `json:"preserveLineBreaks,omitempty"`
	TimelineCols       int       `json:"timelineCols,omitempty"`
	TimelineFullWidth  bool      `json:"timelineFullWidth,omitempty"`
	SortBy             string    `json:"sortBy,omitempty"`
	SortDesc           *bool     `json:"sortDesc,omitempty"`
	ComposerPreview    bool      `json:"composerPreview,omitempty"`
	AutoCheckUpdate    *bool     `json:"autoCheckUpdate,omitempty"`
	UpdateCheckURL     string    `json:"updateCheckUrl,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

// Default returns sensible initial settings for a new installation.
func Default() Config {
	return Config{
		Theme:              ThemeSystem,
		GlobalShortcut:     "CmdOrCtrl+Shift+M",
		DefaultVis:         "PRIVATE",
		PageSize:           30,
		UIFontSize:         13,
		EditorFontSize:     14,
		NoteFontSize:       14,
		PreserveLineBreaks: boolPtr(true),
		TimelineCols:       1,
		TimelineFullWidth:  false,
		SortBy:             "create_time",
		SortDesc:           boolPtr(true),
		ComposerPreview:    false,
		AutoCheckUpdate:    boolPtr(true),
	}
}

// ShouldPreserveLineBreaks returns whether soft breaks render as line breaks (default true).
func (c Config) ShouldPreserveLineBreaks() bool {
	if c.PreserveLineBreaks == nil {
		return true
	}
	return *c.PreserveLineBreaks
}

// ShouldSortDesc returns whether memos sort newest-first (default true).
func (c Config) ShouldSortDesc() bool {
	if c.SortDesc == nil {
		return true
	}
	return *c.SortDesc
}

// ShouldAutoCheckUpdate returns whether startup auto-update check is enabled (default true).
func (c Config) ShouldAutoCheckUpdate() bool {
	if c.AutoCheckUpdate == nil {
		return true
	}
	return *c.AutoCheckUpdate
}

func clampInt(v, minV, maxV, def int) int {
	if v == 0 {
		return def
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// NormalizeDefaults fills missing or out-of-range fields with safe defaults.
func (c *Config) NormalizeDefaults() {
	if c.Theme == "" {
		c.Theme = ThemeSystem
	}
	if strings.TrimSpace(c.GlobalShortcut) == "" {
		c.GlobalShortcut = "CmdOrCtrl+Shift+M"
	}
	if c.DefaultVis == "" {
		c.DefaultVis = "PRIVATE"
	}
	if c.PageSize <= 0 {
		c.PageSize = 30
	}
	c.UIFontSize = clampInt(c.UIFontSize, 11, 18, 13)
	c.EditorFontSize = clampInt(c.EditorFontSize, 12, 22, 14)
	c.NoteFontSize = clampInt(c.NoteFontSize, 12, 22, 14)
	if c.PreserveLineBreaks == nil {
		c.PreserveLineBreaks = boolPtr(true)
	}
	c.TimelineCols = clampInt(c.TimelineCols, 1, 3, 1)
	if c.SortBy != "create_time" && c.SortBy != "update_time" {
		c.SortBy = "create_time"
	}
	if c.SortDesc == nil {
		c.SortDesc = boolPtr(true)
	}
	if c.AutoCheckUpdate == nil {
		c.AutoCheckUpdate = boolPtr(true)
	}
	c.UpdateCheckURL = strings.TrimSpace(c.UpdateCheckURL)
}

// NormalizeServerURL validates and normalizes a Memos server base URL.
func NormalizeServerURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("服务器地址格式无效: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("服务器地址仅支持 http:// 或 https://")
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("服务器地址缺少域名或 IP，例如 https://memos.example.com")
	}
	u.Scheme = scheme
	p := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/api/v2", "/api/v1", "/api"} {
		if strings.HasSuffix(strings.ToLower(p), suffix) {
			p = strings.TrimRight(p[:len(p)-len(suffix)], "/")
		}
	}
	u.Path = p
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// Path returns the OS-standard config file path for ReMemos.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rememos", "config.json"), nil
}

// Load reads config.json, returning Default() when the file does not exist yet.
func Load() (Config, error) {
	cfg := Default()
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	if norm, err := NormalizeServerURL(cfg.ServerURL); err == nil {
		cfg.ServerURL = norm
	} else {
		cfg.ServerURL = ""
	}
	cfg.AccessToken = strings.TrimSpace(cfg.AccessToken)
	cfg.NormalizeDefaults()
	return cfg, nil
}

// Save writes config.json atomically with 0600 permissions so the token stays private.
func Save(cfg Config) error {
	if norm, err := NormalizeServerURL(cfg.ServerURL); err != nil {
		return err
	} else {
		cfg.ServerURL = norm
	}
	cfg.AccessToken = strings.TrimSpace(cfg.AccessToken)
	cfg.NormalizeDefaults()
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Configured reports whether both a valid server URL and PAT token are present.
func (c Config) Configured() bool {
	norm, err := NormalizeServerURL(c.ServerURL)
	return err == nil && norm != "" && strings.TrimSpace(c.AccessToken) != ""
}
