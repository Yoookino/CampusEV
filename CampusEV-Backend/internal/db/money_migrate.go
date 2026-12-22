package db

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const moneyVersionID = "v7_money"

var moneyCollections = []string{
	"sys_user", "ev_wallet_txn", "ev_charging_order", "ev_ride_order", "ev_pass_product",
	"ev_maintenance_appointment", "ev_maintenance_station", "ev_home_pile", "ev_battery_swap",
	"ev_vehicle", "ev_station",
}

func moneyVersion() Version {
	pending := moneyPendingFilters()
	if pending == nil {
		pending = map[string]bson.M{}
	}
	return Version{
		ID:          moneyVersionID,
		Collections: append([]string{}, moneyCollections...),
		Apply:       applyMoneyMigration,
		Pending:     pending,
	}
}

func moneyPendingFilters() map[string]bson.M {
	charging := oldMoneyFilter("payment_amount", "total_amount", "electricity_cost", "service_fee")
	charging["$or"] = append(charging["$or"].(bson.A), bson.M{"station.electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}})
	return map[string]bson.M{
		"sys_user":          {"wallet.balance": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_wallet_txn":     oldMoneyFilter("amount", "balance_before", "balance_after"),
		"ev_charging_order": charging,
		"ev_ride_order":     {"amount": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_pass_product":   {"price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_maintenance_appointment": {"$or": bson.A{
			bson.M{"total_price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
			bson.M{"plan.price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		}},
		"ev_maintenance_station": {"plans.price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_home_pile":           {"shares.price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_battery_swap":        {"amount": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_vehicle":             {"monthly_rent_price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		"ev_station":             {"electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}},
	}
}

func applyMoneyMigration(ctx context.Context, db *store.DB, run *Run) error {
	if moneyVersion().Pending == nil {
		return fmt.Errorf("金额迁移未填写 Pending")
	}
	if err := setMoneyValidationLevel(ctx, db, "moderate"); err != nil {
		return err
	}
	if err := snapshotMoneyBaseline(ctx, db, run); err != nil {
		return err
	}
	if err := rejectInexactYuan(ctx, db, run); err != nil {
		return err
	}
	if run.Anomalies > 0 {
		return fmt.Errorf("存在无法精确换算成分的金额，已列出并停止")
	}
	steps := []func(context.Context, *store.DB, *Run) error{
		convertUserWallets, convertWalletTxns, convertChargingOrders, convertRideOrders,
		convertPassProducts, convertAppointments, convertMaintPlans, convertHomeShares,
		convertSwaps, convertVehicles, convertStationPrices,
	}
	for _, step := range steps {
		if err := step(ctx, db, run); err != nil {
			return err
		}
	}
	if err := reconcileMoney(ctx, db, run); err != nil {
		return err
	}
	if run.Anomalies > 0 {
		return fmt.Errorf("金额迁移核对失败")
	}
	return setMoneyValidationLevel(ctx, db, "strict")
}

func snapshotMoneyBaseline(ctx context.Context, db *store.DB, run *Run) error {
	rec, err := loadRecord(db, run.Version)
	if err != nil {
		return err
	}
	if rec != nil && rec["baseline"] != nil {
		return nil
	}
	base, err := collectMoneyBaseline(ctx, db)
	if err != nil {
		return err
	}
	return saveRecord(db, run.Version, bson.M{"baseline": base})
}

func collectMoneyBaseline(ctx context.Context, db *store.DB) (bson.M, error) {
	users, err := db.FindCtx(ctx, "sys_user", bson.M{}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
	if err != nil {
		return nil, err
	}
	userYuan := bson.M{}
	mismatch := bson.A{}
	for _, u := range users {
		uid := store.Int64(u, "user_id")
		bal := walletYuan(u)
		sum, err := txnYuanSum(ctx, db, uid)
		if err != nil {
			return nil, err
		}
		userYuan[strconv.FormatInt(uid, 10)] = bal
		if math.Abs(bal-sum) > 0.001 {
			mismatch = append(mismatch, bson.M{"user_id": uid, "balance": bal, "txn_sum": sum, "delta": bal - sum})
		}
	}
	paid, err := paidWithoutDeduct(ctx, db)
	if err != nil {
		return nil, err
	}
	prices, err := collectPriceTexts(ctx, db)
	if err != nil {
		return nil, err
	}
	return bson.M{
		"user_yuan": userYuan, "wallet_mismatch": mismatch,
		"paid_without_deduct": paid, "prices": prices,
	}, nil
}

func walletYuan(u bson.M) float64 {
	w := store.Sub(u, "wallet")
	if w == nil || w["balance"] == nil {
		return 0
	}
	if fen, ok := asIntFen(w["balance"]); ok {
		return biz.FenToYuan(fen)
	}
	return store.Float(w, "balance")
}

func txnYuanSum(ctx context.Context, db *store.DB, uid int64) (float64, error) {
	txns, err := db.FindCtx(ctx, "ev_wallet_txn", bson.M{"user_id": uid}, nil, 0, 0)
	if err != nil {
		return 0, err
	}
	sum := 0.0
	for _, t := range txns {
		if fen, ok := asIntFen(t["amount"]); ok {
			sum += biz.FenToYuan(fen)
			continue
		}
		sum += store.Float(t, "amount")
	}
	return sum, nil
}

func paidWithoutDeduct(ctx context.Context, db *store.DB) (bson.A, error) {
	out := bson.A{}
	charges, err := db.FindCtx(ctx, "ev_charging_order", bson.M{"order_type": 3, "payment_method": "BALANCE"}, nil, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, o := range charges {
		oid := store.Int64(o, "order_id")
		n, err := db.CountCtx(ctx, "ev_wallet_txn", bson.M{"ref_type": "CHARGING", "ref_id": oid, "txn_type": 2})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			out = append(out, bson.M{"kind": "CHARGING", "id": oid})
		}
	}
	rides, err := db.FindCtx(ctx, "ev_ride_order", bson.M{"status": bson.M{"$in": bson.A{3, 4}}, "payment_method": "BALANCE"}, nil, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, o := range rides {
		rid := store.Int64(o, "ride_id")
		n, err := db.CountCtx(ctx, "ev_wallet_txn", bson.M{"ref_type": "RIDE", "ref_id": rid, "txn_type": 2})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			out = append(out, bson.M{"kind": "RIDE", "id": rid})
		}
	}
	return out, nil
}

func collectPriceTexts(ctx context.Context, db *store.DB) (bson.A, error) {
	out := bson.A{}
	stations, err := db.FindCtx(ctx, "ev_station", bson.M{}, nil, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, st := range stations {
		if st["electricity_price"] == nil {
			continue
		}
		out = append(out, bson.M{"coll": "ev_station", "id": st["_id"], "text": biz.PriceText(st["electricity_price"])})
	}
	orders, err := db.FindCtx(ctx, "ev_charging_order", bson.M{}, nil, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, o := range orders {
		st := store.Sub(o, "station")
		if st == nil || st["electricity_price"] == nil {
			continue
		}
		out = append(out, bson.M{"coll": "ev_charging_order", "id": o["_id"], "text": biz.PriceText(st["electricity_price"])})
	}
	return out, nil
}

func rejectInexactYuan(ctx context.Context, db *store.DB, run *Run) error {
	checks := []struct {
		coll  string
		field string
	}{
		{"sys_user", "wallet.balance"},
		{"ev_wallet_txn", "amount"},
		{"ev_wallet_txn", "balance_before"},
		{"ev_wallet_txn", "balance_after"},
		{"ev_ride_order", "amount"},
		{"ev_pass_product", "price"},
		{"ev_maintenance_appointment", "total_price"},
		{"ev_battery_swap", "amount"},
		{"ev_vehicle", "monthly_rent_price"},
	}
	for _, c := range checks {
		docs, err := db.FindCtx(ctx, c.coll, bson.M{}, nil, 0, 0)
		if err != nil {
			return err
		}
		for _, doc := range docs {
			v := nestedValue(doc, c.field)
			if v == nil || isLongFen(v) {
				continue
			}
			yuan, ok := asYuanDouble(v)
			if !ok {
				if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s 类型无法换算", c.coll, c.field)); err != nil {
					return err
				}
				continue
			}
			if _, exact := biz.ExactFen(yuan); !exact {
				if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s=%v 无法精确换算成分", c.coll, c.field, yuan)); err != nil {
					return err
				}
			}
		}
	}
	if err := rejectInexactNested(ctx, db, run, "ev_maintenance_station", "plans", "price"); err != nil {
		return err
	}
	if err := rejectInexactNested(ctx, db, run, "ev_home_pile", "shares", "price"); err != nil {
		return err
	}
	apps, err := db.FindCtx(ctx, "ev_maintenance_appointment", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, doc := range apps {
		plan := store.Sub(doc, "plan")
		if plan == nil || plan["price"] == nil || isLongFen(plan["price"]) {
			continue
		}
		yuan, ok := asYuanDouble(plan["price"])
		if !ok {
			if err := run.LogAnomaly(doc["_id"], "appointment.plan.price 类型无法换算"); err != nil {
				return err
			}
			continue
		}
		if _, exact := biz.ExactFen(yuan); !exact {
			if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("appointment.plan.price=%v 无法精确换算成分", yuan)); err != nil {
				return err
			}
		}
	}
	return nil
}

func rejectInexactNested(ctx context.Context, db *store.DB, run *Run, coll, arr, field string) error {
	docs, err := db.FindCtx(ctx, coll, bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		for _, item := range store.SubList(doc, arr) {
			if item[field] == nil || isLongFen(item[field]) {
				continue
			}
			yuan, ok := asYuanDouble(item[field])
			if !ok {
				if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s.%s 类型无法换算", coll, arr, field)); err != nil {
					return err
				}
				continue
			}
			if _, exact := biz.ExactFen(yuan); !exact {
				if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s.%s=%v 无法精确换算成分", coll, arr, field, yuan)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func convertUserWallets(ctx context.Context, db *store.DB, run *Run) error {
	return convertDocs(ctx, db, run, "sys_user", bson.M{"wallet.balance": bson.M{"$type": bson.A{"double", "int", "decimal"}}}, func(doc bson.M) (bson.M, error) {
		w := store.Sub(doc, "wallet")
		if w == nil {
			return nil, nil
		}
		fen, err := yuanValueToFen(w["balance"], false)
		if err != nil {
			return nil, err
		}
		return bson.M{"wallet.balance": fen}, nil
	})
}

func convertWalletTxns(ctx context.Context, db *store.DB, run *Run) error {
	return convertDocs(ctx, db, run, "ev_wallet_txn", oldMoneyFilter("amount", "balance_before", "balance_after"), func(doc bson.M) (bson.M, error) {
		set := bson.M{}
		for _, f := range []string{"amount", "balance_before", "balance_after"} {
			if doc[f] == nil || isLongFen(doc[f]) {
				continue
			}
			fen, err := yuanValueToFen(doc[f], false)
			if err != nil {
				return nil, err
			}
			set[f] = fen
		}
		return set, nil
	})
}

func convertChargingOrders(ctx context.Context, db *store.DB, run *Run) error {
	fields := []string{"payment_amount", "total_amount", "electricity_cost", "service_fee"}
	filter := oldMoneyFilter(fields...)
	filter["$or"] = append(filter["$or"].(bson.A), bson.M{"station.electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}})
	return convertDocs(ctx, db, run, "ev_charging_order", filter, func(doc bson.M) (bson.M, error) {
		set := bson.M{}
		originals := bson.A{}
		for _, f := range fields {
			if doc[f] == nil || isLongFen(doc[f]) {
				continue
			}
			yuan, ok := asYuanDouble(doc[f])
			if !ok {
				return nil, fmt.Errorf("充电订单 %v 字段 %s 类型无法换算", doc["_id"], f)
			}
			rounded := biz.Round2(yuan)
			fen := biz.YuanToFen(rounded)
			set[f] = fen
			if math.Abs(yuan-rounded) > 0.0000001 {
				originals = append(originals, bson.M{
					"order_id": store.Int64(doc, "order_id"), "field": f,
					"original": yuan, "rounded": rounded, "delta": rounded - yuan, "fen": fen,
				})
			}
		}
		if st := store.Sub(doc, "station"); st != nil && st["electricity_price"] != nil && !isDecimal(st["electricity_price"]) {
			set["station.electricity_price"] = biz.CopyPrice(st["electricity_price"])
		}
		if len(originals) > 0 {
			if err := appendRound2Originals(db, run.Version, originals); err != nil {
				return nil, err
			}
		}
		return set, nil
	})
}

func convertRideOrders(ctx context.Context, db *store.DB, run *Run) error {
	return convertSimpleYuanField(ctx, db, run, "ev_ride_order", "amount")
}

func convertPassProducts(ctx context.Context, db *store.DB, run *Run) error {
	return convertSimpleYuanField(ctx, db, run, "ev_pass_product", "price")
}

func convertAppointments(ctx context.Context, db *store.DB, run *Run) error {
	return convertDocs(ctx, db, run, "ev_maintenance_appointment", bson.M{"$or": bson.A{
		bson.M{"total_price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
		bson.M{"plan.price": bson.M{"$type": bson.A{"double", "int", "decimal"}}},
	}}, func(doc bson.M) (bson.M, error) {
		set := bson.M{}
		if doc["total_price"] != nil && !isLongFen(doc["total_price"]) {
			fen, err := yuanValueToFen(doc["total_price"], false)
			if err != nil {
				return nil, err
			}
			set["total_price"] = fen
		}
		if plan := store.Sub(doc, "plan"); plan != nil && plan["price"] != nil && !isLongFen(plan["price"]) {
			fen, err := yuanValueToFen(plan["price"], false)
			if err != nil {
				return nil, err
			}
			set["plan.price"] = fen
		}
		return set, nil
	})
}

func convertMaintPlans(ctx context.Context, db *store.DB, run *Run) error {
	return convertNestedPrices(ctx, db, run, "ev_maintenance_station", "plans")
}

func convertHomeShares(ctx context.Context, db *store.DB, run *Run) error {
	return convertNestedPrices(ctx, db, run, "ev_home_pile", "shares")
}

func convertSwaps(ctx context.Context, db *store.DB, run *Run) error {
	return convertSimpleYuanField(ctx, db, run, "ev_battery_swap", "amount")
}

func convertVehicles(ctx context.Context, db *store.DB, run *Run) error {
	return convertSimpleYuanField(ctx, db, run, "ev_vehicle", "monthly_rent_price")
}

func convertStationPrices(ctx context.Context, db *store.DB, run *Run) error {
	return convertDocs(ctx, db, run, "ev_station", bson.M{"electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}}, func(doc bson.M) (bson.M, error) {
		if doc["electricity_price"] == nil || isDecimal(doc["electricity_price"]) {
			return nil, nil
		}
		return bson.M{"electricity_price": biz.CopyPrice(doc["electricity_price"])}, nil
	})
}

func convertSimpleYuanField(ctx context.Context, db *store.DB, run *Run, coll, field string) error {
	return convertDocs(ctx, db, run, coll, bson.M{field: bson.M{"$type": bson.A{"double", "int", "decimal"}}}, func(doc bson.M) (bson.M, error) {
		if doc[field] == nil || isLongFen(doc[field]) {
			return nil, nil
		}
		fen, err := yuanValueToFen(doc[field], false)
		if err != nil {
			return nil, err
		}
		return bson.M{field: fen}, nil
	})
}

func convertNestedPrices(ctx context.Context, db *store.DB, run *Run, coll, arr string) error {
	return convertDocs(ctx, db, run, coll, bson.M{arr + ".price": bson.M{"$type": bson.A{"double", "int", "decimal"}}}, func(doc bson.M) (bson.M, error) {
		items := store.SubList(doc, arr)
		if len(items) == 0 {
			return nil, nil
		}
		out := make([]bson.M, 0, len(items))
		changed := false
		for _, item := range items {
			cp := bson.M{}
			for k, v := range item {
				cp[k] = v
			}
			if item["price"] != nil && !isLongFen(item["price"]) {
				fen, err := yuanValueToFen(item["price"], false)
				if err != nil {
					return nil, err
				}
				cp["price"] = fen
				changed = true
			}
			out = append(out, cp)
		}
		if !changed {
			return nil, nil
		}
		return bson.M{arr: out}, nil
	})
}

func convertDocs(ctx context.Context, db *store.DB, run *Run, coll string, filter bson.M, conv func(bson.M) (bson.M, error)) error {
	for {
		docs, err := run.NextBatch(ctx, coll, filter)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		for _, doc := range docs {
			set, err := conv(doc)
			if err != nil {
				_ = run.LogAnomaly(doc["_id"], err.Error())
				return err
			}
			if len(set) == 0 {
				continue
			}
			cond := bson.M{"_id": doc["_id"]}
			for k, v := range filter {
				cond[k] = v
			}
			res, err := db.C(coll).UpdateOne(ctx, cond, bson.M{"$set": set})
			if err != nil {
				return err
			}
			if res.MatchedCount == 0 {
				continue
			}
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
}

func reconcileMoney(ctx context.Context, db *store.DB, run *Run) error {
	if err := leftoverOldMoneyTypes(ctx, db, run); err != nil {
		return err
	}
	rec, err := loadRecord(db, run.Version)
	if err != nil {
		return err
	}
	base := asMap(rec["baseline"])
	users, err := db.FindCtx(ctx, "sys_user", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	known := map[int64]float64{}
	for _, row := range asMapSlice(base["wallet_mismatch"]) {
		known[store.Int64(row, "user_id")] = store.Float(row, "delta")
	}
	userYuan := asMap(base["user_yuan"])
	for _, u := range users {
		uid := store.Int64(u, "user_id")
		w := store.Sub(u, "wallet")
		if w != nil && w["balance"] != nil && !isLongFen(w["balance"]) {
			if err := run.LogAnomaly(u["_id"], "余额仍不是整数分"); err != nil {
				return err
			}
			continue
		}
		fen := biz.SubFen(u, "wallet", "balance")
		if prev, ok := userYuan[strconv.FormatInt(uid, 10)]; ok {
			want, exact := biz.ExactFen(moneyAsFloat(prev))
			if !exact {
				want = biz.YuanToFen(moneyAsFloat(prev))
			}
			if fen != want {
				if err := run.LogAnomaly(u["_id"], fmt.Sprintf("用户 %d 余额分值与迁移前不一致", uid)); err != nil {
					return err
				}
			}
		}
		sum := int64(0)
		txns, err := db.FindCtx(ctx, "ev_wallet_txn", bson.M{"user_id": uid}, nil, 0, 0)
		if err != nil {
			return err
		}
		for _, t := range txns {
			sum += biz.Fen(t, "amount")
		}
		deltaYuan, isKnown := known[uid]
		if !isKnown {
			if fen != sum {
				if err := run.LogAnomaly(u["_id"], fmt.Sprintf("用户 %d 余额与流水合计不一致", uid)); err != nil {
					return err
				}
			}
			continue
		}
		wantDelta, _ := biz.ExactFen(deltaYuan)
		if fen-sum != wantDelta {
			if err := run.LogAnomaly(u["_id"], fmt.Sprintf("已知差额用户 %d 的差额发生变化", uid)); err != nil {
				return err
			}
		}
	}
	nowPaid, err := paidWithoutDeduct(ctx, db)
	if err != nil {
		return err
	}
	if !samePaidSet(asMapSlice(base["paid_without_deduct"]), mapSliceFromA(nowPaid)) {
		if err := run.LogAnomaly("paid_without_deduct", "没有扣款流水的已支付订单集合与迁移前不一致"); err != nil {
			return err
		}
	}
	for _, p := range asMapSlice(base["prices"]) {
		coll := store.Str(p, "coll")
		doc, err := db.FindOneCtx(ctx, coll, bson.M{"_id": p["id"]})
		if err != nil {
			if err := run.LogAnomaly(p["id"], "电价文档缺失"); err != nil {
				return err
			}
			continue
		}
		var got string
		if coll == "ev_station" {
			got = biz.PriceText(doc["electricity_price"])
			if !isDecimal(doc["electricity_price"]) {
				if err := run.LogAnomaly(p["id"], "站点电价不是 Decimal128"); err != nil {
					return err
				}
			}
		} else {
			st := store.Sub(doc, "station")
			if st != nil {
				got = biz.PriceText(st["electricity_price"])
				if st["electricity_price"] != nil && !isDecimal(st["electricity_price"]) {
					if err := run.LogAnomaly(p["id"], "订单快照电价不是 Decimal128"); err != nil {
						return err
					}
				}
			}
		}
		if got != store.Str(p, "text") {
			if err := run.LogAnomaly(p["id"], fmt.Sprintf("电价十进制值从 %s 变为 %s", store.Str(p, "text"), got)); err != nil {
				return err
			}
		}
	}
	return writeChargeRound2Report(ctx, db, run)
}

func writeChargeRound2Report(ctx context.Context, db *store.DB, run *Run) error {
	orders, err := db.FindCtx(ctx, "ev_charging_order", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	mismatch := int64(0)
	for _, o := range orders {
		if biz.Fen(o, "electricity_cost")+biz.Fen(o, "service_fee") != biz.Fen(o, "total_amount") {
			mismatch++
		}
	}
	return saveRecord(db, run.Version, bson.M{"charge_parts_mismatch": mismatch})
}

func leftoverOldMoneyTypes(ctx context.Context, db *store.DB, run *Run) error {
	return scanOldMoneyTypes(ctx, db, func(id any, msg string) error {
		return run.LogAnomaly(id, msg)
	})
}

func scanOldMoneyTypes(ctx context.Context, db *store.DB, report func(any, string) error) error {
	fields := []struct{ coll, field string }{
		{"sys_user", "wallet.balance"},
		{"ev_wallet_txn", "amount"}, {"ev_wallet_txn", "balance_before"}, {"ev_wallet_txn", "balance_after"},
		{"ev_charging_order", "payment_amount"}, {"ev_charging_order", "total_amount"},
		{"ev_charging_order", "electricity_cost"}, {"ev_charging_order", "service_fee"},
		{"ev_ride_order", "amount"}, {"ev_pass_product", "price"},
		{"ev_maintenance_appointment", "total_price"}, {"ev_maintenance_appointment", "plan.price"},
		{"ev_battery_swap", "amount"}, {"ev_vehicle", "monthly_rent_price"},
		{"ev_maintenance_station", "plans.price"}, {"ev_home_pile", "shares.price"},
	}
	for _, f := range fields {
		n, err := db.CountCtx(ctx, f.coll, bson.M{f.field: bson.M{"$type": bson.A{"double", "int", "decimal"}}})
		if err != nil {
			return err
		}
		if n > 0 {
			if err := report(f.coll+"."+f.field, fmt.Sprintf("仍有 %d 条旧类型金额", n)); err != nil {
				return err
			}
		}
	}
	n, err := db.CountCtx(ctx, "ev_station", bson.M{"electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}})
	if err != nil {
		return err
	}
	if n > 0 {
		if err := report("ev_station.electricity_price", fmt.Sprintf("仍有 %d 条旧类型电价", n)); err != nil {
			return err
		}
	}
	n, err = db.CountCtx(ctx, "ev_charging_order", bson.M{"station.electricity_price": bson.M{"$type": bson.A{"double", "int", "long", "string"}}})
	if err != nil {
		return err
	}
	if n > 0 {
		if err := report("ev_charging_order.station.electricity_price", fmt.Sprintf("仍有 %d 条旧类型快照电价", n)); err != nil {
			return err
		}
	}
	return nil
}

// RequireSettledMoneyTypes 在新版本启动时拒绝仍含旧类型金额或电价的库。
func RequireSettledMoneyTypes(database *store.DB) error {
	var first error
	err := scanOldMoneyTypes(context.Background(), database, func(id any, msg string) error {
		if first == nil {
			first = fmt.Errorf("发现旧类型金额或电价（%v：%s），拒绝启动。请按备份恢复后启动旧版本", id, msg)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return first
}

func appendRound2Originals(db *store.DB, version string, rows bson.A) error {
	_, err := db.C(migrationColl).UpdateOne(db.Ctx(), bson.M{"_id": version}, bson.M{"$push": bson.M{"round2_originals": bson.M{"$each": rows}}})
	return err
}

func setMoneyValidationLevel(ctx context.Context, db *store.DB, level string) error {
	for _, coll := range moneyCollections {
		exists, err := collectionExists(ctx, db, coll)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		cmd := bson.D{{Key: "collMod", Value: coll}, {Key: "validationLevel", Value: level}}
		if err := db.MDB.RunCommand(ctx, cmd).Err(); err != nil {
			return err
		}
	}
	return nil
}

func oldMoneyFilter(fields ...string) bson.M {
	ors := bson.A{}
	for _, f := range fields {
		ors = append(ors, bson.M{f: bson.M{"$type": bson.A{"double", "int", "decimal"}}})
	}
	return bson.M{"$or": ors}
}

func yuanValueToFen(v any, allowRound bool) (int64, error) {
	if fen, ok := v.(int64); ok {
		return fen, nil
	}
	yuan, ok := asYuanDouble(v)
	if !ok {
		return 0, fmt.Errorf("金额类型无法换算")
	}
	if allowRound {
		return biz.YuanToFen(biz.Round2(yuan)), nil
	}
	fen, exact := biz.ExactFen(yuan)
	if !exact {
		return 0, fmt.Errorf("金额 %v 无法精确换算成分", yuan)
	}
	return fen, nil
}

func asIntFen(v any) (int64, bool) {
	n, ok := v.(int64)
	return n, ok
}

func isLongFen(v any) bool {
	_, ok := v.(int64)
	return ok
}

func asYuanDouble(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int32:
		return float64(n), true
	case int:
		return float64(n), true
	case primitive.Decimal128:
		f, err := strconv.ParseFloat(n.String(), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func isDecimal(v any) bool {
	_, ok := v.(primitive.Decimal128)
	return ok
}

func nestedValue(doc bson.M, path string) any {
	cur := any(doc)
	start := 0
	for i := 0; i <= len(path); i++ {
		if i < len(path) && path[i] != '.' {
			continue
		}
		key := path[start:i]
		m, ok := cur.(bson.M)
		if !ok {
			if mm, ok2 := cur.(map[string]any); ok2 {
				m = bson.M(mm)
			} else {
				return nil
			}
		}
		cur = m[key]
		start = i + 1
	}
	return cur
}

func asMap(v any) bson.M {
	switch m := v.(type) {
	case bson.M:
		return m
	case map[string]any:
		return bson.M(m)
	default:
		return bson.M{}
	}
}

func asMapSlice(v any) []bson.M {
	switch s := v.(type) {
	case bson.A:
		return mapSliceFromA(s)
	case []bson.M:
		return s
	case []any:
		return mapSliceFromA(s)
	default:
		return nil
	}
}

func mapSliceFromA(v bson.A) []bson.M {
	out := make([]bson.M, 0, len(v))
	for _, item := range v {
		out = append(out, asMap(item))
	}
	return out
}

func moneyAsFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case int32:
		return float64(n)
	default:
		return store.Float(bson.M{"v": v}, "v")
	}
}

func samePaidSet(a, b []bson.M) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, row := range a {
		seen[store.Str(row, "kind")+":"+strconv.FormatInt(store.Int64(row, "id"), 10)]++
	}
	for _, row := range b {
		k := store.Str(row, "kind") + ":" + strconv.FormatInt(store.Int64(row, "id"), 10)
		if seen[k] == 0 {
			return false
		}
		seen[k]--
	}
	return true
}
