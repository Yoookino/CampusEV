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
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

type faultReportBody struct {
	CarID        int64    `json:"carId"`
	OrderID      int64    `json:"orderId"`
	FaultType    int      `json:"faultType"`
	Description  string   `json:"description"`
	Images       []string `json:"images"`
	LocationText string   `json:"locationText"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
}

func (a *API) FaultReport(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if hasRent, _ := biz.HasActiveMonthlyRent(a.DB, uid); hasRent {
		response.BizErr(w, "月租用户请使用维保预约")
		return
	}
	var body faultReportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	desc := strings.TrimSpace(body.Description)
	carDoc, carFound := a.one("ev_vehicle", bson.M{"car_id": body.CarID})
	if body.CarID <= 0 || !carFound {
		response.BizErr(w, "车辆不存在")
		return
	}
	if body.FaultType < 1 || body.FaultType > 6 {
		response.BizErr(w, "参数错误")
		return
	}
	if desc == "" || len([]rune(desc)) > 500 {
		response.BizErr(w, "请填写故障描述")
		return
	}
	source := "scan"
	if biz.HasActiveRideCard(a.DB, uid) {
		source = "card"
	}
	imgs := body.Images
	if imgs == nil {
		imgs = []string{}
	}
	reportNo := fmt.Sprintf("FR%d", time.Now().UnixNano())
	now := timefmt.Now()
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	doc := bson.M{
		"report_no": reportNo, "user_id": uid, "car_id": body.CarID, "source": source,
		"fault_type": body.FaultType, "description": desc, "images": imgs, "location_text": body.LocationText,
		"status": 0, "handler": "", "handle_remark": "", "create_time": now, "update_time": now,
		"car": bson.M{
			"car_id": store.Int64(carDoc, "car_id"), "car_name": store.Str(carDoc, "car_name"),
			"license_tag": store.Str(carDoc, "license_tag"),
		},
		"user": bson.M{
			"user_id": uid, "nick_name": store.Str(user, "nick_name"), "phonenumber": store.Str(user, "phonenumber"),
		},
		"timeline": []bson.M{{"status": 0, "handler": "", "remark": "", "time": now}},
	}
	if body.OrderID > 0 {
		doc["order_id"] = body.OrderID
	} else {
		doc["order_id"] = nil
	}
	if body.Latitude != nil {
		doc["latitude"] = *body.Latitude
	} else {
		doc["latitude"] = nil
	}
	if body.Longitude != nil {
		doc["longitude"] = *body.Longitude
	} else {
		doc["longitude"] = nil
	}
	id, err := a.DB.InsertAutoForUser("ev_fault_report", "id", uid, doc)
	if err != nil {
		response.BizErr(w, "申报失败")
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, body.CarID)
	response.OK(w, "申报成功", map[string]any{"id": id, "reportNo": reportNo, "vehicleOffline": true})
}

func (a *API) faultReportDTO(uid int64, isAdmin bool, id int64) (map[string]any, error) {
	doc, err := a.DB.FindOne("ev_fault_report", bson.M{"id": id})
	if err != nil {
		return nil, err
	}
	if !isAdmin && store.Int64(doc, "user_id") != uid {
		return nil, store.ErrNoDocuments
	}
	car := store.Sub(doc, "car")
	if car == nil {
		car, _ = a.one("ev_vehicle", bson.M{"car_id": store.Int64(doc, "car_id")})
	}
	imgs := store.Strings(doc, "images")
	if len(imgs) == 0 {
		if raw := store.Str(doc, "images"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &imgs)
		}
	}
	if imgs == nil {
		imgs = []string{}
	}
	faultType := int(store.Int64(doc, "fault_type"))
	status := int(store.Int64(doc, "status"))
	return map[string]any{
		"id": store.Int64(doc, "id"), "reportNo": store.Str(doc, "report_no"), "carId": store.Int64(doc, "car_id"),
		"carName": store.Str(car, "car_name"), "licenseTag": store.Str(car, "license_tag"),
		"orderId": anyID(doc, "order_id"), "source": store.Str(doc, "source"),
		"faultType": faultType, "faultTypeLabel": labels.FaultType(faultType),
		"description": store.Str(doc, "description"), "images": imgs, "locationText": store.Str(doc, "location_text"),
		"latitude": anyFloat(doc, "latitude"), "longitude": anyFloat(doc, "longitude"),
		"status": status, "statusLabel": labels.FaultStatus(status),
		"handler": store.Str(doc, "handler"), "handleRemark": store.Str(doc, "handle_remark"),
		"createTime": fmtDocTime(doc, "create_time"), "updateTime": fmtDocTime(doc, "update_time"),
	}, nil
}

func anyFloat(doc bson.M, key string) any {
	if !store.Has(doc, key) {
		return nil
	}
	return store.Float(doc, key)
}

func (a *API) FaultReportsList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	docs, err := a.DB.Find("ev_fault_report", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		m, err := a.faultReportDTO(uid, false, store.Int64(doc, "id"))
		if err != nil {
			continue
		}
		list = append(list, m)
	}
	response.OK(w, "", list)
}

func (a *API) FaultReportDetail(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	m, err := a.faultReportDTO(uid, false, id)
	if err != nil {
		response.BizErr(w, "记录不存在")
		return
	}
	response.OK(w, "", m)
}
