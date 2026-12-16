package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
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
	if body.CarID <= 0 {
		response.BizErr(w, "车辆不存在")
		return
	}
	var carExists int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE car_id=?`, body.CarID).Scan(&carExists)
	if carExists == 0 {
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
	imgJSON, _ := json.Marshal(imgs)
	reportNo := fmt.Sprintf("FR%d", time.Now().UnixNano())
	now := timefmt.Now()
	var orderID sql.NullInt64
	if body.OrderID > 0 {
		orderID = sql.NullInt64{Int64: body.OrderID, Valid: true}
	}
	var lat, lon sql.NullFloat64
	if body.Latitude != nil {
		lat = sql.NullFloat64{Float64: *body.Latitude, Valid: true}
	}
	if body.Longitude != nil {
		lon = sql.NullFloat64{Float64: *body.Longitude, Valid: true}
	}
	res, err := a.DB.Exec(`INSERT INTO ev_fault_report (report_no,user_id,car_id,order_id,source,fault_type,description,images,location_text,latitude,longitude,status,create_time,update_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,0,?,?)`,
		reportNo, uid, body.CarID, orderID, source, body.FaultType, desc, string(imgJSON), body.LocationText, lat, lon, now, now)
	if err != nil {
		response.BizErr(w, "申报失败")
		return
	}
	id, _ := res.LastInsertId()
	biz.SyncVehicleOpsStatus(a.DB, body.CarID)
	response.OK(w, "申报成功", map[string]any{"id": id, "reportNo": reportNo, "vehicleOffline": true})
}

func (a *API) faultReportDTO(uid int64, isAdmin bool) func(id int64) (map[string]any, error) {
	return func(id int64) (map[string]any, error) {
		q := `SELECT f.id,f.report_no,f.car_id,v.car_name,v.license_tag,f.order_id,f.source,f.fault_type,f.description,f.images,f.location_text,f.latitude,f.longitude,f.status,f.handler,f.handle_remark,f.create_time,f.update_time,f.user_id
			FROM ev_fault_report f JOIN ev_vehicle v ON f.car_id=v.car_id WHERE f.id=?`
		var rid int64
		var reportNo, cname, lic, source, desc, loc, handler, remark, imgRaw string
		var carID int64
		var orderID sql.NullInt64
		var faultType, status int
		var lat, lon sql.NullFloat64
		var ct, ut time.Time
		var ownerUID int64
		err := a.DB.QueryRow(q, id).Scan(&rid, &reportNo, &carID, &cname, &lic, &orderID, &source, &faultType, &desc, &imgRaw, &loc, &lat, &lon, &status, &handler, &remark, &ct, &ut, &ownerUID)
		if err != nil {
			return nil, err
		}
		if !isAdmin && ownerUID != uid {
			return nil, sql.ErrNoRows
		}
		var imgs []string
		_ = json.Unmarshal([]byte(imgRaw), &imgs)
		if imgs == nil {
			imgs = []string{}
		}
		var oid any = nil
		if orderID.Valid {
			oid = orderID.Int64
		}
		var latV, lonV any = nil, nil
		if lat.Valid {
			latV = lat.Float64
		}
		if lon.Valid {
			lonV = lon.Float64
		}
		return map[string]any{
			"id": rid, "reportNo": reportNo, "carId": carID, "carName": cname, "licenseTag": lic,
			"orderId": oid, "source": source, "faultType": faultType, "faultTypeLabel": labels.FaultType(faultType),
			"description": desc, "images": imgs, "locationText": loc, "latitude": latV, "longitude": lonV,
			"status": status, "statusLabel": labels.FaultStatus(status),
			"handler": handler, "handleRemark": remark,
			"createTime": timefmt.Format(ct), "updateTime": timefmt.Format(ut),
		}, nil
	}
}

func (a *API) FaultReportsList(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT id FROM ev_fault_report WHERE user_id=? ORDER BY id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	build := a.faultReportDTO(uid, false)
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		m, err := build(id)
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
	m, err := a.faultReportDTO(uid, false)(id)
	if err != nil {
		response.BizErr(w, "记录不存在")
		return
	}
	response.OK(w, "", m)
}