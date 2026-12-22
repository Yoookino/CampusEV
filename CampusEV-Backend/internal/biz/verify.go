package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"database/sql"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func ProcessAllPendingAutoReviews(db *store.DB) {
	now := time.Now().In(time.Local)
	cut := now.Add(-10 * time.Second)
	_, _ = db.SetMany("sys_user", bson.M{"realname.status": 0, "realname.create_time": bson.M{"$lte": cut}}, bson.M{
		"realname.status": 1, "realname.reviewer": "自动审核", "realname.reviewed_at": now, "realname.update_time": now,
	})
	_, _ = db.SetMany("sys_user", bson.M{"driver_license.status": 0, "driver_license.create_time": bson.M{"$lte": cut}}, bson.M{
		"driver_license.status": 1, "driver_license.reviewer": "自动审核", "driver_license.reviewed_at": now, "driver_license.update_time": now,
	})
	_, _ = db.SetMany("ev_rfid_pass", bson.M{"status": 0, "create_time": bson.M{"$lte": cut}}, bson.M{"status": 1, "issued_at": now, "update_time": now})
}

func ProcessPendingAutoReviews(db *store.DB, uid int64) {
	now := time.Now().In(time.Local)
	today := LocalDay(now)
	user, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err == nil {
		if rn := store.Sub(user, "realname"); rn != nil && store.Int64(rn, "status") == 0 {
			if ct, ok := store.TimeVal(rn, "create_time"); ok && now.Sub(ct) >= 10*time.Second {
				_, _ = db.Set("sys_user", bson.M{"user_id": uid, "realname.id": store.Int64(rn, "id"), "realname.status": 0}, bson.M{
					"realname.status": 1, "realname.reviewer": "自动审核", "realname.reviewed_at": now, "realname.update_time": now,
				})
			}
		}
		dl := store.Sub(user, "driver_license")
		if dl != nil {
			status := store.Int64(dl, "status")
			if status == 0 {
				if ct, ok := store.TimeVal(dl, "create_time"); ok && now.Sub(ct) >= 10*time.Second {
					n, _ := db.Set("sys_user", bson.M{"user_id": uid, "driver_license.id": store.Int64(dl, "id"), "driver_license.status": 0}, bson.M{
						"driver_license.status": 1, "driver_license.reviewer": "自动审核", "driver_license.reviewed_at": now, "driver_license.update_time": now,
					})
					if n > 0 {
						status = 1
					}
				}
			}
			if status == 1 {
				if until, ok := store.TimeVal(dl, "valid_until"); ok && until.Before(today) {
					_, _ = db.Set("sys_user", bson.M{"user_id": uid, "driver_license.id": store.Int64(dl, "id"), "driver_license.status": 1}, bson.M{
						"driver_license.status": 3, "driver_license.update_time": now,
					})
				}
			}
		}
	}
	passes, _ := db.Find("ev_rfid_pass", bson.M{"user_id": uid, "status": 0}, nil, 0, 0)
	for _, doc := range passes {
		if ct, ok := store.TimeVal(doc, "create_time"); ok && now.Sub(ct) >= 10*time.Second {
			_, _ = db.Set("ev_rfid_pass", bson.M{"id": store.Int64(doc, "id")}, bson.M{"status": 1, "issued_at": now, "update_time": now})
		}
	}
}

func RealNameAPIStatus(db *store.DB, uid int64) int {
	ProcessPendingAutoReviews(db, uid)
	doc, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return 0
	}
	rn := store.Sub(doc, "realname")
	if rn == nil {
		return 0
	}
	switch store.Int64(rn, "status") {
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

func LicenseAPIStatus(db *store.DB, uid int64) int {
	ProcessPendingAutoReviews(db, uid)
	doc, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return 0
	}
	dl := store.Sub(doc, "driver_license")
	if dl == nil {
		return 0
	}
	switch store.Int64(dl, "status") {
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

func RealNamePassed(db *store.DB, uid int64) bool {
	return RealNameAPIStatus(db, uid) == 2
}

func MaskIDNumber(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 8 {
		return s
	}
	return s[:3] + strings.Repeat("*", len(s)-7) + s[len(s)-4:]
}

func EnsureUserCampus(db *store.DB, uid int64) (schoolID, campusID int64, campusName string, err error) {
	user, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return 0, 0, "", err
	}
	schoolID = store.Int64(user, "school_id")
	campusID = store.Int64(user, "campus_id")
	campusName = store.SubStr(user, "campus", "name")
	if campusName == "" {
		if campus, e := db.FindOne("ev_campus", bson.M{"id": campusID}); e == nil {
			campusName = store.Str(campus, "name")
		}
	}
	return
}

func IsVehicleRentedByOther(db *store.DB, carID, uid int64, now time.Time) bool {
	doc, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return false
	}
	return vehicleRentedByOtherDoc(doc, uid, now)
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

func vehicleRentedByOtherDoc(doc bson.M, uid int64, now time.Time) bool {
	if !store.Has(doc, "rent_user_id") {
		return false
	}
	exp, ok := store.TimeVal(doc, "rent_expire_time")
	if !ok {
		return false
	}
	return exp.After(now) && store.Int64(doc, "rent_user_id") != uid
}

func UserEffectiveMonthlyRent(db *store.DB, uid, carID int64, now time.Time) bool {
	doc, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil || !store.Has(doc, "rent_user_id") {
		return false
	}
	exp, ok := store.TimeVal(doc, "rent_expire_time")
	return ok && store.Int64(doc, "rent_user_id") == uid && exp.After(now)
}

func UserCanChargeVehicle(db *store.DB, carID, uid int64, now time.Time) bool {
	doc, err := db.FindOne("ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return false
	}
	if store.Int64(doc, "plate_nature") == 2 && store.Has(doc, "owner_user_id") && store.Int64(doc, "owner_user_id") == uid {
		return true
	}
	return UserEffectiveMonthlyRent(db, uid, carID, now)
}

func SelectBestPass(db *store.DB, uid int64, now time.Time) (passID int64, ok bool) {
	docs, err := db.Find("ev_user_pass", bson.M{
		"user_id": uid, "kind": 1, "status": 1, "remaining_count": bson.M{"$gt": 0}, "expire_time": bson.M{"$gt": now},
	}, bson.D{{Key: "expire_time", Value: 1}}, 0, 1)
	if err != nil || len(docs) == 0 {
		return 0, false
	}
	return store.Int64(docs[0], "id"), true
}

func ExpireLazyUserPasses(db *store.DB, uid int64, now time.Time) {
	_, _ = db.SetMany("ev_user_pass", bson.M{"user_id": uid, "status": 1, "expire_time": bson.M{"$lt": now}}, bson.M{"status": 3})
}

func GenTxnTime() time.Time {
	return timefmt.Now()
}

func NullInt(doc bson.M, key string) sql.NullInt64 {
	if !store.Has(doc, key) {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: store.Int64(doc, key), Valid: true}
}

func NullTime(doc bson.M, key string) sql.NullTime {
	t, ok := store.TimeVal(doc, key)
	if !ok {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}
