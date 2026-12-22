package api

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

var phonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

func (a *API) SMSCaptcha(w http.ResponseWriter, r *http.Request) {
	phone := r.URL.Query().Get("phoneNumber")
	if phone == "" {
		response.BizErr(w, "手机号不能为空")
		return
	}
	if !a.DB.Exists("sys_user", bson.M{"phonenumber": phone}) {
		response.BizErr(w, "用户不存在")
		return
	}
	code := a.saveSMS(phone)
	response.OK(w, "", mustAtoi(code))
}

func (a *API) SMSCaptchaNoReg(w http.ResponseWriter, r *http.Request) {
	phone := r.URL.Query().Get("phoneNumber")
	if phone == "" {
		response.BizErr(w, "手机号不能为空")
		return
	}
	code := a.saveSMS(phone)
	response.OK(w, "", mustAtoi(code))
}

func (a *API) saveSMS(phone string) string {
	n, _ := rand.Int(rand.Reader, big.NewInt(900000))
	code := fmt.Sprintf("%06d", n.Int64()+100000)
	_ = a.DB.SaveSMS(phone, code, 5*time.Minute)
	return code
}

func mustAtoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

type smsLoginBody struct {
	Mobile  string `json:"mobile"`
	SMSCode string `json:"smsCode"`
}

func (a *API) SMSLogin(w http.ResponseWriter, r *http.Request) {
	var body smsLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if !a.DB.CheckSMS(body.Mobile, body.SMSCode) {
		response.BizErr(w, "验证码错误或已失效")
		return
	}
	user, ok := a.one("sys_user", bson.M{"phonenumber": body.Mobile})
	if !ok {
		response.BizErr(w, "用户不存在")
		return
	}
	token, err := auth.IssueToken(a.JWTSecret, store.Int64(user, "user_id"))
	if err != nil {
		response.BizErr(w, "登录失败")
		return
	}
	response.TokenLogin(w, token)
}

type registerBody struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Captcha  string `json:"captcha"`
	NickName string `json:"nickName"`
	SchoolID int64  `json:"schoolId"`
	CampusID int64  `json:"campusId"`
}

func (a *API) Register(w http.ResponseWriter, r *http.Request) {
	var body registerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	phone := strings.TrimSpace(body.Phone)
	if !phonePattern.MatchString(phone) {
		response.BizErr(w, "手机号格式不正确")
		return
	}
	pwd := strings.TrimSpace(body.Password)
	if len(pwd) < 6 || len(pwd) > 20 {
		response.BizErr(w, "密码长度需为6-20位")
		return
	}
	if strings.TrimSpace(body.Captcha) == "" || !a.DB.CheckSMS(phone, strings.TrimSpace(body.Captcha)) {
		response.BizErr(w, "验证码错误或已过期")
		return
	}
	if a.DB.Exists("sys_user", bson.M{"phonenumber": phone}) {
		response.BizErr(w, "该手机号已注册")
		return
	}
	schoolID := body.SchoolID
	if schoolID == 0 {
		schoolID = 1
	}
	campusID := body.CampusID
	if campusID == 0 {
		campusID = 1
	}
	if !a.DB.Exists("ev_school", bson.M{"id": schoolID}) {
		response.BizErr(w, "校区不存在")
		return
	}
	campus, ok := a.one("ev_campus", bson.M{"id": campusID})
	if !ok || store.Int64(campus, "school_id") != schoolID {
		response.BizErr(w, "校区不存在")
		return
	}
	nick := strings.TrimSpace(body.NickName)
	if nick == "" {
		nick = "同学" + phone[len(phone)-4:]
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	now := timefmt.Now()
	uid, err := a.DB.InsertAuto("sys_user", "user_id", bson.M{
		"user_name": phone, "nick_name": nick, "phonenumber": phone, "password": string(hash),
		"avatar": media.SeedPath("avatar-default.jpg"), "email": "", "sex": "0", "status": "0",
		"school_id": schoolID, "campus_id": campusID, "create_time": now,
		"wallet": bson.M{"balance": int64(0), "updated_at": now},
		"credit": bson.M{"score": 100, "academic_year": biz.CurrentAcademicYear(now), "updated_at": now},
		"campus": bson.M{"id": campusID, "name": store.Str(campus, "name")},
	})
	if err != nil {
		response.BizErr(w, "注册失败")
		return
	}
	_ = biz.EnsureWallet(a.DB, uid)
	_, _ = biz.EnsureCreditAccount(a.DB, uid)
	token, err := auth.IssueToken(a.JWTSecret, uid)
	if err != nil {
		response.BizErr(w, "注册失败")
		return
	}
	response.OK(w, "注册成功", map[string]any{"userId": uid, "phone": phone, "token": token})
}

type loginBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *API) PasswordLogin(w http.ResponseWriter, r *http.Request) {
	var body loginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	user, ok := a.one("sys_user", bson.M{"$or": []bson.M{{"phonenumber": body.Username}, {"user_name": body.Username}}})
	if !ok || bcrypt.CompareHashAndPassword([]byte(store.Str(user, "password")), []byte(body.Password)) != nil {
		response.BizErr(w, "用户名或密码错误")
		return
	}
	token, _ := auth.IssueToken(a.JWTSecret, store.Int64(user, "user_id"))
	response.TokenLogin(w, token)
}

func (a *API) GetInfo(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	user, found := a.one("sys_user", bson.M{"user_id": uid})
	if !found {
		response.BizErr(w, "用户不存在")
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	campusID := store.Int64(user, "campus_id")
	schoolID := store.Int64(user, "school_id")
	campusName := store.SubStr(user, "campus", "name")
	if campusName == "" {
		campusName = store.NameOf(a.DB, "ev_campus", "id", campusID, "name")
	}
	score, _ := biz.EnsureCreditAccount(a.DB, uid)
	_ = biz.EnsureWallet(a.DB, uid)
	bal, _ := biz.WalletBalance(a.DB, uid)
	hasRent, rentVID := biz.HasActiveMonthlyRent(a.DB, uid)
	var rentV any
	if hasRent {
		rentV = rentVID
	}
	ct, _ := store.TimeVal(user, "create_time")
	response.GetInfoExtended(w, map[string]any{
		"userId": uid, "userName": store.Str(user, "user_name"), "nickName": store.Str(user, "nick_name"),
		"phonenumber": store.Str(user, "phonenumber"), "avatar": store.Str(user, "avatar"), "email": store.Str(user, "email"),
		"sex": store.Str(user, "sex"), "createTime": timefmt.Format(ct),
	}, map[string]any{
		"schoolId": schoolID, "campusId": campusID, "campusName": campusName,
		"realNameStatus": biz.RealNameAPIStatus(a.DB, uid),
		"licenseStatus":  biz.LicenseAPIStatus(a.DB, uid),
		"creditScore":    score, "balance": bal,
		"hasMonthlyRent": hasRent, "monthlyRentVehicleId": rentV,
	})
}

func (a *API) Logout(w http.ResponseWriter, r *http.Request) {
	response.OKMsg(w, "退出成功")
}

func (a *API) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		Avatar string `json:"avatar"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	path := strings.TrimSpace(body.Avatar)
	if !validAvatarPath(path) {
		response.BizErr(w, "头像地址无效")
		return
	}
	if _, err := a.DB.Set("sys_user", bson.M{"user_id": uid}, bson.M{"avatar": path}); err != nil {
		response.BizErr(w, "头像保存失败")
		return
	}
	response.OK(w, "头像已更新", map[string]any{"avatar": path})
}

func validAvatarPath(path string) bool {
	if path == "" || len(path) > 240 || strings.Contains(path, "..") {
		return false
	}
	if !strings.HasPrefix(path, "/uploads/") {
		return false
	}
	dot := strings.LastIndex(path, ".")
	if dot < 0 || dot == len(path)-1 {
		return false
	}
	ext := strings.ToLower(path[dot+1:])
	switch ext {
	case "jpg", "jpeg", "png", "webp", "heic":
		return true
	default:
		return false
	}
}
