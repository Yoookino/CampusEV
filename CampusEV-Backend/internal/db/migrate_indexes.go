package db

import (
	"context"
	"fmt"
	"strings"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const versionIndexes = "b_indexes"

type indexSpec struct {
	coll    string
	name    string
	keys    bson.D
	unique  bool
	partial bson.M
	ttl     bool
	expire  int32
	dup     *dupCheck
}

type dupCheck struct {
	filter bson.M
	group  any
	label  string
}

func group2IndexSpecs() []indexSpec {
	return []indexSpec{
		{coll: "sys_user", name: "uk_user_id", keys: bson.D{{Key: "user_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"user_id": bson.M{"$exists": true}}, group: "$user_id", label: "user_id"}},
		{coll: "ev_vehicle", name: "uk_car_id", keys: bson.D{{Key: "car_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"car_id": bson.M{"$exists": true}}, group: "$car_id", label: "car_id"}},
		{coll: "ev_station", name: "uk_station_id", keys: bson.D{{Key: "station_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"station_id": bson.M{"$exists": true}}, group: "$station_id", label: "station_id"}},
		{coll: "ev_campus", name: "uk_campus_id", keys: bson.D{{Key: "id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"id": bson.M{"$exists": true}}, group: "$id", label: "id"}},
		{coll: "ev_school", name: "uk_school_id", keys: bson.D{{Key: "id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"id": bson.M{"$exists": true}}, group: "$id", label: "id"}},
		{coll: "ev_ride_order", name: "uk_ride_id", keys: bson.D{{Key: "ride_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"ride_id": bson.M{"$exists": true}}, group: "$ride_id", label: "ride_id"}},
		{coll: "ev_charging_order", name: "uk_order_id", keys: bson.D{{Key: "order_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"order_id": bson.M{"$exists": true}}, group: "$order_id", label: "order_id"}},
		{coll: "ev_battery", name: "uk_battery_id", keys: bson.D{{Key: "battery_id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"battery_id": bson.M{"$exists": true}}, group: "$battery_id", label: "battery_id"}},
		{coll: "ev_user_pass", name: "uk_user_pass_id", keys: bson.D{{Key: "id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"id": bson.M{"$exists": true}}, group: "$id", label: "id"}},
		{coll: "ev_rfid_pass", name: "uk_rfid_pass_id", keys: bson.D{{Key: "id", Value: 1}}, unique: true,
			dup: &dupCheck{filter: bson.M{"id": bson.M{"$exists": true}}, group: "$id", label: "id"}},

		{coll: "ev_rfid_pass", name: "idx_rfid_user_id", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_rfid_access_log", name: "idx_access_pass_id", keys: bson.D{{Key: "pass_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_fault_report", name: "idx_fault_user_id", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_fault_report", name: "idx_fault_car_id", keys: bson.D{{Key: "car_id", Value: 1}}},
		{coll: "ev_maintenance_appointment", name: "idx_maint_user_id", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_credit_log", name: "idx_credit_user_id", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_tire_pressure", name: "idx_tire_car_id", keys: bson.D{{Key: "car_id", Value: 1}, {Key: "id", Value: -1}}},
		{coll: "ev_swap_cabinet", name: "idx_cabinet_campus_id", keys: bson.D{{Key: "campus_id", Value: 1}, {Key: "id", Value: 1}}},
		{coll: "ev_swap_cabinet", name: "idx_cabinet_station_status", keys: bson.D{{Key: "station_id", Value: 1}, {Key: "status", Value: 1}}},
		{coll: "ev_home_pile", name: "idx_home_pile_user", keys: bson.D{{Key: "user_id", Value: 1}}},
		{coll: "ev_learning_record", name: "idx_learning_user_video_time", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "video_id", Value: 1}, {Key: "create_time", Value: 1}}},
		{coll: "ev_battery_swap", name: "idx_swap_user_id", keys: bson.D{{Key: "user_id", Value: 1}, {Key: "swap_id", Value: -1}}},
		{coll: "ev_order_lock", name: "idx_lock_order", keys: bson.D{{Key: "order_type", Value: 1}, {Key: "order_id", Value: 1}, {Key: "status", Value: 1}}},

		{coll: "ev_rfid_pass", name: "uk_private_vehicle_id", keys: bson.D{{Key: "private_vehicle.id", Value: 1}}, unique: true,
			partial: bson.M{"private_vehicle.id": bson.M{"$gt": 0}},
			dup:     &dupCheck{filter: bson.M{"private_vehicle.id": bson.M{"$gt": 0}}, group: "$private_vehicle.id", label: "private_vehicle.id"}},
		{coll: "ev_order_lock", name: "uk_active_vehicle_lock", keys: bson.D{{Key: "vehicle_id", Value: 1}}, unique: true,
			partial: bson.M{"status": 1},
			dup:     &dupCheck{filter: bson.M{"status": 1}, group: "$vehicle_id", label: "vehicle_id"}},
		{coll: "ev_ride_order", name: "idx_pass_usage_pass", keys: bson.D{{Key: "pass_usage.user_pass_id", Value: 1}},
			partial: bson.M{"pass_usage.user_pass_id": bson.M{"$gt": 0}}},
		{coll: "ev_ride_order", name: "uk_active_ride_user", keys: bson.D{{Key: "user_id", Value: 1}}, unique: true,
			partial: bson.M{"status": 1},
			dup:     &dupCheck{filter: bson.M{"status": 1}, group: "$user_id", label: "user_id"}},
		{coll: "ev_ride_order", name: "uk_active_ride_car", keys: bson.D{{Key: "car_id", Value: 1}}, unique: true,
			partial: bson.M{"status": 1},
			dup:     &dupCheck{filter: bson.M{"status": 1}, group: "$car_id", label: "car_id"}},
		{coll: "ev_charging_order", name: "uk_active_charge_user", keys: bson.D{{Key: "user_id", Value: 1}}, unique: true,
			partial: bson.M{"order_type": 1},
			dup:     &dupCheck{filter: bson.M{"order_type": 1}, group: "$user_id", label: "user_id"}},
		{coll: "ev_charging_order", name: "uk_active_charge_car", keys: bson.D{{Key: "car_id", Value: 1}}, unique: true,
			partial: bson.M{"order_type": 1},
			dup:     &dupCheck{filter: bson.M{"order_type": 1}, group: "$car_id", label: "car_id"}},
		{coll: "ev_charging_order", name: "uk_active_charge_pile", keys: bson.D{{Key: "pile_id", Value: 1}}, unique: true,
			partial: bson.M{"order_type": 1},
			dup:     &dupCheck{filter: bson.M{"order_type": 1}, group: "$pile_id", label: "pile_id"}},

		{coll: "ev_sms_code", name: "ttl_sms_expire", keys: bson.D{{Key: "expire_time", Value: 1}}, ttl: true, expire: 0},
		{coll: "ev_weather", name: "ttl_weather_expire", keys: bson.D{{Key: "expire_at", Value: 1}}, ttl: true, expire: 0},
		{coll: "ev_rfid_access_log", name: "ttl_access_time", keys: bson.D{{Key: "access_time", Value: 1}}, ttl: true, expire: 180 * 24 * 3600},
	}
}

func indexesVersion() Version {
	return Version{
		ID:          versionIndexes,
		Collections: indexVersionCollections(),
		Apply:       applyIndexesVersion,
		Pending:     map[string]bson.M{},
	}
}

func indexVersionCollections() []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range group2IndexSpecs() {
		if !seen[s.coll] {
			seen[s.coll] = true
			out = append(out, s.coll)
		}
	}
	for _, coll := range []string{"sys_user", "ev_ride_order", "ev_wallet_txn", "ev_order_lock", "ev_user_pass", "ev_vehicle", "ev_station", "ev_charging_order", "ev_fault_report", "ev_rfid_pass", "ev_maintenance_appointment"} {
		if !seen[coll] {
			seen[coll] = true
			out = append(out, coll)
		}
	}
	return out
}

func applyIndexesVersion(ctx context.Context, db *store.DB, run *Run) error {
	if err := refuseLockTTL(ctx, db); err != nil {
		return err
	}
	specs := group2IndexSpecs()
	start := 0
	if p, ok := run.Progress["indexes"]; ok && p.LastID != nil {
		last := fmt.Sprint(p.LastID)
		for i, s := range specs {
			if s.name == last {
				start = i + 1
				break
			}
		}
	}
	for i := start; i < len(specs); i++ {
		spec := specs[i]
		if spec.dup != nil {
			dups, err := findDuplicateKeys(ctx, db, spec.coll, spec.dup.filter, spec.dup.group)
			if err != nil {
				return err
			}
			if len(dups) > 0 {
				msg := fmt.Sprintf("唯一索引 %s.%s 发现重复 %s: %s", spec.coll, spec.name, spec.dup.label, strings.Join(dups, ","))
				if err := run.LogAnomaly(spec.name, msg); err != nil {
					return err
				}
				return fmt.Errorf("%s", msg)
			}
		}
		if err := ensureIndexSpec(ctx, db, spec); err != nil {
			return err
		}
		if err := markIndexProgress(run, spec.name); err != nil {
			return err
		}
	}
	if err := applyLooseValidators(ctx, db); err != nil {
		return err
	}
	return refuseLockTTL(ctx, db)
}

func markIndexProgress(run *Run, name string) error {
	run.LastColl = "indexes"
	run.LastID = name
	p := run.Progress["indexes"]
	p.LastID = name
	p.Processed++
	if run.Progress == nil {
		run.Progress = map[string]collProgress{}
	}
	run.Progress["indexes"] = p
	run.Processed++
	run.batchesRun++
	if err := run.SaveProgress(); err != nil {
		return err
	}
	if run.StopAfter > 0 && run.batchesRun >= run.StopAfter {
		return ErrInterrupted
	}
	return nil
}

func findDuplicateKeys(ctx context.Context, db *store.DB, coll string, filter bson.M, group any) ([]string, error) {
	exists, err := collectionExists(ctx, db, coll)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	cur, err := db.C(coll).Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$group", Value: bson.M{"_id": group, "n": bson.M{"$sum": 1}, "ids": bson.M{"$push": "$_id"}}}},
		{{Key: "$match", Value: bson.M{"n": bson.M{"$gt": 1}}}},
	})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []string
	for cur.Next(ctx) {
		var row bson.M
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("%v%v", row["_id"], row["ids"]))
	}
	return out, cur.Err()
}

func ensureIndexSpec(ctx context.Context, db *store.DB, spec indexSpec) error {
	existing, err := listIndexDocs(ctx, db, spec.coll)
	if err != nil {
		return err
	}
	for _, idx := range existing {
		if store.Str(idx, "name") != spec.name {
			continue
		}
		if !indexMatchesSpec(idx, spec) {
			return fmt.Errorf("索引 %s.%s 已存在但定义不同，拒绝覆盖", spec.coll, spec.name)
		}
		return nil
	}
	opt := options.Index().SetName(spec.name)
	if spec.unique {
		opt.SetUnique(true)
	}
	if spec.partial != nil {
		opt.SetPartialFilterExpression(spec.partial)
	}
	if spec.ttl {
		opt.SetExpireAfterSeconds(spec.expire)
	}
	_, err = db.C(spec.coll).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: spec.keys, Options: opt})
	if err != nil {
		return fmt.Errorf("index %s.%s: %w", spec.coll, spec.name, err)
	}
	return nil
}

func listIndexDocs(ctx context.Context, db *store.DB, coll string) ([]bson.M, error) {
	exists, err := collectionExists(ctx, db, coll)
	if err != nil {
		return nil, err
	}
	if !exists {
		if err := db.MDB.CreateCollection(ctx, coll); err != nil && !strings.Contains(err.Error(), "already exists") {
			return nil, err
		}
	}
	cur, err := db.C(coll).Indexes().List(ctx)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []bson.M
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func indexMatchesSpec(idx bson.M, spec indexSpec) bool {
	if !keysEqual(idx["key"], spec.keys) {
		return false
	}
	unique, _ := idx["unique"].(bool)
	if unique != spec.unique {
		return false
	}
	if spec.ttl {
		got, ok := expireSeconds(idx["expireAfterSeconds"])
		if !ok || got != spec.expire {
			return false
		}
	}
	if spec.partial != nil {
		if !partialEqual(idx["partialFilterExpression"], spec.partial) {
			return false
		}
	} else if idx["partialFilterExpression"] != nil {
		return false
	}
	return true
}

func expireSeconds(v any) (int32, bool) {
	switch n := v.(type) {
	case int32:
		return n, true
	case int64:
		return int32(n), true
	case int:
		return int32(n), true
	case float64:
		return int32(n), true
	default:
		return 0, false
	}
}

func keysEqual(got any, want bson.D) bool {
	switch k := got.(type) {
	case bson.D:
		if len(k) != len(want) {
			return false
		}
		for i := range want {
			if k[i].Key != want[i].Key || fmt.Sprint(k[i].Value) != fmt.Sprint(want[i].Value) {
				return false
			}
		}
		return true
	case bson.M:
		if len(k) != len(want) {
			return false
		}
		for _, e := range want {
			if fmt.Sprint(k[e.Key]) != fmt.Sprint(e.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func partialEqual(got any, want bson.M) bool {
	gb, err1 := bson.Marshal(got)
	wb, err2 := bson.Marshal(want)
	if err1 != nil || err2 != nil {
		return false
	}
	var gm, wm bson.M
	if bson.Unmarshal(gb, &gm) != nil || bson.Unmarshal(wb, &wm) != nil {
		return false
	}
	return fmt.Sprint(normalizeNums(gm)) == fmt.Sprint(normalizeNums(wm))
}

func normalizeNums(v any) any {
	switch x := v.(type) {
	case bson.M:
		out := bson.M{}
		for k, val := range x {
			out[k] = normalizeNums(val)
		}
		return out
	case bson.D:
		out := bson.M{}
		for _, e := range x {
			out[e.Key] = normalizeNums(e.Value)
		}
		return out
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
		return x
	default:
		return x
	}
}

func refuseLockTTL(ctx context.Context, db *store.DB) error {
	idxs, err := listIndexDocs(ctx, db, "ev_order_lock")
	if err != nil {
		return err
	}
	for _, idx := range idxs {
		if _, ok := idx["expireAfterSeconds"]; ok {
			return fmt.Errorf("ev_order_lock 不应有 TTL 索引 %s", store.Str(idx, "name"))
		}
	}
	return nil
}
