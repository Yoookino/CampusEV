package api

import (
	"campus-ev/internal/response"
	"database/sql"
	"net/http"
)

func (a *API) WeatherCurrent(w http.ResponseWriter, r *http.Request) {
	city := r.PathValue("city")
	var id int
	var weather, temp, wind, hum string
	err := a.DB.QueryRow(`SELECT id,weather,temperature,wind,humidity FROM ev_weather WHERE city=? ORDER BY weather_date DESC LIMIT 1`, city).
		Scan(&id, &weather, &temp, &wind, &hum)
	if err != nil {
		response.OK(w, "", map[string]any{
			"city": city, "weather": "晴", "temperature": "10~18℃", "wind": "东南风3级", "humidity": "60%",
		})
		return
	}
	response.OK(w, "", map[string]any{
		"id": id, "city": city, "weather": weather, "temperature": temp, "wind": wind, "humidity": hum,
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