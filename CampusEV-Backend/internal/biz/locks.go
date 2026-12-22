package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"errors"
	"os"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/bson"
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

func LockVehicleForOrder(db *store.DB, uid, vehicleID int64, orderType string, orderID int64) error {
	now := time.Now().In(time.Local)
	exp := now.Add(time.Duration(PayLockMinutes()) * time.Minute)
	unlock, ok := db.VehicleLock(vehicleID, time.Duration(PayLockMinutes())*time.Minute)
	if !ok {
		return errors.New("车辆已被锁定")
	}
	_ = unlock
	_, err := db.InsertAutoForUser("ev_order_lock", "id", uid, bson.M{
		"user_id": uid, "vehicle_id": vehicleID, "order_type": orderType, "order_id": orderID,
		"locked_at": now, "expire_at": exp, "status": 1, "release_reason": "", "release_time": nil,
	})
	_ = db.SavePaySession(orderType, orderID, uid, 0, time.Duration(PayLockMinutes())*time.Minute)
	return err
}

func ReleaseLockByOrder(db *store.DB, orderType string, orderID int64, reason string) error {
	now := time.Now().In(time.Local)
	docs, err := db.Find("ev_order_lock", bson.M{"order_type": orderType, "order_id": orderID, "status": 1}, nil, 0, 20)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		_, _ = db.Set("ev_order_lock", bson.M{"id": store.Int64(doc, "id")}, bson.M{
			"status": 0, "release_reason": reason, "release_time": now,
		})
		db.ReleaseVehicleLock(store.Int64(doc, "vehicle_id"))
	}
	db.ClearPaySession(orderType, orderID)
	return nil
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
		db.ReleaseVehicleLock(store.Int64(doc, "vehicle_id"))
		db.ClearPaySession(otype, oid)
		if otype == "ride" {
			_, _ = db.Set("ev_ride_order", bson.M{"ride_id": oid, "status": 2}, bson.M{"status": 4, "cancel_time": bt, "cancel_reason": "timeout"})
		} else if otype == "charging" {
			_, _ = db.Set("ev_charging_order", bson.M{"order_id": oid, "order_type": 2}, bson.M{"order_type": 4, "cancel_time": bt, "cancel_reason": "timeout"})
		}
	}
	return nil
}

func ActiveLockForVehicle(db *store.DB, vehicleID int64) (lockID int64, expireAt time.Time, ok bool) {
	docs, err := db.Find("ev_order_lock", bson.M{"vehicle_id": vehicleID, "status": 1}, bson.D{{Key: "id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		return 0, time.Time{}, false
	}
	exp, has := store.TimeVal(docs[0], "expire_at")
	if !has {
		return 0, time.Time{}, false
	}
	return store.Int64(docs[0], "id"), exp, true
}

func HasActiveLock(db *store.DB, vehicleID int64) bool {
	_, exp, ok := ActiveLockForVehicle(db, vehicleID)
	return ok && exp.After(time.Now())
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
	if !ok {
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
	db.ReleaseVehicleLock(store.Int64(doc, "vehicle_id"))
	bt := timefmt.Now()
	otype := store.Str(doc, "order_type")
	oid := store.Int64(doc, "order_id")
	if otype == "ride" {
		_, _ = db.Set("ev_ride_order", bson.M{"ride_id": oid, "status": 2}, bson.M{"status": 4, "cancel_time": bt, "cancel_reason": "admin"})
	} else if otype == "charging" {
		_, _ = db.Set("ev_charging_order", bson.M{"order_id": oid, "order_type": 2}, bson.M{"order_type": 4, "cancel_time": bt, "cancel_reason": "admin"})
	}
	db.ClearPaySession(otype, oid)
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
