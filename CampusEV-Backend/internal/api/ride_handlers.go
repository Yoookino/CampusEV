package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) RideLimit(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	weather := biz.CurrentWeather(a.DB, "福州")
	stations := biz.DispatchStations(a.DB, campusID, weather)
	dispatch := []map[string]any{}
	for _, s := range stations {
		dispatch = append(dispatch, map[string]any{
			"stationId": s.StationID, "name": s.Name, "address": s.Address, "covered": s.Covered,
			"idleCount": s.IdleCount, "swapReady": s.SwapReady, "reason": s.Reason, "recommended": s.Recommended,
		})
	}
	response.OK(w, "", map[string]any{
		"speedLimit": lim.SpeedLimit, "baseLimit": lim.BaseLimit,
		"licenseLimit": lim.LicenseLim, "creditLimit": lim.CreditLimit, "periodLimit": lim.PeriodLimit, "periodName": lim.PeriodName,
		"weatherLimit": lim.WeatherLimit, "weatherName": lim.WeatherName,
		"weather": weather.Weather, "temperature": weather.Temperature, "rainy": weather.Rainy,
		"weatherAdvice": weather.Advice, "dispatchStations": dispatch,
	})
}

func (a *API) RideNearby(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	filter := bson.M{"status": 1, "plate_nature": 1, "campus_id": campusID}
	if stationID := r.URL.Query().Get("stationId"); stationID != "" {
		if v, err := strconv.ParseInt(stationID, 10, 64); err == nil {
			filter["$or"] = []bson.M{{"current_station_id": v}, {"current_station_id": nil}}
		}
	}
	docs, err := a.DB.Find("ev_vehicle", filter, bson.D{{Key: "car_id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	now := time.Now()
	list := []map[string]any{}
	for _, doc := range docs {
		carID := store.Int64(doc, "car_id")
		if biz.HasActiveLock(a.DB, carID) {
			continue
		}
		if biz.IsVehicleRentedByOther(a.DB, carID, uid, now) {
			continue
		}
		brand := store.Str(doc, "the_brand_of_the_vehicle")
		imgs := imagePaths(doc, brand)
		if len(imgs) == 0 {
			imgs = []string{media.BrandImage(brand)}
		}
		m := map[string]any{
			"carId": carID, "carName": store.Str(doc, "car_name"), "carModels": store.Str(doc, "car_models"),
			"licenseTag": store.Str(doc, "license_tag"), "status": store.Int64(doc, "status"),
			"currentStationId": anyID(doc, "current_station_id"), "imagePaths": imgs,
		}
		for k, v := range a.vehicleV2Map(doc, uid) {
			m[k] = v
		}
		for k, v := range a.vehicleHealthMapFromDoc(doc) {
			m[k] = v
		}
		list = append(list, m)
	}
	response.OK(w, "", list)
}

type rideStartBody struct {
	CarID     int64 `json:"carId"`
	StationID int64 `json:"stationId"`
}

func (a *API) RideStart(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	_ = biz.ReleaseExpiredLocks(a.DB)
	if biz.HasPendingOrder(a.DB, uid) {
		response.BizErr(w, "您有待支付订单，请先支付或取消")
		return
	}
	if !biz.RealNamePassed(a.DB, uid) {
		response.BizErr(w, "请先完成实名认证")
		return
	}
	score, _ := biz.EnsureCreditAccount(a.DB, uid)
	if score < 40 {
		response.BizErr(w, "信用分低于40，骑行功能已禁用，请通过学习恢复")
		return
	}
	var body rideStartBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if a.count("ev_ride_order", bson.M{"user_id": uid, "status": 1}) > 0 {
		response.BizErr(w, "您有进行中的骑行")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	car, found := a.one("ev_vehicle", bson.M{"car_id": body.CarID})
	if !found || store.Int64(car, "status") != 1 || store.Int64(car, "plate_nature") != 1 {
		response.BizErr(w, "车辆不可用")
		return
	}
	if store.Int64(car, "campus_id") != campusID {
		response.BizErr(w, "只能骑行当前校区的车辆")
		return
	}
	if biz.HasActiveLock(a.DB, body.CarID) {
		response.BizErr(w, "车辆待支付锁定中，暂不可用")
		return
	}
	st, okSt := a.one("ev_station", bson.M{"station_id": body.StationID})
	if !okSt || store.Int64(st, "campus_id") != campusID {
		response.BizErr(w, "站点无效")
		return
	}
	if store.Has(car, "current_station_id") && store.Int64(car, "current_station_id") != body.StationID {
		response.BizErr(w, "车辆不在该站点")
		return
	}
	now := time.Now()
	if biz.IsVehicleRentedByOther(a.DB, body.CarID, uid, now) {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	feeMode := "BALANCE"
	var userPass any
	if biz.UserEffectiveMonthlyRent(a.DB, uid, body.CarID, now) {
		feeMode = "RENT"
	} else if pid, ok := biz.SelectBestPass(a.DB, uid, now); ok {
		feeMode = "CARD"
		userPass = pid
	} else {
		bal, _ := biz.WalletBalance(a.DB, uid)
		if bal < 3 {
			response.BizErr(w, "余额不足，请先充值")
			return
		}
	}
	n, err := a.DB.Set("ev_vehicle", bson.M{"car_id": body.CarID, "status": 1}, bson.M{
		"status": 2, "current_station_id": nil, "station": nil,
	})
	if err != nil || n == 0 {
		response.BizErr(w, "车辆不可用")
		return
	}
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	rno := fmt.Sprintf("RD%d%d", uid, now.UnixNano())
	bt := timefmt.Now()
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	campusName := store.SubStr(user, "campus", "name")
	if campusName == "" {
		campusName = store.NameOf(a.DB, "ev_campus", "id", campusID, "name")
	}
	rid, err := a.DB.InsertAutoForUser("ev_ride_order", "ride_id", uid, bson.M{
		"ride_no": rno, "user_id": uid, "car_id": body.CarID, "campus_id": campusID,
		"start_station_id": body.StationID, "start_time": bt, "status": 1, "fee_mode": feeMode,
		"user_pass_id": userPass, "create_time": bt,
		"user": bson.M{
			"user_id": uid, "nick_name": store.Str(user, "nick_name"), "phonenumber": store.Str(user, "phonenumber"),
		},
		"car": bson.M{
			"car_id": store.Int64(car, "car_id"), "car_name": store.Str(car, "car_name"),
			"license_tag": store.Str(car, "license_tag"), "plate_city": store.Str(car, "plate_city"),
			"plate_nature": store.Int64(car, "plate_nature"), "car_models": store.Str(car, "car_models"),
		},
		"campus":        bson.M{"id": campusID, "name": campusName},
		"start_station": bson.M{"station_id": body.StationID, "station_name": store.Str(st, "station_name")},
		"end_station":   nil,
	})
	if err != nil {
		_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": body.CarID}, bson.M{"status": 1})
		response.BizErr(w, "开锁失败")
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	response.JSON(w, http.StatusOK, map[string]any{
		"code": 200, "msg": "开锁成功",
		"data": map[string]any{
			"rideId": rid, "rideNo": rno, "speedLimit": lim.SpeedLimit, "feeMode": feeMode,
			"feeModeLabel": labels.FeeModeLabel(feeMode), "balance": bal,
		},
	})
}

func (a *API) RideActive(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	biz.ProcessPendingAutoReviews(a.DB, uid)
	data, err := a.buildActiveRide(uid)
	if err != nil {
		response.OK(w, "", nil)
		return
	}
	response.OK(w, "", data)
}

func (a *API) buildActiveRide(uid int64) (map[string]any, error) {
	docs, err := a.DB.Find("ev_ride_order", bson.M{"user_id": uid, "status": 1}, bson.D{{Key: "ride_id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		return nil, store.ErrNoDocuments
	}
	ride := docs[0]
	car := store.Sub(ride, "car")
	if car == nil {
		car, _ = a.one("ev_vehicle", bson.M{"car_id": store.Int64(ride, "car_id")})
	}
	stName := store.SubStr(ride, "start_station", "station_name")
	if stName == "" {
		stName = store.NameOf(a.DB, "ev_station", "station_id", store.Int64(ride, "start_station_id"), "station_name")
	}
	start, hasStart := store.TimeVal(ride, "start_time")
	mins := 0.0
	dur := store.Float(ride, "duration_min")
	dist := store.Float(ride, "distance_km")
	if hasStart {
		mins = biz.Round2(time.Since(start).Minutes())
		if mins < 0 {
			mins = 0
		}
		dur = mins
		dist = biz.Round2(mins * 0.25)
	}
	feeMode := store.Str(ride, "fee_mode")
	amt := 0.0
	powerCut := false
	bal, _ := biz.WalletBalance(a.DB, uid)
	if feeMode == "BALANCE" {
		amt = biz.CalcScanFee(mins)
		if amt > bal {
			powerCut = true
		}
	}
	campusID := store.Int64(ride, "campus_id")
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	nature := int(store.Int64(car, "plate_nature"))
	return map[string]any{
		"rideId": store.Int64(ride, "ride_id"), "rideNo": store.Str(ride, "ride_no"), "carId": store.Int64(ride, "car_id"),
		"carName": store.Str(car, "car_name"), "licenseTag": store.Str(car, "license_tag"),
		"plateCity": store.Str(car, "plate_city"), "plateNature": nature, "plateNatureLabel": labels.PlateNature(nature),
		"startStationName": stName, "startTime": fmtDocTime(ride, "start_time"),
		"durationMin": dur, "distanceKm": dist, "amount": amt,
		"speedLimit": lim.SpeedLimit, "feeMode": feeMode, "feeModeLabel": labels.FeeModeLabel(feeMode),
		"powerCut": powerCut, "balance": bal,
	}, nil
}

type rideEndBody struct {
	RideID    int64 `json:"rideId"`
	StationID int64 `json:"stationId"`
}

func (a *API) RideEnd(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body rideEndBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	ride, found := a.one("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid, "status": 1})
	if !found {
		response.BizErr(w, "骑行订单不存在")
		return
	}
	campusID := store.Int64(ride, "campus_id")
	st, okSt := a.one("ev_station", bson.M{"station_id": body.StationID})
	if !okSt || store.Int64(st, "campus_id") != campusID {
		response.BizErr(w, "不允许跨校区还车")
		return
	}
	start, _ := store.TimeVal(ride, "start_time")
	mins := biz.Round2(time.Since(start).Minutes())
	if mins < 0 {
		mins = 0
	}
	dist := biz.Round2(mins * 0.25)
	baseFee := biz.CalcScanFee(mins)
	now := timefmt.Now()
	n, err := a.DB.Set("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid, "status": 1}, bson.M{"status": 2})
	if err != nil || n == 0 {
		response.BizErr(w, "骑行订单不存在")
		return
	}
	carID := store.Int64(ride, "car_id")
	feeMode := store.Str(ride, "fee_mode")
	finalStatus := 2
	payMethod := "BALANCE"
	amount := baseFee
	paid := false
	actualFeeMode := feeMode
	nowT := time.Now()
	passID := int64(0)
	if feeMode == "RENT" && biz.UserEffectiveMonthlyRent(a.DB, uid, carID, nowT) {
		amount = 0
		payMethod = "RENT"
		finalStatus = 3
		paid = true
	} else if feeMode == "CARD" && store.Has(ride, "user_pass_id") {
		pid := store.Int64(ride, "user_pass_id")
		upd, err := a.DB.UpdateReturningOpts("ev_user_pass",
			bson.M{"id": pid, "user_id": uid, "status": 1, "remaining_count": bson.M{"$gt": 0}, "expire_time": bson.M{"$gt": nowT}},
			[]bson.M{
				{"$set": bson.M{"remaining_count": bson.M{"$subtract": []any{"$remaining_count", 1}}}},
				{"$set": bson.M{"status": bson.M{"$cond": []any{bson.M{"$eq": []any{"$remaining_count", 0}}, 2, 1}}}},
				{"$set": bson.M{"usages": bson.M{"$slice": []any{bson.M{"$concatArrays": []any{bson.M{"$ifNull": []any{"$usages", []any{}}}, []any{bson.M{"ride_id": body.RideID, "used_at": now}}}}, -100}}}},
			}, nil)
		if err == nil && upd != nil {
			passID = pid
			amount = 0
			payMethod = "CARD"
			finalStatus = 3
			paid = true
		} else {
			actualFeeMode = "BALANCE"
		}
	}
	if finalStatus != 3 {
		actualFeeMode = "BALANCE"
		bal, _ := biz.WalletBalance(a.DB, uid)
		if bal >= baseFee {
			if err := biz.WalletDeduct(a.DB, uid, baseFee, "RIDE", body.RideID, "骑行订单支付"); err == nil {
				finalStatus = 3
				paid = true
				amount = baseFee
				payMethod = "BALANCE"
			}
		}
	}
	fields := bson.M{
		"status": finalStatus, "end_station_id": body.StationID, "end_time": now,
		"duration_min": mins, "distance_km": dist, "amount": biz.YuanToFen(amount), "payment_method": payMethod, "fee_mode": actualFeeMode,
		"end_station": bson.M{"station_id": body.StationID, "station_name": store.Str(st, "station_name")},
	}
	if passID > 0 {
		fields["pass_usage"] = bson.M{"user_pass_id": passID, "used_at": now}
	}
	if finalStatus == 3 {
		fields["payment_time"] = now
	} else {
		fields["payment_time"] = nil
	}
	_, _ = a.DB.Set("ev_ride_order", bson.M{"ride_id": body.RideID}, fields)
	lon := store.Float(st, "longitude")
	lat := store.Float(st, "latitude")
	_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": carID}, bson.M{
		"status": 1, "current_station_id": body.StationID,
		"station": bson.M{
			"station_id": body.StationID, "station_name": store.Str(st, "station_name"),
			"longitude": lon, "latitude": lat,
		},
		"longitude": lon, "latitude": lat, "update_time": now,
	})
	biz.SyncVehicleOpsStatus(a.DB, carID)
	if finalStatus == 2 {
		_ = biz.LockVehicleForOrder(a.DB, uid, carID, "ride", body.RideID)
	} else if finalStatus == 3 {
		_ = biz.ReleaseLockByOrder(a.DB, "ride", body.RideID, "paid")
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	resp := map[string]any{
		"rideId": body.RideID, "amount": amount, "durationMin": mins, "distanceKm": dist,
		"paymentMethod": payMethod, "paymentMethodLabel": labels.PaymentMethodLabel(payMethod),
		"balance": bal, "paid": paid, "status": finalStatus, "carId": carID, "needsBrakeRating": !biz.RideBrakeRated(a.DB, body.RideID),
	}
	if locked, exp := biz.LockFieldsForOrder(a.DB, "ride", body.RideID); locked {
		resp["locked"] = true
		resp["lockExpireTime"] = exp
	} else {
		resp["locked"] = false
		resp["lockExpireTime"] = ""
	}
	response.OK(w, "还车成功", resp)
}

type ridePayBody struct {
	RideID int64 `json:"rideId"`
}

func (a *API) RidePay(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body ridePayBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	ride, found := a.one("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid, "status": 2})
	if !found {
		response.BizErr(w, "订单状态错误")
		return
	}
	amount := biz.Yuan(ride, "amount")
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < amount {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	n, err := a.DB.Set("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid, "status": 2}, bson.M{
		"status": 3, "payment_method": "BALANCE", "payment_time": now,
	})
	if err != nil || n == 0 {
		response.BizErr(w, "订单状态错误")
		return
	}
	if err := biz.WalletDeduct(a.DB, uid, amount, "RIDE", body.RideID, "骑行订单支付"); err != nil {
		_, _ = a.DB.Set("ev_ride_order", bson.M{"ride_id": body.RideID, "user_id": uid, "status": 3}, bson.M{
			"status": 2, "payment_method": "", "payment_time": nil,
		})
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	_ = biz.ReleaseLockByOrder(a.DB, "ride", body.RideID, "paid")
	response.OK(w, "", 1)
}

func (a *API) RideOrders(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	docs, err := a.DB.Find("ev_ride_order", bson.M{"user_id": uid}, bson.D{{Key: "ride_id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	locks := a.activeLockMap(uid)
	for _, ride := range docs {
		car := store.Sub(ride, "car")
		nature := int(store.Int64(car, "plate_nature"))
		status := int(store.Int64(ride, "status"))
		payM := store.Str(ride, "payment_method")
		feeM := store.Str(ride, "fee_mode")
		item := map[string]any{
			"rideId": store.Int64(ride, "ride_id"), "rideNo": store.Str(ride, "ride_no"), "carId": store.Int64(ride, "car_id"),
			"carName": store.Str(car, "car_name"), "licenseTag": store.Str(car, "license_tag"),
			"plateCity": store.Str(car, "plate_city"), "plateNature": nature, "plateNatureLabel": labels.PlateNature(nature),
			"startStationId":   store.Int64(ride, "start_station_id"),
			"startStationName": store.SubStr(ride, "start_station", "station_name"),
			"endStationId":     store.Int64(ride, "end_station_id"),
			"endStationName":   store.SubStr(ride, "end_station", "station_name"),
			"startTime":        fmtDocTime(ride, "start_time"), "endTime": fmtDocTime(ride, "end_time"),
			"durationMin": store.Float(ride, "duration_min"), "distanceKm": store.Float(ride, "distance_km"), "amount": biz.Yuan(ride, "amount"),
			"status": status, "statusLabel": labels.RideStatus(status), "createTime": fmtDocTime(ride, "create_time"),
			"paymentMethod": payM, "paymentMethodLabel": labels.PaymentMethodLabel(payM),
			"feeMode": feeM, "feeModeLabel": labels.FeeModeLabel(feeM),
			"brakeRated": store.Has(ride, "brake_rating"),
		}
		if exp, ok := locks[lockKey("ride", store.Int64(ride, "ride_id"))]; ok {
			item["locked"] = true
			item["lockExpireTime"] = exp
		} else {
			item["locked"] = false
			item["lockExpireTime"] = ""
		}
		list = append(list, item)
	}
	response.OK(w, "", list)
}

func (a *API) RideOrderCancel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rideID, err := strconv.ParseInt(r.PathValue("rideId"), 10, 64)
	if err != nil || rideID <= 0 {
		response.BizErr(w, "参数错误")
		return
	}
	if err := biz.CancelPendingRide(a.DB, uid, rideID); err != nil {
		response.BizErr(w, "订单状态错误")
		return
	}
	response.OK(w, "订单已取消", 1)
}
