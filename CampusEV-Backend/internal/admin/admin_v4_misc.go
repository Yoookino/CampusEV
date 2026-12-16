package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *Admin) FaultReportForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"fault_type": "1", "status": "0", "images": "[]"}
	if id > 0 {
		var oid sql.NullInt64
		var carID, uid, ft, st int
		var desc, loc, remark, handler, imgs string
		_ = a.DB.QueryRow(`SELECT car_id,user_id,order_id,fault_type,description,location_text,status,handle_remark,handler,images FROM ev_fault_report WHERE id=?`, id).
			Scan(&carID, &uid, &oid, &ft, &desc, &loc, &st, &remark, &handler, &imgs)
		vals["car_id"] = strconv.Itoa(carID)
		vals["user_id"] = strconv.Itoa(uid)
		vals["fault_type"] = strconv.Itoa(ft)
		vals["description"] = desc
		vals["location_text"] = loc
		vals["status"] = strconv.Itoa(st)
		vals["handle_remark"] = remark
		vals["handler"] = handler
		vals["images"] = imgs
		if oid.Valid {
			vals["order_id"] = strconv.FormatInt(oid.Int64, 10)
		}
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增故障申报"
	if id > 0 {
		title = "编辑故障申报"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("car_id", "车辆", vals["car_id"], a.selectVehicles()),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ff("order_id", "关联订单ID", vals["order_id"], "number", nil),
		ffSelect("fault_type", "类型", vals["fault_type"], faultTypeOpts()),
		ff("description", "描述", vals["description"], "textarea", nil),
		ff("location_text", "位置", vals["location_text"], "text", nil),
		ffSelect("status", "状态", vals["status"], faultStatusOpts()),
		ff("handle_remark", "处理备注", vals["handle_remark"], "textarea", nil),
		ff("handler", "处理人", vals["handler"], "text", nil),
		ff("images", "图片JSON", vals["images"], "textarea", nil),
	}
	renderFormPage(a, w, r, "fault-reports", title, "/admin/fault-reports", "/admin/fault-reports/save", fields)
}

func (a *Admin) FaultReportSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	now := timefmt.Now()
	reportNo := fmt.Sprintf("FR%d", time.Now().UnixNano())
	args := []any{
		formInt64(r.FormValue("car_id")).Int64, formInt64(r.FormValue("user_id")).Int64, formInt64(r.FormValue("order_id")),
		formInt(r.FormValue("fault_type"), 1), r.FormValue("description"), r.FormValue("location_text"),
		formInt(r.FormValue("status"), 0), r.FormValue("handle_remark"), r.FormValue("handler"), r.FormValue("images"),
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_fault_report (report_no,user_id,car_id,order_id,fault_type,description,location_text,status,handle_remark,handler,images,create_time,update_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			reportNo, args[1], args[0], args[2], args[3], args[4], args[5], args[6], args[7], args[8], args[9], now, now)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_fault_report SET car_id=?,user_id=?,order_id=?,fault_type=?,description=?,location_text=?,status=?,handle_remark=?,handler=?,images=?,update_time=? WHERE id=?`,
			append(args, now, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/fault-reports", "保存失败："+err.Error(), false)
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, formInt64(r.FormValue("car_id")).Int64)
	redirectList(w, r, "/admin/fault-reports", "保存成功", true)
}

func (a *Admin) FaultReportDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	var carID int64
	_ = a.DB.QueryRow(`SELECT car_id FROM ev_fault_report WHERE id=?`, r.FormValue("id")).Scan(&carID)
	_, _ = a.DB.Exec(`DELETE FROM ev_fault_report WHERE id=?`, r.FormValue("id"))
	if carID > 0 {
		biz.SyncVehicleOpsStatus(a.DB, carID)
	}
	redirectList(w, r, "/admin/fault-reports", "已删除", true)
}

func (a *Admin) PassProductForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"active": "1", "sort": "0", "count": "10", "valid_days": "30", "price": "9.9"}
	if id > 0 {
		var active int
		var name, desc string
		var cnt, days, sort int
		var price float64
		_ = a.DB.QueryRow(`SELECT name,count,valid_days,price,description,active,sort FROM ev_pass_product WHERE id=?`, id).
			Scan(&name, &cnt, &days, &price, &desc, &active, &sort)
		vals["name"] = name
		vals["count"] = strconv.Itoa(cnt)
		vals["valid_days"] = strconv.Itoa(days)
		vals["price"] = fmt.Sprintf("%g", price)
		vals["description"] = desc
		vals["sort"] = strconv.Itoa(sort)
		vals["active"] = strconv.Itoa(active)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增卡券"
	if id > 0 {
		title = "编辑卡券"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("name", "名称*", vals["name"], "text", nil),
		ff("count", "次数*", vals["count"], "number", nil),
		ff("valid_days", "有效天*", vals["valid_days"], "number", nil),
		ff("price", "价格*", vals["price"], "number", nil),
		ff("description", "描述", vals["description"], "textarea", nil),
		ffSelect("active", "启用", vals["active"], enabledOpts()),
		ff("sort", "排序", vals["sort"], "number", nil),
	}
	renderFormPage(a, w, r, "pass", title, "/admin/pass-products", "/admin/pass-products/save", fields)
}

func (a *Admin) CreditRulesList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "信用扣分规则"
	d.Nav = "credit"
	d.ListURL = "/admin/credit/rules"
	d.NewURL = "/admin/credit/rules/new"
	d.Headers = []string{"ID", "代码", "名称", "分类", "分数", "启用"}
	rows, _ := a.DB.Query(`SELECT id,code,name,category,points,enabled FROM ev_credit_rule ORDER BY id`)
	for rows.Next() {
		var id, cat, pts, en int
		var code, name string
		_ = rows.Scan(&id, &code, &name, &cat, &pts, &en)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/credit/rules/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/credit/rules/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(code), h(name), h(labels.CreditCategory(cat)), h(strconv.Itoa(pts)), h(strconv.Itoa(en))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CreditRuleForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"category": "2", "enabled": "1", "points": "5"}
	if id > 0 {
		var code, name, desc string
		var cat, pts, en int
		_ = a.DB.QueryRow(`SELECT code,name,category,points,description,enabled FROM ev_credit_rule WHERE id=?`, id).
			Scan(&code, &name, &cat, &pts, &desc, &en)
		vals["code"] = code
		vals["name"] = name
		vals["category"] = strconv.Itoa(cat)
		vals["points"] = strconv.Itoa(pts)
		vals["description"] = desc
		vals["enabled"] = strconv.Itoa(en)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增规则"
	if id > 0 {
		title = "编辑规则"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("code", "代码*", vals["code"], "text", nil),
		ff("name", "名称*", vals["name"], "text", nil),
		ffSelect("category", "分类", vals["category"], creditCategoryOpts()),
		ff("points", "扣分值(正数)", vals["points"], "number", nil),
		ff("description", "描述", vals["description"], "textarea", nil),
		ffSelect("enabled", "启用", vals["enabled"], enabledOpts()),
	}
	renderFormPage(a, w, r, "credit", title, "/admin/credit/rules", "/admin/credit/rules/save", fields)
}

func (a *Admin) CreditRuleSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{r.FormValue("code"), r.FormValue("name"), formInt(r.FormValue("category"), 2), formInt(r.FormValue("points"), 0), r.FormValue("description"), formInt(r.FormValue("enabled"), 1)}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_credit_rule (code,name,category,points,description,enabled,create_time) VALUES (?,?,?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_credit_rule SET code=?,name=?,category=?,points=?,description=?,enabled=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/credit/rules", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/credit/rules", "保存成功", true)
}

func (a *Admin) CreditRuleDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_credit_rule WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/credit/rules", "已删除", true)
}

func (a *Admin) CreditVideosList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "学习视频"
	d.Nav = "credit"
	d.ListURL = "/admin/credit/videos"
	d.NewURL = "/admin/credit/videos/new"
	d.Headers = []string{"ID", "标题", "时长", "积分", "启用", "排序"}
	rows, _ := a.DB.Query(`SELECT id,title,duration_sec,points,enabled,sort FROM ev_learning_video ORDER BY sort,id`)
	for rows.Next() {
		var id, dur, pts, en, sort int
		var title string
		_ = rows.Scan(&id, &title, &dur, &pts, &en, &sort)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/credit/videos/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/credit/video/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(title), h(strconv.Itoa(dur)), h(strconv.Itoa(pts)), h(strconv.Itoa(en)), h(strconv.Itoa(sort))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CreditVideoForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"enabled": "1", "points": "1", "sort": "0", "duration_sec": "60"}
	if id > 0 {
		var title, desc, cover, url string
		var dur, pts, en, sort int
		_ = a.DB.QueryRow(`SELECT title,description,duration_sec,points,cover,video_url,enabled,sort FROM ev_learning_video WHERE id=?`, id).
			Scan(&title, &desc, &dur, &pts, &cover, &url, &en, &sort)
		vals["title"] = title
		vals["description"] = desc
		vals["duration_sec"] = strconv.Itoa(dur)
		vals["points"] = strconv.Itoa(pts)
		vals["cover"] = cover
		vals["video_url"] = url
		vals["enabled"] = strconv.Itoa(en)
		vals["sort"] = strconv.Itoa(sort)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增视频"
	if id > 0 {
		title = "编辑视频"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("title", "标题*", vals["title"], "text", nil),
		ff("description", "描述", vals["description"], "textarea", nil),
		ff("duration_sec", "时长(秒)", vals["duration_sec"], "number", nil),
		ff("points", "积分1或2", vals["points"], "number", nil),
		ff("cover", "封面", vals["cover"], "text", nil),
		ff("video_url", "视频URL", vals["video_url"], "text", nil),
		ffSelect("enabled", "启用", vals["enabled"], enabledOpts()),
		ff("sort", "排序", vals["sort"], "number", nil),
	}
	renderFormPage(a, w, r, "credit", title, "/admin/credit/videos", "/admin/credit/videos/save", fields)
}

func (a *Admin) CreditVideoSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{r.FormValue("title"), r.FormValue("description"), formInt(r.FormValue("duration_sec"), 60),
		formInt(r.FormValue("points"), 1), r.FormValue("cover"), r.FormValue("video_url"), formInt(r.FormValue("enabled"), 1), formInt(r.FormValue("sort"), 0)}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_learning_video (title,description,duration_sec,points,cover,video_url,enabled,sort,create_time) VALUES (?,?,?,?,?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_learning_video SET title=?,description=?,duration_sec=?,points=?,cover=?,video_url=?,enabled=?,sort=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/credit/videos", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/credit/videos", "保存成功", true)
}

func (a *Admin) RFIDPassForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"status": "0"}
	if id > 0 {
		var no, remark string
		var uid, st int
		_ = a.DB.QueryRow(`SELECT pass_no,user_id,status,remark FROM ev_rfid_pass WHERE id=?`, id).
			Scan(&no, &uid, &st, &remark)
		vals["pass_no"] = no
		vals["user_id"] = strconv.Itoa(uid)
		vals["status"] = strconv.Itoa(st)
		vals["remark"] = remark
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增通行证"
	if id > 0 {
		title = "编辑通行证"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("pass_no", "卡号*", vals["pass_no"], "text", nil),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ffSelect("status", "状态", vals["status"], rfidStatusOpts()),
		ff("remark", "备注", vals["remark"], "textarea", nil),
	}
	renderFormPage(a, w, r, "rfid", title, "/admin/rfid", "/admin/rfid/save", fields)
}

func (a *Admin) RFIDPassSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if strings.TrimSpace(r.FormValue("pass_no")) == "" {
		redirectList(w, r, "/admin/rfid", "卡号必填", false)
		return
	}
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{r.FormValue("pass_no"), formInt64(r.FormValue("user_id")).Int64, formInt(r.FormValue("status"), 0), r.FormValue("remark")}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_rfid_pass (pass_no,user_id,status,remark,create_time,update_time) VALUES (?,?,?,?,?,?)`, append(args, now, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_rfid_pass SET pass_no=?,user_id=?,status=?,remark=?,update_time=? WHERE id=?`, append(args, now, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/rfid", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/rfid", "保存成功", true)
}

func (a *Admin) RFIDPassDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_rfid_pass WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/rfid", "已删除", true)
}

func (a *Admin) PrivateVehicleList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "私人车辆"
	d.Nav = "private-vehicles"
	d.ListURL = "/admin/private-vehicles"
	d.NewURL = "/admin/private-vehicles/new"
	d.Headers = []string{"ID", "用户", "车牌", "品牌", "型号", "颜色", "VIN", "通行证"}
	q := `SELECT pv.id,u.phonenumber,pv.plate_city,pv.plate_no,pv.brand,pv.model,pv.color,pv.vin,p.pass_no,pv.create_time
		FROM ev_private_vehicle pv JOIN sys_user u ON pv.user_id=u.user_id JOIN ev_rfid_pass p ON pv.rfid_pass_id=p.id ORDER BY pv.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id int
		var phone, city, plate, brand, model, color, vin, pass, ct string
		_ = rows.Scan(&id, &phone, &city, &plate, &brand, &model, &color, &vin, &pass, &ct)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/private-vehicles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/private-vehicles/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(phone), h(city + plate), h(brand), h(model), h(color), h(vin), h(pass)},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) PrivateVehicleForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"plate_city": "福州"}
	if id > 0 {
		var city, plate, brand, model, color, vin string
		var uid, passID int
		_ = a.DB.QueryRow(`SELECT user_id,plate_city,plate_no,brand,model,color,vin,rfid_pass_id FROM ev_private_vehicle WHERE id=?`, id).
			Scan(&uid, &city, &plate, &brand, &model, &color, &vin, &passID)
		vals["user_id"] = strconv.Itoa(uid)
		vals["plate_city"] = city
		vals["plate_no"] = plate
		vals["brand"] = brand
		vals["model"] = model
		vals["color"] = color
		vals["vin"] = vin
		vals["rfid_pass_id"] = strconv.Itoa(passID)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增私人车"
	if id > 0 {
		title = "编辑私人车"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ff("plate_city", "上牌城市", vals["plate_city"], "text", nil),
		ff("plate_no", "车牌号*", vals["plate_no"], "text", nil),
		ff("brand", "品牌*", vals["brand"], "text", nil),
		ff("model", "型号*", vals["model"], "text", nil),
		ff("color", "颜色", vals["color"], "text", nil),
		ff("vin", "VIN", vals["vin"], "text", nil),
		ffSelect("rfid_pass_id", "通行证", vals["rfid_pass_id"], a.selectRFIDPasses(false)),
	}
	renderFormPage(a, w, r, "private-vehicles", title, "/admin/private-vehicles", "/admin/private-vehicles/save", fields)
}

func (a *Admin) PrivateVehicleSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if strings.TrimSpace(r.FormValue("plate_no")) == "" || strings.TrimSpace(r.FormValue("brand")) == "" {
		redirectList(w, r, "/admin/private-vehicles", "车牌与品牌必填", false)
		return
	}
	id := r.FormValue("id")
	now := timefmt.Now()
	args := []any{
		formInt64(r.FormValue("user_id")).Int64, r.FormValue("plate_city"), r.FormValue("plate_no"),
		r.FormValue("brand"), r.FormValue("model"), r.FormValue("color"), r.FormValue("vin"),
		formInt64(r.FormValue("rfid_pass_id")).Int64,
	}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_private_vehicle (user_id,plate_city,plate_no,brand,model,color,vin,rfid_pass_id,status,create_time) VALUES (?,?,?,?,?,?,?,?,1,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_private_vehicle SET user_id=?,plate_city=?,plate_no=?,brand=?,model=?,color=?,vin=?,rfid_pass_id=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/private-vehicles", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/private-vehicles", "保存成功", true)
}

func (a *Admin) PrivateVehicleDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_private_vehicle WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/private-vehicles", "已删除", true)
}

func (a *Admin) CampusForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"school_id": "1"}
	if id > 0 {
		var name, addr string
		var school int
		var lon, lat float64
		_ = a.DB.QueryRow(`SELECT school_id,name,address,longitude,latitude FROM ev_campus WHERE id=?`, id).
			Scan(&school, &name, &addr, &lon, &lat)
		vals["school_id"] = strconv.Itoa(school)
		vals["name"] = name
		vals["address"] = addr
		vals["longitude"] = fmt.Sprintf("%g", lon)
		vals["latitude"] = fmt.Sprintf("%g", lat)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增校区"
	if id > 0 {
		title = "编辑校区"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("school_id", "学校", vals["school_id"], a.selectSchools()),
		ff("name", "名称*", vals["name"], "text", nil),
		ff("address", "地址", vals["address"], "text", nil),
		ff("longitude", "经度", vals["longitude"], "number", nil),
		ff("latitude", "纬度", vals["latitude"], "number", nil),
	}
	renderFormPage(a, w, r, "campuses", title, "/admin/campuses", "/admin/campuses/save", fields)
}

func (a *Admin) CampusDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	var vc, sc, uc int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE campus_id=?`, id).Scan(&vc)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_station WHERE campus_id=?`, id).Scan(&sc)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM sys_user WHERE campus_id=?`, id).Scan(&uc)
	if vc+sc+uc > 0 {
		redirectList(w, r, "/admin/campuses", "该校区仍有车辆/站点/用户，无法删除", false)
		return
	}
	_, _ = a.DB.Exec(`DELETE FROM ev_campus WHERE id=?`, id)
	redirectList(w, r, "/admin/campuses", "已删除", true)
}

func (a *Admin) SpeedPeriodForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"days_of_week": "1,2,3,4,5", "max_speed": "20", "enabled": "1"}
	if id > 0 {
		var cid sql.NullInt64
		var st, et string
		var name, days string
		var maxSp, en int
		_ = a.DB.QueryRow(`SELECT campus_id,name,days_of_week,start_time,end_time,max_speed,enabled FROM ev_speed_period WHERE id=?`, id).
			Scan(&cid, &name, &days, &st, &et, &maxSp, &en)
		vals["name"] = name
		vals["days_of_week"] = days
		vals["max_speed"] = strconv.Itoa(maxSp)
		vals["enabled"] = strconv.Itoa(en)
		if cid.Valid {
			vals["campus_id"] = strconv.FormatInt(cid.Int64, 10)
		}
		if len(st) >= 5 {
			vals["start_time"] = st[:5]
		}
		if len(et) >= 5 {
			vals["end_time"] = et[:5]
		}
		vals["id"] = strconv.Itoa(id)
	}
	campusOpts := []SelectOption{{"", "全部校区"}}
	campusOpts = append(campusOpts, a.selectCampuses()[1:]...)
	title := "新增时段限速"
	if id > 0 {
		title = "编辑时段限速"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("campus_id", "校区", vals["campus_id"], campusOpts),
		ff("name", "名称*", vals["name"], "text", nil),
		ff("days_of_week", "星期(1,2,3…)", vals["days_of_week"], "text", nil),
		ff("start_time", "开始", vals["start_time"], "time", nil),
		ff("end_time", "结束", vals["end_time"], "time", nil),
		ff("max_speed", "限速", vals["max_speed"], "number", nil),
		ffSelect("enabled", "启用", vals["enabled"], enabledOpts()),
	}
	renderFormPage(a, w, r, "speed", title, "/admin/speed-periods", "/admin/speed-periods/save", fields)
}

func (a *Admin) WalletTransactions(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	uid := formInt(r.URL.Query().Get("user_id"), 0)
	d := a.base(sess)
	d.Title = "钱包流水"
	d.Nav = "wallet"
	d.ListURL = "/admin/wallet"
	d.Headers = []string{"单号", "类型", "金额", "变更前", "变更后", "渠道", "备注", "时间"}
	if uid <= 0 {
		d.Message = "请选择用户"
		a.renderPage(w, "crud_list", d)
		return
	}
	q := `SELECT txn_no,txn_type,amount,balance_before,balance_after,channel,remark,create_time FROM ev_wallet_txn WHERE user_id=?`
	args := []any{uid}
	if qq := r.URL.Query().Get("q"); qq != "" {
		q += ` AND (txn_no LIKE ? OR remark LIKE ?)`
		like := "%" + qq + "%"
		args = append(args, like, like)
	}
	q += ` ORDER BY id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var no, ch, remark string
		var tt int
		var amt, before, after float64
		var ct time.Time
		_ = rows.Scan(&no, &tt, &amt, &before, &after, &ch, &remark, &ct)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(no), h(labels.WalletTxnType(tt)), h(fmt.Sprintf("%.2f", amt)),
				h(fmt.Sprintf("%.2f", before)), h(fmt.Sprintf("%.2f", after)),
				h(labels.WalletChannel(ch)), h(remark), h(timefmt.Format(ct)),
			},
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) WalletAdjust(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	uid := formInt64(r.FormValue("user_id"))
	amount := formFloat(r.FormValue("amount"), 0)
	if !uid.Valid || amount == 0 {
		redirectList(w, r, "/admin/wallet", "请填写用户与金额", false)
		return
	}
	if err := biz.EnsureWallet(a.DB, uid.Int64); err != nil {
		redirectList(w, r, "/admin/wallet", "调整失败", false)
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		redirectList(w, r, "/admin/wallet", "调整失败", false)
		return
	}
	defer tx.Rollback()
	var before float64
	if err = tx.QueryRow(`SELECT balance FROM ev_wallet WHERE user_id=? FOR UPDATE`, uid.Int64).Scan(&before); err != nil {
		redirectList(w, r, "/admin/wallet", "用户钱包不存在", false)
		return
	}
	after := biz.Round2(before + amount)
	if after < 0 {
		redirectList(w, r, "/admin/wallet", "余额不足，无法扣减", false)
		return
	}
	now := time.Now().In(time.Local)
	txnNo := fmt.Sprintf("WA%d", now.UnixNano())
	_, err = tx.Exec(`INSERT INTO ev_wallet_txn (txn_no,user_id,txn_type,amount,balance_before,balance_after,channel,remark,create_time) VALUES (?,?,4,?,?,?,?,?,?)`,
		txnNo, uid.Int64, amount, before, after, "ADMIN", r.FormValue("remark"), now)
	if err != nil {
		redirectList(w, r, "/admin/wallet", "调整失败："+err.Error(), false)
		return
	}
	_, err = tx.Exec(`UPDATE ev_wallet SET balance=?, updated_at=? WHERE user_id=?`, after, now, uid.Int64)
	if err != nil {
		redirectList(w, r, "/admin/wallet", "调整失败", false)
		return
	}
	_ = tx.Commit()
	redirectList(w, r, "/admin/wallet", "余额已调整", true)
}

func (a *Admin) RealnameDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_realname WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/realname", "已删除", true)
}

func (a *Admin) LicenseDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_driver_license WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/license", "已删除", true)
}

func (a *Admin) CityList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "城市管理"
	d.Nav = "cities"
	d.ListURL = "/admin/cities"
	d.NewURL = "/admin/cities/new"
	d.Headers = []string{"ID", "代码", "名称", "省份"}
	rows, _ := a.DB.Query(`SELECT id,code,name,province FROM ev_city ORDER BY id DESC LIMIT 200`)
	for rows.Next() {
		var id int
		var code, name, prov string
		_ = rows.Scan(&id, &code, &name, &prov)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/cities/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/cities/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(code), h(name), h(prov)},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CityForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		var code, name, prov string
		_ = a.DB.QueryRow(`SELECT code,name,province FROM ev_city WHERE id=?`, id).Scan(&code, &name, &prov)
		vals["code"] = code
		vals["name"] = name
		vals["province"] = prov
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增城市"
	if id > 0 {
		title = "编辑城市"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("code", "代码*", vals["code"], "text", nil),
		ff("name", "名称*", vals["name"], "text", nil),
		ff("province", "省份", vals["province"], "text", nil),
	}
	renderFormPage(a, w, r, "cities", title, "/admin/cities", "/admin/cities/save", fields)
}

func (a *Admin) CitySave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	args := []any{r.FormValue("code"), r.FormValue("name"), r.FormValue("province")}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_city (code,name,province) VALUES (?,?,?)`, args...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_city SET code=?,name=?,province=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/cities", "保存失败", false)
		return
	}
	redirectList(w, r, "/admin/cities", "保存成功", true)
}

func (a *Admin) CityDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_city WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/cities", "已删除", true)
}

func (a *Admin) WeatherList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "天气"
	d.Nav = "weather"
	d.ListURL = "/admin/weather"
	d.NewURL = "/admin/weather/new"
	d.Headers = []string{"ID", "城市", "日期", "天气", "温度", "风", "湿度"}
	rows, _ := a.DB.Query(`SELECT id,city,weather_date,weather,temperature,wind,humidity FROM ev_weather ORDER BY id DESC LIMIT 200`)
	for rows.Next() {
		var id int
		var city, weather, temp, wind, hum string
		var dt time.Time
		_ = rows.Scan(&id, &city, &dt, &weather, &temp, &wind, &hum)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/weather/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/weather/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(city), h(dt.Format("2006-01-02")), h(weather), h(temp), h(wind), h(hum)},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) WeatherForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		var dt time.Time
		var city, weather, temp, wind, hum string
		_ = a.DB.QueryRow(`SELECT city,weather_date,weather,temperature,wind,humidity FROM ev_weather WHERE id=?`, id).
			Scan(&city, &dt, &weather, &temp, &wind, &hum)
		vals["city"] = city
		vals["weather"] = weather
		vals["temperature"] = temp
		vals["wind"] = wind
		vals["humidity"] = hum
		vals["weather_date"] = dt.Format("2006-01-02")
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增天气"
	if id > 0 {
		title = "编辑天气"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("city", "城市*", vals["city"], "text", nil),
		ff("weather_date", "日期", vals["weather_date"], "date", nil),
		ff("weather", "天气", vals["weather"], "text", nil),
		ff("temperature", "温度", vals["temperature"], "text", nil),
		ff("wind", "风", vals["wind"], "text", nil),
		ff("humidity", "湿度", vals["humidity"], "text", nil),
	}
	renderFormPage(a, w, r, "weather", title, "/admin/weather", "/admin/weather/save", fields)
}

func (a *Admin) WeatherSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	date := r.FormValue("weather_date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	args := []any{r.FormValue("city"), date, r.FormValue("weather"), r.FormValue("temperature"), r.FormValue("wind"), r.FormValue("humidity")}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_weather (city,weather_date,weather,temperature,wind,humidity) VALUES (?,?,?,?,?,?)`, args...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_weather SET city=?,weather_date=?,weather=?,temperature=?,wind=?,humidity=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/weather", "保存失败", false)
		return
	}
	redirectList(w, r, "/admin/weather", "保存成功", true)
}

func (a *Admin) WeatherDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_weather WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/weather", "已删除", true)
}

func (a *Admin) HomePileList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "家用桩"
	d.Nav = "home-piles"
	d.ListURL = "/admin/home-piles"
	d.NewURL = "/admin/home-piles/new"
	d.Headers = []string{"ID", "用户", "编号", "名称", "功率", "状态"}
	q := `SELECT h.id,u.phonenumber,h.pile_no,h.name,h.power,h.status FROM ev_home_pile h JOIN sys_user u ON h.user_id=u.user_id ORDER BY h.id DESC LIMIT 200`
	rows, _ := a.DB.Query(q)
	for rows.Next() {
		var id, st int
		var phone, no, name string
		var power float64
		_ = rows.Scan(&id, &phone, &no, &name, &power, &st)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/home-piles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/home-piles/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.Itoa(id)), h(phone), h(no), h(name), h(fmt.Sprintf("%.2f", power)), h(strconv.Itoa(st))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) HomePileForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"power": "0.24", "status": "1"}
	if id > 0 {
		var no, name string
		var uid, st int
		var power float64
		_ = a.DB.QueryRow(`SELECT user_id,pile_no,name,power,status FROM ev_home_pile WHERE id=?`, id).
			Scan(&uid, &no, &name, &power, &st)
		vals["user_id"] = strconv.Itoa(uid)
		vals["pile_no"] = no
		vals["name"] = name
		vals["power"] = fmt.Sprintf("%g", power)
		vals["status"] = strconv.Itoa(st)
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增家用桩"
	if id > 0 {
		title = "编辑家用桩"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffSelect("user_id", "用户", vals["user_id"], a.selectUsers()),
		ff("pile_no", "编号*", vals["pile_no"], "text", nil),
		ff("name", "名称", vals["name"], "text", nil),
		ff("power", "功率(kW)", vals["power"], "number", nil),
		ff("status", "状态", vals["status"], "number", nil),
	}
	renderFormPage(a, w, r, "home-piles", title, "/admin/home-piles", "/admin/home-piles/save", fields)
}

func (a *Admin) HomePileSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	now := timefmt.Now()
	power := formFloat(r.FormValue("power"), biz.SlowPileKW)
	if power <= 0 || power >= 3 {
		power = biz.SlowPileKW
	}
	args := []any{formInt64(r.FormValue("user_id")).Int64, r.FormValue("pile_no"), r.FormValue("name"), power, formInt(r.FormValue("status"), 1)}
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_home_pile (user_id,pile_no,name,power,status,create_time) VALUES (?,?,?,?,?,?)`, append(args, now)...)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_home_pile SET user_id=?,pile_no=?,name=?,power=?,status=? WHERE id=?`, append(args, id)...)
	}
	if err != nil {
		redirectList(w, r, "/admin/home-piles", "保存失败", false)
		return
	}
	redirectList(w, r, "/admin/home-piles", "保存成功", true)
}

func (a *Admin) HomePileDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_home_pile WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/home-piles", "已删除", true)
}
