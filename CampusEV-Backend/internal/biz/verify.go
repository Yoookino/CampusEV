package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
	"strings"
	"time"
)

// ProcessAllPendingAutoReviews 后台列表前调用，处理全库待审记录（≥10 秒自动通过）
func ProcessAllPendingAutoReviews(db *sql.DB) {
	now := time.Now().In(time.Local)
	_, _ = db.Exec(`UPDATE ev_realname SET status=1, reviewer='自动审核', reviewed_at=?, update_time=? WHERE status=0 AND create_time<=?`,
		now, now, now.Add(-10*time.Second))
	_, _ = db.Exec(`UPDATE ev_driver_license SET status=1, reviewer='自动审核', reviewed_at=?, update_time=? WHERE status=0 AND create_time<=?`,
		now, now, now.Add(-10*time.Second))
	_, _ = db.Exec(`UPDATE ev_rfid_pass SET status=1, issued_at=?, update_time=? WHERE status=0 AND create_time<=?`,
		now, now, now.Add(-10*time.Second))
}

func ProcessPendingAutoReviews(db *sql.DB, uid int64) {
	now := time.Now().In(time.Local)
	var ct time.Time
	var id int64
	err := db.QueryRow(`SELECT id, create_time FROM ev_realname WHERE user_id=? AND status=0`, uid).Scan(&id, &ct)
	if err == nil && now.Sub(ct) >= 10*time.Second {
		_, _ = db.Exec(`UPDATE ev_realname SET status=1, reviewer='自动审核', reviewed_at=?, update_time=? WHERE id=?`, now, now, id)
	}
	var lid int64
	var lct time.Time
	err = db.QueryRow(`SELECT id, create_time FROM ev_driver_license WHERE user_id=? AND status=0 ORDER BY id DESC LIMIT 1`, uid).Scan(&lid, &lct)
	if err == nil && now.Sub(lct) >= 10*time.Second {
		_, _ = db.Exec(`UPDATE ev_driver_license SET status=1, reviewer='自动审核', reviewed_at=?, update_time=? WHERE id=?`, now, now, lid)
	}
	rows, _ := db.Query(`SELECT id, create_time FROM ev_rfid_pass WHERE user_id=? AND status=0`, uid)
	for rows.Next() {
		var pid int64
		var pct time.Time
		_ = rows.Scan(&pid, &pct)
		if now.Sub(pct) >= 10*time.Second {
			_, _ = db.Exec(`UPDATE ev_rfid_pass SET status=1, issued_at=?, update_time=? WHERE id=?`, now, now, pid)
		}
	}
	_ = rows.Close()
	// 驾照过期
	_, _ = db.Exec(`UPDATE ev_driver_license SET status=3, update_time=? WHERE user_id=? AND status=1 AND valid_until IS NOT NULL AND valid_until < CURDATE()`, now, uid)
}

func RealNameAPIStatus(db *sql.DB, uid int64) int {
	ProcessPendingAutoReviews(db, uid)
	var status int
	err := db.QueryRow(`SELECT status FROM ev_realname WHERE user_id=?`, uid).Scan(&status)
	if err == sql.ErrNoRows {
		return 0
	}
	if err != nil {
		return 0
	}
	switch status {
	case 0:
		return 1
	case 1:
		return 2
	case 2:
		return 3
	default:
		return 0
	}
}

func LicenseAPIStatus(db *sql.DB, uid int64) int {
	ProcessPendingAutoReviews(db, uid)
	var status int
	err := db.QueryRow(`SELECT status FROM ev_driver_license WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).Scan(&status)
	if err == sql.ErrNoRows {
		return 0
	}
	if err != nil {
		return 0
	}
	switch status {
	case 0:
		return 1
	case 1:
		return 2
	case 2:
		return 3
	case 3:
		return 4
	default:
		return 0
	}
}

func RealNamePassed(db *sql.DB, uid int64) bool {
	return RealNameAPIStatus(db, uid) == 2
}

func MaskIDNumber(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 8 {
		return s
	}
	return s[:3] + strings.Repeat("*", len(s)-7) + s[len(s)-4:]
}

func EnsureUserCampus(db *sql.DB, uid int64) (schoolID, campusID int64, campusName string, err error) {
	err = db.QueryRow(`SELECT u.school_id, u.campus_id, COALESCE(c.name,'') FROM sys_user u LEFT JOIN ev_campus c ON u.campus_id=c.id WHERE u.user_id=?`, uid).
		Scan(&schoolID, &campusID, &campusName)
	return
}

func IsVehicleRentedByOther(db *sql.DB, carID, uid int64, now time.Time) bool {
	var rentUID sql.NullInt64
	var exp sql.NullTime
	_ = db.QueryRow(`SELECT rent_user_id, rent_expire_time FROM ev_vehicle WHERE car_id=?`, carID).Scan(&rentUID, &exp)
	return VehicleRentedByOther(rentUID, exp, uid, now)
}

func VehicleRentedByOther(rentUID sql.NullInt64, exp sql.NullTime, uid int64, now time.Time) bool {
	if !rentUID.Valid || !exp.Valid {
		return false
	}
	return exp.Time.After(now) && rentUID.Int64 != uid
}

func VehicleCurrentlyRented(rentUID sql.NullInt64, exp sql.NullTime, now time.Time) bool {
	return rentUID.Valid && exp.Valid && exp.Time.After(now)
}

func UserEffectiveMonthlyRent(db *sql.DB, uid, carID int64, now time.Time) bool {
	var rentUID sql.NullInt64
	var exp sql.NullTime
	_ = db.QueryRow(`SELECT rent_user_id, rent_expire_time FROM ev_vehicle WHERE car_id=?`, carID).Scan(&rentUID, &exp)
	return rentUID.Valid && rentUID.Int64 == uid && exp.Valid && exp.Time.After(now)
}

// UserCanChargeVehicle 充电只允许本人私人车辆，或本人仍在租期内的月租车辆。
// 扫码骑行、月卡用户不能用共享车或他人车辆充电。
func UserCanChargeVehicle(db *sql.DB, carID, uid int64, now time.Time) bool {
	var nature int
	var owner, rentUID sql.NullInt64
	var exp sql.NullTime
	err := db.QueryRow(`SELECT plate_nature, owner_user_id, rent_user_id, rent_expire_time FROM ev_vehicle WHERE car_id=?`, carID).
		Scan(&nature, &owner, &rentUID, &exp)
	if err != nil {
		return false
	}
	if nature == 2 && owner.Valid && owner.Int64 == uid {
		return true
	}
	return rentUID.Valid && rentUID.Int64 == uid && exp.Valid && exp.Time.After(now)
}

func SelectBestPass(db *sql.DB, uid int64, now time.Time) (passID int64, ok bool) {
	var id int64
	err := db.QueryRow(`SELECT id FROM ev_user_pass WHERE user_id=? AND kind=1 AND status=1 AND remaining_count>0 AND expire_time>? ORDER BY expire_time ASC LIMIT 1`,
		uid, now).Scan(&id)
	return id, err == nil
}

func ExpireLazyUserPasses(db *sql.DB, uid int64, now time.Time) {
	_, _ = db.Exec(`UPDATE ev_user_pass SET status=3 WHERE user_id=? AND status=1 AND expire_time<?`, uid, now)
}

func GenTxnTime() time.Time {
	return timefmt.Now()
}
