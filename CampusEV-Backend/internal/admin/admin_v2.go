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

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CampusRenameFailAfter 仅供测试：校区改名事务在指定写点后失败。
var CampusRenameFailAfter string

func hitCampusRenameFail(step string) error {
	if CampusRenameFailAfter != "" && CampusRenameFailAfter == step {
		return fmt.Errorf("campus rename failpoint %s", step)
	}
	return nil
}

func (a *Admin) registerV2(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/realname", a.AdminRealname)
	mux.HandleFunc("POST /admin/realname/{id}/review", a.AdminRealnameReview)
	mux.HandleFunc("GET /admin/license", a.AdminLicense)
	mux.HandleFunc("POST /admin/license/{id}/review", a.AdminLicenseReview)
	mux.HandleFunc("GET /admin/wallet", a.AdminWallet)
	mux.HandleFunc("GET /admin/pass-products", a.AdminPassProducts)
	mux.HandleFunc("POST /admin/pass-products/save", a.AdminPassProductSave)
	mux.HandleFunc("POST /admin/pass-products/delete", a.AdminPassProductDelete)
	mux.HandleFunc("GET /admin/credit", a.AdminCredit)
	mux.HandleFunc("POST /admin/credit/deduct", a.AdminCreditDeduct)
	mux.HandleFunc("POST /admin/credit/rule", a.AdminCreditRuleUpdate)
	mux.HandleFunc("POST /admin/credit/video", a.AdminCreditVideoAdd)
	mux.HandleFunc("POST /admin/credit/video/delete", a.AdminCreditVideoDelete)
	mux.HandleFunc("GET /admin/rfid", a.AdminRFID)
	mux.HandleFunc("POST /admin/rfid/review", a.AdminRFIDReview)
	mux.HandleFunc("GET /admin/campuses", a.AdminCampuses)
	mux.HandleFunc("POST /admin/campuses/save", a.AdminCampusSave)
	mux.HandleFunc("GET /admin/speed-periods", a.AdminSpeedPeriods)
	mux.HandleFunc("POST /admin/speed-periods/save", a.AdminSpeedPeriodSave)
	mux.HandleFunc("POST /admin/speed-periods/delete", a.AdminSpeedPeriodDelete)
}

func (a *Admin) AdminRealname(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	biz.ProcessAllPendingAutoReviews(a.DB)
	d := a.base(sess)
	d.Title = "实名审核"
	d.Nav = "realname"
	d.ListURL = "/admin/realname"
	d.Headers = []string{"ID", "手机", "姓名", "学号", "证件照", "状态", "提交时间"}
	for _, doc := range a.docs("sys_user", bson.M{"realname": bson.M{"$exists": true}}, bson.D{{Key: "realname.id", Value: -1}}, 200) {
		rn := store.Sub(doc, "realname")
		if rn == nil {
			continue
		}
		id := store.SubInt(doc, "realname", "id")
		uid := di(doc, "user_id")
		phone := ds(doc, "phonenumber")
		if phone == "" {
			phone = a.phoneOf(uid)
		}
		imgs := string(adminImgLink(ds(rn, "id_front_img"))) + " " + string(adminImgLink(ds(rn, "id_back_img"))) + " " + string(adminImgLink(ds(rn, "student_card_img")))
		acts := fmt.Sprintf(`<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="reject"><input name="reason" placeholder="原因"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)
		acts += deleteConfirmForm("/admin/realname/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(phone), h(ds(rn, "real_name")), h(ds(rn, "student_no")), template.HTML(imgs), h(labels.RealNameStatus(int(di(rn, "status")))), h(docTime(rn, "create_time"))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminRealnameReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := id64(r.PathValue("id"))
	now := timefmt.Now()
	if u := a.one("sys_user", bson.M{"realname.id": id}); u != nil {
		if r.FormValue("action") == "approve" {
			_, _ = a.DB.Set("sys_user", bson.M{"user_id": di(u, "user_id")}, bson.M{"realname.status": 1, "realname.reviewer": "管理员", "realname.reviewed_at": now, "realname.update_time": now})
		} else {
			_, _ = a.DB.Set("sys_user", bson.M{"user_id": di(u, "user_id")}, bson.M{"realname.status": 2, "realname.reject_reason": r.FormValue("reason"), "realname.reviewer": "管理员", "realname.reviewed_at": now, "realname.update_time": now})
		}
	}
	redirectList(w, r, "/admin/realname", "审核完成", true)
}

func (a *Admin) AdminLicense(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	biz.ProcessAllPendingAutoReviews(a.DB)
	d := a.base(sess)
	d.Title = "驾照审核"
	d.Nav = "license"
	d.ListURL = "/admin/license"
	d.Headers = []string{"ID", "手机", "车型", "驾照号", "有效期", "驾照照", "状态"}
	for _, doc := range a.docs("sys_user", bson.M{"driver_license": bson.M{"$exists": true}}, bson.D{{Key: "driver_license.id", Value: -1}}, 200) {
		lic := store.Sub(doc, "driver_license")
		if lic == nil {
			continue
		}
		id := store.SubInt(doc, "driver_license", "id")
		uid := di(doc, "user_id")
		phone := ds(doc, "phonenumber")
		if phone == "" {
			phone = a.phoneOf(uid)
		}
		acts := fmt.Sprintf(`<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="reject"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)
		acts += deleteConfirmForm("/admin/license/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(phone), h(ds(lic, "license_class")), h(ds(lic, "license_no")), h(docDate(lic, "valid_until")), adminImgLink(ds(lic, "image_path")), h(labels.LicenseStatus(int(di(lic, "status"))))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminLicenseReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := id64(r.PathValue("id"))
	now := timefmt.Now()
	if u := a.one("sys_user", bson.M{"driver_license.id": id}); u != nil {
		if r.FormValue("action") == "approve" {
			_, _ = a.DB.Set("sys_user", bson.M{"user_id": di(u, "user_id")}, bson.M{"driver_license.status": 1, "driver_license.reviewer": "管理员", "driver_license.reviewed_at": now, "driver_license.update_time": now})
		} else {
			_, _ = a.DB.Set("sys_user", bson.M{"user_id": di(u, "user_id")}, bson.M{"driver_license.status": 2, "driver_license.reviewer": "管理员", "driver_license.reviewed_at": now, "driver_license.update_time": now})
		}
	}
	redirectList(w, r, "/admin/license", "审核完成", true)
}

func (a *Admin) AdminWallet(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "钱包管理"
	d.Nav = "wallet"
	d.ListURL = "/admin/wallet"
	d.Q = r.URL.Query().Get("q")
	d.Headers = []string{"用户ID", "昵称", "手机", "余额", "累计充值", "累计消费", "操作"}
	for _, doc := range a.docs("sys_user", bson.M{}, bson.D{{Key: "user_id", Value: -1}}, 200) {
		if !matchQ(d.Q, ds(doc, "phonenumber"), ds(doc, "nick_name")) {
			continue
		}
		uid := di(doc, "user_id")
		bal := biz.SubYuan(doc, "wallet", "balance")
		recharge, spend, _ := biz.WalletTotals(a.DB, uid)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/wallet/transactions?user_id=%d">流水</a>`, uid)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			h(strconv.FormatInt(uid, 10)), h(ds(doc, "nick_name")), h(ds(doc, "phonenumber")), h(fmt.Sprintf("%.2f", bal)),
			h(fmt.Sprintf("%.2f", recharge)), h(fmt.Sprintf("%.2f", spend)),
		}, Actions: template.HTML(acts)})
	}
	userOpts := a.selectUsers()
	var sb strings.Builder
	sb.WriteString(`<form method="POST" action="/admin/wallet/adjust" class="card-form"><h3>调整余额</h3>`)
	sb.WriteString(`<label>用户<select name="user_id">`)
	for _, o := range userOpts {
		sb.WriteString(fmt.Sprintf(`<option value="%s">%s</option>`, esc(o.Value), esc(o.Label)))
	}
	sb.WriteString(`</select></label>`)
	sb.WriteString(`<label>金额(+充值/-扣减)<input name="amount" type="number" step="0.01" required></label>`)
	sb.WriteString(`<label>备注<input name="remark"></label><button class="btn" type="submit">提交调整</button></form>`)
	d.Body = template.HTML(sb.String())
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminPassProducts(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "卡券产品"
	d.Nav = "pass"
	d.Headers = []string{"ID", "名称", "次数", "有效天", "价格", "描述", "启用", "排序"}
	d.NewURL = "/admin/pass-products/new"
	d.ListURL = "/admin/pass-products"
	for _, doc := range a.docs("ev_pass_product", bson.M{}, bson.D{{Key: "sort", Value: 1}, {Key: "id", Value: 1}}, 200) {
		id := di(doc, "id")
		en := "是"
		if di(doc, "active") == 0 {
			en = "否"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/pass-products/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/pass-products/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "name")), h(strconv.FormatInt(di(doc, "count"), 10)), h(strconv.FormatInt(di(doc, "valid_days"), 10)), h(fmt.Sprintf("%.2f", dYuan(doc, "price"))), h(ds(doc, "description")), h(en), h(strconv.FormatInt(di(doc, "sort"), 10))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminPassProductSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	active := formInt(r.FormValue("active"), 1)
	cnt := formInt(r.FormValue("count"), 0)
	days := formInt(r.FormValue("valid_days"), 0)
	price := formFloat(r.FormValue("price"), 0)
	if cnt <= 0 || days <= 0 || price <= 0 {
		redirectList(w, r, "/admin/pass-products", "次数/有效天/价格须大于0", false)
		return
	}
	id := r.FormValue("id")
	doc := bson.M{
		"name": r.FormValue("name"), "count": cnt, "valid_days": days, "price": biz.YuanToFen(price),
		"description": r.FormValue("description"), "active": active, "sort": formInt(r.FormValue("sort"), 0),
	}
	var err error
	if id == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_pass_product", "id", doc)
	} else {
		_, err = a.DB.Set("ev_pass_product", bson.M{"id": id64(id)}, doc)
	}
	if err != nil {
		redirectList(w, r, "/admin/pass-products", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/pass-products", "保存成功", true)
}

func (a *Admin) AdminPassProductDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := a.DB.DeleteOne("ev_pass_product", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/pass-products", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/pass-products", "已删除", true)
}

func (a *Admin) AdminCredit(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "信用分管理"
	d.Nav = "credit"
	d.ListURL = "/admin/credit"
	d.Q = r.URL.Query().Get("q")
	d.Headers = []string{"ID", "用户", "手机", "信用分", "学年"}
	for _, doc := range a.docs("sys_user", bson.M{}, bson.D{{Key: "user_id", Value: -1}}, 200) {
		if !matchQ(d.Q, ds(doc, "phonenumber"), ds(doc, "nick_name")) {
			continue
		}
		uid := di(doc, "user_id")
		score := int64(100)
		ay := ""
		if credit := store.Sub(doc, "credit"); credit != nil {
			if store.Has(credit, "score") {
				score = di(credit, "score")
			}
			ay = ds(credit, "academic_year")
		}
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			h(strconv.FormatInt(uid, 10)), h(ds(doc, "nick_name")), h(ds(doc, "phonenumber")), h(strconv.FormatInt(score, 10)), h(ay),
		}})
	}
	var sb strings.Builder
	sb.WriteString(`<p><a href="/admin/credit/rules">扣分规则</a> · <a href="/admin/credit/videos">学习视频</a></p>`)
	sb.WriteString(`<form method="POST" action="/admin/credit/deduct" class="card-form"><h3>扣分</h3>`)
	sb.WriteString(`<label>用户<select name="user_id">`)
	for _, o := range a.selectUsers()[1:] {
		sb.WriteString(fmt.Sprintf(`<option value="%s">%s</option>`, esc(o.Value), esc(o.Label)))
	}
	sb.WriteString(`</select></label><label>规则<select name="rule_id">`)
	for _, o := range a.selectCreditRules()[1:] {
		sb.WriteString(fmt.Sprintf(`<option value="%s">%s</option>`, esc(o.Value), esc(o.Label)))
	}
	sb.WriteString(`</select></label><label>备注<input name="remark"></label><button class="btn" type="submit">扣分</button></form>`)
	d.Body = template.HTML(sb.String())
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminCreditDeduct(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	uid, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	rid, _ := strconv.ParseInt(r.FormValue("rule_id"), 10, 64)
	pts := int64(0)
	if rule := a.one("ev_credit_rule", bson.M{"id": rid}); rule != nil {
		pts = di(rule, "points")
	}
	score, err := biz.EnsureCreditAccount(a.DB, uid)
	if err != nil {
		redirectList(w, r, "/admin/credit", "扣分失败：用户不存在", false)
		return
	}
	before := int64(score)
	after := before - pts
	if after < 0 {
		after = 0
	}
	now := timefmt.Now()
	_, _ = a.DB.Set("sys_user", bson.M{"user_id": uid}, bson.M{
		"credit.score": after, "credit.academic_year": academicYearNow(), "credit.updated_at": now,
	})
	_, _ = a.DB.InsertAuto("ev_credit_log", "id", bson.M{
		"user_id": uid, "change_amount": -pts, "before_score": before, "after_score": after,
		"type": 1, "reason": r.FormValue("remark"), "operator": "管理员", "create_time": now,
	})
	redirectList(w, r, "/admin/credit", "扣分完成", true)
}

func (a *Admin) AdminCreditRuleUpdate(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Set("ev_credit_rule", bson.M{"id": id64(r.FormValue("id"))}, bson.M{"points": formInt(r.FormValue("points"), 0), "enabled": formInt(r.FormValue("enabled"), 1)})
	redirectList(w, r, "/admin/credit/rules", "规则已更新", true)
}

func (a *Admin) AdminCreditVideoAdd(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.InsertAuto("ev_learning_video", "id", bson.M{
		"title": r.FormValue("title"), "description": "", "duration_sec": formInt(r.FormValue("duration"), 0),
		"points": formInt(r.FormValue("points"), 1), "enabled": 1, "create_time": timefmt.Now(),
	})
	redirectList(w, r, "/admin/credit/videos", "视频已添加", true)
}

func (a *Admin) AdminCreditVideoDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := a.DB.DeleteOne("ev_learning_video", bson.M{"id": id64(r.FormValue("id"))}); err != nil {
		redirectList(w, r, "/admin/credit/videos", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/credit/videos", "已删除", true)
}

func (a *Admin) AdminRFID(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	biz.ProcessAllPendingAutoReviews(a.DB)
	d := a.base(sess)
	d.Title = "通行证管理"
	d.Nav = "rfid"
	d.ListURL = "/admin/rfid"
	d.NewURL = "/admin/rfid/new"
	d.Headers = []string{"ID", "编号", "用户", "状态", "备注", "签发时间"}
	for _, doc := range a.docs("ev_rfid_pass", bson.M{}, bson.D{{Key: "id", Value: -1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/rfid/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/rfid/delete", "id", strconv.FormatInt(id, 10))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="reject"><button class="btn btn-sm btn-danger">驳回</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="lost"><button class="btn btn-sm btn-secondary">挂失</button></form>`, id)
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "pass_no")), h(a.phoneOf(di(doc, "user_id"))), h(labels.RFIDPassStatus(int(di(doc, "status")))), h(ds(doc, "remark")), h(docTime(doc, "issued_at"))},
			Actions: template.HTML(acts),
		})
	}
	d.Body = template.HTML(`<p><a href="/admin/private-vehicles">私人车辆</a></p>`)
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminRFIDReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	now := timefmt.Now()
	id := id64(r.FormValue("id"))
	if r.FormValue("action") == "approve" {
		_, _ = a.DB.Set("ev_rfid_pass", bson.M{"id": id}, bson.M{"status": 1, "issued_at": now, "update_time": now})
	} else if r.FormValue("action") == "reject" {
		_, _ = a.DB.Set("ev_rfid_pass", bson.M{"id": id}, bson.M{"status": 3, "update_time": now})
	} else if r.FormValue("action") == "lost" {
		_, _ = a.DB.Set("ev_rfid_pass", bson.M{"id": id}, bson.M{"status": 2, "update_time": now})
	}
	redirectList(w, r, "/admin/rfid", "操作成功", true)
}

func (a *Admin) AdminCampuses(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "校区管理"
	d.Nav = "campuses"
	d.ListURL = "/admin/campuses"
	d.NewURL = "/admin/campuses/new"
	d.Headers = []string{"ID", "名称", "地址", "经度", "纬度"}
	for _, doc := range a.docs("ev_campus", bson.M{}, bson.D{{Key: "id", Value: 1}}, 200) {
		id := di(doc, "id")
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/campuses/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/campuses/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "name")), h(ds(doc, "address")), h(fmt.Sprintf("%.6f", df(doc, "longitude"))), h(fmt.Sprintf("%.6f", df(doc, "latitude")))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminCampusSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	addr := r.FormValue("address")
	if addr == "" {
		addr = r.FormValue("addr")
	}
	lon := r.FormValue("longitude")
	if lon == "" {
		lon = r.FormValue("lon")
	}
	lat := r.FormValue("latitude")
	if lat == "" {
		lat = r.FormValue("lat")
	}
	school := int64(formInt(r.FormValue("school_id"), 1))
	id := r.FormValue("id")
	name := r.FormValue("name")
	doc := bson.M{"school_id": school, "name": name, "address": addr, "longitude": formFloat(lon, 0), "latitude": formFloat(lat, 0)}
	var err error
	if id == "" {
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.InsertAuto("ev_campus", "id", doc)
	} else {
		campusID := id64(id)
		err = a.DB.WithTxn(func(ctx mongo.SessionContext) error {
			if _, e := a.DB.SetCtx(ctx, "ev_campus", bson.M{"id": campusID}, doc); e != nil {
				return e
			}
			if e := hitCampusRenameFail("after_campus"); e != nil {
				return e
			}
			if _, e := a.DB.SetManyCtx(ctx, "sys_user", bson.M{"campus_id": campusID}, bson.M{"campus.id": campusID, "campus.name": name}); e != nil {
				return e
			}
			if e := hitCampusRenameFail("after_user"); e != nil {
				return e
			}
			if _, e := a.DB.SetManyCtx(ctx, "ev_vehicle", bson.M{"campus_id": campusID}, bson.M{"campus.id": campusID, "campus.name": name}); e != nil {
				return e
			}
			if e := hitCampusRenameFail("after_vehicle"); e != nil {
				return e
			}
			if _, e := a.DB.SetManyCtx(ctx, "ev_station", bson.M{"campus_id": campusID}, bson.M{"campus.id": campusID, "campus.name": name}); e != nil {
				return e
			}
			return hitCampusRenameFail("after_station")
		})
	}
	if err != nil {
		redirectList(w, r, "/admin/campuses", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/campuses", "保存成功", true)
}

func (a *Admin) AdminSpeedPeriods(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "时段限速"
	d.Nav = "speed"
	d.ListURL = "/admin/speed-periods"
	d.NewURL = "/admin/speed-periods/new"
	d.Headers = []string{"ID", "名称", "校区", "星期", "开始", "结束", "限速", "启用"}
	cfg := a.one("ev_config", bson.M{"_id": "speed_periods"})
	periods := store.SubList(cfg, "periods")
	sort.Slice(periods, func(i, j int) bool { return di(periods[i], "id") < di(periods[j], "id") })
	for _, doc := range periods {
		id := di(doc, "id")
		campus := "全部"
		if di(doc, "campus_id") > 0 {
			if name := ds(doc, "campus_name"); name != "" {
				campus = name
			} else if name := a.nameOf("ev_campus", "id", di(doc, "campus_id"), "name"); name != "" {
				campus = name
			}
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/speed-periods/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/speed-periods/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells:   []template.HTML{h(strconv.FormatInt(id, 10)), h(ds(doc, "name")), h(campus), h(ds(doc, "days_of_week")), h(docClock(doc, "start_time")), h(docClock(doc, "end_time")), h(strconv.FormatInt(di(doc, "max_speed"), 10)), h(strconv.FormatInt(di(doc, "enabled"), 10))},
			Actions: template.HTML(acts),
		})
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminSpeedPeriodSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	name := r.FormValue("name")
	days := r.FormValue("days_of_week")
	if days == "" {
		days = r.FormValue("days")
	}
	start := r.FormValue("start_time")
	if start == "" {
		start = r.FormValue("start")
	}
	end := r.FormValue("end_time")
	if end == "" {
		end = r.FormValue("end")
	}
	maxSp := r.FormValue("max_speed")
	if maxSp == "" {
		maxSp = r.FormValue("max")
	}
	enabled := formInt(r.FormValue("enabled"), 1)
	campusID := formNull(r.FormValue("campus_id"))
	if campusID != nil && a.one("ev_campus", bson.M{"id": campusID}) == nil {
		redirectList(w, r, "/admin/speed-periods", "校区不存在", false)
		return
	}
	doc := bson.M{
		"campus_id": campusID, "name": name, "days_of_week": days,
		"start_time": start, "end_time": end, "max_speed": formInt(maxSp, 20), "enabled": enabled,
	}
	id := r.FormValue("id")
	var err error
	if id == "" {
		pid, e := a.DB.NextID("ev_speed_period")
		if e != nil {
			redirectList(w, r, "/admin/speed-periods", "保存失败："+e.Error(), false)
			return
		}
		doc["id"] = pid
		doc["create_time"] = timefmt.Now()
		_, err = a.DB.C("ev_config").UpdateOne(a.DB.Ctx(), bson.M{"_id": "speed_periods"},
			bson.M{"$push": bson.M{"periods": doc}, "$setOnInsert": bson.M{"_id": "speed_periods"}},
			options.Update().SetUpsert(true))
	} else {
		pid := id64(id)
		set := bson.M{}
		for k, v := range doc {
			set["periods.$[p]."+k] = v
		}
		_, err = a.DB.C("ev_config").UpdateOne(a.DB.Ctx(),
			bson.M{"_id": "speed_periods", "periods.id": pid},
			bson.M{"$set": set},
			options.Update().SetArrayFilters(options.ArrayFilters{Filters: []any{bson.M{"p.id": pid}}}))
	}
	if err != nil {
		redirectList(w, r, "/admin/speed-periods", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/speed-periods", "保存成功", true)
}

func (a *Admin) AdminSpeedPeriodDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	if _, err := a.DB.C("ev_config").UpdateOne(a.DB.Ctx(), bson.M{"_id": "speed_periods"},
		bson.M{"$pull": bson.M{"periods": bson.M{"id": id64(r.FormValue("id"))}}}); err != nil {
		redirectList(w, r, "/admin/speed-periods", "删除失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/speed-periods", "已删除", true)
}
