package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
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

func sessionQuantityFromSnapshots(pile, car bson.M, minutes float64) float64 {
	power := biz.PilePowerKW(int(store.Int64(pile, "rate")), store.Float(pile, "capacity"))
	battery := biz.BatteryKWh(store.Float(car, "battery_capacity"))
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
	locks := a.activeLockMap(uid)
	for _, o := range docs {
		st := store.Sub(o, "station")
		pile := store.Sub(o, "pile")
		car := store.Sub(o, "car")
		otype := int(store.Int64(o, "order_type"))
		qty := store.Float(o, "charged_quantity")
		dur := store.Float(o, "charging_duration")
		est := store.Float(o, "estimated_remaining_duration")
		total := biz.Yuan(o, "total_amount")
		elec := biz.Yuan(o, "electricity_cost")
		svc := biz.Yuan(o, "service_fee")
		paid := biz.Yuan(o, "payment_amount")
		price := biz.DocPrice(st, "electricity_price")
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
				elec, svc, total = biz.ChargeFee(qty, price)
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
		if exp, ok := locks[lockKey("charging", store.Int64(o, "order_id"))]; ok {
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
	st, pile, err := store.FindPile(a.DB, body.ChargingPileID)
	if err != nil || pile == nil || store.Int64(pile, "pile_state") != 3 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	pileStation := store.Int64(pile, "station_id")
	if pileStation == 0 {
		pileStation = store.Int64(st, "station_id")
	}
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
	if store.Int64(st, "campus_id") != campusID {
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
	ono := fmt.Sprintf("CO%d%d", uid, time.Now().UnixNano())
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	id, err := biz.StartCharging(a.DB, biz.ChargeStartInput{
		UID: uid, CarID: body.CarID, PileID: body.ChargingPileID, StationID: pileStation,
		OrderNo: ono, User: user, Car: car, Station: st, Pile: pile,
	})
	if err != nil {
		msg := err.Error()
		if msg == "您有进行中的充电订单" || msg == "充电桩不可用" || msg == "车辆不可用" {
			response.BizErr(w, msg)
			return
		}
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
	pile := store.Sub(order, "pile")
	station := store.Sub(order, "station")
	car := store.Sub(order, "car")
	if pile == nil {
		_, pile, _ = store.FindPile(a.DB, pileID)
	}
	if station == nil {
		station, _ = a.one("ev_station", bson.M{"station_id": stationID})
	}
	if car == nil {
		car, _ = a.one("ev_vehicle", bson.M{"car_id": carID})
	}
	qty := sessionQuantityFromSnapshots(pile, car, mins)
	price := biz.DocPrice(station, "electricity_price")
	bal, _ := biz.WalletBalance(a.DB, uid)
	qty, _, _ = capChargeByBalance(qty, price, bal)
	elecFen, svcFen, totalFen := biz.ChargeFeeFen(qty, price)
	if err := biz.EndCharging(a.DB, biz.ChargeEndInput{
		UID: uid, OrderID: oid, PileID: pileID, CarID: carID,
		Qty: qty, Mins: round2(mins), ElecFen: elecFen, SvcFen: svcFen, TotalFen: totalFen,
	}); err != nil {
		response.BizErr(w, "没有进行中的订单")
		return
	}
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
	if _, found := a.one("ev_charging_order", bson.M{"order_id": body.ChargingOrdersID, "user_id": uid, "order_type": 2}); !found {
		response.BizErr(w, "订单不存在或状态错误")
		return
	}
	if err := biz.PayCharging(a.DB, uid, body.ChargingOrdersID); err != nil {
		response.BizErr(w, err.Error())
		return
	}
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
	pile := store.Sub(order, "pile")
	station := store.Sub(order, "station")
	car := store.Sub(order, "car")
	price := biz.DocPrice(station, "electricity_price")
	if pile == nil || station == nil || car == nil {
		st, p, _ := store.FindPile(a.DB, pileID)
		if pile == nil {
			pile = p
		}
		if station == nil {
			station = st
			if station != nil {
				price = biz.DocPrice(station, "electricity_price")
			}
		}
		if car == nil {
			car, _ = a.one("ev_vehicle", bson.M{"car_id": cid})
		}
	}
	power := biz.PilePowerKW(int(store.Int64(pile, "rate")), store.Float(pile, "capacity"))
	battery := store.Float(car, "battery_capacity")
	qty := store.Float(order, "charged_quantity")
	dur := store.Float(order, "charging_duration")
	est := store.Float(order, "estimated_remaining_duration")
	if bt, ok := store.TimeVal(order, "begin_time"); ok {
		mins := time.Since(bt).Minutes()
		if mins < 0 {
			mins = 0
		}
		qty = biz.SessionKWh(mins, power, battery)
		dur = round2(mins)
		qty, powerCut, _ = capChargeByBalance(qty, price, bal)
		est = biz.RemainingChargeMinutes(qty, battery, power)
		if powerCut {
			est = 0
		}
	}
	estCost := round2(qty * (price + 0.2))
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
