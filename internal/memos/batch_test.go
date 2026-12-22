package memos

import (
	"strings"
	"testing"
	"time"
)

func TestParseTagInput(t *testing.T) {
	got := ParseTagInput("#工作, 个人/随笔，#工作  项目/前端\n学习")
	want := []string{"工作", "个人/随笔", "项目/前端", "学习"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestAddTagsToContent(t *testing.T) {
	// Appends new line when last line is regular prose
	out, changed := AddTagsToContent("今天学了 Go 并发", []string{"技术", "Go"})
	if !changed || out != "今天学了 Go 并发\n#技术 #Go" {
		t.Fatalf("unexpected result: changed=%v out=%q", changed, out)
	}

	// Appends on same line when last line is tag-only, skips duplicates
	out2, changed2 := AddTagsToContent("正文内容\n#技术", []string{"技术", "#阅读/笔记"})
	if !changed2 || out2 != "正文内容\n#技术 #阅读/笔记" {
		t.Fatalf("unexpected result: changed=%v out=%q", changed2, out2)
	}

	// Idempotent when all tags already exist
	out3, changed3 := AddTagsToContent("正文 #技术 #Go", []string{"技术", "Go"})
	if changed3 || out3 != "正文 #技术 #Go" {
		t.Fatalf("expected no change, got changed=%v out=%q", changed3, out3)
	}
}

func TestRemoveTagFromContentPreservesCode(t *testing.T) {
	src := "普通段落 #旧标签 保留文本\n```bash\n#旧标签 注释不应被删除\n```\n行内 `#旧标签` 也不变\n#旧标签/子项 #保留"
	out, changed := RemoveTagFromContent(src, "旧标签", true)
	if !changed {
		t.Fatal("expected change")
	}
	if !strings.Contains(out, "#旧标签 注释不应被删除") {
		t.Fatalf("fenced code block was modified: %q", out)
	}
	if !strings.Contains(out, "`#旧标签`") {
		t.Fatalf("inline code span was modified: %q", out)
	}
	if strings.Contains(out, "旧标签/子项") {
		t.Fatalf("child tag should have been removed: %q", out)
	}
	if !strings.Contains(out, "#保留") {
		t.Fatalf("unrelated tag should remain: %q", out)
	}
}

func TestRemoveTagDropsEmptyTagOnlyLine(t *testing.T) {
	src := "第一行内容\n#待删"
	out, changed := RemoveTagFromContent(src, "待删", false)
	if !changed || out != "第一行内容" {
		t.Fatalf("got changed=%v out=%q", changed, out)
	}
}

func TestReplaceTagInContentHierarchyAndDedup(t *testing.T) {
	src := "记录 #工作 #工作/前端 #其他\n```\n#工作\n```"
	out, changed := ReplaceTagInContent(src, "工作", "项目", true)
	if !changed {
		t.Fatal("expected change")
	}
	if !strings.Contains(out, "#项目 #项目/前端 #其他") {
		t.Fatalf("unexpected replacement: %q", out)
	}
	if !strings.Contains(out, "```\n#工作\n```") {
		t.Fatalf("code block should not be touched: %q", out)
	}

	// Dedup when target tag already exists
	src2 := "内容 #旧 #新"
	out2, changed2 := ReplaceTagInContent(src2, "旧", "新", false)
	if !changed2 || out2 != "内容 #新" {
		t.Fatalf("expected deduped result '内容 #新', got changed=%v out=%q", changed2, out2)
	}
}

func TestFormatMemosAsMarkdown(t *testing.T) {
	ts := time.Date(2026, 5, 1, 10, 30, 0, 0, time.Local)
	md := FormatMemosAsMarkdown([]Memo{
		{
			Name:       "memos/1",
			Content:    "第一条笔记 #随笔",
			Visibility: VisibilityPublic,
			Pinned:     true,
			CreateTime: ts,
			Attachments: []Attachment{
				{Name: "attachments/1", Filename: "demo.png"},
			},
		},
	})
	for _, want := range []string{"# ReMemos 批量导出", "笔记数量：1 条", "2026-05-01 10:30:00", "所有人可见", "已置顶", "#随笔", "第一条笔记", "demo.png"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown export missing %q:\n%s", want, md)
		}
	}
}
