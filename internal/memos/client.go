package memos

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// APIError captures structured error responses returned by Memos /api/* routes.
type APIError struct {
	StatusCode int
	Code       int    `json:"code"`
	Message    string `json:"message"`
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("Memos API (%d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("Memos API returned HTTP %d", e.StatusCode)
}

// Client talks to a Memos 26.10+ server over its /api REST gateway.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewClient creates a new Memos API client.
func NewClient(serverURL, token string) *Client {
	baseURL := normalizeBaseURL(serverURL)
	return &Client{
		baseURL: baseURL,
		token:   strings.TrimSpace(token),
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				if !sameServerOrigin(baseURL, req.URL) {
					req.Header.Del("Authorization")
				}
				return nil
			},
		},
	}
}

func normalizeBaseURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || strings.TrimSpace(u.Host) == "" {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/api/v2", "/api/v1", "/api"} {
		if strings.HasSuffix(strings.ToLower(p), suffix) {
			p = strings.TrimRight(p[:len(p)-len(suffix)], "/")
		}
	}
	u.Path = p
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

// MemoURL returns the web permalink for a memo.
func (c *Client) MemoURL(m Memo) string {
	if c.baseURL == "" {
		return ""
	}
	return fmt.Sprintf("%s/memos/%s", c.baseURL, url.PathEscape(m.ID()))
}

// AttachmentURL returns the absolute URL to preview or download an attachment.
func (c *Client) AttachmentURL(a Attachment) string {
	if a.ExternalLink != "" {
		return a.ExternalLink
	}
	if c.baseURL == "" {
		return ""
	}
	return fmt.Sprintf("%s/file/%s/%s", c.baseURL, a.Name, url.PathEscape(a.Filename))
}

// GetCurrentUser checks the Personal Access Token against /api/auth/me.
func (c *Client) GetCurrentUser(ctx context.Context) (*User, error) {
	var resp struct {
		User User `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/api/auth/me", nil, &resp); err != nil {
		var direct User
		if err2 := c.doJSON(ctx, http.MethodGet, "/api/auth/me", nil, &direct); err2 != nil {
			return nil, err
		}
		return &direct, nil
	}
	if resp.User.Name == "" && resp.User.Username == "" {
		var direct User
		if err := c.doJSON(ctx, http.MethodGet, "/api/auth/me", nil, &direct); err == nil && direct.Username != "" {
			return &direct, nil
		}
	}
	return &resp.User, nil
}

// GetUserStats retrieves global tag counts and memo timestamps via GET /api/users/{user}:getStats.
func (c *Client) GetUserStats(ctx context.Context, userName string) (*UserStats, error) {
	id := strings.TrimPrefix(strings.TrimSpace(userName), "users/")
	if id == "" {
		return nil, fmt.Errorf("missing user id")
	}
	path := fmt.Sprintf("/api/users/%s:getStats", url.PathEscape(id))
	var out UserStats
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAttachments lists uploaded attachments via GET /api/attachments.
func (c *Client) ListAttachments(ctx context.Context, pageSize int) (*ListAttachmentsResponse, error) {
	if pageSize <= 0 {
		pageSize = 60
	}
	path := fmt.Sprintf("/api/attachments?pageSize=%d", pageSize)
	var out ListAttachmentsResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListMemos retrieves top-level memos (filtering out comments per Memos 26.11.2+).
func (c *Client) ListMemos(ctx context.Context, opts ListMemosOptions) (*ListMemosResponse, error) {
	q := url.Values{}
	if opts.PageSize > 0 {
		q.Set("pageSize", strconv.Itoa(opts.PageSize))
	} else {
		q.Set("pageSize", "30")
	}
	if opts.PageToken != "" {
		q.Set("pageToken", opts.PageToken)
	}
	if opts.State != "" {
		q.Set("state", string(opts.State))
	}

	filters := []string{"parent == null"}
	if opts.Tag != "" {
		filters = append(filters, fmt.Sprintf("tag in [%q]", strings.TrimPrefix(opts.Tag, "#")))
	}
	if opts.Search != "" {
		filters = append(filters, fmt.Sprintf("content.contains(%q)", opts.Search))
	}
	if opts.PinnedOnly {
		filters = append(filters, "pinned == true")
	}
	if opts.HasIncompleteTasks {
		filters = append(filters, "has_incomplete_tasks == true")
	}
	if opts.HasAttachments {
		filters = append(filters, "(has_link == true || size(attachments) > 0)")
	}
	if opts.Date != "" {
		if dayStart, err := time.ParseInLocation("2006-01-02", opts.Date, time.Local); err == nil {
			dayEnd := dayStart.AddDate(0, 0, 1)
			filters = append(filters, fmt.Sprintf("display_time >= %q && display_time < %q",
				dayStart.UTC().Format(time.RFC3339), dayEnd.UTC().Format(time.RFC3339)))
		}
	}
	if len(filters) > 0 {
		q.Set("filter", strings.Join(filters, " && "))
	}

	path := "/api/memos?" + q.Encode()
	var out ListMemosResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateMemo publishes a new memo.
func (c *Client) CreateMemo(ctx context.Context, req CreateMemoRequest) (*Memo, error) {
	if req.Visibility == "" {
		req.Visibility = VisibilityPrivate
	}
	var out Memo
	if err := c.doJSON(ctx, http.MethodPost, "/api/memos", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateMemo updates specified fields using Memos's updateMask parameter.
func (c *Client) UpdateMemo(ctx context.Context, name string, req UpdateMemoRequest) (*Memo, error) {
	var masks []string
	if req.Content != nil {
		masks = append(masks, "content")
	}
	if req.Visibility != nil {
		masks = append(masks, "visibility")
	}
	if req.Pinned != nil {
		masks = append(masks, "pinned")
	}
	if req.State != nil {
		masks = append(masks, "state")
	}
	if len(masks) == 0 {
		return nil, fmt.Errorf("no fields to update")
	}

	id := strings.TrimPrefix(name, "memos/")
	path := fmt.Sprintf("/api/memos/%s?updateMask=%s", url.PathEscape(id), url.QueryEscape(strings.Join(masks, ",")))
	var out Memo
	if err := c.doJSON(ctx, http.MethodPatch, path, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteMemo permanently deletes a memo by resource name or ID.
func (c *Client) DeleteMemo(ctx context.Context, name string) error {
	id := strings.TrimPrefix(name, "memos/")
	path := fmt.Sprintf("/api/memos/%s", url.PathEscape(id))
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

// UploadAttachmentFile reads a local file and uploads it to POST /api/attachments.
func (c *Client) UploadAttachmentFile(ctx context.Context, filePath string) (*Attachment, error) {
	return c.UploadAttachmentFileForMemo(ctx, filePath, "")
}

// UploadAttachmentFileForMemo reads a local file and uploads it to POST /api/attachments,
// optionally binding it directly to an existing memo resource name.
func (c *Client) UploadAttachmentFileForMemo(ctx context.Context, filePath, memoName string) (*Attachment, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	mediaType := mime.TypeByExtension(ext)
	if mediaType == "" {
		mediaType = http.DetectContentType(data)
	}
	return c.UploadAttachmentBytes(ctx, filepath.Base(filePath), mediaType, data, memoName)
}

// UploadAttachmentBytes uploads raw attachment bytes to POST /api/attachments,
// optionally binding it directly to an existing memo resource name.
func (c *Client) UploadAttachmentBytes(ctx context.Context, filename, mediaType string, data []byte, memoName string) (*Attachment, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("附件内容为空")
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = "attachment.bin"
	}
	if strings.TrimSpace(mediaType) == "" {
		mediaType = http.DetectContentType(data)
	}
	payload := UploadAttachmentRequest{
		Filename: filename,
		Type:     mediaType,
		Content:  base64.StdEncoding.EncodeToString(data),
		Memo:     strings.TrimSpace(memoName),
	}
	var out Attachment
	if err := c.doJSON(ctx, http.MethodPost, "/api/attachments", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DownloadBytes downloads an attachment or avatar URL, attaching the client's
// auth header only when the target matches the configured Memos server origin.
func (c *Client) DownloadBytes(ctx context.Context, rawURL string) ([]byte, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, fmt.Errorf("空链接")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if c.token != "" && sameServerOrigin(c.baseURL, req.URL) {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: resp.Status}
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func sameServerOrigin(baseRaw string, target *url.URL) bool {
	if baseRaw == "" || target == nil || target.Host == "" {
		return false
	}
	base, err := url.Parse(baseRaw)
	if err != nil || base.Host == "" {
		return false
	}
	if !strings.EqualFold(base.Scheme, target.Scheme) {
		return false
	}
	if !strings.EqualFold(base.Hostname(), target.Hostname()) {
		return false
	}
	if normalizedPort(base) != normalizedPort(target) {
		return false
	}
	if base.Path != "" {
		bp := strings.TrimRight(base.Path, "/")
		if target.Path != bp && !strings.HasPrefix(target.Path, bp+"/") {
			return false
		}
	}
	return true
}

func normalizedPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	if c.baseURL == "" {
		return fmt.Errorf("服务器地址无效或未配置，请检查设置")
	}
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		apiErr := &APIError{StatusCode: resp.StatusCode}
		_ = json.Unmarshal(respBytes, apiErr)
		return apiErr
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
	}
	return nil
}
