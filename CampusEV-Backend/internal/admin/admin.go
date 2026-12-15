package admin

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"campus-ev/web"
	"database/sql"
	"fmt"
	"html/template"
	"strings"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Admin struct {
	DB    *sql.DB
	Store *auth.AdminStore
	tpl   *template.Template
	css   string
}

type PageData struct {
	Title    string
	Nav      string
	Username string
	CSS      template.CSS
	Body     template.HTML
	Error    string
	// dashboard
	Stats        []StatCard
	ChargeOrders []OrderRow
	RideOrders   []OrderRow
	BarData      []BarItem
	// generic list
	Q       string
	Headers []string
	Rows    []ListRow
	NewURL  string
	// form
	FormAction string
	FormFields []FormField
	Message    string
	// maintenance tabs
	Stations []MaintStation
	Appoints []MaintAppoint
}

type StatCard struct{ Label, Value string }
type OrderRow struct{ No, Amount, Status string }
type BarItem struct{ Label string; Count int; Pct int }
type ListRow struct {
	Cells   []template.HTML
	Actions template.HTML
}
type FormField struct {
	Name, Label, Value string
	Type               string
	Options            []string
}
type MaintStation struct {
	ID, Name, City, Addr, Phone string
}
type MaintAppoint struct {
	ID, No, Customer, Phone, Status, Time string
}

func New(db *sql.DB, store *auth.AdminStore) (*Admin, error) {
	cssBytes, _ := fs.ReadFile(web.FS, "static/admin.css")
	sub, err := fs.Sub(web.FS, "templates")
	if err != nil {
		return nil, err
	}
	tpl, err := template.New("").Funcs(template.FuncMap{
		"add": func(a, b int) int { return a + b },
	}).ParseFS(sub, "*.html")
	if err != nil {
		return nil, err
	}
	return &Admin{DB: db, Store: store, tpl: tpl, css: string(cssBytes)}, nil
}

func (a *Admin) base(sess auth.AdminSession) PageData {
	return PageData{Username: sess.Username, CSS: template.CSS(a.css)}
}

func (a *Admin) render(w http.ResponseWriter, name string, data PageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if name == "login" {
		_ = a.tpl.ExecuteTemplate(w, "login.html", data)
		return
	}
	if err := a.tpl.ExecuteTemplate(w, "layout.html", struct {
		PageData
		ContentTemplate string
	}{data, name}); err != nil {
		// layout includes content via nested - use ExecuteTemplate on page
	}
	_ = a.tpl.ExecuteTemplate(w, name+".html", data)
}

func (a *Admin) renderPage(w http.ResponseWriter, tplKey string, data PageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var buf strings.Builder
	if err := a.tpl.ExecuteTemplate(&buf, tplKey+"_content", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	data.Body = template.HTML(buf.String())
	if err := a.tpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (a *Admin) require(w http.ResponseWriter, r *http.Request) (auth.AdminSession, bool) {
	tok := auth.AdminTokenFromRequest(r)
	if tok == "" {
		http.Redirect(w, r, "/admin/login", http.StatusFound)
		return auth.AdminSession{}, false
	}
	sess, ok := a.Store.Get(tok)
	if !ok {
		http.Redirect(w, r, "/admin/login", http.StatusFound)
		return auth.AdminSession{}, false
	}
	return sess, true
}

func (a *Admin) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/login", a.LoginGet)
	mux.HandleFunc("POST /admin/login", a.LoginPost)
	mux.HandleFunc("GET /admin/logout", a.Logout)
	mux.HandleFunc("GET /admin", a.Dashboard)
	mux.HandleFunc("GET /admin/vehicles", a.VehiclesList)
	mux.HandleFunc("GET /admin/vehicles/new", a.VehicleForm)
	mux.HandleFunc("POST /admin/vehicles/save", a.VehicleSave)
	mux.HandleFunc("GET /admin/vehicles/edit", a.VehicleForm)
	mux.HandleFunc("POST /admin/vehicles/delete", a.VehicleDelete)
	mux.HandleFunc("POST /admin/vehicles/toggle", a.VehicleToggle)
	mux.HandleFunc("GET /admin/stations", a.StationsList)
	mux.HandleFunc("POST /admin/stations/save", a.StationSave)
	mux.HandleFunc("POST /admin/stations/delete", a.StationDelete)
	mux.HandleFunc("GET /admin/piles", a.PilesList)
	mux.HandleFunc("POST /admin/piles/state", a.PileState)
	mux.HandleFunc("GET /admin/charging-orders", a.ChargingOrders)
	mux.HandleFunc("GET /admin/ride-orders", a.RideOrders)
	mux.HandleFunc("GET /admin/users", a.UsersList)
	mux.HandleFunc("POST /admin/users/toggle", a.UserToggle)
	mux.HandleFunc("GET /admin/maintenance", a.Maintenance)
	mux.HandleFunc("POST /admin/maintenance/status", a.MaintStatus)
	mux.HandleFunc("GET /admin/batteries", a.Batteries)
	mux.HandleFunc("GET /admin/tire-pressure", a.TirePressure)
	a.registerV2(mux)
}

func (a *Admin) LoginGet(w http.ResponseWriter, r *http.Request) {
	d := a.base(auth.AdminSession{})
	d.CSS = template.CSS(a.css)
	_ = a.tpl.ExecuteTemplate(w, "login.html", d)
}

func (a *Admin) LoginPost(w http.ResponseWriter, r *http.Request) {
	user := r.FormValue("username")
	pass := r.FormValue("password")
	var id int64
	var hash string
	err := a.DB.QueryRow(`SELECT id,password FROM ev_admin WHERE username=?`, user).Scan(&id, &hash)
	d := a.base(auth.AdminSession{})
	d.CSS = template.CSS(a.css)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)) != nil {
		d.Error = "用户名或密码错误"
		_ = a.tpl.ExecuteTemplate(w, "login.html", d)
		return
	}
	tok, _ := a.Store.Create(id, user)
	auth.SetAdminCookie(w, tok)
	http.Redirect(w, r, "/admin", http.StatusFound)
}

func (a *Admin) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearAdminCookie(w)
	if t := auth.AdminTokenFromRequest(r); t != "" {
		a.Store.Delete(t)
	}
	http.Redirect(w, r, "/admin/login", http.StatusFound)
}

func (a *Admin) Dashboard(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "数据看板"
	d.Nav = "dashboard"
	var cars, freeCars, stations, piles, freePiles, users, todayOrders int
	var revenue float64
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle`).Scan(&cars)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE status=1`).Scan(&freeCars)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_station`).Scan(&stations)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_pile`).Scan(&piles)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_pile WHERE pile_state=3`).Scan(&freePiles)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM sys_user`).Scan(&users)
	today := time.Now().Format("2006-01-02")
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE DATE(create_time)=?`, today).Scan(&todayOrders)
	_ = a.DB.QueryRow(`SELECT COALESCE(SUM(payment_amount),0) FROM ev_charging_order WHERE order_type=3`).Scan(&revenue)
	d.Stats = []StatCard{
		{"车辆总数", strconv.Itoa(cars)}, {"空闲车辆", strconv.Itoa(freeCars)},
		{"充电站", strconv.Itoa(stations)}, {"充电桩", strconv.Itoa(piles)},
		{"空闲桩", strconv.Itoa(freePiles)}, {"注册用户", strconv.Itoa(users)},
		{"今日充电订单", strconv.Itoa(todayOrders)}, {"累计营收(元)", fmt.Sprintf("%.2f", revenue)},
	}
	rows, _ := a.DB.Query(`SELECT order_no,total_amount,order_type FROM ev_charging_order ORDER BY order_id DESC LIMIT 10`)
	for rows.Next() {
		var no string
		var amt float64
		var ot int
		_ = rows.Scan(&no, &amt, &ot)
		d.ChargeOrders = append(d.ChargeOrders, OrderRow{no, fmt.Sprintf("%.2f", amt), labels.ChargingOrderType(ot)})
	}
	_ = rows.Close()
	rrows, _ := a.DB.Query(`SELECT ride_no,amount,status FROM ev_ride_order ORDER BY ride_id DESC LIMIT 10`)
	for rrows.Next() {
		var no string
		var amt float64
		var st int
		_ = rrows.Scan(&no, &amt, &st)
		d.RideOrders = append(d.RideOrders, OrderRow{no, fmt.Sprintf("%.2f", amt), labels.RideStatus(st)})
	}
	_ = rrows.Close()
	brows, _ := a.DB.Query(`SELECT s.station_name, COUNT(*) c FROM ev_pile p JOIN ev_station s ON p.station_id=s.station_id GROUP BY s.station_id`)
	maxC := 1
	type bar struct{ l string; c int }
	var bars []bar
	for brows.Next() {
		var l string
		var c int
		_ = brows.Scan(&l, &c)
		if c > maxC {
			maxC = c
		}
		bars = append(bars, bar{l, c})
	}
	_ = brows.Close()
	for _, b := range bars {
		d.BarData = append(d.BarData, BarItem{b.l, b.c, b.c * 100 / maxC})
	}
	a.renderPage(w, "dashboard", d)
}

func (a *Admin) VehiclesList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	q := r.URL.Query().Get("q")
	d := a.base(sess)
	d.Title = "车辆管理"
	d.Nav = "vehicles"
	d.Q = q
	d.Headers = []string{"ID", "品牌", "型号", "车牌", "性质", "月租价", "状态"}
	d.NewURL = "/admin/vehicles/new"
	sqlQ := `SELECT car_id,car_name,car_models,license_tag,plate_nature,monthly_rent_price,status FROM ev_vehicle WHERE 1=1`
	args := []any{}
	if q != "" {
		sqlQ += ` AND (car_name LIKE ? OR license_tag LIKE ?)`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	sqlQ += ` ORDER BY car_id DESC LIMIT 50`
	rows, _ := a.DB.Query(sqlQ, args...)
	for rows.Next() {
		var id, st, nature int
		var name, model, lic string
		var rent float64
		_ = rows.Scan(&id, &name, &model, &lic, &nature, &rent, &st)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(model), template.HTML(lic), template.HTML(labels.PlateNature(nature)), template.HTML(fmt.Sprintf("%.0f", rent)), template.HTML(strconv.Itoa(st))},
			Actions: template.HTML(fmt.Sprintf(`<a href="/admin/vehicles/edit?id=%d">编辑</a>
<form class="inline" method="POST" action="/admin/vehicles/delete"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-danger">删除</button></form>
<form class="inline" method="POST" action="/admin/vehicles/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-secondary">切换状态</button></form>`, id, id, id)),
		})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) VehicleForm(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "编辑车辆"
	d.Nav = "vehicles"
	id := r.URL.Query().Get("id")
	name, model, lic := "", "", ""
	if id != "" {
		_ = a.DB.QueryRow(`SELECT car_name,car_models,license_tag FROM ev_vehicle WHERE car_id=?`, id).Scan(&name, &model, &lic)
	}
	d.FormAction = "/admin/vehicles/save"
	d.FormFields = []FormField{
		{"id", "ID（新建留空）", id, "text", nil},
		{"car_name", "品牌", name, "text", nil},
		{"car_models", "型号", model, "text", nil},
		{"license_tag", "车牌", lic, "text", nil},
	}
	a.renderPage(w, "form", d)
}

func (a *Admin) VehicleSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	name := r.FormValue("car_name")
	model := r.FormValue("car_models")
	lic := r.FormValue("license_tag")
	now := timefmt.Now()
	if id == "" {
		_, _ = a.DB.Exec(`INSERT INTO ev_vehicle (car_name,car_models,license_tag,image_paths,status,create_time,update_time) VALUES (?,?,?,'[]',1,?,?)`, name, model, lic, now, now)
	} else {
		_, _ = a.DB.Exec(`UPDATE ev_vehicle SET car_name=?,car_models=?,license_tag=?,update_time=? WHERE car_id=?`, name, model, lic, now, id)
	}
	http.Redirect(w, r, "/admin/vehicles", http.StatusFound)
}

func (a *Admin) VehicleDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_vehicle WHERE car_id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/vehicles", http.StatusFound)
}

func (a *Admin) VehicleToggle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=IF(status=1,5,1) WHERE car_id=?`, id)
	http.Redirect(w, r, "/admin/vehicles", http.StatusFound)
}

func (a *Admin) StationsList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电站管理"
	d.Nav = "stations"
	d.Headers = []string{"ID", "名称", "地址", "电价", "桩数量"}
	rows, _ := a.DB.Query(`SELECT s.station_id,s.station_name,s.address,s.electricity_price,COUNT(p.pile_id) FROM ev_station s LEFT JOIN ev_pile p ON s.station_id=p.station_id GROUP BY s.station_id`)
	for rows.Next() {
		var id int
		var name, addr string
		var price float64
		var cnt int
		_ = rows.Scan(&id, &name, &addr, &price, &cnt)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(addr), template.HTML(fmt.Sprintf("%.2f", price)), template.HTML(strconv.Itoa(cnt))},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/stations/delete"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-danger">删除</button></form>`, id)),
		})
	}
	_ = rows.Close()
	d.NewURL = ""
	a.renderPage(w, "station_form", d)
}

func (a *Admin) StationSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`INSERT INTO ev_station (station_name,address,longitude,latitude,electricity_price,create_time) VALUES (?,?,121.52,38.95,?,?)`,
		r.FormValue("name"), r.FormValue("addr"), r.FormValue("price"), timefmt.Now())
	http.Redirect(w, r, "/admin/stations", http.StatusFound)
}

func (a *Admin) StationDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_station WHERE station_id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/stations", http.StatusFound)
}

func (a *Admin) PilesList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	st := r.URL.Query().Get("state")
	d := a.base(sess)
	d.Title = "充电桩管理"
	d.Nav = "piles"
	d.Headers = []string{"ID", "名称", "编号", "站点", "状态"}
	q := `SELECT p.pile_id,p.pile_name,p.pile_no,s.station_name,p.pile_state FROM ev_pile p JOIN ev_station s ON p.station_id=s.station_id WHERE 1=1`
	args := []any{}
	if st != "" {
		q += ` AND p.pile_state=?`
		args = append(args, st)
	}
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, state int
		var name, no, sn string
		_ = rows.Scan(&id, &name, &no, &sn, &state)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(no), template.HTML(sn), template.HTML(labels.PileState(state))},
			Actions: template.HTML(fmt.Sprintf(`<form method="POST" action="/admin/piles/state"><input type="hidden" name="id" value="%d">
<select name="state"><option value="3">空闲</option><option value="2">运行中</option><option value="5">连接中</option><option value="1">报警</option></select>
<button class="btn btn-sm">更新</button></form>`, id)),
		})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) PileState(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_pile SET pile_state=? WHERE pile_id=?`, r.FormValue("state"), r.FormValue("id"))
	http.Redirect(w, r, "/admin/piles", http.StatusFound)
}

func (a *Admin) ChargingOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "充电订单"
	d.Nav = "charging"
	d.Headers = []string{"ID", "订单号", "用户", "金额", "状态", "创建时间"}
	st := r.URL.Query().Get("status")
	q := `SELECT o.order_id,o.order_no,o.user_id,o.total_amount,o.order_type,o.create_time FROM ev_charging_order o WHERE 1=1`
	args := []any{}
	if st != "" {
		q += ` AND o.order_type=?`
		args = append(args, st)
	}
	q += ` ORDER BY o.order_id DESC LIMIT 100`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id, uid, ot int
		var no string
		var amt float64
		var ct time.Time
		_ = rows.Scan(&id, &no, &uid, &amt, &ot, &ct)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				template.HTML(strconv.Itoa(id)), template.HTML(no), template.HTML(strconv.Itoa(uid)),
				template.HTML(fmt.Sprintf("%.2f", amt)), template.HTML(labels.ChargingOrderType(ot)), template.HTML(timefmt.Format(ct)),
			},
		})
	}
	_ = rows.Close()
	a.renderPage(w, "filter_list", d)
}

func (a *Admin) RideOrders(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "骑行订单"
	d.Nav = "rides"
	d.Headers = []string{"ID", "订单号", "用户", "金额", "状态", "创建时间"}
	rows, _ := a.DB.Query(`SELECT ride_id,ride_no,user_id,amount,status,create_time FROM ev_ride_order ORDER BY ride_id DESC LIMIT 100`)
	for rows.Next() {
		var id, uid, st int
		var no string
		var amt float64
		var ct time.Time
		_ = rows.Scan(&id, &no, &uid, &amt, &st, &ct)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				template.HTML(strconv.Itoa(id)), template.HTML(no), template.HTML(strconv.Itoa(uid)),
				template.HTML(fmt.Sprintf("%.2f", amt)), template.HTML(labels.RideStatus(st)), template.HTML(timefmt.Format(ct)),
			},
		})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) UsersList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "用户管理"
	d.Nav = "users"
	d.Headers = []string{"ID", "用户名", "昵称", "手机", "状态"}
	rows, _ := a.DB.Query(`SELECT user_id,user_name,nick_name,phonenumber,status FROM sys_user ORDER BY user_id DESC LIMIT 100`)
	for rows.Next() {
		var id int
		var un, nick, phone, status string
		_ = rows.Scan(&id, &un, &nick, &phone, &status)
		stLabel := "正常"
		if status != "0" {
			stLabel = "停用"
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(un), template.HTML(nick), template.HTML(phone), template.HTML(stLabel)},
			Actions: template.HTML(fmt.Sprintf(`<form method="POST" action="/admin/users/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm">启用/停用</button></form>`, id)),
		})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) UserToggle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE sys_user SET status=IF(status='0','1','0') WHERE user_id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/users", http.StatusFound)
}

func (a *Admin) Maintenance(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "维保管理"
	d.Nav = "maint"
	rows, _ := a.DB.Query(`SELECT id,service_station_name,city,address,phone FROM ev_maintenance_station`)
	for rows.Next() {
		var id int
		var name, city, addr, phone string
		_ = rows.Scan(&id, &name, &city, &addr, &phone)
		d.Stations = append(d.Stations, MaintStation{strconv.Itoa(id), name, city, addr, phone})
	}
	_ = rows.Close()
	arows, _ := a.DB.Query(`SELECT id,appoint_no,customer_name,customer_phone,status,maintenance_time FROM ev_maintenance_appointment ORDER BY id DESC`)
	for arows.Next() {
		var id, st int
		var no, cname, phone string
		var mt sql.NullTime
		_ = arows.Scan(&id, &no, &cname, &phone, &st, &mt)
		d.Appoints = append(d.Appoints, MaintAppoint{strconv.Itoa(id), no, cname, phone, strconv.Itoa(st), timefmt.Format(mt.Time)})
	}
	_ = arows.Close()
	a.renderPage(w, "maintenance", d)
}

func (a *Admin) MaintStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_maintenance_appointment SET status=? WHERE id=?`, r.FormValue("status"), r.FormValue("id"))
	http.Redirect(w, r, "/admin/maintenance", http.StatusFound)
}

func (a *Admin) Batteries(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "电池与换电"
	d.Nav = "batteries"
	d.Headers = []string{"电池ID", "编号", "容量", "SOC", "状态"}
	rows, _ := a.DB.Query(`SELECT battery_id,battery_no,capacity,soc,status FROM ev_battery LIMIT 50`)
	for rows.Next() {
		var id, soc, st int
		var no string
		var cap float64
		_ = rows.Scan(&id, &no, &cap, &soc, &st)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			template.HTML(strconv.Itoa(id)), template.HTML(no), template.HTML(fmt.Sprintf("%.2f", cap)),
			template.HTML(strconv.Itoa(soc)), template.HTML(strconv.Itoa(st)),
		}})
	}
	_ = rows.Close()
	d.Headers = append([]string{}, d.Headers...)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) TirePressure(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "胎压检测"
	d.Nav = "tire"
	d.Headers = []string{"ID", "车辆", "位置", "胎压", "温度", "预警"}
	rows, _ := a.DB.Query(`SELECT id,car_id,tire_position,pressure,temperature,warning_level FROM ev_tire_pressure ORDER BY id DESC LIMIT 50`)
	for rows.Next() {
		var id, car, wl int
		var pos string
		var p, t float64
		_ = rows.Scan(&id, &car, &pos, &p, &t, &wl)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			template.HTML(strconv.Itoa(id)), template.HTML(strconv.Itoa(car)), template.HTML(pos),
			template.HTML(fmt.Sprintf("%.2f", p)), template.HTML(fmt.Sprintf("%.1f", t)), template.HTML(strconv.Itoa(wl)),
		}})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}