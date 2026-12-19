package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) DispatchOverview(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			campusID = v
		}
	}
	weather := biz.CurrentWeather(a.DB, "福州")
	stations := biz.DispatchStations(a.DB, campusID, weather)
	list := []map[string]any{}
	for _, s := range stations {
		list = append(list, map[string]any{
			"stationId": s.StationID, "name": s.Name, "address": s.Address, "covered": s.Covered,
			"idleCount": s.IdleCount, "swapReady": s.SwapReady, "reason": s.Reason, "recommended": s.Recommended,
		})
	}
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	response.OK(w, "", map[string]any{
		"city": weather.City, "weather": weather.Weather, "temperature": weather.Temperature,
		"wind": weather.Wind, "humidity": weather.Humidity, "rainy": weather.Rainy, "severe": weather.Severe,
		"weatherAdvice": weather.Advice, "speedLimit": lim.SpeedLimit, "weatherLimit": lim.WeatherLimit,
		"stations": list,
	})
}

func (a *API) SwapCabinets(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			campusID = v
		}
	}
	docs, err := a.DB.Find("ev_swap_cabinet", bson.M{"campus_id": campusID}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, c := range docs {
		ready := a.count("ev_battery", bson.M{
			"cabinet_id": store.Int64(c, "id"), "status": bson.M{"$in": []int{1, 3}},
			"vehicle_id": nil, "soc": bson.M{"$gte": 80}, "health": bson.M{"$gte": 70},
		})
		status := int(store.Int64(c, "status"))
		list = append(list, map[string]any{
			"id": store.Int64(c, "id"), "cabinetNo": store.Str(c, "cabinet_no"), "name": store.Str(c, "name"),
			"campusId": store.Int64(c, "campus_id"), "stationId": anyID(c, "station_id"),
			"address": store.Str(c, "address"), "longitude": store.Float(c, "longitude"), "latitude": store.Float(c, "latitude"),
			"status": status, "readyCount": ready,
			"statusLabel": map[bool]string{true: "运行中", false: "停用"}[status == 1],
		})
	}
	response.OK(w, "", list)
}

func (a *API) SwapVehicles(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now()
	rides, _ := a.DB.Find("ev_ride_order", bson.M{"user_id": uid, "status": 1}, nil, 0, 0)
	rideIDs := []int64{}
	for _, ride := range rides {
		rideIDs = append(rideIDs, store.Int64(ride, "car_id"))
	}
	filter := bson.M{"$or": []bson.M{
		{"plate_nature": 2, "owner_user_id": uid},
		{"rent_user_id": uid, "rent_expire_time": bson.M{"$gt": now}},
	}}
	if len(rideIDs) > 0 {
		filter["$or"] = append(filter["$or"].([]bson.M), bson.M{"car_id": bson.M{"$in": rideIDs}})
	}
	docs, err := a.DB.Find("ev_vehicle", filter, bson.D{{Key: "car_id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	nowRows := []map[string]any{}
	for _, doc := range docs {
		id := store.Int64(doc, "car_id")
		soc := int(store.SubInt(doc, "health", "battery_soc"))
		if store.Sub(doc, "health") == nil {
			soc = int(store.Int64(doc, "battery_soc"))
		}
		_, liveSOC, _ := biz.EnsureVehicleBattery(a.DB, id)
		if liveSOC > 0 {
			soc = liveSOC
		}
		fee := biz.SwapFee
		pay := "BALANCE"
		if biz.UserEffectiveMonthlyRent(a.DB, uid, id, now) {
			fee = 0
			pay = "RENT"
		}
		nature := int(store.Int64(doc, "plate_nature"))
		nowRows = append(nowRows, map[string]any{
			"carId": id, "carName": store.Str(doc, "car_name"), "licenseTag": store.Str(doc, "license_tag"), "plateNature": nature,
			"plateNatureLabel": labels.PlateNature(nature), "batterySoc": soc, "status": store.Int64(doc, "status"),
			"suggestSwap": soc < 40, "amount": fee, "paymentMethod": pay,
		})
	}
	response.OK(w, "", nowRows)
}

func (a *API) SwapExecute(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		CarID     int64 `json:"carId"`
		CabinetID int64 `json:"cabinetId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.CarID <= 0 || body.CabinetID <= 0 {
		response.BizErr(w, "参数错误")
		return
	}
	data, err := biz.PerformSwap(a.DB, uid, body.CarID, body.CabinetID)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "换电成功", data)
}

func (a *API) SwapRecords(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	docs, err := a.DB.Find("ev_battery_swap", bson.M{"user_id": uid}, bson.D{{Key: "swap_id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, s := range docs {
		car := store.Sub(s, "car")
		if car == nil {
			car, _ = a.one("ev_vehicle", bson.M{"car_id": store.Int64(s, "vehicle_id")})
		}
		cab := store.Sub(s, "cabinet")
		cabName := store.Str(cab, "name")
		if cabName == "" && store.Has(s, "cabinet_id") {
			cabName = store.NameOf(a.DB, "ev_swap_cabinet", "id", store.Int64(s, "cabinet_id"), "name")
		}
		pay := store.Str(s, "payment_method")
		list = append(list, map[string]any{
			"swapId": store.Int64(s, "swap_id"), "swapNo": store.Str(s, "swap_no"), "carId": store.Int64(s, "vehicle_id"),
			"carName": store.Str(car, "car_name"), "licenseTag": store.Str(car, "license_tag"),
			"cabinetId": anyID(s, "cabinet_id"), "cabinetName": cabName,
			"oldBatteryId": store.Int64(s, "old_battery_id"), "newBatteryId": store.Int64(s, "new_battery_id"),
			"amount": store.Float(s, "amount"), "paymentMethod": pay, "paymentMethodLabel": labels.PaymentMethodLabel(pay),
			"swapTime": fmtDocTime(s, "swap_time"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) VehicleHealth(w http.ResponseWriter, r *http.Request) {
	carID, _ := strconv.ParseInt(r.URL.Query().Get("carId"), 10, 64)
	if carID <= 0 {
		response.BizErr(w, "carId 不能为空")
		return
	}
	d, err := biz.RecalcVehicleHealth(a.DB, carID)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", biz.HealthMap(d))
}

func (a *API) BrakeRating(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		RideID  int64  `json:"rideId"`
		Score   int    `json:"score"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if body.Score < 1 || body.Score > 5 {
		response.BizErr(w, "请给出 1 到 5 分的刹车评分")
		return
	}
	ride, found := a.one("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid})
	status := int(store.Int64(ride, "status"))
	if !found || (status != 2 && status != 3) {
		response.BizErr(w, "仅已还车订单可评价刹车")
		return
	}
	if biz.RideBrakeRated(a.DB, body.RideID) {
		response.BizErr(w, "该订单已评价")
		return
	}
	carID := store.Int64(ride, "car_id")
	id, _ := a.DB.NextID("ev_brake_rating")
	updated, err := a.DB.UpdateReturningOpts("ev_ride_order", bson.M{
		"ride_id": body.RideID, "user_id": uid, "status": bson.M{"$in": []int{2, 3}},
		"brake_rating": bson.M{"$exists": false},
	}, bson.M{"$set": bson.M{"brake_rating": bson.M{
		"id": id, "user_id": uid, "car_id": carID, "ride_id": body.RideID, "score": body.Score,
		"comment": strings.TrimSpace(body.Comment), "create_time": timefmt.Now(),
	}}}, nil)
	if err != nil || updated == nil {
		response.BizErr(w, "该订单已评价")
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, carID)
	d, _ := biz.RecalcVehicleHealth(a.DB, carID)
	response.OK(w, "评价成功", map[string]any{"carId": carID, "brakeScore": d.BrakeScore, "healthScore": d.Score, "healthLabel": d.Label})
}

func (a *API) MaintPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	filter := bson.M{}
	if stationID := r.URL.Query().Get("stationId"); stationID != "" {
		if v, err := strconv.ParseInt(stationID, 10, 64); err == nil {
			filter["id"] = v
		}
	}
	docs, err := a.DB.Find("ev_maintenance_station", filter, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	type planRow struct {
		stationID int64
		id        int64
		doc       bson.M
	}
	rows := []planRow{}
	for _, st := range docs {
		stID := store.Int64(st, "id")
		for _, p := range store.SubList(st, "plans") {
			sid := store.Int64(p, "station_id")
			if sid == 0 {
				sid = stID
			}
			rows = append(rows, planRow{stationID: sid, id: store.Int64(p, "id"), doc: p})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].stationID != rows[j].stationID {
			return rows[i].stationID < rows[j].stationID
		}
		return rows[i].id < rows[j].id
	})
	list := []map[string]any{}
	for _, row := range rows {
		doc := row.doc
		mt := int(store.Int64(doc, "maintenance_type"))
		typeLabel := "常规保养"
		if mt == 1 {
			typeLabel = "车辆维修"
		}
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "stationId": row.stationID, "planName": store.Str(doc, "plan_name"),
			"maintenanceType": mt, "maintenanceTypeLabel": typeLabel, "price": store.Float(doc, "price"), "duration": store.Int64(doc, "duration"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) MaintStart(w http.ResponseWriter, r *http.Request) { a.maintAdvance(w, r, 1) }
func (a *API) MaintFinish(w http.ResponseWriter, r *http.Request) {
	a.maintAdvance(w, r, 2)
}
func (a *API) MaintCancel(w http.ResponseWriter, r *http.Request) {
	a.maintAdvance(w, r, 4)
}

func (a *API) maintAdvance(w http.ResponseWriter, r *http.Request, to int) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if err := biz.AdvanceMaint(a.DB, uid, id, to, false); err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "", map[string]any{"id": id, "status": to, "statusLabel": biz.MaintStatusLabel(to)})
}

func (a *API) MaintPay(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	data, err := biz.PayMaint(a.DB, uid, id)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "支付成功", data)
}
