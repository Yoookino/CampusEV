package biz

import (
	"database/sql"
	"strings"
)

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

func CurrentWeather(db *sql.DB, city string) WeatherInfo {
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
	_ = db.QueryRow(`SELECT weather,temperature,wind,humidity FROM ev_weather WHERE city=? ORDER BY weather_date DESC LIMIT 1`, city).
		Scan(&info.Weather, &info.Temperature, &info.Wind, &info.Humidity)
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

func DispatchStations(db *sql.DB, campusID int64, weather WeatherInfo) []DispatchStation {
	rows, err := db.Query(`SELECT s.station_id,s.station_name,s.address,s.covered,
		(SELECT COUNT(*) FROM ev_vehicle v WHERE v.current_station_id=s.station_id AND v.status=1 AND v.plate_nature=1) AS idle_count,
		(SELECT COUNT(*) FROM ev_swap_cabinet c JOIN ev_battery b ON b.cabinet_id=c.id WHERE c.station_id=s.station_id AND c.status=1 AND b.status IN (1,3) AND b.soc>=80 AND b.health>=70) AS swap_ready
		FROM ev_station s WHERE s.campus_id=? AND s.status='0' ORDER BY s.station_id`, campusID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	list := []DispatchStation{}
	for rows.Next() {
		var item DispatchStation
		var covered int
		_ = rows.Scan(&item.StationID, &item.Name, &item.Address, &covered, &item.IdleCount, &item.SwapReady)
		item.Covered = covered == 1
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
