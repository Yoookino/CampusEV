package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) MineVehicles(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now()
	docs, err := a.DB.Find("ev_vehicle", bson.M{"$or": []bson.M{
		{"plate_nature": 2, "owner_user_id": uid},
		{"rent_user_id": uid, "rent_expire_time": bson.M{"$gt": now}},
	}}, bson.D{{Key: "plate_nature", Value: -1}, {Key: "car_id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		row := a.vehicleRow(doc, uid)
		kind := "private"
		label := "私人车辆"
		if store.Int64(doc, "plate_nature") == 1 {
			kind = "rent"
			label = "月租车辆"
		}
		row["kind"] = kind
		row["source"] = "campus"
		row["bindLabel"] = label
		row["scanCode"] = "CAMPUSEV:" + strconv.FormatInt(store.Int64(doc, "car_id"), 10)
		list = append(list, row)
	}
	passes, err := a.DB.Find("ev_rfid_pass", bson.M{"private_vehicle": bson.M{"$exists": true}, "private_vehicle.user_id": uid}, bson.D{{Key: "private_vehicle.id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	for _, pass := range passes {
		v := store.Sub(pass, "private_vehicle")
		if v == nil {
			continue
		}
		city := store.Str(v, "plate_city")
		brand := store.Str(v, "brand")
		passID := store.Int64(v, "rfid_pass_id")
		if passID == 0 {
			passID = store.Int64(pass, "id")
		}
		list = append(list, map[string]any{
			"kind": "private", "source": "rfid", "bindLabel": "私人车辆",
			"carId": nil, "privateVehicleId": store.Int64(v, "id"),
			"carName": brand, "carModels": store.Str(v, "model"), "licenseTag": city + "·" + store.Str(v, "plate_no"),
			"plateCity": city, "plateNature": 2, "plateNatureLabel": "私人",
			"color": store.Str(v, "color"), "vin": store.Str(v, "vin"),
			"rfidPassId": passID, "rfidPassNo": store.Str(pass, "pass_no"),
			"status": store.Int64(v, "status"), "createTime": fmtDocTime(v, "create_time"),
			"imagePaths": []string{media.BrandImage(brand)}, "rentedByMe": false,
		})
	}
	response.OK(w, "", list)
}

func (a *API) RideScan(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		response.BizErr(w, "请扫描车辆二维码")
		return
	}
	carID, err := a.resolveScanCode(code)
	if err != nil || carID == 0 {
		response.BizErr(w, "未识别到车辆，请改用列表选车")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	item, msg := a.scanVehicleForRide(uid, campusID, carID)
	if msg != "" {
		response.BizErr(w, msg)
		return
	}
	response.OK(w, "", item)
}

func (a *API) resolveScanCode(code string) (int64, error) {
	raw := strings.TrimSpace(code)
	upper := strings.ToUpper(raw)
	for _, prefix := range []string{"CAMPUSEV:", "CAMPUS-EV:", "CEV:", "CAR:"} {
		if strings.HasPrefix(upper, prefix) {
			raw = strings.TrimSpace(raw[len(prefix):])
			break
		}
	}
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		if a.DB.Exists("ev_vehicle", bson.M{"car_id": id}) {
			return id, nil
		}
	}
	if doc, err := a.DB.FindOne("ev_vehicle", bson.M{"$or": []bson.M{
		{"license_tag": raw}, {"unique_identification_of_the_vehicle": raw}, {"frame_number": raw},
	}}); err == nil {
		return store.Int64(doc, "car_id"), nil
	}
	compact := compactPlate(raw)
	docs, err := a.DB.Find("ev_vehicle", bson.M{}, nil, 0, 0)
	if err != nil {
		return 0, err
	}
	for _, doc := range docs {
		if compactPlate(store.Str(doc, "license_tag")) == compact {
			return store.Int64(doc, "car_id"), nil
		}
	}
	return 0, store.ErrNoDocuments
}

func (a *API) scanVehicleForRide(uid, campusID, carID int64) (map[string]any, string) {
	doc, found := a.one("ev_vehicle", bson.M{"car_id": carID})
	if !found {
		return nil, "车辆不存在"
	}
	if store.Int64(doc, "plate_nature") != 1 {
		return nil, "私人车辆不能扫码开锁"
	}
	if store.Int64(doc, "campus_id") != campusID {
		return nil, "只能骑行当前校区的车辆"
	}
	if store.Int64(doc, "status") != 1 {
		return nil, "车辆当前不可用"
	}
	if biz.HasActiveLock(a.DB, carID) {
		return nil, "车辆待支付锁定中，暂不可用"
	}
	if biz.IsVehicleRentedByOther(a.DB, carID, uid, time.Now()) {
		return nil, "车辆已被月租，暂时不可用"
	}
	brand := store.Str(doc, "the_brand_of_the_vehicle")
	imgs := imagePaths(doc, brand)
	if len(imgs) == 0 {
		imgs = []string{media.BrandImage(brand)}
	}
	m := map[string]any{
		"carId": carID, "carName": store.Str(doc, "car_name"), "carModels": store.Str(doc, "car_models"),
		"licenseTag": store.Str(doc, "license_tag"), "status": store.Int64(doc, "status"),
		"currentStationId": anyID(doc, "current_station_id"), "scanCode": "CAMPUSEV:" + strconv.FormatInt(carID, 10),
		"imagePaths": imgs,
	}
	for k, v := range a.vehicleV2Map(doc, uid) {
		m[k] = v
	}
	for k, v := range a.vehicleHealthMapFromDoc(doc) {
		m[k] = v
	}
	return m, ""
}
