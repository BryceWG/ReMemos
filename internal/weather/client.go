package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the public qc-meteo (晴川观象) API endpoint.
const DefaultBaseURL = "https://meteo.weishenai.cn"

// Client queries current & daily weather from a qc-meteo compatible API.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// NewClient creates a qc-meteo client with sensible defaults.
func NewClient(baseURL, apiKey string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	return &Client{
		BaseURL: base,
		APIKey:  strings.TrimSpace(apiKey),
		HTTP:    &http.Client{Timeout: 12 * time.Second},
	}
}

// CurrentWeather holds the parsed weather summary for diary insertion.
type CurrentWeather struct {
	Location     string
	Text         string
	TextDay      string
	TextNight    string
	Temp         string
	TempMin      string
	TempMax      string
	FeelsLike    string
	WarningTitle string
}

// IsAdcode reports whether s is a 6-digit GB/T 2260 administrative division code (e.g. "110105").
func IsAdcode(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// WeatherEmoji returns a compact emoji matching Chinese weather condition text.
func WeatherEmoji(text string) string {
	switch {
	case strings.Contains(text, "雷"):
		return "⛈️"
	case strings.Contains(text, "雨夹雪"):
		return "🌨️"
	case strings.Contains(text, "雪"):
		return "❄️"
	case strings.Contains(text, "雨"):
		return "🌧️"
	case strings.Contains(text, "雾"), strings.Contains(text, "霾"), strings.Contains(text, "沙"), strings.Contains(text, "尘"):
		return "🌫️"
	case strings.Contains(text, "阴"):
		return "☁️"
	case strings.Contains(text, "多云"), strings.Contains(text, "少云"):
		return "⛅"
	case strings.Contains(text, "晴"):
		return "☀️"
	case strings.Contains(text, "风"):
		return "💨"
	default:
		return "🌤️"
	}
}

// SummaryText returns a concise whole-day weather description (e.g. "多云" or "多云转小雨"),
// falling back to real-time condition text when daily text is unavailable.
func (w *CurrentWeather) SummaryText() string {
	if w == nil {
		return ""
	}
	day := strings.TrimSpace(w.TextDay)
	night := strings.TrimSpace(w.TextNight)
	if day != "" && night != "" && day != night {
		return day + "转" + night
	}
	if day != "" {
		return day
	}
	if night != "" {
		return night
	}
	return strings.TrimSpace(w.Text)
}

// TempRangeText returns today's temperature range (e.g. "14~22°C"), falling back to single-point
// temperature only when daily min/max are absent.
func (w *CurrentWeather) TempRangeText() string {
	if w == nil {
		return ""
	}
	lo := strings.TrimSpace(w.TempMin)
	hi := strings.TrimSpace(w.TempMax)
	if lo != "" && hi != "" {
		if lo == hi {
			return lo + "°C"
		}
		return lo + "~" + hi + "°C"
	}
	if hi != "" {
		return hi + "°C"
	}
	if lo != "" {
		return lo + "°C"
	}
	if cur := strings.TrimSpace(w.Temp); cur != "" {
		return cur + "°C"
	}
	return ""
}

// FormatDiary formats the weather as a concise diary-friendly snippet without wind info,
// preferring today's temperature range, e.g. "⛅ 上海浦东 多云 14~22°C".
func (w *CurrentWeather) FormatDiary() string {
	if w == nil {
		return ""
	}
	summary := w.SummaryText()
	emojiBasis := summary
	if strings.TrimSpace(w.TextDay) != "" {
		emojiBasis = w.TextDay
	} else if strings.TrimSpace(w.Text) != "" {
		emojiBasis = w.Text
	}

	var parts []string
	if emo := WeatherEmoji(emojiBasis); emo != "" {
		parts = append(parts, emo)
	}
	if loc := strings.TrimSpace(w.Location); loc != "" {
		parts = append(parts, loc)
	}
	if summary != "" {
		parts = append(parts, summary)
	}
	if tempRange := w.TempRangeText(); tempRange != "" {
		parts = append(parts, tempRange)
	}
	return strings.Join(parts, " ")
}

type dailyItem struct {
	Text      string `json:"text"`
	TextDay   string `json:"text_day"`
	TextDayC  string `json:"textDay"`
	TextNight string `json:"text_night"`
	TextNgtC  string `json:"textNight"`
	TempMin   any    `json:"temp_min"`
	TempMinC  any    `json:"tempMin"`
	MinTemp   any    `json:"min_temp"`
	Low       any    `json:"low"`
	TempMax   any    `json:"temp_max"`
	TempMaxC  any    `json:"tempMax"`
	MaxTemp   any    `json:"max_temp"`
	High      any    `json:"high"`
}

func firstNonEmptyString(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func firstFlexValue(vals ...any) string {
	for _, v := range vals {
		if s := formatFlexValue(v); s != "" {
			return s
		}
	}
	return ""
}

type apiResponse struct {
	Location struct {
		DisplayName string `json:"display_name"`
		Name        string `json:"name"`
	} `json:"location"`
	Now struct {
		Text      string `json:"text"`
		Temp      any    `json:"temp"`
		FeelsLike any    `json:"feels_like"`
	} `json:"now"`
	Daily    []dailyItem `json:"daily"`
	Forecast []dailyItem `json:"forecast"`
	Warnings []struct {
		Title string `json:"title"`
		Level string `json:"level"`
	} `json:"warnings"`
}

type apiError struct {
	Detail  string `json:"detail"`
	Message string `json:"message"`
	Error   string `json:"error"`
}

func formatFlexValue(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case json.Number:
		s := strings.TrimSpace(x.String())
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			if f == float64(int64(f)) {
				return strconv.FormatInt(int64(f), 10)
			}
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return s
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return strings.TrimSpace(x)
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

// FetchCurrent fetches today's weather (including daily min/max temperature range)
// for a city name (e.g. "上海浦东") or 6-digit adcode.
func (c *Client) FetchCurrent(ctx context.Context, location string) (*CurrentWeather, error) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return nil, errors.New("请先在「设置 → 写作与偏好」配置天气查询地点")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, errors.New("请先在「设置 → 写作与偏好」填写 qc-meteo API Token")
	}

	u, err := url.Parse(c.BaseURL + "/api/v1/meteo/weather")
	if err != nil {
		return nil, fmt.Errorf("天气 API 地址无效: %w", err)
	}
	q := u.Query()
	if IsAdcode(loc) {
		q.Set("adcode", loc)
	} else {
		q.Set("city", loc)
	}
	q.Set("days", "1")
	q.Set("hours", "1")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 12 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求天气服务失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, fmt.Errorf("读取天气响应失败: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var ae apiError
		_ = json.Unmarshal(body, &ae)
		msg := firstNonEmptyString(ae.Detail, ae.Message, ae.Error)
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			if msg != "" {
				return nil, fmt.Errorf("API Token 无效或未授权 (%d): %s", resp.StatusCode, msg)
			}
			return nil, fmt.Errorf("API Token 无效或未授权 (%d)，请检查 qc-meteo Token", resp.StatusCode)
		case http.StatusNotFound:
			if msg != "" {
				return nil, fmt.Errorf("未找到地点「%s」: %s", loc, msg)
			}
			return nil, fmt.Errorf("未找到地点「%s」，请尝试完整城市名或 6 位行政区划代码", loc)
		case http.StatusTooManyRequests:
			return nil, errors.New("天气查询过于频繁，请稍后再试")
		default:
			if msg != "" {
				return nil, fmt.Errorf("天气服务返回错误 (%d): %s", resp.StatusCode, msg)
			}
			return nil, fmt.Errorf("天气服务返回错误 (%d)", resp.StatusCode)
		}
	}

	var parsed apiResponse
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("解析天气数据失败: %w", err)
	}

	displayLoc := firstNonEmptyString(parsed.Location.DisplayName, parsed.Location.Name, loc)

	out := &CurrentWeather{
		Location:  displayLoc,
		Text:      strings.TrimSpace(parsed.Now.Text),
		Temp:      formatFlexValue(parsed.Now.Temp),
		FeelsLike: formatFlexValue(parsed.Now.FeelsLike),
	}

	dailyList := parsed.Daily
	if len(dailyList) == 0 {
		dailyList = parsed.Forecast
	}
	if len(dailyList) > 0 {
		today := dailyList[0]
		out.TextDay = firstNonEmptyString(today.TextDay, today.TextDayC, today.Text)
		out.TextNight = firstNonEmptyString(today.TextNight, today.TextNgtC)
		out.TempMin = firstFlexValue(today.TempMin, today.TempMinC, today.MinTemp, today.Low)
		out.TempMax = firstFlexValue(today.TempMax, today.TempMaxC, today.MaxTemp, today.High)
	}

	if len(parsed.Warnings) > 0 {
		out.WarningTitle = strings.TrimSpace(parsed.Warnings[0].Title)
	}
	if out.SummaryText() == "" && out.TempRangeText() == "" {
		return nil, errors.New("天气服务返回数据为空")
	}
	return out, nil
}
