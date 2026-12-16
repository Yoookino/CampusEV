package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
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

func ResolveMaintPlan(db *store.DB, stationID, planID int64, maintType int) (id int64, price float64, name string) {
	if planID > 0 {
		if doc, err := db.FindOne("ev_maintenance_plan", bson.M{"id": planID}); err == nil {
			return store.Int64(doc, "id"), store.Float(doc, "price"), store.Str(doc, "plan_name")
		}
	}
	docs, _ := db.Find("ev_maintenance_plan", bson.M{"station_id": stationID, "maintenance_type": maintType}, bson.D{{Key: "id", Value: 1}}, 0, 1)
	if len(docs) == 0 {
		docs, _ = db.Find("ev_maintenance_plan", bson.M{"station_id": stationID}, bson.D{{Key: "id", Value: 1}}, 0, 1)
	}
	if len(docs) == 0 {
		return 0, 99, "常规维保"
	}
	return store.Int64(docs[0], "id"), store.Float(docs[0], "price"), store.Str(docs[0], "plan_name")
}

func AdvanceMaint(db *store.DB, uid, appointID int64, toStatus int, admin bool) error {
	doc, err := db.FindOne("ev_maintenance_appointment", bson.M{"id": appointID})
	if err != nil {
		return fmt.Errorf("预约不存在")
	}
	if !admin && store.Int64(doc, "user_id") != uid {
		return fmt.Errorf("预约不存在")
	}
	status := int(store.Int64(doc, "status"))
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
	_, err = db.Set("ev_maintenance_appointment", bson.M{"id": appointID}, bson.M{"status": toStatus})
	if err != nil {
		return err
	}
	SyncVehicleOpsStatus(db, store.Int64(doc, "car_id"))
	return nil
}

func PayMaint(db *store.DB, uid, appointID int64) (map[string]any, error) {
	doc, err := db.FindOne("ev_maintenance_appointment", bson.M{"id": appointID})
	if err != nil || store.Int64(doc, "user_id") != uid {
		return nil, fmt.Errorf("预约不存在")
	}
	if store.Int64(doc, "status") != 2 {
		return nil, fmt.Errorf("当前预约无需支付")
	}
	price := store.Float(doc, "total_price")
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
	carID := store.Int64(doc, "car_id")
	_, _ = db.Set("ev_maintenance_appointment", bson.M{"id": appointID, "status": 2}, bson.M{"status": 3, "payment_method": "BALANCE", "payment_time": now})
	_, _ = db.SetMany("ev_tire_pressure", bson.M{"car_id": carID, "warning_level": bson.M{"$gt": 0}}, bson.M{"warning_level": 0})
	bats, _ := db.Find("ev_battery", bson.M{"vehicle_id": carID}, nil, 0, 0)
	for _, bat := range bats {
		health := int(store.Int64(bat, "health")) + 8
		if health > 100 {
			health = 100
		}
		status := int(store.Int64(bat, "status"))
		if status == 4 {
			status = 2
		}
		_, _ = db.Set("ev_battery", bson.M{"battery_id": store.Int64(bat, "battery_id")}, bson.M{"health": health, "status": status})
	}
	_, _ = db.InsertAuto("ev_brake_rating", "id", bson.M{
		"user_id": uid, "car_id": carID, "ride_id": -appointID, "score": 5, "comment": "维保后刹车复检合格", "create_time": now,
	})
	SyncVehicleOpsStatus(db, carID)
	bal, _ := WalletBalance(db, uid)
	return map[string]any{"id": appointID, "status": 3, "statusLabel": MaintStatusLabel(3), "balance": bal, "amount": price}, nil
}
