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

func (a *API) MineVehicles(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	now := time.Now()
	list := []map[string]any{}

	rows, err := a.DB.Query(`SELECT car_id,car_name,car_models,license_tag,frame_number,total_power,total_torque,battery_capacity,battery_brand,consume_electricity,standard_total_mileage,drive_type,image_paths,the_brand_of_the_vehicle,unique_identification_of_the_vehicle,conductor,wheelbase,curb_weight,trunk_volume,create_time,remark,status,current_station_id,plate_city,plate_nature,monthly_rent_price,condition_label,campus_id,rent_user_id,rent_expire_time,owner_user_id
		FROM ev_vehicle
		WHERE (plate_nature=2 AND owner_user_id=?)
		   OR (rent_user_id=? AND rent_expire_time IS NOT NULL AND rent_expire_time>?)
		ORDER BY plate_nature DESC, car_id`, uid, uid, now)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := a.scanMineCampusVehicle(rows, uid)
		if scanErr != nil {
			continue
		}
		list = append(list, item)
	}

	pvRows, err := a.DB.Query(`SELECT v.id,v.plate_city,v.plate_no,v.brand,v.model,v.color,v.vin,v.rfid_pass_id,p.pass_no,v.status,v.create_time
		FROM ev_private_vehicle v JOIN ev_rfid_pass p ON v.rfid_pass_id=p.id WHERE v.user_id=? ORDER BY v.id DESC`, uid)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer pvRows.Close()
	for pvRows.Next() {
		var id, rfidID, status int
		var city, pno, brand, model, color, vin, passNo string
		var ct sql.NullTime
		_ = pvRows.Scan(&id, &city, &pno, &brand, &model, &color, &vin, &rfidID, &passNo, &status, &ct)
		plate := city + "·" + pno
		list = append(list, map[string]any{
			"kind": "private", "source": "rfid", "bindLabel": "私人车辆",
			"carId": nil, "privateVehicleId": id,
			"carName": brand, "carModels": model, "licenseTag": plate,
			"plateCity": city, "plateNature": 2, "plateNatureLabel": "私人",
			"color": color, "vin": vin, "rfidPassId": rfidID, "rfidPassNo": passNo,
			"status": status, "createTime": timefmt.Format(ct.Time),
			"imagePaths": []string{media.BrandImage(brand)}, "rentedByMe": false,
		})
	}
	response.OK(w, "", list)
}

func (a *API) RideScan(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	_ = biz.ReleaseExpiredLocks(a.DB)
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		response.BizErr(w, "请扫描车辆二维码")
		return
	}
	carID, err := a.resolveScanCode(code)
	if err != nil || carID == 0 {
		response.BizErr(w, "未识别到车辆，请改用列表选车")
		return
	}
	_, campusID, _, _ := biz.EnsureUserCampus(a.DB, uid)
	item, msg := a.scanVehicleForRide(uid, campusID, carID)
	if msg != "" {
		response.BizErr(w, msg)
		return
	}
	response.OK(w, "", item)
}

func (a *API) resolveScanCode(code string) (int64, error) {
	raw := strings.TrimSpace(code)
	upper := strings.ToUpper(raw)
	for _, prefix := range []string{"CAMPUSEV:", "CAMPUS-EV:", "CEV:", "CAR:"} {
		if strings.HasPrefix(upper, prefix) {
			raw = strings.TrimSpace(raw[len(prefix):])
			break
		}
	}
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		var exists int
		if qerr := a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE car_id=?`, id).Scan(&exists); qerr == nil && exists > 0 {
			return id, nil
		}
	}
	var carID int64
	err := a.DB.QueryRow(`SELECT car_id FROM ev_vehicle WHERE license_tag=? OR unique_identification_of_the_vehicle=? OR frame_number=? LIMIT 1`,
		raw, raw, raw).Scan(&carID)
	if err != nil {
		compact := strings.ReplaceAll(strings.ReplaceAll(raw, "·", ""), " ", "")
		err = a.DB.QueryRow(`SELECT car_id FROM ev_vehicle WHERE REPLACE(REPLACE(license_tag,'·',''),' ','')=? LIMIT 1`, compact).Scan(&carID)
	}
	return carID, err
}

func (a *API) scanVehicleForRide(uid, campusID, carID int64) (map[string]any, string) {
	var status, nature int
	var vCampus int64
	var name, models, lic, pcity, cond, brand string
	var imgJSON []byte
	var cur sql.NullInt64
	var rentPrice float64
	var rentUID sql.NullInt64
	var rentExp sql.NullTime
	err := a.DB.QueryRow(`SELECT status, plate_nature, campus_id, car_name, car_models, license_tag, current_station_id, plate_city, monthly_rent_price, condition_label, rent_user_id, rent_expire_time, COALESCE(image_paths,''), COALESCE(the_brand_of_the_vehicle,'')
		FROM ev_vehicle WHERE car_id=?`, carID).
		Scan(&status, &nature, &vCampus, &name, &models, &lic, &cur, &pcity, &rentPrice, &cond, &rentUID, &rentExp, &imgJSON, &brand)
	if err != nil {
		return nil, "车辆不存在"
	}
	if nature != 1 {
		return nil, "私人车辆不能扫码开锁"
	}
	if vCampus != campusID {
		return nil, "只能骑行当前校区的车辆"
	}
	if status != 1 {
		return nil, "车辆当前不可用"
	}
	if biz.HasActiveLock(a.DB, carID) {
		return nil, "车辆待支付锁定中，暂不可用"
	}
	if biz.VehicleRentedByOther(rentUID, rentExp, uid, time.Now()) {
		return nil, "车辆已被月租，暂时不可用"
	}
	var curV any
	if cur.Valid {
		curV = cur.Int64
	}
	var imgs []string
	if len(imgJSON) > 0 {
		_ = json.Unmarshal(imgJSON, &imgs)
	}
	if len(imgs) == 0 {
		imgs = []string{media.BrandImage(brand)}
	}
	m := map[string]any{
		"carId": carID, "carName": name, "carModels": models, "licenseTag": lic,
		"status": status, "currentStationId": curV, "scanCode": "CAMPUSEV:" + strconv.FormatInt(carID, 10),
		"imagePaths": imgs,
	}
	for k, v := range a.vehicleV2Map(int(carID), uid, pcity, nature, rentPrice, cond, vCampus, rentUID, rentExp) {
		m[k] = v
	}
	for k, v := range a.vehicleHealthMap(carID) {
		m[k] = v
	}
	return m, ""
}

func (a *API) scanMineCampusVehicle(rows *sql.Rows, uid int64) (map[string]any, error) {
	var id, power, torque, stdMil, conductor, wheelbase, weight, trunk, status, plateNature int
	var curSt, rentUID, ownerUID sql.NullInt64
	var rentExp sql.NullTime
	var campusID int64
	var name, models, lic, frame, batBrand, drive, brand, vuid, remark, plateCity, cond string
	var batCap, consume, rentPrice float64
	var imgJSON []byte
	var ct sql.NullTime
	if err := rows.Scan(&id, &name, &models, &lic, &frame, &power, &torque, &batCap, &batBrand, &consume, &stdMil, &drive, &imgJSON, &brand, &vuid, &conductor, &wheelbase, &weight, &trunk, &ct, &remark, &status, &curSt, &plateCity, &plateNature, &rentPrice, &cond, &campusID, &rentUID, &rentExp, &ownerUID); err != nil {
		return nil, err
	}
	var imgs []string
	if len(imgJSON) > 0 {
		_ = json.Unmarshal(imgJSON, &imgs)
	}
	if len(imgs) == 0 {
		imgs = []string{media.BrandImage(brand)}
	}
	var cur any
	if curSt.Valid {
		cur = curSt.Int64
	}
	kind := "private"
	label := "私人车辆"
	if plateNature == 1 {
		kind = "rent"
		label = "月租车辆"
	}
	row := map[string]any{
		"kind": kind, "source": "campus", "bindLabel": label,
		"carId": id, "carName": name, "carModels": models, "licenseTag": lic,
		"frameNumber": frame, "totalPower": power, "totalTorque": torque,
		"batteryCapacity": batCap, "batteryBrand": batBrand, "consumeElectricity": consume,
		"standardTotalMileage": stdMil, "driveType": drive, "imagePaths": imgs,
		"theBrandOfTheVehicle": brand, "uniqueIdentificationOfTheVehicle": vuid,
		"conductor": conductor, "wheelbase": wheelbase, "curbWeight": weight, "trunkVolume": trunk,
		"createTime": timefmt.Format(ct.Time), "remark": remark, "status": status, "currentStationId": cur,
		"scanCode": "CAMPUSEV:" + strconv.Itoa(id),
	}
	for k, v := range a.vehicleV2Map(id, uid, plateCity, plateNature, rentPrice, cond, campusID, rentUID, rentExp) {
		row[k] = v
	}
	for k, v := range a.vehicleHealthMap(int64(id)) {
		row[k] = v
	}
	return row, nil
}
