package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestEmbedOmitsDimensionsAndHandlesAnyDim(t *testing.T) {
	var rawReq map[string]any
	c := NewClient("https://example.invalid/v1", "test-key")
	c.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/embeddings" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if err := json.NewDecoder(r.Body).Decode(&rawReq); err != nil {
				t.Fatalf("decode req: %v", err)
			}
			return jsonResponse(http.StatusOK, `{"data":[{"index":0,"embedding":[0.1,0.2,0.3,0.4,0.5]}]}`), nil
		}),
	}

	vecs, err := c.Embed(context.Background(), "text-embedding-3-small", []string{"hello world"})
	if err != nil {
		t.Fatalf("Embed failed: %v", err)
	}
	if _, hasDim := rawReq["dimensions"]; hasDim {
		t.Fatalf("Embed must NOT send dimensions parameter, got %+v", rawReq)
	}
	if len(vecs) != 1 || len(vecs[0]) != 5 {
		t.Fatalf("expected 1x5 vector, got %+v", vecs)
	}
}

func TestListModelsAndSuggestTagsAndFormat(t *testing.T) {
	c := NewClient("https://example.invalid/v1", "test-key")
	c.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/models":
				return jsonResponse(http.StatusOK, `{"data":[{"id":"gpt-4o-mini"},{"id":"text-embedding-3-small"}]}`), nil
			case "/v1/chat/completions":
				var req struct {
					Messages []struct {
						Role    string `json:"role"`
						Content string `json:"content"`
					} `json:"messages"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if len(req.Messages) > 1 && req.Messages[1].Content == "raw text" {
					return jsonResponse(http.StatusOK, `{"choices":[{"message":{"content":"## 标题\n\n- raw text"}}]}`), nil
				}
				return jsonResponse(http.StatusOK, `{"choices":[{"message":{"content":"[\"技术/Go\", \"新标签\"]"}}]}`), nil
			default:
				return jsonResponse(http.StatusNotFound, `{}`), nil
			}
		}),
	}

	models, err := c.ListModels(context.Background())
	if err != nil || len(models) != 2 {
		t.Fatalf("ListModels: err=%v models=%v", err, models)
	}

	tags, err := c.SuggestTags(context.Background(), "gpt-4o-mini", "写了一段 Go 代码", []string{"技术/Go", "随笔"})
	if err != nil || len(tags) != 2 {
		t.Fatalf("SuggestTags: err=%v tags=%+v", err, tags)
	}
	if !tags[0].Existing || tags[0].Tag != "技术/Go" || tags[1].Existing || tags[1].Tag != "新标签" {
		t.Fatalf("unexpected tag suggestions: %+v", tags)
	}

	formatted, err := c.OptimizeFormat(context.Background(), "gpt-4o-mini", "raw text")
	if err != nil || formatted != "## 标题\n\n- raw text" {
		t.Fatalf("OptimizeFormat: err=%v out=%q", err, formatted)
	}
}

func TestPolishText(t *testing.T) {
	var capturedSystem, capturedUser string
	c := NewClient("https://example.invalid/v1", "test-key")
	c.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/chat/completions" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			var req struct {
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode req: %v", err)
			}
			if len(req.Messages) >= 2 {
				capturedSystem = req.Messages[0].Content
				capturedUser = req.Messages[1].Content
			}
			return jsonResponse(http.StatusOK, "{\"choices\":[{\"message\":{\"content\":\"```markdown\\n润色后的段落 #灵感\\n```\"}}]}"), nil
		}),
	}

	out, err := c.PolishText(context.Background(), "gpt-4o-mini", "原始草稿 #灵感", "请更简洁流畅")
	if err != nil {
		t.Fatalf("PolishText failed: %v", err)
	}
	if !strings.Contains(capturedSystem, "请更简洁流畅") {
		t.Fatalf("expected custom prompt in system message, got %q", capturedSystem)
	}
	if capturedUser != "原始草稿 #灵感" {
		t.Fatalf("expected raw memo content in user message, got %q", capturedUser)
	}
	if out != "润色后的段落 #灵感" {
		t.Fatalf("expected stripped markdown fence output, got %q", out)
	}

	if _, err := c.PolishText(context.Background(), "gpt-4o-mini", "   ", "custom"); err == nil {
		t.Fatalf("expected error on empty content")
	}
}
