package biz

import (
	"campus-ev/internal/store"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

const (
	fuzhouLat      = 26.0055
	fuzhouLon      = 119.4495
	weatherTTL     = 15 * time.Minute
	weatherRetry   = 2 * time.Minute
	weatherTimeout = 5 * time.Second
)

var weatherHTTP = &http.Client{Timeout: weatherTimeout}

type liveWeatherCache struct {
	mu        sync.Mutex
	info      WeatherInfo
	fetchedAt time.Time
	lastTry   time.Time
}

var liveWeather liveWeatherCache

var (
	weatherSyncMu sync.Mutex
	weatherSyncCh chan struct{}
)

// WaitWeatherSync 等到最近一次 StartWeatherSync 的首次同步结束（成功或失败都算结束）。
// 每次启动都会换新的等待通道，测试不能靠上一次同步已经结束而立刻返回。
func WaitWeatherSync(timeout time.Duration) error {
	weatherSyncMu.Lock()
	ch := weatherSyncCh
	weatherSyncMu.Unlock()
	if ch == nil {
		return fmt.Errorf("天气同步尚未启动")
	}
	select {
	case <-ch:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("等待天气同步超时")
	}
}

// WaitFirstWeatherSync 保留给启动测试使用，语义同 WaitWeatherSync。
func WaitFirstWeatherSync(timeout time.Duration) error {
	return WaitWeatherSync(timeout)
}

func beginWeatherSyncWait() chan struct{} {
	ch := make(chan struct{})
	weatherSyncMu.Lock()
	weatherSyncCh = ch
	weatherSyncMu.Unlock()
	return ch
}

type openMeteoResponse struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		Humidity    float64 `json:"relative_humidity_2m"`
		WeatherCode int     `json:"weather_code"`
		WindSpeed   float64 `json:"wind_speed_10m"`
		WindDir     float64 `json:"wind_direction_10m"`
		Precip      float64 `json:"precipitation"`
	} `json:"current"`
}

func StartWeatherSync(db *store.DB) {
	done := beginWeatherSyncWait()
	go func() {
		refreshLiveWeather(db)
		close(done)
		ticker := time.NewTicker(weatherTTL)
		defer ticker.Stop()
		for range ticker.C {
			refreshLiveWeather(db)
		}
	}()
}

func isFuzhou(city string) bool {
	c := strings.TrimSpace(city)
	return c == "" || c == "福州" || c == "福州市" || strings.EqualFold(c, "Fuzhou")
}

func refreshLiveWeather(db *store.DB) {
	liveWeather.mu.Lock()
	defer liveWeather.mu.Unlock()
	now := time.Now()
	if !liveWeather.fetchedAt.IsZero() && now.Sub(liveWeather.fetchedAt) < weatherTTL {
		return
	}
	if !liveWeather.lastTry.IsZero() && now.Sub(liveWeather.lastTry) < weatherRetry && liveWeather.fetchedAt.IsZero() {
		return
	}
	if !liveWeather.lastTry.IsZero() && now.Sub(liveWeather.lastTry) < weatherRetry && now.Sub(liveWeather.fetchedAt) >= weatherTTL {
		return
	}
	liveWeather.lastTry = now
	info, err := FetchFuzhouWeather()
	if err != nil {
		return
	}
	liveWeather.info = info
	liveWeather.fetchedAt = now
	persistWeather(db, info)
}

func currentLiveWeather() (WeatherInfo, bool) {
	liveWeather.mu.Lock()
	defer liveWeather.mu.Unlock()
	if liveWeather.fetchedAt.IsZero() {
		return WeatherInfo{}, false
	}
	return liveWeather.info, true
}

func FetchFuzhouWeather() (WeatherInfo, error) {
	url := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,weather_code,wind_speed_10m,wind_direction_10m,precipitation&timezone=Asia%%2FShanghai",
		fuzhouLat, fuzhouLon,
	)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return WeatherInfo{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "CampusEV/1.0")
	resp, err := weatherHTTP.Do(req)
	if err != nil {
		return WeatherInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return WeatherInfo{}, fmt.Errorf("weather status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return WeatherInfo{}, err
	}
	var payload openMeteoResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return WeatherInfo{}, err
	}
	info := WeatherInfo{
		City:        "福州",
		Weather:     MapWeatherCode(payload.Current.WeatherCode, payload.Current.Precip),
		Temperature: fmt.Sprintf("%.0f℃", payload.Current.Temperature),
		Wind:        WindLabel(payload.Current.WindDir, payload.Current.WindSpeed),
		Humidity:    fmt.Sprintf("%.0f%%", payload.Current.Humidity),
	}
	info.Rainy, info.Severe, info.SpeedLimit, info.Advice = ClassifyWeather(info.Weather)
	return info, nil
}

func persistWeather(db *store.DB, info WeatherInfo) {
	if db == nil {
		return
	}
	today := ShanghaiDate(time.Now())
	expireAt, errExpire := WeatherExpireAt(today)
	if errExpire != nil {
		return
	}
	n, err := db.Set("ev_weather", bson.M{"city": "福州", "weather_date": today}, bson.M{
		"weather": info.Weather, "temperature": info.Temperature, "wind": info.Wind, "humidity": info.Humidity,
		"expire_at": expireAt,
	})
	if err != nil || n > 0 {
		return
	}
	_, _ = db.InsertAuto("ev_weather", "id", bson.M{
		"city": "福州", "weather_date": today, "weather": info.Weather,
		"temperature": info.Temperature, "wind": info.Wind, "humidity": info.Humidity,
		"expire_at": expireAt,
	})
}

func MapWeatherCode(code int, precip float64) string {
	label := "晴"
	switch {
	case code == 0:
		label = "晴"
	case code == 1:
		label = "晴"
	case code == 2:
		label = "多云"
	case code == 3:
		label = "阴"
	case code == 45 || code == 48:
		label = "雾"
	case code == 51 || code == 56:
		label = "小雨"
	case code == 53 || code == 55 || code == 57:
		label = "雨"
	case code == 61 || code == 66 || code == 80:
		label = "小雨"
	case code == 63 || code == 67 || code == 81:
		label = "雨"
	case code == 65:
		label = "大雨"
	case code == 82:
		label = "暴雨"
	case code == 71 || code == 77 || code == 85:
		label = "小雪"
	case code == 73 || code == 75 || code == 86:
		label = "雪"
	case code == 95:
		label = "雷阵雨"
	case code == 96 || code == 99:
		label = "暴雨"
	}
	if strings.Contains(label, "雪") {
		return label
	}
	if precip >= 8 {
		return "暴雨"
	}
	if precip >= 2.5 {
		return "大雨"
	}
	if precip >= 0.1 && !strings.Contains(label, "雨") {
		return "小雨"
	}
	return label
}

func WindLabel(direction, speedKmh float64) string {
	dirs := []string{"北风", "东北风", "东风", "东南风", "南风", "西南风", "西风", "西北风"}
	idx := int(math.Mod(direction+22.5, 360) / 45)
	if idx < 0 {
		idx = 0
	}
	if idx > 7 {
		idx = 7
	}
	return fmt.Sprintf("%s%d级", dirs[idx], Beaufort(speedKmh))
}

func Beaufort(speedKmh float64) int {
	switch {
	case speedKmh < 1:
		return 0
	case speedKmh < 6:
		return 1
	case speedKmh < 12:
		return 2
	case speedKmh < 20:
		return 3
	case speedKmh < 29:
		return 4
	case speedKmh < 39:
		return 5
	case speedKmh < 50:
		return 6
	case speedKmh < 62:
		return 7
	default:
		return 8
	}
}
