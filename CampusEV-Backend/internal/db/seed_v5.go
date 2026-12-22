package db

import (
	"fmt"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func seedV5(db *store.DB) error {
	now := time.Now().In(time.Local)
	stations, _ := db.Find("ev_station", bson.M{}, nil, 0, 0)
	for _, st := range stations {
		name := store.Str(st, "station_name")
		if containsAny(name, "东门", "图书馆", "教学楼") {
			_, _ = db.Set("ev_station", bson.M{"station_id": store.Int64(st, "station_id")}, bson.M{"covered": 1})
		}
	}

	cabN, _ := db.Count("ev_swap_cabinet", bson.M{})
	if cabN == 0 {
		cabinets := []struct {
			no, name, addr string
			campus         int64
			stationName    string
			lon, lat       float64
		}{
			{"CAB-01", "东门换电柜", "福州市马尾区登龙路99号东门", 1, "阳光学院东门充电站", 119.449500, 26.005500},
			{"CAB-02", "图书馆换电柜", "福州市马尾区登龙路99号图书馆", 1, "图书馆充电站", 119.446500, 26.004500},
			{"CAB-03", "滨海教学楼换电柜", "福州市长乐区古槐镇金滨路999号", 2, "滨海教学楼充电站", 119.564500, 25.899500},
			{"CAB-04", "学生公寓换电柜", "福州市长乐区古槐镇学生公寓", 2, "学生公寓充电站", 119.562000, 25.897500},
		}
		for i, c := range cabinets {
			var sid any
			if st, err := db.FindOne("ev_station", bson.M{"station_name": c.stationName}); err == nil {
				sid = store.Int64(st, "station_id")
			}
			if err := insertID(db, "ev_swap_cabinet", "id", int64(i+1), bson.M{
				"cabinet_no": c.no, "name": c.name, "campus_id": c.campus, "station_id": sid,
				"address": c.addr, "longitude": c.lon, "latitude": c.lat, "status": 1, "create_time": now,
			}); err != nil {
				return err
			}
		}
	}

	cars, err := db.Find("ev_vehicle", bson.M{}, bson.D{{Key: "car_id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	for i, c := range cars {
		carID := store.Int64(c, "car_id")
		n, _ := db.Count("ev_battery", bson.M{"vehicle_id": carID})
		if n == 0 {
			soc := 28 + (i*7)%70
			id := nextSeedID(db, "ev_battery", "battery_id")
			if err := insertID(db, "ev_battery", "battery_id", id, bson.M{
				"battery_no": fmt.Sprintf("BAT-V-%d", carID), "capacity": store.Float(c, "battery_capacity"),
				"soc": soc, "health": 82 + (i % 18), "status": 2, "vehicle_id": carID, "station_id": nil, "cabinet_id": nil,
			}); err != nil {
				return err
			}
		}
		bats, _ := db.Find("ev_battery", bson.M{"vehicle_id": carID}, bson.D{{Key: "battery_id", Value: -1}}, 0, 1)
		soc := 80
		if len(bats) > 0 {
			soc = int(store.Int64(bats[0], "soc"))
		}
		_, _ = db.Set("ev_vehicle", bson.M{"car_id": carID}, bson.M{"health.battery_soc": soc})
	}

	cabs, err := db.Find("ev_swap_cabinet", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, c := range cabs {
		cabID := store.Int64(c, "id")
		ready, _ := db.Count("ev_battery", bson.M{"cabinet_id": cabID, "status": bson.M{"$in": []int{1, 3}}, "soc": bson.M{"$gte": 80}})
		need := 4 - int(ready)
		for i := 0; i < need; i++ {
			id := nextSeedID(db, "ev_battery", "battery_id")
			var station any
			if store.Has(c, "station_id") {
				station = store.Int64(c, "station_id")
			}
			if err := insertID(db, "ev_battery", "battery_id", id, bson.M{
				"battery_no": fmt.Sprintf("BAT-CAB-%d-%d-%d", cabID, time.Now().UnixNano()%10000, i),
				"capacity":   1.5, "soc": 88 + i*3, "health": 95, "status": 3,
				"station_id": station, "cabinet_id": cabID, "vehicle_id": nil,
			}); err != nil {
				return err
			}
		}
	}

	ratedN, _ := db.Count("ev_ride_order", bson.M{"brake_rating": bson.M{"$exists": true}})
	if ratedN == 0 {
		rides, _ := db.Find("ev_ride_order", bson.M{"status": 3}, bson.D{{Key: "ride_id", Value: 1}}, 0, 12)
		nextID := maxSubDocID(db, "ev_ride_order", "brake_rating")
		if m := maxSubDocID(db, "ev_maintenance_appointment", "brake_rating"); m > nextID {
			nextID = m
		}
		nextID++
		for i, ride := range rides {
			rid := store.Int64(ride, "ride_id")
			sub := bson.M{
				"id": nextID, "user_id": store.Int64(ride, "user_id"), "car_id": store.Int64(ride, "car_id"),
				"ride_id": rid, "score": 3 + i%3, "comment": "种子骑行刹车评价",
				"create_time": time.Now().Add(-time.Duration(i) * time.Hour),
			}
			if _, err := db.SetIfMissing("ev_ride_order", bson.M{"ride_id": rid}, "brake_rating", sub); err != nil {
				return err
			}
			nextID++
		}
	}

	today := biz.ShanghaiDate(now)
	weatherN, _ := db.Count("ev_weather", bson.M{"city": "福州", "weather_date": today})
	if weatherN == 0 {
		id := nextSeedID(db, "ev_weather", "id")
		_ = insertID(db, "ev_weather", "id", id, bson.M{
			"city": "福州", "weather_date": today, "weather": "小雨", "temperature": "16~22℃", "wind": "东北风3级", "humidity": "82%",
			"expire_at": weatherExpireOrZero(today),
		})
	}

	docs, _ := db.Find("ev_maintenance_appointment", bson.M{"user_id": int64(1), "status": bson.M{"$in": []int{0, 1}}, "total_price": bson.M{"$gt": 0}}, bson.D{{Key: "id", Value: 1}}, 0, 1)
	if len(docs) > 0 {
		_, _ = db.Set("ev_maintenance_appointment", bson.M{"id": store.Int64(docs[0], "id")}, bson.M{"status": 2})
	}

	biz.RecalcAllVehicleHealth(db)
	return syncCounters(db)
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		if len(p) > 0 && (len(s) >= len(p)) {
			for i := 0; i+len(p) <= len(s); i++ {
				if s[i:i+len(p)] == p {
					return true
				}
			}
		}
	}
	return false
}
