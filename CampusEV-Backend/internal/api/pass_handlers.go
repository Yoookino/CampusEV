package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"fmt"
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
			"validDays": store.Int64(doc, "valid_days"), "price": store.Float(doc, "price"), "description": store.Str(doc, "description"),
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
	prod, found := a.one("ev_pass_product", bson.M{"id": body.ProductID, "active": 1})
	if !found {
		response.BizErr(w, "产品不存在")
		return
	}
	name := store.Str(prod, "name")
	cnt := int(store.Int64(prod, "count"))
	days := int(store.Int64(prod, "valid_days"))
	price := store.Float(prod, "price")
	total := biz.Round2(price * float64(body.Quantity))
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < total {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	now := time.Now().In(time.Local)
	expire := now.AddDate(0, 0, days)
	totalCnt := cnt * body.Quantity
	if err := biz.WalletDeduct(a.DB, uid, total, "PASS", body.ProductID, "购买卡券"); err != nil {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	pid, err := a.DB.InsertAutoForUser("ev_user_pass", "id", uid, bson.M{
		"user_id": uid, "product_id": body.ProductID, "name": name, "kind": 1,
		"total_count": totalCnt, "remaining_count": totalCnt, "start_time": now, "expire_time": expire, "status": 1, "create_time": now,
		"usages": []bson.M{},
	})
	if err != nil {
		response.BizErr(w, "购买失败")
		return
	}
	bal, _ = biz.WalletBalance(a.DB, uid)
	response.OK(w, "", map[string]any{"passId": pid, "name": name, "remainingCount": totalCnt, "expireTime": timefmt.Format(expire), "balance": bal})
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
	nature := int(store.Int64(car, "plate_nature"))
	if nature != 1 {
		response.BizErr(w, "私人车辆不可月租")
		return
	}
	_, userCampus, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if store.Int64(car, "campus_id") != userCampus {
		response.BizErr(w, "只能月租当前校区的车辆")
		return
	}
	now := time.Now().In(time.Local)
	rentExp, hasExp := store.TimeVal(car, "rent_expire_time")
	renewing := store.Has(car, "rent_user_id") && store.Int64(car, "rent_user_id") == uid && hasExp && rentExp.After(now)
	if !renewing && store.Int64(car, "status") != 1 {
		response.BizErr(w, "车辆当前不可月租")
		return
	}
	if biz.HasActiveLock(a.DB, body.VehicleID) {
		response.BizErr(w, "车辆待支付锁定中，暂不可用")
		return
	}
	if biz.IsVehicleRentedByOther(a.DB, body.VehicleID, uid, now) {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	price := store.Float(car, "monthly_rent_price")
	totalPrice := biz.Round2(price * float64(body.Months))
	bal, _ := biz.WalletBalance(a.DB, uid)
	if bal < totalPrice {
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	expire := now.AddDate(0, body.Months, 0)
	if renewing {
		expire = rentExp.AddDate(0, body.Months, 0)
	}
	n, err := a.DB.Set("ev_vehicle", bson.M{
		"car_id": body.VehicleID, "plate_nature": 1,
		"$or": []bson.M{
			{"rent_user_id": nil},
			{"rent_expire_time": nil},
			{"rent_expire_time": bson.M{"$lte": now}},
			{"rent_user_id": uid},
		},
	}, bson.M{"rent_user_id": uid, "rent_expire_time": expire})
	if err != nil || n == 0 {
		response.BizErr(w, "车辆已被月租，暂时不可用")
		return
	}
	carName := store.Str(car, "car_name")
	if err := biz.WalletDeduct(a.DB, uid, totalPrice, "RENT", body.VehicleID, fmt.Sprintf("月租·%s", carName)); err != nil {
		restore := bson.M{"rent_user_id": nil, "rent_expire_time": nil}
		if store.Has(car, "rent_user_id") {
			restore["rent_user_id"] = store.Int64(car, "rent_user_id")
		}
		if hasExp {
			restore["rent_expire_time"] = rentExp
		}
		_, _ = a.DB.Set("ev_vehicle", bson.M{"car_id": body.VehicleID, "rent_user_id": uid}, restore)
		response.BizErr(w, "余额不足，请先充值")
		return
	}
	passName := fmt.Sprintf("月租·%s", carName)
	_, _ = a.DB.InsertAutoForUser("ev_user_pass", "id", uid, bson.M{
		"user_id": uid, "product_id": nil, "name": passName, "kind": 2, "vehicle_id": body.VehicleID,
		"total_count": 0, "remaining_count": 0, "start_time": now, "expire_time": expire, "status": 1, "create_time": now,
		"usages": []bson.M{},
	})
	bal, _ = biz.WalletBalance(a.DB, uid)
	response.OK(w, "", map[string]any{"price": totalPrice, "expireTime": timefmt.Format(expire), "balance": bal})
}
