package db

import (
	"context"
	"fmt"
	"math"
	"strings"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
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
	MoneyUnit            string           `json:"money_unit"`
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
	{"ev_maintenance_station", "plans.price"},
	{"ev_home_pile", "shares.price"},
}

// Precheck 只读检查，不写任何集合。
func Precheck(ctx context.Context, db *store.DB) (*PrecheckReport, error) {
	rep := &PrecheckReport{
		IDMismatches:         map[string]int64{},
		MoneyOverTwoDecimals: map[string]int64{},
		LegacyCounts:         map[string]int64{},
		MoneyUnit:            "yuan",
	}
	var hello bson.M
	if err := db.Client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return nil, err
	}
	rep.ReplicaSetOK = store.Str(hello, "setName") != ""
	rep.TxnOK = false
	if err := db.WithTxnCtx(ctx, func(tx mongo.SessionContext) error {
		_, err := db.C("ev_schema_flag").CountDocuments(tx, bson.M{})
		return err
	}); err != nil {
		return nil, fmt.Errorf("预检事务验证失败: %w", err)
	}
	rep.TxnOK = true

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
			if !store.Has(doc, key) || !store.Has(doc, "_id") {
				mismatch++
				continue
			}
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
		priceField := isElectricityPriceField(mf.field)
		for _, doc := range docs {
			for _, v := range nestedMoneyValues(doc, mf.field) {
				yuan, ok := moneyValueYuan(v, priceField)
				if !ok {
					continue
				}
				if !priceField && moneyHasExtraDecimals(yuan) {
					n++
				}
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
			if rn != nil {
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
			}
			bal := 0.0
			if w := store.Sub(u, "wallet"); w != nil {
				if yuan, ok := moneyValueYuan(w["balance"], false); ok {
					bal = yuan
				}
			}
			sum := 0.0
			if have["ev_wallet_txn"] {
				txns, err := db.FindCtx(ctx, "ev_wallet_txn", bson.M{"user_id": store.Int64(u, "user_id")}, nil, 0, 0)
				if err != nil {
					return nil, err
				}
				for _, t := range txns {
					if yuan, ok := moneyValueYuan(t["amount"], false); ok {
						sum += yuan
					}
				}
			}
			if moneyFen(bal) != moneyFen(sum) {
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

	var errDup error
	rep.ActiveRideUserDup, errDup = dupCount(ctx, db, have, "ev_ride_order", bson.M{"status": 1}, "user_id")
	if errDup != nil {
		return nil, errDup
	}
	rep.ActiveRideCarDup, errDup = dupCount(ctx, db, have, "ev_ride_order", bson.M{"status": 1}, "car_id")
	if errDup != nil {
		return nil, errDup
	}
	rep.ActiveChargeUserDup, errDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "user_id")
	if errDup != nil {
		return nil, errDup
	}
	rep.ActiveChargeCarDup, errDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "car_id")
	if errDup != nil {
		return nil, errDup
	}
	rep.ActiveChargePileDup, errDup = dupCount(ctx, db, have, "ev_charging_order", bson.M{"order_type": 1}, "pile_id")
	if errDup != nil {
		return nil, errDup
	}
	rep.ActiveLockVehicleDup, errDup = dupCount(ctx, db, have, "ev_order_lock", bson.M{"status": 1}, "vehicle_id")
	if errDup != nil {
		return nil, errDup
	}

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
			paidYuan, _ := moneyValueYuan(o["payment_amount"], false)
			if paidYuan <= 0 && !store.Has(o, "payment_time") {
				continue
			}
			ok, err := hasDeduct(ctx, db, have, store.Int64(o, "user_id"), store.Int64(o, "order_id"), []string{"CHARGE", "CHARGING", "ORDER"})
			if err != nil {
				return nil, err
			}
			if !ok {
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
			ok, err := hasDeduct(ctx, db, have, store.Int64(r, "user_id"), store.Int64(r, "ride_id"), []string{"RIDE"})
			if err != nil {
				return nil, err
			}
			if !ok {
				rep.PaidWithoutDeduct++
			}
		}
	}
	return rep, nil
}

func moneyFen(v float64) int64 {
	return int64(math.Round(v * 100))
}

func moneyHasExtraDecimals(v float64) bool {
	return math.Abs(v*100-math.Round(v*100)) > 1e-6
}

func isElectricityPriceField(field string) bool {
	return field == "electricity_price" || strings.HasSuffix(field, ".electricity_price")
}

// moneyValueYuan 把库内金额读成元。已结算金额的 int64 是分，其余数字是元。电价始终按元读取。
func moneyValueYuan(v any, price bool) (float64, bool) {
	if v == nil {
		return 0, false
	}
	if !price {
		if fen, ok := v.(int64); ok {
			return float64(fen) / 100, true
		}
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		f := store.Float(bson.M{"v": v}, "v")
		return f, true
	}
}

func nestedMoneyValues(doc bson.M, path string) []any {
	parts := strings.Split(path, ".")
	return collectMoneyValues(doc, parts)
}

func collectMoneyValues(cur any, parts []string) []any {
	if len(parts) == 0 {
		if cur == nil {
			return nil
		}
		return []any{cur}
	}
	switch node := cur.(type) {
	case bson.M:
		return collectMoneyValues(node[parts[0]], parts[1:])
	case map[string]any:
		return collectMoneyValues(node[parts[0]], parts[1:])
	case bson.A:
		var out []any
		for _, item := range node {
			out = append(out, collectMoneyValues(item, parts)...)
		}
		return out
	case []any:
		var out []any
		for _, item := range node {
			out = append(out, collectMoneyValues(item, parts)...)
		}
		return out
	case []bson.M:
		var out []any
		for _, item := range node {
			out = append(out, collectMoneyValues(item, parts)...)
		}
		return out
	default:
		return nil
	}
}

func dupCount(ctx context.Context, db *store.DB, have map[string]bool, coll string, filter bson.M, field string) (int64, error) {
	if !have[coll] {
		return 0, nil
	}
	docs, err := db.FindCtx(ctx, coll, filter, nil, 0, 0)
	if err != nil {
		return 0, err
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
	return n, nil
}

func hasDeduct(ctx context.Context, db *store.DB, have map[string]bool, uid, refID int64, types []string) (bool, error) {
	if !have["ev_wallet_txn"] {
		return false, nil
	}
	n, err := db.CountCtx(ctx, "ev_wallet_txn", bson.M{
		"user_id": uid, "ref_id": refID, "txn_type": 2, "ref_type": bson.M{"$in": types},
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// FormatPrecheck 输出不含个人数据的计数报告。
func FormatPrecheck(rep *PrecheckReport) string {
	return fmt.Sprintf("replica_set=%v txn=%v money_unit=%s wallet_mismatch_users=%d paid_without_deduct=%d weather_missing_expire=%d missing_pass_usage=%d legacy_collections=%d",
		rep.ReplicaSetOK, rep.TxnOK, rep.MoneyUnit, rep.WalletMismatchUsers, rep.PaidWithoutDeduct, rep.WeatherMissingExpire, rep.MissingPassUsage, len(rep.LegacyCounts))
}
