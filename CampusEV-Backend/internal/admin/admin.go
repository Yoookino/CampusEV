package admin

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/store"
	"campus-ev/web"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/bcrypt"
)

type Admin struct {
	DB    *store.DB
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
	Q         string
	Headers   []string
	Rows      []ListRow
	NewURL    string
	ListURL   string
	Filters   []FilterField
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
type BarItem struct {
	Label string
	Count int
	Pct   int
}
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

func New(db *store.DB, sessions *auth.AdminStore) (*Admin, error) {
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
	return &Admin{DB: db, Store: sessions, tpl: tpl, css: string(cssBytes)}, nil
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
	adminDoc := a.one("ev_admin", bson.M{"username": user})
	d := a.base(auth.AdminSession{})
	d.CSS = template.CSS(a.css)
	if adminDoc == nil || bcrypt.CompareHashAndPassword([]byte(ds(adminDoc, "password")), []byte(pass)) != nil {
		d.Error = "用户名或密码错误"
		_ = a.tpl.ExecuteTemplate(w, "login.html", d)
		return
	}
	tok, _ := a.Store.Create(di(adminDoc, "id"), user)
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

func facetCount(row bson.M, key string) int64 {
	lists := store.SubList(row, key)
	if len(lists) == 0 {
		return 0
	}
	return di(lists[0], "n")
}

func (a *Admin) Dashboard(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "数据看板"
	d.Nav = "dashboard"

	cars, freeCars := 0, 0
	if rows, err := a.DB.Aggregate("ev_vehicle", mongo.Pipeline{
		bson.D{{Key: "$facet", Value: bson.M{
			"total": []bson.M{{"$count": "n"}},
			"free":  []bson.M{{"$match": bson.M{"status": 1}}, {"$count": "n"}},
		}}},
	}); err == nil && len(rows) > 0 {
		cars = int(facetCount(rows[0], "total"))
		freeCars = int(facetCount(rows[0], "free"))
	}

	stations, piles, freePiles := 0, 0, 0
	if rows, err := a.DB.Aggregate("ev_station", mongo.Pipeline{
		bson.D{{Key: "$facet", Value: bson.M{
			"stations": []bson.M{{"$count": "n"}},
			"pile_total": []bson.M{
				{"$project": bson.M{"n": bson.M{"$size": bson.M{"$ifNull": []any{"$piles", bson.A{}}}}}},
				{"$group": bson.M{"_id": nil, "n": bson.M{"$sum": "$n"}}},
			},
			"pile_free": []bson.M{
				{"$project": bson.M{"n": bson.M{"$size": bson.M{"$filter": bson.M{
					"input": bson.M{"$ifNull": []any{"$piles", bson.A{}}},
					"as":    "p",
					"cond":  bson.M{"$eq": []any{"$$p.pile_state", 3}},
				}}}}},
				{"$group": bson.M{"_id": nil, "n": bson.M{"$sum": "$n"}}},
			},
		}}},
	}); err == nil && len(rows) > 0 {
		stations = int(facetCount(rows[0], "stations"))
		piles = int(facetCount(rows[0], "pile_total"))
		freePiles = int(facetCount(rows[0], "pile_free"))
	}

	users := int(a.count("sys_user", bson.M{}))
	todayStart := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.Local)
	todayOrders, revenue := 0, 0.0
	if rows, err := a.DB.Aggregate("ev_charging_order", mongo.Pipeline{
		bson.D{{Key: "$facet", Value: bson.M{
			"today": []bson.M{
				{"$match": bson.M{"create_time": bson.M{"$gte": todayStart}}},
				{"$count": "n"},
			},
			"revenue": []bson.M{
				{"$match": bson.M{"order_type": 3}},
				{"$group": bson.M{"_id": nil, "s": bson.M{"$sum": "$payment_amount"}}},
			},
		}}},
	}); err == nil && len(rows) > 0 {
		todayOrders = int(facetCount(rows[0], "today"))
		if rev := store.SubList(rows[0], "revenue"); len(rev) > 0 {
			revenue = biz.FenToYuan(store.Int64(rev[0], "s"))
		}
	}

	d.Stats = []StatCard{
		{"车辆总数", strconv.Itoa(cars)}, {"空闲车辆", strconv.Itoa(freeCars)},
		{"充电站", strconv.Itoa(stations)}, {"充电桩", strconv.Itoa(piles)},
		{"空闲桩", strconv.Itoa(freePiles)}, {"注册用户", strconv.Itoa(users)},
		{"今日充电订单", strconv.Itoa(todayOrders)}, {"累计营收(元)", fmt.Sprintf("%.2f", revenue)},
	}
	for _, doc := range a.docs("ev_charging_order", bson.M{}, bson.D{{Key: "order_id", Value: -1}}, 10) {
		d.ChargeOrders = append(d.ChargeOrders, OrderRow{ds(doc, "order_no"), fmt.Sprintf("%.2f", dYuan(doc, "total_amount")), labels.ChargingOrderType(int(di(doc, "order_type")))})
	}
	for _, doc := range a.docs("ev_ride_order", bson.M{}, bson.D{{Key: "ride_id", Value: -1}}, 10) {
		d.RideOrders = append(d.RideOrders, OrderRow{ds(doc, "ride_no"), fmt.Sprintf("%.2f", dYuan(doc, "amount")), labels.RideStatus(int(di(doc, "status")))})
	}
	maxC := 1
	type bar struct {
		l string
		c int
	}
	var bars []bar
	for _, st := range a.docs("ev_station", bson.M{}, bson.D{{Key: "station_id", Value: 1}}, 0) {
		c := len(store.SubList(st, "piles"))
		if c > maxC {
			maxC = c
		}
		bars = append(bars, bar{ds(st, "station_name"), c})
	}
	for _, b := range bars {
		d.BarData = append(d.BarData, BarItem{b.l, b.c, b.c * 100 / maxC})
	}
	a.renderPage(w, "dashboard", d)
}

// CRUD handlers: admin_v4_*.go
