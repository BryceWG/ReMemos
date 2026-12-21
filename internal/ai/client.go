package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ProviderPreset defines a common OpenAI-compatible provider preset.
type ProviderPreset struct {
	ID      string
	Name    string
	BaseURL string
}

// Presets lists popular OpenAI-compatible chat/embedding providers.
var Presets = []ProviderPreset{
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1"},
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com/v1"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	{ID: "siliconflow", Name: "硅基流动", BaseURL: "https://api.siliconflow.cn/v1"},
	{ID: "gemini", Name: "Gemini (OpenAI)", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai"},
	{ID: "ollama", Name: "Ollama (本地)", BaseURL: "http://localhost:11434/v1"},
	{ID: "custom", Name: "自定义", BaseURL: ""},
}

// PresetBaseURL returns the default Base URL for a provider ID.
func PresetBaseURL(id string) string {
	for _, p := range Presets {
		if p.ID == id {
			return p.BaseURL
		}
	}
	return ""
}

// Client talks to any OpenAI-compatible REST endpoint (/models, /chat/completions, /embeddings).
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewClient creates an OpenAI-compatible API client.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:  strings.TrimSpace(apiKey),
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (c *Client) endpoint(path string) (string, error) {
	if c.BaseURL == "" {
		return "", fmt.Errorf("未配置 API Base URL")
	}
	return c.BaseURL + path, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	urlStr, err := c.endpoint(path)
	if err != nil {
		return err
	}
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("序列化请求失败: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("请求 AI 服务失败: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractAPIError(raw)
		if msg != "" {
			return fmt.Errorf("AI 服务返回 %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("AI 服务返回 HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析响应 JSON 失败: %w", err)
		}
	}
	return nil
}

func extractAPIError(raw []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if m := strings.TrimSpace(parsed.Error.Message); m != "" {
			return m
		}
		if m := strings.TrimSpace(parsed.Message); m != "" {
			return m
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

// ListModels calls GET /models and returns a sorted list of model IDs.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/models", nil, &resp); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(resp.Data))
	out := make([]string, 0, len(resp.Data))
	for _, item := range resp.Data {
		id := strings.TrimSpace(item.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Message represents an OpenAI chat message (Content can be string or []ContentPart).
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// ContentPart represents a multimodal content block for OpenAI-compatible vision chat.
type ContentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

// ImageURL holds a URL or data URI for multimodal chat requests.
type ImageURL struct {
	URL string `json:"url"`
}

// Chat sends a chat completion request and returns the assistant text content.
func (c *Client) Chat(ctx context.Context, model string, messages []Message, temperature float64) (string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", fmt.Errorf("未配置对话模型名称")
	}
	payload := map[string]any{
		"model":    model,
		"messages": messages,
	}
	if temperature >= 0 {
		payload["temperature"] = temperature
	}
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/chat/completions", payload, &resp); err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("AI 未返回任何候选内容")
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
}

// Embed calls POST /embeddings WITHOUT sending any `dimensions` parameter so that
// every OpenAI-compatible server returns its native vector dimensionality cleanly.
func (c *Client) Embed(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("未配置 Embedding 模型名称")
	}
	if len(inputs) == 0 {
		return nil, nil
	}
	// Strictly omit "dimensions" for maximum compatibility across providers.
	payload := struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}{
		Model: model,
		Input: inputs,
	}
	var resp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/embeddings", payload, &resp); err != nil {
		return nil, err
	}
	if len(resp.Data) == 0 {
		return nil, fmt.Errorf("Embedding 服务未返回向量数据")
	}
	out := make([][]float32, len(inputs))
	for i, d := range resp.Data {
		idx := d.Index
		if idx < 0 || idx >= len(out) {
			idx = i
		}
		if idx < len(out) {
			out[idx] = d.Embedding
		}
	}
	for i, v := range out {
		if len(v) == 0 {
			return nil, fmt.Errorf("第 %d 条文本未返回有效向量", i+1)
		}
	}
	return out, nil
}

// TagSuggestion represents one AI-suggested tag and whether it already exists in the user's tag tree.
type TagSuggestion struct {
	Tag      string
	Existing bool
}

// SuggestTags asks the chat model to suggest 2-6 tags for memoContent, referencing existingTags.
func (c *Client) SuggestTags(ctx context.Context, model, memoContent string, existingTags []string) ([]TagSuggestion, error) {
	memoContent = strings.TrimSpace(memoContent)
	if memoContent == "" {
		return nil, fmt.Errorf("笔记内容为空，无法生成标签建议")
	}
	existingSet := make(map[string]bool, len(existingTags))
	limitedTags := existingTags
	if len(limitedTags) > 120 {
		limitedTags = limitedTags[:120]
	}
	for _, t := range existingTags {
		existingSet[strings.TrimPrefix(strings.TrimSpace(t), "#")] = true
	}

	var sb strings.Builder
	sb.WriteString("你是用户的个人笔记标签助手。请根据下方笔记内容，给出 2 到 6 个最贴切的标签建议。\n")
	sb.WriteString("规则：\n")
	sb.WriteString("1. 优先复用用户「已有标签」中语义匹配的标签（保持原有层级路径，例如 个人/随笔）。\n")
	sb.WriteString("2. 仅当已有标签无法覆盖核心主题时，才提出简短的新标签（支持一级或两级路径，不含空格与 # 号）。\n")
	sb.WriteString("3. 仅返回一个 JSON 字符串数组，例如 [\"技术/Go\", \"笔记\"]，不要输出任何解释或 Markdown 代码块。\n")
	if len(limitedTags) > 0 {
		sb.WriteString("\n已有标签：\n")
		sb.WriteString(strings.Join(limitedTags, ", "))
		sb.WriteString("\n")
	}

	reply, err := c.Chat(ctx, model, []Message{
		{Role: "system", Content: sb.String()},
		{Role: "user", Content: "笔记内容：\n" + memoContent},
	}, 0.2)
	if err != nil {
		return nil, err
	}

	rawTags := parseSuggestedTagList(reply)
	if len(rawTags) == 0 {
		return nil, fmt.Errorf("未能从 AI 回复中解析出有效标签")
	}
	seen := make(map[string]bool, len(rawTags))
	out := make([]TagSuggestion, 0, len(rawTags))
	for _, t := range rawTags {
		clean := cleanTagToken(t)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, TagSuggestion{
			Tag:      clean,
			Existing: existingSet[clean],
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("未能从 AI 回复中解析出有效标签")
	}
	return out, nil
}

func cleanTagToken(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`+"`[](),，。;；")
	s = strings.TrimPrefix(s, "#")
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, " \t\r\n") {
		s = strings.ReplaceAll(s, " ", "-")
	}
	return strings.Trim(s, "/")
}

func parseSuggestedTagList(reply string) []string {
	s := strings.TrimSpace(reply)
	// Strip optional markdown code fences
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	// Extract JSON array substring if surrounded by text
	if start := strings.Index(s, "["); start >= 0 {
		if end := strings.LastIndex(s, "]"); end > start {
			var arr []string
			if err := json.Unmarshal([]byte(s[start:end+1]), &arr); err == nil && len(arr) > 0 {
				return arr
			}
		}
	}
	// Fallback: split by comma/newline
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*•0123456789. "))
		for _, part := range strings.Split(line, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// OptimizeFormat asks the chat model to improve ONLY the Markdown formatting/structure
// without polishing, rewriting, adding, or removing the user's original wording.
func (c *Client) OptimizeFormat(ctx context.Context, model, memoContent string) (string, error) {
	memoContent = strings.TrimSpace(memoContent)
	if memoContent == "" {
		return "", fmt.Errorf("笔记内容为空，无法优化排版")
	}
	sysPrompt := strings.Join([]string{
		"你是专业的 Markdown 排版助手。你的任务是「只优化排版，不润色改写文字」。",
		"严格遵守以下原则：",
		"1. 忠实保留原文的每一个词句、观点、语气和语言，不得扩写、缩写、改写措辞或删减信息。",
		"2. 充分利用 Markdown 语法提升可读性：合理拆分段落与空行、使用标题层级（## / ###）、无序/有序列表、待办清单（- [ ]）、引用块（>）、行内代码/代码块、表格或加粗关键项。",
		"3. 完整保留原文中所有的 #标签、链接、图片语法和待办勾选状态。",
		"4. 直接输出排版后的 Markdown 原文，不要包裹在额外的 ```markdown 代码块中，不要添加任何开场白或说明。",
	}, "\n")

	reply, err := c.Chat(ctx, model, []Message{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: memoContent},
	}, 0.1)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(reply)
	// Strip outer markdown fence if model still wrapped the whole document
	if strings.HasPrefix(out, "```markdown") || strings.HasPrefix(out, "```md") {
		if idx := strings.Index(out, "\n"); idx >= 0 {
			rest := out[idx+1:]
			if strings.HasSuffix(strings.TrimSpace(rest), "```") {
				rest = strings.TrimSpace(rest)
				rest = strings.TrimSuffix(rest, "```")
				out = strings.TrimSpace(rest)
			}
		}
	}
	if out == "" {
		return "", fmt.Errorf("AI 返回了空内容")
	}
	return out, nil
}

// PolishText asks the chat model to polish the memo content according to a user-selected preset prompt,
// while preserving Markdown syntax, #tags, links, images, and task checkboxes.
func (c *Client) PolishText(ctx context.Context, model, memoContent, customPrompt string) (string, error) {
	memoContent = strings.TrimSpace(memoContent)
	if memoContent == "" {
		return "", fmt.Errorf("笔记内容为空，无法执行 AI 润色")
	}
	customPrompt = strings.TrimSpace(customPrompt)
	if customPrompt == "" {
		customPrompt = "润色文字使表达更通顺自然，消除语病与重复啰嗦，保持原本的观点和语言不变。"
	}
	sysPrompt := strings.Join([]string{
		"你是用户的专业写作润色助手。请严格按照以下润色要求改写和打磨笔记内容：",
		"润色要求：" + customPrompt,
		"",
		"通用规则：",
		"1. 保留原文中的 #标签、链接、图片语法、代码块和待办勾选状态（- [ ] / - [x]）。",
		"2. 合理保持或优化原有 Markdown 段落与列表结构。",
		"3. 直接输出润色后的 Markdown 正文，不要包裹在额外的 ```markdown 代码块中，不要添加任何开场白、解释或前后缀。",
	}, "\n")

	reply, err := c.Chat(ctx, model, []Message{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: memoContent},
	}, 0.4)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(reply)
	if strings.HasPrefix(out, "```markdown") || strings.HasPrefix(out, "```md") {
		if idx := strings.Index(out, "\n"); idx >= 0 {
			rest := out[idx+1:]
			if strings.HasSuffix(strings.TrimSpace(rest), "```") {
				rest = strings.TrimSpace(rest)
				rest = strings.TrimSuffix(rest, "```")
				out = strings.TrimSpace(rest)
			}
		}
	}
	if out == "" {
		return "", fmt.Errorf("AI 返回了空内容")
	}
	return out, nil
}

// DescribeImageForEmbedding sends an image to an OpenAI-compatible vision chat model
// to produce a concise factual description suitable for vector embedding.
func (c *Client) DescribeImageForEmbedding(ctx context.Context, model, mimeType string, imgBytes []byte) (string, error) {
	if len(imgBytes) == 0 {
		return "", fmt.Errorf("图片数据为空")
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(imgBytes)
	}
	dataURI := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	return c.Chat(ctx, model, []Message{
		{
			Role: "user",
			Content: []ContentPart{
				{Type: "text", Text: "请用简短客观的一两句话描述这张图片中的核心内容、场景或文字，用于个人笔记的语义检索。不要多余寒暄。"},
				{Type: "image_url", ImageURL: &ImageURL{URL: dataURI}},
			},
		},
	}, 0.1)
}
