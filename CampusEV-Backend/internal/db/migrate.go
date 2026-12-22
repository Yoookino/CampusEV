package db

import (
	"campus-ev/internal/store"
	"errors"
	"fmt"
	"strings"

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
	if err := EnsureDocModelV6(db); err != nil {
		return err
	}
	// 旧库迁移出 piles 后再确保多键唯一索引已创建（幂等）。
	if err := ensureIndexes(db); err != nil {
		return err
	}
	return EnsureV5(db)
}

var collections = []string{
	"counters", "ev_schema_flag", "ev_config",
	"ev_school", "ev_campus", "sys_user", "ev_admin", "ev_station", "ev_vehicle",
	"ev_swap_cabinet", "ev_battery", "ev_battery_swap", "ev_charging_order",
	"ev_ride_order", "ev_wallet_txn", "ev_pass_product", "ev_user_pass",
	"ev_credit_log", "ev_credit_rule", "ev_learning_video", "ev_learning_record",
	"ev_rfid_pass", "ev_rfid_access_log", "ev_car_mileage", "ev_maintenance_station",
	"ev_maintenance_appointment", "ev_tire_pressure", "ev_weather", "ev_city",
	"ev_sms_code", "ev_home_pile", "ev_order_lock", "ev_order_lock_anomaly", "ev_fault_report",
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

func obj(props bson.M) bson.M {
	return bson.M{"bsonType": "object", "properties": props}
}

func ensureValidators(db *store.DB) error {
	rules := map[string]bson.M{
		"sys_user": {
			"bsonType": "object",
			"required": bson.A{"phonenumber"},
			"properties": bson.M{
				"phonenumber": bson.M{"bsonType": "string", "minLength": 11},
				"wallet": obj(bson.M{
					"balance": num(0, -1),
				}),
				"credit": obj(bson.M{
					"score": num(0, 100),
				}),
				"realname": obj(bson.M{
					"id_type": num(1, 2),
				}),
				"driver_license": obj(bson.M{
					"status": num(0, 3),
				}),
			},
		},
		"ev_vehicle": {
			"bsonType": "object",
			"required": bson.A{"license_tag", "plate_nature"},
			"properties": bson.M{
				"plate_nature":       num(1, 2),
				"monthly_rent_price": num(0, -1),
				"health": obj(bson.M{
					"score": num(0, 100),
				}),
			},
		},
		"ev_station": {
			"bsonType": "object",
			"properties": bson.M{
				"piles": bson.M{
					"bsonType": "array",
					"items": obj(bson.M{
						"pile_state": num(1, -1),
						"rate":       num(1, 2),
						"voltage":    num(1, 2),
					}),
				},
			},
		},
		"ev_ride_order": {
			"bsonType": "object",
			"required": bson.A{"ride_no", "user_id", "status"},
			"properties": bson.M{
				"status": num(1, 4),
				"brake_rating": obj(bson.M{
					"score": num(1, 5),
				}),
			},
		},
		"ev_charging_order": {
			"bsonType":   "object",
			"required":   bson.A{"order_no", "user_id", "order_type"},
			"properties": bson.M{"order_type": num(1, 4)},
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
			"bsonType":   "object",
			"required":   bson.A{"pass_no", "status"},
			"properties": bson.M{"status": num(0, 3)},
		},
		"ev_user_pass": {
			"bsonType": "object",
			"required": bson.A{"user_id", "remaining_count"},
			"properties": bson.M{
				"kind":            num(1, 2),
				"remaining_count": num(0, -1),
				"usages": bson.M{
					"bsonType": "array",
					"items":    bson.M{"bsonType": "object"},
				},
			},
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
		"ev_order_lock": {
			"bsonType":   "object",
			"required":   bson.A{"status"},
			"properties": bson.M{"status": num(0, 1)},
		},
		"ev_maintenance_appointment": {
			"bsonType": "object",
			"properties": bson.M{
				"brake_rating": obj(bson.M{
					"score": num(1, 5),
				}),
			},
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
	coll        string
	keys        bson.D
	unique      bool
	name        string
	ttl         bool
	expireAfter int32
}

func isDupKey(err error) bool {
	if store.IsDup(err) {
		return true
	}
	var ce mongo.CommandError
	if errors.As(err, &ce) && ce.Code == 11000 {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "e11000") || strings.Contains(msg, "duplicate key")
}

func ensureIndexes(db *store.DB) error {
	specs := []idx{
		{"ev_school", bson.D{{Key: "code", Value: 1}}, true, "uk_school_code", false, 0},
		{"sys_user", bson.D{{Key: "phonenumber", Value: 1}}, true, "uk_phone", false, 0},
		{"sys_user", bson.D{{Key: "user_name", Value: 1}}, false, "idx_user_name", false, 0},
		{"ev_admin", bson.D{{Key: "username", Value: 1}}, true, "uk_username", false, 0},
		{"ev_station", bson.D{{Key: "campus_id", Value: 1}}, false, "idx_campus", false, 0},
		{"ev_station", bson.D{{Key: "piles.pile_id", Value: 1}}, false, "idx_piles_pile_id", false, 0},
		{"ev_station", bson.D{{Key: "piles.pile_id", Value: 1}}, true, "uk_piles_pile_id", false, 0},
		{"ev_station", bson.D{{Key: "piles.pile_state", Value: 1}}, false, "idx_piles_state", false, 0},
		{"ev_vehicle", bson.D{{Key: "status", Value: 1}}, false, "idx_status", false, 0},
		{"ev_vehicle", bson.D{{Key: "campus_id", Value: 1}}, false, "idx_campus", false, 0},
		{"ev_vehicle", bson.D{{Key: "license_tag", Value: 1}}, false, "idx_plate", false, 0},
		{"ev_vehicle", bson.D{{Key: "campus_id", Value: 1}, {Key: "status", Value: 1}, {Key: "plate_nature", Value: 1}}, false, "idx_campus_status_nature", false, 0},
		{"ev_vehicle", bson.D{{Key: "search_terms", Value: 1}}, false, "idx_search_terms", false, 0},
		{"ev_swap_cabinet", bson.D{{Key: "cabinet_no", Value: 1}}, true, "uk_cabinet_no", false, 0},
		{"ev_battery", bson.D{{Key: "battery_no", Value: 1}}, true, "uk_battery_no", false, 0},
		{"ev_battery", bson.D{{Key: "vehicle_id", Value: 1}}, false, "idx_vehicle", false, 0},
		{"ev_battery", bson.D{{Key: "cabinet_id", Value: 1}}, false, "idx_cabinet", false, 0},
		{"ev_charging_order", bson.D{{Key: "order_no", Value: 1}}, true, "uk_order_no", false, 0},
		{"ev_charging_order", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: -1}}, false, "idx_user_time", false, 0},
		{"ev_charging_order", bson.D{{Key: "user_id", Value: 1}, {Key: "order_type", Value: 1}}, false, "idx_user_type", false, 0},
		{"ev_charging_order", bson.D{{Key: "user_id", Value: 1}, {Key: "order_id", Value: -1}}, false, "idx_user_order", false, 0},
		{"ev_ride_order", bson.D{{Key: "ride_no", Value: 1}}, true, "uk_ride_no", false, 0},
		{"ev_ride_order", bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_status", false, 0},
		{"ev_ride_order", bson.D{{Key: "user_id", Value: 1}, {Key: "ride_id", Value: -1}}, false, "idx_user_ride", false, 0},
		{"ev_wallet_txn", bson.D{{Key: "txn_no", Value: 1}}, true, "uk_txn_no", false, 0},
		{"ev_wallet_txn", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: -1}}, false, "idx_user_time", false, 0},
		{"ev_credit_rule", bson.D{{Key: "code", Value: 1}}, true, "uk_code", false, 0},
		{"ev_learning_record", bson.D{{Key: "user_id", Value: 1}, {Key: "create_time", Value: 1}}, false, "idx_user_time", false, 0},
		{"ev_rfid_pass", bson.D{{Key: "pass_no", Value: 1}}, true, "uk_pass_no", false, 0},
		{"ev_weather", bson.D{{Key: "city", Value: 1}, {Key: "weather_date", Value: 1}}, false, "idx_city_date", false, 0},
		{"ev_sms_code", bson.D{{Key: "phone", Value: 1}, {Key: "expire_time", Value: -1}}, false, "idx_phone", false, 0},
		{"ev_order_lock", bson.D{{Key: "vehicle_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_vehicle_status", false, 0},
		{"ev_order_lock", bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_status", false, 0},
		{"ev_order_lock", bson.D{{Key: "status", Value: 1}, {Key: "expire_at", Value: 1}}, false, "idx_status_expire", false, 0},
		{"ev_fault_report", bson.D{{Key: "report_no", Value: 1}}, true, "uk_report_no", false, 0},
		{"ev_fault_report", bson.D{{Key: "status", Value: 1}}, false, "idx_status", false, 0},
		{"ev_car_mileage", bson.D{{Key: "car_id", Value: 1}, {Key: "record_month", Value: 1}}, false, "idx_car_month", false, 0},
		{"ev_user_pass", bson.D{{Key: "user_id", Value: 1}, {Key: "kind", Value: 1}, {Key: "status", Value: 1}}, false, "idx_user_kind_status", false, 0},
		{"ev_user_pass", bson.D{{Key: "usages.ride_id", Value: 1}}, false, "idx_usages_ride", false, 0},
		{"ev_config", bson.D{{Key: "periods.id", Value: 1}}, false, "idx_periods_id", false, 0},
		// 原生 TTL 索引
		{"ev_sms_code", bson.D{{Key: "expire_time", Value: 1}}, false, "ttl_sms_expire", true, 0},
		{"ev_weather", bson.D{{Key: "expire_at", Value: 1}}, false, "ttl_weather_expire", true, 0},
		{"ev_rfid_access_log", bson.D{{Key: "access_time", Value: 1}}, false, "ttl_access_time", true, 180 * 24 * 3600},
	}
	for _, s := range specs {
		opt := options.Index().SetName(s.name)
		if s.unique {
			opt.SetUnique(true)
		}
		if s.ttl {
			opt.SetExpireAfterSeconds(s.expireAfter)
		}
		if s.name == "uk_piles_pile_id" {
			// 没有 piles 的站点（或 piles 为空数组）不参与唯一索引，避免多个空站点索引为 null 冲突。
			opt.SetPartialFilterExpression(bson.M{"piles.0": bson.M{"$exists": true}})
		}
		_, err := db.C(s.coll).Indexes().CreateOne(db.Ctx(), mongo.IndexModel{Keys: s.keys, Options: opt})
		if err != nil {
			// 旧库尚未迁移出 piles 时，多文档缺失 piles 会与唯一索引冲突；
			// 迁移完成后 Migrate 会再次调用 ensureIndexes 补建。
			if s.name == "uk_piles_pile_id" && isDupKey(err) && db.Exists("ev_pile", bson.M{}) {
				continue
			}
			return fmt.Errorf("index %s.%s: %w", s.coll, s.name, err)
		}
	}
	return nil
}
