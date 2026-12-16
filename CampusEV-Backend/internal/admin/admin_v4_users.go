package admin

import (
	"campus-ev/internal/timefmt"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func (a *Admin) UsersList(w http.ResponseWriter, r *http.Request) {
	sess, ok := a.require(w, r)
	if !ok {
		return
	}
	d := a.base(sess)
	d.Title = "用户管理"
	d.Nav = "users"
	d.ListURL = "/admin/users"
	d.NewURL = "/admin/users/new"
	d.Q = r.URL.Query().Get("q")
	d.Headers = []string{"ID", "账号", "昵称", "手机", "校区", "角色", "余额", "信用分", "状态", "注册时间"}
	q := `SELECT u.user_id,u.user_name,u.nick_name,u.phonenumber,c.name,u.status,COALESCE(w.balance,0),COALESCE(cr.score,100),u.create_time
		FROM sys_user u
		LEFT JOIN ev_campus c ON u.campus_id=c.id
		LEFT JOIN ev_wallet w ON u.user_id=w.user_id
		LEFT JOIN ev_credit_account cr ON u.user_id=cr.user_id WHERE 1=1`
	var args []any
	if d.Q != "" {
		like := "%" + d.Q + "%"
		q += ` AND (u.phonenumber LIKE ? OR u.nick_name LIKE ? OR u.user_name LIKE ?)`
		args = append(args, like, like, like)
	}
	q += ` ORDER BY u.user_id DESC LIMIT 200`
	rows, _ := a.DB.Query(q, args...)
	for rows.Next() {
		var id int
		var uname, nick, phone, campus, st string
		var bal float64
		var score int
		var ct string
		_ = rows.Scan(&id, &uname, &nick, &phone, &campus, &st, &bal, &score, &ct)
		stLabel := "正常"
		if st == "1" {
			stLabel = "停用"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/users/edit?id=%d">编辑</a>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/users/reset-pwd"><input type="hidden" name="id" value="%d">
			<input name="new_password" placeholder="新密码" size="8"><button class="btn btn-sm" type="submit">重置密码</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/users/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-secondary" type="submit">启用/停用</button></form>`, id)
		acts += deleteConfirmForm("/admin/users/delete", "id", strconv.Itoa(id))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.Itoa(id)), h(uname), h(nick), h(phone), h(campus), h("用户"),
				h(fmt.Sprintf("%.2f", bal)), h(strconv.Itoa(score)), h(stLabel), h(ct),
			},
			Actions: template.HTML(acts),
		})
	}
	_ = rows.Close()
	if len(d.Rows) == 0 {
		d.EmptyText = "暂无数据"
	}
	a.applyFlash(&d, r)
	a.renderPage(w, "crud_list", d)
}

func (a *Admin) UserForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"sex": "0", "status": "0", "school_id": "1", "campus_id": "1"}
	if id > 0 {
		var phone, nick, uname, email, sex, st, avatar string
		var school, campus int
		_ = a.DB.QueryRow(`SELECT phonenumber,nick_name,user_name,email,sex,status,school_id,campus_id,avatar FROM sys_user WHERE user_id=?`, id).
			Scan(&phone, &nick, &uname, &email, &sex, &st, &school, &campus, &avatar)
		vals["phone"] = phone
		vals["nick_name"] = nick
		vals["user_name"] = uname
		vals["email"] = email
		vals["sex"] = sex
		vals["status"] = st
		vals["school_id"] = strconv.Itoa(school)
		vals["campus_id"] = strconv.Itoa(campus)
		vals["avatar"] = avatar
		vals["id"] = strconv.Itoa(id)
	}
	title := "新增用户"
	if id > 0 {
		title = "编辑用户"
	}
	fields := []FormField{ffHidden("id", vals["id"]),
		ff("phone", "手机号*", vals["phone"], "text", nil),
		ff("nick_name", "昵称", vals["nick_name"], "text", nil),
		ff("user_name", "账号", vals["user_name"], "text", nil),
		ff("password", "密码(新增必填≥6)", "", "password", nil),
		ff("email", "邮箱", vals["email"], "text", nil),
		ffSelect("sex", "性别", vals["sex"], userSexOpts()),
		ffSelect("school_id", "学校", vals["school_id"], a.selectSchools()),
		ffSelect("campus_id", "校区", vals["campus_id"], a.selectCampuses()),
		ffSelect("status", "状态", vals["status"], userStatusOpts()),
		ff("avatar", "头像URL", vals["avatar"], "text", nil),
	}
	renderFormPage(a, w, r, "users", title, "/admin/users", "/admin/users/save", fields)
}

func (a *Admin) UserSave(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	phone := strings.TrimSpace(r.FormValue("phone"))
	if len(phone) != 11 {
		redirectList(w, r, "/admin/users", "保存失败：手机号须11位", false)
		return
	}
	uname := strings.TrimSpace(r.FormValue("user_name"))
	if uname == "" {
		uname = phone
	}
	now := timefmt.Now()
	pass := r.FormValue("password")
	if id == "" {
		if len(pass) < 6 {
			redirectList(w, r, "/admin/users", "保存失败：密码至少6位", false)
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		if err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		tx, err := a.DB.Begin()
		if err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		defer tx.Rollback()
		res, err := tx.Exec(`INSERT INTO sys_user (user_name,nick_name,phonenumber,password,email,sex,status,school_id,campus_id,avatar,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			uname, r.FormValue("nick_name"), phone, string(hash), r.FormValue("email"), r.FormValue("sex"), r.FormValue("status"),
			formInt(r.FormValue("school_id"), 1), formInt(r.FormValue("campus_id"), 1), r.FormValue("avatar"), now)
		if err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		uid, _ := res.LastInsertId()
		if err := ensureCreditWallet(tx, uid); err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		if err := tx.Commit(); err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		redirectList(w, r, "/admin/users", "保存成功", true)
		return
	}
	q := `UPDATE sys_user SET nick_name=?,phonenumber=?,email=?,sex=?,status=?,school_id=?,campus_id=?,avatar=?`
	args := []any{r.FormValue("nick_name"), phone, r.FormValue("email"), r.FormValue("sex"), r.FormValue("status"),
		formInt(r.FormValue("school_id"), 1), formInt(r.FormValue("campus_id"), 1), r.FormValue("avatar")}
	if pass != "" {
		if len(pass) < 6 {
			redirectList(w, r, "/admin/users", "保存失败：密码至少6位", false)
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		if err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		q += `,password=?`
		args = append(args, string(hash))
	}
	q += ` WHERE user_id=?`
	args = append(args, id)
	if _, err := a.DB.Exec(q, args...); err != nil {
		redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/users", "保存成功", true)
}

func (a *Admin) UserDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	var n int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_ride_order WHERE user_id=? AND status IN (1,2)`, id).Scan(&n)
	if n > 0 {
		redirectList(w, r, "/admin/users", "该用户存在进行中骑行/待支付订单，无法删除", false)
		return
	}
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE user_id=? AND order_type IN (1,2)`, id).Scan(&n)
	if n > 0 {
		redirectList(w, r, "/admin/users", "该用户存在进行中充电订单，无法删除", false)
		return
	}
	var phone string
	_ = a.DB.QueryRow(`SELECT phonenumber FROM sys_user WHERE user_id=?`, id).Scan(&phone)
	tx, err := a.DB.Begin()
	if err != nil {
		redirectList(w, r, "/admin/users", "删除失败", false)
		return
	}
	defer tx.Rollback()
	_, _ = tx.Exec(`DELETE FROM ev_wallet_txn WHERE user_id=?`, id)
	_, _ = tx.Exec(`DELETE FROM ev_wallet WHERE user_id=?`, id)
	_, _ = tx.Exec(`DELETE FROM ev_credit_account WHERE user_id=?`, id)
	_, _ = tx.Exec(`DELETE FROM ev_credit_log WHERE user_id=?`, id)
	if phone != "" {
		_, _ = tx.Exec(`DELETE FROM ev_sms_code WHERE phone=?`, phone)
	}
	res, err := tx.Exec(`DELETE FROM sys_user WHERE user_id=?`, id)
	if err != nil {
		redirectList(w, r, "/admin/users", "删除失败："+err.Error(), false)
		return
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		redirectList(w, r, "/admin/users", "记录不存在", false)
		return
	}
	_ = tx.Commit()
	redirectList(w, r, "/admin/users", "已删除", true)
}

func (a *Admin) UserResetPwd(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	pass := r.FormValue("new_password")
	if len(pass) < 6 {
		redirectList(w, r, "/admin/users", "密码至少6位", false)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		redirectList(w, r, "/admin/users", "重置失败", false)
		return
	}
	_, err = a.DB.Exec(`UPDATE sys_user SET password=? WHERE user_id=?`, string(hash), r.FormValue("id"))
	if err != nil {
		redirectList(w, r, "/admin/users", "重置失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/users", "密码已重置", true)
}

func (a *Admin) UserToggle(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	id := r.FormValue("id")
	var st string
	if err := a.DB.QueryRow(`SELECT status FROM sys_user WHERE user_id=?`, id).Scan(&st); err != nil {
		redirectList(w, r, "/admin/users", "用户不存在", false)
		return
	}
	newSt := "1"
	if st == "1" {
		newSt = "0"
	}
	_, _ = a.DB.Exec(`UPDATE sys_user SET status=? WHERE user_id=?`, newSt, id)
	redirectList(w, r, "/admin/users", "状态已更新", true)
}