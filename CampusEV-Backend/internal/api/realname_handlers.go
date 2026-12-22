package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) UploadFile(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		response.BizErr(w, "上传失败")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		response.BizErr(w, "请选择文件")
		return
	}
	defer file.Close()
	url, err := saveUpload(hdr.Filename, file)
	if err != nil {
		response.BizErr(w, "保存失败")
		return
	}
	response.OK(w, "", map[string]any{"url": url})
}

func (a *API) RealnameMe(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	doc := store.Sub(user, "realname")
	if doc == nil {
		response.OK(w, "", nil)
		return
	}
	status := int(store.Int64(doc, "status"))
	response.OK(w, "", map[string]any{
		"id": store.Int64(doc, "id"), "idType": store.Int64(doc, "id_type"), "realName": store.Str(doc, "real_name"),
		"idNumber":   biz.MaskIDNumber(store.Str(doc, "id_number")),
		"idFrontImg": store.Str(doc, "id_front_img"), "idBackImg": store.Str(doc, "id_back_img"),
		"studentNo": store.Str(doc, "student_no"), "schoolId": store.Int64(doc, "school_id"), "campusId": store.Int64(doc, "campus_id"),
		"studentCardImg": store.Str(doc, "student_card_img"), "status": biz.RealNameAPIStatus(a.DB, uid),
		"statusLabel": labels.RealNameStatus(status), "rejectReason": store.Str(doc, "reject_reason"),
		"createTime": fmtDocTime(doc, "create_time"), "reviewedAt": fmtDocTime(doc, "reviewed_at"),
	})
}

func (a *API) RealnameSubmit(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		IDType         int    `json:"idType"`
		RealName       string `json:"realName"`
		IDNumber       string `json:"idNumber"`
		IDFrontImg     string `json:"idFrontImg"`
		IDBackImg      string `json:"idBackImg"`
		StudentNo      string `json:"studentNo"`
		SchoolID       int64  `json:"schoolId"`
		CampusID       int64  `json:"campusId"`
		StudentCardImg string `json:"studentCardImg"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if body.IDType != 1 && body.IDType != 2 {
		response.BizErr(w, "证件类型无效")
		return
	}
	if body.RealName == "" || body.IDNumber == "" || body.StudentNo == "" {
		response.BizErr(w, "请填写必填信息")
		return
	}
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	existing := store.Sub(user, "realname")
	has := existing != nil
	if has {
		status := store.Int64(existing, "status")
		if status == 1 {
			response.BizErr(w, "已完成实名认证")
			return
		}
		if status == 0 {
			response.BizErr(w, "审核中，请稍候")
			return
		}
	}
	occupied, err := biz.RealnameOccupied(a.DB, uid, body.IDNumber, body.StudentNo)
	if err != nil {
		response.BizErr(w, "提交失败")
		return
	}
	if occupied {
		response.BizErr(w, "该证件或学号已被其他账号绑定")
		return
	}
	now := time.Now().In(time.Local)
	var id int64
	var createTime time.Time = now
	if has && store.Has(existing, "id") {
		id = store.Int64(existing, "id")
	}
	if id == 0 {
		id, _ = a.DB.NextID("ev_realname")
	}
	if has {
		if ct, ok := store.TimeVal(existing, "create_time"); ok {
			createTime = ct
		}
	}
	subdoc := bson.M{
		"id": id, "id_type": body.IDType, "real_name": body.RealName, "id_number": body.IDNumber,
		"id_front_img": body.IDFrontImg, "id_back_img": body.IDBackImg, "student_no": body.StudentNo,
		"school_id": body.SchoolID, "campus_id": body.CampusID, "student_card_img": body.StudentCardImg,
		"status": 0, "reject_reason": "", "reviewer": "", "reviewed_at": nil,
		"create_time": createTime, "update_time": now,
	}
	resubmit := has && store.Int64(existing, "status") == 2
	if err := biz.SubmitRealname(a.DB, uid, subdoc, resubmit); err != nil {
		if err.Error() == "该证件或学号已被其他账号绑定" {
			response.BizErr(w, err.Error())
			return
		}
		response.BizErr(w, "提交失败")
		return
	}
	response.OK(w, "", map[string]any{"id": id, "status": 0})
}

func (a *API) LicenseMe(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	doc := store.Sub(user, "driver_license")
	if doc == nil {
		response.OK(w, "", nil)
		return
	}
	status := int(store.Int64(doc, "status"))
	response.OK(w, "", map[string]any{
		"id": store.Int64(doc, "id"), "licenseNo": store.Str(doc, "license_no"), "licenseClass": store.Str(doc, "license_class"),
		"validFrom": formatDateDoc(doc, "valid_from"), "validUntil": formatDateDoc(doc, "valid_until"),
		"imagePath": store.Str(doc, "image_path"), "status": biz.LicenseAPIStatus(a.DB, uid),
		"statusLabel": labels.LicenseStatus(status), "rejectReason": store.Str(doc, "reject_reason"),
		"createTime": fmtDocTime(doc, "create_time"), "reviewedAt": fmtDocTime(doc, "reviewed_at"),
	})
}

func formatDateDoc(doc bson.M, key string) string {
	if t, ok := store.TimeVal(doc, key); ok {
		return t.Format("2006-01-02")
	}
	return store.Str(doc, key)
}

func (a *API) LicenseSubmit(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		LicenseNo    string `json:"licenseNo"`
		LicenseClass string `json:"licenseClass"`
		ValidFrom    string `json:"validFrom"`
		ValidUntil   string `json:"validUntil"`
		ImagePath    string `json:"imagePath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	class := body.LicenseClass
	if len(class) > 0 {
		class = string(class[0])
	}
	if class != "D" && class != "E" && class != "F" {
		response.BizErr(w, "准驾车型无效")
		return
	}
	vu, err := time.ParseInLocation("2006-01-02", body.ValidUntil, time.Local)
	if err != nil || biz.LicenseDateExpired(vu, time.Now()) {
		response.BizErr(w, "有效期无效")
		return
	}
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	if dl := store.Sub(user, "driver_license"); dl != nil && store.Int64(dl, "status") == 0 {
		response.BizErr(w, "审核中，请稍候")
		return
	}
	now := time.Now().In(time.Local)
	var vf any
	if body.ValidFrom != "" {
		if t, e := time.ParseInLocation("2006-01-02", body.ValidFrom, time.Local); e == nil {
			vf = t
		} else {
			vf = body.ValidFrom
		}
	}
	id, err := a.DB.NextID("ev_driver_license")
	if err != nil {
		response.BizErr(w, "提交失败")
		return
	}
	subdoc := bson.M{
		"id": id, "license_no": body.LicenseNo, "license_class": class,
		"valid_from": vf, "valid_until": vu, "image_path": body.ImagePath, "status": 0,
		"reject_reason": "", "reviewer": "", "reviewed_at": nil,
		"create_time": now, "update_time": now,
	}
	if err := biz.SubmitLicense(a.DB, uid, subdoc); err != nil {
		if err.Error() == "审核中，请稍候" {
			response.BizErr(w, err.Error())
			return
		}
		response.BizErr(w, "提交失败")
		return
	}
	response.OK(w, "", map[string]any{"id": id, "status": 0})
}
