package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func UserEffectiveMonthlyRentCtx(ctx context.Context, db *store.DB, uid, carID int64, now time.Time) bool {
	doc, err := db.FindOneCtx(ctx, "ev_vehicle", bson.M{"car_id": carID})
	if err != nil || !store.Has(doc, "rent_user_id") {
		return false
	}
	exp, ok := store.TimeVal(doc, "rent_expire_time")
	return ok && store.Int64(doc, "rent_user_id") == uid && exp.After(now)
}

func PayRide(db *store.DB, uid, rideID int64) error {
	ride, err := db.FindOne("ev_ride_order", bson.M{"ride_id": rideID, "user_id": uid})
	if err != nil {
		return fmt.Errorf("订单状态错误")
	}
	fen := Fen(ride, "amount")
	key := fmt.Sprintf("RIDE:%d", rideID)
	if store.Int64(ride, "status") == 3 {
		return confirmDeductOutsideTxn(db, uid, fen, key, true)
	}
	if store.Int64(ride, "status") != 2 {
		return fmt.Errorf("订单状态错误")
	}
	bal, _ := WalletBalanceFen(db, uid)
	if bal < fen {
		return fmt.Errorf("余额不足，请先充值")
	}
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		return payRideTx(ctx, db, uid, rideID, fen, key)
	})
	if err != nil && store.IsDup(err) {
		paidRide, e := db.FindOne("ev_ride_order", bson.M{"ride_id": rideID, "user_id": uid})
		if e != nil {
			return fmt.Errorf("订单状态错误")
		}
		if err := confirmDeductOutsideTxn(db, uid, fen, key, store.Int64(paidRide, "status") == 3); err != nil {
			return err
		}
	} else if err != nil {
		if err.Error() == "余额不足" {
			return fmt.Errorf("余额不足，请先充值")
		}
		return err
	}
	ReleaseLockByOrderLog(db, "ride", rideID, "paid")
	return nil
}

func payRideTx(ctx context.Context, db *store.DB, uid, rideID, fen int64, key string) error {
	if err := db.GuardUserRef(ctx, uid); err != nil {
		return err
	}
	now := timefmt.Now()
	n, err := db.SetCtx(ctx, "ev_ride_order", bson.M{"ride_id": rideID, "user_id": uid, "status": 2}, bson.M{
		"status": 3, "payment_method": "BALANCE", "payment_time": now,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("订单状态错误")
	}
	if err := hitTxnFailpoint("pay_order"); err != nil {
		return err
	}
	return WalletDeductFenTx(ctx, db, uid, fen, "RIDE", rideID, "骑行订单支付", key)
}

func PayCharging(db *store.DB, uid, orderID int64) error {
	order, err := db.FindOne("ev_charging_order", bson.M{"order_id": orderID, "user_id": uid})
	if err != nil {
		return fmt.Errorf("订单不存在或状态错误")
	}
	fen := Fen(order, "total_amount")
	key := fmt.Sprintf("CHARGING:%d", orderID)
	if store.Int64(order, "order_type") == 3 {
		return confirmDeductOutsideTxn(db, uid, fen, key, true)
	}
	if store.Int64(order, "order_type") != 2 {
		return fmt.Errorf("订单不存在或状态错误")
	}
	bal, _ := WalletBalanceFen(db, uid)
	if bal < fen {
		return fmt.Errorf("余额不足，请先充值")
	}
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		return payChargingTx(ctx, db, uid, orderID, fen, key)
	})
	if err != nil && store.IsDup(err) {
		paid, e := db.FindOne("ev_charging_order", bson.M{"order_id": orderID, "user_id": uid})
		if e != nil {
			return fmt.Errorf("订单不存在或状态错误")
		}
		if err := confirmDeductOutsideTxn(db, uid, fen, key, store.Int64(paid, "order_type") == 3); err != nil {
			return err
		}
	} else if err != nil {
		if err.Error() == "余额不足" {
			return fmt.Errorf("余额不足，请先充值")
		}
		return err
	}
	ReleaseLockByOrderLog(db, "charging", orderID, "paid")
	return nil
}

func payChargingTx(ctx context.Context, db *store.DB, uid, orderID, fen int64, key string) error {
	if err := db.GuardUserRef(ctx, uid); err != nil {
		return err
	}
	now := timefmt.Now()
	n, err := db.SetCtx(ctx, "ev_charging_order", bson.M{"order_id": orderID, "user_id": uid, "order_type": 2}, bson.M{
		"order_type": 3, "payment_method": "BALANCE", "payment_time": now, "payment_amount": fen,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("订单不存在或状态错误")
	}
	if err := hitTxnFailpoint("pay_order"); err != nil {
		return err
	}
	return WalletDeductFenTx(ctx, db, uid, fen, "CHARGING", orderID, "充电订单支付", key)
}

type RideEndInput struct {
	UID       int64
	RideID    int64
	StationID int64
	Station   bson.M
	Mins      float64
	Dist      float64
	FeeFen    int64
}

type RideEndResult struct {
	AmountFen   int64
	PayMethod   string
	Paid        bool
	Status      int
	CarID       int64
	DurationMin float64
	DistanceKm  float64
}

func EndRide(db *store.DB, in RideEndInput) (RideEndResult, error) {
	var out RideEndResult
	err := db.WithTxn(func(ctx mongo.SessionContext) error {
		var e error
		out, e = endRideTx(ctx, db, in, true)
		return e
	})
	if err != nil && store.IsDup(err) {
		err = db.WithTxn(func(ctx mongo.SessionContext) error {
			var e error
			out, e = endRideTx(ctx, db, in, false)
			return e
		})
	}
	if err != nil {
		return RideEndResult{}, err
	}
	SyncVehicleOpsStatus(db, out.CarID)
	return out, nil
}

func endRideTx(ctx context.Context, db *store.DB, in RideEndInput, allowLockInsert bool) (RideEndResult, error) {
	out := RideEndResult{DurationMin: in.Mins, DistanceKm: in.Dist, PayMethod: "BALANCE", Status: 2, AmountFen: in.FeeFen}
	if err := db.GuardUserRef(ctx, in.UID); err != nil {
		return out, err
	}
	ride, err := db.FindOneCtx(ctx, "ev_ride_order", bson.M{"ride_id": in.RideID, "user_id": in.UID, "status": 1})
	if err != nil {
		return out, fmt.Errorf("骑行订单不存在")
	}
	n, err := db.SetCtx(ctx, "ev_ride_order", bson.M{"ride_id": in.RideID, "user_id": in.UID, "status": 1}, bson.M{"status": 2})
	if err != nil {
		return out, err
	}
	if n == 0 {
		return out, fmt.Errorf("骑行订单不存在")
	}
	if err := hitTxnFailpoint("ride_end_order"); err != nil {
		return out, err
	}
	carID := store.Int64(ride, "car_id")
	out.CarID = carID
	feeMode := store.Str(ride, "fee_mode")
	nowT := time.Now()
	now := timefmt.Now()
	passID := int64(0)
	actualFeeMode := feeMode
	if feeMode == "RENT" && UserEffectiveMonthlyRentCtx(ctx, db, in.UID, carID, nowT) {
		out.AmountFen = 0
		out.PayMethod = "RENT"
		out.Status = 3
		out.Paid = true
	} else if feeMode == "CARD" && store.Has(ride, "user_pass_id") {
		pid := store.Int64(ride, "user_pass_id")
		upd, err := db.UpdateReturningOptsCtx(ctx, "ev_user_pass",
			bson.M{
				"id": pid, "user_id": in.UID, "status": 1, "remaining_count": bson.M{"$gt": 0},
				"expire_time":    bson.M{"$gt": nowT},
				"usages.ride_id": bson.M{"$ne": in.RideID},
			},
			[]bson.M{
				{"$set": bson.M{"remaining_count": bson.M{"$subtract": []any{"$remaining_count", 1}}}},
				{"$set": bson.M{"status": bson.M{"$cond": []any{bson.M{"$eq": []any{"$remaining_count", 0}}, 2, 1}}}},
				{"$set": bson.M{"usages": bson.M{"$slice": []any{bson.M{"$concatArrays": []any{bson.M{"$ifNull": []any{"$usages", []any{}}}, []any{bson.M{"ride_id": in.RideID, "used_at": now}}}}, -100}}}},
			}, nil)
		if err == mongo.ErrNoDocuments {
			actualFeeMode = "BALANCE"
		} else if err != nil {
			return out, err
		} else if upd != nil {
			passID = pid
			out.AmountFen = 0
			out.PayMethod = "CARD"
			out.Status = 3
			out.Paid = true
			if err := hitTxnFailpoint("ride_end_card"); err != nil {
				return out, err
			}
		} else {
			actualFeeMode = "BALANCE"
		}
	}
	if out.Status != 3 {
		actualFeeMode = "BALANCE"
		bal, err := WalletBalanceFenCtx(ctx, db, in.UID)
		if err != nil {
			return out, err
		}
		if bal >= in.FeeFen {
			if err := WalletDeductFenTx(ctx, db, in.UID, in.FeeFen, "RIDE", in.RideID, "骑行订单支付", fmt.Sprintf("RIDE:%d", in.RideID)); err != nil {
				if err.Error() != "余额不足" {
					return out, err
				}
			} else {
				out.Status = 3
				out.Paid = true
				out.AmountFen = in.FeeFen
				out.PayMethod = "BALANCE"
			}
		}
	}
	fields := bson.M{
		"status": out.Status, "end_station_id": in.StationID, "end_time": now,
		"duration_min": in.Mins, "distance_km": in.Dist, "amount": out.AmountFen, "payment_method": out.PayMethod, "fee_mode": actualFeeMode,
		"end_station": bson.M{"station_id": in.StationID, "station_name": store.Str(in.Station, "station_name")},
	}
	if passID > 0 {
		fields["pass_usage"] = bson.M{"user_pass_id": passID, "used_at": now}
	}
	if out.Status == 3 {
		fields["payment_time"] = now
	} else {
		fields["payment_time"] = nil
	}
	if _, err := db.SetCtx(ctx, "ev_ride_order", bson.M{"ride_id": in.RideID}, fields); err != nil {
		return out, err
	}
	if err := hitTxnFailpoint("ride_end_settle"); err != nil {
		return out, err
	}
	lon := store.Float(in.Station, "longitude")
	lat := store.Float(in.Station, "latitude")
	if _, err := db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": carID}, bson.M{
		"status": 1, "current_station_id": in.StationID,
		"station": bson.M{
			"station_id": in.StationID, "station_name": store.Str(in.Station, "station_name"),
			"longitude": lon, "latitude": lat,
		},
		"longitude": lon, "latitude": lat, "update_time": now,
	}); err != nil {
		return out, err
	}
	if err := hitTxnFailpoint("ride_end_vehicle"); err != nil {
		return out, err
	}
	if out.Status == 2 {
		if err := applyPayLockTx(ctx, db, in.UID, carID, "ride", in.RideID, "ev_ride_order", "ride_id", allowLockInsert); err != nil {
			return out, err
		}
	} else if out.Status == 3 {
		_, _ = db.SetCtx(ctx, "ev_order_lock", bson.M{"order_type": "ride", "order_id": in.RideID, "status": 1}, bson.M{
			"status": 0, "release_reason": "paid", "release_time": nowT,
		})
	}
	return out, nil
}

type ChargeEndInput struct {
	UID      int64
	OrderID  int64
	PileID   int64
	CarID    int64
	Qty      float64
	Mins     float64
	ElecFen  int64
	SvcFen   int64
	TotalFen int64
}

func EndCharging(db *store.DB, in ChargeEndInput) error {
	err := db.WithTxn(func(ctx mongo.SessionContext) error {
		return endChargingTx(ctx, db, in, true)
	})
	if err != nil && store.IsDup(err) {
		err = db.WithTxn(func(ctx mongo.SessionContext) error {
			return endChargingTx(ctx, db, in, false)
		})
	}
	if err != nil {
		return err
	}
	if in.Qty > 0 {
		if err := writeChargeSOC(db, in.CarID, in.Qty); err != nil {
			log.Printf("停充后回写电量失败 car=%d: %v", in.CarID, err)
		}
	}
	SyncVehicleOpsStatus(db, in.CarID)
	return nil
}

func endChargingTx(ctx context.Context, db *store.DB, in ChargeEndInput, allowLockInsert bool) error {
	if err := db.GuardUserRef(ctx, in.UID); err != nil {
		return err
	}
	now := timefmt.Now()
	n, err := db.SetCtx(ctx, "ev_charging_order", bson.M{"order_id": in.OrderID, "user_id": in.UID, "order_type": 1}, bson.M{
		"order_type": 2, "charged_quantity": in.Qty, "charging_duration": in.Mins,
		"electricity_cost": in.ElecFen, "service_fee": in.SvcFen, "total_amount": in.TotalFen, "end_time": now,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("没有进行中的订单")
	}
	if err := hitTxnFailpoint("charge_end_order"); err != nil {
		return err
	}
	if _, err := store.SetPileStateCtx(ctx, db, in.PileID, 3); err != nil {
		return err
	}
	if err := hitTxnFailpoint("charge_end_pile"); err != nil {
		return err
	}
	if _, err := db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": in.CarID}, bson.M{"status": 1}); err != nil {
		return err
	}
	if err := hitTxnFailpoint("charge_end_vehicle"); err != nil {
		return err
	}
	return applyPayLockTx(ctx, db, in.UID, in.CarID, "charging", in.OrderID, "ev_charging_order", "order_id", allowLockInsert)
}

func writeChargeSOC(db *store.DB, carID int64, qty float64) error {
	socAdd := int(qty / BatteryKWh(0) * 100)
	bats, err := db.Find("ev_battery", bson.M{"vehicle_id": carID}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, bat := range bats {
		soc := int(store.Int64(bat, "soc")) + socAdd
		if soc > 100 {
			soc = 100
		}
		if _, err := db.Set("ev_battery", bson.M{"battery_id": store.Int64(bat, "battery_id")}, bson.M{"soc": soc}); err != nil {
			return err
		}
	}
	car, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return err
	}
	curSoc := int(store.SubInt(car, "health", "battery_soc"))
	if store.Sub(car, "health") == nil {
		curSoc = int(store.Int64(car, "battery_soc"))
	}
	soc := curSoc + socAdd
	if soc > 100 {
		soc = 100
	}
	_, err = db.Set("ev_vehicle", bson.M{"car_id": carID}, bson.M{"health.battery_soc": soc})
	return err
}

type RideStartInput struct {
	UID        int64
	CarID      int64
	StationID  int64
	CampusID   int64
	FeeMode    string
	UserPass   any
	RideNo     string
	User       bson.M
	Car        bson.M
	Station    bson.M
	CampusName string
}

func StartRide(db *store.DB, in RideStartInput) (int64, error) {
	var rid int64
	err := db.WithTxn(func(ctx mongo.SessionContext) error {
		var e error
		rid, e = startRideTx(ctx, db, in)
		return e
	})
	if err != nil && store.IsDup(err) {
		n, _ := db.Count("ev_ride_order", bson.M{"user_id": in.UID, "status": 1})
		if n > 0 {
			return 0, fmt.Errorf("您有进行中的骑行")
		}
		return 0, fmt.Errorf("车辆不可用")
	}
	return rid, err
}

func startRideTx(ctx context.Context, db *store.DB, in RideStartInput) (int64, error) {
	if err := db.GuardUserRef(ctx, in.UID); err != nil {
		return 0, err
	}
	n, err := db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": in.CarID, "status": 1}, bson.M{
		"status": 2, "current_station_id": nil, "station": nil,
	})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, fmt.Errorf("车辆不可用")
	}
	if err := hitTxnFailpoint("ride_start_vehicle"); err != nil {
		return 0, err
	}
	bt := timefmt.Now()
	rid, err := db.InsertAutoCtx(ctx, "ev_ride_order", "ride_id", bson.M{
		"ride_no": in.RideNo, "user_id": in.UID, "car_id": in.CarID, "campus_id": in.CampusID,
		"start_station_id": in.StationID, "start_time": bt, "status": 1, "fee_mode": in.FeeMode,
		"user_pass_id": in.UserPass, "create_time": bt,
		"user": bson.M{
			"user_id": in.UID, "nick_name": store.Str(in.User, "nick_name"), "phonenumber": store.Str(in.User, "phonenumber"),
		},
		"car": bson.M{
			"car_id": store.Int64(in.Car, "car_id"), "car_name": store.Str(in.Car, "car_name"),
			"license_tag": store.Str(in.Car, "license_tag"), "plate_city": store.Str(in.Car, "plate_city"),
			"plate_nature": store.Int64(in.Car, "plate_nature"), "car_models": store.Str(in.Car, "car_models"),
		},
		"campus":        bson.M{"id": in.CampusID, "name": in.CampusName},
		"start_station": bson.M{"station_id": in.StationID, "station_name": store.Str(in.Station, "station_name")},
		"end_station":   nil,
	})
	if err != nil {
		return 0, err
	}
	if err := hitTxnFailpoint("ride_start_order"); err != nil {
		return 0, err
	}
	return rid, nil
}

type ChargeStartInput struct {
	UID       int64
	CarID     int64
	PileID    int64
	StationID int64
	OrderNo   string
	User      bson.M
	Car       bson.M
	Station   bson.M
	Pile      bson.M
}

func StartCharging(db *store.DB, in ChargeStartInput) (int64, error) {
	var oid int64
	err := db.WithTxn(func(ctx mongo.SessionContext) error {
		var e error
		oid, e = startChargingTx(ctx, db, in)
		return e
	})
	if err != nil && store.IsDup(err) {
		n, _ := db.Count("ev_charging_order", bson.M{"user_id": in.UID, "order_type": 1})
		if n > 0 {
			return 0, fmt.Errorf("您有进行中的充电订单")
		}
		return 0, fmt.Errorf("充电桩不可用")
	}
	return oid, err
}

func startChargingTx(ctx context.Context, db *store.DB, in ChargeStartInput) (int64, error) {
	if err := db.GuardUserRef(ctx, in.UID); err != nil {
		return 0, err
	}
	n, err := store.CompareSetPileStateCtx(ctx, db, in.PileID, 3, 2)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, fmt.Errorf("充电桩不可用")
	}
	if err := hitTxnFailpoint("charge_start_pile"); err != nil {
		return 0, err
	}
	n, err = db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": in.CarID, "status": 1}, bson.M{"status": 3})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, fmt.Errorf("车辆不可用")
	}
	if err := hitTxnFailpoint("charge_start_vehicle"); err != nil {
		return 0, err
	}
	now := timefmt.Now()
	id, err := db.InsertAutoCtx(ctx, "ev_charging_order", "order_id", bson.M{
		"order_no": in.OrderNo, "user_id": in.UID, "car_id": in.CarID, "station_id": in.StationID,
		"pile_id": in.PileID, "order_type": 1, "begin_time": now, "create_time": now,
		"charged_quantity": 0.0, "charging_duration": 0.0, "estimated_remaining_duration": 0.0,
		"electricity_cost": int64(0), "service_fee": int64(0), "total_amount": int64(0), "payment_amount": int64(0),
		"user": bson.M{
			"user_id": in.UID, "nick_name": store.Str(in.User, "nick_name"), "phonenumber": store.Str(in.User, "phonenumber"),
		},
		"car": bson.M{
			"car_id": store.Int64(in.Car, "car_id"), "car_name": store.Str(in.Car, "car_name"),
			"license_tag": store.Str(in.Car, "license_tag"), "car_models": store.Str(in.Car, "car_models"),
			"plate_city": store.Str(in.Car, "plate_city"), "plate_nature": store.Int64(in.Car, "plate_nature"),
			"battery_capacity": store.Float(in.Car, "battery_capacity"),
		},
		"station": bson.M{
			"station_id": in.StationID, "station_name": store.Str(in.Station, "station_name"),
			"electricity_price": CopyPrice(in.Station["electricity_price"]),
		},
		"pile": bson.M{
			"pile_id": in.PileID, "pile_name": store.Str(in.Pile, "pile_name"),
			"pile_no": store.Str(in.Pile, "pile_no"), "rate": store.Int64(in.Pile, "rate"),
			"capacity": store.Float(in.Pile, "capacity"),
		},
	})
	if err != nil {
		return 0, err
	}
	if err := hitTxnFailpoint("charge_start_order"); err != nil {
		return 0, err
	}
	return id, nil
}

func BuyPass(db *store.DB, uid, productID int64, quantity int) (map[string]any, error) {
	if quantity < 1 {
		quantity = 1
	}
	prod, err := db.FindOne("ev_pass_product", bson.M{"id": productID, "active": 1})
	if err != nil {
		return nil, fmt.Errorf("产品不存在")
	}
	name := store.Str(prod, "name")
	cnt := int(store.Int64(prod, "count"))
	days := int(store.Int64(prod, "valid_days"))
	priceFen := Fen(prod, "price")
	totalFen := priceFen * int64(quantity)
	bal, _ := WalletBalanceFen(db, uid)
	if bal < totalFen {
		return nil, fmt.Errorf("余额不足，请先充值")
	}
	passID, err := db.NextID("ev_user_pass")
	if err != nil {
		return nil, err
	}
	now := time.Now().In(time.Local)
	expire := now.AddDate(0, 0, days)
	totalCnt := cnt * quantity
	key := fmt.Sprintf("PASS:%d", passID)
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		return buyPassTx(ctx, db, uid, productID, passID, name, totalCnt, expire, now, totalFen, key)
	})
	if err != nil && store.IsDup(err) {
		if e := confirmDeductOutsideTxn(db, uid, totalFen, key, true); e != nil {
			return nil, fmt.Errorf("购买失败")
		}
	} else if err != nil {
		if err.Error() == "余额不足" {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
		return nil, err
	}
	bal, _ = WalletBalanceFen(db, uid)
	return map[string]any{"passId": passID, "name": name, "remainingCount": totalCnt, "expireTime": timefmt.Format(expire), "balance": FenToYuan(bal)}, nil
}

func buyPassTx(ctx context.Context, db *store.DB, uid, productID, passID int64, name string, totalCnt int, expire, now time.Time, totalFen int64, key string) error {
	if err := db.GuardUserRef(ctx, uid); err != nil {
		return err
	}
	prod, err := db.FindOneCtx(ctx, "ev_pass_product", bson.M{"id": productID, "active": 1})
	if err != nil || prod == nil {
		return fmt.Errorf("产品不存在")
	}
	if err := db.InsertCtx(ctx, "ev_user_pass", bson.M{
		"_id": passID, "id": passID, "user_id": uid, "product_id": productID, "name": name, "kind": 1,
		"total_count": totalCnt, "remaining_count": totalCnt, "start_time": now, "expire_time": expire, "status": 1, "create_time": now,
		"usages": []bson.M{},
	}); err != nil {
		return err
	}
	if err := hitTxnFailpoint("pass_insert"); err != nil {
		return err
	}
	return WalletDeductFenTx(ctx, db, uid, totalFen, "PASS", passID, "购买卡券", key)
}

type RentInput struct {
	UID       int64
	VehicleID int64
	Months    int
}

func RentMonthly(db *store.DB, in RentInput) (map[string]any, error) {
	if in.Months < 1 {
		in.Months = 1
	}
	car, err := db.FindOne("ev_vehicle", bson.M{"car_id": in.VehicleID})
	if err != nil {
		return nil, fmt.Errorf("车辆不存在")
	}
	if int(store.Int64(car, "plate_nature")) != 1 {
		return nil, fmt.Errorf("私人车辆不可月租")
	}
	now := time.Now().In(time.Local)
	rentExp, hasExp := store.TimeVal(car, "rent_expire_time")
	renewing := store.Has(car, "rent_user_id") && store.Int64(car, "rent_user_id") == in.UID && hasExp && rentExp.After(now)
	if !renewing && store.Int64(car, "status") != 1 {
		return nil, fmt.Errorf("车辆当前不可月租")
	}
	if HasActiveLock(db, in.VehicleID) {
		return nil, fmt.Errorf("车辆待支付锁定中，暂不可用")
	}
	if IsVehicleRentedByOther(db, in.VehicleID, in.UID, now) {
		return nil, fmt.Errorf("车辆已被月租，暂时不可用")
	}
	priceFen := Fen(car, "monthly_rent_price")
	totalFen := priceFen * int64(in.Months)
	bal, _ := WalletBalanceFen(db, in.UID)
	if bal < totalFen {
		return nil, fmt.Errorf("余额不足，请先充值")
	}
	expire := now.AddDate(0, in.Months, 0)
	if renewing {
		expire = rentExp.AddDate(0, in.Months, 0)
	}
	passID, err := db.NextID("ev_user_pass")
	if err != nil {
		return nil, err
	}
	carName := store.Str(car, "car_name")
	key := fmt.Sprintf("RENT:%d", passID)
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		return rentMonthlyTx(ctx, db, in, now, expire, renewing, totalFen, passID, carName, key)
	})
	if err != nil && store.IsDup(err) {
		if e := confirmDeductOutsideTxn(db, in.UID, totalFen, key, true); e != nil {
			return nil, fmt.Errorf("车辆已被月租，暂时不可用")
		}
	} else if err != nil {
		if err.Error() == "余额不足" {
			return nil, fmt.Errorf("余额不足，请先充值")
		}
		return nil, err
	}
	bal, _ = WalletBalanceFen(db, in.UID)
	return map[string]any{"price": FenToYuan(totalFen), "expireTime": timefmt.Format(expire), "balance": FenToYuan(bal)}, nil
}

func rentMonthlyTx(ctx context.Context, db *store.DB, in RentInput, now, expire time.Time, renewing bool, totalFen, passID int64, carName, key string) error {
	if err := db.GuardUserRef(ctx, in.UID); err != nil {
		return err
	}
	filter := bson.M{"car_id": in.VehicleID, "plate_nature": 1}
	if renewing {
		filter["rent_user_id"] = in.UID
	} else {
		filter["$or"] = []bson.M{
			{"rent_user_id": nil},
			{"rent_expire_time": nil},
			{"rent_expire_time": bson.M{"$lte": now}},
			{"rent_user_id": in.UID},
		}
	}
	n, err := db.SetCtx(ctx, "ev_vehicle", filter, bson.M{"rent_user_id": in.UID, "rent_expire_time": expire})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("车辆已被月租，暂时不可用")
	}
	if err := hitTxnFailpoint("rent_vehicle"); err != nil {
		return err
	}
	if err := WalletDeductFenTx(ctx, db, in.UID, totalFen, "RENT", passID, fmt.Sprintf("月租·%s", carName), key); err != nil {
		return err
	}
	if err := db.InsertCtx(ctx, "ev_user_pass", bson.M{
		"_id": passID, "id": passID, "user_id": in.UID, "product_id": nil, "name": fmt.Sprintf("月租·%s", carName), "kind": 2, "vehicle_id": in.VehicleID,
		"total_count": 0, "remaining_count": 0, "start_time": now, "expire_time": expire, "status": 1, "create_time": now,
		"usages": []bson.M{},
	}); err != nil {
		return err
	}
	return hitTxnFailpoint("rent_pass")
}
