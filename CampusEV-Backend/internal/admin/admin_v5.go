package admin

import (
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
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
	for _, doc := range a.docs("ev_swap_cabinet", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		if !matchQ(d.Q, ds(doc, "name"), ds(doc, "cabinet_no"), ds(doc, "address")) {
			continue
		}
		id := di(doc, "id")
		st := "停用"
		if di(doc, "status") == 1 {
			st = "运行中"
		}
		ready := a.count("ev_battery", bson.M{"cabinet_id": id, "status": bson.M{"$in": []int{1, 3}}, "soc": bson.M{"$gte": 80}})
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/swap-cabinets/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/swap-cabinets/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "cabinet_no")), h(ds(doc, "name")), h(strconv.FormatInt(di(doc, "campus_id"), 10)),
				h(a.nameOf("ev_station", "station_id", di(doc, "station_id"), "station_name")), h(ds(doc, "address")),
				h(strconv.FormatInt(ready, 10)), h(st),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) SwapCabinetForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"status": "1", "campus_id": "1"}
	if id > 0 {
		if doc := a.one("ev_swap_cabinet", bson.M{"id": int64(id)}); doc != nil {
			vals["id"] = strconv.Itoa(id)
			vals["cabinet_no"] = ds(doc, "cabinet_no")
			vals["name"] = ds(doc, "name")
			vals["campus_id"] = strconv.FormatInt(di(doc, "campus_id"), 10)
			vals["address"] = ds(doc, "address")
			vals["longitude"] = fmt.Sprintf("%.6f", df(doc, "longitude"))
			vals["latitude"] = fmt.Sprintf("%.6f", df(doc, "latitude"))
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["station_id"] = idStr(doc, "station_id")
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
	no := strings.TrimSpace(r.FormValue("cabinet_no"))
	name := strings.TrimSpace(r.FormValue("name"))
	if no == "" || name == "" {
		redirectList(w, r, "/admin/swap-cabinets", "编号和名称必填", false)
		return
	}
	doc := bson.M{
		"cabinet_no": no, "name": name, "campus_id": formInt(r.FormValue("campus_id"), 1),
		"station_id": formNull(r.FormValue("station_id")), "address": r.FormValue("address"),
		"longitude": formFloat(r.FormValue("longitude"), 0), "latitude": formFloat(r.FormValue("latitude"), 0),
		"status": formInt(r.FormValue("status"), 1),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_swap_cabinet", "id", doc)
	} else {
		_, err = a.DB.Set("ev_swap_cabinet", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	id := id64(r.FormValue("id"))
	if _, err := a.DB.SetMany("ev_battery", bson.M{"cabinet_id": id}, bson.M{"cabinet_id": nil}); err != nil {
		redirectList(w, r, "/admin/swap-cabinets", "删除失败："+err.Error(), false)
		return
	}
	if _, err := a.DB.DeleteOne("ev_swap_cabinet", bson.M{"id": id}); err != nil {
		redirectList(w, r, "/admin/swap-cabinets", "删除失败："+err.Error(), false)
		return
	}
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
	var ratings []bson.M
	pipe := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"brake_rating": bson.M{"$exists": true}}}},
		{{Key: "$project", Value: bson.M{
			"_id": 0, "id": "$brake_rating.id", "user_id": "$brake_rating.user_id", "car_id": "$brake_rating.car_id",
			"ride_id": "$brake_rating.ride_id", "score": "$brake_rating.score",
			"comment": "$brake_rating.comment", "create_time": "$brake_rating.create_time",
		}}},
	}
	for _, coll := range []string{"ev_ride_order", "ev_maintenance_appointment"} {
		rows, err := a.DB.Aggregate(coll, pipe)
		if err == nil {
			ratings = append(ratings, rows...)
		}
	}
	sort.Slice(ratings, func(i, j int) bool { return di(ratings[i], "id") > di(ratings[j], "id") })
	if len(ratings) > 200 {
		ratings = ratings[:200]
	}
	for _, doc := range ratings {
		phone := a.phoneOf(di(doc, "user_id"))
		plate := a.plateOf(di(doc, "car_id"))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(di(doc, "id"), 10)), h(phone), h(plate),
				h(strconv.FormatInt(di(doc, "ride_id"), 10)), h(strconv.FormatInt(di(doc, "score"), 10)),
				h(ds(doc, "comment")), h(docTime(doc, "create_time")),
			},
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}
