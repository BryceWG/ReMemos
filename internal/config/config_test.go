package config

import (
	"encoding/json"
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	const host = "memos.example.com"
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"https://", "", true},
		{"http://", "", true},
		{host, "https://" + host, false},
		{"https://" + host + "/", "https://" + host, false},
		{"https://" + host + "/api/", "https://" + host, false},
		{"https://" + host + "/api/v1", "https://" + host, false},
		{"https://" + host + "/sub/api/", "https://" + host + "/sub", false},
	}
	for _, tc := range cases {
		got, err := NormalizeServerURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeServerURL(%q) expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeServerURL(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeServerURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEmbedReuseChatKeyPersistsFalse(t *testing.T) {
	orig := Default()
	orig.AI.Chat.BaseURL = "https://chat.example.com/v1"
	orig.AI.Chat.APIKey = "chat-key"
	orig.AI.Embedding.BaseURL = "https://embed.example.com/v1"
	orig.AI.Embedding.APIKey = "embed-key"
	orig.AI.EmbedReuseChatKey = boolPtr(false)

	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	reloaded := Default()
	if err := json.Unmarshal(data, &reloaded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	reloaded.NormalizeDefaults()

	if reloaded.AI.ShouldReuseChatKey() {
		t.Fatalf("expected EmbedReuseChatKey to remain false after reload, got true")
	}
	if got := reloaded.AI.EffectiveEmbedBaseURL(); got != "https://embed.example.com/v1" {
		t.Fatalf("EffectiveEmbedBaseURL = %q, want dedicated embedding URL", got)
	}
	if got := reloaded.AI.EffectiveEmbedAPIKey(); got != "embed-key" {
		t.Fatalf("EffectiveEmbedAPIKey = %q, want dedicated embedding key", got)
	}
}

func TestFontFamiliesAndPolishPresetsPersistence(t *testing.T) {
	orig := Default()
	orig.UIFontFamily = "Inter"
	orig.EditorFontFamily = "LXGW WenKai"
	orig.NoteFontFamily = "Noto Serif SC"
	orig.CodeFontFamily = "JetBrains Mono"
	orig.AI.PolishPresets = []PolishPreset{
		{ID: "custom_1", Name: "学术精简", Prompt: "改为客观学术风格"},
	}

	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	reloaded := Default()
	if err := json.Unmarshal(data, &reloaded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	reloaded.NormalizeDefaults()

	if reloaded.UIFontFamily != "Inter" || reloaded.EditorFontFamily != "LXGW WenKai" ||
		reloaded.NoteFontFamily != "Noto Serif SC" || reloaded.CodeFontFamily != "JetBrains Mono" {
		t.Fatalf("font families not preserved: %+v", reloaded)
	}
	if len(reloaded.AI.PolishPresets) != 1 || reloaded.AI.PolishPresets[0].Name != "学术精简" {
		t.Fatalf("custom polish presets not preserved: %+v", reloaded.AI.PolishPresets)
	}

	// Empty presets should normalize back to built-in defaults.
	emptyCfg := Config{}
	emptyCfg.NormalizeDefaults()
	if len(emptyCfg.AI.EffectivePolishPresets()) < 3 {
		t.Fatalf("expected default polish presets after NormalizeDefaults, got %d", len(emptyCfg.AI.EffectivePolishPresets()))
	}
}
