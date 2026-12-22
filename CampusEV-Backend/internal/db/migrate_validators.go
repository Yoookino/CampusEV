package db

import (
	"context"
	"fmt"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func applyLooseValidators(ctx context.Context, db *store.DB) error {
	rules := looseValidatorRules()
	for coll, schema := range rules {
		exists, err := collectionExists(ctx, db, coll)
		if err != nil {
			return err
		}
		if !exists {
			if err := db.MDB.CreateCollection(ctx, coll); err != nil {
				return err
			}
		}
		cmd := bson.D{
			{Key: "collMod", Value: coll},
			{Key: "validator", Value: bson.M{"$jsonSchema": schema}},
			{Key: "validationLevel", Value: "moderate"},
			{Key: "validationAction", Value: "error"},
		}
		if err := db.MDB.RunCommand(ctx, cmd).Err(); err != nil {
			return fmt.Errorf("validator %s: %w", coll, err)
		}
	}
	return nil
}

func applySettledMoneyValidators(ctx context.Context, db *store.DB) error {
	rules := settledMoneyValidatorRules()
	for coll, schema := range rules {
		exists, err := collectionExists(ctx, db, coll)
		if err != nil {
			return err
		}
		if !exists {
			if err := db.MDB.CreateCollection(ctx, coll); err != nil {
				return err
			}
		}
		cmd := bson.D{
			{Key: "collMod", Value: coll},
			{Key: "validator", Value: bson.M{"$jsonSchema": schema}},
			{Key: "validationLevel", Value: "moderate"},
			{Key: "validationAction", Value: "error"},
		}
		if err := db.MDB.RunCommand(ctx, cmd).Err(); err != nil {
			return fmt.Errorf("settled validator %s: %w", coll, err)
		}
	}
	return nil
}

func looseValidatorRules() map[string]bson.M {
	return map[string]bson.M{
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
				"driver_license_history": bson.M{
					"bsonType": "array",
					"items":    bson.M{"bsonType": "object"},
				},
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
				"pass_usage": bson.M{
					"bsonType": "object",
					"required": bson.A{"user_pass_id", "used_at"},
					"properties": bson.M{
						"user_pass_id": bson.M{"bsonType": bson.A{"int", "long"}},
						"used_at":      bson.M{"bsonType": "date"},
					},
				},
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
			"bsonType": "object",
			"required": bson.A{"status"},
			"properties": bson.M{
				"status":       num(0, 1),
				"holder_token": bson.M{"bsonType": "string"},
			},
		},
		"ev_maintenance_appointment": {
			"bsonType": "object",
			"properties": bson.M{
				"brake_rating": obj(bson.M{
					"score": num(1, 5),
				}),
			},
		},
		"ev_wallet_txn": {
			"bsonType": "object",
			"required": bson.A{"txn_no", "user_id", "txn_type", "amount"},
			"properties": bson.M{
				"txn_no":   bson.M{"bsonType": "string"},
				"user_id":  bson.M{"bsonType": bson.A{"int", "long"}},
				"txn_type": num(1, 4),
				"amount":   bson.M{"bsonType": bson.A{"int", "long", "double", "decimal"}},
			},
		},
	}
}

func settledMoneyValidatorRules() map[string]bson.M {
	rules := looseValidatorRules()
	rules["sys_user"]["properties"].(bson.M)["wallet"] = obj(bson.M{
		"balance": fenAmount(0),
	})
	rules["ev_vehicle"]["properties"].(bson.M)["monthly_rent_price"] = fenAmount(0)
	rules["ev_pass_product"]["properties"].(bson.M)["price"] = fenAmount(0)
	txn := rules["ev_wallet_txn"]["properties"].(bson.M)
	txn["amount"] = fenAmount(-1)
	txn["balance_before"] = fenAmount(0)
	txn["balance_after"] = fenAmount(0)
	charge := rules["ev_charging_order"]["properties"].(bson.M)
	charge["payment_amount"] = fenAmount(0)
	charge["total_amount"] = fenAmount(0)
	charge["electricity_cost"] = fenAmount(0)
	charge["service_fee"] = fenAmount(0)
	charge["station"] = obj(bson.M{
		"electricity_price": decimalPrice(),
	})
	rules["ev_ride_order"]["properties"].(bson.M)["amount"] = fenAmount(0)
	rules["ev_station"]["properties"].(bson.M)["electricity_price"] = decimalPrice()
	appt := rules["ev_maintenance_appointment"]["properties"].(bson.M)
	appt["total_price"] = fenAmount(0)
	appt["plan"] = bson.M{
		"bsonType":   bson.A{"object", "null"},
		"properties": bson.M{"price": fenAmount(0)},
	}
	rules["ev_maintenance_station"] = bson.M{
		"bsonType": "object",
		"properties": bson.M{
			"plans": bson.M{
				"bsonType": "array",
				"items":    obj(bson.M{"price": fenAmount(0)}),
			},
		},
	}
	rules["ev_home_pile"] = bson.M{
		"bsonType": "object",
		"properties": bson.M{
			"shares": bson.M{
				"bsonType": "array",
				"items":    obj(bson.M{"price": fenAmount(0)}),
			},
		},
	}
	rules["ev_battery_swap"] = bson.M{
		"bsonType": "object",
		"properties": bson.M{
			"amount": fenAmount(0),
		},
	}
	return rules
}

func fenAmount(min float64) bson.M {
	p := bson.M{"bsonType": bson.A{"int", "long"}}
	if min >= 0 {
		p["minimum"] = min
	}
	return p
}

func decimalPrice() bson.M {
	return bson.M{"bsonType": "decimal"}
}
