package biz

import "testing"

func TestMapWeatherCode(t *testing.T) {
	cases := []struct {
		code   int
		precip float64
		want   string
	}{
		{0, 0, "晴"},
		{2, 0, "多云"},
		{3, 0, "阴"},
		{45, 0, "雾"},
		{51, 0.08, "小雨"},
		{61, 0.4, "小雨"},
		{63, 1.2, "雨"},
		{65, 3, "大雨"},
		{82, 9, "暴雨"},
		{71, 0, "小雪"},
		{95, 1, "雷阵雨"},
		{3, 0.2, "小雨"},
		{61, 3.0, "大雨"},
	}
	for _, c := range cases {
		got := MapWeatherCode(c.code, c.precip)
		if got != c.want {
			t.Fatalf("code=%d precip=%.2f got %s want %s", c.code, c.precip, got, c.want)
		}
	}
}

func TestClassifyMappedWeather(t *testing.T) {
	rainy, severe, limit, _ := ClassifyWeather(MapWeatherCode(51, 0.08))
	if !rainy || severe || limit != 15 {
		t.Fatalf("drizzle should limit 15, rainy=%v severe=%v limit=%d", rainy, severe, limit)
	}
	rainy, severe, limit, _ = ClassifyWeather(MapWeatherCode(82, 9))
	if !rainy || !severe || limit != 12 {
		t.Fatalf("storm should limit 12, rainy=%v severe=%v limit=%d", rainy, severe, limit)
	}
	rainy, _, limit, _ = ClassifyWeather(MapWeatherCode(0, 0))
	if rainy || limit != 0 {
		t.Fatalf("clear should not limit, rainy=%v limit=%d", rainy, limit)
	}
}

func TestWindLabel(t *testing.T) {
	if got := WindLabel(45, 5.3); got != "东北风1级" {
		t.Fatalf("got %s", got)
	}
	if got := Beaufort(15); got != 3 {
		t.Fatalf("beaufort %d", got)
	}
}

func TestFetchFuzhouWeather(t *testing.T) {
	info, err := FetchFuzhouWeather()
	if err != nil {
		t.Fatalf("live fetch: %v", err)
	}
	if info.City != "福州" || info.Weather == "" || info.Temperature == "" || info.Wind == "" || info.Humidity == "" {
		t.Fatalf("incomplete live weather: %+v", info)
	}
	if info.Advice == "" {
		t.Fatalf("missing advice: %+v", info)
	}
}
