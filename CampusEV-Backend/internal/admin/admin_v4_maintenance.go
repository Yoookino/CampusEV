package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *Admin) Maintenance(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "维保预约"
	d.Nav = "maint"
	d.ListURL = "/admin/maintenance"
	d.NewURL = "/admin/maintenance/new"
	d.Q = r.URL.Query().Get("q")
	stF := r.URL.Query().Get("status")
	d.Filters = []FilterField{{Name: "status", Label: "状态", Value: stF, Type: "select", Options: maintStatusOpts()}}
	d.Headers = []string{"ID", "预约号", "用户", "车牌", "服务站", "联系人", "电话", "预约时间", "状态", "金额"}
	d.Body = template.HTML(`<p><a href="/admin/maintenance-stations">维保服务站</a> · <a href="/admin/maintenance-plans">维保方案</a></p>`)
	q := `SELECT a.id,a.appoint_no,u.phonenumber,v.license_tag,a.station_name,a.customer_name,a.customer_phone,a.maintenance_time,a.status,a.total_price
		FROM ev_maintenance_appointment a
		JOIN sys_user u ON a.user_id=u.user_id
		JOIN ev_vehicle v ON a.car_id=v.car_id WHERE 1=1`
	var args []any
	if stF != "" {
		q += ` AND a.status=?`
		args = append(args, stF)
	}
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (a.appoint_no LIKE ? OR u.phonenumber LIKE ? OR v.license_tag LIKE ?)`
		args = append(args, like, like, like)
	}
	q += ` ORDER BY a.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, st int
		var no, phone, lic, sn, cust, cphone string
		var mt sql.NullTime
		var price float64
		_ = rows.Scan(&id, &no, &phone, &lic, &sn, &cust, &cphone, &mt, &st, &price)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance/delete", "id", strconv.Itoa(id))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/maintenance/status"><input type="hidden" name="id" value="%d">
			<select name="status">%s</select><button class="btn btn-sm">改状态</button></form>`, id, maintStatusSelectHTML())
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(no), h(phone), h(lic), h(sn), h(cust), h(cphone),
				h(formatNullTime(mt)), h(maintStatusLabel(st)), h(fmt.Sprintf("%.2f", price)),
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

func maintStatusSelectHTML() string {
	var b strings.Builder
	for _, o := range maintStatusOpts() {
		b.WriteString(fmt.Sprintf(`<option value="%s">%s</option>`, esc(o.Value), esc(o.Label)))
	}
	return b.String()
}

func (a *Admin) MaintAppointForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"status": "0"}
	if id > 0 {
		var mt sql.NullTime
		var no, sn, cust, cphone string
		var uid, cid, sid, st int
		var price float64
		_ = a.DB.QueryRow(`SELECT appoint_no,user_id,car_id,station_id,station_name,customer_name,customer_phone,maintenance_time,status,total_price
			FROM ev_maintenance_appointment WHERE id=?`, id).Scan(
			&no, &uid, &cid, &sid, &sn, &cust, &cphone, &mt, &st, &price)
		vals["appoint_no"] = no
		vals["user_id"] = strconv.Itoa(uid)
		vals["car_id"] = strconv.Itoa(cid)
		vals["station_id"] = strconv.Itoa(sid)
		vals["station_name"] = sn
		vals["customer_name"] = cust
		vals["customer_phone"] = cphone
		vals["status"] = strconv.Itoa(st)
		vals["total_price"] = fmt.Sprintf("%.2f", price)
		vals["maintenance_time"] = dtLocal(mt.Time)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增维保预约"
	if id > 0 {
		title = "编辑维保预约"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("appoint_no", "预约号(空则自动)", vals["appoint_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("station_id", "服务站", vals["station_id"], a.selectMaintStations()),
		ff("station_name", "服务站名称", vals["station_name"], "text", nil),
		ff("customer_name", "联系人", vals["customer_name"], "text", nil),
		ff("customer_phone", "电话", vals["customer_phone"], "text", nil),
		ff("maintenance_time", "预约时间", vals["maintenance_time"], "datetime-local", nil),
		ffSelect("status", "状态", vals["status"], maintStatusOpts()),
		ff("total_price", "金额", vals["total_price"], "number", nil),
	}
	renderFormPage(a, w, r, "maint", title, "/admin/maintenance", "/admin/maintenance/save", fields)
}

func (a *Admin) MaintAppointSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	no := strings.TrimSpace(r.FormValue("appoint_no"))
	if no == "" {
		no = fmt.Sprintf("MA%d", time.Now().UnixNano())
	}
	now := timefmt.Now()
	args := []any{
		no, formInt64(r.FormValue("user_id")).Int64, formInt64(r.FormValue("car_id")).Int64,
		formInt64(r.FormValue("station_id")).Int64, r.FormValue("station_name"), r.FormValue("customer_name"),
		r.FormValue("customer_phone"), dtFromForm(r.FormValue("maintenance_time")), formInt(r.FormValue("status"), 0),
		formFloat(r.FormValue("total_price"), 0),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_maintenance_appointment (appoint_no,user_id,car_id,station_id,station_name,customer_name,customer_phone,maintenance_time,status,total_price,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_maintenance_appointment SET appoint_no=?,user_id=?,car_id=?,station_id=?,station_name=?,customer_name=?,customer_phone=?,maintenance_time=?,status=?,total_price=? WHERE id=?`,
			append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/maintenance", "保存失败："+err.Error(), false)
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, formInt64(r.FormValue("car_id")).Int64)
	redirectList(w, r, "/admin/maintenance", "保存成功", true)
}

func (a *Admin) MaintAppointDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.Exec(`DELETE FROM ev_maintenance_appointment WHERE id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/maintenance", "删除失败", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		redirectList(w, r, "/admin/maintenance", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/maintenance", "已删除", true)
}

func (a *Admin) MaintStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, err := a.DB.Exec(`UPDATE ev_maintenance_appointment SET status=? WHERE id=?`, r.FormValue("status"), r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/maintenance", "更新失败", false)
		return
	}
	var carID int64
	_ = a.DB.QueryRow(`SELECT car_id FROM ev_maintenance_appointment WHERE id=?`, r.FormValue("id")).Scan(&carID)
	if carID > 0 {
		biz.SyncVehicleOpsStatus(a.DB, carID)
	}
	redirectList(w, r, "/admin/maintenance", "状态已更新", true)
}

func (a *Admin) MaintStationList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "维保服务站"
	d.Nav = "maint-stations"
	d.ListURL = "/admin/maintenance-stations"
	d.NewURL = "/admin/maintenance-stations/new"
	d.Headers = []string{"ID", "名称", "城市", "地址", "电话"}
	rows, _ := a.DB.Query(`SELECT id,service_station_name,city,address,phone FROM ev_maintenance_station ORDER BY id DESC LIMIT 200`)
	for rows.Next() {
		var id int
		var name, city, addr, phone string
		_ = rows.Scan(&id, &name, &city, &addr, &phone)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance-stations/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance-stations/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(name), h(city), h(addr), h(phone)},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) MaintStationForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		var name, city, addr, phone string
		_ = a.DB.QueryRow(`SELECT service_station_name,city,address,phone FROM ev_maintenance_station WHERE id=?`, id).
			Scan(&name, &city, &addr, &phone)
		vals["service_station_name"] = name
		vals["city"] = city
		vals["address"] = addr
		vals["phone"] = phone
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增服务站"
	if id > 0 {
		title = "编辑服务站"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("service_station_name", "名称*", vals["service_station_name"], "text", nil),
		ff("city", "城市", vals["city"], "text", nil),
		ff("address", "地址", vals["address"], "text", nil),
		ff("phone", "电话", vals["phone"], "text", nil),
	}
	renderFormPage(a, w, r, "maint-stations", title, "/admin/maintenance-stations", "/admin/maintenance-stations/save", fields)
}

func (a *Admin) MaintStationSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	name := strings.TrimSpace(r.FormValue("service_station_name"))
	if name == "" {
		redirectList(w, r, "/admin/maintenance-stations", "名称必填", false)
		return
	}
	now := timefmt.Now()
	args := []any{name, r.FormValue("city"), r.FormValue("address"), r.FormValue("phone")}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_maintenance_station (service_station_name,city,address,phone,create_time) VALUES (?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_maintenance_station SET service_station_name=?,city=?,address=?,phone=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/maintenance-stations", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/maintenance-stations", "保存成功", true)
}

func (a *Admin) MaintStationDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_maintenance_station WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/maintenance-stations", "已删除", true)
}

func (a *Admin) MaintPlanList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "维保方案"
	d.Nav = "maint-plans"
	d.ListURL = "/admin/maintenance-plans"
	d.NewURL = "/admin/maintenance-plans/new"
	d.Headers = []string{"ID", "服务站", "方案名", "类型", "价格", "时长(天)"}
	q := `SELECT p.id,s.service_station_name,p.plan_name,p.maintenance_type,p.price,p.duration FROM ev_maintenance_plan p
		JOIN ev_maintenance_station s ON p.station_id=s.id ORDER BY p.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, mt, dur int
		var sn, name string
		var price float64
		_ = rows.Scan(&id, &sn, &name, &mt, &price, &dur)
		tlabel := "常规保养"
		if mt == 1 {
			tlabel = "车辆维修"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance-plans/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance-plans/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(sn), h(name), h(tlabel), h(fmt.Sprintf("%.2f", price)), h(strconv.Itoa(dur))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) MaintPlanForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"maintenance_type": "0", "duration": "1"}
	if id > 0 {
		var pname string
		var sid, mt, dur int
		var price float64
		_ = a.DB.QueryRow(`SELECT station_id,plan_name,maintenance_type,price,duration FROM ev_maintenance_plan WHERE id=?`, id).
			Scan(&sid, &pname, &mt, &price, &dur)
		vals["station_id"] = strconv.Itoa(sid)
		vals["plan_name"] = pname
		vals["maintenance_type"] = strconv.Itoa(mt)
		vals["price"] = fmt.Sprintf("%.2f", price)
		vals["duration"] = strconv.Itoa(dur)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增方案"
	if id > 0 {
		title = "编辑方案"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("station_id", "服务站", vals["station_id"], a.selectMaintStations()),
		ff("plan_name", "方案名", vals["plan_name"], "text", nil),
		ffSelect("maintenance_type", "类型", vals["maintenance_type"], maintTypeOpts()),
		ff("price", "价格", vals["price"], "number", nil),
		ff("duration", "时长(天)", vals["duration"], "number", nil),
	}
	renderFormPage(a, w, r, "maint-plans", title, "/admin/maintenance-plans", "/admin/maintenance-plans/save", fields)
}

func (a *Admin) MaintPlanSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{
		formInt64(r.FormValue("station_id")).Int64, r.FormValue("plan_name"), formInt(r.FormValue("maintenance_type"), 0),
		formFloat(r.FormValue("price"), 0), formInt(r.FormValue("duration"), 1),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_maintenance_plan (station_id,plan_name,maintenance_type,price,duration,create_time) VALUES (?,?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_maintenance_plan SET station_id=?,plan_name=?,maintenance_type=?,price=?,duration=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/maintenance-plans", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/maintenance-plans", "保存成功", true)
}

func (a *Admin) MaintPlanDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_maintenance_plan WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/maintenance-plans", "已删除", true)
}