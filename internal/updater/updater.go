package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ReleaseInfo mirrors the repository root version.json schema.
type ReleaseInfo struct {
	Version     string `json:"version"`
	ReleaseDate string `json:"releaseDate,omitempty"`
	Notes       string `json:"notes,omitempty"`
	DownloadURL string `json:"downloadUrl,omitempty"`
}

// CheckResult summarizes the outcome of an update check against version.json.
type CheckResult struct {
	CurrentVersion string
	Latest         ReleaseInfo
	HasUpdate      bool
}

// Check fetches version.json from rawURL and compares its semantic version against currentVersion.
func Check(ctx context.Context, rawURL, currentVersion string) (*CheckResult, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("未配置更新检测地址")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建更新请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "ReMemos/"+strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"))

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接更新服务器: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新检测返回状态码 %d", resp.StatusCode)
	}

	var info ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("解析版本信息失败: %w", err)
	}
	info.Version = strings.TrimSpace(info.Version)
	if info.Version == "" {
		return nil, fmt.Errorf("远端 version.json 缺少 version 字段")
	}

	return &CheckResult{
		CurrentVersion: normalizeVer(currentVersion),
		Latest:         info,
		HasUpdate:      CompareVersions(info.Version, currentVersion) > 0,
	}, nil
}

func normalizeVer(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	return v
}

// CompareVersions compares two SemVer strings (e.g. "0.2.0" vs "v0.1.9").
// Returns 1 if a > b, -1 if a < b, and 0 if equal.
func CompareVersions(a, b string) int {
	pa := parseParts(a)
	pb := parseParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}

func parseParts(v string) []int {
	v = normalizeVer(v)
	if v == "" {
		return []int{0}
	}
	segs := strings.Split(v, ".")
	out := make([]int, len(segs))
	for i, seg := range segs {
		n, _ := strconv.Atoi(strings.TrimSpace(seg))
		out[i] = n
	}
	return out
}
