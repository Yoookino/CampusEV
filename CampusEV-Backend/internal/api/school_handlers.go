package api

import (
	"campus-ev/internal/response"
	"encoding/json"
	"net/http"
	"strconv"
)

func (a *API) SchoolList(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(`SELECT id,name,code FROM ev_school ORDER BY id`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var name, code string
		_ = rows.Scan(&id, &name, &code)
		list = append(list, map[string]any{"id": id, "name": name, "code": code})
	}
	response.OK(w, "", list)
}

func (a *API) CampusList(w http.ResponseWriter, r *http.Request) {
	sid, _ := strconv.ParseInt(r.URL.Query().Get("schoolId"), 10, 64)
	q := `SELECT id,school_id,name,address,longitude,latitude FROM ev_campus WHERE 1=1`
	args := []any{}
	if sid > 0 {
		q += ` AND school_id=?`
		args = append(args, sid)
	}
	q += ` ORDER BY id`
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, schoolID int64
		var name, addr string
		var lon, lat float64
		_ = rows.Scan(&id, &schoolID, &name, &addr, &lon, &lat)
		list = append(list, map[string]any{
			"id": id, "schoolId": schoolID, "name": name, "address": addr,
			"longitude": lon, "latitude": lat,
		})
	}
	response.OK(w, "", list)
}

func (a *API) CampusSwitch(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		CampusID int64 `json:"campusId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.CampusID == 0 {
		response.BizErr(w, "参数错误")
		return
	}
	var schoolID, userSchool int64
	var name string
	err := a.DB.QueryRow(`SELECT school_id, name FROM ev_campus WHERE id=?`, body.CampusID).Scan(&schoolID, &name)
	if err != nil {
		response.BizErr(w, "校区不存在")
		return
	}
	_ = a.DB.QueryRow(`SELECT school_id FROM sys_user WHERE user_id=?`, uid).Scan(&userSchool)
	if schoolID != userSchool {
		response.BizErr(w, "只能切换本校校区")
		return
	}
	var riding int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_ride_order WHERE user_id=? AND status=1`, uid).Scan(&riding)
	if riding > 0 {
		response.BizErr(w, "骑行中不能切换校区")
		return
	}
	var charging int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE user_id=? AND order_type=1`, uid).Scan(&charging)
	if charging > 0 {
		response.BizErr(w, "充电中不能切换校区")
		return
	}
	_, _ = a.DB.Exec(`UPDATE sys_user SET campus_id=? WHERE user_id=?`, body.CampusID, uid)
	response.OK(w, "", map[string]any{"campusId": body.CampusID, "campusName": name})
}
