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

func (a *Admin) Batteries(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "电池管理"
	d.Nav = "batteries"
	d.ListURL = "/admin/batteries"
	d.NewURL = "/admin/batteries/new"
	d.Headers = []string{"ID", "编号", "容量", "SOC", "状态", "车辆", "站点"}
	q := `SELECT b.battery_id,b.battery_no,b.capacity,b.soc,b.status,v.license_tag,s.station_name
		FROM ev_battery b
		LEFT JOIN ev_vehicle v ON b.vehicle_id=v.car_id
		LEFT JOIN ev_station s ON b.station_id=s.station_id ORDER BY b.battery_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, soc, st int
		var no, veh, sn string
		var cap float64
		_ = rows.Scan(&id, &no, &cap, &soc, &st, &veh, &sn)
		stL := batteryStatusLabel(st)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/batteries/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/batteries/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(no), h(fmt.Sprintf("%.2f", cap)), h(strconv.Itoa(soc)), h(stL), h(veh), h(sn)},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	d.Body = template.HTML(`<p><a href="/admin/battery-swaps">换电记录</a></p>`)
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func batteryStatusLabel(st int) string {
	for _, o := range batteryStatusOpts() {
		if o.Value == strconv.Itoa(st) {
			return o.Label
		}
	}
	return strconv.Itoa(st)
}

func (a *Admin) BatteryForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"soc": "100", "status": "1", "capacity": "1.5"}
	if id > 0 {
		var vid, sid sql.NullInt64
		var no string
		var cap float64
		var soc, st int
		_ = a.DB.QueryRow(`SELECT battery_no,capacity,soc,status,vehicle_id,station_id FROM ev_battery WHERE battery_id=?`, id).
			Scan(&no, &cap, &soc, &st, &vid, &sid)
		vals["battery_no"] = no
		vals["capacity"] = fmt.Sprintf("%.2f", cap)
		vals["soc"] = strconv.Itoa(soc)
		vals["status"] = strconv.Itoa(st)
		if vid.Valid {
			vals["vehicle_id"] = strconv.FormatInt(vid.Int64, 10)
		}
		if sid.Valid {
			vals["station_id"] = strconv.FormatInt(sid.Int64, 10)
		}
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增电池"
	if id > 0 {
		title = "编辑电池"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("battery_no", "编号*", vals["battery_no"], "text", nil),
		ff("capacity", "容量(kWh)", vals["capacity"], "number", nil),
		ff("soc", "电量0-100", vals["soc"], "number", nil),
		ffSelect("status", "状态", vals["status"], batteryStatusOpts()),
		ffSelect("vehicle_id", "车辆", vals["vehicle_id"], a.selectVehicles()),
		ffSelect("station_id", "站点", vals["station_id"], a.selectStations()),
	}
	renderFormPage(a, w, r, "batteries", title, "/admin/batteries", "/admin/batteries/save", fields)
}

func (a *Admin) BatterySave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if strings.TrimSpace(r.FormValue("battery_no")) == "" {
		redirectList(w, r, "/admin/batteries", "编号必填", false)
		return
	}
	id := r.FormValue("id")
	args := []any{
		r.FormValue("battery_no"), biz.BatteryKWh(formFloat(r.FormValue("capacity"), biz.DefaultBatteryKWh)), formInt(r.FormValue("soc"), 100),
		formInt(r.FormValue("status"), 1), formInt64(r.FormValue("vehicle_id")), formInt64(r.FormValue("station_id")),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_battery (battery_no,capacity,soc,status,vehicle_id,station_id) VALUES (?,?,?,?,?,?)`, args...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_battery SET battery_no=?,capacity=?,soc=?,status=?,vehicle_id=?,station_id=? WHERE battery_id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/batteries", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/batteries", "保存成功", true)
}

func (a *Admin) BatteryDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_battery WHERE battery_id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/batteries", "已删除", true)
}

func (a *Admin) BatterySwapList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "换电记录"
	d.Nav = "battery-swaps"
	d.ListURL = "/admin/battery-swaps"
	d.NewURL = "/admin/battery-swaps/new"
	d.Headers = []string{"ID", "编号", "用户", "车辆", "旧电池", "新电池", "站点", "时间"}
	q := `SELECT s.swap_id,s.swap_no,u.phonenumber,v.license_tag,ob.battery_no,nb.battery_no,st.station_name,s.swap_time
		FROM ev_battery_swap s
		JOIN sys_user u ON s.user_id=u.user_id
		JOIN ev_vehicle v ON s.vehicle_id=v.car_id
		JOIN ev_battery ob ON s.old_battery_id=ob.battery_id
		JOIN ev_battery nb ON s.new_battery_id=nb.battery_id
		JOIN ev_station st ON s.station_id=st.station_id ORDER BY s.swap_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id int
		var no, phone, lic, ob, nb, sn string
		var tm time.Time
		_ = rows.Scan(&id, &no, &phone, &lic, &ob, &nb, &sn, &tm)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/battery-swaps/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/battery-swaps/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(no), h(phone), h(lic), h(ob), h(nb), h(sn), h(timefmt.Format(tm))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) BatterySwapForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		var tm time.Time
		var no string
		var uid, vid, ob, nb, sid int64
		_ = a.DB.QueryRow(`SELECT swap_no,user_id,vehicle_id,old_battery_id,new_battery_id,station_id,swap_time FROM ev_battery_swap WHERE swap_id=?`, id).
			Scan(&no, &uid, &vid, &ob, &nb, &sid, &tm)
		vals["swap_no"] = no
		vals["user_id"] = strconv.FormatInt(uid, 10)
		vals["vehicle_id"] = strconv.FormatInt(vid, 10)
		vals["old_battery_id"] = strconv.FormatInt(ob, 10)
		vals["new_battery_id"] = strconv.FormatInt(nb, 10)
		vals["station_id"] = strconv.FormatInt(sid, 10)
		vals["swap_time"] = dtLocal(tm)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增换电"
	if id > 0 {
		title = "编辑换电"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("swap_no", "编号(空则自动)", vals["swap_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("vehicle_id", "车辆", vals["vehicle_id"], a.selectVehicles()),
		ffSelect("old_battery_id", "旧电池", vals["old_battery_id"], a.selectBatteries()),
		ffSelect("new_battery_id", "新电池", vals["new_battery_id"], a.selectBatteries()),
		ffSelect("station_id", "站点", vals["station_id"], a.selectStations()),
		ff("swap_time", "时间", vals["swap_time"], "datetime-local", nil),
	}
	renderFormPage(a, w, r, "battery-swaps", title, "/admin/battery-swaps", "/admin/battery-swaps/save", fields)
}

func (a *Admin) BatterySwapSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	no := strings.TrimSpace(r.FormValue("swap_no"))
	if no == "" {
		no = fmt.Sprintf("SW%d", time.Now().UnixNano())
	}
	st := dtFromForm(r.FormValue("swap_time"))
	swapT := timefmt.Now()
	if st.Valid {
		swapT = st.Time
	}
	id := r.FormValue("id")
	args := []any{
		no, formInt64(r.FormValue("user_id")).Int64, formInt64(r.FormValue("vehicle_id")).Int64,
		formInt64(r.FormValue("old_battery_id")).Int64, formInt64(r.FormValue("new_battery_id")).Int64,
		formInt64(r.FormValue("station_id")).Int64, swapT,
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_battery_swap (swap_no,user_id,vehicle_id,old_battery_id,new_battery_id,station_id,swap_time) VALUES (?,?,?,?,?,?,?)`, args...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_battery_swap SET swap_no=?,user_id=?,vehicle_id=?,old_battery_id=?,new_battery_id=?,station_id=?,swap_time=? WHERE swap_id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/battery-swaps", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/battery-swaps", "保存成功", true)
}

func (a *Admin) BatterySwapDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_battery_swap WHERE swap_id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/battery-swaps", "已删除", true)
}

func (a *Admin) TirePressure(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "胎压检测"
	d.Nav = "tire"
	d.ListURL = "/admin/tire-pressure"
	d.NewURL = "/admin/tire-pressure/new"
	carF := r.URL.Query().Get("car_id")
	d.Filters = []FilterField{{Name: "car_id", Label: "车辆", Value: carF, Type: "select", Options: a.selectVehicles()}}
	d.Headers = []string{"ID", "车辆", "位置", "胎压", "胎温", "警告", "时间"}
	q := `SELECT t.id,v.license_tag,t.tire_position,t.pressure,t.temperature,t.warning_level,t.create_time
		FROM ev_tire_pressure t JOIN ev_vehicle v ON t.car_id=v.car_id WHERE 1=1`
	var args []any
	if carF != "" {
		q += ` AND t.car_id=?`
		args = append(args, carF)
	}
	q += ` ORDER BY t.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, wl int
		var lic, pos string
		var pres, temp float64
		var ct time.Time
		_ = rows.Scan(&id, &lic, &pos, &pres, &temp, &wl, &ct)
		wlS := "正常"
		if wl == 1 {
			wlS = "注意"
		} else if wl == 2 {
			wlS = "警告"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/tire-pressure/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/tire-pressure/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(lic), h(pos), h(fmt.Sprintf("%.2f", pres)), h(fmt.Sprintf("%.1f", temp)), h(wlS), h(timefmt.Format(ct))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) TirePressureForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"warning_level": "0", "temperature": "25"}
	if id > 0 {
		var ct time.Time
		var carID, wl int
		var pos string
		var pres, temp float64
		_ = a.DB.QueryRow(`SELECT car_id,tire_position,pressure,temperature,warning_level,create_time FROM ev_tire_pressure WHERE id=?`, id).
			Scan(&carID, &pos, &pres, &temp, &wl, &ct)
		vals["car_id"] = strconv.Itoa(carID)
		vals["tire_position"] = pos
		vals["pressure"] = fmt.Sprintf("%.2f", pres)
		vals["temperature"] = fmt.Sprintf("%.1f", temp)
		vals["warning_level"] = strconv.Itoa(wl)
		vals["create_time"] = dtLocal(ct)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增胎压"
	if id > 0 {
		title = "编辑胎压"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("tire_position", "位置", vals["tire_position"], tirePositionOpts()),
		ff("pressure", "胎压", vals["pressure"], "number", nil),
		ff("temperature", "胎温", vals["temperature"], "number", nil),
		ffSelect("warning_level", "警告级别", vals["warning_level"], warningLevelOpts()),
		ff("create_time", "时间(可空)", vals["create_time"], "datetime-local", nil),
	}
	renderFormPage(a, w, r, "tire", title, "/admin/tire-pressure", "/admin/tire-pressure/save", fields)
}

func (a *Admin) TirePressureSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	ct := dtFromForm(r.FormValue("create_time"))
	createT := timefmt.Now()
	if ct.Valid {
		createT = ct.Time
	}
	id := r.FormValue("id")
	args := []any{
		formInt64(r.FormValue("car_id")).Int64, r.FormValue("tire_position"),
		formFloat(r.FormValue("pressure"), 0), formFloat(r.FormValue("temperature"), 25),
		formInt(r.FormValue("warning_level"), 0), createT,
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_tire_pressure (car_id,tire_position,pressure,temperature,warning_level,create_time) VALUES (?,?,?,?,?,?)`, args...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_tire_pressure SET car_id=?,tire_position=?,pressure=?,temperature=?,warning_level=?,create_time=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/tire-pressure", "保存失败："+err.Error(), false)
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, formInt64(r.FormValue("car_id")).Int64)
	redirectList(w, r, "/admin/tire-pressure", "保存成功", true)
}

func (a *Admin) TirePressureDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_tire_pressure WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/tire-pressure", "已删除", true)
}
