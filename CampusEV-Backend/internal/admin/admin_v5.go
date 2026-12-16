package admin

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *Admin) registerV5(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/swap-cabinets", a.SwapCabinetList)
	mux.HandleFunc("GET /admin/swap-cabinets/new", a.SwapCabinetForm)
	mux.HandleFunc("GET /admin/swap-cabinets/edit", a.SwapCabinetForm)
	mux.HandleFunc("POST /admin/swap-cabinets/save", a.SwapCabinetSave)
	mux.HandleFunc("POST /admin/swap-cabinets/delete", a.SwapCabinetDelete)
	mux.HandleFunc("GET /admin/brake-ratings", a.BrakeRatingList)
}

func (a *Admin) SwapCabinetList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "换电柜"
	d.Nav = "swap-cabinets"
	d.ListURL = "/admin/swap-cabinets"
	d.NewURL = "/admin/swap-cabinets/new"
	d.Q = r.URL.Query().Get("q")
	d.Headers = []string{"ID", "编号", "名称", "校区", "站点", "地址", "可用电池", "状态"}
	q := `SELECT c.id,c.cabinet_no,c.name,c.campus_id,s.station_name,c.address,c.status,
		(SELECT COUNT(*) FROM ev_battery b WHERE b.cabinet_id=c.id AND b.status IN (1,3) AND b.soc>=80)
		FROM ev_swap_cabinet c LEFT JOIN ev_station s ON c.station_id=s.station_id WHERE 1=1`
	args := []any{}
	if d.Q != "" {
		q += ` AND (c.name LIKE ? OR c.cabinet_no LIKE ? OR c.address LIKE ?)`
		like := "%" + d.Q + "%"
		args = append(args, like, like, like)
	}
	q += ` ORDER BY c.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, campus, status, ready int
		var no, name, addr string
		var stName sql.NullString
		_ = rows.Scan(&id, &no, &name, &campus, &stName, &addr, &status, &ready)
		st := "停用"
		if status == 1 {
			st = "运行中"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/swap-cabinets/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/swap-cabinets/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(no), h(name), h(strconv.Itoa(campus)), h(stName.String), h(addr), h(strconv.Itoa(ready)), h(st)},
			Actions: template.HTML(acts),
		})
	}
	if rows != nil {
		_ = rows.Close()
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) SwapCabinetForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"status": "1", "campus_id": "1"}
	if id > 0 {
		var campus, status int
		var station sql.NullInt64
		var no, name, addr string
		var lon, lat float64
		_ = a.DB.QueryRow(`SELECT cabinet_no,name,campus_id,station_id,address,longitude,latitude,status FROM ev_swap_cabinet WHERE id=?`, id).
			Scan(&no, &name, &campus, &station, &addr, &lon, &lat, &status)
		vals["id"] = strconv.Itoa(id)
		vals["cabinet_no"] = no
		vals["name"] = name
		vals["campus_id"] = strconv.Itoa(campus)
		vals["address"] = addr
		vals["longitude"] = fmt.Sprintf("%.6f", lon)
		vals["latitude"] = fmt.Sprintf("%.6f", lat)
		vals["status"] = strconv.Itoa(status)
		if station.Valid {
			vals["station_id"] = strconv.FormatInt(station.Int64, 10)
		}
	}
	title := "新增换电柜"
	if id > 0 {
		title = "编辑换电柜"
	}
	fields := []FormField{
		ffHidden("id", vals["id"]),
		ff("cabinet_no", "编号*", vals["cabinet_no"], "text", nil),
		ff("name", "名称*", vals["name"], "text", nil),
		ffSelect("campus_id", "校区", vals["campus_id"], a.selectCampuses()),
		ffSelect("station_id", "关联充电站", vals["station_id"], a.selectStations()),
		ff("address", "地址", vals["address"], "text", nil),
		ff("longitude", "经度", vals["longitude"], "number", nil),
		ff("latitude", "纬度", vals["latitude"], "number", nil),
		ffSelect("status", "状态", vals["status"], []SelectOption{{"1", "运行中"}, {"0", "停用"}}),
	}
	renderFormPage(a, w, r, "swap-cabinets", title, "/admin/swap-cabinets", "/admin/swap-cabinets/save", fields)
}

func (a *Admin) SwapCabinetSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	no := strings.TrimSpace(r.FormValue("cabinet_no"))
	name := strings.TrimSpace(r.FormValue("name"))
	if no == "" || name == "" {
		redirectList(w, r, "/admin/swap-cabinets", "编号和名称必填", false)
		return
	}
	args := []any{no, name, formInt(r.FormValue("campus_id"), 1), formInt64(r.FormValue("station_id")), r.FormValue("address"),
		formFloat(r.FormValue("longitude"), 0), formFloat(r.FormValue("latitude"), 0), formInt(r.FormValue("status"), 1)}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_swap_cabinet (cabinet_no,name,campus_id,station_id,address,longitude,latitude,status,create_time) VALUES (?,?,?,?,?,?,?,?,?)`,
			append(args, time.Now())...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_swap_cabinet SET cabinet_no=?,name=?,campus_id=?,station_id=?,address=?,longitude=?,latitude=?,status=? WHERE id=?`,
			append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/swap-cabinets", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/swap-cabinets", "保存成功", true)
}

func (a *Admin) SwapCabinetDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_battery SET cabinet_id=NULL WHERE cabinet_id=?`, r.FormValue("id"))
	_, _ = a.DB.Exec(`DELETE FROM ev_swap_cabinet WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/swap-cabinets", "已删除", true)
}

func (a *Admin) BrakeRatingList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "刹车评分"
	d.Nav = "brake"
	d.ListURL = "/admin/brake-ratings"
	d.Headers = []string{"ID", "用户", "车牌", "订单", "评分", "备注", "时间"}
	rows, _ := a.DB.Query(`SELECT r.id,u.phonenumber,v.license_tag,r.ride_id,r.score,r.comment,r.create_time
		FROM ev_brake_rating r JOIN sys_user u ON r.user_id=u.user_id JOIN ev_vehicle v ON r.car_id=v.car_id
		ORDER BY r.id DESC LIMIT 200`)
	for rows.Next() {
		var id, ride, score int
		var phone, lic, comment string
		var ct sql.NullTime
		_ = rows.Scan(&id, &phone, &lic, &ride, &score, &comment, &ct)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(phone), h(lic), h(strconv.Itoa(ride)), h(strconv.Itoa(score)), h(comment), h(formatNullTime(ct))},
		})
	}
	if rows != nil {
		_ = rows.Close()
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}
