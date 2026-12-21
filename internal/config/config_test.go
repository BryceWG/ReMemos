package config

import "testing"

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
