package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) CarList(w http.ResponseWriter, r *http.Request) {
	_ = biz.ReleaseExpiredLocks(a.DB)
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("pageNum"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if pageNum < 1 {
		pageNum = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	now := time.Now()
	filter := bson.M{}
	and := []bson.M{}
	if carName := r.URL.Query().Get("carName"); carName != "" {
		and = append(and, bson.M{"search_terms": bson.M{"$all": store.SearchTerms(carName)}})
	}
	if campus := r.URL.Query().Get("campusId"); campus != "" {
		if v, err := strconv.ParseInt(campus, 10, 64); err == nil {
			and = append(and, bson.M{"campus_id": v})
		}
	}
	uid, hasUser := a.userID(r)
	if !hasUser {
		and = append(and, bson.M{"plate_nature": 1})
		and = append(and, bson.M{"$or": []bson.M{
			{"rent_user_id": nil}, {"rent_expire_time": nil}, {"rent_expire_time": bson.M{"$lte": now}},
		}})
	} else {
		and = append(and, bson.M{"$or": []bson.M{
			{"plate_nature": 1},
			{"plate_nature": 2, "owner_user_id": uid},
		}})
		and = append(and, bson.M{"$or": []bson.M{
			{"rent_user_id": nil}, {"rent_expire_time": nil}, {"rent_expire_time": bson.M{"$lte": now}}, {"rent_user_id": uid},
		}})
	}
	if len(and) > 0 {
		filter["$and"] = and
	}
	total, err := a.DB.Count("ev_vehicle", filter)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	docs, err := a.DB.Find("ev_vehicle", filter, bson.D{{Key: "car_id", Value: 1}}, int64((pageNum-1)*pageSize), int64(pageSize))
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	scanUID := int64(0)
	if hasUser {
		scanUID = uid
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, a.vehicleRow(doc, scanUID))
	}
	response.Page(w, total, list)
}

func (a *API) vehicleRow(doc bson.M, uid int64) map[string]any {
	id := int(store.Int64(doc, "car_id"))
	brand := store.Str(doc, "the_brand_of_the_vehicle")
	imgs := imagePaths(doc, brand)
	if len(imgs) == 0 {
		imgs = []string{media.BrandImage(brand)}
	}
	row := map[string]any{
		"carId": id, "carName": store.Str(doc, "car_name"), "carModels": store.Str(doc, "car_models"),
		"licenseTag": store.Str(doc, "license_tag"), "frameNumber": store.Str(doc, "frame_number"),
		"totalPower": store.Int64(doc, "total_power"), "totalTorque": store.Int64(doc, "total_torque"),
		"batteryCapacity": store.Float(doc, "battery_capacity"), "batteryBrand": store.Str(doc, "battery_brand"),
		"consumeElectricity": store.Float(doc, "consume_electricity"), "standardTotalMileage": store.Int64(doc, "standard_total_mileage"),
		"driveType": store.Str(doc, "drive_type"), "imagePaths": imgs,
		"theBrandOfTheVehicle": brand, "uniqueIdentificationOfTheVehicle": store.Str(doc, "unique_identification_of_the_vehicle"),
		"conductor": store.Int64(doc, "conductor"), "wheelbase": store.Int64(doc, "wheelbase"),
		"curbWeight": store.Int64(doc, "curb_weight"), "trunkVolume": store.Int64(doc, "trunk_volume"),
		"createTime": fmtDocTime(doc, "create_time"), "remark": store.Str(doc, "remark"),
		"status": store.Int64(doc, "status"), "currentStationId": anyID(doc, "current_station_id"),
	}
	for k, v := range a.vehicleV2Map(doc, uid) {
		row[k] = v
	}
	for k, v := range a.vehicleHealthMapFromDoc(doc) {
		row[k] = v
	}
	return row
}

func (a *API) PressureList(w http.ResponseWriter, r *http.Request) {
	carID := r.URL.Query().Get("carId")
	if carID == "" {
		response.BizErr(w, "carId 不能为空")
		return
	}
	id, _ := strconv.ParseInt(carID, 10, 64)
	docs, err := a.DB.Find("ev_tire_pressure", bson.M{"car_id": id}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "carId": store.Int64(doc, "car_id"), "tirePosition": store.Str(doc, "tire_position"),
			"pressure": store.Float(doc, "pressure"), "temperature": store.Float(doc, "temperature"),
			"warningLevel": store.Int64(doc, "warning_level"), "createTime": fmtDocTime(doc, "create_time"),
		})
	}
	response.OK(w, "", list)
}

func parseCarIDBody(r *http.Request) int64 {
	var b struct {
		CarID int64 `json:"carId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&b)
	return b.CarID
}

func likeFilter(s string) string {
	return strings.TrimSpace(s)
}
