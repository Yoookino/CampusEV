package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func (a *API) MaintStationList(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT id,service_station_name,city,address,phone FROM ev_maintenance_station ORDER BY id`)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int
		var name, city, addr, phone string
		_ = rows.Scan(&id, &name, &city, &addr, &phone)
		list = append(list, map[string]any{
			"id": id, "serviceStationName": name, "city": city, "address": addr, "phone": phone, "remark": "",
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
	res, err := a.DB.Exec(`INSERT INTO ev_maintenance_appointment (appoint_no,user_id,car_id,station_id,station_name,customer_name,customer_phone,maintenance_time,status,total_price,plan_id,create_time) VALUES (?,?,?,?,?,?,?,?,0,?,?,?)`,
		no, uid, body.CarID, body.MaintenanceServiceStationID, body.MaintenanceServiceStationName,
		body.CustomerName, body.CustomerPhone, mt, price, planID, now)
	if err != nil {
		response.BizErr(w, "预约失败")
		return
	}
	id, _ := res.LastInsertId()
	biz.SyncVehicleOpsStatus(a.DB, body.CarID)
	response.OK(w, "", map[string]any{"id": id, "paymentAmount": price, "paymentId": id, "status": 0, "statusLabel": biz.MaintStatusLabel(0)})
}

func (a *API) MaintAppointmentList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT id,appoint_no,car_id,station_id,station_name,customer_name,customer_phone,maintenance_time,status,total_price,create_time FROM ev_maintenance_appointment WHERE user_id=? ORDER BY id DESC`, uid)

	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, carID, stID, status int
		var no, stName, cname, cphone string
		var price float64
		var mt, ct sql.NullTime
		_ = rows.Scan(&id, &no, &carID, &stID, &stName, &cname, &cphone, &mt, &status, &price, &ct)
		list = append(list, map[string]any{
			"id": id, "appointNo": no, "carId": carID, "stationId": stID, "stationName": stName,
			"customerName": cname, "customerPhone": cphone, "maintenanceTime": timefmt.Format(mt.Time),
			"status": status, "statusLabel": biz.MaintStatusLabel(status), "totalPrice": price, "createTime": timefmt.Format(ct.Time),
		})
	}
	response.OK(w, "", list)
}
