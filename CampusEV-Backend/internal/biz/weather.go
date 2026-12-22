package biz

import (
	"campus-ev/internal/store"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func shanghaiLoc() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// ShanghaiDate 返回上海时区的 YYYY-MM-DD。
func ShanghaiDate(t time.Time) string {
	return t.In(shanghaiLoc()).Format("2006-01-02")
}

// WeatherExpireAt 按上海当地 weather_date 加 365 天，得到天气文档的绝对到期时间。
func WeatherExpireAt(weatherDate string) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", weatherDate, shanghaiLoc())
	if err != nil {
		return time.Time{}, fmt.Errorf("天气日期无法解析")
	}
	return d.AddDate(0, 0, 365), nil
}

type WeatherInfo struct {
	City        string
	Weather     string
	Temperature string
	Wind        string
	Humidity    string
	Rainy       bool
	Severe      bool
	SpeedLimit  int
	Advice      string
}

func CurrentWeather(db *store.DB, city string) WeatherInfo {
	if city == "" {
		city = "福州"
	}
	if isFuzhou(city) {
		refreshLiveWeather(db)
		if info, ok := currentLiveWeather(); ok {
			return info
		}
	}
	info := WeatherInfo{City: city, Weather: "晴", Temperature: "10~18℃", Wind: "东南风3级", Humidity: "60%"}
	docs, _ := db.Find("ev_weather", bson.M{"city": city}, bson.D{{Key: "weather_date", Value: -1}}, 0, 1)
	if len(docs) > 0 {
		info.Weather = store.Str(docs[0], "weather")
		info.Temperature = store.Str(docs[0], "temperature")
		info.Wind = store.Str(docs[0], "wind")
		info.Humidity = store.Str(docs[0], "humidity")
	}
	info.Rainy, info.Severe, info.SpeedLimit, info.Advice = ClassifyWeather(info.Weather)
	return info
}

func ClassifyWeather(weather string) (rainy, severe bool, limit int, advice string) {
	w := strings.TrimSpace(weather)
	if w == "" {
		return false, false, 0, ""
	}
	if strings.Contains(w, "暴雨") || strings.Contains(w, "大雨") {
		return true, true, 12, "暴雨天气，全员限速 12 km/h，建议前往有雨棚站点取还车，并优先换电"
	}
	if strings.Contains(w, "雨") {
		return true, false, 15, "雨天路面湿滑，全员限速 15 km/h，建议前往有雨棚站点，低电量车辆请先换电"
	}
	if strings.Contains(w, "雪") {
		return true, false, 15, "降雪天气，全员限速 15 km/h，建议前往有雨棚站点"
	}
	return false, false, 0, "天气良好，可按校规限速骑行"
}

type DispatchStation struct {
	StationID   int64
	Name        string
	Address     string
	Covered     bool
	IdleCount   int
	SwapReady   int
	Reason      string
	Recommended bool
}

func DispatchStations(db *store.DB, campusID int64, weather WeatherInfo) []DispatchStation {
	stations, err := db.Find("ev_station", bson.M{"campus_id": campusID, "status": "0"}, bson.D{{Key: "station_id", Value: 1}}, 0, 0)
	if err != nil {
		return nil
	}
	list := []DispatchStation{}
	for _, doc := range stations {
		item := DispatchStation{
			StationID: store.Int64(doc, "station_id"),
			Name:      store.Str(doc, "station_name"),
			Address:   store.Str(doc, "address"),
			Covered:   store.Int64(doc, "covered") == 1,
		}
		idle, _ := db.Count("ev_vehicle", bson.M{"current_station_id": item.StationID, "status": 1, "plate_nature": 1})
		item.IdleCount = int(idle)
		cabs, _ := db.Find("ev_swap_cabinet", bson.M{"station_id": item.StationID, "status": 1}, nil, 0, 0)
		for _, cab := range cabs {
			n, _ := db.Count("ev_battery", bson.M{
				"cabinet_id": store.Int64(cab, "id"), "status": bson.M{"$in": []int{1, 3}},
				"soc": bson.M{"$gte": 80}, "health": bson.M{"$gte": 70},
			})
			item.SwapReady += int(n)
		}
		item.Reason = "空闲车辆充足"
		if item.IdleCount == 0 {
			item.Reason = "当前空闲车较少"
		}
		if weather.Rainy && item.Covered {
			item.Reason = "雨棚站点，适合雨天取还车"
		} else if weather.Rainy && !item.Covered {
			item.Reason = "露天站点，雨天优先改去雨棚站"
		}
		if item.SwapReady > 0 && weather.Rainy {
			item.Reason += "，可换电"
		}
		list = append(list, item)
	}
	best := -1
	bestScore := -1
	for i := range list {
		score := list[i].IdleCount*10 + list[i].SwapReady*3
		if weather.Rainy && list[i].Covered {
			score += 40
		}
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	if best >= 0 {
		list[best].Recommended = true
		if list[best].Reason == "" {
			list[best].Reason = "当前推荐站点"
		}
	}
	return list
}
