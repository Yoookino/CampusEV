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

	"go.mongodb.org/mongo-driver/bson"
)

func (a *Admin) VehiclesList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "车辆管理"
	d.Nav = "vehicles"
	d.ListURL = "/admin/vehicles"
	d.NewURL = "/admin/vehicles/new"
	d.Q = r.URL.Query().Get("q")
	d.Headers = []string{"ID", "品牌", "型号", "车牌", "性质", "校区", "车主", "月租价", "车况", "状态"}
	for _, doc := range a.docs("ev_vehicle", bson.M{}, bson.D{{Key: "car_id", Value: -1}}, 200) {
		owner := a.phoneOf(di(doc, "owner_user_id"))
		if !matchQ(d.Q, ds(doc, "car_name"), ds(doc, "car_models"), ds(doc, "license_tag"), ds(doc, "frame_number"), owner) {
			continue
		}
		id := di(doc, "car_id")
		nature := int(di(doc, "plate_nature"))
		licShow := ds(doc, "license_tag") + " (" + labelsPlateNature(nature) + ")"
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/vehicles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/vehicles/delete", "id", strconv.FormatInt(id, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/vehicles/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-secondary" type="submit">空闲/停用</button></form>`, id)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "car_name")), h(ds(doc, "car_models")), h(licShow), h(labelsPlateNature(nature)),
				h(a.vehicleCampusName(doc)), h(owner), h(fmt.Sprintf("%.2f", dYuan(doc, "monthly_rent_price"))),
				h(ds(doc, "condition_label")), h(vehicleStatusLabel(int(di(doc, "status")))),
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

func labelsPlateNature(n int) string {
	if n == 2 {
		return "私人"
	}
	return "营运"
}

func (a *Admin) vehicleCampusName(doc bson.M) string {
	if name := store.SubStr(doc, "campus", "name"); name != "" {
		return name
	}
	return a.nameOf("ev_campus", "id", di(doc, "campus_id"), "name")
}

func (a *Admin) vehicleFormFields(id int) []FormField {
	v := map[string]string{
		"plate_city": "福州", "plate_nature": "1", "campus_id": "1", "status": "1",
		"condition_label": "标准型", "monthly_rent_price": "600", "image_paths": "[]",
	}
	if id > 0 {
		doc := a.one("ev_vehicle", bson.M{"car_id": int64(id)})
		if doc != nil {
			v["longitude"] = fmt.Sprintf("%g", df(doc, "longitude"))
			v["latitude"] = fmt.Sprintf("%g", df(doc, "latitude"))
			v["car_name"] = ds(doc, "car_name")
			v["car_models"] = ds(doc, "car_models")
			v["license_tag"] = ds(doc, "license_tag")
			v["plate_city"] = ds(doc, "plate_city")
			v["plate_nature"] = strconv.FormatInt(di(doc, "plate_nature"), 10)
			v["campus_id"] = strconv.FormatInt(di(doc, "campus_id"), 10)
			v["frame_number"] = ds(doc, "frame_number")
			v["unique_identification_of_the_vehicle"] = ds(doc, "unique_identification_of_the_vehicle")
			v["the_brand_of_the_vehicle"] = ds(doc, "the_brand_of_the_vehicle")
			v["total_power"] = strconv.FormatInt(di(doc, "total_power"), 10)
			v["total_torque"] = strconv.FormatInt(di(doc, "total_torque"), 10)
			v["battery_capacity"] = fmt.Sprintf("%g", df(doc, "battery_capacity"))
			v["battery_brand"] = ds(doc, "battery_brand")
			v["consume_electricity"] = fmt.Sprintf("%g", df(doc, "consume_electricity"))
			v["standard_total_mileage"] = strconv.FormatInt(di(doc, "standard_total_mileage"), 10)
			v["drive_type"] = ds(doc, "drive_type")
			v["conductor"] = strconv.FormatInt(di(doc, "conductor"), 10)
			v["wheelbase"] = strconv.FormatInt(di(doc, "wheelbase"), 10)
			v["curb_weight"] = strconv.FormatInt(di(doc, "curb_weight"), 10)
			v["trunk_volume"] = strconv.FormatInt(di(doc, "trunk_volume"), 10)
			v["condition_label"] = ds(doc, "condition_label")
			v["monthly_rent_price"] = fmt.Sprintf("%g", dYuan(doc, "monthly_rent_price"))
			v["status"] = strconv.FormatInt(di(doc, "status"), 10)
			v["remark"] = ds(doc, "remark")
			v["owner_user_id"] = idStr(doc, "owner_user_id")
			v["current_station_id"] = idStr(doc, "current_station_id")
			if v["current_station_id"] == "" {
				if sid := store.SubInt(doc, "station", "station_id"); sid > 0 {
					v["current_station_id"] = strconv.FormatInt(sid, 10)
				}
			}
			v["image_paths"] = imageJSON(doc)
			v["id"] = strconv.Itoa(id)
		}
	}
	fields := []FormField{ffHidden("id", v["id"])}
	fields = append(fields,
		ff("car_name", "品牌/名称*", v["car_name"], "text", nil),
		ff("car_models", "型号", v["car_models"], "text", nil),
		ff("license_tag", "车牌*", v["license_tag"], "text", nil),
		ff("plate_city", "上牌城市", v["plate_city"], "text", nil),
		ffSelect("plate_nature", "性质", v["plate_nature"], plateNatureOpts()),
		ffSelect("campus_id", "校区", v["campus_id"], a.selectCampuses()),
		ff("frame_number", "车架号", v["frame_number"], "text", nil),
		ff("unique_identification_of_the_vehicle", "车辆唯一标识", v["unique_identification_of_the_vehicle"], "text", nil),
		ff("the_brand_of_the_vehicle", "厂商品牌", v["the_brand_of_the_vehicle"], "text", nil),
		ff("total_power", "总功率", v["total_power"], "number", nil),
		ff("total_torque", "总扭矩", v["total_torque"], "number", nil),
		ff("battery_capacity", "电池容量", v["battery_capacity"], "number", nil),
		ff("battery_brand", "电池品牌", v["battery_brand"], "text", nil),
		ff("consume_electricity", "电耗", v["consume_electricity"], "number", nil),
		ff("standard_total_mileage", "标称里程", v["standard_total_mileage"], "number", nil),
		ff("drive_type", "驱动方式", v["drive_type"], "text", nil),
		ff("conductor", "车长(mm)", v["conductor"], "number", nil),
		ff("wheelbase", "轴距", v["wheelbase"], "number", nil),
		ff("curb_weight", "整备质量", v["curb_weight"], "number", nil),
		ff("trunk_volume", "后备箱容积", v["trunk_volume"], "number", nil),
		ffSelect("condition_label", "车况", v["condition_label"], conditionLabelOpts()),
		ff("monthly_rent_price", "月租价(450-900)", v["monthly_rent_price"], "number", nil),
		ffSelect("status", "状态", v["status"], vehicleStatusOpts()),
		ffSelect("owner_user_id", "车主", v["owner_user_id"], a.selectUsers()),
		ffSelect("current_station_id", "当前站点（空表示站点外）", v["current_station_id"], a.selectStations()),
		ff("longitude", "经度", v["longitude"], "number", nil),
		ff("latitude", "纬度", v["latitude"], "number", nil),
		ff("image_paths", "图片路径JSON", v["image_paths"], "textarea", nil),
		ff("remark", "备注", v["remark"], "textarea", nil),
	)
	return fields
}

func (a *Admin) VehicleForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	title := "新增车辆"
	if id > 0 {
		title = "编辑车辆"
	}
	renderFormPage(a, w, r, "vehicles", title, "/admin/vehicles", "/admin/vehicles/save", a.vehicleFormFields(id))
}

func (a *Admin) VehicleSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	carName := strings.TrimSpace(r.FormValue("car_name"))
	lic := strings.TrimSpace(r.FormValue("license_tag"))
	if carName == "" || lic == "" {
		redirectList(w, r, "/admin/vehicles", "保存失败：品牌与车牌必填", false)
		return
	}
	rent := formFloat(r.FormValue("monthly_rent_price"), 600)
	if rent < 450 || rent > 900 {
		redirectList(w, r, "/admin/vehicles", "保存失败：月租价须在450-900之间", false)
		return
	}
	station := formInt64(r.FormValue("current_station_id"))
	lon := formFloat(r.FormValue("longitude"), 0)
	lat := formFloat(r.FormValue("latitude"), 0)
	var stationSnap any
	if station.Valid && station.Int64 > 0 {
		if st := a.one("ev_station", bson.M{"station_id": station.Int64}); st != nil {
			if lon == 0 && lat == 0 {
				lon, lat = df(st, "longitude"), df(st, "latitude")
			}
			stationSnap = bson.M{
				"station_id": station.Int64, "station_name": ds(st, "station_name"),
				"longitude": df(st, "longitude"), "latitude": df(st, "latitude"),
			}
		}
	}
	campusID := int64(formInt(r.FormValue("campus_id"), 1))
	campusName := a.nameOf("ev_campus", "id", campusID, "name")
	now := timefmt.Now()
	doc := bson.M{
		"car_name": carName, "car_models": r.FormValue("car_models"), "license_tag": lic, "plate_city": r.FormValue("plate_city"),
		"plate_nature": int64(formInt(r.FormValue("plate_nature"), 1)), "campus_id": campusID,
		"frame_number": r.FormValue("frame_number"), "unique_identification_of_the_vehicle": r.FormValue("unique_identification_of_the_vehicle"),
		"the_brand_of_the_vehicle": r.FormValue("the_brand_of_the_vehicle"), "total_power": formInt(r.FormValue("total_power"), 0),
		"total_torque": formInt(r.FormValue("total_torque"), 0), "battery_capacity": formFloat(r.FormValue("battery_capacity"), 1),
		"battery_brand": r.FormValue("battery_brand"), "consume_electricity": formFloat(r.FormValue("consume_electricity"), 0),
		"standard_total_mileage": formInt(r.FormValue("standard_total_mileage"), 80), "drive_type": r.FormValue("drive_type"),
		"conductor": formInt(r.FormValue("conductor"), 0), "wheelbase": formInt(r.FormValue("wheelbase"), 0),
		"curb_weight": formInt(r.FormValue("curb_weight"), 0), "trunk_volume": formInt(r.FormValue("trunk_volume"), 0),
		"condition_label": r.FormValue("condition_label"), "monthly_rent_price": biz.YuanToFen(rent), "status": formInt(r.FormValue("status"), 1),
		"owner_user_id": formNull(r.FormValue("owner_user_id")), "current_station_id": formNull(r.FormValue("current_station_id")),
		"longitude": lon, "latitude": lat, "image_paths": imagesField(r.FormValue("image_paths")), "remark": r.FormValue("remark"), "update_time": now,
		"campus":  bson.M{"id": campusID, "name": campusName},
		"station": stationSnap,
	}
	doc["search_terms"] = store.VehicleSearchTerms(doc)
	var err error
	if id == "" {
		doc["create_time"] = now
		doc["health"] = bson.M{
			"score": 80, "label": "良好", "tire_score": 90, "battery_score": 80,
			"brake_score": 80, "battery_soc": 80, "battery_health": 100, "battery_status": 0,
			"tire_warning": 0, "brake_count": 0, "offline": false, "offline_reason": "", "updated_at": now,
		}
		_, err = a.DB.InsertAuto("ev_vehicle", "car_id", doc)
	} else {
		_, err = a.DB.Set("ev_vehicle", bson.M{"car_id": id64(id)}, doc)
	}
	if err != nil {
		redirectList(w, r, "/admin/vehicles", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/vehicles", "保存成功", true)
}

func (a *Admin) VehicleDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	n, err := a.DB.DeleteOne("ev_vehicle", bson.M{"car_id": id64(r.FormValue("id"))})
	if err != nil {
		redirectList(w, r, "/admin/vehicles", "删除失败："+err.Error(), false)
		return
	}
	if n == 0 {
		redirectList(w, r, "/admin/vehicles", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/vehicles", "已删除", true)
}

func (a *Admin) VehicleToggle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := id64(r.FormValue("id"))
	doc := a.one("ev_vehicle", bson.M{"car_id": id})
	if doc == nil {
		redirectList(w, r, "/admin/vehicles", "车辆不存在", false)
		return
	}
	st := int(di(doc, "status"))
	newSt := 5
	if st == 5 {
		newSt = 1
	} else if st == 1 {
		newSt = 5
	}
	_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": id}, bson.M{"status": newSt, "update_time": timefmt.Now()})
	redirectList(w, r, "/admin/vehicles", "状态已更新", true)
}
