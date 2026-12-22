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

func (a *API) PassProducts(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	docs, err := a.DB.Find("ev_pass_product", bson.M{"active": 1}, bson.D{{Key: "sort", Value: 1}, {Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "name": store.Str(doc, "name"), "count": store.Int64(doc, "count"),
			"validDays": store.Int64(doc, "valid_days"), "price": biz.Yuan(doc, "price"), "description": store.Str(doc, "description"),
		})
	}
	response.OK(w, "", list)
}

func (a *API) PassBuy(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		ProductID int64 `json:"productId"`
		Quantity  int   `json:"quantity"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Quantity < 1 {
		body.Quantity = 1
	}
	data, err := biz.BuyPass(a.DB, uid, body.ProductID, body.Quantity)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "", data)
}

func (a *API) PassMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now().In(time.Local)
	biz.ExpireLazyUserPasses(a.DB, uid, now)
	docs, err := a.DB.Find("ev_user_pass", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		kind := int(store.Int64(doc, "kind"))
		status := int(store.Int64(doc, "status"))
		list = append(list, map[string]any{
			"passId": store.Int64(doc, "id"), "name": store.Str(doc, "name"), "kind": kind, "kindLabel": labels.PassKind(kind),
			"vehicleId": anyID(doc, "vehicle_id"), "totalCount": store.Int64(doc, "total_count"), "remainingCount": store.Int64(doc, "remaining_count"),
			"startTime": fmtDocTime(doc, "start_time"), "expireTime": fmtDocTime(doc, "expire_time"),
			"status": status, "statusLabel": labels.PassStatus(status),
		})
	}
	response.OK(w, "", list)
}

func (a *API) RentMonthly(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		VehicleID int64 `json:"vehicleId"`
		Months    int   `json:"months"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Months < 1 {
		body.Months = 1
	}
	car, found := a.one("ev_vehicle", bson.M{"car_id": body.VehicleID})
	if !found {
		response.BizErr(w, "车辆不存在")
		return
	}
	_, userCampus, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if store.Int64(car, "campus_id") != userCampus {
		response.BizErr(w, "只能月租当前校区的车辆")
		return
	}
	data, err := biz.RentMonthly(a.DB, biz.RentInput{UID: uid, VehicleID: body.VehicleID, Months: body.Months})
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "", data)
}
