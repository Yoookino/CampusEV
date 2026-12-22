package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

var ErrNoRows = errors.New("no rows")

func PayLockMinutes() int {
	n := 30
	if v := os.Getenv("EV_PAY_LOCK_MINUTES"); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	return n
}

func lockExpireAt(now time.Time) time.Time {
	return now.Add(time.Duration(PayLockMinutes()) * time.Minute)
}

func LockVehicleForOrder(db *store.DB, uid, vehicleID int64, orderType string, orderID int64) error {
	unlock, ok := db.VehicleLock(vehicleID, 8*time.Second)
	if !ok {
		return errors.New("车辆已被锁定")
	}
	defer unlock()
	return db.WithTxn(func(ctx mongo.SessionContext) error {
		return insertOrderLockTx(ctx, db, uid, vehicleID, orderType, orderID, true)
	})
}

func insertOrderLockTx(ctx context.Context, db *store.DB, uid, vehicleID int64, orderType string, orderID int64, allowInsert bool) error {
	if err := releaseExpiredVehicleLocksTx(ctx, db, vehicleID); err != nil {
		return err
	}
	if err := hitTxnFailpoint("lock_expire_release"); err != nil {
		return err
	}
	active, err := activeLockDocCtx(ctx, db, vehicleID)
	if err != nil {
		return err
	}
	if active != nil {
		if store.Str(active, "order_type") == orderType && store.Int64(active, "order_id") == orderID {
			return nil
		}
		return errForeignLock
	}
	if !allowInsert {
		return errForeignLock
	}
	now := time.Now().In(time.Local)
	_, err = db.InsertAutoCtx(ctx, "ev_order_lock", "id", bson.M{
		"user_id": uid, "vehicle_id": vehicleID, "order_type": orderType, "order_id": orderID,
		"locked_at": now, "expire_at": lockExpireAt(now), "status": 1, "release_reason": "", "release_time": nil,
	})
	if err != nil {
		return err
	}
	return hitTxnFailpoint("lock_insert")
}

var errForeignLock = errors.New("foreign lock")

func applyPayLockTx(ctx context.Context, db *store.DB, uid, vehicleID int64, orderType string, orderID int64, orderColl, idField string, allowInsert bool) error {
	err := insertOrderLockTx(ctx, db, uid, vehicleID, orderType, orderID, allowInsert)
	if err == nil {
		return nil
	}
	if err != errForeignLock {
		return err
	}
	active, findErr := activeLockDocCtx(ctx, db, vehicleID)
	if findErr != nil {
		return findErr
	}
	existID := int64(0)
	if active != nil {
		existID = store.Int64(active, "id")
	}
	if _, err := db.InsertAutoCtx(ctx, "ev_order_lock_anomaly", "id", bson.M{
		"vehicle_id": vehicleID, "order_type": orderType, "order_id": orderID,
		"exist_lock_id": existID, "user_id": uid, "create_time": timefmt.Now(),
	}); err != nil {
		return err
	}
	if err := hitTxnFailpoint("lock_anomaly"); err != nil {
		return err
	}
	n, err := db.SetCtx(ctx, orderColl, bson.M{idField: orderID}, bson.M{"lock_anomaly": true})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("订单不存在")
	}
	return hitTxnFailpoint("lock_anomaly_flag")
}

func releaseExpiredVehicleLocksTx(ctx context.Context, db *store.DB, vehicleID int64) error {
	now := time.Now().In(time.Local)
	docs, err := db.FindCtx(ctx, "ev_order_lock", bson.M{"vehicle_id": vehicleID, "status": 1, "expire_at": bson.M{"$lte": now}}, nil, 0, 0)
	if err != nil {
		return err
	}
	bt := timefmt.Now()
	for _, doc := range docs {
		id := store.Int64(doc, "id")
		n, err := db.SetCtx(ctx, "ev_order_lock", bson.M{"id": id, "status": 1}, bson.M{
			"status": 0, "release_reason": "timeout", "release_time": now,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if err := cancelLockOrderTx(ctx, db, store.Str(doc, "order_type"), store.Int64(doc, "order_id"), "timeout", bt); err != nil {
			return err
		}
	}
	return nil
}

func cancelLockOrderTx(ctx context.Context, db *store.DB, orderType string, orderID int64, reason string, bt any) error {
	if orderType == "ride" {
		_, err := db.SetCtx(ctx, "ev_ride_order", bson.M{"ride_id": orderID, "status": 2}, bson.M{"status": 4, "cancel_time": bt, "cancel_reason": reason})
		return err
	}
	if orderType == "charging" {
		_, err := db.SetCtx(ctx, "ev_charging_order", bson.M{"order_id": orderID, "order_type": 2}, bson.M{"order_type": 4, "cancel_time": bt, "cancel_reason": reason})
		return err
	}
	return nil
}

func activeLockDocCtx(ctx context.Context, db *store.DB, vehicleID int64) (bson.M, error) {
	docs, err := db.FindCtx(ctx, "ev_order_lock", bson.M{"vehicle_id": vehicleID, "status": 1}, bson.D{{Key: "id", Value: -1}}, 0, 5)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, doc := range docs {
		exp, has := store.TimeVal(doc, "expire_at")
		if has && exp.After(now) {
			return doc, nil
		}
	}
	return nil, nil
}

func ReleaseLockByOrder(db *store.DB, orderType string, orderID int64, reason string) error {
	now := time.Now().In(time.Local)
	docs, err := db.Find("ev_order_lock", bson.M{"order_type": orderType, "order_id": orderID, "status": 1}, nil, 0, 20)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		_, err := db.Set("ev_order_lock", bson.M{"id": store.Int64(doc, "id"), "status": 1}, bson.M{
			"status": 0, "release_reason": reason, "release_time": now,
		})
		if err != nil {
			return err
		}
		db.ClearPaySession(orderType, orderID)
	}
	return nil
}

func ReleaseLockByOrderLog(db *store.DB, orderType string, orderID int64, reason string) {
	if err := ReleaseLockByOrder(db, orderType, orderID, reason); err != nil {
		log.Printf("释放订单锁失败 type=%s id=%d: %v", orderType, orderID, err)
	}
}

func ReleaseExpiredLocks(db *store.DB) error {
	now := time.Now().In(time.Local)
	docs, err := db.Find("ev_order_lock", bson.M{"status": 1, "expire_at": bson.M{"$lte": now}}, nil, 0, 0)
	if err != nil {
		return err
	}
	bt := timefmt.Now()
	for _, doc := range docs {
		id := store.Int64(doc, "id")
		otype := store.Str(doc, "order_type")
		oid := store.Int64(doc, "order_id")
		_, _ = db.Set("ev_order_lock", bson.M{"id": id, "status": 1}, bson.M{"status": 0, "release_reason": "timeout", "release_time": now})
		db.ClearPaySession(otype, oid)
		_ = cancelLockOrderTx(db.Ctx(), db, otype, oid, "timeout", bt)
	}
	return cancelLockAnomalyOrders(db, now)
}

func cancelLockAnomalyOrders(db *store.DB, now time.Time) error {
	deadline := now.Add(-time.Duration(PayLockMinutes()) * time.Minute)
	bt := timefmt.Now()
	rides, err := db.Find("ev_ride_order", bson.M{"status": 2, "lock_anomaly": true, "end_time": bson.M{"$lt": deadline}}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, ride := range rides {
		rid := store.Int64(ride, "ride_id")
		n, _ := db.Count("ev_order_lock", bson.M{"order_type": "ride", "order_id": rid, "status": 1})
		if n > 0 {
			continue
		}
		_, _ = db.Set("ev_ride_order", bson.M{"ride_id": rid, "status": 2, "lock_anomaly": true}, bson.M{
			"status": 4, "cancel_time": bt, "cancel_reason": "timeout",
		})
	}
	charges, err := db.Find("ev_charging_order", bson.M{"order_type": 2, "lock_anomaly": true, "end_time": bson.M{"$lt": deadline}}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, order := range charges {
		oid := store.Int64(order, "order_id")
		n, _ := db.Count("ev_order_lock", bson.M{"order_type": "charging", "order_id": oid, "status": 1})
		if n > 0 {
			continue
		}
		_, _ = db.Set("ev_charging_order", bson.M{"order_id": oid, "order_type": 2, "lock_anomaly": true}, bson.M{
			"order_type": 4, "cancel_time": bt, "cancel_reason": "timeout",
		})
	}
	return nil
}

func ActiveLockForVehicle(db *store.DB, vehicleID int64) (lockID int64, expireAt time.Time, ok bool) {
	doc, err := activeLockDocCtx(db.Ctx(), db, vehicleID)
	if err != nil || doc == nil {
		return 0, time.Time{}, false
	}
	exp, has := store.TimeVal(doc, "expire_at")
	if !has {
		return 0, time.Time{}, false
	}
	return store.Int64(doc, "id"), exp, true
}

func HasActiveLock(db *store.DB, vehicleID int64) bool {
	_, exp, ok := ActiveLockForVehicle(db, vehicleID)
	return ok && exp.After(time.Now())
}

func HasActiveLockCtx(ctx context.Context, db *store.DB, vehicleID int64) bool {
	doc, err := activeLockDocCtx(ctx, db, vehicleID)
	return err == nil && doc != nil
}

func HasPendingOrder(db *store.DB, uid int64) bool {
	_ = ReleaseExpiredLocks(db)
	n, _ := db.Count("ev_ride_order", bson.M{"user_id": uid, "status": 2})
	if n > 0 {
		return true
	}
	n, _ = db.Count("ev_charging_order", bson.M{"user_id": uid, "order_type": 2})
	return n > 0
}

func LockFieldsForOrder(db *store.DB, orderType string, orderID int64) (locked bool, lockExpire string) {
	docs, err := db.Find("ev_order_lock", bson.M{"order_type": orderType, "order_id": orderID, "status": 1}, bson.D{{Key: "id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		return false, ""
	}
	exp, ok := store.TimeVal(docs[0], "expire_at")
	if !ok || !exp.After(time.Now()) {
		return false, ""
	}
	return true, timefmt.Format(exp)
}

func CancelPendingRide(db *store.DB, uid, rideID int64) error {
	now := timefmt.Now()
	n, err := db.Set("ev_ride_order", bson.M{"ride_id": rideID, "user_id": uid, "status": 2}, bson.M{"status": 4, "cancel_time": now, "cancel_reason": "user"})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoRows
	}
	return ReleaseLockByOrder(db, "ride", rideID, "cancelled")
}

func CancelPendingCharging(db *store.DB, uid, orderID int64) error {
	now := timefmt.Now()
	n, err := db.Set("ev_charging_order", bson.M{"order_id": orderID, "user_id": uid, "order_type": 2}, bson.M{"order_type": 4, "cancel_time": now, "cancel_reason": "user"})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoRows
	}
	return ReleaseLockByOrder(db, "charging", orderID, "cancelled")
}

func AdminReleaseLock(db *store.DB, lockID int64) error {
	now := time.Now().In(time.Local)
	doc, err := db.FindOne("ev_order_lock", bson.M{"id": lockID, "status": 1})
	if err != nil {
		return ErrNoRows
	}
	n, err := db.Set("ev_order_lock", bson.M{"id": lockID, "status": 1}, bson.M{"status": 0, "release_reason": "admin", "release_time": now})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoRows
	}
	bt := timefmt.Now()
	_ = cancelLockOrderTx(db.Ctx(), db, store.Str(doc, "order_type"), store.Int64(doc, "order_id"), "admin", bt)
	db.ClearPaySession(store.Str(doc, "order_type"), store.Int64(doc, "order_id"))
	return nil
}

func HasActiveMonthlyRent(db *store.DB, uid int64) (bool, int64) {
	now := time.Now().In(time.Local)
	docs, err := db.Find("ev_user_pass", bson.M{"user_id": uid, "kind": 2, "status": 1, "expire_time": bson.M{"$gt": now}}, bson.D{{Key: "expire_time", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 || !store.Has(docs[0], "vehicle_id") {
		return false, 0
	}
	return true, store.Int64(docs[0], "vehicle_id")
}

func HasActiveRideCard(db *store.DB, uid int64) bool {
	now := time.Now().In(time.Local)
	n, _ := db.Count("ev_user_pass", bson.M{"user_id": uid, "kind": 1, "status": 1, "remaining_count": bson.M{"$gt": 0}, "expire_time": bson.M{"$gt": now}})
	return n > 0
}
