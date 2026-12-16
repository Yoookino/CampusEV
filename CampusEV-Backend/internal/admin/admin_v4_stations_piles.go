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
	q := `SELECT s.station_id,s.station_name,s.address,c.name,s.longitude,s.latitude,s.electricity_price,s.status,
		(SELECT COUNT(*) FROM ev_pile p WHERE p.station_id=s.station_id)
		FROM ev_station s LEFT JOIN ev_campus c ON s.campus_id=c.id ORDER BY s.station_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, st, piles int
		var name, addr, campus string
		var lon, lat, price float64
		_ = rows.Scan(&id, &name, &addr, &campus, &lon, &lat, &price, &st, &piles)
		stLabel := "营业"
		if st == 1 {
			stLabel = "停用"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/stations/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/stations/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(name), h(addr), h(campus),
				h(fmt.Sprintf("%.6f", lon)), h(fmt.Sprintf("%.6f", lat)),
				h(fmt.Sprintf("%.2f", price)), h(stLabel), h(strconv.Itoa(piles)),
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

func (a *Admin) StationForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{
		"longitude": "119.447887", "latitude": "26.005046", "electricity_price": "1.20", "status": "0", "campus_id": "1",
	}
	if id > 0 {
		var name, addr, pic, st string
		var campus int
		var lon, lat, price float64
		_ = a.DB.QueryRow(`SELECT station_name,address,campus_id,longitude,latitude,electricity_price,pic_path,status FROM ev_station WHERE station_id=?`, id).
			Scan(&name, &addr, &campus, &lon, &lat, &price, &pic, &st)
		vals["station_name"] = name
		vals["address"] = addr
		vals["campus_id"] = strconv.Itoa(campus)
		vals["longitude"] = fmt.Sprintf("%f", lon)
		vals["latitude"] = fmt.Sprintf("%f", lat)
		vals["electricity_price"] = fmt.Sprintf("%.2f", price)
		vals["pic_path"] = pic
		vals["status"] = st
		vals["id"] = strconv.Itoa(id)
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
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{
		name, r.FormValue("address"), formInt(r.FormValue("campus_id"), 1),
		formFloat(r.FormValue("longitude"), 119.447887), formFloat(r.FormValue("latitude"), 26.005046),
		formFloat(r.FormValue("electricity_price"), 1.2), r.FormValue("pic_path"), r.FormValue("status"),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_station (station_name,address,campus_id,longitude,latitude,electricity_price,pic_path,status,create_time) VALUES (?,?,?,?,?,?,?,?,?)`,
			append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_station SET station_name=?,address=?,campus_id=?,longitude=?,latitude=?,electricity_price=?,pic_path=?,status=? WHERE station_id=?`,
			append(args, id)...)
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
	res, err := a.DB.Exec(`DELETE FROM ev_station WHERE station_id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/stations", "删除失败："+err.Error(), false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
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
	q := `SELECT p.pile_id,p.pile_name,p.pile_no,s.station_name,p.pile_type,p.pile_state,p.voltage,p.rate,p.capacity,p.franchisees
		FROM ev_pile p JOIN ev_station s ON p.station_id=s.station_id WHERE 1=1`
	var args []any
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (p.pile_name LIKE ? OR p.pile_no LIKE ? OR s.station_name LIKE ?)`
		args = append(args, like, like, like)
	}
	if st := r.URL.Query().Get("state"); st != "" {
		q += ` AND p.pile_state=?`
		args = append(args, st)
	}
	if sid := r.URL.Query().Get("station_id"); sid != "" {
		q += ` AND p.station_id=?`
		args = append(args, sid)
	}
	q += ` ORDER BY p.pile_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, pstate, volt, rate int
		var name, no, sn, ptype, fr string
		var cap float64
		_ = rows.Scan(&id, &name, &no, &sn, &ptype, &pstate, &volt, &rate, &cap, &fr)
		pt := "交流"
		if ptype == "1" {
			pt = "直流"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/piles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/piles/delete", "id", strconv.Itoa(id))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/piles/state"><input type="hidden" name="id" value="%d">
			<select name="state"><option value="3">空闲</option><option value="2">运行</option><option value="5">连接中</option></select>
			<button class="btn btn-sm" type="submit">改状态</button></form>`, id)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(name), h(no), h(sn), h(pt), h(labels.PileState(pstate)),
				h(labels.PileVoltage(volt)), h(labels.PileRate(rate)), h(fmt.Sprintf("%.2f", cap)), h(fr),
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

func pileVoltageOpts() []SelectOption {
	return []SelectOption{{"1", "48V"}, {"2", "60V"}}
}

func pileRateOpts() []SelectOption {
	return []SelectOption{{"1", "快充 0.48kW"}, {"2", "慢充 0.24kW"}}
}

func (a *Admin) PileForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{
		"pile_type": "2", "pile_state": "3", "voltage": "1", "rate": "2", "capacity": "0.24",
	}
	if id > 0 {
		var pname, pno, ptype, addr, fr, lic string
		var sid, pstate, volt, rate int
		var cap float64
		_ = a.DB.QueryRow(`SELECT station_id,pile_name,pile_no,pile_type,pile_state,voltage,rate,capacity,addr,franchisees,license_tag FROM ev_pile WHERE pile_id=?`, id).
			Scan(&sid, &pname, &pno, &ptype, &pstate, &volt, &rate, &cap, &addr, &fr, &lic)
		vals["station_id"] = strconv.Itoa(sid)
		vals["pile_name"] = pname
		vals["pile_no"] = pno
		vals["pile_type"] = ptype
		vals["pile_state"] = strconv.Itoa(pstate)
		vals["voltage"] = strconv.Itoa(volt)
		vals["rate"] = strconv.Itoa(rate)
		vals["capacity"] = fmt.Sprintf("%.2f", cap)
		vals["addr"] = addr
		vals["franchisees"] = fr
		vals["license_tag"] = lic
		vals["id"] = strconv.Itoa(id)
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
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{
		formInt(r.FormValue("station_id"), 1), r.FormValue("pile_name"), r.FormValue("pile_no"),
		r.FormValue("pile_type"), formInt(r.FormValue("pile_state"), 3), formInt(r.FormValue("voltage"), 1),
		formInt(r.FormValue("rate"), 2), biz.PilePowerKW(formInt(r.FormValue("rate"), 2), formFloat(r.FormValue("capacity"), 0.24)),
		r.FormValue("addr"), r.FormValue("franchisees"), r.FormValue("license_tag"),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_pile (station_id,pile_name,pile_no,pile_type,pile_state,voltage,rate,capacity,addr,franchisees,license_tag,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_pile SET station_id=?,pile_name=?,pile_no=?,pile_type=?,pile_state=?,voltage=?,rate=?,capacity=?,addr=?,franchisees=?,license_tag=? WHERE pile_id=?`,
			append(args, id)...)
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
	res, err := a.DB.Exec(`DELETE FROM ev_pile WHERE pile_id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/piles", "删除失败："+err.Error(), false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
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
	st := formInt(r.FormValue("state"), 3)
	_, err := a.DB.Exec(`UPDATE ev_pile SET pile_state=? WHERE pile_id=?`, st, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/piles", "更新失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/piles", "状态已更新", true)
}
