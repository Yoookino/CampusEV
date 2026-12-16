package admin

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/labels"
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
	Q        string
	Headers  []string
	Rows     []ListRow
	NewURL   string
	ListURL  string
	Filters  []FilterField
	EmptyText string
	// form
	FormAction string
	FormFields []FormField
	FormTitle  string
	Message    string
	MsgOK      bool
	DetailRows []DetailRow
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
	Options            []SelectOption
	Checked            bool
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
	a.registerV3(mux)
	a.registerV4(mux)
	a.registerV5(mux)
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

// CRUD handlers: admin_v4_*.go
