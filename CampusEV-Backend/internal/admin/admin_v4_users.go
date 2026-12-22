package admin

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/bcrypt"
)

func userStatusText(doc bson.M) string {
	if s := ds(doc, "status"); s != "" {
		return s
	}
	return strconv.FormatInt(di(doc, "status"), 10)
}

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
	for _, doc := range a.docs("sys_user", bson.M{}, bson.D{{Key: "user_id", Value: -1}}, 200) {
		if !matchQ(d.Q, ds(doc, "phonenumber"), ds(doc, "nick_name"), ds(doc, "user_name")) {
			continue
		}
		id := di(doc, "user_id")
		bal := store.SubFloat(doc, "wallet", "balance")
		score := int64(100)
		if credit := store.Sub(doc, "credit"); credit != nil && store.Has(credit, "score") {
			score = di(credit, "score")
		}
		campusName := store.SubStr(doc, "campus", "name")
		if campusName == "" {
			campusName = a.nameOf("ev_campus", "id", di(doc, "campus_id"), "name")
		}
		stLabel := "正常"
		if userStatusText(doc) == "1" {
			stLabel = "停用"
		}
		acts := fmt.Sprintf(`<a class="btn btn-sm" href="/admin/users/edit?id=%d">编辑</a>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/users/reset-pwd"><input type="hidden" name="id" value="%d">
			<input name="new_password" placeholder="新密码" size="8"><button class="btn btn-sm" type="submit">重置密码</button></form>`, id)
		acts += fmt.Sprintf(`<form class="inline" method="POST" action="/admin/users/toggle"><input type="hidden" name="id" value="%d"><button class="btn btn-sm btn-secondary" type="submit">启用/停用</button></form>`, id)
		acts += deleteConfirmForm("/admin/users/delete", "id", strconv.FormatInt(id, 10))
		d.Rows = append(d.Rows, ListRow{
			Cells: []template.HTML{
				h(strconv.FormatInt(id, 10)), h(ds(doc, "user_name")), h(ds(doc, "nick_name")), h(ds(doc, "phonenumber")),
				h(campusName), h("用户"),
				h(fmt.Sprintf("%.2f", bal)), h(strconv.FormatInt(score, 10)), h(stLabel), h(docTime(doc, "create_time")),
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

func (a *Admin) UserForm(w http.ResponseWriter, r *http.Request) {
	id := formInt(r.URL.Query().Get("id"), 0)
	vals := map[string]string{"sex": "0", "status": "0", "school_id": "1", "campus_id": "1"}
	if id > 0 {
		if doc := a.one("sys_user", bson.M{"user_id": int64(id)}); doc != nil {
			vals["phone"] = ds(doc, "phonenumber")
			vals["nick_name"] = ds(doc, "nick_name")
			vals["user_name"] = ds(doc, "user_name")
			vals["email"] = ds(doc, "email")
			vals["sex"] = ds(doc, "sex")
			if vals["sex"] == "" {
				vals["sex"] = strconv.FormatInt(di(doc, "sex"), 10)
			}
			vals["status"] = userStatusText(doc)
			vals["school_id"] = strconv.FormatInt(di(doc, "school_id"), 10)
			vals["campus_id"] = strconv.FormatInt(di(doc, "campus_id"), 10)
			vals["avatar"] = ds(doc, "avatar")
			vals["id"] = strconv.Itoa(id)
		}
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
	campusID := int64(formInt(r.FormValue("campus_id"), 1))
	campusName := a.nameOf("ev_campus", "id", campusID, "name")
	campusSnap := bson.M{"id": campusID, "name": campusName}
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
		_, err = a.DB.InsertAuto("sys_user", "user_id", bson.M{
			"user_name": uname, "nick_name": r.FormValue("nick_name"), "phonenumber": phone, "password": string(hash),
			"email": r.FormValue("email"), "sex": r.FormValue("sex"), "status": r.FormValue("status"),
			"school_id": formInt(r.FormValue("school_id"), 1), "campus_id": campusID,
			"avatar": r.FormValue("avatar"), "create_time": now,
			"wallet": bson.M{"balance": 0.0, "updated_at": now},
			"credit": bson.M{"score": 100, "academic_year": academicYearNow(), "updated_at": now},
			"campus": campusSnap,
		})
		if err != nil {
			redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
			return
		}
		redirectList(w, r, "/admin/users", "保存成功", true)
		return
	}
	fields := bson.M{
		"nick_name": r.FormValue("nick_name"), "phonenumber": phone, "email": r.FormValue("email"),
		"sex": r.FormValue("sex"), "status": r.FormValue("status"),
		"school_id": formInt(r.FormValue("school_id"), 1), "campus_id": campusID,
		"avatar": r.FormValue("avatar"),
	}
	if r.FormValue("campus_id") != "" {
		fields["campus"] = campusSnap
	}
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
		fields["password"] = string(hash)
	}
	if _, err := a.DB.Set("sys_user", bson.M{"user_id": id64(id)}, fields); err != nil {
		redirectList(w, r, "/admin/users", "保存失败："+err.Error(), false)
		return
	}
	redirectList(w, r, "/admin/users", "保存成功", true)
}

func userRefChecks() []store.RefRule {
	out := make([]store.RefRule, 0, len(store.RefRules))
	for _, rule := range store.RefRules {
		if rule.Parent == "sys_user" {
			out = append(out, rule)
		}
	}
	return out
}

func (a *Admin) userHasBlockingRefs(ctx context.Context, uid int64) (blocked bool, err error) {
	n, err := a.DB.CountCtx(ctx, "ev_ride_order", bson.M{"user_id": uid, "status": bson.M{"$in": []int{1, 2}}})
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	n, err = a.DB.CountCtx(ctx, "ev_charging_order", bson.M{"user_id": uid, "order_type": bson.M{"$in": []int{1, 2}}})
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	for _, rule := range userRefChecks() {
		n, err = a.DB.CountCtx(ctx, rule.Coll, bson.M{rule.Field: uid})
		if err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (a *Admin) UserDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r); !ok {
		return
	}
	_ = r.ParseForm()
	uid := id64(r.FormValue("id"))
	user := a.one("sys_user", bson.M{"user_id": uid})
	if user == nil {
		redirectList(w, r, "/admin/users", "记录不存在", false)
		return
	}
	blocked, err := a.userHasBlockingRefs(a.DB.Ctx(), uid)
	if err != nil {
		redirectList(w, r, "/admin/users", "删除失败："+err.Error(), false)
		return
	}
	if blocked {
		msg := "该用户仍有关联记录，无法删除"
		if n, e := a.DB.CountCtx(a.DB.Ctx(), "ev_ride_order", bson.M{"user_id": uid, "status": bson.M{"$in": []int{1, 2}}}); e == nil && n > 0 {
			msg = "该用户存在进行中骑行/待支付订单，无法删除"
		} else if n, e := a.DB.CountCtx(a.DB.Ctx(), "ev_charging_order", bson.M{"user_id": uid, "order_type": bson.M{"$in": []int{1, 2}}}); e == nil && n > 0 {
			msg = "该用户存在进行中充电订单，无法删除"
		}
		redirectList(w, r, "/admin/users", msg, false)
		return
	}
	phone := store.Str(user, "phonenumber")
	if phone == "" {
		phone = a.phoneOf(uid)
	}
	err = a.DB.WithTxn(func(ctx mongo.SessionContext) error {
		if _, err := a.DB.SetCtx(ctx, "sys_user", bson.M{"user_id": uid}, bson.M{"_delete_guard": timefmt.Now()}); err != nil {
			return err
		}
		if err := hitAdminFailpoint("after_user_guard"); err != nil {
			return err
		}
		blocked, err := a.userHasBlockingRefs(ctx, uid)
		if err != nil {
			return err
		}
		if blocked {
			return fmt.Errorf("该用户仍有关联记录，无法删除")
		}
		n, err := a.DB.DeleteOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("记录不存在")
		}
		return hitAdminFailpoint("after_user_delete")
	})
	if err != nil {
		redirectList(w, r, "/admin/users", "删除失败："+err.Error(), false)
		return
	}
	if _, err := a.DB.CountCtx(a.DB.Ctx(), "sys_user", bson.M{"user_id": uid}); err == nil {
		if left := a.one("sys_user", bson.M{"user_id": uid}); left != nil {
			redirectList(w, r, "/admin/users", "删除失败：记录仍在", false)
			return
		}
	}
	blocked, err = a.userHasBlockingRefs(a.DB.Ctx(), uid)
	if err != nil || blocked {
		_, _ = a.DB.C("sys_user").InsertOne(a.DB.Ctx(), user)
		redirectList(w, r, "/admin/users", "该用户仍有关联记录，无法删除", false)
		return
	}
	if phone != "" {
		_, _ = a.DB.DeleteMany("ev_sms_code", bson.M{"phone": phone})
	}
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
	_, err = a.DB.Set("sys_user", bson.M{"user_id": id64(r.FormValue("id"))}, bson.M{"password": string(hash)})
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
	id := id64(r.FormValue("id"))
	doc := a.one("sys_user", bson.M{"user_id": id})
	if doc == nil {
		redirectList(w, r, "/admin/users", "用户不存在", false)
		return
	}
	newSt := "1"
	if userStatusText(doc) == "1" {
		newSt = "0"
	}
	_, _ = a.DB.Set("sys_user", bson.M{"user_id": id}, bson.M{"status": newSt})
	redirectList(w, r, "/admin/users", "状态已更新", true)
}
