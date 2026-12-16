package db

import (
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func EnsureV5(db *store.DB) error {
	if err := migrateMaintStatusV5(db); err != nil {
		return err
	}
	return backfillVehicleLocations(db)
}

func backfillVehicleLocations(db *store.DB) error {
	cars, err := db.Find("ev_vehicle", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, car := range cars {
		if store.Float(car, "longitude") != 0 || store.Float(car, "latitude") != 0 {
			continue
		}
		lon, lat := 119.447887, 26.005046
		if store.Has(car, "current_station_id") {
			if st, err := db.FindOne("ev_station", bson.M{"station_id": store.Int64(car, "current_station_id")}); err == nil {
				lon, lat = store.Float(st, "longitude"), store.Float(st, "latitude")
			}
		} else if campus, err := db.FindOne("ev_campus", bson.M{"id": store.Int64(car, "campus_id")}); err == nil {
			lon, lat = store.Float(campus, "longitude"), store.Float(campus, "latitude")
			carID := store.Int64(car, "car_id")
			lon += float64(int(carID%5)-2) * 0.00042
			lat += float64(int(carID%7)-3) * 0.00031
		}
		_, _ = db.Set("ev_vehicle", bson.M{"car_id": store.Int64(car, "car_id")}, bson.M{"longitude": lon, "latitude": lat})
	}
	return nil
}

func migrateMaintStatusV5(db *store.DB) error {
	if doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "maint_status_v5"}); err == nil && store.Str(doc, "v") == "1" {
		return nil
	}
	_, _ = db.SetMany("ev_maintenance_appointment", bson.M{"status": 3}, bson.M{"status": 4})
	_, _ = db.SetMany("ev_maintenance_appointment", bson.M{"status": 2}, bson.M{"status": 3})
	_, _ = db.SetMany("ev_maintenance_appointment", bson.M{"status": 0, "total_price": bson.M{"$gt": 0}}, bson.M{"status": 2})
	if db.Exists("ev_schema_flag", bson.M{"k": "maint_status_v5"}) {
		_, err := db.Set("ev_schema_flag", bson.M{"k": "maint_status_v5"}, bson.M{"v": "1"})
		return err
	}
	return db.Insert("ev_schema_flag", bson.M{"_id": "maint_status_v5", "k": "maint_status_v5", "v": "1"})
}
