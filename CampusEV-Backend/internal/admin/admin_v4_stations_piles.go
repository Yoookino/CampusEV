package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *Admin) StationsList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电站"
	d.Nav = "stations"
	d.ListURL = "/admin/stations"
	d.NewURL = "/admin/stations/new"
	d.Headers = []string{"ID", "名称", "地址", "校区", "经度", "纬度", "电价", "状态", "桩数"}
	for _, doc := range a.docs("ev_station", bson.M{}, bson.D{{Key: "station_id", Value: -1}}, 200) {
		id := di(doc, "station_id")
		stLabel := "营业"
		if ds(doc, "status") == "1" || di(doc, "status") == 1 {
			stLabel = "停用"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/stations/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/stations/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "station_name")), h(ds(doc, "address")),
				h(a.nameOf("ev_campus", "id", di(doc, "campus_id"), "name")),
				h(fmt.Sprintf("%.6f", df(doc, "longitude"))), h(fmt.Sprintf("%.6f", df(doc, "latitude"))),
				h(fmt.Sprintf("%.2f", df(doc, "electricity_price"))), h(stLabel),
				h(strconv.FormatInt(a.count("ev_pile", bson.M{"station_id": id}), 10)),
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

func (a *Admin) StationForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"longitude": "119.447887", "latitude": "26.005046", "electricity_price": "1.20", "status": "0", "campus_id": "1"}
	if id > 0 {
		if doc := a.one("ev_station", bson.M{"station_id": int64(id)}); doc != nil {
			vals["station_name"] = ds(doc, "station_name")
			vals["address"] = ds(doc, "address")
			vals["campus_id"] = strconv.FormatInt(di(doc, "campus_id"), 10)
			vals["longitude"] = fmt.Sprintf("%f", df(doc, "longitude"))
			vals["latitude"] = fmt.Sprintf("%f", df(doc, "latitude"))
			vals["electricity_price"] = fmt.Sprintf("%.2f", df(doc, "electricity_price"))
			vals["pic_path"] = ds(doc, "pic_path")
			vals["status"] = ds(doc, "status")
			if vals["status"] == "" {
				vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			}
			vals["id"] = strconv.Itoa(id)
		}
	}
	title := "新增充电站"
	if id > 0 {
		title = "编辑充电站"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("station_name", "名称*", vals["station_name"], "text", nil),
		ff("address", "地址", vals["address"], "text", nil),
		ffSelect("campus_id", "校区", vals["campus_id"], a.selectCampuses()),
		ff("longitude", "经度", vals["longitude"], "number", nil),
		ff("latitude", "纬度", vals["latitude"], "number", nil),
		ff("electricity_price", "电价", vals["electricity_price"], "number", nil),
		ff("pic_path", "图片路径", vals["pic_path"], "text", nil),
		ffSelect("status", "状态", vals["status"], stationStatusOpts()),
	}
	renderFormPage(a, w, r, "stations", title, "/admin/stations", "/admin/stations/save", fields)
}

func (a *Admin) StationSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("station_name"))
	if name == "" {
		redirectList(w, r, "/admin/stations", "保存失败：名称必填", false)
		return
	}
	status := r.FormValue("status")
	if status == "" {
		status = "0"
	}
	doc := bson.M{
		"station_name": name, "address": r.FormValue("address"), "campus_id": formInt(r.FormValue("campus_id"), 1),
		"longitude": formFloat(r.FormValue("longitude"), 119.447887), "latitude": formFloat(r.FormValue("latitude"), 26.005046),
		"electricity_price": formFloat(r.FormValue("electricity_price"), 1.2), "pic_path": r.FormValue("pic_path"), "status": status,
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_station", "station_id", doc)
	} else {
		_, err = a.DB.Set("ev_station", bson.M{"station_id": id64(r.FormValue("id"))}, doc)
	}
	if err != nil {
		redirectList(w, r, "/admin/stations", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/stations", "保存成功", true)
}

func (a *Admin) StationDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	n, err := a.DB.DeleteOne("ev_station", bson.M{"station_id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/stations", "删除失败："+err.Error(), false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/stations", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/stations", "已删除", true)
}

func (a *Admin) PilesList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电桩"
	d.Nav = "piles"
	d.ListURL = "/admin/piles"
	d.NewURL = "/admin/piles/new"
	d.Q = r.URL.Query().Get("q")
	d.Filters = []FilterField{
		{Name: "state", Label: "状态", Value: r.URL.Query().Get("state"), Type: "select", Options: pileStateOpts()},
		{Name: "station_id", Label: "站点", Value: r.URL.Query().Get("station_id"), Type: "select", Options: a.selectStations()},
	}
	d.Headers = []string{"ID", "名称", "编号", "站点", "类型", "状态", "电压", "快慢", "功率kW", "加盟商"}
	filter := bson.M{}
	if st := r.URL.Query().Get("state"); st != "" {
		filter["pile_state"] = formInt(st, 0)
	}
	if sid := r.URL.Query().Get("station_id"); sid != "" {
		filter["station_id"] = id64(sid)
	}
	for _, doc := range a.docs("ev_pile", filter, bson.D{{Key: "pile_id", Value: -1}}, 200) {
		sn := a.nameOf("ev_station", "station_id", di(doc, "station_id"), "station_name")
		if !matchQ(d.Q, ds(doc, "pile_name"), ds(doc, "pile_no"), sn) {
			continue
		}
		id := di(doc, "pile_id")
		pt := "交流"
		if ds(doc, "pile_type") == "1" || di(doc, "pile_type") == 1 {
			pt = "直流"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/piles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/piles/delete", "id", strconv.FormatInt(id, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/piles/state"><input type="hidden" name="id" value="%d">
			<select name="state"><option value="3">空闲</option><option value="2">运行</option><option value="5">连接中</option></select>
			<button class="btn btn-sm" type="submit">改状态</button></form>`, id)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "pile_name")), h(ds(doc, "pile_no")), h(sn), h(pt),
				h(labels.PileState(int(di(doc, "pile_state")))), h(labels.PileVoltage(int(di(doc, "voltage")))),
				h(labels.PileRate(int(di(doc, "rate")))), h(fmt.Sprintf("%.2f", df(doc, "capacity"))), h(ds(doc, "franchisees")),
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

func pileVoltageOpts() []SelectOption {
	return []SelectOption{{"1", "48V"}, {"2", "60V"}}
}

func pileRateOpts() []SelectOption {
	return []SelectOption{{"1", "快充 0.48kW"}, {"2", "慢充 0.24kW"}}
}

func (a *Admin) PileForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"pile_type": "2", "pile_state": "3", "voltage": "1", "rate": "2", "capacity": "0.24"}
	if id > 0 {
		if doc := a.one("ev_pile", bson.M{"pile_id": int64(id)}); doc != nil {
			vals["station_id"] = strconv.FormatInt(di(doc, "station_id"), 10)
			vals["pile_name"] = ds(doc, "pile_name")
			vals["pile_no"] = ds(doc, "pile_no")
			vals["pile_type"] = ds(doc, "pile_type")
			if vals["pile_type"] == "" {
				vals["pile_type"] = strconv.FormatInt(di(doc, "pile_type"), 10)
			}
			vals["pile_state"] = strconv.FormatInt(di(doc, "pile_state"), 10)
			vals["voltage"] = strconv.FormatInt(di(doc, "voltage"), 10)
			vals["rate"] = strconv.FormatInt(di(doc, "rate"), 10)
			vals["capacity"] = fmt.Sprintf("%.2f", df(doc, "capacity"))
			vals["addr"] = ds(doc, "addr")
			vals["franchisees"] = ds(doc, "franchisees")
			vals["license_tag"] = ds(doc, "license_tag")
			vals["id"] = strconv.Itoa(id)
		}
	}
	title := "新增充电桩"
	if id > 0 {
		title = "编辑充电桩"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("station_id", "站点*", vals["station_id"], a.selectStations()),
		ff("pile_name", "名称*", vals["pile_name"], "text", nil),
		ff("pile_no", "编号*", vals["pile_no"], "text", nil),
		ffSelect("pile_type", "类型", vals["pile_type"], pileTypeOpts()),
		ffSelect("pile_state", "状态", vals["pile_state"], pileStateOpts()),
		ffSelect("voltage", "电压", vals["voltage"], pileVoltageOpts()),
		ffSelect("rate", "快慢", vals["rate"], pileRateOpts()),
		ff("capacity", "功率(kW)", vals["capacity"], "number", nil),
		ff("addr", "地址", vals["addr"], "text", nil),
		ff("franchisees", "加盟商", vals["franchisees"], "text", nil),
		ff("license_tag", "车牌", vals["license_tag"], "text", nil),
	}
	renderFormPage(a, w, r, "piles", title, "/admin/piles", "/admin/piles/save", fields)
}

func (a *Admin) PileSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if strings.TrimSpace(r.FormValue("pile_name")) == "" || strings.TrimSpace(r.FormValue("pile_no")) == "" {
		redirectList(w, r, "/admin/piles", "保存失败：名称与编号必填", false)
		return
	}
	doc := bson.M{
		"station_id": formInt(r.FormValue("station_id"), 1), "pile_name": r.FormValue("pile_name"), "pile_no": r.FormValue("pile_no"),
		"pile_type": r.FormValue("pile_type"), "pile_state": formInt(r.FormValue("pile_state"), 3),
		"voltage": formInt(r.FormValue("voltage"), 1), "rate": formInt(r.FormValue("rate"), 2),
		"capacity": biz.PilePowerKW(formInt(r.FormValue("rate"), 2), formFloat(r.FormValue("capacity"), 0.24)),
		"addr": r.FormValue("addr"), "franchisees": r.FormValue("franchisees"), "license_tag": r.FormValue("license_tag"),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_pile", "pile_id", doc)
	} else {
		_, err = a.DB.Set("ev_pile", bson.M{"pile_id": id64(r.FormValue("id"))}, doc)
	}
	if err != nil {
		redirectList(w, r, "/admin/piles", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/piles", "保存成功", true)
}

func (a *Admin) PileDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	n, err := a.DB.DeleteOne("ev_pile", bson.M{"pile_id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/piles", "删除失败："+err.Error(), false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/piles", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/piles", "已删除", true)
}

func (a *Admin) PileState(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, err := a.DB.Set("ev_pile", bson.M{"pile_id": id64(r.FormValue("id"))}, bson.M{"pile_state": formInt(r.FormValue("state"), 3)})
	if err != nil {
		redirectList(w, r, "/admin/piles", "更新失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/piles", "状态已更新", true)
}
