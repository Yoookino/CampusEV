package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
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
	for _, doc := range a.docs("ev_battery", bson.M{}, bson.D{{Key: "battery_id", Value: -1}}, 200) {
		id := di(doc, "battery_id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/batteries/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/batteries/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "battery_no")), h(fmt.Sprintf("%.2f", df(doc, "capacity"))),
				h(strconv.FormatInt(di(doc, "soc"), 10)), h(batteryStatusLabel(int(di(doc, "status")))),
				h(a.plateOf(di(doc, "vehicle_id"))), h(a.nameOf("ev_station", "station_id", di(doc, "station_id"), "station_name")),
			},
			Actions: template.HTML(acts),
		})
	}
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
		if doc := a.one("ev_battery", bson.M{"battery_id": int64(id)}); doc != nil {
			vals["battery_no"] = ds(doc, "battery_no")
			vals["capacity"] = fmt.Sprintf("%.2f", df(doc, "capacity"))
			vals["soc"] = strconv.FormatInt(di(doc, "soc"), 10)
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["vehicle_id"] = idStr(doc, "vehicle_id")
			vals["station_id"] = idStr(doc, "station_id")
			vals["id"] = strconv.Itoa(id)
		}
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
	doc := bson.M{
		"battery_no": r.FormValue("battery_no"), "capacity": biz.BatteryKWh(formFloat(r.FormValue("capacity"), biz.DefaultBatteryKWh)),
		"soc": formInt(r.FormValue("soc"), 100), "status": formInt(r.FormValue("status"), 1),
		"vehicle_id": formNull(r.FormValue("vehicle_id")), "station_id": formNull(r.FormValue("station_id")),
	}
	var err error
	if r.FormValue("id") == "" {
		_, err = a.DB.InsertAuto("ev_battery", "battery_id", doc)
	} else {
		_, err = a.DB.Set("ev_battery", bson.M{"battery_id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_battery", bson.M{"battery_id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/batteries", "删除失败："+err.Error(), false)
		return
	}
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
	for _, doc := range a.docs("ev_battery_swap", bson.M{}, bson.D{{Key: "swap_id", Value: -1}}, 200) {
		id := di(doc, "swap_id")
		phone := store.SubStr(doc, "user", "phonenumber")
		if phone == "" {
			phone = a.phoneOf(di(doc, "user_id"))
		}
		lic := store.SubStr(doc, "car", "license_tag")
		if lic == "" {
			lic = a.plateOf(di(doc, "vehicle_id"))
		}
		oldBat := store.SubStr(doc, "old_battery", "battery_no")
		if oldBat == "" {
			oldBat = a.nameOf("ev_battery", "battery_id", di(doc, "old_battery_id"), "battery_no")
		}
		newBat := store.SubStr(doc, "new_battery", "battery_no")
		if newBat == "" {
			newBat = a.nameOf("ev_battery", "battery_id", di(doc, "new_battery_id"), "battery_no")
		}
		stationName := store.SubStr(doc, "station", "station_name")
		if stationName == "" {
			stationName = a.nameOf("ev_station", "station_id", di(doc, "station_id"), "station_name")
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/battery-swaps/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/battery-swaps/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "swap_no")), h(phone), h(lic),
				h(oldBat), h(newBat), h(stationName), h(docTime(doc, "swap_time")),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) BatterySwapForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		if doc := a.one("ev_battery_swap", bson.M{"swap_id": int64(id)}); doc != nil {
			vals["swap_no"] = ds(doc, "swap_no")
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["vehicle_id"] = strconv.FormatInt(di(doc, "vehicle_id"), 10)
			vals["old_battery_id"] = strconv.FormatInt(di(doc, "old_battery_id"), 10)
			vals["new_battery_id"] = strconv.FormatInt(di(doc, "new_battery_id"), 10)
			vals["station_id"] = strconv.FormatInt(di(doc, "station_id"), 10)
			vals["swap_time"] = dtDoc(doc, "swap_time")
			vals["id"] = strconv.Itoa(id)
		}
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
	uid := formInt64(r.FormValue("user_id")).Int64
	vid := formInt64(r.FormValue("vehicle_id")).Int64
	oldBID := formInt64(r.FormValue("old_battery_id")).Int64
	newBID := formInt64(r.FormValue("new_battery_id")).Int64
	stationID := formInt64(r.FormValue("station_id")).Int64
	var cabinetSnap any
	var cabinetID any
	if cid := formInt64(r.FormValue("cabinet_id")); cid.Valid && cid.Int64 > 0 {
		cabinetID = cid.Int64
		if cab := a.one("ev_swap_cabinet", bson.M{"id": cid.Int64}); cab != nil {
			cabinetSnap = bson.M{"id": cid.Int64, "name": ds(cab, "name"), "cabinet_no": ds(cab, "cabinet_no")}
		}
	}
	doc := bson.M{
		"swap_no": no, "user_id": uid, "vehicle_id": vid,
		"old_battery_id": oldBID, "new_battery_id": newBID,
		"station_id": stationID, "swap_time": swapT,
		"user": a.userSnap(uid), "car": a.carBriefSnap(vid),
		"station":     a.stationBriefSnap(stationID),
		"old_battery": a.batterySnap(oldBID), "new_battery": a.batterySnap(newBID),
		"cabinet": cabinetSnap,
	}
	if cabinetID != nil {
		doc["cabinet_id"] = cabinetID
	}
	var err error
	if r.FormValue("id") == "" {
		_, err = a.DB.InsertAutoForUser("ev_battery_swap", "swap_id", uid, doc)
	} else {
		_, err = a.DB.Set("ev_battery_swap", bson.M{"swap_id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_battery_swap", bson.M{"swap_id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/battery-swaps", "删除失败："+err.Error(), false)
		return
	}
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
	filter := bson.M{}
	if carF != "" {
		filter["car_id"] = id64(carF)
	}
	for _, doc := range a.docs("ev_tire_pressure", filter, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		wl := int(di(doc, "warning_level"))
		wlS := "正常"
		if wl == 1 {
			wlS = "注意"
		} else if wl == 2 {
			wlS = "警告"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/tire-pressure/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/tire-pressure/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(a.plateOf(di(doc, "car_id"))), h(ds(doc, "tire_position")),
				h(fmt.Sprintf("%.2f", df(doc, "pressure"))), h(fmt.Sprintf("%.1f", df(doc, "temperature"))), h(wlS), h(docTime(doc, "create_time")),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) TirePressureForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"warning_level": "0", "temperature": "25"}
	if id > 0 {
		if doc := a.one("ev_tire_pressure", bson.M{"id": int64(id)}); doc != nil {
			vals["car_id"] = strconv.FormatInt(di(doc, "car_id"), 10)
			vals["tire_position"] = ds(doc, "tire_position")
			vals["pressure"] = fmt.Sprintf("%.2f", df(doc, "pressure"))
			vals["temperature"] = fmt.Sprintf("%.1f", df(doc, "temperature"))
			vals["warning_level"] = strconv.FormatInt(di(doc, "warning_level"), 10)
			vals["create_time"] = dtDoc(doc, "create_time")
			vals["id"] = strconv.Itoa(id)
		}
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
	doc := bson.M{
		"car_id": formInt64(r.FormValue("car_id")).Int64, "tire_position": r.FormValue("tire_position"),
		"pressure": formFloat(r.FormValue("pressure"), 0), "temperature": formFloat(r.FormValue("temperature"), 25),
		"warning_level": formInt(r.FormValue("warning_level"), 0), "create_time": createT,
	}
	var err error
	if r.FormValue("id") == "" {
		_, err = a.DB.InsertAuto("ev_tire_pressure", "id", doc)
	} else {
		_, err = a.DB.Set("ev_tire_pressure", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_tire_pressure", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/tire-pressure", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/tire-pressure", "已删除", true)
}
