package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// legacyCollections 是文档模型 v6 移除的顶层集合，迁移后改名为 legacy_<name>。
var legacyCollections = []string{
	"ev_wallet", "ev_credit_account", "ev_realname", "ev_driver_license",
	"ev_private_vehicle", "ev_pass_usage", "ev_pile", "ev_speed_period",
	"ev_home_pile_share", "ev_maintenance_plan", "ev_brake_rating",
}

// EnsureDocModelV6 幂等迁移到文档模型 v6：内嵌子文档、回填订单快照、旧集合改名。
func EnsureDocModelV6(db *store.DB) error {
	if doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "doc_model_v6"}); err == nil && store.Str(doc, "v") == "1" {
		return ensureSpeedPeriodsDoc(db)
	}
	if err := ensureSpeedPeriodsDoc(db); err != nil {
		return err
	}
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	legacy := false
	for _, n := range legacyCollections {
		if have[n] {
			legacy = true
			break
		}
	}
	if legacy {
		if err := refuseExistingLegacyTargets(db, have); err != nil {
			return err
		}
		if err := migrateLegacyV6(db, have); err != nil {
			return err
		}
	}
	n, err := countV6Anomalies(db)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("V6 迁移仍有 %d 条异常，未标记完成", n)
	}
	return writeFlag(db, "doc_model_v6", "1")
}

func countV6Anomalies(db *store.DB) (int64, error) {
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{"name": "ev_migrate_anomaly"})
	if err != nil {
		return 0, err
	}
	if len(names) == 0 {
		return 0, nil
	}
	return db.Count("ev_migrate_anomaly", bson.M{"version": "v6_schema"})
}

func recordV6Anomaly(db *store.DB, docID any, message string) error {
	_, err := db.C("ev_migrate_anomaly").InsertOne(db.Ctx(), bson.M{
		"version": "v6_schema", "doc_id": docID, "message": message, "create_time": time.Now().UTC(),
	})
	return err
}

func ensureSpeedPeriodsDoc(db *store.DB) error {
	_, err := db.C("ev_config").UpdateOne(db.Ctx(), bson.M{"_id": "speed_periods"},
		bson.M{"$setOnInsert": bson.M{"periods": []bson.M{}}},
		options.Update().SetUpsert(true))
	return err
}

func writeFlag(db *store.DB, k, v string) error {
	_, err := db.C("ev_schema_flag").UpdateOne(db.Ctx(), bson.M{"k": k},
		bson.M{"$set": bson.M{"k": k, "v": v}, "$setOnInsert": bson.M{"_id": k}},
		options.Update().SetUpsert(true))
	return err
}

func migrateLegacyV6(db *store.DB, have map[string]bool) error {
	steps := []func(*store.DB) error{
		migrateUserEmbedsV6,
		migrateRfidPrivateVehiclesV6,
		migratePassUsagesV6,
		migratePilesToStationsV6,
		migrateSpeedPeriodsV6,
		migrateHomePileSharesV6,
		migrateMaintenancePlansV6,
		migrateBrakeRatingsV6,
		backfillSnapshotsV6,
	}
	for _, fn := range steps {
		if err := fn(db); err != nil {
			return err
		}
	}
	return renameLegacyCollections(db, have)
}

func pickFields(src bson.M, keys ...string) bson.M {
	out := bson.M{}
	for _, k := range keys {
		if v, ok := src[k]; ok {
			out[k] = v
		}
	}
	return out
}

func migrateUserEmbedsV6(db *store.DB) error {
	if docs, err := db.Find("ev_wallet", bson.M{}, nil, 0, 0); err != nil {
		return err
	} else {
		for _, d := range docs {
			uid := store.Int64(d, "user_id")
			if uid == 0 {
				uid = store.Int64(d, "_id")
			}
			n, err := db.Count("sys_user", bson.M{"user_id": uid})
			if err != nil {
				return err
			}
			if n == 0 {
				_ = recordV6Anomaly(db, d["_id"], fmt.Sprintf("旧钱包找不到用户 user_id=%d", uid))
				return fmt.Errorf("旧钱包找不到用户 user_id=%d，停止迁移", uid)
			}
			sub := pickFields(d, "balance", "updated_at")
			if _, ok := sub["balance"]; !ok {
				sub["balance"] = 0.0
			}
			if _, ok := sub["updated_at"]; !ok {
				sub["updated_at"] = time.Now()
			}
			if _, err := db.SetIfMissing("sys_user", bson.M{"user_id": uid}, "wallet", sub); err != nil {
				return err
			}
		}
	}
	if docs, err := db.Find("ev_credit_account", bson.M{}, nil, 0, 0); err != nil {
		return err
	} else {
		for _, d := range docs {
			uid := store.Int64(d, "user_id")
			if uid == 0 {
				uid = store.Int64(d, "_id")
			}
			sub := pickFields(d, "score", "academic_year", "updated_at")
			if _, ok := sub["score"]; !ok {
				sub["score"] = 100
			}
			if _, ok := sub["updated_at"]; !ok {
				sub["updated_at"] = time.Now()
			}
			if _, err := db.SetIfMissing("sys_user", bson.M{"user_id": uid}, "credit", sub); err != nil {
				return err
			}
		}
	}
	if docs, err := db.Find("ev_realname", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0); err != nil {
		return err
	} else {
		byUser := map[int64]int{}
		for _, d := range docs {
			uid := store.Int64(d, "user_id")
			if uid == 0 {
				continue
			}
			byUser[uid]++
		}
		for uid, n := range byUser {
			if n > 1 {
				_ = recordV6Anomaly(db, uid, fmt.Sprintf("同一用户多条旧实名 user_id=%d count=%d", uid, n))
				return fmt.Errorf("同一用户多条旧实名 user_id=%d，停止迁移", uid)
			}
		}
		for _, d := range docs {
			uid := store.Int64(d, "user_id")
			if uid == 0 {
				continue
			}
			sub := pickFields(d,
				"id", "id_type", "real_name", "id_number", "id_front_img", "id_back_img",
				"student_no", "school_id", "campus_id", "student_card_img", "status",
				"reject_reason", "reviewer", "reviewed_at", "create_time", "update_time")
			if _, err := db.SetIfMissing("sys_user", bson.M{"user_id": uid}, "realname", sub); err != nil {
				return err
			}
		}
	}
	if docs, err := db.Find("ev_driver_license", bson.M{}, bson.D{{Key: "id", Value: -1}}, 0, 0); err != nil {
		return err
	} else {
		for _, d := range docs {
			uid := store.Int64(d, "user_id")
			if uid == 0 {
				continue
			}
			sub := pickFields(d,
				"id", "license_no", "license_class", "valid_from", "valid_until",
				"image_path", "status", "reject_reason", "reviewer", "reviewed_at",
				"create_time", "update_time")
			if _, err := db.SetIfMissing("sys_user", bson.M{"user_id": uid}, "driver_license", sub); err != nil {
				return err
			}
		}
	}
	return nil
}

func migrateRfidPrivateVehiclesV6(db *store.DB) error {
	docs, err := db.Find("ev_private_vehicle", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	for _, d := range docs {
		passID := store.Int64(d, "rfid_pass_id")
		if passID == 0 {
			continue
		}
		sub := pickFields(d,
			"id", "user_id", "plate_city", "plate_no", "brand", "model", "color",
			"vin", "rfid_pass_id", "status", "create_time")
		if _, err := db.SetIfMissing("ev_rfid_pass", bson.M{"id": passID}, "private_vehicle", sub); err != nil {
			return err
		}
	}
	return nil
}

func migratePassUsagesV6(db *store.DB) error {
	docs, err := db.Find("ev_pass_usage", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	// 旧集合不存在或为空时不触碰父子文档，避免重跑把已迁移的 usages 覆盖为 []。
	if len(docs) == 0 {
		return nil
	}
	for _, d := range docs {
		passID := store.Int64(d, "user_pass_id")
		rid := store.Int64(d, "ride_id")
		if passID == 0 {
			continue
		}
		elem := bson.M{"ride_id": rid, "used_at": d["used_at"]}
		_, err := db.C("ev_user_pass").UpdateOne(db.Ctx(),
			bson.M{"id": passID, "usages.ride_id": bson.M{"$ne": rid}},
			bson.M{"$push": bson.M{"usages": bson.M{"$each": []any{elem}, "$slice": -100}}})
		if err != nil {
			return err
		}
	}
	_, _ = db.SetMany("ev_user_pass", bson.M{"usages": bson.M{"$exists": false}}, bson.M{"usages": []bson.M{}})
	return nil
}

func migratePilesToStationsV6(db *store.DB) error {
	campuses := findByKey(db, "ev_campus", "id")
	stations := findByKey(db, "ev_station", "station_id")
	piles, err := db.Find("ev_pile", bson.M{}, bson.D{{Key: "pile_id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	// 旧集合不存在或为空时跳过，避免重跑清空站点已嵌入的 piles。
	if len(piles) == 0 {
		return nil
	}
	grouped := map[int64][]bson.M{}
	for _, p := range piles {
		sid := store.Int64(p, "station_id")
		grouped[sid] = append(grouped[sid], pickFields(p,
			"pile_id", "station_id", "pile_name", "pile_no", "pile_type", "pile_state",
			"voltage", "rate", "capacity", "addr", "franchisees", "license_tag", "create_time"))
	}
	for sid, st := range stations {
		if _, ok := st["piles"]; ok {
			continue
		}
		ps := grouped[sid]
		if ps == nil {
			ps = []bson.M{}
		}
		campusID := store.Int64(st, "campus_id")
		name := ""
		if c, ok := campuses[campusID]; ok {
			name = store.Str(c, "name")
		}
		fields := bson.M{
			"piles":  ps,
			"campus": bson.M{"id": campusID, "name": name},
		}
		if _, err := db.Set("ev_station", bson.M{"station_id": sid}, fields); err != nil {
			return err
		}
	}
	return nil
}

func migrateSpeedPeriodsV6(db *store.DB) error {
	docs, err := db.Find("ev_speed_period", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	periods := make([]bson.M, 0, len(docs))
	for _, d := range docs {
		periods = append(periods, pickFields(d,
			"id", "campus_id", "name", "days_of_week", "start_time", "end_time",
			"max_speed", "enabled", "create_time"))
	}
	_, err = db.C("ev_config").UpdateOne(db.Ctx(), bson.M{"_id": "speed_periods"},
		bson.M{"$set": bson.M{"periods": periods}}, options.Update().SetUpsert(true))
	return err
}

func migrateHomePileSharesV6(db *store.DB) error {
	piles := findByKey(db, "ev_home_pile", "id")
	shares, err := db.Find("ev_home_pile_share", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	// 旧集合不存在或为空时跳过，避免重跑清空已嵌入的 shares。
	if len(shares) == 0 {
		return nil
	}
	grouped := map[int64][]bson.M{}
	for _, s := range shares {
		hp := store.Int64(s, "home_pile_id")
		grouped[hp] = append(grouped[hp], pickFields(s,
			"id", "home_pile_id", "owner_user_id", "address", "price", "available", "create_time"))
	}
	for id := range piles {
		arr := grouped[id]
		if arr == nil {
			arr = []bson.M{}
		}
		if _, err := db.Set("ev_home_pile", bson.M{"id": id}, bson.M{"shares": arr}); err != nil {
			return err
		}
	}
	return nil
}

func migrateMaintenancePlansV6(db *store.DB) error {
	stations := findByKey(db, "ev_maintenance_station", "id")
	plans, err := db.Find("ev_maintenance_plan", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	// 旧集合不存在或为空时跳过，避免重跑清空已嵌入的 plans。
	if len(plans) == 0 {
		return nil
	}
	grouped := map[int64][]bson.M{}
	for _, p := range plans {
		sid := store.Int64(p, "station_id")
		grouped[sid] = append(grouped[sid], pickFields(p,
			"id", "station_id", "plan_name", "maintenance_type", "price", "duration", "create_time"))
	}
	for id := range stations {
		arr := grouped[id]
		if arr == nil {
			arr = []bson.M{}
		}
		if _, err := db.Set("ev_maintenance_station", bson.M{"id": id}, bson.M{"plans": arr}); err != nil {
			return err
		}
	}
	return nil
}

func migrateBrakeRatingsV6(db *store.DB) error {
	docs, err := db.Find("ev_brake_rating", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}

	for _, d := range docs {
		rid := store.Int64(d, "ride_id")
		sub := pickFields(d, "id", "user_id", "car_id", "ride_id", "score", "comment", "create_time")
		switch {
		case rid > 0:
			n, err := db.Count("ev_ride_order", bson.M{"ride_id": rid})
			if err != nil {
				return err
			}
			if n == 0 {
				if err := recordV6Anomaly(db, d["_id"], fmt.Sprintf("孤立刹车评分找不到骑行单 ride_id=%d，保留原记录", rid)); err != nil {
					return err
				}
				continue
			}
			if _, err := db.SetIfMissing("ev_ride_order", bson.M{"ride_id": rid}, "brake_rating", sub); err != nil {
				return err
			}
		case rid < 0:
			n, err := db.Count("ev_maintenance_appointment", bson.M{"id": -rid})
			if err != nil {
				return err
			}
			if n == 0 {
				if err := recordV6Anomaly(db, d["_id"], fmt.Sprintf("孤立刹车评分找不到维保预约 id=%d，保留原记录", -rid)); err != nil {
					return err
				}
				continue
			}
			if _, err := db.SetIfMissing("ev_maintenance_appointment", bson.M{"id": -rid}, "brake_rating", sub); err != nil {
				return err
			}
		default:
			if err := recordV6Anomaly(db, d["_id"], "孤立刹车评分缺少 ride_id，保留原记录"); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- 快照构建器（迁移与种子共用） ----

func snapUser(u bson.M) bson.M {
	if u == nil {
		return nil
	}
	return bson.M{
		"user_id":     store.Int64(u, "user_id"),
		"nick_name":   store.Str(u, "nick_name"),
		"phonenumber": store.Str(u, "phonenumber"),
	}
}

func snapCarBrief(v bson.M) bson.M {
	if v == nil {
		return nil
	}
	return bson.M{
		"car_id":      store.Int64(v, "car_id"),
		"car_name":    store.Str(v, "car_name"),
		"license_tag": store.Str(v, "license_tag"),
	}
}

func snapCarRide(v bson.M) bson.M {
	if v == nil {
		return nil
	}
	return bson.M{
		"car_id":       store.Int64(v, "car_id"),
		"car_name":     store.Str(v, "car_name"),
		"license_tag":  store.Str(v, "license_tag"),
		"plate_city":   store.Str(v, "plate_city"),
		"plate_nature": store.Int64(v, "plate_nature"),
		"car_models":   store.Str(v, "car_models"),
	}
}

func snapCarCharge(v bson.M) bson.M {
	if v == nil {
		return nil
	}
	m := snapCarRide(v)
	m["battery_capacity"] = store.Float(v, "battery_capacity")
	return m
}

func snapCampus(c bson.M) bson.M {
	if c == nil {
		return nil
	}
	return bson.M{"id": store.Int64(c, "id"), "name": store.Str(c, "name")}
}

func snapStationBrief(st bson.M) bson.M {
	if st == nil {
		return nil
	}
	return bson.M{
		"station_id":   store.Int64(st, "station_id"),
		"station_name": store.Str(st, "station_name"),
	}
}

func snapStationCharge(st bson.M) bson.M {
	if st == nil {
		return nil
	}
	return bson.M{
		"station_id":        store.Int64(st, "station_id"),
		"station_name":      store.Str(st, "station_name"),
		"electricity_price": biz.CopyPrice(st["electricity_price"]),
	}
}

func snapStationVehicle(st bson.M) bson.M {
	if st == nil {
		return nil
	}
	return bson.M{
		"station_id":   store.Int64(st, "station_id"),
		"station_name": store.Str(st, "station_name"),
		"longitude":    store.Float(st, "longitude"),
		"latitude":     store.Float(st, "latitude"),
	}
}

func snapPile(p bson.M) bson.M {
	if p == nil {
		return nil
	}
	return bson.M{
		"pile_id":   store.Int64(p, "pile_id"),
		"pile_name": store.Str(p, "pile_name"),
		"pile_no":   store.Str(p, "pile_no"),
		"rate":      store.Int64(p, "rate"),
		"capacity":  store.Float(p, "capacity"),
	}
}

func snapBattery(b bson.M) bson.M {
	if b == nil {
		return nil
	}
	return bson.M{
		"battery_id": store.Int64(b, "battery_id"),
		"battery_no": store.Str(b, "battery_no"),
		"soc":        store.Int64(b, "soc"),
		"health":     store.Int64(b, "health"),
	}
}

func snapCabinet(c bson.M) bson.M {
	if c == nil {
		return nil
	}
	return bson.M{
		"id":         store.Int64(c, "id"),
		"name":       store.Str(c, "name"),
		"cabinet_no": store.Str(c, "cabinet_no"),
	}
}

func snapMaintStation(st bson.M) bson.M {
	if st == nil {
		return nil
	}
	return bson.M{
		"id":                   store.Int64(st, "id"),
		"service_station_name": store.Str(st, "service_station_name"),
	}
}

func snapPlan(p bson.M) bson.M {
	if p == nil {
		return nil
	}
	return bson.M{
		"id":               store.Int64(p, "id"),
		"plan_name":        store.Str(p, "plan_name"),
		"maintenance_type": store.Int64(p, "maintenance_type"),
		"price":            store.Float(p, "price"),
		"duration":         store.Int64(p, "duration"),
	}
}

func normalizeImages(v any) []string {
	switch x := v.(type) {
	case nil:
		return []string{}
	case []string:
		if x == nil {
			return []string{}
		}
		return x
	case []any:
		out := []string{}
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case bson.A:
		out := []string{}
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		s := strings.TrimSpace(x)
		if s == "" || s == "[]" || s == "null" {
			return []string{}
		}
		var arr []string
		if err := json.Unmarshal([]byte(s), &arr); err == nil {
			return arr
		}
		return []string{s}
	default:
		return []string{}
	}
}

func findByKey(db *store.DB, coll, key string) map[int64]bson.M {
	docs, err := db.Find(coll, bson.M{}, nil, 0, 0)
	out := map[int64]bson.M{}
	if err != nil {
		return out
	}
	for _, d := range docs {
		out[store.Int64(d, key)] = d
	}
	return out
}

func maxSubDocID(db *store.DB, coll, subKey string) int64 {
	docs, err := db.Find(coll, bson.M{subKey: bson.M{"$exists": true}}, nil, 0, 0)
	if err != nil {
		return 0
	}
	var max int64
	for _, d := range docs {
		if id := store.SubInt(d, subKey, "id"); id > max {
			max = id
		}
	}
	return max
}

func maxArrayID(db *store.DB, coll, arrKey, field string) int64 {
	docs, err := db.Find(coll, bson.M{arrKey: bson.M{"$exists": true}}, nil, 0, 0)
	if err != nil {
		return 0
	}
	var max int64
	for _, d := range docs {
		for _, item := range store.SubList(d, arrKey) {
			if id := store.Int64(item, field); id > max {
				max = id
			}
		}
	}
	return max
}

func setMissingFields(db *store.DB, coll string, filter bson.M, doc bson.M, fields bson.M) error {
	upd := bson.M{}
	for k, v := range fields {
		if _, ok := doc[k]; !ok {
			upd[k] = v
		}
	}
	if len(upd) == 0 {
		return nil
	}
	_, err := db.Set(coll, filter, upd)
	return err
}

func healthLabelV6(score int) string {
	if score >= 80 {
		return "良好"
	}
	if score >= 60 {
		return "注意"
	}
	return "较差"
}

func buildVehicleHealthV6(doc bson.M, now time.Time) bson.M {
	score := 80
	if v, ok := doc["health_score"]; ok && v != nil {
		score = int(store.Int64(doc, "health_score"))
	}
	label := store.Str(doc, "health_label")
	if label == "" {
		label = healthLabelV6(score)
	}
	brake := 80
	if v, ok := doc["brake_score"]; ok && v != nil {
		brake = int(store.Int64(doc, "brake_score"))
	}
	soc := 80
	if v, ok := doc["battery_soc"]; ok && v != nil {
		soc = int(store.Int64(doc, "battery_soc"))
	}
	return bson.M{
		"score": score, "label": label, "tire_score": 90, "battery_score": 80,
		"brake_score": brake, "battery_soc": soc, "battery_health": 100,
		"battery_status": 0, "tire_warning": 0, "brake_count": 0,
		"offline": false, "offline_reason": "", "updated_at": now,
	}
}

func backfillSnapshotsV6(db *store.DB) error {
	now := time.Now()
	users := findByKey(db, "sys_user", "user_id")
	cars := findByKey(db, "ev_vehicle", "car_id")
	campuses := findByKey(db, "ev_campus", "id")
	stations := findByKey(db, "ev_station", "station_id")
	cabinets := findByKey(db, "ev_swap_cabinet", "id")
	batteries := findByKey(db, "ev_battery", "battery_id")
	maintStations := findByKey(db, "ev_maintenance_station", "id")

	pileByID := map[int64]bson.M{}
	for _, st := range stations {
		for _, p := range store.SubList(st, "piles") {
			pileByID[store.Int64(p, "pile_id")] = p
		}
	}

	// sys_user.campus
	for uid, u := range users {
		if _, ok := u["campus"]; ok {
			continue
		}
		cid := store.Int64(u, "campus_id")
		campus := campuses[cid]
		var snap bson.M
		if campus != nil {
			snap = snapCampus(campus)
		} else {
			snap = bson.M{"id": cid, "name": ""}
		}
		if _, err := db.Set("sys_user", bson.M{"user_id": uid}, bson.M{"campus": snap}); err != nil {
			return err
		}
	}

	// ev_station.campus
	for sid, st := range stations {
		if _, ok := st["campus"]; ok {
			continue
		}
		cid := store.Int64(st, "campus_id")
		name := ""
		if c := campuses[cid]; c != nil {
			name = store.Str(c, "name")
		}
		if _, err := db.Set("ev_station", bson.M{"station_id": sid}, bson.M{"campus": bson.M{"id": cid, "name": name}}); err != nil {
			return err
		}
	}

	// ev_vehicle: campus / station / health / search_terms，并清理平铺健康字段
	carsList, err := db.Find("ev_vehicle", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, car := range carsList {
		cid := store.Int64(car, "car_id")
		set := bson.M{}
		if _, ok := car["campus"]; !ok {
			campus := campuses[store.Int64(car, "campus_id")]
			if campus != nil {
				set["campus"] = snapCampus(campus)
			}
		}
		if _, ok := car["station"]; !ok {
			csid := store.Int64(car, "current_station_id")
			if csid > 0 && stations[csid] != nil {
				set["station"] = snapStationVehicle(stations[csid])
			} else {
				set["station"] = nil
			}
		}
		if _, ok := car["health"]; !ok {
			set["health"] = buildVehicleHealthV6(car, now)
		}
		terms := store.VehicleSearchTerms(car)
		if len(store.Strings(car, "search_terms")) == 0 {
			set["search_terms"] = terms
		}
		unset := bson.M{}
		for _, k := range []string{"health_score", "health_label", "brake_score", "battery_soc"} {
			if _, ok := car[k]; ok {
				unset[k] = ""
			}
		}
		if len(set) == 0 && len(unset) == 0 {
			continue
		}
		upd := bson.M{}
		if len(set) > 0 {
			upd["$set"] = set
		}
		if len(unset) > 0 {
			upd["$unset"] = unset
		}
		if _, err := db.C("ev_vehicle").UpdateOne(db.Ctx(), bson.M{"car_id": cid}, upd); err != nil {
			return err
		}
	}

	// ev_ride_order 快照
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

	// ev_charging_order 快照
	charges, err := db.Find("ev_charging_order", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, o := range charges {
		oid := store.Int64(o, "order_id")
		uid := store.Int64(o, "user_id")
		cid := store.Int64(o, "car_id")
		sid := store.Int64(o, "station_id")
		pid := store.Int64(o, "pile_id")
		var pileSnap any
		if p := pileByID[pid]; p != nil {
			pileSnap = snapPile(p)
		} else {
			pileSnap = bson.M{"pile_id": pid}
		}
		fields := bson.M{
			"user":    snapUser(users[uid]),
			"car":     snapCarCharge(cars[cid]),
			"station": snapStationCharge(stations[sid]),
			"pile":    pileSnap,
		}
		if err := setMissingFields(db, "ev_charging_order", bson.M{"order_id": oid}, o, fields); err != nil {
			return err
		}
	}

	// ev_fault_report 快照 / images / timeline
	faults, err := db.Find("ev_fault_report", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, f := range faults {
		fid := store.Int64(f, "id")
		uid := store.Int64(f, "user_id")
		cid := store.Int64(f, "car_id")
		ct, ok := store.TimeVal(f, "create_time")
		if !ok {
			ct = now
		}
		set := bson.M{}
		if _, ok := f["car"]; !ok {
			set["car"] = snapCarBrief(cars[cid])
		}
		if _, ok := f["user"]; !ok {
			set["user"] = snapUser(users[uid])
		}
		set["images"] = normalizeImages(f["images"])
		if _, ok := f["timeline"]; !ok {
			set["timeline"] = []bson.M{{"status": 0, "handler": "", "remark": "提交故障上报", "time": ct}}
		}
		if _, err := db.Set("ev_fault_report", bson.M{"id": fid}, set); err != nil {
			return err
		}
	}

	// ev_battery_swap 快照
	swaps, err := db.Find("ev_battery_swap", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, s := range swaps {
		sid := store.Int64(s, "swap_id")
		uid := store.Int64(s, "user_id")
		cid := store.Int64(s, "vehicle_id")
		stid := store.Int64(s, "station_id")
		cabID := store.Int64(s, "cabinet_id")
		var cabSnap any
		if cabID > 0 && cabinets[cabID] != nil {
			cabSnap = snapCabinet(cabinets[cabID])
		}
		fields := bson.M{
			"user":        snapUser(users[uid]),
			"car":         snapCarBrief(cars[cid]),
			"station":     snapStationBrief(stations[stid]),
			"cabinet":     cabSnap,
			"old_battery": snapBattery(batteries[store.Int64(s, "old_battery_id")]),
			"new_battery": snapBattery(batteries[store.Int64(s, "new_battery_id")]),
		}
		if err := setMissingFields(db, "ev_battery_swap", bson.M{"swap_id": sid}, s, fields); err != nil {
			return err
		}
	}

	// ev_maintenance_appointment 快照
	appts, err := db.Find("ev_maintenance_appointment", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, a := range appts {
		aid := store.Int64(a, "id")
		uid := store.Int64(a, "user_id")
		cid := store.Int64(a, "car_id")
		stid := store.Int64(a, "station_id")
		planID := store.Int64(a, "plan_id")
		mst := maintStations[stid]
		var planSnap any
		if planID > 0 && mst != nil {
			for _, p := range store.SubList(mst, "plans") {
				if store.Int64(p, "id") == planID {
					planSnap = snapPlan(p)
					break
				}
			}
		}
		fields := bson.M{
			"user":    snapUser(users[uid]),
			"car":     snapCarBrief(cars[cid]),
			"station": snapMaintStation(mst),
			"plan":    planSnap,
		}
		if err := setMissingFields(db, "ev_maintenance_appointment", bson.M{"id": aid}, a, fields); err != nil {
			return err
		}
	}
	return nil
}

func refuseExistingLegacyTargets(db *store.DB, have map[string]bool) error {
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	current := map[string]bool{}
	for _, n := range names {
		current[n] = true
	}
	for _, name := range legacyCollections {
		if !have[name] && !current[name] {
			continue
		}
		target := "legacy_" + name
		if current[target] {
			_ = recordV6Anomaly(db, name, fmt.Sprintf("目标集合 %s 已存在，停止改名", target))
			return fmt.Errorf("目标集合 %s 已存在，停止改名且不删除已有目标", target)
		}
	}
	return nil
}

func renameLegacyCollections(db *store.DB, have map[string]bool) error {
	if err := refuseExistingLegacyTargets(db, have); err != nil {
		return err
	}
	dbName := db.MDB.Name()
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	current := map[string]bool{}
	for _, n := range names {
		current[n] = true
	}
	for _, name := range legacyCollections {
		if !have[name] && !current[name] {
			continue
		}
		target := "legacy_" + name
		cmd := bson.D{
			{Key: "renameCollection", Value: dbName + "." + name},
			{Key: "to", Value: dbName + "." + target},
		}
		// renameCollection 只能对 admin 库执行，命名空间里写完整目标库名。
		if err := db.Client.Database("admin").RunCommand(db.Ctx(), cmd).Err(); err != nil {
			if isNamespaceNotFound(err) {
				continue
			}
			return fmt.Errorf("rename %s: %w", name, err)
		}
	}
	return nil
}

func isNamespaceNotFound(err error) bool {
	var ce mongo.CommandError
	if errors.As(err, &ce) && ce.Code == 26 {
		return true
	}
	return strings.Contains(err.Error(), "NamespaceNotFound")
}
