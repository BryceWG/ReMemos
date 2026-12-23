package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rememos/internal/config"
	"rememos/internal/weather"
)

type moodPreset struct {
	Emoji string
	Label string
}

var diaryMoodPresets = []moodPreset{
	{"😊", "开心"},
	{"😌", "平静"},
	{"🤩", "充实"},
	{"🤔", "思考"},
	{"😴", "疲惫"},
	{"😔", "低落"},
	{"😤", "烦躁"},
	{"🎉", "兴奋"},
}

var chineseWeekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func formatDiaryDate(t time.Time) string {
	return fmt.Sprintf("%s %s", t.Format("2006-01-02"), chineseWeekdays[t.Weekday()])
}

func formatDiaryDateTime(t time.Time) string {
	return fmt.Sprintf("%s %s %s", t.Format("2006-01-02"), chineseWeekdays[t.Weekday()], t.Format("15:04"))
}

// UpdateWeatherConfig saves qc-meteo weather query settings to config.json.
func (a *AppState) UpdateWeatherConfig(wcfg config.WeatherConfig) error {
	cfg := a.Config.Peek()
	cfg.Weather = wcfg
	cfg.NormalizeDefaults()
	if err := config.Save(cfg); err != nil {
		return err
	}
	a.Config.Set(cfg)
	a.Toast("天气查询配置已保存")
	return nil
}

// TestWeatherQuery verifies qc-meteo location & API token and reports the result on the UI thread.
func (a *AppState) TestWeatherQuery(wcfg config.WeatherConfig, onResult func(ok bool, msg string)) {
	client := weather.NewClient(wcfg.EffectiveBaseURL(), wcfg.APIKey)
	loc := strings.TrimSpace(wcfg.Location)
	a.runAsync("测试天气查询", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		w, err := client.FetchCurrent(ctx, loc)
		a.post(func() {
			if err != nil {
				onResult(false, err.Error())
				return
			}
			onResult(true, "查询成功 · "+w.FormatDiary())
		})
	})
}

// InsertCurrentWeather queries qc-meteo asynchronously and inserts formatted weather into target.
func (a *AppState) InsertCurrentWeather(target *ui.Signal[string]) {
	if target == nil {
		target = a.ActiveEditorDraft()
	}
	if a.WeatherBusy.Peek() {
		a.Toast("正在获取天气，请稍候...")
		return
	}
	wcfg := a.Config.Peek().Weather
	if strings.TrimSpace(wcfg.Location) == "" {
		a.Toast("请先在「设置 → 写作与偏好」配置天气查询地点")
		return
	}
	if strings.TrimSpace(wcfg.APIKey) == "" {
		a.Toast("请先在「设置 → 写作与偏好」填写 qc-meteo API Token")
		return
	}

	a.WeatherBusy.Set(true)
	client := weather.NewClient(wcfg.EffectiveBaseURL(), wcfg.APIKey)
	loc := strings.TrimSpace(wcfg.Location)
	a.runAsync("获取天气", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		w, err := client.FetchCurrent(ctx, loc)
		a.post(func() {
			a.WeatherBusy.Set(false)
			if err != nil {
				a.showError(err.Error())
				return
			}
			snippet := w.FormatDiary()
			if snippet != "" {
				a.InsertAtCursor(target, snippet, false)
				a.Toast("已插入天气：" + snippet)
			}
		})
	})
}

// renderQuickInsertButton renders the '+' diary quick-insert trigger button & popover
// (weather, date, date+time, and mood presets) positioned to the left of the AI Tag button.
func renderQuickInsertButton(state *AppState, target *ui.Signal[string], openSig *ui.Signal[bool]) {
	btn := ui.ButtonBase().Style(
		s.Width(28),
		s.Height(28),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Hex("#00000000")),
		s.TextColor(colorTextMuted),
		s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
	).Label("快捷插入").Tooltip("快捷插入").OnClick(func() {
		openSig.Set(!openSig.Peek())
	}).Children(func() {
		ui.Icon(iconPlus).Style(s.Width(15), s.Height(15))
	})

	ui.Popover(btn, openSig, func(panel ui.Element) {
		renderQuickInsertPopover(state, target, openSig)
	}, ui.Placement{Align: s.Start})
}

func renderQuickInsertPopover(state *AppState, target *ui.Signal[string], openSig *ui.Signal[bool]) {
	ui.Dynamic(func() {
		uiSize := float32(state.UIFontSize.Get())
		metaSize := uiSize - 1
		if metaSize < 11 {
			metaSize = 11
		}
		wcfg := state.Config.Get().Weather
		weatherBusy := state.WeatherBusy.Get()
		now := time.Now()
		dateStr := formatDiaryDate(now)
		dateTimeStr := formatDiaryDateTime(now)

		rowBtnStyle := s.Of(
			s.Width(s.Fill),
			s.Padding(6, 9),
			s.Radius(7),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(8),
			s.Background(s.Hex("#00000000")),
			s.TextColor(colorText),
			s.Hover(s.Background(colorSubtleHover)),
		)

		ui.Column().Style(
			s.Width(272),
			s.Padding(10),
			s.Gap(8),
			s.Background(colorCard),
			s.Radius(12),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				// Weather quick insert
				weatherHint := strings.TrimSpace(wcfg.Location)
				if weatherBusy {
					weatherHint = "查询中..."
				} else if weatherHint == "" {
					weatherHint = "未配置地点"
				} else if strings.TrimSpace(wcfg.APIKey) == "" {
					weatherHint = "未填 Token"
				}
				ui.ButtonBase().Style(rowBtnStyle).OnClick(func() {
					openSig.Set(false)
					if strings.TrimSpace(wcfg.Location) == "" || strings.TrimSpace(wcfg.APIKey) == "" {
						state.ComposerFocus.Set(false)
						state.CloseReadingView()
						state.OpenSettings(TabEditor)
						state.Toast("请先配置天气查询地点与 qc-meteo Token")
						return
					}
					state.InsertCurrentWeather(target)
				}).Children(func() {
					ui.Text("🌤️ 插入当前天气").Style(s.FontSize(uiSize), s.TextColor(colorText))
					ui.Text(weatherHint).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint), s.MaxLines(1))
				})

				// Date quick insert
				ui.ButtonBase().Style(rowBtnStyle).OnClick(func() {
					openSig.Set(false)
					state.InsertAtCursor(target, "📅 "+dateStr, false)
				}).Children(func() {
					ui.Text("📅 插入日期").Style(s.FontSize(uiSize), s.TextColor(colorText))
					ui.Text(dateStr).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
				})

				// Date + time quick insert
				ui.ButtonBase().Style(rowBtnStyle).OnClick(func() {
					openSig.Set(false)
					state.InsertAtCursor(target, "🕒 "+dateTimeStr, false)
				}).Children(func() {
					ui.Text("🕒 插入日期与时间").Style(s.FontSize(uiSize), s.TextColor(colorText))
					ui.Text(now.Format("15:04")).Style(s.FontSize(metaSize), s.TextColor(colorTextFaint))
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorBorder))

			// Mood presets grid
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(0, 2)).Children(func() {
					ui.Text("插入心情").Style(s.FontSize(metaSize), s.FontWeight(s.Medium), s.TextColor(colorTextFaint))
					ui.Button("天气设置").Style(styleGhostButton, s.FontSize(11), s.Padding(1, 6)).OnClick(func() {
						openSig.Set(false)
						state.ComposerFocus.Set(false)
						state.CloseReadingView()
						state.OpenSettings(TabEditor)
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, mp := range diaryMoodPresets {
						item := mp
						text := item.Emoji + " " + item.Label
						ui.Button(text).Style(
							styleSecondaryButton,
							s.FontSize(metaSize),
							s.Padding(4, 9),
						).OnClick(func() {
							openSig.Set(false)
							state.InsertAtCursor(target, text, false)
						})
					}
				})
			})
		})
	})
}
