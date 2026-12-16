package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"
)

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func (a *API) chargeLimits(pileID, carID int64) (float64, float64) {
	var rate int
	var capacity, battery float64
	_ = a.DB.QueryRow(`SELECT rate, capacity FROM ev_pile WHERE pile_id=?`, pileID).Scan(&rate, &capacity)
	_ = a.DB.QueryRow(`SELECT battery_capacity FROM ev_vehicle WHERE car_id=?`, carID).Scan(&battery)
	return biz.PilePowerKW(rate, capacity), biz.BatteryKWh(battery)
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
	q := `SELECT o.order_id,o.order_no,o.order_type,o.station_id,s.station_name,s.electricity_price,o.pile_id,p.pile_name,p.pile_no,
		p.rate,p.capacity,v.battery_capacity,
		o.car_id,v.license_tag,v.car_models,o.charged_quantity,o.charging_duration,o.estimated_remaining_duration,
		o.total_amount,o.electricity_cost,o.service_fee,o.payment_amount,o.begin_time,o.end_time,o.payment_method,o.payment_time,o.create_time
		FROM ev_charging_order o
		JOIN ev_station s ON o.station_id=s.station_id
		JOIN ev_pile p ON o.pile_id=p.pile_id
		JOIN ev_vehicle v ON o.car_id=v.car_id
		WHERE o.user_id=? ORDER BY o.order_id DESC`
	rows, err := a.DB.Query(q, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []map[string]any{}
	now := time.Now()
	for rows.Next() {
		var oid, otype, sid, pid, carID, rate int
		var ono, stName, pName, pNo, lic, models, payM string
		var qty, dur, est, total, elec, svc, paid, capacity, battery, price float64
		var bt, et, pt, ct sql.NullTime
		if err := rows.Scan(&oid, &ono, &otype, &sid, &stName, &price, &pid, &pName, &pNo, &rate, &capacity, &battery, &carID, &lic, &models,
			&qty, &dur, &est, &total, &elec, &svc, &paid, &bt, &et, &payM, &pt, &ct); err != nil {
			continue
		}
		if otype == 1 && bt.Valid {
			mins := now.Sub(bt.Time).Minutes()
			if mins < 0 {
				mins = 0
			}
			power := biz.PilePowerKW(rate, capacity)
			qty = biz.SessionKWh(mins, power, battery)
			dur = round2(mins)
			est = biz.RemainingChargeMinutes(qty, battery, power)
			bal, _ := biz.WalletBalance(a.DB, uid)
			qty, _, _ = capChargeByBalance(qty, price, bal)
			elec = round2(qty * price)
			svc = round2(qty * 0.2)
			total = round2(elec + svc)
		}
		pending := 0.0
		if otype == 2 {
			pending = total
		}
		item := map[string]any{
			"chargingOrdersId": oid, "chargingOrdersNo": ono, "chargingOrdersType": otype,
			"chargingOrdersTypeLable": labels.ChargingOrderType(otype),
			"chargingStationId":       sid, "chargingStationName": stName,
			"chargingPileId": pid, "chargingPileName": pName, "chargingPileNo": pNo,
			"carId": carID, "licenseTag": lic, "carModels": models,
			"chargedQuantity": qty, "chargingDuration": dur, "estimatedRemainingDuration": est,
			"totalOrderAmount": total, "electricityCost": elec, "serviceFee": svc,
			"paymentAmount": paid, "pendingPaymentAmount": pending, "paidAmount": paid, "actualPaymentAmount": paid,
			"beginTime": timefmt.Format(bt.Time), "endTime": timefmt.Format(et.Time),
			"paymentMethod": payM, "paymentTime": timefmt.Format(pt.Time), "createTime": timefmt.Format(ct.Time),
		}
		if locked, exp := biz.LockFieldsForOrder(a.DB, "charging", int64(oid)); locked {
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
	var active int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE user_id=? AND order_type=1`, uid).Scan(&active)
	if active > 0 {
		response.BizErr(w, "您有进行中的充电订单")
		return
	}
	var state int
	var pileStation int64
	err := a.DB.QueryRow(`SELECT pile_state, station_id FROM ev_pile WHERE pile_id=?`, body.ChargingPileID).Scan(&state, &pileStation)
	if err != nil || state != 3 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	if body.ChargingStationID > 0 && pileStation != body.ChargingStationID {
		response.BizErr(w, "充电桩与充电站不匹配")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	var carStatus int
	var carCampus int64
	err = a.DB.QueryRow(`SELECT status, campus_id FROM ev_vehicle WHERE car_id=?`, body.CarID).Scan(&carStatus, &carCampus)
	if err != nil {
		response.BizErr(w, "车辆不存在")
		return
	}
	if carStatus != 1 {
		response.BizErr(w, "车辆不可用")
		return
	}
	if carCampus != campusID {
		response.BizErr(w, "只能使用当前校区的车辆")
		return
	}
	var stationCampus int64
	if err := a.DB.QueryRow(`SELECT campus_id FROM ev_station WHERE station_id=?`, pileStation).Scan(&stationCampus); err != nil || stationCampus != campusID {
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
	pileClaim, err := a.DB.Exec(`UPDATE ev_pile SET pile_state=2 WHERE pile_id=? AND pile_state=3`, body.ChargingPileID)
	if err != nil {
		response.BizErr(w, "充电桩不可用")
		return
	}
	if n, _ := pileClaim.RowsAffected(); n == 0 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	carClaim, err := a.DB.Exec(`UPDATE ev_vehicle SET status=3 WHERE car_id=? AND status=1`, body.CarID)
	if err != nil {
		_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=3 WHERE pile_id=? AND pile_state=2`, body.ChargingPileID)
		response.BizErr(w, "车辆不可用")
		return
	}
	if n, _ := carClaim.RowsAffected(); n == 0 {
		_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=3 WHERE pile_id=? AND pile_state=2`, body.ChargingPileID)
		response.BizErr(w, "车辆不可用")
		return
	}
	now := timefmt.Now()
	ono := fmt.Sprintf("CO%d%d", uid, time.Now().UnixNano())
	res, err := a.DB.Exec(`INSERT INTO ev_charging_order (order_no,user_id,car_id,station_id,pile_id,order_type,begin_time,create_time) VALUES (?,?,?,?,?,1,?,?)`,
		ono, uid, body.CarID, pileStation, body.ChargingPileID, now, now)
	if err != nil {
		_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=3 WHERE pile_id=?`, body.ChargingPileID)
		_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=1 WHERE car_id=?`, body.CarID)
		response.BizErr(w, "创建订单失败")
		return
	}
	id, _ := res.LastInsertId()
	response.OK(w, "", id)
}

func (a *API) OrdersEnd(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body chargeBody
	_ = json.NewDecoder(r.Body).Decode(&body)
	var oid, pileID, carID, stationID int64
	var bt time.Time
	q := `SELECT order_id,pile_id,car_id,station_id,begin_time FROM ev_charging_order WHERE user_id=? AND order_type=1`
	args := []any{uid}
	if body.CarID > 0 {
		q += ` AND car_id=?`
		args = append(args, body.CarID)
	}
	if body.ChargingPileID > 0 {
		q += ` AND pile_id=?`
		args = append(args, body.ChargingPileID)
	}
	q += ` ORDER BY order_id DESC LIMIT 1`
	err := a.DB.QueryRow(q, args...).Scan(&oid, &pileID, &carID, &stationID, &bt)
	if err != nil {
		response.BizErr(w, "没有进行中的订单")
		return
	}
	mins := time.Since(bt).Minutes()
	if mins < 0 {
		mins = 0
	}
	qty := a.sessionQuantity(pileID, carID, mins)
	var price float64
	_ = a.DB.QueryRow(`SELECT electricity_price FROM ev_station WHERE station_id=?`, stationID).Scan(&price)
	bal, _ := biz.WalletBalance(a.DB, uid)
	qty, _, _ = capChargeByBalance(qty, price, bal)
	elec := round2(qty * price)
	svc := round2(qty * 0.2)
	total := round2(elec + svc)
	now := timefmt.Now()
	endRes, err := a.DB.Exec(`UPDATE ev_charging_order SET order_type=2, charged_quantity=?, charging_duration=?, electricity_cost=?, service_fee=?, total_amount=?, end_time=? WHERE order_id=? AND order_type=1`,
		qty, round2(mins), elec, svc, total, now, oid)
	if err != nil {
		response.BizErr(w, "结束充电失败")
		return
	}
	if n, _ := endRes.RowsAffected(); n == 0 {
		response.BizErr(w, "没有进行中的订单")
		return
	}
	_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=3 WHERE pile_id=?`, pileID)
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=1 WHERE car_id=?`, carID)
	if qty > 0 {
		socAdd := int(qty / biz.BatteryKWh(0) * 100)
		_, _ = a.DB.Exec(`UPDATE ev_battery SET soc=LEAST(100, soc+?) WHERE vehicle_id=?`, socAdd, carID)
		_, _ = a.DB.Exec(`UPDATE ev_vehicle SET battery_soc=LEAST(100, battery_soc+?) WHERE car_id=?`, socAdd, carID)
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
	var total float64
	err := a.DB.QueryRow(`SELECT total_amount FROM ev_charging_order WHERE order_id=? AND user_id=? AND order_type=2`, body.ChargingOrdersID, uid).Scan(&total)
	if err != nil {
		response.BizErr(w, "订单不存在或状态错误")
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < total {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	res, err := a.DB.Exec(`UPDATE ev_charging_order SET order_type=3, payment_method='BALANCE', payment_time=?, payment_amount=? WHERE order_id=? AND user_id=? AND order_type=2`,
		now, total, body.ChargingOrdersID, uid)
	if err != nil {
		response.BizErr(w, "支付失败")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		response.BizErr(w, "订单不存在或状态错误")
		return
	}
	if err := biz.WalletDeduct(a.DB, uid, total, "CHARGING", body.ChargingOrdersID, "充电订单支付"); err != nil {
		_, _ = a.DB.Exec(`UPDATE ev_charging_order SET order_type=2, payment_method='', payment_time=NULL, payment_amount=0 WHERE order_id=? AND user_id=? AND order_type=3`, body.ChargingOrdersID, uid)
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
	var oid, pileID int64
	var bt sql.NullTime
	var qty, dur, est float64
	err := a.DB.QueryRow(`SELECT order_id,pile_id,begin_time,charged_quantity,charging_duration,estimated_remaining_duration FROM ev_charging_order WHERE car_id=? AND user_id=? AND order_type=1 ORDER BY order_id DESC LIMIT 1`, carID, uid).
		Scan(&oid, &pileID, &bt, &qty, &dur, &est)
	if err != nil {
		response.OK(w, "", nil)
		return
	}
	if bt.Valid {
		mins := time.Since(bt.Time).Minutes()
		if mins < 0 {
			mins = 0
		}
		var carIDNum int64
		_ = a.DB.QueryRow(`SELECT car_id FROM ev_charging_order WHERE order_id=?`, oid).Scan(&carIDNum)
		qty = a.sessionQuantity(pileID, carIDNum, mins)
		dur = round2(mins)
		power, battery := a.chargeLimits(pileID, carIDNum)
		var priceNow float64
		_ = a.DB.QueryRow(`SELECT s.electricity_price FROM ev_charging_order o JOIN ev_station s ON o.station_id=s.station_id WHERE o.order_id=?`, oid).Scan(&priceNow)
		qty, powerCut, _ = capChargeByBalance(qty, priceNow, bal)
		est = biz.RemainingChargeMinutes(qty, battery, power)
		if powerCut {
			est = 0
		}
	}
	var price float64
	_ = a.DB.QueryRow(`SELECT s.electricity_price FROM ev_charging_order o JOIN ev_station s ON o.station_id=s.station_id WHERE o.order_id=?`, oid).Scan(&price)
	estCost := round2(qty * (price + 0.2))
	if estCost > bal {
		powerCut = true
	}
	cid, _ := parseInt64(carID)
	response.OK(w, "", map[string]any{
		"homeChargingOrdersId": oid, "carId": cid, "homeChargingPileId": pileID,
		"beginTime": timefmt.Format(bt.Time), "endTime": "",
		"chargedQuantity": qty, "chargingDuration": dur, "estimatedRemainingDuration": est,
		"powerCut": powerCut, "balance": bal,
	})
}

func (a *API) OrdersCheck(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var n int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE user_id=? AND order_type=1`, uid).Scan(&n)
	response.OK(w, "", n > 0)
}

func parseInt64(s string) (int64, error) {
	var v int64
	_, err := fmt.Sscanf(s, "%d", &v)
	return v, err
}
