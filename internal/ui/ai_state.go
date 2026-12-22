package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"rememos/internal/ai"
	"rememos/internal/cache"
	"rememos/internal/config"
	"rememos/internal/memos"
	"rememos/internal/vectorstore"
)

// AISearchHit pairs a matched memo with its vector cosine similarity score.
type AISearchHit struct {
	Memo  memos.Memo
	Score float64
}

// UpdateCollapseHeight updates and persists the auto-collapse height threshold (0 = disabled).
func (a *AppState) UpdateCollapseHeight(px int) {
	cfg := a.Config.Peek()
	v := px
	cfg.CollapseHeight = &v
	cfg.NormalizeDefaults()
	a.CollapseHeight.Set(cfg.EffectiveCollapseHeight())
	a.Config.Set(cfg)
	_ = config.Save(cfg)
}

// ToggleMemoExpanded toggles whether a long memo card is expanded in the timeline.
func (a *AppState) ToggleMemoExpanded(memoName string) {
	if memoName == "" {
		return
	}
	cur := a.ExpandedMemos.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if next[memoName] {
		delete(next, memoName)
	} else {
		next[memoName] = true
	}
	a.ExpandedMemos.Set(next)
}

// OpenReadingView opens a memo in the centered floating reading modal.
func (a *AppState) OpenReadingView(m memos.Memo) {
	if editing := a.EditingMemoID.Peek(); editing != "" && editing != m.Name {
		a.CancelEdit()
	}
	cp := m
	a.ReadingMemo.Set(&cp)
}

// OpenFocusEdit opens a memo directly in the floating Focus modal in edit mode.
func (a *AppState) OpenFocusEdit(m memos.Memo) {
	cp := m
	a.ReadingMemo.Set(&cp)
	a.StartReadingEdit(cp)
}

// StartReadingEdit switches the currently open floating modal into full Focus Edit mode.
func (a *AppState) StartReadingEdit(m memos.Memo) {
	a.EditingMemoID.Set(m.Name)
	a.EditingDraft.Set(m.Content)
	vis := m.Visibility
	if vis == "" {
		vis = memos.VisibilityPrivate
	}
	a.EditingVisibility.Set(vis)
	a.EditingSaving.Set(false)
	if a.AIFormatUndoTarget.Peek() == "edit" {
		a.AIFormatUndoText.Set("")
		a.AIFormatUndoTarget.Set("")
	}
}

// CancelEdit exits memo editing mode without saving changes.
func (a *AppState) CancelEdit() {
	a.EditingMemoID.Set("")
	a.EditingSaving.Set(false)
	if a.AIFormatUndoTarget.Peek() == "edit" {
		a.AIFormatUndoText.Set("")
		a.AIFormatUndoTarget.Set("")
	}
}

// CloseReadingView dismisses the floating reading/editing modal and clears any active edit session for it.
func (a *AppState) CloseReadingView() {
	if rm := a.ReadingMemo.Peek(); rm != nil && a.EditingMemoID.Peek() == rm.Name {
		a.CancelEdit()
	}
	a.ReadingMemo.Set(nil)
}

// SaveAIConfig persists chat & embedding provider settings to config.json.
func (a *AppState) SaveAIConfig(aiCfg config.AIConfig) error {
	cfg := a.Config.Peek()
	cfg.AI = aiCfg
	cfg.NormalizeDefaults()
	if err := config.Save(cfg); err != nil {
		return err
	}
	a.Config.Set(cfg)
	a.Toast("AI 配置已保存")
	return nil
}

// FetchAIModels queries GET /models on the given OpenAI-compatible endpoint.
func (a *AppState) FetchAIModels(baseURL, apiKey string, onResult func(models []string, err error)) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	if baseURL == "" {
		onResult(nil, fmt.Errorf("请先填写 API Base URL"))
		return
	}
	a.runAsync("拉取模型列表", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := ai.NewClient(baseURL, apiKey).ListModels(ctx)
		a.post(func() {
			onResult(models, err)
		})
	})
}

func (a *AppState) sortedExistingTags() []string {
	counts := a.AllTagCounts.Peek()
	type kv struct {
		tag   string
		count int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		list = append(list, kv{tag: k, count: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].tag < list[j].tag
	})
	out := make([]string, len(list))
	for i, it := range list {
		out[i] = it.tag
	}
	return out
}

// RequestAITagSuggestions triggers AI tag suggestions for either the active editor draft (targetMemo == nil)
// or an existing memo card, referencing the user's existing tag hierarchy.
func (a *AppState) RequestAITagSuggestions(targetMemo *memos.Memo) {
	cfg := a.Config.Peek().AI
	if !cfg.ChatConfigured() {
		a.Toast("请先在「偏好设置 → AI 助手」配置对话模型")
		a.OpenSettings(TabAI)
		return
	}
	var content string
	if targetMemo != nil {
		cp := *targetMemo
		a.AITagTargetMemo.Set(&cp)
		content = targetMemo.Content
	} else {
		a.AITagTargetMemo.Set(nil)
		content = a.ActiveEditorDraft().Peek()
	}
	content = strings.TrimSpace(content)
	if content == "" {
		a.Toast("请先输入一些笔记内容再生成标签建议")
		return
	}

	existingTags := a.sortedExistingTags()
	a.AITagModalOpen.Set(true)
	a.AITagLoading.Set(true)
	a.AITagError.Set("")
	a.AITagSuggestions.Set(nil)
	a.AITagSelected.Set(map[string]bool{})

	a.runAsync("AI 生成标签建议", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		c := ai.NewClient(cfg.Chat.BaseURL, cfg.Chat.APIKey)
		sugs, err := c.SuggestTags(ctx, cfg.Chat.Model, content, existingTags)
		a.post(func() {
			a.AITagLoading.Set(false)
			if err != nil {
				a.AITagError.Set(err.Error())
				return
			}
			// Pre-select existing-tag matches; leave brand-new suggestions unchecked or checked for easy confirmation
			sel := make(map[string]bool, len(sugs))
			for _, sg := range sugs {
				sel[sg.Tag] = sg.Existing
			}
			// If none matched existing tags, pre-select all so user can uncheck unwanted ones
			anySelected := false
			for _, v := range sel {
				if v {
					anySelected = true
					break
				}
			}
			if !anySelected {
				for _, sg := range sugs {
					sel[sg.Tag] = true
				}
			}
			a.AITagSuggestions.Set(sugs)
			a.AITagSelected.Set(sel)
		})
	})
}

// ToggleAITagSelection toggles one suggested tag in the confirmation modal.
func (a *AppState) ToggleAITagSelection(tag string) {
	cur := a.AITagSelected.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[tag] = !next[tag]
	a.AITagSelected.Set(next)
}

// CloseAITagModal dismisses the AI tag suggestion dialog.
func (a *AppState) CloseAITagModal() {
	a.AITagModalOpen.Set(false)
	a.AITagLoading.Set(false)
	a.AITagError.Set("")
}

// ApplySelectedAITags inserts the user-confirmed tags into the active draft or appends and saves them to the target memo.
func (a *AppState) ApplySelectedAITags() {
	sugs := a.AITagSuggestions.Peek()
	sel := a.AITagSelected.Peek()
	var chosen []string
	for _, sg := range sugs {
		if sel[sg.Tag] {
			chosen = append(chosen, sg.Tag)
		}
	}
	if len(chosen) == 0 {
		a.Toast("请至少选择一个标签")
		return
	}

	target := a.AITagTargetMemo.Peek()
	if target == nil {
		sig := a.ActiveEditorDraft()
		next := appendTagsToContent(sig.Peek(), chosen)
		sig.Set(next)
		a.CloseAITagModal()
		a.Toast(fmt.Sprintf("已插入 %d 个标签", len(chosen)))
		return
	}

	updatedContent := appendTagsToContent(target.Content, chosen)
	a.CloseAITagModal()
	if updatedContent == target.Content {
		a.Toast("所选标签已存在于该笔记中")
		return
	}
	client := a.clientFrom(a.Config.Peek())
	memoName := target.Name
	a.runAsync("保存 AI 标签", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := client.UpdateMemo(ctx, memoName, memos.UpdateMemoRequest{Content: &updatedContent})
		a.post(func() {
			if err != nil {
				a.showError("保存标签失败: " + err.Error())
				return
			}
			a.replaceMemo(*updated)
			if rm := a.ReadingMemo.Peek(); rm != nil && rm.Name == updated.Name {
				cp := *updated
				a.ReadingMemo.Set(&cp)
			}
			a.Toast(fmt.Sprintf("已添加 %d 个标签", len(chosen)))
			a.AutoEmbedSingleMemo(*updated)
		})
	})
}

func appendTagsToContent(content string, tags []string) string {
	trimmed := strings.TrimRight(content, " \t\r\n")
	var toAdd []string
	for _, t := range tags {
		token := "#" + strings.TrimPrefix(strings.TrimSpace(t), "#")
		if token == "#" {
			continue
		}
		if strings.Contains(trimmed, token) {
			continue
		}
		toAdd = append(toAdd, token)
	}
	if len(toAdd) == 0 {
		return content
	}
	if trimmed == "" {
		return strings.Join(toAdd, " ")
	}
	return trimmed + "\n\n" + strings.Join(toAdd, " ")
}

// OptimizeActiveDraftFormat calls the chat model to optimize ONLY Markdown formatting (not wording)
// and stores the original text so the user can undo with one click.
func (a *AppState) OptimizeActiveDraftFormat() {
	if a.AIFormatBusy.Peek() {
		a.Toast("正在执行 AI 处理，请稍候...")
		return
	}
	cfg := a.Config.Peek().AI
	if !cfg.ChatConfigured() {
		a.Toast("请先在「偏好设置 → AI 助手」配置对话模型")
		a.OpenSettings(TabAI)
		return
	}

	target := "draft"
	sig := a.Draft
	if a.EditingMemoID.Peek() != "" {
		target = "edit"
		sig = a.EditingDraft
	}
	orig := sig.Peek()
	if strings.TrimSpace(orig) == "" {
		a.Toast("请先输入笔记内容再优化排版")
		return
	}

	a.AIActionLabel.Set("排版")
	a.AIFormatBusy.Set(true)
	a.runAsync("AI 优化排版", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		defer cancel()
		c := ai.NewClient(cfg.Chat.BaseURL, cfg.Chat.APIKey)
		formatted, err := c.OptimizeFormat(ctx, cfg.Chat.Model, orig)
		a.post(func() {
			a.AIFormatBusy.Set(false)
			if err != nil {
				a.showError("AI 排版失败: " + err.Error())
				return
			}
			a.AIFormatUndoText.Set(orig)
			a.AIFormatUndoTarget.Set(target)
			a.AIActionLabel.Set("排版")
			sig.Set(formatted)
			a.Toast("已完成 Markdown 排版优化（可一键撤销）")
		})
	})
}

// PolishActiveDraft calls the chat model with the selected PolishPreset prompt to polish
// the active editor's content, storing the original text for one-click undo.
func (a *AppState) PolishActiveDraft(preset config.PolishPreset) {
	if a.AIFormatBusy.Peek() {
		a.Toast("正在执行 AI 处理，请稍候...")
		return
	}
	cfg := a.Config.Peek().AI
	if !cfg.ChatConfigured() {
		a.Toast("请先在「偏好设置 → AI 助手」配置对话模型")
		a.OpenSettings(TabAI)
		return
	}

	target := "draft"
	sig := a.Draft
	if a.EditingMemoID.Peek() != "" {
		target = "edit"
		sig = a.EditingDraft
	}
	orig := sig.Peek()
	if strings.TrimSpace(orig) == "" {
		a.Toast("请先输入笔记内容再进行 AI 润色")
		return
	}

	presetName := strings.TrimSpace(preset.Name)
	if presetName == "" {
		presetName = "润色"
	}
	a.AIActionLabel.Set("润色")
	a.AIFormatBusy.Set(true)
	a.runAsync("AI 润色", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
		defer cancel()
		c := ai.NewClient(cfg.Chat.BaseURL, cfg.Chat.APIKey)
		polished, err := c.PolishText(ctx, cfg.Chat.Model, orig, preset.Prompt)
		a.post(func() {
			a.AIFormatBusy.Set(false)
			if err != nil {
				a.showError("AI 润色失败: " + err.Error())
				return
			}
			a.AIFormatUndoText.Set(orig)
			a.AIFormatUndoTarget.Set(target)
			a.AIActionLabel.Set("润色")
			sig.Set(polished)
			a.Toast(fmt.Sprintf("已完成「%s」润色（可一键撤销）", presetName))
		})
	})
}

// SavePolishPresets persists customized AI polish prompt presets to config.json.
func (a *AppState) SavePolishPresets(presets []config.PolishPreset) error {
	cfg := a.Config.Peek()
	cfg.AI.PolishPresets = presets
	cfg.NormalizeDefaults()
	if err := config.Save(cfg); err != nil {
		return err
	}
	a.Config.Set(cfg)
	a.Toast("润色预设已保存")
	return nil
}

// UndoAIFormat restores the pre-formatting or pre-polishing text of the active editor.
func (a *AppState) UndoAIFormat() {
	orig := a.AIFormatUndoText.Peek()
	target := a.AIFormatUndoTarget.Peek()
	if orig == "" {
		return
	}
	label := a.AIActionLabel.Peek()
	if label == "" {
		label = "排版"
	}
	if target == "edit" && a.EditingMemoID.Peek() != "" {
		a.EditingDraft.Set(orig)
	} else {
		a.Draft.Set(orig)
	}
	a.AIFormatUndoText.Set("")
	a.AIFormatUndoTarget.Set("")
	a.Toast("已撤销 AI " + label)
}

// BuildMemoEmbeddingText constructs the text fed to the Embedding API for a memo.
// When embedImages is enabled, it enriches image attachments with vision captions (if chat model is configured)
// or filename metadata as a graceful fallback.
func (a *AppState) buildMemoEmbeddingText(ctx context.Context, m memos.Memo, aiCfg config.AIConfig, memosClient *memos.Client) string {
	var sb strings.Builder
	sb.WriteString(strings.TrimSpace(m.Content))
	if tags := memos.ExtractTags(m); len(tags) > 0 {
		sb.WriteString("\nTags: ")
		sb.WriteString(strings.Join(tags, ", "))
	}
	if aiCfg.EmbedImages && len(m.Attachments) > 0 {
		var imgNotes []string
		for _, att := range m.Attachments {
			if !att.IsImage() {
				continue
			}
			desc := ""
			if aiCfg.ChatConfigured() && memosClient != nil {
				attURL := memosClient.AttachmentURL(att)
				if attURL != "" {
					data, ok := cache.ReadImage(attURL)
					if !ok {
						if dl, err := memosClient.DownloadBytes(ctx, attURL); err == nil && len(dl) > 0 && len(dl) <= 6<<20 {
							data = dl
							cache.WriteImage(attURL, dl)
							ok = true
						}
					}
					if ok && len(data) > 0 && len(data) <= 6<<20 {
						chatClient := ai.NewClient(aiCfg.Chat.BaseURL, aiCfg.Chat.APIKey)
						if caption, err := chatClient.DescribeImageForEmbedding(ctx, aiCfg.Chat.Model, att.Type, data); err == nil && strings.TrimSpace(caption) != "" {
							desc = strings.TrimSpace(caption)
						}
					}
				}
			}
			if desc != "" {
				imgNotes = append(imgNotes, fmt.Sprintf("[图片 %s: %s]", att.Filename, desc))
			} else if att.Filename != "" {
				imgNotes = append(imgNotes, fmt.Sprintf("[图片: %s]", att.Filename))
			}
		}
		if len(imgNotes) > 0 {
			sb.WriteString("\n")
			sb.WriteString(strings.Join(imgNotes, "\n"))
		}
	}
	return strings.TrimSpace(sb.String())
}

// ReembedAllMemos embeds all local memos (or only changed ones when forceAll == false) into vectors.json.
func (a *AppState) ReembedAllMemos(forceAll bool) {
	if a.EmbeddingBusy.Peek() {
		a.Toast("正在执行向量嵌入，请稍候...")
		return
	}
	cfg := a.Config.Peek()
	aiCfg := cfg.AI
	if !aiCfg.EmbedConfigured() {
		a.Toast("请先在「偏好设置 → AI 助手」配置 Embedding 模型")
		a.OpenSettings(TabAI)
		return
	}

	a.mu.RLock()
	all := make([]memos.Memo, len(a.allMemos))
	copy(all, a.allMemos)
	a.mu.RUnlock()

	if len(all) == 0 {
		a.Toast("当前没有可嵌入的本地笔记")
		return
	}

	a.EmbeddingBusy.Set(true)
	a.EmbeddingProgress.Set(fmt.Sprintf("准备嵌入 %d 条笔记...", len(all)))

	embedClient := ai.NewClient(aiCfg.EffectiveEmbedBaseURL(), aiCfg.EffectiveEmbedAPIKey())
	memosClient := a.clientFrom(cfg)

	a.runAsync("笔记向量嵌入", func() {
		defer func() {
			a.post(func() {
				a.EmbeddingBusy.Set(false)
				a.VecStats.Set(a.vecStore.Stats())
			})
		}()

		if forceAll {
			_ = a.vecStore.Clear()
		}

		keep := make(map[string]bool, len(all))
		for _, m := range all {
			keep[m.Name] = true
		}
		a.vecStore.Prune(keep)

		type pendingItem struct {
			memo memos.Memo
			text string
			hash string
		}
		var pending []pendingItem
		for i, m := range all {
			if forceAll || i%10 == 0 {
				idx := i + 1
				a.post(func() {
					a.EmbeddingProgress.Set(fmt.Sprintf("正在整理文本 %d / %d...", idx, len(all)))
				})
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			text := a.buildMemoEmbeddingText(ctx, m, aiCfg, memosClient)
			cancel()
			if text == "" {
				continue
			}
			hash := vectorstore.HashText(text)
			if !forceAll {
				if existing, ok := a.vecStore.Get(m.Name); ok &&
					existing.ContentHash == hash &&
					existing.Model == aiCfg.Embedding.Model &&
					existing.EmbedImages == aiCfg.EmbedImages &&
					len(existing.Vector) > 0 {
					continue
				}
			}
			pending = append(pending, pendingItem{memo: m, text: text, hash: hash})
		}

		if len(pending) == 0 {
			_ = a.vecStore.Save()
			a.post(func() {
				a.EmbeddingProgress.Set("所有笔记已是最新向量索引")
				a.VecStats.Set(a.vecStore.Stats())
				a.Toast("向量库已是最新，无需重复嵌入")
			})
			return
		}

		const batchSize = 12
		embeddedCount := 0
		for start := 0; start < len(pending); start += batchSize {
			end := start + batchSize
			if end > len(pending) {
				end = len(pending)
			}
			batch := pending[start:end]
			inputs := make([]string, len(batch))
			for i, b := range batch {
				inputs[i] = b.text
			}
			progressStart := start + 1
			a.post(func() {
				a.EmbeddingProgress.Set(fmt.Sprintf("正在请求 Embedding (%d-%d / %d)...", progressStart, end, len(pending)))
			})

			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			vecs, err := embedClient.Embed(ctx, aiCfg.Embedding.Model, inputs)
			cancel()
			if err != nil {
				_ = a.vecStore.Save()
				a.post(func() {
					a.EmbeddingProgress.Set("嵌入中断: " + err.Error())
					a.VecStats.Set(a.vecStore.Stats())
					a.showError("向量嵌入失败: " + err.Error())
				})
				return
			}
			for i, b := range batch {
				a.vecStore.Upsert(vectorstore.Entry{
					MemoName:    b.memo.Name,
					ContentHash: b.hash,
					Model:       aiCfg.Embedding.Model,
					EmbedImages: aiCfg.EmbedImages,
					Vector:      vecs[i],
				})
				embeddedCount++
			}
		}

		if err := a.vecStore.Save(); err != nil {
			a.post(func() {
				a.showError("保存向量库失败: " + err.Error())
			})
			return
		}
		stats := a.vecStore.Stats()
		a.post(func() {
			a.VecStats.Set(stats)
			a.EmbeddingProgress.Set(fmt.Sprintf("嵌入完成 · 共 %d 条（%d 维）", stats.Count, stats.Dimension))
			a.Toast(fmt.Sprintf("已完成 %d 条笔记向量嵌入（%d 维）", embeddedCount, stats.Dimension))
		})
	})
}

// AutoEmbedPendingMemos silently embeds newly synced or modified memos in the background
// whenever an Embedding model is configured, mirroring automatic sync.
func (a *AppState) AutoEmbedPendingMemos() {
	if a.EmbeddingBusy.Peek() {
		return
	}
	cfg := a.Config.Peek()
	aiCfg := cfg.AI
	if !aiCfg.EmbedConfigured() {
		return
	}
	a.mu.RLock()
	all := make([]memos.Memo, len(a.allMemos))
	copy(all, a.allMemos)
	a.mu.RUnlock()
	if len(all) == 0 {
		return
	}

	a.EmbeddingBusy.Set(true)
	embedClient := ai.NewClient(aiCfg.EffectiveEmbedBaseURL(), aiCfg.EffectiveEmbedAPIKey())
	memosClient := a.clientFrom(cfg)

	a.runAsync("自动向量嵌入", func() {
		defer func() {
			a.post(func() {
				a.EmbeddingBusy.Set(false)
				a.VecStats.Set(a.vecStore.Stats())
			})
		}()

		keep := make(map[string]bool, len(all))
		for _, m := range all {
			keep[m.Name] = true
		}
		a.vecStore.Prune(keep)

		type pendingItem struct {
			memo memos.Memo
			text string
			hash string
		}
		var pending []pendingItem
		for _, m := range all {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			text := a.buildMemoEmbeddingText(ctx, m, aiCfg, memosClient)
			cancel()
			if text == "" {
				continue
			}
			hash := vectorstore.HashText(text)
			if existing, ok := a.vecStore.Get(m.Name); ok &&
				existing.ContentHash == hash &&
				existing.Model == aiCfg.Embedding.Model &&
				existing.EmbedImages == aiCfg.EmbedImages &&
				len(existing.Vector) > 0 {
				continue
			}
			pending = append(pending, pendingItem{memo: m, text: text, hash: hash})
		}

		if len(pending) == 0 {
			_ = a.vecStore.Save()
			return
		}

		const batchSize = 12
		embeddedCount := 0
		for start := 0; start < len(pending); start += batchSize {
			end := start + batchSize
			if end > len(pending) {
				end = len(pending)
			}
			batch := pending[start:end]
			inputs := make([]string, len(batch))
			for i, b := range batch {
				inputs[i] = b.text
			}
			progressStart := start + 1
			a.post(func() {
				a.EmbeddingProgress.Set(fmt.Sprintf("后台自动嵌入新增笔记 (%d-%d / %d)...", progressStart, end, len(pending)))
			})

			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			vecs, err := embedClient.Embed(ctx, aiCfg.Embedding.Model, inputs)
			cancel()
			if err != nil {
				_ = a.vecStore.Save()
				a.post(func() {
					a.EmbeddingProgress.Set("自动嵌入已暂停: " + err.Error())
				})
				return
			}
			for i, b := range batch {
				a.vecStore.Upsert(vectorstore.Entry{
					MemoName:    b.memo.Name,
					ContentHash: b.hash,
					Model:       aiCfg.Embedding.Model,
					EmbedImages: aiCfg.EmbedImages,
					Vector:      vecs[i],
				})
				embeddedCount++
			}
		}

		_ = a.vecStore.Save()
		stats := a.vecStore.Stats()
		a.post(func() {
			a.VecStats.Set(stats)
			a.EmbeddingProgress.Set(fmt.Sprintf("自动嵌入完成 · 共 %d 条（%d 维）", stats.Count, stats.Dimension))
			if embeddedCount > 0 {
				a.Toast(fmt.Sprintf("已自动嵌入 %d 条新增/更新笔记", embeddedCount))
			}
		})
	})
}

// AutoEmbedSingleMemo silently embeds or refreshes one newly created or edited memo.
func (a *AppState) AutoEmbedSingleMemo(m memos.Memo) {
	if m.Name == "" || a.EmbeddingBusy.Peek() {
		return
	}
	cfg := a.Config.Peek()
	aiCfg := cfg.AI
	if !aiCfg.EmbedConfigured() {
		return
	}
	embedClient := ai.NewClient(aiCfg.EffectiveEmbedBaseURL(), aiCfg.EffectiveEmbedAPIKey())
	memosClient := a.clientFrom(cfg)
	a.runAsync("自动嵌入单条笔记", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		text := a.buildMemoEmbeddingText(ctx, m, aiCfg, memosClient)
		if text == "" {
			return
		}
		hash := vectorstore.HashText(text)
		if existing, ok := a.vecStore.Get(m.Name); ok &&
			existing.ContentHash == hash &&
			existing.Model == aiCfg.Embedding.Model &&
			existing.EmbedImages == aiCfg.EmbedImages &&
			len(existing.Vector) > 0 {
			return
		}
		vecs, err := embedClient.Embed(ctx, aiCfg.Embedding.Model, []string{text})
		if err != nil || len(vecs) == 0 {
			return
		}
		a.vecStore.Upsert(vectorstore.Entry{
			MemoName:    m.Name,
			ContentHash: hash,
			Model:       aiCfg.Embedding.Model,
			EmbedImages: aiCfg.EmbedImages,
			Vector:      vecs[0],
		})
		_ = a.vecStore.Save()
		stats := a.vecStore.Stats()
		a.post(func() {
			a.VecStats.Set(stats)
		})
	})
}

func (a *AppState) removeMemoEmbedding(memoName string) {
	if memoName == "" || a.vecStore == nil {
		return
	}
	a.vecStore.Delete(memoName)
	go func() {
		_ = a.vecStore.Save()
	}()
	a.VecStats.Set(a.vecStore.Stats())
}

// ClearVectorStore wipes all local memo embeddings from memory and disk.
func (a *AppState) ClearVectorStore() {
	if a.EmbeddingBusy.Peek() {
		a.Toast("当前正在嵌入中，请稍后再清除")
		return
	}
	if err := a.vecStore.Clear(); err != nil {
		a.showError("清除向量库失败: " + err.Error())
		return
	}
	a.VecStats.Set(a.vecStore.Stats())
	a.AISearchResults.Set(nil)
	a.EmbeddingProgress.Set("向量库已清空")
	a.Toast("已清除本地向量库")
}

// RunAISearch embeds the query text and ranks local memos by cosine similarity.
func (a *AppState) RunAISearch() {
	query := strings.TrimSpace(a.SearchQuery.Peek())
	if query == "" {
		a.AISearchResults.Set(nil)
		a.AISearchError.Set("")
		return
	}
	aiCfg := a.Config.Peek().AI
	if !aiCfg.EmbedConfigured() {
		a.AISearchError.Set("请先在「偏好设置 → AI 助手」配置 Embedding 模型")
		return
	}
	if a.vecStore.Stats().Count == 0 {
		a.AISearchError.Set("本地向量库为空，请先点击「嵌入笔记」生成向量索引")
		return
	}
	if a.AISearchLoading.Peek() {
		return
	}
	a.AISearchLoading.Set(true)
	a.AISearchError.Set("")

	embedClient := ai.NewClient(aiCfg.EffectiveEmbedBaseURL(), aiCfg.EffectiveEmbedAPIKey())
	a.runAsync("AI 语义搜索", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		vecs, err := embedClient.Embed(ctx, aiCfg.Embedding.Model, []string{query})
		if err != nil {
			a.post(func() {
				a.AISearchLoading.Set(false)
				a.AISearchError.Set("语义搜索失败: " + err.Error())
			})
			return
		}
		hits := a.vecStore.Search(vecs[0], 15)

		a.mu.RLock()
		byName := make(map[string]memos.Memo, len(a.allMemos))
		for _, m := range a.allMemos {
			byName[m.Name] = m
		}
		a.mu.RUnlock()

		var results []AISearchHit
		for _, h := range hits {
			if m, ok := byName[h.MemoName]; ok {
				results = append(results, AISearchHit{Memo: m, Score: h.Score})
			}
		}

		a.post(func() {
			a.AISearchLoading.Set(false)
			if len(results) == 0 && a.vecStore.Stats().Count > 0 {
				a.AISearchError.Set("未找到同维度匹配结果（如刚切换了 Embedding 模型，请重新嵌入全部笔记）")
			}
			a.AISearchResults.Set(results)
		})
	})
}
