package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const SwapFee = 2.00

func UserCanSwapVehicle(db *store.DB, uid, carID int64) (bool, string) {
	doc, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return false, "车辆不存在"
	}
	if store.Int64(doc, "plate_nature") == 2 && store.Has(doc, "owner_user_id") && store.Int64(doc, "owner_user_id") == uid {
		return true, ""
	}
	if UserEffectiveMonthlyRent(db, uid, carID, time.Now()) {
		return true, ""
	}
	n, _ := db.Count("ev_ride_order", bson.M{"user_id": uid, "car_id": carID, "status": 1})
	if n > 0 {
		return true, ""
	}
	return false, "仅本人私人车、月租车或当前骑行车辆可换电"
}

func EnsureVehicleBattery(db *store.DB, carID int64) (batteryID int64, soc int, err error) {
	docs, err := db.Find("ev_battery", bson.M{"vehicle_id": carID}, bson.D{{Key: "battery_id", Value: -1}}, 0, 1)
	if err == nil && len(docs) > 0 {
		return store.Int64(docs[0], "battery_id"), int(store.Int64(docs[0], "soc")), nil
	}
	car, _ := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	cap := store.Float(car, "battery_capacity")
	soc = int(store.SubInt(car, "health", "battery_soc"))
	if soc <= 0 {
		soc = int(store.Int64(car, "battery_soc"))
	}
	if soc <= 0 {
		soc = 35
	}
	if cap <= 0 {
		cap = 1.5
	}
	no := fmt.Sprintf("BAT-CAR-%d-%d", carID, time.Now().UnixNano()%100000)
	id, err := db.InsertAuto("ev_battery", "battery_id", bson.M{
		"battery_no": no, "capacity": cap, "soc": soc, "health": 90, "status": 2, "vehicle_id": carID,
	})
	return id, soc, err
}

func PickCabinetBattery(db *store.DB, cabinetID int64) (int64, error) {
	docs, err := db.Find("ev_battery", bson.M{
		"cabinet_id": cabinetID, "status": bson.M{"$in": []int{1, 3}}, "vehicle_id": nil,
		"soc": bson.M{"$gte": 80}, "health": bson.M{"$gte": 70},
	}, bson.D{{Key: "soc", Value: -1}, {Key: "health", Value: -1}, {Key: "battery_id", Value: 1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		return 0, store.ErrNoDocuments
	}
	return store.Int64(docs[0], "battery_id"), nil
}

func PerformSwap(db *store.DB, uid, carID, cabinetID int64) (map[string]any, error) {
	if HasPendingOrder(db, uid) {
		return nil, fmt.Errorf("您有待支付订单，请先支付或取消")
	}
	ok, msg := UserCanSwapVehicle(db, uid, carID)
	if !ok {
		return nil, fmt.Errorf("%s", msg)
	}
	car, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return nil, fmt.Errorf("车辆不存在")
	}
	cab, err := db.FindOne("ev_swap_cabinet", bson.M{"id": cabinetID})
	if err != nil || store.Int64(cab, "status") != 1 {
		return nil, fmt.Errorf("换电柜不可用")
	}
	if store.Int64(cab, "campus_id") != store.Int64(car, "campus_id") {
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
	oldBat, _ := db.FindOne("ev_battery", bson.M{"battery_id": oldID})
	newBat, _ := db.FindOne("ev_battery", bson.M{"battery_id": newID})
	amountFen := YuanToFen(SwapFee)
	payMethod := "BALANCE"
	if UserEffectiveMonthlyRent(db, uid, carID, time.Now()) {
		amountFen = 0
		payMethod = "RENT"
	}
	if amountFen > 0 {
		bal, _ := WalletBalanceFen(db, uid)
		if bal < amountFen {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
	}
	now := timefmt.Now()
	var station any
	if store.Has(cab, "station_id") {
		station = store.Int64(cab, "station_id")
	}
	soc := int(store.Int64(newBat, "soc"))
	cap := store.Float(newBat, "capacity")
	if cap <= 0 {
		cap = store.Float(car, "battery_capacity")
	}
	stID := int64(0)
	if store.Has(cab, "station_id") {
		stID = store.Int64(cab, "station_id")
	}
	stationName := ""
	if stID > 0 {
		if st, e := db.FindOne("ev_station", bson.M{"station_id": stID}); e == nil {
			stationName = store.Str(st, "station_name")
		}
	}
	userDoc, _ := db.FindOne("sys_user", bson.M{"user_id": uid})
	swapID, err := db.NextID("ev_battery_swap")
	if err != nil {
		return nil, fmt.Errorf("换电记录写入失败")
	}
	no := fmt.Sprintf("SW%d%d", uid, time.Now().UnixNano())
	key := fmt.Sprintf("SWAP:%d", swapID)
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		return swapTx(ctx, db, uid, carID, cabinetID, oldID, newID, swapID, amountFen, payMethod, now, station, soc, cap, stID, stationName, no, key, userDoc, car, cab, oldBat, newBat)
	})
	if err != nil && store.IsDup(err) {
		if e := confirmDeductOutsideTxn(db, uid, amountFen, key, amountFen == 0 || true); e != nil && amountFen > 0 {
			return nil, fmt.Errorf("换电失败")
		}
		if amountFen > 0 {
			if e := confirmDeductOutsideTxn(db, uid, amountFen, key, true); e != nil {
				return nil, fmt.Errorf("换电失败")
			}
		}
	} else if err != nil {
		if err.Error() == "余额不足" {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
		return nil, err
	}
	SyncVehicleOpsStatus(db, carID)
	bal, _ := WalletBalance(db, uid)
	return map[string]any{
		"swapId": swapID, "swapNo": no, "carId": carID, "cabinetId": cabinetID,
		"oldBatteryId": oldID, "newBatteryId": newID, "batterySoc": soc,
		"amount": FenToYuan(amountFen), "paymentMethod": payMethod, "balance": bal,
	}, nil
}

func swapTx(ctx context.Context, db *store.DB, uid, carID, cabinetID, oldID, newID, swapID, amountFen int64, payMethod string, now any, station any, soc int, cap float64, stID int64, stationName, no, key string, userDoc, car, cab, oldBat, newBat bson.M) error {
	if err := db.GuardUserRef(ctx, uid); err != nil {
		return err
	}
	n, err := db.SetCtx(ctx, "ev_battery", bson.M{
		"battery_id": newID, "cabinet_id": cabinetID, "vehicle_id": nil,
		"status": bson.M{"$in": []int{1, 3}}, "soc": bson.M{"$gte": 80}, "health": bson.M{"$gte": 70},
	}, bson.M{"status": 2, "vehicle_id": carID, "cabinet_id": nil})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("换电柜暂无可用满电电池")
	}
	if err := hitTxnFailpoint("swap_new"); err != nil {
		return err
	}
	n, err = db.SetCtx(ctx, "ev_battery", bson.M{"battery_id": oldID, "vehicle_id": carID}, bson.M{
		"status": 3, "vehicle_id": nil, "cabinet_id": cabinetID, "station_id": station,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("换电失败")
	}
	if err := hitTxnFailpoint("swap_old"); err != nil {
		return err
	}
	n, err = db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": carID}, bson.M{"health.battery_soc": soc, "battery_capacity": cap})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("车辆不存在")
	}
	if err := hitTxnFailpoint("swap_vehicle"); err != nil {
		return err
	}
	if err := db.InsertCtx(ctx, "ev_battery_swap", bson.M{
		"_id": swapID, "swap_id": swapID, "swap_no": no, "user_id": uid, "vehicle_id": carID, "old_battery_id": oldID, "new_battery_id": newID,
		"station_id": stID, "cabinet_id": cabinetID, "amount": amountFen, "payment_method": payMethod, "status": 1, "swap_time": now,
		"user":        bson.M{"user_id": uid, "nick_name": store.Str(userDoc, "nick_name"), "phonenumber": store.Str(userDoc, "phonenumber")},
		"car":         bson.M{"car_id": carID, "car_name": store.Str(car, "car_name"), "license_tag": store.Str(car, "license_tag")},
		"station":     bson.M{"station_id": stID, "station_name": stationName},
		"cabinet":     bson.M{"id": cabinetID, "name": store.Str(cab, "name"), "cabinet_no": store.Str(cab, "cabinet_no")},
		"old_battery": bson.M{"battery_id": oldID, "battery_no": store.Str(oldBat, "battery_no"), "soc": store.Int64(oldBat, "soc"), "health": store.Int64(oldBat, "health")},
		"new_battery": bson.M{"battery_id": newID, "battery_no": store.Str(newBat, "battery_no"), "soc": store.Int64(newBat, "soc"), "health": store.Int64(newBat, "health")},
	}); err != nil {
		return err
	}
	if err := hitTxnFailpoint("swap_record"); err != nil {
		return err
	}
	if amountFen > 0 {
		return WalletDeductFenTx(ctx, db, uid, amountFen, "SWAP", swapID, "换电费用", key)
	}
	return nil
}
