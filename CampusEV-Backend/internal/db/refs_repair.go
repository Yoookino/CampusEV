package db

import (
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

// repairRefs 在文档模型 v6 中不再需要修复独立刹车评分集合（评分已嵌入订单）；
// 这里只补齐骑行订单缺失的关联快照，保证读路径与审计一致。
func repairRefs(db *store.DB) error {
	users := findByKey(db, "sys_user", "user_id")
	cars := findByKey(db, "ev_vehicle", "car_id")
	campuses := findByKey(db, "ev_campus", "id")
	stations := findByKey(db, "ev_station", "station_id")
	rides, err := db.Find("ev_ride_order", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, r := range rides {
		rid := store.Int64(r, "ride_id")
		uid := store.Int64(r, "user_id")
		cid := store.Int64(r, "car_id")
		campusID := store.Int64(r, "campus_id")
		sid := store.Int64(r, "start_station_id")
		eid := store.Int64(r, "end_station_id")
		var startSnap, endSnap any
		if sid > 0 && stations[sid] != nil {
			startSnap = snapStationBrief(stations[sid])
		}
		if eid > 0 && stations[eid] != nil {
			endSnap = snapStationBrief(stations[eid])
		}
		fields := bson.M{
			"user":          snapUser(users[uid]),
			"car":           snapCarRide(cars[cid]),
			"campus":        snapCampus(campuses[campusID]),
			"start_station": startSnap,
			"end_station":   endSnap,
		}
		if err := setMissingFields(db, "ev_ride_order", bson.M{"ride_id": rid}, r, fields); err != nil {
			return err
		}
	}
	return nil
}
