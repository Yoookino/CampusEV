package admin

import (
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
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
	d := a.base(sess)
	d.Title = "实名审核"
	d.Nav = "realname"
	d.Headers = []string{"ID", "手机", "姓名", "学号", "状态", "提交时间"}
	rows, _ := a.DB.Query(`SELECT r.id,u.phonenumber,r.real_name,r.student_no,r.status,r.create_time FROM ev_realname r JOIN sys_user u ON r.user_id=u.user_id ORDER BY r.id DESC LIMIT 100`)
	for rows.Next() {
		var id, st int
		var phone, name, sno string
		var ct time.Time
		_ = rows.Scan(&id, &phone, &name, &sno, &st, &ct)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(phone), template.HTML(name), template.HTML(sno), template.HTML(labels.RealNameStatus(st)), template.HTML(timefmt.Format(ct))},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/realname/%d/review"><input type="hidden" name="action" value="reject"><input name="reason" placeholder="原因"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)),
		})
	}
	_ = rows.Close()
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
	http.Redirect(w, r, "/admin/realname", http.StatusFound)
}

func (a *Admin) AdminLicense(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "驾照审核"
	d.Nav = "license"
	d.Headers = []string{"ID", "手机", "车型", "驾照号", "有效期", "状态"}
	rows, _ := a.DB.Query(`SELECT l.id,u.phonenumber,l.license_class,l.license_no,l.valid_until,l.status FROM ev_driver_license l JOIN sys_user u ON l.user_id=u.user_id ORDER BY l.id DESC LIMIT 100`)
	for rows.Next() {
		var id, st int
		var phone, class, no string
		var vu sql.NullTime
		_ = rows.Scan(&id, &phone, &class, &no, &vu, &st)
		vus := ""
		if vu.Valid {
			vus = vu.Time.Format("2006-01-02")
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(phone), template.HTML(class), template.HTML(no), template.HTML(vus), template.HTML(labels.LicenseStatus(st))},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>
<form class="inline" method="POST" action="/admin/license/%d/review"><input type="hidden" name="action" value="reject"><button class="btn btn-sm btn-danger">驳回</button></form>`, id, id)),
		})
	}
	_ = rows.Close()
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
	http.Redirect(w, r, "/admin/license", http.StatusFound)
}

func (a *Admin) AdminWallet(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "钱包管理"
	d.Nav = "wallet"
	d.Headers = []string{"用户ID", "手机", "余额", "最近流水"}
	rows, _ := a.DB.Query(`SELECT u.user_id,u.phonenumber,COALESCE(w.balance,0) FROM sys_user u LEFT JOIN ev_wallet w ON u.user_id=w.user_id ORDER BY u.user_id LIMIT 100`)
	for rows.Next() {
		var uid int
		var phone string
		var bal float64
		_ = rows.Scan(&uid, &phone, &bal)
		var remark string
		_ = a.DB.QueryRow(`SELECT remark FROM ev_wallet_txn WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).Scan(&remark)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			template.HTML(strconv.Itoa(uid)), template.HTML(phone), template.HTML(fmt.Sprintf("%.2f", bal)), template.HTML(remark),
		}})
	}
	_ = rows.Close()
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
	d.Headers = []string{"ID", "名称", "次数", "有效天", "价格", "启用"}
	d.NewURL = ""
	rows, _ := a.DB.Query(`SELECT id,name,count,valid_days,price,active FROM ev_pass_product ORDER BY sort, id`)
	for rows.Next() {
		var id, cnt, days, active int
		var name string
		var price float64
		_ = rows.Scan(&id, &name, &cnt, &days, &price, &active)
		en := "是"
		if active == 0 {
			en = "否"
		}
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(strconv.Itoa(cnt)), template.HTML(strconv.Itoa(days)), template.HTML(fmt.Sprintf("%.2f", price)), template.HTML(en)},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/pass-products/delete"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-danger">删除</button></form>`, id)),
		})
	}
	_ = rows.Close()
	d.Body = template.HTML(`<form method="POST" action="/admin/pass-products/save" class="card-form">
<label>名称<input name="name"></label><label>次数<input name="count" type="number"></label>
<label>有效天数<input name="valid_days" type="number"></label><label>价格<input name="price" step="0.01"></label>
<label>启用<input name="active" value="1" type="checkbox" checked></label><button class="btn">新增</button></form>`)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminPassProductSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	active := 0
	if r.FormValue("active") != "" {
		active = 1
	}
	_, _ = a.DB.Exec(`INSERT INTO ev_pass_product (name,count,valid_days,price,active,create_time) VALUES (?,?,?,?,?,?)`,
		r.FormValue("name"), r.FormValue("count"), r.FormValue("valid_days"), r.FormValue("price"), active, timefmt.Now())
	http.Redirect(w, r, "/admin/pass-products", http.StatusFound)
}

func (a *Admin) AdminPassProductDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_pass_product WHERE id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/pass-products", http.StatusFound)
}

func (a *Admin) AdminCredit(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "信用分管理"
	d.Nav = "credit"
	d.Headers = []string{"用户", "手机", "信用分"}
	rows, _ := a.DB.Query(`SELECT u.user_id,u.nick_name,u.phonenumber,COALESCE(c.score,100) FROM sys_user u LEFT JOIN ev_credit_account c ON u.user_id=c.user_id ORDER BY u.user_id LIMIT 50`)
	for rows.Next() {
		var uid, score int
		var nick, phone string
		_ = rows.Scan(&uid, &nick, &phone, &score)
		d.Rows = append(d.Rows, ListRow{Cells: []template.HTML{
			template.HTML(nick), template.HTML(phone), template.HTML(strconv.Itoa(score)),
		}})
	}
	_ = rows.Close()
	extra := `<h3>扣分</h3><form method="POST" action="/admin/credit/deduct"><label>用户ID<input name="user_id"></label><label>规则ID<input name="rule_id"></label><label>备注<input name="remark"></label><button class="btn">扣分</button></form>`
	extra += `<h3>学习视频</h3><form method="POST" action="/admin/credit/video"><label>标题<input name="title"></label><label>时长秒<input name="duration" type="number"></label><label>积分<input name="points" type="number"></label><button class="btn">添加</button></form>`
	d.Body = template.HTML(extra)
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
	http.Redirect(w, r, "/admin/credit", http.StatusFound)
}

func (a *Admin) AdminCreditRuleUpdate(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_credit_rule SET points=?, enabled=? WHERE id=?`, r.FormValue("points"), r.FormValue("enabled"), r.FormValue("id"))
	http.Redirect(w, r, "/admin/credit", http.StatusFound)
}

func (a *Admin) AdminCreditVideoAdd(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`INSERT INTO ev_learning_video (title,description,duration_sec,points,enabled,create_time) VALUES (?,?,?,?,1,?)`,
		r.FormValue("title"), "", r.FormValue("duration"), r.FormValue("points"), timefmt.Now())
	http.Redirect(w, r, "/admin/credit", http.StatusFound)
}

func (a *Admin) AdminCreditVideoDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_learning_video WHERE id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/credit", http.StatusFound)
}

func (a *Admin) AdminRFID(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "通行证管理"
	d.Nav = "rfid"
	d.Headers = []string{"ID", "编号", "用户", "状态"}
	rows, _ := a.DB.Query(`SELECT p.id,p.pass_no,u.phonenumber,p.status FROM ev_rfid_pass p JOIN sys_user u ON p.user_id=u.user_id ORDER BY p.id DESC LIMIT 100`)
	for rows.Next() {
		var id, st int
		var no, phone string
		_ = rows.Scan(&id, &no, &phone, &st)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(no), template.HTML(phone), template.HTML(labels.RFIDPassStatus(st))},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/rfid/review"><input type="hidden" name="id" value="%d"><input type="hidden" name="action" value="approve"><button class="btn btn-sm">通过</button></form>`, id)),
		})
	}
	_ = rows.Close()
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
	} else if r.FormValue("action") == "lost" {
		_, _ = a.DB.Exec(`UPDATE ev_rfid_pass SET status=2, update_time=? WHERE id=?`, now, r.FormValue("id"))
	}
	http.Redirect(w, r, "/admin/rfid", http.StatusFound)
}

func (a *Admin) AdminCampuses(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "校区管理"
	d.Nav = "campuses"
	d.Headers = []string{"ID", "名称", "地址", "经度", "纬度"}
	rows, _ := a.DB.Query(`SELECT id,name,address,longitude,latitude FROM ev_campus ORDER BY id`)
	for rows.Next() {
		var id int
		var name, addr string
		var lon, lat float64
		_ = rows.Scan(&id, &name, &addr, &lon, &lat)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(addr), template.HTML(fmt.Sprintf("%.6f", lon)), template.HTML(fmt.Sprintf("%.6f", lat))},
			Actions: template.HTML(fmt.Sprintf(`<form method="POST" action="/admin/campuses/save"><input type="hidden" name="id" value="%d"><input name="name" value="%s"><input name="addr" value="%s"><input name="lon" value="%.6f"><input name="lat" value="%.6f"><button class="btn btn-sm">保存</button></form>`, id, name, addr, lon, lat)),
		})
	}
	_ = rows.Close()
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminCampusSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`UPDATE ev_campus SET name=?, address=?, longitude=?, latitude=? WHERE id=?`,
		r.FormValue("name"), r.FormValue("addr"), r.FormValue("lon"), r.FormValue("lat"), r.FormValue("id"))
	http.Redirect(w, r, "/admin/campuses", http.StatusFound)
}

func (a *Admin) AdminSpeedPeriods(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "时段限速"
	d.Nav = "speed"
	d.Headers = []string{"ID", "名称", "星期", "开始", "结束", "限速", "启用"}
	rows, _ := a.DB.Query(`SELECT id,name,days_of_week,start_time,end_time,max_speed,enabled FROM ev_speed_period ORDER BY id`)
	for rows.Next() {
		var id, max, en int
		var name, days, st, et string
		_ = rows.Scan(&id, &name, &days, &st, &et, &max, &en)
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{template.HTML(strconv.Itoa(id)), template.HTML(name), template.HTML(days), template.HTML(st), template.HTML(et), template.HTML(strconv.Itoa(max)), template.HTML(strconv.Itoa(en))},
			Actions: template.HTML(fmt.Sprintf(`<form class="inline" method="POST" action="/admin/speed-periods/delete"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-danger">删除</button></form>`, id)),
		})
	}
	_ = rows.Close()
	d.Body = template.HTML(`<form method="POST" action="/admin/speed-periods/save"><label>名称<input name="name"></label><label>星期<input name="days" value="1,2,3,4,5"></label><label>开始<input name="start" type="time"></label><label>结束<input name="end" type="time"></label><label>限速<input name="max" type="number" value="20"></label><button class="btn">新增</button></form>`)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) AdminSpeedPeriodSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`INSERT INTO ev_speed_period (campus_id,name,days_of_week,start_time,end_time,max_speed,enabled,create_time) VALUES (NULL,?,?,?,?,?,1,?)`,
		r.FormValue("name"), r.FormValue("days"), r.FormValue("start"), r.FormValue("end"), r.FormValue("max"), timefmt.Now())
	http.Redirect(w, r, "/admin/speed-periods", http.StatusFound)
}

func (a *Admin) AdminSpeedPeriodDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	_, _ = a.DB.Exec(`DELETE FROM ev_speed_period WHERE id=?`, r.FormValue("id"))
	http.Redirect(w, r, "/admin/speed-periods", http.StatusFound)
}