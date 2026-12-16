package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) MaintStationList(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	docs, err := a.DB.Find("ev_maintenance_station", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "serviceStationName": store.Str(doc, "service_station_name"),
			"city": store.Str(doc, "city"), "address": store.Str(doc, "address"), "phone": store.Str(doc, "phone"), "remark": "",
		})
	}
	response.OK(w, "", list)
}

type maintAppointBody struct {
	Type                          int    `json:"type"`
	MaintenanceServiceStationID   int64  `json:"maintenanceServiceStationId"`
	MaintenanceServiceStationName string `json:"maintenanceServiceStationName"`
	MaintenanceTime               string `json:"maintenanceTime"`
	DeliveryTime                  string `json:"deliveryTime"`
	AppointTime                   string `json:"appointTime"`
	PlanID                        int64  `json:"planId"`
	CarID                         int64  `json:"carId"`
	CustomerName                  string `json:"customerName"`
	CustomerPhone                 string `json:"customerPhone"`
}

func (a *API) MaintAppointment(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if okRent, _ := biz.HasActiveMonthlyRent(a.DB, uid); !okRent {
		response.BizErr(w, "仅月租用户可预约维保")
		return
	}
	var body maintAppointBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	now := timefmt.Now()
	no := fmt.Sprintf("MA%d", time.Now().UnixNano())
	mt, _ := timefmt.ParseLocal(body.MaintenanceTime)
	planID, price, _ := biz.ResolveMaintPlan(a.DB, body.MaintenanceServiceStationID, body.PlanID, body.Type)
	id, err := a.DB.InsertAuto("ev_maintenance_appointment", "id", bson.M{
		"appoint_no": no, "user_id": uid, "car_id": body.CarID, "station_id": body.MaintenanceServiceStationID,
		"station_name": body.MaintenanceServiceStationName, "customer_name": body.CustomerName, "customer_phone": body.CustomerPhone,
		"maintenance_time": mt, "status": 0, "total_price": price, "plan_id": planID, "create_time": now,
	})
	if err != nil {
		response.BizErr(w, "预约失败")
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, body.CarID)
	response.OK(w, "", map[string]any{"id": id, "paymentAmount": price, "paymentId": id, "status": 0, "statusLabel": biz.MaintStatusLabel(0)})
}

func (a *API) MaintAppointmentList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	docs, err := a.DB.Find("ev_maintenance_appointment", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	list := []map[string]any{}
	for _, doc := range docs {
		status := int(store.Int64(doc, "status"))
		list = append(list, map[string]any{
			"id": store.Int64(doc, "id"), "appointNo": store.Str(doc, "appoint_no"), "carId": store.Int64(doc, "car_id"),
			"stationId": store.Int64(doc, "station_id"), "stationName": store.Str(doc, "station_name"),
			"customerName": store.Str(doc, "customer_name"), "customerPhone": store.Str(doc, "customer_phone"),
			"maintenanceTime": fmtDocTime(doc, "maintenance_time"), "status": status, "statusLabel": biz.MaintStatusLabel(status),
			"totalPrice": store.Float(doc, "total_price"), "createTime": fmtDocTime(doc, "create_time"),
		})
	}
	response.OK(w, "", list)
}
