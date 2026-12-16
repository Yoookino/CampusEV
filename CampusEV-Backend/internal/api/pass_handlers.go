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
	"time"
)

func (a *API) PassProducts(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = uid
	rows, err := a.DB.Query(`SELECT id,name,count,valid_days,price,description FROM ev_pass_product WHERE active=1 ORDER BY sort, id`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var cnt, days int
		var name, desc string
		var price float64
		_ = rows.Scan(&id, &name, &cnt, &days, &price, &desc)
		list = append(list, map[string]any{"id": id, "name": name, "count": cnt, "validDays": days, "price": price, "description": desc})
	}
	response.OK(w, "", list)
}

func (a *API) PassBuy(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		ProductID int64 `json:"productId"`
		Quantity  int   `json:"quantity"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Quantity < 1 {
		body.Quantity = 1
	}
	var name string
	var cnt, days int
	var price float64
	err := a.DB.QueryRow(`SELECT name,count,valid_days,price FROM ev_pass_product WHERE id=? AND active=1`, body.ProductID).
		Scan(&name, &cnt, &days, &price)
	if err != nil {
		response.BizErr(w, "产品不存在")
		return
	}
	total := biz.Round2(price * float64(body.Quantity))
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < total {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := time.Now().In(time.Local)
	expire := now.AddDate(0, 0, days)
	totalCnt := cnt * body.Quantity
	if err := biz.WalletDeduct(a.DB, uid, total, "PASS", body.ProductID, "购买卡券"); err != nil {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	res, err := a.DB.Exec(`INSERT INTO ev_user_pass (user_id,product_id,name,kind,total_count,remaining_count,start_time,expire_time,status,create_time) VALUES (?,?,?,1,?,?,?,?,1,?)`,
		uid, body.ProductID, name, totalCnt, totalCnt, now, expire, now)
	if err != nil {
		response.BizErr(w, "购买失败")
		return
	}
	pid, _ := res.LastInsertId()
	bal, _ = biz.WalletBalance(a.DB, uid)
	response.OK(w, "", map[string]any{"passId": pid, "name": name, "remainingCount": totalCnt, "expireTime": timefmt.Format(expire), "balance": bal})
}

func (a *API) PassMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now().In(time.Local)
	biz.ExpireLazyUserPasses(a.DB, uid, now)
	rows, err := a.DB.Query(`SELECT id,name,kind,vehicle_id,total_count,remaining_count,start_time,expire_time,status FROM ev_user_pass WHERE user_id=? ORDER BY id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var kind, status int
		var name string
		var vid sql.NullInt64
		var tc, rc int
		var st, exp time.Time
		_ = rows.Scan(&id, &name, &kind, &vid, &tc, &rc, &st, &exp, &status)
		var v any = nil
		if vid.Valid {
			v = vid.Int64
		}
		list = append(list, map[string]any{
			"passId": id, "name": name, "kind": kind, "kindLabel": labels.PassKind(kind),
			"vehicleId": v, "totalCount": tc, "remainingCount": rc,
			"startTime": timefmt.Format(st), "expireTime": timefmt.Format(exp),
			"status": status, "statusLabel": labels.PassStatus(status),
		})
	}
	response.OK(w, "", list)
}

func (a *API) RentMonthly(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		VehicleID int64 `json:"vehicleId"`
		Months    int   `json:"months"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Months < 1 {
		body.Months = 1
	}
	var nature, carStatus int
	var price float64
	var carName string
	var rentUID sql.NullInt64
	var rentExp sql.NullTime
	var carCampus int64
	err := a.DB.QueryRow(`SELECT plate_nature, monthly_rent_price, car_name, rent_user_id, rent_expire_time, status, campus_id FROM ev_vehicle WHERE car_id=?`, body.VehicleID).
		Scan(&nature, &price, &carName, &rentUID, &rentExp, &carStatus, &carCampus)
	if err != nil {
		response.BizErr(w, "车辆不存在")
		return
	}
	if nature != 1 {
		response.BizErr(w, "私人车辆不可月租")
		return
	}
	_, userCampus, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if carCampus != userCampus {
		response.BizErr(w, "只能月租当前校区的车辆")
		return
	}
	renewing := rentUID.Valid && rentUID.Int64 == uid && rentExp.Valid && rentExp.Time.After(time.Now())
	if !renewing && carStatus != 1 {
		response.BizErr(w, "车辆当前不可月租")
		return
	}
	if biz.HasActiveLock(a.DB, body.VehicleID) {
		response.BizErr(w, "车辆待支付锁定中，暂不可用")
		return
	}
	now := time.Now().In(time.Local)
	if biz.IsVehicleRentedByOther(a.DB, body.VehicleID, uid, now) {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	totalPrice := biz.Round2(price * float64(body.Months))
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < totalPrice {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	expire := now.AddDate(0, body.Months, 0)
	if rentUID.Valid && rentUID.Int64 == uid && rentExp.Valid && rentExp.Time.After(now) {
		expire = rentExp.Time.AddDate(0, body.Months, 0)
	}
	claim, err := a.DB.Exec(`UPDATE ev_vehicle SET rent_user_id=?, rent_expire_time=? WHERE car_id=? AND plate_nature=1 AND (rent_user_id IS NULL OR rent_expire_time IS NULL OR rent_expire_time<=? OR rent_user_id=?)`,
		uid, expire, body.VehicleID, now, uid)
	if err != nil {
		response.BizErr(w, "月租失败")
		return
	}
	if n, _ := claim.RowsAffected(); n == 0 {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	if err := biz.WalletDeduct(a.DB, uid, totalPrice, "RENT", body.VehicleID, fmt.Sprintf("月租·%s", carName)); err != nil {
		_, _ = a.DB.Exec(`UPDATE ev_vehicle SET rent_user_id=?, rent_expire_time=? WHERE car_id=? AND rent_user_id=?`, rentUID, rentExp, body.VehicleID, uid)
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	passName := fmt.Sprintf("月租·%s", carName)
	_, _ = a.DB.Exec(`INSERT INTO ev_user_pass (user_id,product_id,name,kind,vehicle_id,total_count,remaining_count,start_time,expire_time,status,create_time) VALUES (?,NULL,?,2,?,0,0,?,?,1,?)`,
		uid, passName, body.VehicleID, now, expire, now)
	bal, _ = biz.WalletBalance(a.DB, uid)
	response.OK(w, "", map[string]any{"price": totalPrice, "expireTime": timefmt.Format(expire), "balance": bal})
}
