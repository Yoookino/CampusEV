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
	mt, err := biz.ParseMaintTime(body.MaintenanceTime)
	if err != nil {
		response.BizErr(w, "预约时间无效")
		return
	}
	planID, price, planName := biz.ResolveMaintPlan(a.DB, body.MaintenanceServiceStationID, body.PlanID, body.Type)
	user, _ := a.one("sys_user", bson.M{"user_id": uid})
	carDoc, _ := a.one("ev_vehicle", bson.M{"car_id": body.CarID})
	stDoc, _ := a.one("ev_maintenance_station", bson.M{"id": body.MaintenanceServiceStationID})
	stationID := body.MaintenanceServiceStationID
	stationName := store.Str(stDoc, "service_station_name")
	if stationName == "" {
		stationName = body.MaintenanceServiceStationName
	}
	flatStationName := body.MaintenanceServiceStationName
	if flatStationName == "" {
		flatStationName = stationName
	}
	var planSnap any
	docPlanID := planID
	totalPrice := price
	if planID > 0 {
		var planDoc bson.M
		for _, p := range store.SubList(stDoc, "plans") {
			if store.Int64(p, "id") == planID {
				planDoc = p
				break
			}
		}
		if planDoc == nil {
			// 方案可能属于其他服务站；找到后以该方案所属服务站作为预约站点，保证引用校验通过。
			owners, _ := a.DB.Find("ev_maintenance_station", bson.M{"plans.id": planID}, nil, 0, 0)
			for _, st := range owners {
				for _, p := range store.SubList(st, "plans") {
					if store.Int64(p, "id") == planID {
						planDoc = p
						stDoc = st
						if ownerID := store.Int64(st, "id"); ownerID > 0 {
							stationID = ownerID
						}
						stationName = store.Str(st, "service_station_name")
						if stationName == "" {
							stationName = body.MaintenanceServiceStationName
						}
						break
					}
				}
				if planDoc != nil {
					break
				}
			}
		}
		planNameSnap := planName
		maintType := body.Type
		planPrice := price
		var duration int64
		if planDoc != nil {
			if n := store.Str(planDoc, "plan_name"); n != "" {
				planNameSnap = n
			}
			if store.Has(planDoc, "maintenance_type") {
				maintType = int(store.Int64(planDoc, "maintenance_type"))
			}
			planPrice = biz.Yuan(planDoc, "price")
			duration = store.Int64(planDoc, "duration")
			totalPrice = planPrice
		} else {
			// 未找到方案文档时无法通过 CheckRefs 的方案引用校验，仅保留快照信息。
			docPlanID = 0
		}
		if flatStationName == "" {
			flatStationName = stationName
		}
		planSnap = bson.M{
			"id": planID, "plan_name": planNameSnap, "maintenance_type": maintType,
			"price": biz.YuanToFen(planPrice), "duration": duration,
		}
	}
	id, err := a.DB.InsertAutoForUser("ev_maintenance_appointment", "id", uid, bson.M{
		"appoint_no": no, "user_id": uid, "car_id": body.CarID, "station_id": stationID,
		"station_name": flatStationName, "customer_name": body.CustomerName, "customer_phone": body.CustomerPhone,
		"maintenance_time": mt, "status": 0, "total_price": biz.YuanToFen(totalPrice), "plan_id": docPlanID, "create_time": now,
		"user": bson.M{
			"user_id": uid, "nick_name": store.Str(user, "nick_name"), "phonenumber": store.Str(user, "phonenumber"),
		},
		"car": bson.M{
			"car_id": store.Int64(carDoc, "car_id"), "car_name": store.Str(carDoc, "car_name"),
			"license_tag": store.Str(carDoc, "license_tag"),
		},
		"station": bson.M{
			"id": stationID, "service_station_name": stationName,
		},
		"plan": planSnap,
	})
	if err != nil {
		response.BizErr(w, "预约失败")
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, body.CarID)
	response.OK(w, "", map[string]any{"id": id, "paymentAmount": totalPrice, "paymentId": id, "status": 0, "statusLabel": biz.MaintStatusLabel(0)})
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
			"totalPrice": biz.Yuan(doc, "total_price"), "createTime": fmtDocTime(doc, "create_time"),
		})
	}
	response.OK(w, "", list)
}
