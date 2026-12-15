package api

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (a *API) SMSCaptcha(w http.ResponseWriter, r *http.Request) {
	phone := r.URL.Query().Get("phoneNumber")
	if phone == "" {
		response.BizErr(w, "手机号不能为空")
		return
	}
	var uid int64
	err := a.DB.QueryRow(`SELECT user_id FROM sys_user WHERE phonenumber=?`, phone).Scan(&uid)
	if err != nil {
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
	exp := time.Now().Add(5 * time.Minute)
	_, _ = a.DB.Exec(`INSERT INTO ev_sms_code (phone,code,expire_time,used) VALUES (?,?,?,0)`, phone, code, exp)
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
	if !a.checkSMS(body.Mobile, body.SMSCode) {
		response.BizErr(w, "验证码错误或已失效")
		return
	}
	var uid int64
	err := a.DB.QueryRow(`SELECT user_id FROM sys_user WHERE phonenumber=?`, body.Mobile).Scan(&uid)
	if err != nil {
		response.BizErr(w, "用户不存在")
		return
	}
	token, err := auth.IssueToken(a.JWTSecret, uid)
	if err != nil {
		response.BizErr(w, "登录失败")
		return
	}
	response.TokenLogin(w, token)
}

func (a *API) checkSMS(phone, code string) bool {
	var id int64
	var exp time.Time
	var used int
	err := a.DB.QueryRow(`SELECT id,expire_time,used FROM ev_sms_code WHERE phone=? AND code=? ORDER BY id DESC LIMIT 1`,
		phone, code).Scan(&id, &exp, &used)
	if err != nil || used == 1 || time.Now().After(exp) {
		return false
	}
	_, _ = a.DB.Exec(`UPDATE ev_sms_code SET used=1 WHERE id=?`, id)
	return true
}

type registerBody struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Captcha  string `json:"captcha"`
}

func (a *API) Register(w http.ResponseWriter, r *http.Request) {
	var body registerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	var exists int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM sys_user WHERE phonenumber=?`, body.Phone).Scan(&exists)
	if exists > 0 {
		response.BizErr(w, "用户已存在")
		return
	}
	if body.Captcha != "" && !a.checkSMS(body.Phone, body.Captcha) {
		response.BizErr(w, "验证码错误")
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	now := timefmt.Now()
	_, err := a.DB.Exec(`INSERT INTO sys_user (user_name,nick_name,phonenumber,password,school_id,campus_id,create_time) VALUES (?,?,?,?,1,1,?)`,
		body.Phone, body.Phone, body.Phone, string(hash), now)
	if err != nil {
		response.BizErr(w, "注册失败")
		return
	}
	response.OKMsg(w, "注册成功")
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
	var uid int64
	var pwd string
	err := a.DB.QueryRow(`SELECT user_id,password FROM sys_user WHERE phonenumber=? OR user_name=? LIMIT 1`,
		body.Username, body.Username).Scan(&uid, &pwd)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(pwd), []byte(body.Password)) != nil {
		response.BizErr(w, "用户名或密码错误")
		return
	}
	token, _ := auth.IssueToken(a.JWTSecret, uid)
	response.TokenLogin(w, token)
}

func (a *API) GetInfo(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var u struct {
		UserID      int64
		UserName    string
		NickName    string
		Phonenumber string
		Avatar      string
		Email       string
		Sex         string
		CreateTime  time.Time
	}
	var schoolID, campusID int64
	err := a.DB.QueryRow(`SELECT user_id,user_name,nick_name,phonenumber,avatar,email,sex,create_time,school_id,campus_id FROM sys_user WHERE user_id=?`, uid).
		Scan(&u.UserID, &u.UserName, &u.NickName, &u.Phonenumber, &u.Avatar, &u.Email, &u.Sex, &u.CreateTime, &schoolID, &campusID)
	if err != nil {
		response.BizErr(w, "用户不存在")
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	var campusName string
	_ = a.DB.QueryRow(`SELECT name FROM ev_campus WHERE id=?`, campusID).Scan(&campusName)
	score, _ := biz.EnsureCreditAccount(a.DB, uid)
	_ = biz.EnsureWallet(a.DB, uid)
	bal, _ := biz.WalletBalance(a.DB, uid)
	response.GetInfoExtended(w, map[string]any{
		"userId": u.UserID, "userName": u.UserName, "nickName": u.NickName,
		"phonenumber": u.Phonenumber, "avatar": u.Avatar, "email": u.Email,
		"sex": u.Sex, "createTime": timefmt.Format(u.CreateTime),
	}, map[string]any{
		"schoolId": schoolID, "campusId": campusID, "campusName": campusName,
		"realNameStatus": biz.RealNameAPIStatus(a.DB, uid),
		"licenseStatus":  biz.LicenseAPIStatus(a.DB, uid),
		"creditScore":    score, "balance": bal,
	})
}

func (a *API) Logout(w http.ResponseWriter, r *http.Request) {
	response.OKMsg(w, "退出成功")
}