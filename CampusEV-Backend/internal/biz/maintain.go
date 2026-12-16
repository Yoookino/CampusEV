package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"fmt"
)

func MaintStatusLabel(st int) string {
	switch st {
	case 0:
		return "已预约"
	case 1:
		return "维修中"
	case 2:
		return "待支付"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	default:
		return ""
	}
}

func ResolveMaintPlan(db *sql.DB, stationID, planID int64, maintType int) (id int64, price float64, name string) {
	if planID > 0 {
		err := db.QueryRow(`SELECT id, price, plan_name FROM ev_maintenance_plan WHERE id=?`, planID).Scan(&id, &price, &name)
		if err == nil {
			return
		}
	}
	err := db.QueryRow(`SELECT id, price, plan_name FROM ev_maintenance_plan WHERE station_id=? AND maintenance_type=? ORDER BY id LIMIT 1`, stationID, maintType).
		Scan(&id, &price, &name)
	if err == nil {
		return
	}
	_ = db.QueryRow(`SELECT id, price, plan_name FROM ev_maintenance_plan WHERE station_id=? ORDER BY id LIMIT 1`, stationID).
		Scan(&id, &price, &name)
	if id == 0 {
		price = 99
		name = "常规维保"
	}
	return
}

func AdvanceMaint(db *sql.DB, uid, appointID int64, toStatus int, admin bool) error {
	var owner, carID int64
	var status int
	err := db.QueryRow(`SELECT user_id, car_id, status FROM ev_maintenance_appointment WHERE id=?`, appointID).Scan(&owner, &carID, &status)
	if err != nil {
		return fmt.Errorf("预约不存在")
	}
	if !admin && owner != uid {
		return fmt.Errorf("预约不存在")
	}
	if status == 3 || status == 4 {
		return fmt.Errorf("预约已结束")
	}
	if toStatus == 1 && status != 0 {
		return fmt.Errorf("仅已预约可开始维修")
	}
	if toStatus == 2 && status != 1 {
		return fmt.Errorf("仅维修中可完成并待支付")
	}
	if toStatus == 4 && status != 0 && status != 1 {
		return fmt.Errorf("当前状态不可取消")
	}
	_, err = db.Exec(`UPDATE ev_maintenance_appointment SET status=? WHERE id=?`, toStatus, appointID)
	if err != nil {
		return err
	}
	SyncVehicleOpsStatus(db, carID)
	return nil
}

func PayMaint(db *sql.DB, uid, appointID int64) (map[string]any, error) {
	var owner, carID int64
	var status int
	var price float64
	err := db.QueryRow(`SELECT user_id, car_id, status, total_price FROM ev_maintenance_appointment WHERE id=?`, appointID).
		Scan(&owner, &carID, &status, &price)
	if err != nil || owner != uid {
		return nil, fmt.Errorf("预约不存在")
	}
	if status != 2 {
		return nil, fmt.Errorf("当前预约无需支付")
	}
	if price < 0 {
		price = 0
	}
	if price > 0 {
		bal, _ := WalletBalance(db, uid)
		if bal < price {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
		if err := WalletDeduct(db, uid, price, "MAINT", appointID, "维保支付"); err != nil {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
	}
	now := timefmt.Now()
	_, _ = db.Exec(`UPDATE ev_maintenance_appointment SET status=3, payment_method='BALANCE', payment_time=? WHERE id=? AND status=2`, now, appointID)
	_, _ = db.Exec(`UPDATE ev_tire_pressure SET warning_level=0 WHERE car_id=? AND warning_level>0`, carID)
	_, _ = db.Exec(`UPDATE ev_battery SET health=LEAST(100, health+8), status=IF(status=4,2,status) WHERE vehicle_id=?`, carID)
	_, _ = db.Exec(`INSERT INTO ev_brake_rating (user_id,car_id,ride_id,score,comment,create_time) VALUES (?,?,?,?,?,?)`,
		uid, carID, -appointID, 5, "维保后刹车复检合格", now)
	SyncVehicleOpsStatus(db, carID)
	bal, _ := WalletBalance(db, uid)
	return map[string]any{"id": appointID, "status": 3, "statusLabel": MaintStatusLabel(3), "balance": bal, "amount": price}, nil
}
