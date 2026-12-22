package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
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
	filter := bson.M{}
	if stF != "" {
		filter["status"] = formInt(stF, 0)
	}
	for _, doc := range a.docs("ev_maintenance_appointment", filter, bson.D{{Key: "id", Value: -1}}, 200) {
		phone := store.SubStr(doc, "user", "phonenumber")
		if phone == "" {
			phone = a.phoneOf(di(doc, "user_id"))
		}
		lic := store.SubStr(doc, "car", "license_tag")
		if lic == "" {
			lic = a.plateOf(di(doc, "car_id"))
		}
		if !matchQ(d.Q, ds(doc, "appoint_no"), phone, lic) {
			continue
		}
		sname := store.SubStr(doc, "station", "service_station_name")
		if sname == "" {
			sname = ds(doc, "station_name")
		}
		if sname == "" {
			sname = a.nameOf("ev_maintenance_station", "id", di(doc, "station_id"), "service_station_name")
		}
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance/delete", "id", strconv.FormatInt(id, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/maintenance/status"><input type="hidden" name="id" value="%d">
			<select name="status">%s</select><button class="btn btn-sm">改状态</button></form>`, id, maintStatusSelectHTML())
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "appoint_no")), h(phone), h(lic), h(sname),
				h(ds(doc, "customer_name")), h(ds(doc, "customer_phone")), h(docTime(doc, "maintenance_time")),
				h(maintStatusLabel(int(di(doc, "status")))), h(fmt.Sprintf("%.2f", dYuan(doc, "total_price"))),
			},
			Actions: template.HTML(acts),
		})
	}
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
		if doc := a.one("ev_maintenance_appointment", bson.M{"id": int64(id)}); doc != nil {
			vals["appoint_no"] = ds(doc, "appoint_no")
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["car_id"] = strconv.FormatInt(di(doc, "car_id"), 10)
			vals["station_id"] = strconv.FormatInt(di(doc, "station_id"), 10)
			vals["station_name"] = ds(doc, "station_name")
			vals["customer_name"] = ds(doc, "customer_name")
			vals["customer_phone"] = ds(doc, "customer_phone")
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["total_price"] = fmt.Sprintf("%.2f", dYuan(doc, "total_price"))
			vals["maintenance_time"] = dtDoc(doc, "maintenance_time")
			vals["id"] = strconv.Itoa(id)
			vals["old_status"] = strconv.FormatInt(di(doc, "status"), 10)
		}
	}
	title := "新增维保预约"
	if id > 0 {
		title = "编辑维保预约"
	}
	fields := []FormField{ffHidden("id", vals["id"]), ffHidden("old_status", vals["old_status"]),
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
	no := strings.TrimSpace(r.FormValue("appoint_no"))
	if no == "" {
		no = fmt.Sprintf("MA%d", time.Now().UnixNano())
	}
	uid := formInt64(r.FormValue("user_id")).Int64
	carID := formInt64(r.FormValue("car_id")).Int64
	stationID := formInt64(r.FormValue("station_id")).Int64
	formStationName := r.FormValue("station_name")
	stationSnap := a.maintStationSnap(stationID)
	snapName := formStationName
	if stationSnap != nil && ds(stationSnap, "service_station_name") != "" {
		snapName = ds(stationSnap, "service_station_name")
	}
	if stationSnap == nil && snapName != "" {
		stationSnap = bson.M{"id": stationID, "service_station_name": snapName}
	}
	flatStationName := formStationName
	if flatStationName == "" {
		flatStationName = snapName
	}
	var planSnap any
	var planID any
	if pid := formInt64(r.FormValue("plan_id")); pid.Valid && pid.Int64 > 0 {
		planSnap = a.maintPlanSnap(pid.Int64)
		planID = pid.Int64
	}
	mt := formTime(r.FormValue("maintenance_time"))
	if mt == nil {
		redirectList(w, r, "/admin/maintenance", "保存失败：预约时间无效", false)
		return
	}
	doc := bson.M{
		"appoint_no": no, "user_id": uid, "car_id": carID,
		"station_id": stationID, "station_name": flatStationName,
		"customer_name": r.FormValue("customer_name"), "customer_phone": r.FormValue("customer_phone"),
		"maintenance_time": mt, "status": formInt(r.FormValue("status"), 0),
		"total_price": biz.YuanToFen(formFloat(r.FormValue("total_price"), 0)),
		"user":        a.userSnap(uid), "car": a.carBriefSnap(carID),
		"station": stationSnap, "plan": planSnap,
	}
	if planID != nil {
		doc["plan_id"] = planID
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAutoForUser("ev_maintenance_appointment", "id", uid, doc)
	} else {
		if r.FormValue("old_status") == "" {
			redirectList(w, r, "/admin/maintenance", "保存失败：缺少打开时的状态", false)
			return
		}
		var n int64
		setErr := a.DB.WithTxn(func(ctx mongo.SessionContext) error {
			if uid > 0 {
				if err := a.DB.GuardUserRef(ctx, uid); err != nil {
					return err
				}
			}
			var e error
			n, e = a.DB.SetCtx(ctx, "ev_maintenance_appointment", bson.M{"id": id64(r.FormValue("id")), "status": formInt(r.FormValue("old_status"), -1)}, doc)
			return e
		})
		if setErr != nil {
			redirectList(w, r, "/admin/maintenance", "保存失败："+setErr.Error(), false)
			return
		}
		if n == 0 {
			redirectList(w, r, "/admin/maintenance", "保存失败：状态已变化", false)
			return
		}
		biz.SyncVehicleOpsStatus(a.DB, formInt64(r.FormValue("car_id")).Int64)
		redirectList(w, r, "/admin/maintenance", "保存成功", true)
		return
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
	n, err := a.DB.DeleteOne("ev_maintenance_appointment", bson.M{"id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/maintenance", "删除失败", false)
		return
	}
	if n == 0 {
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
	id := id64(r.FormValue("id"))
	doc := a.one("ev_maintenance_appointment", bson.M{"id": id})
	if doc == nil {
		redirectList(w, r, "/admin/maintenance", "记录不存在", false)
		return
	}
	n, err := a.DB.Set("ev_maintenance_appointment", bson.M{"id": id, "status": di(doc, "status")}, bson.M{"status": formInt(r.FormValue("status"), 0)})
	if err != nil {
		redirectList(w, r, "/admin/maintenance", "更新失败", false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/maintenance", "状态已变化", false)
		return
	}
	if doc := a.one("ev_maintenance_appointment", bson.M{"id": id64(r.FormValue("id"))}); doc != nil {
		if carID := di(doc, "car_id"); carID > 0 {
			biz.SyncVehicleOpsStatus(a.DB, carID)
		}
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
	for _, doc := range a.docs("ev_maintenance_station", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance-stations/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance-stations/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "service_station_name")), h(ds(doc, "city")), h(ds(doc, "address")), h(ds(doc, "phone"))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) MaintStationForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		if doc := a.one("ev_maintenance_station", bson.M{"id": int64(id)}); doc != nil {
			vals["service_station_name"] = ds(doc, "service_station_name")
			vals["city"] = ds(doc, "city")
			vals["address"] = ds(doc, "address")
			vals["phone"] = ds(doc, "phone")
			vals["id"] = strconv.Itoa(id)
		}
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
	name := strings.TrimSpace(r.FormValue("service_station_name"))
	if name == "" {
		redirectList(w, r, "/admin/maintenance-stations", "名称必填", false)
		return
	}
	doc := bson.M{"service_station_name": name, "city": r.FormValue("city"), "address": r.FormValue("address"), "phone": r.FormValue("phone")}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		doc["plans"] = []bson.M{}
		_, err = a.DB.InsertAuto("ev_maintenance_station", "id", doc)
	} else {
		_, err = a.DB.Set("ev_maintenance_station", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_maintenance_station", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/maintenance-stations", "删除失败："+err.Error(), false)
		return
	}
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
	type planRow struct {
		plan        bson.M
		stationName string
	}
	var all []planRow
	for _, st := range a.docs("ev_maintenance_station", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0) {
		sname := ds(st, "service_station_name")
		for _, p := range store.SubList(st, "plans") {
			all = append(all, planRow{plan: p, stationName: sname})
		}
	}
	sort.Slice(all, func(i, j int) bool { return di(all[i].plan, "id") > di(all[j].plan, "id") })
	if len(all) > 200 {
		all = all[:200]
	}
	for _, row := range all {
		doc := row.plan
		id := di(doc, "id")
		tlabel := "常规保养"
		if di(doc, "maintenance_type") == 1 {
			tlabel = "车辆维修"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/maintenance-plans/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/maintenance-plans/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(row.stationName),
				h(ds(doc, "plan_name")), h(tlabel), h(fmt.Sprintf("%.2f", dYuan(doc, "price"))), h(strconv.FormatInt(di(doc, "duration"), 10)),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) MaintPlanForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"maintenance_type": "0", "duration": "1"}
	if id > 0 {
		if st := a.one("ev_maintenance_station", bson.M{"plans.id": int64(id)}); st != nil {
			for _, doc := range store.SubList(st, "plans") {
				if di(doc, "id") != int64(id) {
					continue
				}
				vals["station_id"] = strconv.FormatInt(di(st, "id"), 10)
				if vals["station_id"] == "0" {
					vals["station_id"] = strconv.FormatInt(di(doc, "station_id"), 10)
				}
				vals["plan_name"] = ds(doc, "plan_name")
				vals["maintenance_type"] = strconv.FormatInt(di(doc, "maintenance_type"), 10)
				vals["price"] = fmt.Sprintf("%.2f", dYuan(doc, "price"))
				vals["duration"] = strconv.FormatInt(di(doc, "duration"), 10)
				vals["id"] = strconv.Itoa(id)
				break
			}
		}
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
	target := formInt64(r.FormValue("station_id")).Int64
	doc := bson.M{
		"station_id": target, "plan_name": r.FormValue("plan_name"),
		"maintenance_type": formInt(r.FormValue("maintenance_type"), 0), "price": biz.YuanToFen(formFloat(r.FormValue("price"), 0)),
		"duration": formInt(r.FormValue("duration"), 1),
	}
	if a.one("ev_maintenance_station", bson.M{"id": target}) == nil {
		redirectList(w, r, "/admin/maintenance-plans", "保存失败：服务站不存在", false)
		return
	}
	var err error
	if r.FormValue("id") == "" {
		pid, e := a.DB.NextID("ev_maintenance_plan")
		if e != nil {
			redirectList(w, r, "/admin/maintenance-plans", "保存失败："+e.Error(), false)
			return
		}
		doc["id"] = pid
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.C("ev_maintenance_station").UpdateOne(a.DB.Ctx(), bson.M{"id": target},
			bson.M{"$push": bson.M{"plans": doc}})
	} else {
		pid := id64(r.FormValue("id"))
		st := a.one("ev_maintenance_station", bson.M{"plans.id": pid})
		if st == nil {
			redirectList(w, r, "/admin/maintenance-plans", "保存失败：方案不存在", false)
			return
		}
		oldStation := di(st, "id")
		if oldStation == target {
			set := bson.M{}
			for k, v := range doc {
				if k == "id" || k == "create_time" || k == "station_id" {
					continue
				}
				set["plans.$[p]."+k] = v
			}
			set["plans.$[p].station_id"] = target
			_, err = a.DB.C("ev_maintenance_station").UpdateOne(a.DB.Ctx(),
				bson.M{"id": target, "plans.id": pid},
				bson.M{"$set": set},
				options.Update().SetArrayFilters(options.ArrayFilters{Filters: []any{bson.M{"p.id": pid}}}))
		} else {
			if a.count("ev_maintenance_appointment", bson.M{"plan_id": pid}) > 0 {
				redirectList(w, r, "/admin/maintenance-plans", "该维保方案仍被预约引用，无法移动", false)
				return
			}
			var oldPlan bson.M
			for _, p := range store.SubList(st, "plans") {
				if di(p, "id") == pid {
					oldPlan = p
					break
				}
			}
			if _, err = a.DB.C("ev_maintenance_station").UpdateOne(a.DB.Ctx(), bson.M{"id": oldStation},
				bson.M{"$pull": bson.M{"plans": bson.M{"id": pid}}}); err != nil {
				redirectList(w, r, "/admin/maintenance-plans", "保存失败："+err.Error(), false)
				return
			}
			doc["id"] = pid
			if oldPlan != nil && store.Has(oldPlan, "create_time") {
				doc["create_time"] = oldPlan["create_time"]
			} else {
				doc["create_time"] = timefmt.Now()
			}
			_, err = a.DB.C("ev_maintenance_station").UpdateOne(a.DB.Ctx(), bson.M{"id": target},
				bson.M{"$push": bson.M{"plans": doc}})
		}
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
	pid := id64(r.FormValue("id"))
	if a.count("ev_maintenance_appointment", bson.M{"plan_id": pid}) > 0 {
		redirectList(w, r, "/admin/maintenance-plans", "该维保方案仍被预约引用，无法删除", false)
		return
	}
	if _, err := a.DB.C("ev_maintenance_station").UpdateOne(a.DB.Ctx(), bson.M{"plans.id": pid},
		bson.M{"$pull": bson.M{"plans": bson.M{"id": pid}}}); err != nil {
		redirectList(w, r, "/admin/maintenance-plans", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/maintenance-plans", "已删除", true)
}
