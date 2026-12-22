package memos

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, v any) *http.Response {
	var body []byte
	if v != nil {
		body, _ = json.Marshal(v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func TestListAndCreateMemo(t *testing.T) {
	var gotAuth, gotFilter string
	client := NewClient("https://memos.example.com", "memos_pat_test")
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotAuth = r.Header.Get("Authorization")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/api/memos":
				gotFilter = r.URL.Query().Get("filter")
				return jsonResponse(http.StatusOK, ListMemosResponse{
					Memos: []Memo{
						{Name: "memos/1", Content: "Hello #go #memos", Visibility: VisibilityPrivate, Pinned: true},
					},
				}), nil
			case r.Method == http.MethodGet && r.URL.Path == "/api/users/1:getStats":
				return jsonResponse(http.StatusOK, UserStats{
					TagCount:       map[string]int{"个人/文章": 2, "个人/随笔": 1, "dev/go/ui": 3},
					TotalMemoCount: 6,
				}), nil
			case r.Method == http.MethodPost && r.URL.Path == "/api/memos":
				var req CreateMemoRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode create req: %v", err)
				}
				return jsonResponse(http.StatusOK, Memo{
					Name:       "memos/2",
					Content:    req.Content,
					Visibility: req.Visibility,
				}), nil
			case r.Method == http.MethodPatch && r.URL.Path == "/api/memos/2":
				if r.URL.Query().Get("updateMask") != "pinned" {
					t.Fatalf("unexpected updateMask: %s", r.URL.Query().Get("updateMask"))
				}
				return jsonResponse(http.StatusOK, Memo{Name: "memos/2", Pinned: true}), nil
			case r.Method == http.MethodDelete && r.URL.Path == "/api/memos/2":
				return jsonResponse(http.StatusOK, nil), nil
			default:
				return jsonResponse(http.StatusNotFound, nil), nil
			}
		}),
	}

	res, err := client.ListMemos(context.Background(), ListMemosOptions{PageSize: 20, Tag: "go", HasIncompleteTasks: true})
	if err != nil {
		t.Fatalf("ListMemos failed: %v", err)
	}
	if gotAuth != "Bearer memos_pat_test" {
		t.Fatalf("expected bearer token, got %q", gotAuth)
	}
	if !strings.Contains(gotFilter, "parent == null") || !strings.Contains(gotFilter, `tag in ["go"]`) || !strings.Contains(gotFilter, "has_incomplete_tasks == true") {
		t.Fatalf("unexpected filter: %q", gotFilter)
	}
	if len(res.Memos) != 1 || res.Memos[0].ID() != "1" {
		t.Fatalf("unexpected memos: %+v", res.Memos)
	}

	stats, err := client.GetUserStats(context.Background(), "users/1")
	if err != nil {
		t.Fatalf("GetUserStats failed: %v", err)
	}
	if stats.TotalMemoCount != 6 || stats.TagCount["dev/go/ui"] != 3 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	created, err := client.CreateMemo(context.Background(), CreateMemoRequest{
		Content:    "New note",
		Visibility: VisibilityPublic,
	})
	if err != nil || created.ID() != "2" {
		t.Fatalf("CreateMemo failed: %v, %+v", err, created)
	}

	pinned := true
	updated, err := client.UpdateMemo(context.Background(), created.Name, UpdateMemoRequest{Pinned: &pinned})
	if err != nil || !updated.Pinned {
		t.Fatalf("UpdateMemo failed: %v, %+v", err, updated)
	}

	if err := client.DeleteMemo(context.Background(), created.Name); err != nil {
		t.Fatalf("DeleteMemo failed: %v", err)
	}
}

func TestBuildTagTreeHierarchy(t *testing.T) {
	tree := BuildTagTree(map[string]int{
		"个人":        1,
		"个人/文章":     2,
		"个人/文章/技术":  3,
		"dev/go/ui": 4,
		"dev/rust":  1,
	})
	if len(tree) != 2 {
		t.Fatalf("expected 2 root tags, got %d", len(tree))
	}
	// Sorted by TotalCount desc: dev (4+1=5), 个人 (direct=1)
	if tree[0].Segment != "dev" || tree[0].TotalCount() != 5 || len(tree[0].Children) != 2 {
		t.Fatalf("unexpected first root: %+v (total=%d)", tree[0], tree[0].TotalCount())
	}
	if tree[1].Segment != "个人" || tree[1].TotalCount() != 1 {
		t.Fatalf("unexpected second root: %+v (total=%d)", tree[1], tree[1].TotalCount())
	}
	if len(tree[1].Children) != 1 || tree[1].Children[0].FullPath != "个人/文章" {
		t.Fatalf("unexpected child under 个人: %+v", tree[1].Children)
	}
	grand := tree[1].Children[0].Children
	if len(grand) != 1 || grand[0].FullPath != "个人/文章/技术" || grand[0].Count != 3 {
		t.Fatalf("unexpected grandchild under 个人/文章: %+v", grand)
	}
}

func makeTestURL(scheme, host, path string) string {
	return (&url.URL{Scheme: scheme, Host: host, Path: path}).String()
}

func TestListMemosHasAttachmentsFilterGrouping(t *testing.T) {
	var gotFilter string
	client := NewClient(makeTestURL("https", "memos.local", ""), "memos_pat_test")
	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotFilter = r.URL.Query().Get("filter")
			return jsonResponse(http.StatusOK, ListMemosResponse{}), nil
		}),
	}

	_, err := client.ListMemos(context.Background(), ListMemosOptions{
		Tag:            "work",
		HasAttachments: true,
		Date:           "2026-12-22",
	})
	if err != nil {
		t.Fatalf("ListMemos failed: %v", err)
	}

	wantSub := `parent == null && tag in ["work"] && (has_link == true || size(attachments) > 0) && display_time >= `
	if !strings.HasPrefix(gotFilter, wantSub) {
		t.Fatalf("expected parenthesized attachment filter, got: %q", gotFilter)
	}
}

func TestDownloadBytesAuthOriginGuard(t *testing.T) {
	cases := []struct {
		name         string
		baseScheme   string
		baseHost     string
		basePath     string
		targetScheme string
		targetHost   string
		targetPath   string
		wantAuth     bool
	}{
		{
			name:         "same origin attachment",
			baseScheme:   "https",
			baseHost:     "memos.local",
			targetScheme: "https",
			targetHost:   "memos.local",
			targetPath:   "/file/attachments/1/a.png",
			wantAuth:     true,
		},
		{
			name:         "same origin explicit default port",
			baseScheme:   "https",
			baseHost:     "memos.local:443",
			targetScheme: "https",
			targetHost:   "memos.local",
			targetPath:   "/file/attachments/1/a.png",
			wantAuth:     true,
		},
		{
			name:         "external third-party host",
			baseScheme:   "https",
			baseHost:     "memos.local",
			targetScheme: "https",
			targetHost:   "cdn.other.local",
			targetPath:   "/bucket/a.png",
			wantAuth:     false,
		},
		{
			name:         "subdomain must not receive token",
			baseScheme:   "https",
			baseHost:     "memos.local",
			targetScheme: "https",
			targetHost:   "r2.memos.local",
			targetPath:   "/a.png",
			wantAuth:     false,
		},
		{
			name:         "scheme downgrade must not receive token",
			baseScheme:   "https",
			baseHost:     "memos.local",
			targetScheme: "http",
			targetHost:   "memos.local",
			targetPath:   "/file/attachments/1/a.png",
			wantAuth:     false,
		},
		{
			name:         "different port must not receive token",
			baseScheme:   "https",
			baseHost:     "memos.local",
			targetScheme: "https",
			targetHost:   "memos.local:8443",
			targetPath:   "/file/attachments/1/a.png",
			wantAuth:     false,
		},
		{
			name:         "subpath match",
			baseScheme:   "https",
			baseHost:     "host.local",
			basePath:     "/memos",
			targetScheme: "https",
			targetHost:   "host.local",
			targetPath:   "/memos/file/attachments/1/a.png",
			wantAuth:     true,
		},
		{
			name:         "subpath mismatch",
			baseScheme:   "https",
			baseHost:     "host.local",
			basePath:     "/memos",
			targetScheme: "https",
			targetHost:   "host.local",
			targetPath:   "/memos-other/a.png",
			wantAuth:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuth string
			baseURL := makeTestURL(tc.baseScheme, tc.baseHost, tc.basePath)
			targetURL := makeTestURL(tc.targetScheme, tc.targetHost, tc.targetPath)
			client := NewClient(baseURL, "secret_pat")
			client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				gotAuth = r.Header.Get("Authorization")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{},
					Body:       io.NopCloser(strings.NewReader("ok")),
				}, nil
			})

			data, err := client.DownloadBytes(context.Background(), targetURL)
			if err != nil {
				t.Fatalf("DownloadBytes failed: %v", err)
			}
			if string(data) != "ok" {
				t.Fatalf("unexpected body: %q", string(data))
			}
			if tc.wantAuth && gotAuth != "Bearer secret_pat" {
				t.Fatalf("expected Authorization header, got %q", gotAuth)
			}
			if !tc.wantAuth && gotAuth != "" {
				t.Fatalf("expected no Authorization header for %s, got %q", targetURL, gotAuth)
			}
		})
	}
}

func TestDownloadBytesStripsAuthOnCrossOriginRedirect(t *testing.T) {
	var firstAuth, redirectAuth string
	client := NewClient(makeTestURL("https", "memos.local", ""), "secret_pat")
	client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "memos.local":
			firstAuth = r.Header.Get("Authorization")
			return &http.Response{
				StatusCode: http.StatusFound,
				Header: http.Header{
					"Location": []string{makeTestURL("https", "r2.memos.local", "/signed/a.png")},
				},
				Body: io.NopCloser(strings.NewReader("")),
			}, nil
		case "r2.memos.local":
			redirectAuth = r.Header.Get("Authorization")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader("img-bytes")),
			}, nil
		default:
			t.Fatalf("unexpected host: %s", r.URL.Host)
			return nil, nil
		}
	})

	data, err := client.DownloadBytes(context.Background(), makeTestURL("https", "memos.local", "/file/attachments/1/a.png"))
	if err != nil {
		t.Fatalf("DownloadBytes failed: %v", err)
	}
	if string(data) != "img-bytes" {
		t.Fatalf("unexpected body: %q", string(data))
	}
	if firstAuth != "Bearer secret_pat" {
		t.Fatalf("expected auth on initial same-origin request, got %q", firstAuth)
	}
	if redirectAuth != "" {
		t.Fatalf("expected auth to be stripped on cross-origin redirect, got %q", redirectAuth)
	}
}
