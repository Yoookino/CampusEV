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

func (a *API) orderMap(uid int64) ([]map[string]any, error) {
	q := `SELECT o.order_id,o.order_no,o.order_type,o.station_id,s.station_name,o.pile_id,p.pile_name,p.pile_no,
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
		var oid, otype, sid, pid, carID int
		var ono, stName, pName, pNo, lic, models, payM string
		var qty, dur, est, total, elec, svc, paid float64
		var bt, et, pt, ct sql.NullTime
		if err := rows.Scan(&oid, &ono, &otype, &sid, &stName, &pid, &pName, &pNo, &carID, &lic, &models,
			&qty, &dur, &est, &total, &elec, &svc, &paid, &bt, &et, &payM, &pt, &ct); err != nil {
			continue
		}
		if otype == 1 && bt.Valid {
			mins := now.Sub(bt.Time).Minutes()
			if mins < 0 {
				mins = 0
			}
			qty = round2(mins * 0.6)
			dur = round2(mins)
			est = round2(math.Max(0, 60-mins))
		}
		pending := 0.0
		if otype == 2 {
			pending = total
		}
		list = append(list, map[string]any{
			"chargingOrdersId": oid, "chargingOrdersNo": ono, "chargingOrdersType": otype,
			"chargingOrdersTypeLable": labels.ChargingOrderType(otype),
			"chargingStationId": sid, "chargingStationName": stName,
			"chargingPileId": pid, "chargingPileName": pName, "chargingPileNo": pNo,
			"carId": carID, "licenseTag": lic, "carModels": models,
			"chargedQuantity": qty, "chargingDuration": dur, "estimatedRemainingDuration": est,
			"totalOrderAmount": total, "electricityCost": elec, "serviceFee": svc,
			"paymentAmount": paid, "pendingPaymentAmount": pending, "paidAmount": paid, "actualPaymentAmount": paid,
			"beginTime": timefmt.Format(bt.Time), "endTime": timefmt.Format(et.Time),
			"paymentMethod": payM, "paymentTime": timefmt.Format(pt.Time), "createTime": timefmt.Format(ct.Time),
		})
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
	err := a.DB.QueryRow(`SELECT pile_state FROM ev_pile WHERE pile_id=?`, body.ChargingPileID).Scan(&state)
	if err != nil || state == 1 {
		response.BizErr(w, "充电桩不可用")
		return
	}
	var carExists int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE car_id=?`, body.CarID).Scan(&carExists)
	if carExists == 0 {
		response.BizErr(w, "车辆不存在")
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal <= 0 {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	ono := fmt.Sprintf("CO%d%d", uid, time.Now().UnixNano())
	res, err := a.DB.Exec(`INSERT INTO ev_charging_order (order_no,user_id,car_id,station_id,pile_id,order_type,begin_time,create_time) VALUES (?,?,?,?,?,1,?,?)`,
		ono, uid, body.CarID, body.ChargingStationID, body.ChargingPileID, now, now)
	if err != nil {
		response.BizErr(w, "创建订单失败")
		return
	}
	id, _ := res.LastInsertId()
	_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=2 WHERE pile_id=?`, body.ChargingPileID)
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=3 WHERE car_id=?`, body.CarID)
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
	err := a.DB.QueryRow(`SELECT order_id,pile_id,car_id,station_id,begin_time FROM ev_charging_order WHERE user_id=? AND order_type=1 ORDER BY order_id DESC LIMIT 1`, uid).
		Scan(&oid, &pileID, &carID, &stationID, &bt)
	if err != nil {
		response.BizErr(w, "没有进行中的订单")
		return
	}
	mins := time.Since(bt).Minutes()
	if mins < 0 {
		mins = 0
	}
	qty := round2(mins * 0.6)
	var price float64
	_ = a.DB.QueryRow(`SELECT electricity_price FROM ev_station WHERE station_id=?`, stationID).Scan(&price)
	elec := round2(qty * price)
	svc := round2(qty * 0.2)
	total := round2(elec + svc)
	now := timefmt.Now()
	_, _ = a.DB.Exec(`UPDATE ev_charging_order SET order_type=2, charged_quantity=?, charging_duration=?, electricity_cost=?, service_fee=?, total_amount=?, end_time=? WHERE order_id=?`,
		qty, round2(mins), elec, svc, total, now, oid)
	_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=3 WHERE pile_id=?`, pileID)
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=1 WHERE car_id=?`, carID)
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
	if err := biz.WalletDeduct(a.DB, uid, total, "CHARGING", body.ChargingOrdersID, "充电订单支付"); err != nil {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	_, _ = a.DB.Exec(`UPDATE ev_charging_order SET order_type=3, payment_method='BALANCE', payment_time=?, payment_amount=? WHERE order_id=?`,
		now, total, body.ChargingOrdersID)
	response.OK(w, "", 1)
}

func (a *API) RealTimeCharging(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.userID(r)
	var bal float64
	powerCut := false
	if ok {
		bal, _ = biz.WalletBalance(a.DB, uid)
	}
	carID := r.PathValue("carId")
	var oid, pileID int64
	var bt sql.NullTime
	var qty, dur, est float64
	err := a.DB.QueryRow(`SELECT order_id,pile_id,begin_time,charged_quantity,charging_duration,estimated_remaining_duration FROM ev_charging_order WHERE car_id=? AND order_type=1 ORDER BY order_id DESC LIMIT 1`, carID).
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
		qty = round2(mins * 0.6)
		dur = round2(mins)
		est = round2(math.Max(0, 60-mins))
	}
	var price float64
	_ = a.DB.QueryRow(`SELECT s.electricity_price FROM ev_charging_order o JOIN ev_station s ON o.station_id=s.station_id WHERE o.order_id=?`, oid).Scan(&price)
	estCost := round2(qty * (price + 0.2))
	if ok && estCost > bal {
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