package db

import (
	"campus-ev/internal/store"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func Migrate(db *store.DB) error {
	if err := ensureCollections(db); err != nil {
		return err
	}
	if err := ensureValidators(db); err != nil {
		return err
	}
	if err := ensureIndexes(db); err != nil {
		return err
	}
	return EnsureV5(db)
}

var collections = []string{
	"counters", "ev_schema_flag",
	"ev_school", "ev_campus", "sys_user", "ev_admin", "ev_station", "ev_pile", "ev_vehicle",
	"ev_swap_cabinet", "ev_battery", "ev_battery_swap", "ev_brake_rating", "ev_charging_order",
	"ev_ride_order", "ev_wallet", "ev_wallet_txn", "ev_pass_product", "ev_user_pass", "ev_pass_usage",
	"ev_credit_account", "ev_credit_log", "ev_credit_rule", "ev_learning_video", "ev_learning_record",
	"ev_realname", "ev_driver_license", "ev_rfid_pass", "ev_private_vehicle", "ev_rfid_access_log",
	"ev_speed_period", "ev_car_mileage", "ev_maintenance_station", "ev_maintenance_plan",
	"ev_maintenance_appointment", "ev_tire_pressure", "ev_weather", "ev_city", "ev_sms_code",
	"ev_home_pile", "ev_home_pile_share", "ev_order_lock", "ev_fault_report",
}

func ensureCollections(db *store.DB) error {
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, name := range collections {
		if have[name] {
			continue
		}
		if err := db.MDB.CreateCollection(db.Ctx(), name); err != nil {
			return err
		}
	}
	return nil
}

func num(min, max float64) bson.M {
	p := bson.M{"bsonType": bson.A{"int", "long", "double", "decimal"}, "minimum": min}
	if max > min {
		p["maximum"] = max
	}
	return p
}

func ensureValidators(db *store.DB) error {
	rules := map[string]bson.M{
		"ev_wallet": {
			"bsonType": "object",
			"required": bson.A{"user_id", "balance"},
			"properties": bson.M{
				"user_id": bson.M{"bsonType": bson.A{"int", "long", "double"}},
				"balance": num(0, -1),
			},
		},
		"ev_credit_account": {
			"bsonType": "object",
			"required": bson.A{"user_id", "score"},
			"properties": bson.M{"score": num(0, 100)},
		},
		"ev_brake_rating": {
			"bsonType": "object",
			"required": bson.A{"ride_id", "score"},
			"properties": bson.M{"score": num(1, 5)},
		},
		"ev_charging_order": {
			"bsonType": "object",
			"required": bson.A{"order_no", "user_id", "order_type"},
			"properties": bson.M{"order_type": num(1, 4)},
		},
		"ev_ride_order": {
			"bsonType": "object",
			"required": bson.A{"ride_no", "user_id", "status"},
			"properties": bson.M{"status": num(1, 4)},
		},
		"ev_fault_report": {
			"bsonType": "object",
			"required": bson.A{"report_no", "fault_type", "status"},
			"properties": bson.M{
				"status":     num(0, 3),
				"fault_type": num(1, 6),
			},
		},
		"ev_rfid_pass": {
			"bsonType": "object",
			"required": bson.A{"pass_no", "status"},
			"properties": bson.M{"status": num(0, 3)},
		},
		"ev_user_pass": {
			"bsonType": "object",
			"required": bson.A{"user_id", "remaining_count"},
			"properties": bson.M{
				"kind":            num(1, 2),
				"remaining_count": num(0, -1),
			},
		},
		"sys_user": {
			"bsonType": "object",
			"required": bson.A{"phonenumber"},
			"properties": bson.M{"phonenumber": bson.M{"bsonType": "string", "minLength": 11}},
		},
		"ev_vehicle": {
			"bsonType": "object",
			"required": bson.A{"license_tag", "plate_nature"},
			"properties": bson.M{
				"plate_nature":       num(1, 2),
				"monthly_rent_price": num(0, -1),
			},
		},
		"ev_order_lock": {
			"bsonType": "object",
			"required": bson.A{"status"},
			"properties": bson.M{"status": num(0, 1)},
		},
		"ev_pass_product": {
			"bsonType": "object",
			"required": bson.A{"count", "valid_days", "price"},
			"properties": bson.M{
				"count":      num(1, -1),
				"valid_days": num(1, -1),
				"price":      num(0, -1),
			},
		},
		"ev_realname": {
			"bsonType": "object",
			"required": bson.A{"user_id", "id_type"},
			"properties": bson.M{"id_type": num(1, 2)},
		},
		"ev_driver_license": {
			"bsonType": "object",
			"properties": bson.M{"status": num(0, 3)},
		},
	}
	for coll, schema := range rules {
		cmd := bson.D{
			{Key: "collMod", Value: coll},
			{Key: "validator", Value: bson.M{"$jsonSchema": schema}},
			{Key: "validationLevel", Value: "strict"},
			{Key: "validationAction", Value: "error"},
		}
		if err := db.MDB.RunCommand(db.Ctx(), cmd).Err(); err != nil {
			return fmt.Errorf("validator %s: %w", coll, err)
		}
	}
	return nil
}

type idx struct {
	coll   string
	keys   bson.D
	unique bool
	name   string
}

func ensureIndexes(db *store.DB) error {
	specs := []idx{
		{"ev_school", bson.D{{Key: "code", Value: 1}}, true, "uk_school_code"},
		{"sys_user", bson.D{{Key: "phonenumber", Value: 1}}, true, "uk_phone"},
		{"sys_user", bson.D{{Key: "user_name", Value: 1}}, false, "idx_user_name"},
		{"ev_admin", bson.D{{Key: "username", Value: 1}}, true, "uk_username"},
		{"ev_station", bson.D{{Key: "campus_id", Value: 1}}, false, "idx_campus"},
		{"ev_pile", bson.D{{Key: "station_id", Value: 1}}, false, "idx_station"},
		{"ev_pile", bson.D{{Key: "pile_state", Value: 1}}, false, "idx_state"},
		{"ev_vehicle", bson.D{{Key: "status", Value: 1}}, false, "idx_status"},
		{"ev_vehicle", bson.D{{Key: "campus_id", Value: 1}}, false, "idx_campus"},
		{"ev_vehicle", bson.D{{Key: "license_tag", Value: 1}}, false, "idx_plate"},
		{"ev_swap_cabinet", bson.D{{Key: "cabinet_no", Value: 1}}, true, "uk_cabinet_no"},
		{"ev_battery", bson.D{{Key: "battery_no", Value: 1}}, true, "uk_battery_no"},
		{"ev_battery", bson.D{{Key: "vehicle_id", Value: 1}}, false, "idx_vehicle"},
		{"ev_battery", bson.D{{Key: "cabinet_id", Value: 1}}, false, "idx_cabinet"},
		{"ev_brake_rating", bson.D{{Key: "ride_id", Value: 1}}, true, "uk_ride"},
		{"ev_charging_order", bson.D{{Key: "order_no", Value: 1}}, true, "uk_order_no"},
		{"ev_charging_order", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: -1}}, false, "idx_user_time"},
		{"ev_ride_order", bson.D{{Key: "ride_no", Value: 1}}, true, "uk_ride_no"},
		{"ev_ride_order", bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_status"},
		{"ev_wallet", bson.D{{Key: "user_id", Value: 1}}, true, "uk_wallet_user"},
		{"ev_wallet_txn", bson.D{{Key: "txn_no", Value: 1}}, true, "uk_txn_no"},
		{"ev_wallet_txn", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: -1}}, false, "idx_user_time"},
		{"ev_credit_rule", bson.D{{Key: "code", Value: 1}}, true, "uk_code"},
		{"ev_learning_record", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: 1}}, false, "idx_user_time"},
		{"ev_realname", bson.D{{Key: "user_id", Value: 1}}, true, "uk_user"},
		{"ev_rfid_pass", bson.D{{Key: "pass_no", Value: 1}}, true, "uk_pass_no"},
		{"ev_private_vehicle", bson.D{{Key: "rfid_pass_id", Value: 1}}, true, "uk_rfid"},
		{"ev_weather", bson.D{{Key: "city", Value: 1}, {Key: "weather_date", Value: 1}}, false, "idx_city_date"},
		{"ev_sms_code", bson.D{{Key: "phone", Value: 1}, {Key: "expire_time", Value: -1}}, false, "idx_phone"},
		{"ev_order_lock", bson.D{{Key: "vehicle_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_vehicle_status"},
		{"ev_order_lock", bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_status"},
		{"ev_order_lock", bson.D{{Key: "status", Value: 1}, {Key: "expire_at", Value: 1}}, false, "idx_status_expire"},
		{"ev_fault_report", bson.D{{Key: "report_no", Value: 1}}, true, "uk_report_no"},
		{"ev_fault_report", bson.D{{Key: "status", Value: 1}}, false, "idx_status"},
		{"ev_car_mileage", bson.D{{Key: "car_id", Value: 1}, {Key: "record_month", Value: 1}}, false, "idx_car_month"},
		{"ev_user_pass", bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_status"},
	}
	for _, s := range specs {
		opt := options.Index().SetName(s.name)
		if s.unique {
			opt.SetUnique(true)
		}
		_, err := db.C(s.coll).Indexes().CreateOne(db.Ctx(), mongo.IndexModel{Keys: s.keys, Options: opt})
		if err != nil {
			return fmt.Errorf("index %s.%s: %w", s.coll, s.name, err)
		}
	}
	return nil
}
