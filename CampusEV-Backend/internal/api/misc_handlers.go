package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"net/http"
	"sort"

	"go.mongodb.org/mongo-driver/bson"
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
	docs, _ := a.DB.Find("ev_weather", bson.M{"city": info.City}, bson.D{{Key: "weather_date", Value: -1}}, 0, 1)
	id := int64(0)
	if len(docs) > 0 {
		id = store.Int64(docs[0], "id")
	}
	response.OK(w, "", map[string]any{
		"id": id, "city": info.City, "weather": info.Weather, "temperature": info.Temperature, "wind": info.Wind, "humidity": info.Humidity,
	})
}

func (a *API) CityList(w http.ResponseWriter, r *http.Request) {
	docs, _ := a.DB.Find("ev_city", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "code": store.Str(doc, "code"), "name": store.Str(doc, "name"), "province": store.Str(doc, "province"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) ProvinceList(w http.ResponseWriter, r *http.Request) {
	docs, err := a.DB.Find("ev_city", bson.M{}, nil, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	seen := map[string]bool{}
	list := []string{}
	for _, doc := range docs {
		p := store.Str(doc, "province")
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		list = append(list, p)
	}
	sort.Strings(list)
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
	docs, err := a.DB.Find("ev_car_mileage", bson.M{"car_id": carID}, bson.D{{Key: "create_time", Value: 1}}, 0, 12)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"bsCarMileageId": store.Int64(doc, "mileage_id"), "carId": store.Int64(doc, "car_id"),
			"carMileage": store.Float(doc, "car_mileage"), "createTime": fmtDocTime(doc, "create_time"),
		})
	}
	response.OK(w, "", list)
}
