package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
	"time"
)

const SwapFee = 2.00

func UserCanSwapVehicle(db *sql.DB, uid, carID int64) (bool, string) {
	var nature int
	var owner sql.NullInt64
	err := db.QueryRow(`SELECT plate_nature, owner_user_id FROM ev_vehicle WHERE car_id=?`, carID).Scan(&nature, &owner)
	if err != nil {
		return false, "车辆不存在"
	}
	if nature == 2 && owner.Valid && owner.Int64 == uid {
		return true, ""
	}
	if UserEffectiveMonthlyRent(db, uid, carID, time.Now()) {
		return true, ""
	}
	var riding int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_ride_order WHERE user_id=? AND car_id=? AND status=1`, uid, carID).Scan(&riding)
	if riding > 0 {
		return true, ""
	}
	return false, "仅本人私人车、月租车或当前骑行车辆可换电"
}

func EnsureVehicleBattery(db *sql.DB, carID int64) (batteryID int64, soc int, err error) {
	err = db.QueryRow(`SELECT battery_id, soc FROM ev_battery WHERE vehicle_id=? ORDER BY battery_id DESC LIMIT 1`, carID).Scan(&batteryID, &soc)
	if err == nil {
		return batteryID, soc, nil
	}
	var cap float64
	_ = db.QueryRow(`SELECT battery_capacity, battery_soc FROM ev_vehicle WHERE car_id=?`, carID).Scan(&cap, &soc)
	if soc <= 0 {
		soc = 35
	}
	if cap <= 0 {
		cap = 1.5
	}
	no := fmt.Sprintf("BAT-CAR-%d-%d", carID, time.Now().UnixNano()%100000)
	res, err := db.Exec(`INSERT INTO ev_battery (battery_no,capacity,soc,health,status,vehicle_id) VALUES (?,?,?,?,2,?)`,
		no, cap, soc, 90, carID)
	if err != nil {
		return 0, 0, err
	}
	id, _ := res.LastInsertId()
	return id, soc, nil
}

func PickCabinetBattery(db *sql.DB, cabinetID int64) (int64, error) {
	var id int64
	err := db.QueryRow(`SELECT battery_id FROM ev_battery WHERE cabinet_id=? AND status IN (1,3) AND vehicle_id IS NULL AND soc>=80 AND health>=70 ORDER BY soc DESC, health DESC, battery_id LIMIT 1`, cabinetID).Scan(&id)
	return id, err
}

func PerformSwap(db *sql.DB, uid, carID, cabinetID int64) (map[string]any, error) {
	if HasPendingOrder(db, uid) {
		return nil, fmt.Errorf("您有待支付订单，请先支付或取消")
	}
	ok, msg := UserCanSwapVehicle(db, uid, carID)
	if !ok {
		return nil, fmt.Errorf("%s", msg)
	}
	var campusID, cabCampus int64
	var cabStatus int
	var stationID sql.NullInt64
	err := db.QueryRow(`SELECT campus_id FROM ev_vehicle WHERE car_id=?`, carID).Scan(&campusID)
	if err != nil {
		return nil, fmt.Errorf("车辆不存在")
	}
	err = db.QueryRow(`SELECT campus_id, status, station_id FROM ev_swap_cabinet WHERE id=?`, cabinetID).Scan(&cabCampus, &cabStatus, &stationID)
	if err != nil || cabStatus != 1 {
		return nil, fmt.Errorf("换电柜不可用")
	}
	if cabCampus != campusID {
		return nil, fmt.Errorf("只能使用当前车辆所在校区的换电柜")
	}
	oldID, _, err := EnsureVehicleBattery(db, carID)
	if err != nil {
		return nil, fmt.Errorf("车辆电池不可用")
	}
	newID, err := PickCabinetBattery(db, cabinetID)
	if err != nil {
		return nil, fmt.Errorf("换电柜暂无可用满电电池")
	}
	amount := SwapFee
	payMethod := "BALANCE"
	if UserEffectiveMonthlyRent(db, uid, carID, time.Now()) {
		amount = 0
		payMethod = "RENT"
	}
	if amount > 0 {
		bal, _ := WalletBalance(db, uid)
		if bal < amount {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
	}
	now := timefmt.Now()
	_, err = db.Exec(`UPDATE ev_battery SET status=3, vehicle_id=NULL, cabinet_id=?, station_id=? WHERE battery_id=?`,
		cabinetID, stationID, oldID)
	if err != nil {
		return nil, fmt.Errorf("换电失败")
	}
	_, err = db.Exec(`UPDATE ev_battery SET status=2, vehicle_id=?, cabinet_id=NULL WHERE battery_id=?`, carID, newID)
	if err != nil {
		return nil, fmt.Errorf("换电失败")
	}
	var soc int
	var cap float64
	_ = db.QueryRow(`SELECT soc, capacity FROM ev_battery WHERE battery_id=?`, newID).Scan(&soc, &cap)
	_, _ = db.Exec(`UPDATE ev_vehicle SET battery_soc=?, battery_capacity=? WHERE car_id=?`, soc, cap, carID)
	stID := int64(0)
	if stationID.Valid {
		stID = stationID.Int64
	}
	no := fmt.Sprintf("SW%d%d", uid, time.Now().UnixNano())
	res, err := db.Exec(`INSERT INTO ev_battery_swap (swap_no,user_id,vehicle_id,old_battery_id,new_battery_id,station_id,cabinet_id,amount,payment_method,status,swap_time) VALUES (?,?,?,?,?,?,?,?,?,1,?)`,
		no, uid, carID, oldID, newID, stID, cabinetID, amount, payMethod, now)
	if err != nil {
		return nil, fmt.Errorf("换电记录写入失败")
	}
	swapID, _ := res.LastInsertId()
	if amount > 0 {
		if err := WalletDeduct(db, uid, amount, "SWAP", swapID, "换电费用"); err != nil {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
	}
	SyncVehicleOpsStatus(db, carID)
	bal, _ := WalletBalance(db, uid)
	return map[string]any{
		"swapId": swapID, "swapNo": no, "carId": carID, "cabinetId": cabinetID,
		"oldBatteryId": oldID, "newBatteryId": newID, "batterySoc": soc,
		"amount": amount, "paymentMethod": payMethod, "balance": bal,
	}, nil
}
