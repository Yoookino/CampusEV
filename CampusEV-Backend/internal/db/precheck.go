package db

import (
	"context"
	"fmt"
	"math"
	"strings"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

// PrecheckReport 是只读预检结果。
type PrecheckReport struct {
	ReplicaSetOK         bool             `json:"replica_set_ok"`
	TxnOK                bool             `json:"txn_ok"`
	IDMismatches         map[string]int64 `json:"id_mismatches"`
	MoneyOverTwoDecimals map[string]int64 `json:"money_over_two_decimals"`
	RealnameEmptyID      int64            `json:"realname_empty_id"`
	RealnameEmptyStudent int64            `json:"realname_empty_student"`
	RealnameDupID        int64            `json:"realname_dup_id"`
	RealnameDupStudent   int64            `json:"realname_dup_student"`
	ActiveRideUserDup    int64            `json:"active_ride_user_dup"`
	ActiveRideCarDup     int64            `json:"active_ride_car_dup"`
	ActiveChargeUserDup  int64            `json:"active_charge_user_dup"`
	ActiveChargeCarDup   int64            `json:"active_charge_car_dup"`
	ActiveChargePileDup  int64            `json:"active_charge_pile_dup"`
	ActiveLockVehicleDup int64            `json:"active_lock_vehicle_dup"`
	MissingPassUsage     int64            `json:"missing_pass_usage"`
	WeatherMissingExpire int64            `json:"weather_missing_expire"`
	WalletMismatchUsers  int64            `json:"wallet_mismatch_users"`
	PaidWithoutDeduct    int64            `json:"paid_without_deduct"`
	LegacyCounts         map[string]int64 `json:"legacy_counts"`
}

var businessKeys = map[string]string{
	"sys_user": "user_id", "ev_vehicle": "car_id", "ev_station": "station_id",
	"ev_ride_order": "ride_id", "ev_charging_order": "order_id", "ev_battery_swap": "swap_id",
	"ev_battery": "battery_id", "ev_car_mileage": "mileage_id", "ev_admin": "id",
	"ev_campus": "id", "ev_city": "id", "ev_credit_log": "id", "ev_credit_rule": "id",
	"ev_fault_report": "id", "ev_home_pile": "id", "ev_learning_record": "id",
	"ev_learning_video": "id", "ev_maintenance_appointment": "id", "ev_maintenance_station": "id",
	"ev_order_lock": "id", "ev_pass_product": "id", "ev_rfid_access_log": "id",
	"ev_rfid_pass": "id", "ev_school": "id", "ev_sms_code": "id", "ev_swap_cabinet": "id",
	"ev_tire_pressure": "id", "ev_user_pass": "id", "ev_wallet_txn": "id", "ev_weather": "id",
}

var moneyFields = []struct {
	coll  string
	field string
}{
	{"sys_user", "wallet.balance"},
	{"ev_wallet_txn", "amount"},
	{"ev_wallet_txn", "balance_before"},
	{"ev_wallet_txn", "balance_after"},
	{"ev_charging_order", "payment_amount"},
	{"ev_charging_order", "total_amount"},
	{"ev_charging_order", "electricity_cost"},
	{"ev_charging_order", "service_fee"},
	{"ev_charging_order", "station.electricity_price"},
	{"ev_ride_order", "amount"},
	{"ev_pass_product", "price"},
	{"ev_station", "electricity_price"},
	{"ev_maintenance_appointment", "total_price"},
	{"ev_battery_swap", "amount"},
	{"ev_vehicle", "monthly_rent_price"},
}

// Precheck 只读检查，不写任何集合。
func Precheck(ctx context.Context, db *store.DB) (*PrecheckReport, error) {
	rep := &PrecheckReport{
		IDMismatches:         map[string]int64{},
		MoneyOverTwoDecimals: map[string]int64{},
		LegacyCounts:         map[string]int64{},
	}
	var hello bson.M
	if err := db.Client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return nil, err
	}
	rep.ReplicaSetOK = store.Str(hello, "setName") != ""
	rep.TxnOK = rep.ReplicaSetOK

	names, err := db.MDB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
		if strings.HasPrefix(n, "legacy_ev_") {
			c, err := db.CountCtx(ctx, n, bson.M{})
			if err != nil {
				return nil, err
			}
			rep.LegacyCounts[n] = c
		}
	}

	for coll, key := range businessKeys {
		if !have[coll] {
			continue
		}
		docs, err := db.FindCtx(ctx, coll, bson.M{}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		var mismatch int64
		for _, doc := range docs {
			if store.Int64(doc, "_id") != store.Int64(doc, key) {
				mismatch++
			}
		}
		rep.IDMismatches[coll] = mismatch
	}

	for _, mf := range moneyFields {
		if !have[mf.coll] {
			continue
		}
		docs, err := db.FindCtx(ctx, mf.coll, bson.M{}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		var n int64
		for _, doc := range docs {
			v, ok := nestedFloat(doc, mf.field)
			if !ok {
				continue
			}
			if math.Abs(v-math.Round(v*100)/100) > 0.001 {
				n++
			}
		}
		rep.MoneyOverTwoDecimals[mf.coll+"."+mf.field] = n
	}

	if have["sys_user"] {
		users, err := db.FindCtx(ctx, "sys_user", bson.M{}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		idCount := map[string]int{}
		stuCount := map[string]int{}
		for _, u := range users {
			rn := store.Sub(u, "realname")
			if rn == nil {
				continue
			}
			status := store.Int64(rn, "status")
			idNo := store.Str(rn, "id_number")
			stu := store.Str(rn, "student_no")
			if idNo == "" {
				rep.RealnameEmptyID++
			} else if status == 0 || status == 1 {
				idCount[idNo]++
			}
			if stu == "" {
				rep.RealnameEmptyStudent++
			} else if status == 0 || status == 1 {
				stuCount[stu]++
			}
			bal := store.SubFloat(u, "wallet", "balance")
			sum := 0.0
			if have["ev_wallet_txn"] {
				txns, err := db.FindCtx(ctx, "ev_wallet_txn", bson.M{"user_id": store.Int64(u, "user_id")}, nil, 0, 0)
				if err != nil {
					return nil, err
				}
				for _, t := range txns {
					sum += store.Float(t, "amount")
				}
			}
			if math.Abs(bal-sum) > 0.01 {
				rep.WalletMismatchUsers++
			}
		}
		for _, c := range idCount {
			if c > 1 {
				rep.RealnameDupID++
			}
		}
		for _, c := range stuCount {
			if c > 1 {
				rep.RealnameDupStudent++
			}
		}
	}

	rep.ActiveRideUserDup = dupCount(ctx, db, have, "ev_ride_order", bson.M{"status": 1}, "user_id")
	rep.ActiveRideCarDup = dupCount(ctx, db, have, "ev_ride_order", bson.M{"status": 1}, "car_id")
	rep.ActiveChargeUserDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "user_id")
	rep.ActiveChargeCarDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "car_id")
	rep.ActiveChargePileDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "pile_id")
	rep.ActiveLockVehicleDup = dupCount(ctx, db, have, "ev_order_lock", bson.M{"status": 1}, "vehicle_id")

	if have["ev_ride_order"] && have["ev_user_pass"] {
		rides, err := db.FindCtx(ctx, "ev_ride_order", bson.M{"status": bson.M{"$in": []int{2, 3, 4}}}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		usageRide := map[int64]bool{}
		passes, err := db.FindCtx(ctx, "ev_user_pass", bson.M{}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		for _, p := range passes {
			for _, u := range store.SubList(p, "usages") {
				usageRide[store.Int64(u, "ride_id")] = true
			}
		}
		for _, r := range rides {
			if store.Has(r, "pass_usage") {
				continue
			}
			if usageRide[store.Int64(r, "ride_id")] {
				rep.MissingPassUsage++
			}
		}
	}

	if have["ev_weather"] {
		n, err := db.CountCtx(ctx, "ev_weather", bson.M{"expire_at": bson.M{"$exists": false}})
		if err != nil {
			return nil, err
		}
		rep.WeatherMissingExpire = n
	}

	if have["ev_charging_order"] {
		orders, err := db.FindCtx(ctx, "ev_charging_order", bson.M{"payment_method": "BALANCE"}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		for _, o := range orders {
			if store.Float(o, "payment_amount") <= 0 && !store.Has(o, "payment_time") {
				continue
			}
			if !hasDeduct(ctx, db, have, store.Int64(o, "user_id"), store.Int64(o, "order_id"), []string{"CHARGE", "CHARGING", "ORDER"}) {
				rep.PaidWithoutDeduct++
			}
		}
	}
	if have["ev_ride_order"] {
		rides, err := db.FindCtx(ctx, "ev_ride_order", bson.M{"payment_method": "BALANCE", "status": 3}, nil, 0, 0)
		if err != nil {
			return nil, err
		}
		for _, r := range rides {
			if !hasDeduct(ctx, db, have, store.Int64(r, "user_id"), store.Int64(r, "ride_id"), []string{"RIDE"}) {
				rep.PaidWithoutDeduct++
			}
		}
	}
	return rep, nil
}

func nestedFloat(doc bson.M, path string) (float64, bool) {
	parts := strings.Split(path, ".")
	cur := any(doc)
	for _, p := range parts {
		m, ok := cur.(bson.M)
		if !ok {
			if mm, ok := cur.(map[string]any); ok {
				m = bson.M(mm)
			} else {
				return 0, false
			}
		}
		cur, ok = m[p]
		if !ok || cur == nil {
			return 0, false
		}
	}
	switch n := cur.(type) {
	case float64:
		return n, true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	default:
		return store.Float(bson.M{"v": cur}, "v"), true
	}
}

func dupCount(ctx context.Context, db *store.DB, have map[string]bool, coll string, filter bson.M, field string) int64 {
	if !have[coll] {
		return 0
	}
	docs, err := db.FindCtx(ctx, coll, filter, nil, 0, 0)
	if err != nil {
		return 0
	}
	seen := map[int64]int{}
	for _, d := range docs {
		seen[store.Int64(d, field)]++
	}
	var n int64
	for _, c := range seen {
		if c > 1 {
			n++
		}
	}
	return n
}

func hasDeduct(ctx context.Context, db *store.DB, have map[string]bool, uid, refID int64, types []string) bool {
	if !have["ev_wallet_txn"] {
		return false
	}
	n, err := db.CountCtx(ctx, "ev_wallet_txn", bson.M{
		"user_id": uid, "ref_id": refID, "txn_type": 2, "ref_type": bson.M{"$in": types},
	})
	return err == nil && n > 0
}

// FormatPrecheck 输出不含个人数据的计数报告。
func FormatPrecheck(rep *PrecheckReport) string {
	return fmt.Sprintf("replica_set=%v txn=%v wallet_mismatch_users=%d paid_without_deduct=%d weather_missing_expire=%d missing_pass_usage=%d legacy_collections=%d",
		rep.ReplicaSetOK, rep.TxnOK, rep.WalletMismatchUsers, rep.PaidWithoutDeduct, rep.WeatherMissingExpire, rep.MissingPassUsage, len(rep.LegacyCounts))
}
