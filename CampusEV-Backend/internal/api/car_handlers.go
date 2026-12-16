package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/response"
	"campus-ev/internal/timefmt"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *API) CarList(w http.ResponseWriter, r *http.Request) {
	_ = biz.ReleaseExpiredLocks(a.DB)
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("pageNum"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if pageNum < 1 {
		pageNum = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	carName := r.URL.Query().Get("carName")
	where := "1=1"
	args := []any{}
	if carName != "" {
		where += " AND car_name LIKE ?"
		args = append(args, "%"+carName+"%")
	}
	if campus := r.URL.Query().Get("campusId"); campus != "" {
		where += " AND campus_id=?"
		args = append(args, campus)
	}
	uid, hasUser := a.userID(r)
	if !hasUser {
		where += " AND plate_nature=1"
	} else {
		where += " AND (plate_nature=1 OR (plate_nature=2 AND owner_user_id=?))"
		args = append(args, uid)
	}
	// 租约内校园车辆仅租用用户可见；管理后台走独立查询，不受此过滤影响。
	now := time.Now()
	if hasUser {
		where += " AND (rent_user_id IS NULL OR rent_expire_time IS NULL OR rent_expire_time<=? OR rent_user_id=?)"
		args = append(args, now, uid)
	} else {
		where += " AND (rent_user_id IS NULL OR rent_expire_time IS NULL OR rent_expire_time<=?)"
		args = append(args, now)
	}
	var total int64
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE `+where, args...).Scan(&total)
	listArgs := append(append([]any{}, args...), (pageNum-1)*pageSize, pageSize)
	rows, err := a.DB.Query(`SELECT car_id,car_name,car_models,license_tag,frame_number,total_power,total_torque,battery_capacity,battery_brand,consume_electricity,standard_total_mileage,drive_type,image_paths,the_brand_of_the_vehicle,unique_identification_of_the_vehicle,conductor,wheelbase,curb_weight,trunk_volume,create_time,remark,status,current_station_id,plate_city,plate_nature,monthly_rent_price,condition_label,campus_id,rent_user_id,rent_expire_time,owner_user_id FROM ev_vehicle WHERE `+where+` ORDER BY car_id LIMIT ?,?`, listArgs...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, power, torque, stdMil, conductor, wheelbase, weight, trunk, status, plateNature int
		var curSt, rentUID, ownerUID sql.NullInt64
		var rentExp sql.NullTime
		var campusID int64
		var name, models, lic, frame, batBrand, drive, brand, vuid, remark, plateCity, cond string
		var batCap, consume, rentPrice float64
		var imgJSON []byte
		var ct sql.NullTime
		scanUID := int64(0)
		if hasUser {
			scanUID = uid
		}
		if err := rows.Scan(&id, &name, &models, &lic, &frame, &power, &torque, &batCap, &batBrand, &consume, &stdMil, &drive, &imgJSON, &brand, &vuid, &conductor, &wheelbase, &weight, &trunk, &ct, &remark, &status, &curSt, &plateCity, &plateNature, &rentPrice, &cond, &campusID, &rentUID, &rentExp, &ownerUID); err != nil {
			continue
		}
		var imgs []string
		if len(imgJSON) > 0 {
			_ = json.Unmarshal(imgJSON, &imgs)
		}
		if len(imgs) == 0 {
			imgs = []string{media.BrandImage(brand)}
		}
		var cur any = nil
		if curSt.Valid {
			cur = curSt.Int64
		}
		row := map[string]any{
			"carId": id, "carName": name, "carModels": models, "licenseTag": lic,
			"frameNumber": frame, "totalPower": power, "totalTorque": torque,
			"batteryCapacity": batCap, "batteryBrand": batBrand, "consumeElectricity": consume,
			"standardTotalMileage": stdMil, "driveType": drive, "imagePaths": imgs,
			"theBrandOfTheVehicle": brand, "uniqueIdentificationOfTheVehicle": vuid,
			"conductor": conductor, "wheelbase": wheelbase, "curbWeight": weight, "trunkVolume": trunk,
			"createTime": timefmt.Format(ct.Time), "remark": remark, "status": status, "currentStationId": cur,
		}
		for k, v := range a.vehicleV2Map(id, scanUID, plateCity, plateNature, rentPrice, cond, campusID, rentUID, rentExp) {
			row[k] = v
		}
		for k, v := range a.vehicleHealthMap(int64(id)) {
			row[k] = v
		}
		list = append(list, row)
	}
	response.Page(w, total, list)
}

func (a *API) PressureList(w http.ResponseWriter, r *http.Request) {
	carID := r.URL.Query().Get("carId")
	if carID == "" {
		response.BizErr(w, "carId 不能为空")
		return
	}
	rows, err := a.DB.Query(`SELECT id,car_id,tire_position,pressure,temperature,warning_level,create_time FROM ev_tire_pressure WHERE car_id=? ORDER BY id DESC`, carID)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, car, wl int
		var pos string
		var p, t float64
		var ct sql.NullTime
		_ = rows.Scan(&id, &car, &pos, &p, &t, &wl, &ct)
		list = append(list, map[string]any{
			"id": id, "carId": car, "tirePosition": pos, "pressure": p,
			"temperature": t, "warningLevel": wl, "createTime": timefmt.Format(ct.Time),
		})
	}
	response.OK(w, "", list)
}

func parseCarIDBody(r *http.Request) int64 {
	var b struct {
		CarID int64 `json:"carId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&b)
	return b.CarID
}

func likeFilter(s string) string {
	return strings.TrimSpace(s)
}
