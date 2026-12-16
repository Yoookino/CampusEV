package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func (a *API) chargeLimits(pileID, carID int64) (float64, float64) {
	pile, _ := a.one("ev_pile", bson.M{"pile_id": pileID})
	car, _ := a.one("ev_vehicle", bson.M{"car_id": carID})
	return biz.PilePowerKW(int(store.Int64(pile, "rate")), store.Float(pile, "capacity")), biz.BatteryKWh(store.Float(car, "battery_capacity"))
}

func (a *API) sessionQuantity(pileID, carID int64, minutes float64) float64 {
	power, battery := a.chargeLimits(pileID, carID)
	return biz.SessionKWh(minutes, power, battery)
}

func capChargeByBalance(qty, price, balance float64) (float64, bool, float64) {
	unit := price + 0.2
	if unit <= 0 {
		return qty, false, 0
	}
	maxQty := balance / unit
	if maxQty < 0 {
		maxQty = 0
	}
	if qty > maxQty {
		return round2(maxQty), true, round2(maxQty * unit)
	}
	return qty, false, round2(qty * unit)
}

func (a *API) orderMap(uid int64) ([]map[string]any, error) {
	_ = biz.ReleaseExpiredLocks(a.DB)
	docs, err := a.DB.Find("ev_charging_order", bson.M{"user_id": uid}, bson.D{{Key: "order_id", Value: -1}}, 0, 0)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	now := time.Now()
	for _, o := range docs {
		st, _ := a.one("ev_station", bson.M{"station_id": store.Int64(o, "station_id")})
		pile, _ := a.one("ev_pile", bson.M{"pile_id": store.Int64(o, "pile_id")})
		car, _ := a.one("ev_vehicle", bson.M{"car_id": store.Int64(o, "car_id")})
		otype := int(store.Int64(o, "order_type"))
		qty := store.Float(o, "charged_quantity")
		dur := store.Float(o, "charging_duration")
		est := store.Float(o, "estimated_remaining_duration")
		total := store.Float(o, "total_amount")
		elec := store.Float(o, "electricity_cost")
		svc := store.Float(o, "service_fee")
		paid := store.Float(o, "payment_amount")
		price := store.Float(st, "electricity_price")
		if otype == 1 {
			if bt, ok := store.TimeVal(o, "begin_time"); ok {
				mins := now.Sub(bt).Minutes()
				if mins < 0 {
					mins = 0
				}
				power := biz.PilePowerKW(int(store.Int64(pile, "rate")), store.Float(pile, "capacity"))
				battery := store.Float(car, "battery_capacity")
				qty = biz.SessionKWh(mins, power, battery)
				dur = round2(mins)
				est = biz.RemainingChargeMinutes(qty, battery, power)
				bal, _ := biz.WalletBalance(a.DB, uid)
				qty, _, _ = capChargeByBalance(qty, price, bal)
				elec = round2(qty * price)
				svc = round2(qty * 0.2)
				total = round2(elec + svc)
			}
		}
		pending := 0.0
		if otype == 2 {
			pending = total
		}
		item := map[string]any{
			"chargingOrdersId": store.Int64(o, "order_id"), "chargingOrdersNo": store.Str(o, "order_no"), "chargingOrdersType": otype,
			"chargingOrdersTypeLable": labels.ChargingOrderType(otype),
			"chargingStationId":       store.Int64(o, "station_id"), "chargingStationName": store.Str(st, "station_name"),
			"chargingPileId": store.Int64(o, "pile_id"), "chargingPileName": store.Str(pile, "pile_name"), "chargingPileNo": store.Str(pile, "pile_no"),
			"carId": store.Int64(o, "car_id"), "licenseTag": store.Str(car, "license_tag"), "carModels": store.Str(car, "car_models"),
			"chargedQuantity": qty, "chargingDuration": dur, "estimatedRemainingDuration": est,
			"totalOrderAmount": total, "electricityCost": elec, "serviceFee": svc,
			"paymentAmount": paid, "pendingPaymentAmount": pending, "paidAmount": paid, "actualPaymentAmount": paid,
			"beginTime": fmtDocTime(o, "begin_time"), "endTime": fmtDocTime(o, "end_time"),
			"paymentMethod": store.Str(o, "payment_method"), "paymentTime": fmtDocTime(o, "payment_time"), "createTime": fmtDocTime(o, "create_time"),
		}
		if locked, exp := biz.LockFieldsForOrder(a.DB, "charging", store.Int64(o, "order_id")); locked {
			item["locked"] = true
			item["lockExpireTime"] = exp
		} else {
			item["locked"] = false
			item["lockExpireTime"] = ""
		}
		list = append(list, item)
	}
	return list, nil
}

func (a *API) OrdersList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	list, err := a.orderMap(uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", list)
}

type chargeBody struct {
	ChargingStationID int64 `json:"chargingStationId"`
	ChargingPileID    int64 `json:"chargingPileId"`
	CarID             int64 `json:"carId"`
}

func (a *API) OrdersCreate(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	if biz.HasPendingOrder(a.DB, uid) {
		response.BizErr(w, "您有待支付订单，请先支付或取消")
		return
	}
	var body chargeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if a.count("ev_charging_order", bson.M{"user_id": uid, "order_type": 1}) > 0 {
		response.BizErr(w, "您有进行中的充电订单")
		return
	}
	pile, found := a.one("ev_pile", bson.M{"pile_id": body.ChargingPileID})
	if !found || store.Int64(pile, "pile_state") != 3 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	pileStation := store.Int64(pile, "station_id")
	if body.ChargingStationID > 0 && pileStation != body.ChargingStationID {
		response.BizErr(w, "充电桩与充电站不匹配")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	car, found := a.one("ev_vehicle", bson.M{"car_id": body.CarID})
	if !found {
		response.BizErr(w, "车辆不存在")
		return
	}
	if store.Int64(car, "status") != 1 {
		response.BizErr(w, "车辆不可用")
		return
	}
	if store.Int64(car, "campus_id") != campusID {
		response.BizErr(w, "只能使用当前校区的车辆")
		return
	}
	st, found := a.one("ev_station", bson.M{"station_id": pileStation})
	if !found || store.Int64(st, "campus_id") != campusID {
		response.BizErr(w, "只能使用当前校区的充电站")
		return
	}
	if biz.HasActiveLock(a.DB, body.CarID) {
		response.BizErr(w, "车辆待支付锁定中，暂不可用")
		return
	}
	if !biz.UserCanChargeVehicle(a.DB, body.CarID, uid, time.Now()) {
		response.BizErr(w, "充电仅支持私人车辆和月租车辆")
		return
	}
	if biz.IsVehicleRentedByOther(a.DB, body.CarID, uid, time.Now()) {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal <= 0 {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	n, err := a.DB.Set("ev_pile", bson.M{"pile_id": body.ChargingPileID, "pile_state": 3}, bson.M{"pile_state": 2})
	if err != nil || n == 0 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	n, err = a.DB.Set("ev_vehicle", bson.M{"car_id": body.CarID, "status": 1}, bson.M{"status": 3})
	if err != nil || n == 0 {
		_, _ = a.DB.Set("ev_pile", bson.M{"pile_id": body.ChargingPileID, "pile_state": 2}, bson.M{"pile_state": 3})
		response.BizErr(w, "车辆不可用")
		return
	}
	now := timefmt.Now()
	ono := fmt.Sprintf("CO%d%d", uid, time.Now().UnixNano())
	id, err := a.DB.InsertAuto("ev_charging_order", "order_id", bson.M{
		"order_no": ono, "user_id": uid, "car_id": body.CarID, "station_id": pileStation,
		"pile_id": body.ChargingPileID, "order_type": 1, "begin_time": now, "create_time": now,
	})
	if err != nil {
		_, _ = a.DB.Set("ev_pile", bson.M{"pile_id": body.ChargingPileID}, bson.M{"pile_state": 3})
		_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": body.CarID}, bson.M{"status": 1})
		response.BizErr(w, "创建订单失败")
		return
	}
	response.OK(w, "", id)
}

func (a *API) OrdersEnd(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body chargeBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	filter := bson.M{"user_id": uid, "order_type": 1}
	if body.CarID > 0 {
		filter["car_id"] = body.CarID
	}
	if body.ChargingPileID > 0 {
		filter["pile_id"] = body.ChargingPileID
	}
	docs, err := a.DB.Find("ev_charging_order", filter, bson.D{{Key: "order_id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		response.BizErr(w, "没有进行中的订单")
		return
	}
	order := docs[0]
	oid := store.Int64(order, "order_id")
	pileID := store.Int64(order, "pile_id")
	carID := store.Int64(order, "car_id")
	stationID := store.Int64(order, "station_id")
	bt, _ := store.TimeVal(order, "begin_time")
	mins := time.Since(bt).Minutes()
	if mins < 0 {
		mins = 0
	}
	qty := a.sessionQuantity(pileID, carID, mins)
	st, _ := a.one("ev_station", bson.M{"station_id": stationID})
	price := store.Float(st, "electricity_price")
	bal, _ := biz.WalletBalance(a.DB, uid)
	qty, _, _ = capChargeByBalance(qty, price, bal)
	elec := round2(qty * price)
	svc := round2(qty * 0.2)
	total := round2(elec + svc)
	now := timefmt.Now()
	n, err := a.DB.Set("ev_charging_order", bson.M{"order_id": oid, "order_type": 1}, bson.M{
		"order_type": 2, "charged_quantity": qty, "charging_duration": round2(mins),
		"electricity_cost": elec, "service_fee": svc, "total_amount": total, "end_time": now,
	})
	if err != nil || n == 0 {
		response.BizErr(w, "没有进行中的订单")
		return
	}
	_, _ = a.DB.Set("ev_pile", bson.M{"pile_id": pileID}, bson.M{"pile_state": 3})
	_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": carID}, bson.M{"status": 1})
	if qty > 0 {
		socAdd := int(qty / biz.BatteryKWh(0) * 100)
		bats, _ := a.DB.Find("ev_battery", bson.M{"vehicle_id": carID}, nil, 0, 0)
		for _, bat := range bats {
			soc := int(store.Int64(bat, "soc")) + socAdd
			if soc > 100 {
				soc = 100
			}
			_, _ = a.DB.Set("ev_battery", bson.M{"battery_id": store.Int64(bat, "battery_id")}, bson.M{"soc": soc})
		}
		car, _ := a.one("ev_vehicle", bson.M{"car_id": carID})
		soc := int(store.Int64(car, "battery_soc")) + socAdd
		if soc > 100 {
			soc = 100
		}
		_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": carID}, bson.M{"battery_soc": soc})
	}
	biz.SyncVehicleOpsStatus(a.DB, carID)
	_ = biz.LockVehicleForOrder(a.DB, uid, carID, "charging", oid)
	response.OK(w, "", 1)
}

type payBody struct {
	ChargingOrdersID int64 `json:"chargingOrdersId"`
}

func (a *API) OrdersPayment(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body payBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	order, found := a.one("ev_charging_order", bson.M{"order_id": body.ChargingOrdersID, "user_id": uid, "order_type": 2})
	if !found {
		response.BizErr(w, "订单不存在或状态错误")
		return
	}
	total := store.Float(order, "total_amount")
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < total {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	n, err := a.DB.Set("ev_charging_order", bson.M{"order_id": body.ChargingOrdersID, "user_id": uid, "order_type": 2}, bson.M{
		"order_type": 3, "payment_method": "BALANCE", "payment_time": now, "payment_amount": total,
	})
	if err != nil || n == 0 {
		response.BizErr(w, "订单不存在或状态错误")
		return
	}
	if err := biz.WalletDeduct(a.DB, uid, total, "CHARGING", body.ChargingOrdersID, "充电订单支付"); err != nil {
		_, _ = a.DB.Set("ev_charging_order", bson.M{"order_id": body.ChargingOrdersID, "user_id": uid, "order_type": 3}, bson.M{
			"order_type": 2, "payment_method": "", "payment_time": nil, "payment_amount": 0,
		})
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	_ = biz.ReleaseLockByOrder(a.DB, "charging", body.ChargingOrdersID, "paid")
	response.OK(w, "", 1)
}

func (a *API) ChargingOrderCancel(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	orderID, err := parseInt64(r.PathValue("orderId"))
	if err != nil || orderID <= 0 {
		response.BizErr(w, "参数错误")
		return
	}
	if err := biz.CancelPendingCharging(a.DB, uid, orderID); err != nil {
		response.BizErr(w, "订单状态错误")
		return
	}
	response.OK(w, "订单已取消", 1)
}

func (a *API) RealTimeCharging(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	powerCut := false
	carID := r.PathValue("carId")
	cid, _ := parseInt64(carID)
	docs, err := a.DB.Find("ev_charging_order", bson.M{"car_id": cid, "user_id": uid, "order_type": 1}, bson.D{{Key: "order_id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		response.OK(w, "", nil)
		return
	}
	order := docs[0]
	oid := store.Int64(order, "order_id")
	pileID := store.Int64(order, "pile_id")
	qty := store.Float(order, "charged_quantity")
	dur := store.Float(order, "charging_duration")
	est := store.Float(order, "estimated_remaining_duration")
	if bt, ok := store.TimeVal(order, "begin_time"); ok {
		mins := time.Since(bt).Minutes()
		if mins < 0 {
			mins = 0
		}
		qty = a.sessionQuantity(pileID, cid, mins)
		dur = round2(mins)
		power, battery := a.chargeLimits(pileID, cid)
		st, _ := a.one("ev_station", bson.M{"station_id": store.Int64(order, "station_id")})
		qty, powerCut, _ = capChargeByBalance(qty, store.Float(st, "electricity_price"), bal)
		est = biz.RemainingChargeMinutes(qty, battery, power)
		if powerCut {
			est = 0
		}
	}
	st, _ := a.one("ev_station", bson.M{"station_id": store.Int64(order, "station_id")})
	estCost := round2(qty * (store.Float(st, "electricity_price") + 0.2))
	if estCost > bal {
		powerCut = true
	}
	response.OK(w, "", map[string]any{
		"homeChargingOrdersId": oid, "carId": cid, "homeChargingPileId": pileID,
		"beginTime": fmtDocTime(order, "begin_time"), "endTime": "",
		"chargedQuantity": qty, "chargingDuration": dur, "estimatedRemainingDuration": est,
		"powerCut": powerCut, "balance": bal,
	})
}

func (a *API) OrdersCheck(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	n := a.count("ev_charging_order", bson.M{"user_id": uid, "order_type": 1})
	response.OK(w, "", n > 0)
}

func parseInt64(s string) (int64, error) {
	var v int64
	_, err := fmt.Sscanf(s, "%d", &v)
	return v, err
}
