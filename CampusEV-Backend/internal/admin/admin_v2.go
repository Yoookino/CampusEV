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
	rows, _ := a.DB.Query(`SELECT r.id,u.phonenumber,r.real_name,r.student_no,r.id_front_img,r.id_back_img,r.student_card_img,r.status,r.create_time FROM ev_realname r JOIN sys_user u ON r.user_id=u.user_id ORDER BY r.id DESC LIMIT 200`)
	for rows.Next() {
		var id, st int
		var phone, name, sno, front, back, card string
		var ct time.Time
		_ = rows.Scan(&id, &phone, &name, &sno, &front, &back, &card, &st, &ct)
		imgs := string(adminImgLink(front)) + " " + string(adminImgLink(back)) + " " + string(adminImgLink(card))
		acts := fmt.Sprintf(`<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="reject"><input name="reason" placeholder="原因"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)
		acts += deleteConfirmForm("/admin/realname/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(phone), h(name), h(sno), template.HTML(imgs), h(labels.RealNameStatus(st)), h(timefmt.Format(ct))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminRealnameReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.PathValue("id")
	now := timefmt.Now()
	if r.FormValue("action") == "approve" {
		_, _ = a.DB.Exec(`UPDATE ev_realname SET status=1, reviewer='管理员', reviewed_at=?, update_time=? WHERE id=?`, now, now, id)
	} else {
		_, _ = a.DB.Exec(`UPDATE ev_realname SET status=2, reject_reason=?, reviewer='管理员', reviewed_at=?, update_time=? WHERE id=?`, r.FormValue("reason"), now, now, id)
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
	rows, _ := a.DB.Query(`SELECT l.id,u.phonenumber,l.license_class,l.license_no,l.valid_until,l.image_path,l.status FROM ev_driver_license l JOIN sys_user u ON l.user_id=u.user_id ORDER BY l.id DESC LIMIT 200`)
	for rows.Next() {
		var id, st int
		var phone, class, no, img string
		var vu sql.NullTime
		_ = rows.Scan(&id, &phone, &class, &no, &vu, &img, &st)
		vus := ""
		if vu.Valid {
			vus = vu.Time.Format("2006-01-02")
		}
		acts := fmt.Sprintf(`<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="reject"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)
		acts += deleteConfirmForm("/admin/license/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(phone), h(class), h(no), h(vus), adminImgLink(img), h(labels.LicenseStatus(st))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminLicenseReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.PathValue("id")
	now := timefmt.Now()
	if r.FormValue("action") == "approve" {
		_, _ = a.DB.Exec(`UPDATE ev_driver_license SET status=1, reviewer='管理员', reviewed_at=?, update_time=? WHERE id=?`, now, now, id)
	} else {
		_, _ = a.DB.Exec(`UPDATE ev_driver_license SET status=2, reviewer='管理员', reviewed_at=?, update_time=? WHERE id=?`, now, now, id)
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
	q := `SELECT u.user_id,u.nick_name,u.phonenumber,COALESCE(w.balance,0) FROM sys_user u LEFT JOIN ev_wallet w ON u.user_id=w.user_id WHERE 1=1`
	var args []any
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (u.phonenumber LIKE ? OR u.nick_name LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY u.user_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var uid int
		var nick, phone string
		var bal float64
		_ = rows.Scan(&uid, &nick, &phone, &bal)
		recharge, spend, _ := biz.WalletTotals(a.DB, int64(uid))
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/wallet/transactions?user_id=%d">流水</a>`, uid)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			h(strconv.Itoa(uid)), h(nick), h(phone), h(fmt.Sprintf("%.2f", bal)),
			h(fmt.Sprintf("%.2f", recharge)), h(fmt.Sprintf("%.2f", spend)),
		}, Actions: template.HTML(acts)})
	}
	_ = rows.Close()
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
	rows, _ := a.DB.Query(`SELECT id,name,count,valid_days,price,description,active,sort FROM ev_pass_product ORDER BY sort, id LIMIT 200`)
	for rows.Next() {
		var id, cnt, days, active, sort int
		var name, desc string
		var price float64
		_ = rows.Scan(&id, &name, &cnt, &days, &price, &desc, &active, &sort)
		en := "是"
		if active == 0 {
			en = "否"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/pass-products/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/pass-products/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(name), h(strconv.Itoa(cnt)), h(strconv.Itoa(days)), h(fmt.Sprintf("%.2f", price)), h(desc), h(en), h(strconv.Itoa(sort))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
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
	sort := formInt(r.FormValue("sort"), 0)
	now := timefmt.Now()
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_pass_product (name,count,valid_days,price,description,active,sort,create_time) VALUES (?,?,?,?,?,?,?,?)`,
			r.FormValue("name"), cnt, days, price, r.FormValue("description"), active, sort, now)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_pass_product SET name=?,count=?,valid_days=?,price=?,description=?,active=?,sort=? WHERE id=?`,
			r.FormValue("name"), cnt, days, price, r.FormValue("description"), active, sort, id)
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
	_, _ = a.DB.Exec(`DELETE FROM ev_pass_product WHERE id=?`, r.FormValue("id"))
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
	q := `SELECT u.user_id,u.nick_name,u.phonenumber,COALESCE(c.score,100),COALESCE(c.academic_year,'') FROM sys_user u LEFT JOIN ev_credit_account c ON u.user_id=c.user_id WHERE 1=1`
	var args []any
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (u.phonenumber LIKE ? OR u.nick_name LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY u.user_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var uid, score int
		var nick, phone, ay string
		_ = rows.Scan(&uid, &nick, &phone, &score, &ay)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			h(strconv.Itoa(uid)), h(nick), h(phone), h(strconv.Itoa(score)), h(ay),
		}})
	}
	_ = rows.Close()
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
	var pts int
	_ = a.DB.QueryRow(`SELECT points FROM ev_credit_rule WHERE id=?`, rid).Scan(&pts)
	var before int
	_ = a.DB.QueryRow(`SELECT score FROM ev_credit_account WHERE user_id=?`, uid).Scan(&before)
	after := before - pts
	if after < 0 {
		after = 0
	}
	_, _ = a.DB.Exec(`INSERT INTO ev_credit_account (user_id,score,academic_year,updated_at) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE score=?`, uid, after, "", timefmt.Now(), after)
	_, _ = a.DB.Exec(`INSERT INTO ev_credit_log (user_id,change_amount,before_score,after_score,type,reason,operator,create_time) VALUES (?,?,?,?,1,?, '管理员',?)`,
		uid, -pts, before, after, r.FormValue("remark"), timefmt.Now())
	redirectList(w, r, "/admin/credit", "扣分完成", true)
}

func (a *Admin) AdminCreditRuleUpdate(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_credit_rule SET points=?, enabled=? WHERE id=?`, r.FormValue("points"), r.FormValue("enabled"), r.FormValue("id"))
	redirectList(w, r, "/admin/credit/rules", "规则已更新", true)
}

func (a *Admin) AdminCreditVideoAdd(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`INSERT INTO ev_learning_video (title,description,duration_sec,points,enabled,create_time) VALUES (?,?,?,?,1,?)`,
		r.FormValue("title"), "", r.FormValue("duration"), r.FormValue("points"), timefmt.Now())
	redirectList(w, r, "/admin/credit/videos", "视频已添加", true)
}

func (a *Admin) AdminCreditVideoDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_learning_video WHERE id=?`, r.FormValue("id"))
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
	rows, _ := a.DB.Query(`SELECT p.id,p.pass_no,u.phonenumber,p.status,p.remark,p.issued_at FROM ev_rfid_pass p JOIN sys_user u ON p.user_id=u.user_id ORDER BY p.id DESC LIMIT 200`)
	for rows.Next() {
		var id, st int
		var no, phone, remark string
		var issued sql.NullTime
		_ = rows.Scan(&id, &no, &phone, &st, &remark, &issued)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/rfid/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/rfid/delete", "id", strconv.Itoa(id))
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="reject"><button class="btn btn-sm btn-danger">驳回</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="lost"><button class="btn btn-sm btn-secondary">挂失</button></form>`, id)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(no), h(phone), h(labels.RFIDPassStatus(st)), h(remark), h(formatNullTime(issued))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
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
	if r.FormValue("action") == "approve" {
		_, _ = a.DB.Exec(`UPDATE ev_rfid_pass SET status=1, issued_at=?, update_time=? WHERE id=?`, now, now, r.FormValue("id"))
	} else if r.FormValue("action") == "reject" {
		_, _ = a.DB.Exec(`UPDATE ev_rfid_pass SET status=3, update_time=? WHERE id=?`, now, r.FormValue("id"))
	} else if r.FormValue("action") == "lost" {
		_, _ = a.DB.Exec(`UPDATE ev_rfid_pass SET status=2, update_time=? WHERE id=?`, now, r.FormValue("id"))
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
	rows, _ := a.DB.Query(`SELECT id,name,address,longitude,latitude FROM ev_campus ORDER BY id LIMIT 200`)
	for rows.Next() {
		var id int
		var name, addr string
		var lon, lat float64
		_ = rows.Scan(&id, &name, &addr, &lon, &lat)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/campuses/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/campuses/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(name), h(addr), h(fmt.Sprintf("%.6f", lon)), h(fmt.Sprintf("%.6f", lat))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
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
	school := formInt(r.FormValue("school_id"), 1)
	id := r.FormValue("id")
	now := timefmt.Now()
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_campus (school_id,name,address,longitude,latitude,create_time) VALUES (?,?,?,?,?,?)`,
			school, r.FormValue("name"), addr, formFloat(lon, 0), formFloat(lat, 0), now)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_campus SET school_id=?,name=?,address=?,longitude=?,latitude=? WHERE id=?`,
			school, r.FormValue("name"), addr, formFloat(lon, 0), formFloat(lat, 0), id)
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
	rows, _ := a.DB.Query(`SELECT sp.id,sp.name,COALESCE(c.name,'全部'),sp.days_of_week,sp.start_time,sp.end_time,sp.max_speed,sp.enabled FROM ev_speed_period sp LEFT JOIN ev_campus c ON sp.campus_id=c.id ORDER BY sp.id LIMIT 200`)
	for rows.Next() {
		var id, max, en int
		var name, campus, days, st, et string
		_ = rows.Scan(&id, &name, &campus, &days, &st, &et, &max, &en)
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/speed-periods/edit?id=%d">编辑</a>`, id)
		acts += deleteConfirmForm("/admin/speed-periods/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{h(strconv.Itoa(id)), h(name), h(campus), h(days), h(st), h(et), h(strconv.Itoa(max)), h(strconv.Itoa(en))},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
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
	var campusID sql.NullInt64
	if cid := strings.TrimSpace(r.FormValue("campus_id")); cid != "" {
		campusID = formInt64(cid)
	}
	id := r.FormValue("id")
	now := timefmt.Now()
	var err error
	if id == "" {
		_, err = a.DB.Exec(`INSERT INTO ev_speed_period (campus_id,name,days_of_week,start_time,end_time,max_speed,enabled,create_time) VALUES (?,?,?,?,?,?,?,?)`,
			campusID, name, days, start, end, formInt(maxSp, 20), enabled, now)
	} else {
		_, err = a.DB.Exec(`UPDATE ev_speed_period SET campus_id=?,name=?,days_of_week=?,start_time=?,end_time=?,max_speed=?,enabled=? WHERE id=?`,
			campusID, name, days, start, end, formInt(maxSp, 20), enabled, id)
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
	_, _ = a.DB.Exec(`DELETE FROM ev_speed_period WHERE id=?`, r.FormValue("id"))
	redirectList(w, r, "/admin/speed-periods", "已删除", true)
}