package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"database/sql"
	"net/http"
)

func (a *API) MediaCatalog(w http.ResponseWriter, r *http.Request) {
	response.OK(w, "", map[string]any{
		"banner":        media.SeedPath("banner-campus.jpg"),
		"avatarDefault": media.SeedPath("avatar-default.jpg"),
		"vehicles": []string{
			media.SeedPath("bike-yadi.jpg"),
			media.SeedPath("bike-aima.jpg"),
			media.SeedPath("bike-tailg.jpg"),
			media.SeedPath("bike-ninebot.jpg"),
			media.SeedPath("bike-niu.jpg"),
			media.SeedPath("bike-luyuan.jpg"),
		},
		"stations": []string{
			media.SeedPath("station-east.jpg"),
			media.SeedPath("station-library.jpg"),
			media.SeedPath("station-coast.jpg"),
			media.SeedPath("station-dorm.jpg"),
		},
		"learning": []string{
			media.SeedPath("learn-safety.jpg"),
			media.SeedPath("learn-rules.jpg"),
			media.SeedPath("learn-accident.jpg"),
		},
	})
}

func (a *API) WeatherCurrent(w http.ResponseWriter, r *http.Request) {
	city := r.PathValue("city")
	info := biz.CurrentWeather(a.DB, city)
	var id int
	_ = a.DB.QueryRow(`SELECT id FROM ev_weather WHERE city=? ORDER BY weather_date DESC LIMIT 1`, info.City).Scan(&id)
	response.OK(w, "", map[string]any{
		"id": id, "city": info.City, "weather": info.Weather, "temperature": info.Temperature, "wind": info.Wind, "humidity": info.Humidity,
	})
}

func (a *API) CityList(w http.ResponseWriter, r *http.Request) {
	rows, _ := a.DB.Query(`SELECT id,code,name,province FROM ev_city ORDER BY id`)
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int
		var code, name, prov string
		_ = rows.Scan(&id, &code, &name, &prov)
		list = append(list, map[string]any{"id": id, "code": code, "name": name, "province": prov})
	}
	response.OK(w, "", list)
}

func (a *API) ProvinceList(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(`SELECT DISTINCT province FROM ev_city ORDER BY province`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		list = append(list, p)
	}
	response.OK(w, "", list)
}

func (a *API) MileageList(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	carID := parseCarIDBody(r)
	if carID == 0 {
		response.BizErr(w, "carId 不能为空")
		return
	}
	rows, err := a.DB.Query(`SELECT mileage_id,car_id,car_mileage,create_time FROM ev_car_mileage WHERE car_id=? ORDER BY create_time ASC LIMIT 12`, carID)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, car int
		var mil float64
		var ct sql.NullTime
		_ = rows.Scan(&id, &car, &mil, &ct)
		list = append(list, map[string]any{
			"bsCarMileageId": id, "carId": car, "carMileage": mil, "createTime": formatTime(ct),
		})
	}
	response.OK(w, "", list)
}

func formatTime(ct sql.NullTime) string {
	if !ct.Valid {
		return ""
	}
	return ct.Time.Format("2006-01-02 15:04:05")
}
