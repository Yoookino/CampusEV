package admin

import (
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *Admin) ChargingOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电订单"
	d.Nav = "charging"
	d.ListURL = "/admin/charging-orders"
	d.NewURL = "/admin/charging-orders/new"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: chargingOrderTypeOpts()}}
	d.Headers = []string{"ID", "订单号", "用户", "车牌", "站点/桩", "电量", "时长", "金额", "状态", "锁定", "创建时间"}
	q := `SELECT o.order_id,o.order_no,u.phonenumber,v.license_tag,s.station_name,p.pile_no,o.charged_quantity,o.charging_duration,
		o.total_amount,o.order_type,o.create_time,
		(SELECT l.expire_at FROM ev_order_lock l WHERE l.order_type='charging' AND l.order_id=o.order_id AND l.status=1 ORDER BY l.id DESC LIMIT 1)
		FROM ev_charging_order o
		JOIN sys_user u ON o.user_id=u.user_id
		JOIN ev_vehicle v ON o.car_id=v.car_id
		JOIN ev_station s ON o.station_id=s.station_id
		JOIN ev_pile p ON o.pile_id=p.pile_id WHERE 1=1`
	var args []any
	if stF != "" {
		q += ` AND o.order_type=?`
		args = append(args, stF)
	}
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (o.order_no LIKE ? OR u.phonenumber LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY o.order_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, ot int
		var no, phone, lic, sn, pno string
		var qty, dur, amt float64
		var ct time.Time
		var lockExp sql.NullTime
		_ = rows.Scan(&id, &no, &phone, &lic, &sn, &pno, &qty, &dur, &amt, &ot, &ct, &lockExp)
		lockS := ""
		if lockExp.Valid {
			lockS = timefmt.Format(lockExp.Time)
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/charging-orders/detail?id=%d">详情</a>`, id)
		acts += fmt.Sprintf(`<a class="btn btn-sm" href="/admin/charging-orders/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/charging-orders/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(no), h(phone), h(lic), h(sn+"/"+pno),
				h(fmt.Sprintf("%.2f", qty)), h(fmt.Sprintf("%.2f", dur)), h(fmt.Sprintf("%.2f", amt)),
				h(labels.ChargingOrderType(ot)), h(lockS), h(timefmt.Format(ct)),
			},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	if len(d.Rows) == 0 {
		d.EmptyText = "暂无数据"
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) chargingOrderFormFields(id int) []FormField {
	vals := map[string]string{"order_type": "1"}
	if id > 0 {
		var bt, et, pt, ct sql.NullTime
		var no, payMeth, cancelR string
		var uid, cid, sid, pid, ot int
		var qty, dur, est, elec, svc, total, paid float64
		_ = a.DB.QueryRow(`SELECT order_no,user_id,car_id,station_id,pile_id,order_type,charged_quantity,charging_duration,
			estimated_remaining_duration,electricity_cost,service_fee,total_amount,payment_amount,payment_method,
			begin_time,end_time,payment_time,cancel_time,cancel_reason FROM ev_charging_order WHERE order_id=?`, id).Scan(
			&no, &uid, &cid, &sid, &pid, &ot, &qty, &dur, &est, &elec, &svc, &total, &paid, &payMeth,
			&bt, &et, &pt, &ct, &cancelR)
		vals["order_no"] = no
		vals["user_id"] = strconv.Itoa(uid)
		vals["car_id"] = strconv.Itoa(cid)
		vals["station_id"] = strconv.Itoa(sid)
		vals["pile_id"] = strconv.Itoa(pid)
		vals["order_type"] = strconv.Itoa(ot)
		vals["charged_quantity"] = fmt.Sprintf("%g", qty)
		vals["charging_duration"] = fmt.Sprintf("%g", dur)
		vals["estimated_remaining_duration"] = fmt.Sprintf("%g", est)
		vals["electricity_cost"] = fmt.Sprintf("%g", elec)
		vals["service_fee"] = fmt.Sprintf("%g", svc)
		vals["total_amount"] = fmt.Sprintf("%g", total)
		vals["payment_amount"] = fmt.Sprintf("%g", paid)
		vals["payment_method"] = payMeth
		vals["cancel_reason"] = cancelR
		vals["begin_time"] = dtLocal(bt.Time)
		vals["end_time"] = dtLocal(et.Time)
		vals["payment_time"] = dtLocal(pt.Time)
		vals["cancel_time"] = dtLocal(ct.Time)
		vals["id"] = strconv.Itoa(id)
	}
	return []FormField{
		ffHidden("id", vals["id"]),
		ff("order_no", "订单号(空则自动生成)", vals["order_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("station_id", "站点", vals["station_id"], a.selectStations()),
		ffSelect("pile_id", "充电桩", vals["pile_id"], a.selectPiles()),
		ffSelect("order_type", "状态", vals["order_type"], chargingOrderTypeOpts()),
		ff("charged_quantity", "电量", vals["charged_quantity"], "number", nil),
		ff("charging_duration", "时长", vals["charging_duration"], "number", nil),
		ff("estimated_remaining_duration", "预估剩余", vals["estimated_remaining_duration"], "number", nil),
		ff("electricity_cost", "电费", vals["electricity_cost"], "number", nil),
		ff("service_fee", "服务费", vals["service_fee"], "number", nil),
		ff("total_amount", "总额", vals["total_amount"], "number", nil),
		ff("payment_amount", "实付", vals["payment_amount"], "number", nil),
		ff("payment_method", "支付方式", vals["payment_method"], "text", nil),
		ff("begin_time", "开始", vals["begin_time"], "datetime-local", nil),
		ff("end_time", "结束", vals["end_time"], "datetime-local", nil),
		ff("payment_time", "支付时间", vals["payment_time"], "datetime-local", nil),
		ff("cancel_time", "取消时间", vals["cancel_time"], "datetime-local", nil),
		ff("cancel_reason", "取消原因", vals["cancel_reason"], "text", nil),
	}
}

func (a *Admin) ChargingOrderForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	title := "新增充电订单"
	if id > 0 {
		title = "编辑充电订单"
	}
	renderFormPage(a, w, r, "charging", title, "/admin/charging-orders", "/admin/charging-orders/save", a.chargingOrderFormFields(id))
}

func (a *Admin) ChargingOrderDetail(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	id := formInt(r.URL.Query().Get("id"), 0)
	d := a.base(sess)
	d.Title = "充电订单详情"
	d.Nav = "charging"
	d.ListURL = "/admin/charging-orders"
	a.applyFlash(&d, r)
	if id <= 0 {
		d.Message = "无效订单"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	var no, payMeth, cancelR string
	var uid, cid, sid, pid, ot int
	var qty, dur, est, elec, svc, total, paid float64
	var bt, et, pt, ct, created sql.NullTime
	err := a.DB.QueryRow(`SELECT order_no,user_id,car_id,station_id,pile_id,order_type,charged_quantity,charging_duration,
		estimated_remaining_duration,electricity_cost,service_fee,total_amount,payment_amount,payment_method,
		begin_time,end_time,payment_time,cancel_time,cancel_reason,create_time FROM ev_charging_order WHERE order_id=?`, id).Scan(
		&no, &uid, &cid, &sid, &pid, &ot, &qty, &dur, &est, &elec, &svc, &total, &paid, &payMeth,
		&bt, &et, &pt, &ct, &cancelR, &created)
	if err != nil {
		d.Message = "订单不存在"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	d.DetailRows = []DetailRow{
		{"订单号", no}, {"用户ID", strconv.Itoa(uid)}, {"车辆ID", strconv.Itoa(cid)},
		{"站点ID", strconv.Itoa(sid)}, {"桩ID", strconv.Itoa(pid)},
		{"状态", labels.ChargingOrderType(ot)},
		{"电量", fmt.Sprintf("%.2f", qty)}, {"时长", fmt.Sprintf("%.2f", dur)},
		{"电费", fmt.Sprintf("%.2f", elec)}, {"服务费", fmt.Sprintf("%.2f", svc)},
		{"总额", fmt.Sprintf("%.2f", total)}, {"实付", fmt.Sprintf("%.2f", paid)},
		{"支付方式", payMeth},
		{"开始", formatNullTime(bt)}, {"结束", formatNullTime(et)}, {"支付时间", formatNullTime(pt)},
		{"取消时间", formatNullTime(ct)}, {"取消原因", cancelR}, {"创建时间", formatNullTime(created)},
	}
	a.renderPage(w, "detail", d)
}

func formatNullTime(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return timefmt.Format(t.Time)
}

func (a *Admin) ChargingOrderSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	orderNo := strings.TrimSpace(r.FormValue("order_no"))
	if orderNo == "" {
		orderNo = fmt.Sprintf("CO%d", time.Now().UnixNano())
	}
	now := timefmt.Now()
	args := []any{
		orderNo, formInt64(r.FormValue("user_id")).Int64, formInt64(r.FormValue("car_id")).Int64,
		formInt64(r.FormValue("station_id")).Int64, formInt64(r.FormValue("pile_id")).Int64,
		formInt(r.FormValue("order_type"), 1),
		formFloat(r.FormValue("charged_quantity"), 0), formFloat(r.FormValue("charging_duration"), 0),
		formFloat(r.FormValue("estimated_remaining_duration"), 0), formFloat(r.FormValue("electricity_cost"), 0),
		formFloat(r.FormValue("service_fee"), 0), formFloat(r.FormValue("total_amount"), 0),
		formFloat(r.FormValue("payment_amount"), 0), r.FormValue("payment_method"),
		dtFromForm(r.FormValue("begin_time")), dtFromForm(r.FormValue("end_time")), dtFromForm(r.FormValue("payment_time")),
		dtFromForm(r.FormValue("cancel_time")), r.FormValue("cancel_reason"),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_charging_order (order_no,user_id,car_id,station_id,pile_id,order_type,charged_quantity,
			charging_duration,estimated_remaining_duration,electricity_cost,service_fee,total_amount,payment_amount,payment_method,
			begin_time,end_time,payment_time,cancel_time,cancel_reason,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_charging_order SET order_no=?,user_id=?,car_id=?,station_id=?,pile_id=?,order_type=?,
			charged_quantity=?,charging_duration=?,estimated_remaining_duration=?,electricity_cost=?,service_fee=?,total_amount=?,
			payment_amount=?,payment_method=?,begin_time=?,end_time=?,payment_time=?,cancel_time=?,cancel_reason=? WHERE order_id=?`,
			append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/charging-orders", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/charging-orders", "保存成功", true)
}

func (a *Admin) ChargingOrderDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.Exec(`DELETE FROM ev_charging_order WHERE order_id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/charging-orders", "删除失败："+err.Error(), false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		redirectList(w, r, "/admin/charging-orders", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/charging-orders", "已删除", true)
}

func (a *Admin) RideOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "骑行订单"
	d.Nav = "rides"
	d.ListURL = "/admin/ride-orders"
	d.NewURL = "/admin/ride-orders/new"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: rideStatusOpts()}}
	d.Headers = []string{"ID", "订单号", "用户", "车牌", "校区", "起点", "终点", "时长", "里程", "金额", "状态", "计费", "支付", "锁定", "开始"}
	q := `SELECT r.ride_id,r.ride_no,u.phonenumber,v.license_tag,c.name,
		COALESCE(ss.station_name,''),COALESCE(es.station_name,''),r.duration_min,r.distance_km,r.amount,r.status,r.fee_mode,r.payment_method,r.start_time,
		(SELECT l.expire_at FROM ev_order_lock l WHERE l.order_type='ride' AND l.order_id=r.ride_id AND l.status=1 ORDER BY l.id DESC LIMIT 1)
		FROM ev_ride_order r
		JOIN sys_user u ON r.user_id=u.user_id
		JOIN ev_vehicle v ON r.car_id=v.car_id
		LEFT JOIN ev_campus c ON r.campus_id=c.id
		LEFT JOIN ev_station ss ON r.start_station_id=ss.station_id
		LEFT JOIN ev_station es ON r.end_station_id=es.station_id WHERE 1=1`
	var args []any
	if stF != "" {
		q += ` AND r.status=?`
		args = append(args, stF)
	}
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (r.ride_no LIKE ? OR u.phonenumber LIKE ? OR v.license_tag LIKE ?)`
		args = append(args, like, like, like)
	}
	q += ` ORDER BY r.ride_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, st int
		var no, phone, lic, campus, start, end, fee, pay string
		var dur, dist, amt float64
		var stime sql.NullTime
		var lockExp sql.NullTime
		_ = rows.Scan(&id, &no, &phone, &lic, &campus, &start, &end, &dur, &dist, &amt, &st, &fee, &pay, &stime, &lockExp)
		lockS := ""
		if lockExp.Valid {
			lockS = timefmt.Format(lockExp.Time)
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/ride-orders/detail?id=%d">详情</a>`, id)
		acts += fmt.Sprintf(`<a class="btn btn-sm" href="/admin/ride-orders/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/ride-orders/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(no), h(phone), h(lic), h(campus), h(start), h(end),
				h(fmt.Sprintf("%.2f", dur)), h(fmt.Sprintf("%.2f", dist)), h(fmt.Sprintf("%.2f", amt)),
				h(labels.RideStatus(st)), h(labels.FeeModeLabel(fee)), h(pay), h(lockS), h(formatNullTime(stime)),
			},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	if len(d.Rows) == 0 {
		d.EmptyText = "暂无数据"
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) rideOrderFormFields(id int) []FormField {
	vals := map[string]string{"status": "1", "fee_mode": "BALANCE", "campus_id": "1"}
	if id > 0 {
		var stid, enid, pass sql.NullInt64
		var st, et, pt, ct sql.NullTime
		var no, fee, pay, cancelR string
		var uid, cid, campus, status int
		var dur, dist, amt float64
		_ = a.DB.QueryRow(`SELECT ride_no,user_id,car_id,campus_id,start_station_id,end_station_id,start_time,end_time,
			duration_min,distance_km,amount,status,fee_mode,payment_method,payment_time,user_pass_id,cancel_time,cancel_reason
			FROM ev_ride_order WHERE ride_id=?`, id).Scan(
			&no, &uid, &cid, &campus, &stid, &enid,
			&st, &et, &dur, &dist, &amt, &status, &fee,
			&pay, &pt, &pass, &ct, &cancelR)
		vals["ride_no"] = no
		vals["user_id"] = strconv.Itoa(uid)
		vals["car_id"] = strconv.Itoa(cid)
		vals["campus_id"] = strconv.Itoa(campus)
		vals["duration_min"] = fmt.Sprintf("%g", dur)
		vals["distance_km"] = fmt.Sprintf("%g", dist)
		vals["amount"] = fmt.Sprintf("%g", amt)
		vals["status"] = strconv.Itoa(status)
		vals["fee_mode"] = fee
		vals["payment_method"] = pay
		vals["cancel_reason"] = cancelR
		if stid.Valid {
			vals["start_station_id"] = strconv.FormatInt(stid.Int64, 10)
		}
		if enid.Valid {
			vals["end_station_id"] = strconv.FormatInt(enid.Int64, 10)
		}
		if pass.Valid {
			vals["user_pass_id"] = strconv.FormatInt(pass.Int64, 10)
		}
		vals["start_time"] = dtLocal(st.Time)
		vals["end_time"] = dtLocal(et.Time)
		vals["payment_time"] = dtLocal(pt.Time)
		vals["cancel_time"] = dtLocal(ct.Time)
		vals["id"] = strconv.Itoa(id)
	}
	return []FormField{
		ffHidden("id", vals["id"]),
		ff("ride_no", "订单号(空则自动)", vals["ride_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("campus_id", "校区", vals["campus_id"], a.selectCampuses()),
		ffSelect("start_station_id", "起点站", vals["start_station_id"], a.selectStations()),
		ffSelect("end_station_id", "终点站", vals["end_station_id"], a.selectStations()),
		ff("start_time", "开始", vals["start_time"], "datetime-local", nil),
		ff("end_time", "结束", vals["end_time"], "datetime-local", nil),
		ff("duration_min", "时长(分)", vals["duration_min"], "number", nil),
		ff("distance_km", "里程", vals["distance_km"], "number", nil),
		ff("amount", "金额", vals["amount"], "number", nil),
		ffSelect("status", "状态", vals["status"], rideStatusOpts()),
		ffSelect("fee_mode", "计费模式", vals["fee_mode"], feeModeOpts()),
		ff("payment_method", "支付方式", vals["payment_method"], "text", nil),
		ff("payment_time", "支付时间", vals["payment_time"], "datetime-local", nil),
		ff("user_pass_id", "次卡ID", vals["user_pass_id"], "number", nil),
		ff("cancel_time", "取消时间", vals["cancel_time"], "datetime-local", nil),
		ff("cancel_reason", "取消原因", vals["cancel_reason"], "text", nil),
	}
}

func (a *Admin) RideOrderForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	title := "新增骑行订单"
	if id > 0 {
		title = "编辑骑行订单"
	}
	renderFormPage(a, w, r, "rides", title, "/admin/ride-orders", "/admin/ride-orders/save", a.rideOrderFormFields(id))
}

func (a *Admin) RideOrderDetail(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	id := formInt(r.URL.Query().Get("id"), 0)
	d := a.base(sess)
	d.Title = "骑行订单详情"
	d.Nav = "rides"
	d.ListURL = "/admin/ride-orders"
	a.applyFlash(&d, r)
	if id <= 0 {
		a.renderPage(w, "detail", d)
		return
	}
	var no, fee, pay, cancelR string
	var uid, cid, campus, st, en int
	var pass sql.NullInt64
	var dur, dist, amt float64
	var status int
	var stime, etime, ptime, ctime, created sql.NullTime
	err := a.DB.QueryRow(`SELECT ride_no,user_id,car_id,campus_id,start_station_id,end_station_id,start_time,end_time,
		duration_min,distance_km,amount,status,fee_mode,payment_method,payment_time,user_pass_id,cancel_time,cancel_reason,create_time
		FROM ev_ride_order WHERE ride_id=?`, id).Scan(
		&no, &uid, &cid, &campus, &st, &en, &stime, &etime, &dur, &dist, &amt, &status, &fee, &pay, &ptime, &pass, &ctime, &cancelR, &created)
	if err != nil {
		d.Message = "订单不存在"
		d.MsgOK = false
		a.renderPage(w, "detail", d)
		return
	}
	passS := ""
	if pass.Valid {
		passS = strconv.FormatInt(pass.Int64, 10)
	}
	d.DetailRows = []DetailRow{
		{"订单号", no}, {"用户ID", strconv.Itoa(uid)}, {"车辆ID", strconv.Itoa(cid)}, {"校区ID", strconv.Itoa(campus)},
		{"起点站", strconv.Itoa(st)}, {"终点站", strconv.Itoa(en)},
		{"开始", formatNullTime(stime)}, {"结束", formatNullTime(etime)},
		{"时长", fmt.Sprintf("%.2f", dur)}, {"里程", fmt.Sprintf("%.2f", dist)}, {"金额", fmt.Sprintf("%.2f", amt)},
		{"状态", labels.RideStatus(status)}, {"计费", labels.FeeModeLabel(fee)}, {"支付", pay},
		{"支付时间", formatNullTime(ptime)}, {"次卡ID", passS},
		{"取消时间", formatNullTime(ctime)}, {"取消原因", cancelR}, {"创建", formatNullTime(created)},
	}
	a.renderPage(w, "detail", d)
}

func (a *Admin) RideOrderSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	rideNo := strings.TrimSpace(r.FormValue("ride_no"))
	if rideNo == "" {
		rideNo = fmt.Sprintf("RD%d", time.Now().UnixNano())
	}
	now := timefmt.Now()
	args := []any{
		rideNo, formInt64(r.FormValue("user_id")).Int64, formInt64(r.FormValue("car_id")).Int64,
		formInt(r.FormValue("campus_id"), 1), formInt64(r.FormValue("start_station_id")), formInt64(r.FormValue("end_station_id")),
		dtFromForm(r.FormValue("start_time")), dtFromForm(r.FormValue("end_time")),
		formFloat(r.FormValue("duration_min"), 0), formFloat(r.FormValue("distance_km"), 0), formFloat(r.FormValue("amount"), 0),
		formInt(r.FormValue("status"), 1), r.FormValue("fee_mode"), r.FormValue("payment_method"),
		dtFromForm(r.FormValue("payment_time")), formInt64(r.FormValue("user_pass_id")),
		dtFromForm(r.FormValue("cancel_time")), r.FormValue("cancel_reason"),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_ride_order (ride_no,user_id,car_id,campus_id,start_station_id,end_station_id,start_time,end_time,
			duration_min,distance_km,amount,status,fee_mode,payment_method,payment_time,user_pass_id,cancel_time,cancel_reason,create_time) VALUES (
			?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_ride_order SET ride_no=?,user_id=?,car_id=?,campus_id=?,start_station_id=?,end_station_id=?,
			start_time=?,end_time=?,duration_min=?,distance_km=?,amount=?,status=?,fee_mode=?,payment_method=?,payment_time=?,
			user_pass_id=?,cancel_time=?,cancel_reason=? WHERE ride_id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/ride-orders", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/ride-orders", "保存成功", true)
}

func (a *Admin) RideOrderDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.Exec(`DELETE FROM ev_ride_order WHERE ride_id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/ride-orders", "删除失败："+err.Error(), false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		redirectList(w, r, "/admin/ride-orders", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/ride-orders", "已删除", true)
}