package api

import (
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"encoding/json"
	"net/http"
	"strconv"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) SchoolList(w http.ResponseWriter, r *http.Request) {
	docs, err := a.DB.Find("ev_school", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{"id": store.Int64(doc, "id"), "name": store.Str(doc, "name"), "code": store.Str(doc, "code")})
	}
	response.OK(w, "", list)
}

func (a *API) CampusList(w http.ResponseWriter, r *http.Request) {
	sid, _ := strconv.ParseInt(r.URL.Query().Get("schoolId"), 10, 64)
	filter := bson.M{}
	if sid > 0 {
		filter["school_id"] = sid
	}
	docs, err := a.DB.Find("ev_campus", filter, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "schoolId": store.Int64(doc, "school_id"), "name": store.Str(doc, "name"),
			"address": store.Str(doc, "address"), "longitude": store.Float(doc, "longitude"), "latitude": store.Float(doc, "latitude"),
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
	campus, found := a.one("ev_campus", bson.M{"id": body.CampusID})
	if !found {
		response.BizErr(w, "校区不存在")
		return
	}
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	if store.Int64(campus, "school_id") != store.Int64(user, "school_id") {
		response.BizErr(w, "只能切换本校校区")
		return
	}
	if a.count("ev_ride_order", bson.M{"user_id": uid, "status": 1}) > 0 {
		response.BizErr(w, "骑行中不能切换校区")
		return
	}
	if a.count("ev_charging_order", bson.M{"user_id": uid, "order_type": 1}) > 0 {
		response.BizErr(w, "充电中不能切换校区")
		return
	}
	_, _ = a.DB.Set("sys_user", bson.M{"user_id": uid}, bson.M{
		"campus_id": body.CampusID,
		"campus":    bson.M{"id": body.CampusID, "name": store.Str(campus, "name")},
	})
	response.OK(w, "", map[string]any{"campusId": body.CampusID, "campusName": store.Str(campus, "name")})
}
