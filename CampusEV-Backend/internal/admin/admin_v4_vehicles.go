package admin

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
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
	q := `SELECT v.car_id, v.car_name, v.car_models, v.license_tag, v.plate_nature, c.name,
		COALESCE(u.phonenumber,''), v.monthly_rent_price, v.condition_label, v.status
		FROM ev_vehicle v
		LEFT JOIN ev_campus c ON v.campus_id=c.id
		LEFT JOIN sys_user u ON v.owner_user_id=u.user_id
		WHERE 1=1`
	var args []any
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (v.car_name LIKE ? OR v.car_models LIKE ? OR v.license_tag LIKE ? OR v.frame_number LIKE ? OR u.phonenumber LIKE ?)`
		args = append(args, like, like, like, like, like)
	}
	q += ` ORDER BY v.car_id DESC LIMIT 200`
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		d.Message = "查询失败"
		d.MsgOK = false
	} else {
		for rows.Next() {
			var id, nature, st int
			var brand, model, lic, campus, owner, cond string
			var rent float64
			_ = rows.Scan(&id, &brand, &model, &lic, &nature, &campus, &owner, &rent, &cond, &st)
			licShow := lic + " (" + labelsPlateNature(nature) + ")"
			acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/vehicles/edit?id=%d">编辑</a>`, id)
			acts += deleteConfirmForm("/admin/vehicles/delete", "id", strconv.Itoa(id))
			acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/vehicles/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-secondary" type="submit">空闲/停用</button></form>`, id)
			d.Rows = append(d.Rows, ListRow{
				Cells: []template.HTML{
					h(strconv.Itoa(id)), h(brand), h(model), h(licShow), h(labelsPlateNature(nature)),
					h(campus), h(owner), h(fmt.Sprintf("%.2f", rent)), h(cond), h(vehicleStatusLabel(st)),
				},
				Actions: template.HTML(acts),
			})
		}
		_ = rows.Close()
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

func (a *Admin) vehicleFormFields(id int) []FormField {
	v := map[string]string{
		"plate_city": "福州", "plate_nature": "1", "campus_id": "1", "status": "1",
		"condition_label": "标准型", "monthly_rent_price": "600", "image_paths": "[]",
	}
	if id > 0 {
		var owner, station sql.NullInt64
		var img sql.NullString
		var carName, carModels, lic, plateCity, frame, uid, brand, drive, battBrand, cond, remark string
		var plateNat, totalPow, totalTor, stdMil, conductor, wheelbase, curb, trunk, st, campus int
		var battCap, consume, rent, lon, lat float64
		_ = a.DB.QueryRow(`SELECT car_name,car_models,license_tag,plate_city,plate_nature,campus_id,frame_number,
			unique_identification_of_the_vehicle,the_brand_of_the_vehicle,total_power,total_torque,battery_capacity,
			battery_brand,consume_electricity,standard_total_mileage,drive_type,conductor,wheelbase,curb_weight,trunk_volume,
			condition_label,monthly_rent_price,status,owner_user_id,current_station_id,longitude,latitude,image_paths,remark
			FROM ev_vehicle WHERE car_id=?`, id).Scan(
			&carName, &carModels, &lic, &plateCity, &plateNat, &campus, &frame,
			&uid, &brand, &totalPow, &totalTor, &battCap,
			&battBrand, &consume, &stdMil, &drive, &conductor, &wheelbase, &curb, &trunk,
			&cond, &rent, &st, &owner, &station, &lon, &lat, &img, &remark)
		v["longitude"] = fmt.Sprintf("%g", lon)
		v["latitude"] = fmt.Sprintf("%g", lat)
		v["car_name"] = carName
		v["car_models"] = carModels
		v["license_tag"] = lic
		v["plate_city"] = plateCity
		v["plate_nature"] = strconv.Itoa(plateNat)
		v["campus_id"] = strconv.Itoa(campus)
		v["frame_number"] = frame
		v["unique_identification_of_the_vehicle"] = uid
		v["the_brand_of_the_vehicle"] = brand
		v["total_power"] = strconv.Itoa(totalPow)
		v["total_torque"] = strconv.Itoa(totalTor)
		v["battery_capacity"] = fmt.Sprintf("%g", battCap)
		v["battery_brand"] = battBrand
		v["consume_electricity"] = fmt.Sprintf("%g", consume)
		v["standard_total_mileage"] = strconv.Itoa(stdMil)
		v["drive_type"] = drive
		v["conductor"] = strconv.Itoa(conductor)
		v["wheelbase"] = strconv.Itoa(wheelbase)
		v["curb_weight"] = strconv.Itoa(curb)
		v["trunk_volume"] = strconv.Itoa(trunk)
		v["condition_label"] = cond
		v["monthly_rent_price"] = fmt.Sprintf("%g", rent)
		v["status"] = strconv.Itoa(st)
		v["remark"] = remark
		if owner.Valid {
			v["owner_user_id"] = strconv.FormatInt(owner.Int64, 10)
		}
		if station.Valid {
			v["current_station_id"] = strconv.FormatInt(station.Int64, 10)
		}
		if img.Valid {
			v["image_paths"] = img.String
		}
		v["id"] = strconv.Itoa(id)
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
	owner := formInt64(r.FormValue("owner_user_id"))
	station := formInt64(r.FormValue("current_station_id"))
	lon := formFloat(r.FormValue("longitude"), 0)
	lat := formFloat(r.FormValue("latitude"), 0)
	if station.Valid && lon == 0 && lat == 0 {
		_ = a.DB.QueryRow(`SELECT longitude, latitude FROM ev_station WHERE station_id=?`, station.Int64).Scan(&lon, &lat)
	}
	now := timefmt.Now()
	core := []any{
		carName, r.FormValue("car_models"), lic, r.FormValue("plate_city"), formInt(r.FormValue("plate_nature"), 1),
		formInt(r.FormValue("campus_id"), 1), r.FormValue("frame_number"), r.FormValue("unique_identification_of_the_vehicle"),
		r.FormValue("the_brand_of_the_vehicle"), formInt(r.FormValue("total_power"), 0), formInt(r.FormValue("total_torque"), 0),
		formFloat(r.FormValue("battery_capacity"), 1), r.FormValue("battery_brand"), formFloat(r.FormValue("consume_electricity"), 0),
		formInt(r.FormValue("standard_total_mileage"), 80), r.FormValue("drive_type"), formInt(r.FormValue("conductor"), 0),
		formInt(r.FormValue("wheelbase"), 0), formInt(r.FormValue("curb_weight"), 0), formInt(r.FormValue("trunk_volume"), 0),
		r.FormValue("condition_label"), rent, formInt(r.FormValue("status"), 1), owner, station, lon, lat,
		r.FormValue("image_paths"), r.FormValue("remark"),
	}
	var err error
	if id == "" {
		args := append(append([]any{}, core...), now, now)
		_, err = a.DB.Exec(`INSERT INTO ev_vehicle (car_name,car_models,license_tag,plate_city,plate_nature,campus_id,frame_number,
			unique_identification_of_the_vehicle,the_brand_of_the_vehicle,total_power,total_torque,battery_capacity,battery_brand,
			consume_electricity,standard_total_mileage,drive_type,conductor,wheelbase,curb_weight,trunk_volume,condition_label,
			monthly_rent_price,status,owner_user_id,current_station_id,longitude,latitude,image_paths,remark,create_time,update_time) VALUES (
			?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, args...)
	} else {
		args := append(append([]any{}, core...), now, id)
		_, err = a.DB.Exec(`UPDATE ev_vehicle SET car_name=?,car_models=?,license_tag=?,plate_city=?,plate_nature=?,campus_id=?,
			frame_number=?,unique_identification_of_the_vehicle=?,the_brand_of_the_vehicle=?,total_power=?,total_torque=?,
			battery_capacity=?,battery_brand=?,consume_electricity=?,standard_total_mileage=?,drive_type=?,conductor=?,
			wheelbase=?,curb_weight=?,trunk_volume=?,condition_label=?,monthly_rent_price=?,status=?,owner_user_id=?,
			current_station_id=?,longitude=?,latitude=?,image_paths=?,remark=?,update_time=? WHERE car_id=?`, args...)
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
	res, err := a.DB.Exec(`DELETE FROM ev_vehicle WHERE car_id=?`, r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/vehicles", "删除失败："+err.Error(), false)
		return
	}
	n, _ := res.RowsAffected()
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
	id := r.FormValue("id")
	var st int
	if err := a.DB.QueryRow(`SELECT status FROM ev_vehicle WHERE car_id=?`, id).Scan(&st); err != nil {
		redirectList(w, r, "/admin/vehicles", "车辆不存在", false)
		return
	}
	newSt := 5
	if st == 5 {
		newSt = 1
	} else if st == 1 {
		newSt = 5
	}
	_, _ = a.DB.Exec(`UPDATE ev_vehicle SET status=?, update_time=? WHERE car_id=?`, newSt, timefmt.Now(), id)
	redirectList(w, r, "/admin/vehicles", "状态已更新", true)
}
