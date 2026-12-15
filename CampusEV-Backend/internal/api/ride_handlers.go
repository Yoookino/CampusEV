package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func (a *API) RideLimit(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	creditLim := 0
	if lim.CreditLimit > 0 {
		creditLim = lim.CreditLimit
	}
	periodLim := lim.PeriodLimit
	response.OK(w, "", map[string]any{
		"speedLimit": lim.SpeedLimit, "baseLimit": lim.BaseLimit,
		"licenseLimit": lim.LicenseLim, "creditLimit": creditLim, "periodLimit": periodLim, "periodName": lim.PeriodName,
	})
}

func (a *API) RideNearby(w http.ResponseWriter, r *http.Request) {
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
	stationID := r.URL.Query().Get("stationId")
	now := time.Now()
	q := `SELECT car_id,car_name,car_models,license_tag,status,current_station_id,plate_city,plate_nature,monthly_rent_price,condition_label,campus_id,rent_user_id,rent_expire_time FROM ev_vehicle WHERE status=1 AND plate_nature=1 AND campus_id=?`
	args := []any{campusID}
	if stationID != "" {
		q += " AND current_station_id=?"
		args = append(args, stationID)
	}
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, status, nature int
		var name, models, lic, pcity, cond string
		var cur sql.NullInt64
		var rentPrice float64
		var cid int64
		var rentUID sql.NullInt64
		var rentExp sql.NullTime
		_ = rows.Scan(&id, &name, &models, &lic, &status, &cur, &pcity, &nature, &rentPrice, &cond, &cid, &rentUID, &rentExp)
		if biz.IsVehicleRentedByOther(a.DB, int64(id), uid, now) {
			continue
		}
		var curV any = nil
		if cur.Valid {
			curV = cur.Int64
		}
		m := map[string]any{
			"carId": id, "carName": name, "carModels": models, "licenseTag": lic,
			"status": status, "currentStationId": curV,
		}
		for k, v := range a.vehicleV2Map(id, uid, pcity, nature, rentPrice, cond, cid, rentUID, rentExp) {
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
	var active int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_ride_order WHERE user_id=? AND status=1`, uid).Scan(&active)
	if active > 0 {
		response.BizErr(w, "您有进行中的骑行")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	var status, nature int
	var vCampus int64
	err := a.DB.QueryRow(`SELECT status, plate_nature, campus_id FROM ev_vehicle WHERE car_id=?`, body.CarID).Scan(&status, &nature, &vCampus)
	if err != nil || status != 1 || nature != 1 {
		response.BizErr(w, "车辆不可用")
		return
	}
	if vCampus != campusID {
		response.BizErr(w, "只能骑行当前校区的车辆")
		return
	}
	var stCampus int64
	err = a.DB.QueryRow(`SELECT campus_id FROM ev_station WHERE station_id=?`, body.StationID).Scan(&stCampus)
	if err != nil || stCampus != campusID {
		response.BizErr(w, "站点无效")
		return
	}
	now := time.Now()
	if biz.IsVehicleRentedByOther(a.DB, body.CarID, uid, now) {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	feeMode := "BALANCE"
	var userPassID sql.NullInt64
	if biz.UserEffectiveMonthlyRent(a.DB, uid, body.CarID, now) {
		feeMode = "RENT"
	} else if pid, ok := biz.SelectBestPass(a.DB, uid, now); ok {
		feeMode = "CARD"
		userPassID = sql.NullInt64{Int64: pid, Valid: true}
	} else {
		bal, _ := biz.WalletBalance(a.DB, uid)
		if bal < 3 {
			response.BizErr(w, "余额不足，请先充值")
			return
		}
	}
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	rno := fmt.Sprintf("RD%d%d", uid, now.UnixNano())
	bt := timefmt.Now()
	res, err := a.DB.Exec(`INSERT INTO ev_ride_order (ride_no,user_id,car_id,campus_id,start_station_id,start_time,status,fee_mode,user_pass_id,create_time) VALUES (?,?,?,?,?,?,1,?,?,?)`,
		rno, uid, body.CarID, campusID, body.StationID, bt, feeMode, userPassID, bt)
	if err != nil {
		response.BizErr(w, "开锁失败")
		return
	}
	rid, _ := res.LastInsertId()
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=2, current_station_id=NULL WHERE car_id=?`, body.CarID)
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
	biz.ProcessPendingAutoReviews(a.DB, uid)
	data, err := a.buildActiveRide(uid)
	if err != nil {
		response.OK(w, "", nil)
		return
	}
	response.OK(w, "", data)
}

func (a *API) buildActiveRide(uid int64) (map[string]any, error) {
	q := `SELECT r.ride_id,r.ride_no,r.car_id,v.car_name,v.license_tag,v.plate_city,v.plate_nature,s.station_name,r.start_time,r.duration_min,r.distance_km,r.amount,r.fee_mode,r.campus_id
		FROM ev_ride_order r JOIN ev_vehicle v ON r.car_id=v.car_id
		LEFT JOIN ev_station s ON r.start_station_id=s.station_id
		WHERE r.user_id=? AND r.status=1 ORDER BY r.ride_id DESC LIMIT 1`
	var rid, carID int64
	var rno, cname, lic, pcity string
	var nature int
	var stName string
	var start sql.NullTime
	var dur, dist, amt float64
	var feeMode string
	var campusID int64
	err := a.DB.QueryRow(q, uid).Scan(&rid, &rno, &carID, &cname, &lic, &pcity, &nature, &stName, &start, &dur, &dist, &amt, &feeMode, &campusID)
	if err != nil {
		return nil, err
	}
	mins := 0.0
	if start.Valid {
		mins = biz.Round2(time.Since(start.Time).Minutes())
		if mins < 0 {
			mins = 0
		}
		dur = mins
		dist = biz.Round2(mins * 0.25)
	}
	amt = 0.0
	powerCut := false
	bal, _ := biz.WalletBalance(a.DB, uid)
	if feeMode == "BALANCE" {
		amt = biz.CalcScanFee(mins)
		if amt > bal {
			powerCut = true
		}
	}
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	return map[string]any{
		"rideId": rid, "rideNo": rno, "carId": carID, "carName": cname, "licenseTag": lic,
		"plateCity": pcity, "plateNature": nature, "plateNatureLabel": labels.PlateNature(nature),
		"startStationName": stName, "startTime": timefmt.Format(start.Time),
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
	var start time.Time
	var carID, campusID int64
	var feeMode string
	var userPassID sql.NullInt64
	err := a.DB.QueryRow(`SELECT start_time,car_id,campus_id,fee_mode,user_pass_id FROM ev_ride_order WHERE ride_id=? AND user_id=? AND status=1`, body.RideID, uid).
		Scan(&start, &carID, &campusID, &feeMode, &userPassID)
	if err != nil {
		response.BizErr(w, "骑行订单不存在")
		return
	}
	var stCampus int64
	err = a.DB.QueryRow(`SELECT campus_id FROM ev_station WHERE station_id=?`, body.StationID).Scan(&stCampus)
	if err != nil || stCampus != campusID {
		response.BizErr(w, "不允许跨校区还车")
		return
	}
	mins := biz.Round2(time.Since(start).Minutes())
	if mins < 0 {
		mins = 0
	}
	dist := biz.Round2(mins * 0.25)
	baseFee := biz.CalcScanFee(mins)
	now := timefmt.Now()
	finalStatus := 2
	payMethod := "BALANCE"
	amount := baseFee
	paid := false
	actualFeeMode := feeMode

	nowT := time.Now()
	if feeMode == "RENT" && biz.UserEffectiveMonthlyRent(a.DB, uid, carID, nowT) {
		amount = 0
		payMethod = "RENT"
		finalStatus = 3
		paid = true
	} else if feeMode == "CARD" && userPassID.Valid {
		var rem, st int
		var exp time.Time
		err := a.DB.QueryRow(`SELECT remaining_count, status, expire_time FROM ev_user_pass WHERE id=?`, userPassID.Int64).Scan(&rem, &st, &exp)
		if err == nil && st == 1 && rem > 0 && exp.After(nowT) {
			rem--
			newSt := 1
			if rem == 0 {
				newSt = 2
			}
			_, _ = a.DB.Exec(`UPDATE ev_user_pass SET remaining_count=?, status=? WHERE id=?`, rem, newSt, userPassID.Int64)
			_, _ = a.DB.Exec(`INSERT INTO ev_pass_usage (user_id,user_pass_id,ride_id,used_at) VALUES (?,?,?,?)`, uid, userPassID.Int64, body.RideID, now)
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
			} else {
				finalStatus = 2
				amount = baseFee
			}
		} else {
			finalStatus = 2
			amount = baseFee
		}
	}
	var payTime sql.NullTime
	if finalStatus == 3 {
		payTime = sql.NullTime{Time: now, Valid: true}
	}
	_, _ = a.DB.Exec(`UPDATE ev_ride_order SET status=?,end_station_id=?,end_time=?,duration_min=?,distance_km=?,amount=?,payment_method=?,payment_time=?,fee_mode=? WHERE ride_id=?`,
		finalStatus, body.StationID, now, mins, dist, amount, payMethod, payTime, actualFeeMode, body.RideID)
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=1, current_station_id=? WHERE car_id=?`, body.StationID, carID)
	bal, _ := biz.WalletBalance(a.DB, uid)
	response.OK(w, "还车成功", map[string]any{
		"rideId": body.RideID, "amount": amount, "durationMin": mins, "distanceKm": dist,
		"paymentMethod": payMethod, "paymentMethodLabel": labels.PaymentMethodLabel(payMethod),
		"balance": bal, "paid": paid, "status": finalStatus,
	})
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
	var amount float64
	err := a.DB.QueryRow(`SELECT amount FROM ev_ride_order WHERE ride_id=? AND user_id=? AND status=2`, body.RideID, uid).Scan(&amount)
	if err != nil {
		response.BizErr(w, "订单状态错误")
		return
	}
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < amount {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	if err := biz.WalletDeduct(a.DB, uid, amount, "RIDE", body.RideID, "骑行订单支付"); err != nil {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := timefmt.Now()
	_, _ = a.DB.Exec(`UPDATE ev_ride_order SET status=3,payment_method='BALANCE',payment_time=? WHERE ride_id=?`, now, body.RideID)
	response.OK(w, "", 1)
}

func (a *API) RideOrders(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	q := `SELECT r.ride_id,r.ride_no,r.car_id,v.car_name,v.license_tag,v.plate_city,v.plate_nature,r.start_station_id,ss.station_name,r.end_station_id,es.station_name,
		r.start_time,r.end_time,r.duration_min,r.distance_km,r.amount,r.status,r.payment_method,r.fee_mode,r.create_time
		FROM ev_ride_order r
		JOIN ev_vehicle v ON r.car_id=v.car_id
		LEFT JOIN ev_station ss ON r.start_station_id=ss.station_id
		LEFT JOIN ev_station es ON r.end_station_id=es.station_id
		WHERE r.user_id=? ORDER BY r.ride_id DESC`
	rows, err := a.DB.Query(q, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var rid, carID, status int
		var nature int
		var rno, cname, lic, pcity, ssName, esName, payM, feeM string
		var ssID, esID sql.NullInt64
		var start, end, ct sql.NullTime
		var dur, dist, amt float64
		_ = rows.Scan(&rid, &rno, &carID, &cname, &lic, &pcity, &nature, &ssID, &ssName, &esID, &esName, &start, &end, &dur, &dist, &amt, &status, &payM, &feeM, &ct)
		list = append(list, map[string]any{
			"rideId": rid, "rideNo": rno, "carId": carID, "carName": cname, "licenseTag": lic,
			"plateCity": pcity, "plateNature": nature, "plateNatureLabel": labels.PlateNature(nature),
			"startStationId": ssID.Int64, "startStationName": ssName,
			"endStationId": esID.Int64, "endStationName": esName,
			"startTime": timefmt.Format(start.Time), "endTime": timefmt.Format(end.Time),
			"durationMin": dur, "distanceKm": dist, "amount": amt,
			"status": status, "statusLabel": labels.RideStatus(status), "createTime": timefmt.Format(ct.Time),
			"paymentMethod": payM, "paymentMethodLabel": labels.PaymentMethodLabel(payM),
			"feeMode": feeM, "feeModeLabel": labels.FeeModeLabel(feeM),
		})
	}
	response.OK(w, "", list)
}