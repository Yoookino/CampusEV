package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

func (a *API) UploadFile(w http.ResponseWriter, r *http.Request) {
	_, ok := a.requireUser(w, r)
	if !ok {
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
	var id, idType, status int
	var realName, idNum, front, back, studentNo string
	var schoolID, campusID int64
	var stuCard, reject string
	var ct, reviewed sql.NullTime
	err := a.DB.QueryRow(`SELECT id,id_type,real_name,id_number,id_front_img,id_back_img,student_no,school_id,campus_id,student_card_img,status,reject_reason,create_time,reviewed_at FROM ev_realname WHERE user_id=?`, uid).
		Scan(&id, &idType, &realName, &idNum, &front, &back, &studentNo, &schoolID, &campusID, &stuCard, &status, &reject, &ct, &reviewed)
	if err == sql.ErrNoRows {
		response.OK(w, "", nil)
		return
	}
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	apiSt := biz.RealNameAPIStatus(a.DB, uid)
	response.OK(w, "", map[string]any{
		"id": id, "idType": idType, "realName": realName, "idNumber": biz.MaskIDNumber(idNum),
		"idFrontImg": front, "idBackImg": back, "studentNo": studentNo, "schoolId": schoolID, "campusId": campusID,
		"studentCardImg": stuCard, "status": apiSt, "statusLabel": labels.RealNameStatus(status),
		"rejectReason": reject, "createTime": timefmt.Format(ct.Time), "reviewedAt": timefmt.Format(reviewed.Time),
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
	var status int
	err := a.DB.QueryRow(`SELECT status FROM ev_realname WHERE user_id=?`, uid).Scan(&status)
	if err == nil {
		if status == 1 {
			response.BizErr(w, "已完成实名认证")
			return
		}
		if status == 0 {
			response.BizErr(w, "审核中，请稍候")
			return
		}
	}
	var dup int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_realname WHERE user_id<>? AND status<>2 AND (id_number=? OR student_no=?)`, uid, body.IDNumber, body.StudentNo).Scan(&dup)
	if dup > 0 {
		response.BizErr(w, "该证件或学号已被其他账号绑定")
		return
	}
	now := time.Now().In(time.Local)
	if err == sql.ErrNoRows {
		res, e := a.DB.Exec(`INSERT INTO ev_realname (user_id,id_type,real_name,id_number,id_front_img,id_back_img,student_no,school_id,campus_id,student_card_img,status,create_time,update_time) VALUES (?,?,?,?,?,?,?,?,?,?,0,?,?)`,
			uid, body.IDType, body.RealName, body.IDNumber, body.IDFrontImg, body.IDBackImg, body.StudentNo, body.SchoolID, body.CampusID, body.StudentCardImg, now, now)
		if e != nil {
			response.BizErr(w, "提交失败")
			return
		}
		id, _ := res.LastInsertId()
		response.OK(w, "", map[string]any{"id": id, "status": 0})
		return
	}
	_, _ = a.DB.Exec(`UPDATE ev_realname SET id_type=?,real_name=?,id_number=?,id_front_img=?,id_back_img=?,student_no=?,school_id=?,campus_id=?,student_card_img=?,status=0,reject_reason='',create_time=?,update_time=? WHERE user_id=?`,
		body.IDType, body.RealName, body.IDNumber, body.IDFrontImg, body.IDBackImg, body.StudentNo, body.SchoolID, body.CampusID, body.StudentCardImg, now, now, uid)
	var id int64
	_ = a.DB.QueryRow(`SELECT id FROM ev_realname WHERE user_id=?`, uid).Scan(&id)
	response.OK(w, "", map[string]any{"id": id, "status": 0})
}

func (a *API) LicenseMe(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	biz.ProcessPendingAutoReviews(a.DB, uid)
	var id, status int
	var licNo, class, img, reject string
	var vf, vu sql.NullTime
	var ct, reviewed sql.NullTime
	err := a.DB.QueryRow(`SELECT id,license_no,license_class,valid_from,valid_until,image_path,status,reject_reason,create_time,reviewed_at FROM ev_driver_license WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).
		Scan(&id, &licNo, &class, &vf, &vu, &img, &status, &reject, &ct, &reviewed)
	if err == sql.ErrNoRows {
		response.OK(w, "", nil)
		return
	}
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	apiSt := biz.LicenseAPIStatus(a.DB, uid)
	response.OK(w, "", map[string]any{
		"id": id, "licenseNo": licNo, "licenseClass": class,
		"validFrom": formatDate(vf), "validUntil": formatDate(vu),
		"imagePath": img, "status": apiSt, "statusLabel": labels.LicenseStatus(status),
		"rejectReason": reject, "createTime": timefmt.Format(ct.Time), "reviewedAt": timefmt.Format(reviewed.Time),
	})
}

func formatDate(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format("2006-01-02")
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
	if err != nil || vu.Before(time.Now().Truncate(24*time.Hour)) {
		response.BizErr(w, "有效期无效")
		return
	}
	var st int
	err = a.DB.QueryRow(`SELECT status FROM ev_driver_license WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).Scan(&st)
	if err == nil && st == 0 {
		response.BizErr(w, "审核中，请稍候")
		return
	}
	now := time.Now().In(time.Local)
	var vf interface{} = body.ValidFrom
	if body.ValidFrom == "" {
		vf = nil
	}
	if err == sql.ErrNoRows {
		res, e := a.DB.Exec(`INSERT INTO ev_driver_license (user_id,license_no,license_class,valid_from,valid_until,image_path,status,create_time,update_time) VALUES (?,?,?,?,?,?,0,?,?)`,
			uid, body.LicenseNo, class, vf, vu, body.ImagePath, now, now)
		if e != nil {
			response.BizErr(w, "提交失败")
			return
		}
		id, _ := res.LastInsertId()
		response.OK(w, "", map[string]any{"id": id, "status": 0})
		return
	}
	_, _ = a.DB.Exec(`INSERT INTO ev_driver_license (user_id,license_no,license_class,valid_from,valid_until,image_path,status,create_time,update_time) VALUES (?,?,?,?,?,?,0,?,?)`,
		uid, body.LicenseNo, class, vf, vu, body.ImagePath, now, now)
	var id int64
	_ = a.DB.QueryRow(`SELECT id FROM ev_driver_license WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).Scan(&id)
	response.OK(w, "", map[string]any{"id": id, "status": 0})
}