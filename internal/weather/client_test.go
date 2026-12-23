package weather

import (
	"context"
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

func testBaseURL() string {
	return (&url.URL{Scheme: "https", Host: "weather.test"}).String()
}

func TestIsAdcode(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"110105", true},
		{" 310115 ", true},
		{"11010", false},
		{"1101050", false},
		{"上海浦东", false},
		{"beijing", false},
	}
	for _, tc := range cases {
		if got := IsAdcode(tc.in); got != tc.want {
			t.Errorf("IsAdcode(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFetchCurrentDailyRangeAndAdcode(t *testing.T) {
	var gotAuth, gotCity, gotAdcode, gotPath string
	client := NewClient(testBaseURL(), "qc_live_testtoken")
	client.HTTP = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			gotCity = r.URL.Query().Get("city")
			gotAdcode = r.URL.Query().Get("adcode")
			body := `{
				"location": {"display_name": "上海浦东"},
				"now": {"text": "多云", "temp": 20.0, "wind_dir": "东南风", "wind_scale": "3级"},
				"daily": [{"text_day": "多云", "text_night": "小雨", "temp_min": 14.0, "temp_max": 22.0}]
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}

	res, err := client.FetchCurrent(context.Background(), "上海浦东")
	if err != nil {
		t.Fatalf("FetchCurrent(city) failed: %v", err)
	}
	if gotPath != "/api/v1/meteo/weather" {
		t.Errorf("path = %q, want /api/v1/meteo/weather", gotPath)
	}
	if gotAuth != "Bearer qc_live_testtoken" {
		t.Errorf("Authorization = %q, want Bearer qc_live_testtoken", gotAuth)
	}
	if gotCity != "上海浦东" || gotAdcode != "" {
		t.Errorf("query city=%q adcode=%q, want city=上海浦东", gotCity, gotAdcode)
	}
	if got := res.FormatDiary(); got != "⛅ 上海浦东 多云转小雨 14~22°C" {
		t.Errorf("FormatDiary() = %q, want %q", got, "⛅ 上海浦东 多云转小雨 14~22°C")
	}

	_, err = client.FetchCurrent(context.Background(), "310115")
	if err != nil {
		t.Fatalf("FetchCurrent(adcode) failed: %v", err)
	}
	if gotAdcode != "310115" || gotCity != "" {
		t.Errorf("query city=%q adcode=%q, want adcode=310115", gotCity, gotAdcode)
	}
}

func TestFormatDiaryVariants(t *testing.T) {
	cases := []struct {
		name string
		w    CurrentWeather
		want string
	}{
		{
			name: "same day and night text with range",
			w:    CurrentWeather{Location: "北京", TextDay: "晴", TextNight: "晴", TempMin: "3", TempMax: "12"},
			want: "☀️ 北京 晴 3~12°C",
		},
		{
			name: "fallback to now when daily absent",
			w:    CurrentWeather{Location: "杭州", Text: "阴", Temp: "18"},
			want: "☁️ 杭州 阴 18°C",
		},
	}
	for _, tc := range cases {
		if got := tc.w.FormatDiary(); got != tc.want {
			t.Errorf("%s: FormatDiary() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFetchCurrentErrors(t *testing.T) {
	unauthClient := NewClient(testBaseURL(), "bad")
	unauthClient.HTTP = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"detail": "invalid token"}`)),
			}, nil
		}),
	}

	if _, err := NewClient(testBaseURL(), "tok").FetchCurrent(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty location")
	}
	if _, err := NewClient(testBaseURL(), "").FetchCurrent(context.Background(), "北京"); err == nil {
		t.Fatal("expected error for empty API key")
	}
	if _, err := unauthClient.FetchCurrent(context.Background(), "北京"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}
}
