package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"os"
	"strconv"
	"time"
)

func PayLockMinutes() int {
	n := 30
	if v := os.Getenv("EV_PAY_LOCK_MINUTES"); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	return n
}

func LockVehicleForOrder(db *sql.DB, uid, vehicleID int64, orderType string, orderID int64) error {
	now := time.Now().In(time.Local)
	exp := now.Add(time.Duration(PayLockMinutes()) * time.Minute)
	_, err := db.Exec(`INSERT INTO ev_order_lock (user_id,vehicle_id,order_type,order_id,locked_at,expire_at,status) VALUES (?,?,?,?,?,?,1)`,
		uid, vehicleID, orderType, orderID, now, exp)
	return err
}

func ReleaseLockByOrder(db *sql.DB, orderType string, orderID int64, reason string) error {
	now := time.Now().In(time.Local)
	_, err := db.Exec(`UPDATE ev_order_lock SET status=0, release_reason=?, release_time=? WHERE order_type=? AND order_id=? AND status=1`,
		reason, now, orderType, orderID)
	return err
}

func ReleaseExpiredLocks(db *sql.DB) error {
	now := time.Now().In(time.Local)
	rows, err := db.Query(`SELECT id, order_type, order_id FROM ev_order_lock WHERE status=1 AND expire_at<=?`, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var otype string
		var oid int64
		if err := rows.Scan(&id, &otype, &oid); err != nil {
			continue
		}
		_, _ = db.Exec(`UPDATE ev_order_lock SET status=0, release_reason='timeout', release_time=? WHERE id=? AND status=1`, now, id)
		bt := timefmt.Now()
		if otype == "ride" {
			res, _ := db.Exec(`UPDATE ev_ride_order SET status=4, cancel_time=?, cancel_reason='timeout' WHERE ride_id=? AND status=2`, bt, oid)
			if n, _ := res.RowsAffected(); n > 0 {
				continue
			}
		} else if otype == "charging" {
			_, _ = db.Exec(`UPDATE ev_charging_order SET order_type=4, cancel_time=?, cancel_reason='timeout' WHERE order_id=? AND order_type=2`, bt, oid)
		}
	}
	return nil
}

func ActiveLockForVehicle(db *sql.DB, vehicleID int64) (lockID int64, expireAt time.Time, ok bool) {
	var exp time.Time
	err := db.QueryRow(`SELECT id, expire_at FROM ev_order_lock WHERE vehicle_id=? AND status=1 ORDER BY id DESC LIMIT 1`, vehicleID).
		Scan(&lockID, &exp)
	if err != nil {
		return 0, time.Time{}, false
	}
	return lockID, exp, true
}

func HasActiveLock(db *sql.DB, vehicleID int64) bool {
	_, exp, ok := ActiveLockForVehicle(db, vehicleID)
	return ok && exp.After(time.Now())
}

func HasPendingOrder(db *sql.DB, uid int64) bool {
	_ = ReleaseExpiredLocks(db)
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_ride_order WHERE user_id=? AND status=2`, uid).Scan(&n)
	if n > 0 {
		return true
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE user_id=? AND order_type=2`, uid).Scan(&n)
	return n > 0
}

func LockFieldsForOrder(db *sql.DB, orderType string, orderID int64) (locked bool, lockExpire string) {
	var exp time.Time
	err := db.QueryRow(`SELECT expire_at FROM ev_order_lock WHERE order_type=? AND order_id=? AND status=1 ORDER BY id DESC LIMIT 1`, orderType, orderID).Scan(&exp)
	if err != nil {
		return false, ""
	}
	return true, timefmt.Format(exp)
}

func CancelPendingRide(db *sql.DB, uid, rideID int64) error {
	now := timefmt.Now()
	res, err := db.Exec(`UPDATE ev_ride_order SET status=4, cancel_time=?, cancel_reason='user' WHERE ride_id=? AND user_id=? AND status=2`, now, rideID, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return ReleaseLockByOrder(db, "ride", rideID, "cancelled")
}

func CancelPendingCharging(db *sql.DB, uid, orderID int64) error {
	now := timefmt.Now()
	res, err := db.Exec(`UPDATE ev_charging_order SET order_type=4, cancel_time=?, cancel_reason='user' WHERE order_id=? AND user_id=? AND order_type=2`, now, orderID, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return ReleaseLockByOrder(db, "charging", orderID, "cancelled")
}

func AdminReleaseLock(db *sql.DB, lockID int64) error {
	now := time.Now().In(time.Local)
	var otype string
	var oid int64
	err := db.QueryRow(`SELECT order_type, order_id FROM ev_order_lock WHERE id=? AND status=1`, lockID).Scan(&otype, &oid)
	if err != nil {
		return err
	}
	res, err := db.Exec(`UPDATE ev_order_lock SET status=0, release_reason='admin', release_time=? WHERE id=? AND status=1`, now, lockID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	bt := timefmt.Now()
	if otype == "ride" {
		_, _ = db.Exec(`UPDATE ev_ride_order SET status=4, cancel_time=?, cancel_reason='admin' WHERE ride_id=? AND status=2`, bt, oid)
	} else if otype == "charging" {
		_, _ = db.Exec(`UPDATE ev_charging_order SET order_type=4, cancel_time=?, cancel_reason='admin' WHERE order_id=? AND order_type=2`, bt, oid)
	}
	return nil
}

func HasActiveMonthlyRent(db *sql.DB, uid int64) (bool, int64) {
	now := time.Now().In(time.Local)
	var vid sql.NullInt64
	err := db.QueryRow(`SELECT vehicle_id FROM ev_user_pass WHERE user_id=? AND kind=2 AND status=1 AND expire_time>? ORDER BY expire_time DESC LIMIT 1`,
		uid, now).Scan(&vid)
	if err != nil || !vid.Valid {
		return false, 0
	}
	return true, vid.Int64
}

func HasActiveRideCard(db *sql.DB, uid int64) bool {
	now := time.Now().In(time.Local)
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_user_pass WHERE user_id=? AND kind=1 AND status=1 AND remaining_count>0 AND expire_time>?`, uid, now).Scan(&n)
	return n > 0
}
