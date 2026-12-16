package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func bizRideBrakeRated(db *sql.DB, rideID int64) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_brake_rating WHERE ride_id=?`, rideID).Scan(&n)
	return n > 0
}

func (a *API) DispatchOverview(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			campusID = v
		}
	}
	weather := biz.CurrentWeather(a.DB, "福州")
	stations := biz.DispatchStations(a.DB, campusID, weather)
	list := []map[string]any{}
	for _, s := range stations {
		list = append(list, map[string]any{
			"stationId": s.StationID, "name": s.Name, "address": s.Address, "covered": s.Covered,
			"idleCount": s.IdleCount, "swapReady": s.SwapReady, "reason": s.Reason, "recommended": s.Recommended,
		})
	}
	lim, _ := biz.EffectiveSpeedLimit(a.DB, uid, campusID)
	response.OK(w, "", map[string]any{
		"city": weather.City, "weather": weather.Weather, "temperature": weather.Temperature,
		"wind": weather.Wind, "humidity": weather.Humidity, "rainy": weather.Rainy, "severe": weather.Severe,
		"weatherAdvice": weather.Advice, "speedLimit": lim.SpeedLimit, "weatherLimit": lim.WeatherLimit,
		"stations": list,
	})
}

func (a *API) SwapCabinets(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			campusID = v
		}
	}
	rows, err := a.DB.Query(`SELECT c.id,c.cabinet_no,c.name,c.campus_id,c.station_id,c.address,c.longitude,c.latitude,c.status,
		(SELECT COUNT(*) FROM ev_battery b WHERE b.cabinet_id=c.id AND b.status IN (1,3) AND b.vehicle_id IS NULL AND b.soc>=80 AND b.health>=70) AS ready
		FROM ev_swap_cabinet c WHERE c.campus_id=? ORDER BY c.id`, campusID)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, campus, status, ready int
		var no, name, addr string
		var station sql.NullInt64
		var lon, lat float64
		_ = rows.Scan(&id, &no, &name, &campus, &station, &addr, &lon, &lat, &status, &ready)
		var st any
		if station.Valid {
			st = station.Int64
		}
		list = append(list, map[string]any{
			"id": id, "cabinetNo": no, "name": name, "campusId": campus, "stationId": st,
			"address": addr, "longitude": lon, "latitude": lat, "status": status, "readyCount": ready,
			"statusLabel": map[bool]string{true: "运行中", false: "停用"}[status == 1],
		})
	}
	response.OK(w, "", list)
}

func (a *API) SwapVehicles(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	nowRows := []map[string]any{}
	rows, err := a.DB.Query(`SELECT car_id,car_name,license_tag,plate_nature,battery_soc,status FROM ev_vehicle
		WHERE (plate_nature=2 AND owner_user_id=?)
		   OR (rent_user_id=? AND rent_expire_time IS NOT NULL AND rent_expire_time>NOW())
		   OR car_id IN (SELECT car_id FROM ev_ride_order WHERE user_id=? AND status=1)
		ORDER BY car_id`, uid, uid, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, nature, soc, status int
		var name, lic string
		_ = rows.Scan(&id, &name, &lic, &nature, &soc, &status)
		_, liveSOC, _ := biz.EnsureVehicleBattery(a.DB, int64(id))
		if liveSOC > 0 {
			soc = liveSOC
		}
		fee := biz.SwapFee
		pay := "BALANCE"
		if biz.UserEffectiveMonthlyRent(a.DB, uid, int64(id), time.Now()) {
			fee = 0
			pay = "RENT"
		}
		nowRows = append(nowRows, map[string]any{
			"carId": id, "carName": name, "licenseTag": lic, "plateNature": nature,
			"plateNatureLabel": labels.PlateNature(nature), "batterySoc": soc, "status": status,
			"suggestSwap": soc < 40, "amount": fee, "paymentMethod": pay,
		})
	}
	response.OK(w, "", nowRows)
}

func (a *API) SwapExecute(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		CarID     int64 `json:"carId"`
		CabinetID int64 `json:"cabinetId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.CarID <= 0 || body.CabinetID <= 0 {
		response.BizErr(w, "参数错误")
		return
	}
	data, err := biz.PerformSwap(a.DB, uid, body.CarID, body.CabinetID)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "换电成功", data)
}

func (a *API) SwapRecords(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	rows, err := a.DB.Query(`SELECT s.swap_id,s.swap_no,s.vehicle_id,v.car_name,v.license_tag,s.cabinet_id,c.name,s.old_battery_id,s.new_battery_id,s.amount,s.payment_method,s.swap_time
		FROM ev_battery_swap s
		JOIN ev_vehicle v ON s.vehicle_id=v.car_id
		LEFT JOIN ev_swap_cabinet c ON s.cabinet_id=c.id
		WHERE s.user_id=? ORDER BY s.swap_id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, carID, oldID, newID int
		var cabID sql.NullInt64
		var no, cname, lic, cabName, pay string
		var amount float64
		var st sql.NullTime
		_ = rows.Scan(&id, &no, &carID, &cname, &lic, &cabID, &cabName, &oldID, &newID, &amount, &pay, &st)
		var cab any
		if cabID.Valid {
			cab = cabID.Int64
		}
		list = append(list, map[string]any{
			"swapId": id, "swapNo": no, "carId": carID, "carName": cname, "licenseTag": lic,
			"cabinetId": cab, "cabinetName": cabName, "oldBatteryId": oldID, "newBatteryId": newID,
			"amount": amount, "paymentMethod": pay, "paymentMethodLabel": labels.PaymentMethodLabel(pay),
			"swapTime": timefmt.Format(st.Time),
		})
	}
	response.OK(w, "", list)
}

func (a *API) VehicleHealth(w http.ResponseWriter, r *http.Request) {
	carID, _ := strconv.ParseInt(r.URL.Query().Get("carId"), 10, 64)
	if carID <= 0 {
		response.BizErr(w, "carId 不能为空")
		return
	}
	d, err := biz.RecalcVehicleHealth(a.DB, carID)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", biz.HealthMap(d))
}

func (a *API) BrakeRating(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		RideID  int64  `json:"rideId"`
		Score   int    `json:"score"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if body.Score < 1 || body.Score > 5 {
		response.BizErr(w, "请给出 1 到 5 分的刹车评分")
		return
	}
	var carID int64
	var status int
	err := a.DB.QueryRow(`SELECT car_id, status FROM ev_ride_order WHERE ride_id=? AND user_id=?`, body.RideID, uid).Scan(&carID, &status)
	if err != nil || (status != 2 && status != 3) {
		response.BizErr(w, "仅已还车订单可评价刹车")
		return
	}
	if bizRideBrakeRated(a.DB, body.RideID) {
		response.BizErr(w, "该订单已评价")
		return
	}
	comment := strings.TrimSpace(body.Comment)
	_, err = a.DB.Exec(`INSERT INTO ev_brake_rating (user_id,car_id,ride_id,score,comment,create_time) VALUES (?,?,?,?,?,?)`,
		uid, carID, body.RideID, body.Score, comment, timefmt.Now())
	if err != nil {
		response.BizErr(w, "评价失败")
		return
	}
	biz.SyncVehicleOpsStatus(a.DB, carID)
	d, _ := biz.RecalcVehicleHealth(a.DB, carID)
	response.OK(w, "评价成功", map[string]any{"carId": carID, "brakeScore": d.BrakeScore, "healthScore": d.Score, "healthLabel": d.Label})
}

func (a *API) MaintPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	stationID := r.URL.Query().Get("stationId")
	q := `SELECT id,station_id,plan_name,maintenance_type,price,duration FROM ev_maintenance_plan`
	args := []any{}
	if stationID != "" {
		q += ` WHERE station_id=?`
		args = append(args, stationID)
	}
	q += ` ORDER BY station_id,id`
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, sid, mt, dur int
		var name string
		var price float64
		_ = rows.Scan(&id, &sid, &name, &mt, &price, &dur)
		typeLabel := "常规保养"
		if mt == 1 {
			typeLabel = "车辆维修"
		}
		list = append(list, map[string]any{
			"id": id, "stationId": sid, "planName": name, "maintenanceType": mt,
			"maintenanceTypeLabel": typeLabel, "price": price, "duration": dur,
		})
	}
	response.OK(w, "", list)
}

func (a *API) MaintStart(w http.ResponseWriter, r *http.Request) {
	a.maintAdvance(w, r, 1)
}
func (a *API) MaintFinish(w http.ResponseWriter, r *http.Request) {
	a.maintAdvance(w, r, 2)
}
func (a *API) MaintCancel(w http.ResponseWriter, r *http.Request) {
	a.maintAdvance(w, r, 4)
}

func (a *API) maintAdvance(w http.ResponseWriter, r *http.Request, to int) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	if err := biz.AdvanceMaint(a.DB, uid, id, to, false); err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "", map[string]any{"id": id, "status": to, "statusLabel": biz.MaintStatusLabel(to)})
}

func (a *API) MaintPay(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		response.BizErr(w, "参数错误")
		return
	}
	data, err := biz.PayMaint(a.DB, uid, id)
	if err != nil {
		response.BizErr(w, err.Error())
		return
	}
	response.OK(w, "支付成功", data)
}
