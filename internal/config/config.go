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

// AIProviderConfig stores endpoint credentials and default model for one OpenAI-compatible service.
type AIProviderConfig struct {
	Provider string `json:"provider,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
	APIKey   string `json:"apiKey,omitempty"`
	Model    string `json:"model,omitempty"`
}

// PolishPreset defines one reusable AI polish prompt template.
type PolishPreset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Prompt string `json:"prompt"`
}

// DefaultPolishPresets returns curated built-in AI polish presets.
func DefaultPolishPresets() []PolishPreset {
	return []PolishPreset{
		{
			ID:     "smooth",
			Name:   "流畅自然",
			Prompt: "润色文字使表达更通顺自然、逻辑衔接更流畅，消除语病与重复啰嗦，保持原本的观点、语气和语言不变。",
		},
		{
			ID:     "concise",
			Name:   "精炼简洁",
			Prompt: "精简冗余词句，提炼核心信息，让表达更干练清晰、直击重点，不丢失关键事实与细节。",
		},
		{
			ID:     "formal",
			Name:   "书面专业",
			Prompt: "将口语化或零散的表达转化为得体、清晰、有条理的书面专业风格，适合文档沉淀、工作汇报或对外分享。",
		},
		{
			ID:     "warm",
			Name:   "温柔叙事",
			Prompt: "保留真诚克制的个人随笔质感，让句式更有节奏与画面感，避免过度浮夸或辞藻堆砌。",
		},
		{
			ID:     "english",
			Name:   "地道英文",
			Prompt: "将内容润色或改写为自然地道的现代英文表达，兼顾准确度、简洁度与可读性。",
		},
	}
}

// AIConfig stores chat model, embedding model, image-embedding, and polish preset settings.
type AIConfig struct {
	Chat              AIProviderConfig `json:"chat,omitempty"`
	Embedding         AIProviderConfig `json:"embedding,omitempty"`
	EmbedReuseChatKey *bool            `json:"embedReuseChatKey,omitempty"`
	EmbedImages       bool             `json:"embedImages,omitempty"`
	PolishPresets     []PolishPreset   `json:"polishPresets,omitempty"`
}

// ShouldReuseChatKey reports whether Embedding reuses the Chat endpoint & API key (default true).
func (a AIConfig) ShouldReuseChatKey() bool {
	if a.EmbedReuseChatKey == nil {
		return true
	}
	return *a.EmbedReuseChatKey
}

// EffectiveEmbedBaseURL returns the embedding endpoint URL (falling back to Chat BaseURL when reuse is enabled).
func (a AIConfig) EffectiveEmbedBaseURL() string {
	if a.ShouldReuseChatKey() {
		return strings.TrimRight(strings.TrimSpace(a.Chat.BaseURL), "/")
	}
	return strings.TrimRight(strings.TrimSpace(a.Embedding.BaseURL), "/")
}

// EffectiveEmbedAPIKey returns the embedding API key (falling back to Chat APIKey when reuse is enabled).
func (a AIConfig) EffectiveEmbedAPIKey() string {
	if a.ShouldReuseChatKey() {
		return strings.TrimSpace(a.Chat.APIKey)
	}
	return strings.TrimSpace(a.Embedding.APIKey)
}

// ChatConfigured reports whether the chat model endpoint & model name are ready.
func (a AIConfig) ChatConfigured() bool {
	return strings.TrimSpace(a.Chat.BaseURL) != "" && strings.TrimSpace(a.Chat.Model) != ""
}

// EmbedConfigured reports whether the embedding endpoint & model name are ready.
func (a AIConfig) EmbedConfigured() bool {
	return a.EffectiveEmbedBaseURL() != "" && strings.TrimSpace(a.Embedding.Model) != ""
}

// EffectivePolishPresets returns configured polish presets or defaults if empty.
func (a AIConfig) EffectivePolishPresets() []PolishPreset {
	if len(a.PolishPresets) == 0 {
		return DefaultPolishPresets()
	}
	out := make([]PolishPreset, len(a.PolishPresets))
	copy(out, a.PolishPresets)
	return out
}

// WeatherConfig stores qc-meteo weather query settings for quick diary insertion.
type WeatherConfig struct {
	Location string `json:"location,omitempty"`
	APIKey   string `json:"apiKey,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
}

// EffectiveBaseURL returns the configured weather API base URL or the default qc-meteo endpoint.
func (w WeatherConfig) EffectiveBaseURL() string {
	if s := strings.TrimRight(strings.TrimSpace(w.BaseURL), "/"); s != "" {
		return s
	}
	return "https://meteo.weishenai.cn"
}

// Config persists local desktop client settings on disk.
type Config struct {
	ServerURL          string        `json:"serverUrl"`
	AccessToken        string        `json:"accessToken"`
	Theme              ThemeMode     `json:"theme"`
	GlobalShortcut     string        `json:"globalShortcut"`
	DefaultVis         string        `json:"defaultVisibility"`
	PageSize           int           `json:"pageSize"`
	UIFontSize         int           `json:"uiFontSize"`
	EditorFontSize     int           `json:"editorFontSize"`
	NoteFontSize       int           `json:"noteFontSize"`
	UIFontFamily       string        `json:"uiFontFamily,omitempty"`
	EditorFontFamily   string        `json:"editorFontFamily,omitempty"`
	NoteFontFamily     string        `json:"noteFontFamily,omitempty"`
	CodeFontFamily     string        `json:"codeFontFamily,omitempty"`
	PreserveLineBreaks *bool         `json:"preserveLineBreaks,omitempty"`
	TimelineCols       int           `json:"timelineCols,omitempty"`
	TimelineFullWidth  bool          `json:"timelineFullWidth,omitempty"`
	SortBy             string        `json:"sortBy,omitempty"`
	SortDesc           *bool         `json:"sortDesc,omitempty"`
	ComposerPreview    bool          `json:"composerPreview,omitempty"`
	SidebarCollapsed   bool          `json:"sidebarCollapsed,omitempty"`
	CollapseHeight     *int          `json:"collapseHeight,omitempty"`
	CompressUploads    bool          `json:"compressUploads,omitempty"`
	AutoCheckUpdate    *bool         `json:"autoCheckUpdate,omitempty"`
	UpdateCheckURL     string        `json:"updateCheckUrl,omitempty"`
	AI                 AIConfig      `json:"ai,omitempty"`
	Weather            WeatherConfig `json:"weather,omitempty"`
}

func boolPtr(v bool) *bool { return &v }
func intPtr(v int) *int    { return &v }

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
		CollapseHeight:     intPtr(360),
		AutoCheckUpdate:    boolPtr(true),
		AI: AIConfig{
			Chat:              AIProviderConfig{Provider: "openai", BaseURL: "https://api.openai.com/v1"},
			Embedding:         AIProviderConfig{Provider: "openai", BaseURL: "https://api.openai.com/v1"},
			EmbedReuseChatKey: boolPtr(true),
			PolishPresets:     DefaultPolishPresets(),
		},
	}
}

// EffectiveCollapseHeight returns the configured auto-collapse height in pixels (0 disables collapsing).
func (c Config) EffectiveCollapseHeight() int {
	if c.CollapseHeight == nil {
		return 360
	}
	return *c.CollapseHeight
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
	c.UIFontFamily = strings.TrimSpace(c.UIFontFamily)
	c.EditorFontFamily = strings.TrimSpace(c.EditorFontFamily)
	c.NoteFontFamily = strings.TrimSpace(c.NoteFontFamily)
	c.CodeFontFamily = strings.TrimSpace(c.CodeFontFamily)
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
	if c.CollapseHeight == nil {
		c.CollapseHeight = intPtr(360)
	} else if *c.CollapseHeight < 0 {
		c.CollapseHeight = intPtr(0)
	} else if *c.CollapseHeight > 0 && *c.CollapseHeight < 140 {
		c.CollapseHeight = intPtr(140)
	} else if *c.CollapseHeight > 1600 {
		c.CollapseHeight = intPtr(1600)
	}
	if c.AutoCheckUpdate == nil {
		c.AutoCheckUpdate = boolPtr(true)
	}
	c.UpdateCheckURL = strings.TrimSpace(c.UpdateCheckURL)
	c.AI.Chat.BaseURL = strings.TrimRight(strings.TrimSpace(c.AI.Chat.BaseURL), "/")
	c.AI.Chat.APIKey = strings.TrimSpace(c.AI.Chat.APIKey)
	c.AI.Chat.Model = strings.TrimSpace(c.AI.Chat.Model)
	c.AI.Embedding.BaseURL = strings.TrimRight(strings.TrimSpace(c.AI.Embedding.BaseURL), "/")
	c.AI.Embedding.APIKey = strings.TrimSpace(c.AI.Embedding.APIKey)
	c.AI.Embedding.Model = strings.TrimSpace(c.AI.Embedding.Model)
	if c.AI.EmbedReuseChatKey == nil {
		c.AI.EmbedReuseChatKey = boolPtr(true)
	}
	var cleanPresets []PolishPreset
	seenID := make(map[string]bool)
	for i, p := range c.AI.PolishPresets {
		name := strings.TrimSpace(p.Name)
		prompt := strings.TrimSpace(p.Prompt)
		if name == "" || prompt == "" {
			continue
		}
		id := strings.TrimSpace(p.ID)
		if id == "" || seenID[id] {
			id = fmt.Sprintf("preset-%d", i+1)
		}
		seenID[id] = true
		cleanPresets = append(cleanPresets, PolishPreset{ID: id, Name: name, Prompt: prompt})
	}
	if len(cleanPresets) == 0 {
		cleanPresets = DefaultPolishPresets()
	}
	c.AI.PolishPresets = cleanPresets
	c.Weather.Location = strings.TrimSpace(c.Weather.Location)
	c.Weather.APIKey = strings.TrimSpace(c.Weather.APIKey)
	c.Weather.BaseURL = strings.TrimRight(strings.TrimSpace(c.Weather.BaseURL), "/")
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
