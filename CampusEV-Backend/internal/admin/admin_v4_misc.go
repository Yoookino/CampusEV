package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func (a *Admin) FaultReportForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"fault_type": "1", "status": "0", "images": "[]"}
	if id > 0 {
		if doc := a.one("ev_fault_report", bson.M{"id": int64(id)}); doc != nil {
			vals["car_id"] = strconv.FormatInt(di(doc, "car_id"), 10)
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["fault_type"] = strconv.FormatInt(di(doc, "fault_type"), 10)
			vals["description"] = ds(doc, "description")
			vals["location_text"] = ds(doc, "location_text")
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["handle_remark"] = ds(doc, "handle_remark")
			vals["handler"] = ds(doc, "handler")
			vals["images"] = imagesJSON(doc)
			vals["order_id"] = idStr(doc, "order_id")
			vals["id"] = strconv.Itoa(id)
		}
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
	now := timefmt.Now()
	carID := formInt64(r.FormValue("car_id")).Int64
	uid := formInt64(r.FormValue("user_id")).Int64
	status := formInt(r.FormValue("status"), 0)
	handler := r.FormValue("handler")
	doc := bson.M{
		"car_id": carID, "user_id": uid,
		"order_id": formNull(r.FormValue("order_id")), "fault_type": formInt(r.FormValue("fault_type"), 1),
		"description": r.FormValue("description"), "location_text": r.FormValue("location_text"),
		"status": status, "handle_remark": r.FormValue("handle_remark"),
		"handler": handler, "images": imagesField(r.FormValue("images")), "update_time": now,
		"car": a.carBriefSnap(carID), "user": a.userSnap(uid),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["report_no"] = fmt.Sprintf("FR%d", time.Now().UnixNano())
		doc["create_time"] = now
		doc["timeline"] = []bson.M{{
			"status": status, "handler": handler, "remark": r.FormValue("handle_remark"), "time": now,
		}}
		_, err = a.DB.InsertAutoForUser("ev_fault_report", "id", uid, doc)
	} else {
		_, err = a.DB.C("ev_fault_report").UpdateOne(a.DB.Ctx(), bson.M{"id": id64(r.FormValue("id"))}, bson.M{
			"$set": doc,
			"$push": bson.M{"timeline": bson.M{
				"$each": []bson.M{{
					"status": status, "handler": handler, "remark": r.FormValue("handle_remark"), "time": now,
				}},
				"$slice": -50,
			}},
		})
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
	if doc := a.one("ev_fault_report", bson.M{"id": id64(r.FormValue("id"))}); doc != nil {
		carID = di(doc, "car_id")
	}
	if _, err := a.DB.DeleteOne("ev_fault_report", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/fault-reports", "删除失败："+err.Error(), false)
		return
	}
	if carID > 0 {
		biz.SyncVehicleOpsStatus(a.DB, carID)
	}
	redirectList(w, r, "/admin/fault-reports", "已删除", true)
}

func (a *Admin) PassProductForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"active": "1", "sort": "0", "count": "10", "valid_days": "30", "price": "9.9"}
	if id > 0 {
		if doc := a.one("ev_pass_product", bson.M{"id": int64(id)}); doc != nil {
			vals["name"] = ds(doc, "name")
			vals["count"] = strconv.FormatInt(di(doc, "count"), 10)
			vals["valid_days"] = strconv.FormatInt(di(doc, "valid_days"), 10)
			vals["price"] = fmt.Sprintf("%g", df(doc, "price"))
			vals["description"] = ds(doc, "description")
			vals["sort"] = strconv.FormatInt(di(doc, "sort"), 10)
			vals["active"] = strconv.FormatInt(di(doc, "active"), 10)
			vals["id"] = strconv.Itoa(id)
		}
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
	for _, doc := range a.docs("ev_credit_rule", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/credit/rules/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/credit/rules/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "code")), h(ds(doc, "name")), h(labels.CreditCategory(int(di(doc, "category")))), h(strconv.FormatInt(di(doc, "points"), 10)), h(strconv.FormatInt(di(doc, "enabled"), 10))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CreditRuleForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"category": "2", "enabled": "1", "points": "5"}
	if id > 0 {
		if doc := a.one("ev_credit_rule", bson.M{"id": int64(id)}); doc != nil {
			vals["code"] = ds(doc, "code")
			vals["name"] = ds(doc, "name")
			vals["category"] = strconv.FormatInt(di(doc, "category"), 10)
			vals["points"] = strconv.FormatInt(di(doc, "points"), 10)
			vals["description"] = ds(doc, "description")
			vals["enabled"] = strconv.FormatInt(di(doc, "enabled"), 10)
			vals["id"] = strconv.Itoa(id)
		}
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
	doc := bson.M{
		"code": r.FormValue("code"), "name": r.FormValue("name"), "category": formInt(r.FormValue("category"), 2),
		"points": formInt(r.FormValue("points"), 0), "description": r.FormValue("description"), "enabled": formInt(r.FormValue("enabled"), 1),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_credit_rule", "id", doc)
	} else {
		_, err = a.DB.Set("ev_credit_rule", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_credit_rule", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/credit/rules", "删除失败："+err.Error(), false)
		return
	}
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
	for _, doc := range a.docs("ev_learning_video", bson.M{}, bson.D{{Key: "sort", Value: 1}, {Key: "id", Value: 1}}, 0) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/credit/videos/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/credit/video/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "title")), h(strconv.FormatInt(di(doc, "duration_sec"), 10)), h(strconv.FormatInt(di(doc, "points"), 10)), h(strconv.FormatInt(di(doc, "enabled"), 10)), h(strconv.FormatInt(di(doc, "sort"), 10))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CreditVideoForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"enabled": "1", "points": "1", "sort": "0", "duration_sec": "60"}
	if id > 0 {
		if doc := a.one("ev_learning_video", bson.M{"id": int64(id)}); doc != nil {
			vals["title"] = ds(doc, "title")
			vals["description"] = ds(doc, "description")
			vals["duration_sec"] = strconv.FormatInt(di(doc, "duration_sec"), 10)
			vals["points"] = strconv.FormatInt(di(doc, "points"), 10)
			vals["cover"] = ds(doc, "cover")
			vals["video_url"] = ds(doc, "video_url")
			vals["enabled"] = strconv.FormatInt(di(doc, "enabled"), 10)
			vals["sort"] = strconv.FormatInt(di(doc, "sort"), 10)
			vals["id"] = strconv.Itoa(id)
		}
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
	doc := bson.M{
		"title": r.FormValue("title"), "description": r.FormValue("description"), "duration_sec": formInt(r.FormValue("duration_sec"), 60),
		"points": formInt(r.FormValue("points"), 1), "cover": r.FormValue("cover"), "video_url": r.FormValue("video_url"),
		"enabled": formInt(r.FormValue("enabled"), 1), "sort": formInt(r.FormValue("sort"), 0),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_learning_video", "id", doc)
	} else {
		_, err = a.DB.Set("ev_learning_video", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
		if doc := a.one("ev_rfid_pass", bson.M{"id": int64(id)}); doc != nil {
			vals["pass_no"] = ds(doc, "pass_no")
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["remark"] = ds(doc, "remark")
			vals["id"] = strconv.Itoa(id)
		}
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
	now := timefmt.Now()
	doc := bson.M{
		"pass_no": r.FormValue("pass_no"), "user_id": formInt64(r.FormValue("user_id")).Int64,
		"status": formInt(r.FormValue("status"), 0), "remark": r.FormValue("remark"), "update_time": now,
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = now
		_, err = a.DB.InsertAutoForUser("ev_rfid_pass", "id", formInt64(r.FormValue("user_id")).Int64, doc)
	} else {
		_, err = a.DB.Set("ev_rfid_pass", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_rfid_pass", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/rfid", "删除失败："+err.Error(), false)
		return
	}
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
	type pvRow struct {
		id   int64
		pass bson.M
		pv   bson.M
	}
	var all []pvRow
	for _, doc := range a.docs("ev_rfid_pass", bson.M{"private_vehicle": bson.M{"$exists": true}}, bson.D{{Key: "id", Value: -1}}, 0) {
		pv := store.Sub(doc, "private_vehicle")
		if pv == nil {
			continue
		}
		all = append(all, pvRow{id: store.SubInt(doc, "private_vehicle", "id"), pass: doc, pv: pv})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].id > all[j].id })
	if len(all) > 200 {
		all = all[:200]
	}
	for _, row := range all {
		doc := row.pv
		id := row.id
		uid := di(row.pass, "user_id")
		if uid == 0 {
			uid = di(doc, "user_id")
		}
		phone := a.phoneOf(uid)
		if phone == "" {
			phone = ds(row.pass, "phonenumber")
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/private-vehicles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/private-vehicles/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(phone), h(ds(doc, "plate_city") + ds(doc, "plate_no")),
				h(ds(doc, "brand")), h(ds(doc, "model")), h(ds(doc, "color")), h(ds(doc, "vin")),
				h(ds(row.pass, "pass_no")),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) PrivateVehicleForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"plate_city": "福州"}
	if id > 0 {
		if pass := a.one("ev_rfid_pass", bson.M{"private_vehicle.id": int64(id)}); pass != nil {
			doc := store.Sub(pass, "private_vehicle")
			if doc != nil {
				vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
				vals["plate_city"] = ds(doc, "plate_city")
				vals["plate_no"] = ds(doc, "plate_no")
				vals["brand"] = ds(doc, "brand")
				vals["model"] = ds(doc, "model")
				vals["color"] = ds(doc, "color")
				vals["vin"] = ds(doc, "vin")
				passID := di(doc, "rfid_pass_id")
				if passID == 0 {
					passID = di(pass, "id")
				}
				vals["rfid_pass_id"] = strconv.FormatInt(passID, 10)
				vals["id"] = strconv.Itoa(id)
			}
		}
	}
	title := "新增私人车"
	if id > 0 {
		title = "编辑私人车"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ffHidden("old_rfid_pass_id", vals["rfid_pass_id"]),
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
	uid := formInt64(r.FormValue("user_id")).Int64
	plateCity := r.FormValue("plate_city")
	plateNo := r.FormValue("plate_no")
	brand := r.FormValue("brand")
	model := r.FormValue("model")
	color := r.FormValue("color")
	vin := r.FormValue("vin")
	passID := formInt64(r.FormValue("rfid_pass_id")).Int64
	if r.FormValue("id") == "" {
		id, err := a.DB.NextID("ev_private_vehicle")
		if err != nil {
			redirectList(w, r, "/admin/private-vehicles", "保存失败："+err.Error(), false)
			return
		}
		pv := bson.M{
			"id": id, "user_id": uid, "plate_city": plateCity, "plate_no": plateNo,
			"brand": brand, "model": model, "color": color, "vin": vin,
			"rfid_pass_id": passID, "status": 1, "create_time": timefmt.Now(),
		}
		res, err := a.DB.C("ev_rfid_pass").UpdateOne(a.DB.Ctx(),
			bson.M{"id": passID, "user_id": uid, "private_vehicle": bson.M{"$exists": false}},
			bson.M{"$set": bson.M{"private_vehicle": pv}})
		if err != nil {
			redirectList(w, r, "/admin/private-vehicles", "保存失败："+err.Error(), false)
			return
		}
		if res.MatchedCount == 0 {
			redirectList(w, r, "/admin/private-vehicles", "通行证不存在或已绑定", false)
			return
		}
		redirectList(w, r, "/admin/private-vehicles", "保存成功", true)
		return
	}
	if a.one("sys_user", bson.M{"user_id": uid}) == nil {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：用户不存在", false)
		return
	}
	id := id64(r.FormValue("id"))
	oldPass := a.one("ev_rfid_pass", bson.M{"private_vehicle.id": id})
	if oldPass == nil {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：记录不存在", false)
		return
	}
	oldPassID := di(oldPass, "id")
	oldUID := di(oldPass, "user_id")
	if r.FormValue("old_rfid_pass_id") == "" {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：缺少打开时的通行证", false)
		return
	}
	openedPassID := formInt64(r.FormValue("old_rfid_pass_id")).Int64
	if openedPassID != oldPassID {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：通行证已变化", false)
		return
	}
	if uid != oldUID {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：表单用户与通行证用户不符", false)
		return
	}
	oldPv := store.Sub(oldPass, "private_vehicle")
	if passID == 0 {
		passID = oldPassID
	}
	if passID != oldPassID {
		newPass := a.one("ev_rfid_pass", bson.M{"id": passID})
		if newPass == nil {
			redirectList(w, r, "/admin/private-vehicles", "通行证不存在或已绑定", false)
			return
		}
		if di(newPass, "user_id") != oldUID {
			redirectList(w, r, "/admin/private-vehicles", "保存失败：只能换绑到同一用户的空闲通行证", false)
			return
		}
		pv := bson.M{
			"id": id, "user_id": oldUID, "plate_city": plateCity, "plate_no": plateNo,
			"brand": brand, "model": model, "color": color, "vin": vin,
			"rfid_pass_id": passID, "status": int64(1), "create_time": timefmt.Now(),
		}
		if oldPv != nil {
			if store.Has(oldPv, "status") {
				pv["status"] = di(oldPv, "status")
			}
			if store.Has(oldPv, "create_time") {
				pv["create_time"] = oldPv["create_time"]
			}
		}
		err := a.DB.WithTxn(func(ctx mongo.SessionContext) error {
			res, err := a.DB.C("ev_rfid_pass").UpdateOne(ctx,
				bson.M{"id": openedPassID, "user_id": oldUID, "private_vehicle.id": id},
				bson.M{"$unset": bson.M{"private_vehicle": ""}})
			if err != nil {
				return err
			}
			if res.MatchedCount == 0 {
				return fmt.Errorf("记录已变化")
			}
			if err := hitAdminFailpoint("after_rebind_old"); err != nil {
				return err
			}
			res, err = a.DB.C("ev_rfid_pass").UpdateOne(ctx,
				bson.M{"id": passID, "user_id": oldUID, "private_vehicle": bson.M{"$exists": false}},
				bson.M{"$set": bson.M{"private_vehicle": pv}})
			if err != nil {
				return err
			}
			if res.MatchedCount == 0 {
				return fmt.Errorf("通行证已绑定车辆")
			}
			return hitAdminFailpoint("after_rebind_new")
		})
		if err != nil {
			redirectList(w, r, "/admin/private-vehicles", "保存失败："+err.Error(), false)
			return
		}
		redirectList(w, r, "/admin/private-vehicles", "保存成功", true)
		return
	}
	res, err := a.DB.C("ev_rfid_pass").UpdateOne(a.DB.Ctx(),
		bson.M{"id": openedPassID, "private_vehicle.id": id, "user_id": oldUID},
		bson.M{"$set": bson.M{
			"private_vehicle.user_id": oldUID, "private_vehicle.plate_city": plateCity,
			"private_vehicle.plate_no": plateNo, "private_vehicle.brand": brand,
			"private_vehicle.model": model, "private_vehicle.color": color, "private_vehicle.vin": vin,
			"private_vehicle.rfid_pass_id": passID,
		}})
	if err != nil {
		redirectList(w, r, "/admin/private-vehicles", "保存失败："+err.Error(), false)
		return
	}
	if res.MatchedCount == 0 {
		redirectList(w, r, "/admin/private-vehicles", "保存失败：记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/private-vehicles", "保存成功", true)
}

func (a *Admin) PrivateVehicleDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.C("ev_rfid_pass").UpdateOne(a.DB.Ctx(),
		bson.M{"private_vehicle.id": id64(r.FormValue("id"))},
		bson.M{"$unset": bson.M{"private_vehicle": ""}})
	if err != nil {
		redirectList(w, r, "/admin/private-vehicles", "删除失败："+err.Error(), false)
		return
	}
	if res.MatchedCount == 0 {
		redirectList(w, r, "/admin/private-vehicles", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/private-vehicles", "已删除", true)
}

func (a *Admin) CampusForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"school_id": "1"}
	if id > 0 {
		if doc := a.one("ev_campus", bson.M{"id": int64(id)}); doc != nil {
			vals["school_id"] = strconv.FormatInt(di(doc, "school_id"), 10)
			vals["name"] = ds(doc, "name")
			vals["address"] = ds(doc, "address")
			vals["longitude"] = fmt.Sprintf("%g", df(doc, "longitude"))
			vals["latitude"] = fmt.Sprintf("%g", df(doc, "latitude"))
			vals["id"] = strconv.Itoa(id)
		}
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
	id := id64(r.FormValue("id"))
	if a.count("ev_vehicle", bson.M{"campus_id": id})+a.count("ev_station", bson.M{"campus_id": id})+a.count("sys_user", bson.M{"campus_id": id}) > 0 {
		redirectList(w, r, "/admin/campuses", "该校区仍有车辆/站点/用户，无法删除", false)
		return
	}
	if cfg := a.one("ev_config", bson.M{"_id": "speed_periods"}); cfg != nil {
		for _, p := range store.SubList(cfg, "periods") {
			if di(p, "campus_id") == id {
				redirectList(w, r, "/admin/campuses", "该校区仍有限速时段，无法删除", false)
				return
			}
		}
	}
	if _, err := a.DB.DeleteOne("ev_campus", bson.M{"id": id}); err != nil {
		redirectList(w, r, "/admin/campuses", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/campuses", "已删除", true)
}

func (a *Admin) SpeedPeriodForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"days_of_week": "1,2,3,4,5", "max_speed": "20", "enabled": "1"}
	if id > 0 {
		if cfg := a.one("ev_config", bson.M{"_id": "speed_periods"}); cfg != nil {
			for _, doc := range store.SubList(cfg, "periods") {
				if di(doc, "id") != int64(id) {
					continue
				}
				vals["name"] = ds(doc, "name")
				vals["days_of_week"] = ds(doc, "days_of_week")
				vals["max_speed"] = strconv.FormatInt(di(doc, "max_speed"), 10)
				vals["enabled"] = strconv.FormatInt(di(doc, "enabled"), 10)
				vals["campus_id"] = idStr(doc, "campus_id")
				vals["start_time"] = docClock(doc, "start_time")
				vals["end_time"] = docClock(doc, "end_time")
				vals["id"] = strconv.Itoa(id)
				break
			}
		}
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
	qq := r.URL.Query().Get("q")
	for _, doc := range a.docs("ev_wallet_txn", bson.M{"user_id": int64(uid)}, bson.D{{Key: "id", Value: -1}}, 200) {
		if !matchQ(qq, ds(doc, "txn_no"), ds(doc, "remark")) {
			continue
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(ds(doc, "txn_no")), h(labels.WalletTxnType(int(di(doc, "txn_type")))), h(fmt.Sprintf("%.2f", df(doc, "amount"))),
				h(fmt.Sprintf("%.2f", df(doc, "balance_before"))), h(fmt.Sprintf("%.2f", df(doc, "balance_after"))),
				h(labels.WalletChannel(ds(doc, "channel"))), h(ds(doc, "remark")), h(docTime(doc, "create_time")),
			},
		})
	}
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
	unlock, ok := a.DB.PayLock(fmt.Sprintf("pay:wallet:%d", uid.Int64), 15*time.Second)
	if !ok {
		redirectList(w, r, "/admin/wallet", "支付处理中，请勿重复提交", false)
		return
	}
	defer unlock()
	err := a.DB.WithTxn(func(ctx mongo.SessionContext) error {
		now := time.Now().In(time.Local)
		col := a.DB.C("sys_user")
		if _, e := col.UpdateOne(ctx,
			bson.M{"user_id": uid.Int64, "wallet": bson.M{"$exists": false}},
			bson.M{"$set": bson.M{"wallet": bson.M{"balance": 0.0, "updated_at": now}}}); e != nil {
			return e
		}
		filter := bson.M{"user_id": uid.Int64}
		if amount < 0 {
			filter["wallet.balance"] = bson.M{"$gte": -amount}
		}
		var afterDoc bson.M
		e := col.FindOneAndUpdate(ctx, filter,
			bson.M{
				"$inc": bson.M{"wallet.balance": amount},
				"$set": bson.M{"wallet.updated_at": now},
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&afterDoc)
		if e != nil {
			if e == mongo.ErrNoDocuments {
				if amount < 0 {
					return fmt.Errorf("余额不足，无法扣减")
				}
				return fmt.Errorf("用户不存在")
			}
			return e
		}
		after := biz.Round2(store.SubFloat(afterDoc, "wallet", "balance"))
		before := biz.Round2(after - amount)
		id, e := a.DB.NextID("ev_wallet_txn")
		if e != nil {
			return e
		}
		txn := bson.M{
			"_id": id, "id": id, "txn_no": fmt.Sprintf("WA%d", now.UnixNano()), "user_id": uid.Int64, "txn_type": 4,
			"amount": amount, "balance_before": before, "balance_after": after, "channel": "ADMIN",
			"remark": r.FormValue("remark"), "create_time": now,
		}
		return a.DB.InsertForUserCtx(ctx, "ev_wallet_txn", uid.Int64, txn)
	})
	if err != nil {
		redirectList(w, r, "/admin/wallet", "调整失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/wallet", "余额已调整", true)
}

func (a *Admin) RealnameDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.C("sys_user").UpdateOne(a.DB.Ctx(),
		bson.M{"realname.id": id64(r.FormValue("id"))},
		bson.M{"$unset": bson.M{"realname": ""}})
	if err != nil {
		redirectList(w, r, "/admin/realname", "删除失败："+err.Error(), false)
		return
	}
	if res.MatchedCount == 0 {
		redirectList(w, r, "/admin/realname", "记录不存在", false)
		return
	}
	redirectList(w, r, "/admin/realname", "已删除", true)
}

func (a *Admin) LicenseDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	res, err := a.DB.C("sys_user").UpdateOne(a.DB.Ctx(),
		bson.M{"driver_license.id": id64(r.FormValue("id"))},
		bson.M{"$unset": bson.M{"driver_license": ""}})
	if err != nil {
		redirectList(w, r, "/admin/license", "删除失败："+err.Error(), false)
		return
	}
	if res.MatchedCount == 0 {
		redirectList(w, r, "/admin/license", "记录不存在", false)
		return
	}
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
	for _, doc := range a.docs("ev_city", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/cities/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/cities/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "code")), h(ds(doc, "name")), h(ds(doc, "province"))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) CityForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		if doc := a.one("ev_city", bson.M{"id": int64(id)}); doc != nil {
			vals["code"] = ds(doc, "code")
			vals["name"] = ds(doc, "name")
			vals["province"] = ds(doc, "province")
			vals["id"] = strconv.Itoa(id)
		}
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
	doc := bson.M{"code": r.FormValue("code"), "name": r.FormValue("name"), "province": r.FormValue("province")}
	var err error
	if r.FormValue("id") == "" {
		_, err = a.DB.InsertAuto("ev_city", "id", doc)
	} else {
		_, err = a.DB.Set("ev_city", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_city", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/cities", "删除失败："+err.Error(), false)
		return
	}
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
	for _, doc := range a.docs("ev_weather", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/weather/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/weather/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "city")), h(docDate(doc, "weather_date")), h(ds(doc, "weather")),
				h(ds(doc, "temperature")), h(ds(doc, "wind")), h(ds(doc, "humidity")),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) WeatherForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{}
	if id > 0 {
		if doc := a.one("ev_weather", bson.M{"id": int64(id)}); doc != nil {
			vals["city"] = ds(doc, "city")
			vals["weather"] = ds(doc, "weather")
			vals["temperature"] = ds(doc, "temperature")
			vals["wind"] = ds(doc, "wind")
			vals["humidity"] = ds(doc, "humidity")
			vals["weather_date"] = docDate(doc, "weather_date")
			vals["id"] = strconv.Itoa(id)
		}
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
	date := r.FormValue("weather_date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	doc := bson.M{
		"city": r.FormValue("city"), "weather_date": date, "weather": r.FormValue("weather"),
		"temperature": r.FormValue("temperature"), "wind": r.FormValue("wind"), "humidity": r.FormValue("humidity"),
	}
	var err error
	if r.FormValue("id") == "" {
		if t, e := time.ParseInLocation("2006-01-02", date, time.Local); e == nil {
			doc["expire_at"] = t.AddDate(0, 0, 365)
		}
		_, err = a.DB.InsertAuto("ev_weather", "id", doc)
	} else {
		_, err = a.DB.Set("ev_weather", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_weather", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/weather", "删除失败："+err.Error(), false)
		return
	}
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
	for _, doc := range a.docs("ev_home_pile", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/home-piles/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/home-piles/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(a.phoneOf(di(doc, "user_id"))), h(ds(doc, "pile_no")), h(ds(doc, "name")),
				h(fmt.Sprintf("%.2f", df(doc, "power"))), h(strconv.FormatInt(di(doc, "status"), 10)),
			},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) HomePileForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"power": "0.24", "status": "1"}
	if id > 0 {
		if doc := a.one("ev_home_pile", bson.M{"id": int64(id)}); doc != nil {
			vals["user_id"] = strconv.FormatInt(di(doc, "user_id"), 10)
			vals["pile_no"] = ds(doc, "pile_no")
			vals["name"] = ds(doc, "name")
			vals["power"] = fmt.Sprintf("%g", df(doc, "power"))
			vals["status"] = strconv.FormatInt(di(doc, "status"), 10)
			vals["id"] = strconv.Itoa(id)
		}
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
	power := formFloat(r.FormValue("power"), biz.SlowPileKW)
	if power <= 0 || power >= 3 {
		power = biz.SlowPileKW
	}
	doc := bson.M{
		"user_id": formInt64(r.FormValue("user_id")).Int64, "pile_no": r.FormValue("pile_no"), "name": r.FormValue("name"),
		"power": power, "status": formInt(r.FormValue("status"), 1),
	}
	var err error
	if r.FormValue("id") == "" {
		doc["create_time"] = timefmt.Now()
		doc["shares"] = []bson.M{}
		_, err = a.DB.InsertAutoForUser("ev_home_pile", "id", formInt64(r.FormValue("user_id")).Int64, doc)
	} else {
		_, err = a.DB.Set("ev_home_pile", bson.M{"id": id64(r.FormValue("id"))}, doc)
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
	if _, err := a.DB.DeleteOne("ev_home_pile", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/home-piles", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/home-piles", "已删除", true)
}
