package main

import (
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"rememos/internal/config"
	"rememos/internal/memos"
	rememosui "rememos/internal/ui"
)

func demoMemos() []memos.Memo {
	now := time.Now()
	day := func(daysAgo int, hour, min int) time.Time {
		d := now.AddDate(0, 0, -daysAgo)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, min, 0, 0, time.Local)
	}

	return []memos.Memo{
		{
			Name:       "memos/demo-1",
			State:      memos.StateNormal,
			CreateTime: day(0, 10, 24),
			UpdateTime: day(0, 10, 24),
			Pinned:     true,
			Visibility: memos.VisibilityPrivate,
			Content: "### 本周工作与阅读清单\n\n" +
				"- [x] 完成 Memos 桌面端悬浮聚焦编辑模式\n" +
				"- [x] 整理自定义字体与 AI 润色预设工作流\n" +
				"- [ ] 梳理离线优先（Local-First）数据同步设计文档\n" +
				"- [ ] 周末整理书架与季度复盘\n\n" +
				"---\n\n" +
				"> 好的记录工具应该像一张随时摊开的纸，不打断思绪，也不制造负担。\n\n" +
				"#效率/周计划 #开发/ReMemos",
			Tags: []string{"效率/周计划", "开发/ReMemos"},
		},
		{
			Name:       "memos/demo-2",
			State:      memos.StateNormal,
			CreateTime: day(0, 9, 15),
			UpdateTime: day(0, 9, 15),
			Visibility: memos.VisibilityPublic,
			Content: "### Go 纯原生跨平台编译小记\n\n" +
				"通过 `CGO_ENABLED=0` 可以在 Linux / macOS 上直接交叉编译 Windows 原生客户端，CI 耗时直接减半：\n\n" +
				"```bash\n" +
				"CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o ReMemos.exe .\n" +
				"```\n\n" +
				"本地缓存配合全量游标同步后，切换标签和日历筛选完全在 **1ms** 内完成。\n\n" +
				"#开发/Go #开发/ReMemos",
			Tags: []string{"开发/Go", "开发/ReMemos"},
		},
		{
			Name:       "memos/demo-3",
			State:      memos.StateNormal,
			CreateTime: day(1, 21, 40),
			UpdateTime: day(1, 21, 40),
			Visibility: memos.VisibilityPrivate,
			Content: "读《设计心理学》第三章有感：\n\n" +
				"优秀的界面设计不需要冗长的说明书，关键在于 **可视性（Discoverability）** 与 **即时反馈（Feedback）**。" +
				"当高频操作（如双击编辑、快捷键检索、批量管理）符合肌肉记忆时，工具本身就会在感知中退隐。\n\n" +
				"#阅读/设计 #生活/随想",
			Tags: []string{"阅读/设计", "生活/随想"},
		},
		{
			Name:       "memos/demo-4",
			State:      memos.StateNormal,
			CreateTime: day(2, 16, 12),
			UpdateTime: day(2, 16, 12),
			Visibility: memos.VisibilityProtected,
			Content: "下午散步路过湖边，微风很舒服。顺手记下几个值得尝试的开源字体组合：\n\n" +
				"- **Inter / LXGW WenKai**：阅读长文非常柔和\n" +
				"- **JetBrains Mono**：代码块与 Markdown 源码排版清晰\n\n" +
				"#效率/工具 #生活/随想",
			Tags: []string{"效率/工具", "生活/随想"},
		},
		{
			Name:       "memos/demo-5",
			State:      memos.StateNormal,
			CreateTime: day(4, 14, 30),
			UpdateTime: day(4, 14, 30),
			Visibility: memos.VisibilityPrivate,
			Content: "AI 润色预设配置思路：不同场景需要完全不同的语气，提前把「流畅自然」「精炼简洁」「书面专业」「地道英文」做成快捷模板，写作时一键触发、不满意随时撤销。\n\n" +
				"#效率/AI #效率/工具",
			Tags: []string{"效率/AI", "效率/工具"},
		},
		{
			Name:       "memos/demo-6",
			State:      memos.StateNormal,
			CreateTime: day(6, 11, 5),
			UpdateTime: day(6, 11, 5),
			Visibility: memos.VisibilityPrivate,
			Content: "整理了一批旧笔记的标签体系，把零散的一级标签归拢为 `#开发/...`、`#阅读/...`、`#效率/...`、`#生活/...` 四个主干，用批量重命名标签功能几秒钟就处理完了。\n\n" +
				"#效率/知识管理",
			Tags: []string{"效率/知识管理"},
		},
		{
			Name:       "memos/demo-7",
			State:      memos.StateNormal,
			CreateTime: day(9, 19, 20),
			UpdateTime: day(9, 19, 20),
			Visibility: memos.VisibilityPrivate,
			Content: "Markdown 实时预览非常适合写结构化短文，尤其是核对多级标题、引用块和分割线层次的时候。\n\n#效率/工具",
			Tags:       []string{"效率/工具"},
		},
		{
			Name:       "memos/demo-8",
			State:      memos.StateNormal,
			CreateTime: day(12, 8, 50),
			UpdateTime: day(12, 8, 50),
			Visibility: memos.VisibilityPrivate,
			Content: "早起冲了一杯浅烘耶加雪菲，趁着安静把本周的读书笔记归档完毕。\n\n#生活/日常 #阅读/书摘",
			Tags:       []string{"生活/日常", "阅读/书摘"},
		},
	}
}

func demoActivity() map[string]int {
	now := time.Now()
	m := make(map[string]int)
	counts := map[int]int{
		0: 3, 1: 2, 2: 1, 4: 2, 5: 1, 6: 3, 8: 1, 9: 2, 11: 1, 12: 2, 14: 1, 16: 2, 18: 1,
	}
	for daysAgo, c := range counts {
		d := now.AddDate(0, 0, -daysAgo)
		m[d.Format("2006-01-02")] = c
	}
	return m
}

func savePNG(dst string, tt *ui.Tester) {
	tt.Frame()
	img := tt.Image()
	f, err := os.Create(dst)
	if err != nil {
		log.Fatalf("create %s failed: %v", dst, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatalf("encode %s failed: %v", dst, err)
	}
	info, _ := os.Stat(dst)
	fmt.Printf("saved %s (%dx%d, %d bytes)\n", dst, img.Bounds().Dx(), img.Bounds().Dy(), info.Size())
}

func main() {
	outDir := filepath.Join("docs", "screenshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}

	cfg := config.Default()
	cfg.ServerURL = "https://memos.example.com"
	cfg.AccessToken = "demo-token"
	cfg.Theme = config.ThemeLight
	cfg.UIFontSize = 13
	cfg.EditorFontSize = 14
	cfg.NoteFontSize = 14
	cfg.NormalizeDefaults()

	state := rememosui.NewAppState(cfg, false)
	items := demoMemos()
	state.User.Set(&memos.User{
		Name:        "users/1",
		Username:    "alex",
		DisplayName: "Alex Chen",
	})
	state.SetMemos(items)
	state.AllActivity.Set(demoActivity())
	state.TotalMemos.Set(len(items))
	state.LastSyncedAt.Set("10:25")

	tt := ui.NewTester(func() {
		rememosui.RenderMainView(state, func() {})
	}, 1180, 760)
	defer tt.Close()

	tt.SetScale(2)
	tt.SetDark(false)

	// 1. Light mode Timeline (warm paper aesthetic)
	savePNG(filepath.Join(outDir, "timeline-light.png"), tt)

	// 2. Floating Focus Edit Mode with side-by-side live Markdown preview (Light)
	state.ComposerPreview.Set(true)
	state.OpenFocusEdit(items[0])
	savePNG(filepath.Join(outDir, "focus-edit.png"), tt)

	// 3. Batch Management mode (Light)
	state.CloseReadingView()
	state.ComposerPreview.Set(false)
	state.EnterBatchMode(items[0].Name)
	state.ToggleBatchSelect(items[1].Name)
	state.ToggleBatchSelect(items[2].Name)
	savePNG(filepath.Join(outDir, "batch-manage.png"), tt)

	// 4. Full-page Calendar view (Light)
	state.ExitBatchMode()
	state.OpenCalendar()
	savePNG(filepath.Join(outDir, "calendar-light.png"), tt)

	// 5. Dark mode Timeline (2-column masonry)
	tt.SetDark(true)
	state.DarkMode.Set(true)
	state.PageMode.Set(rememosui.PageTimeline)
	state.TimelineCols.Set(2)
	state.TimelineFullWidth.Set(true)
	savePNG(filepath.Join(outDir, "timeline-dark.png"), tt)
}
