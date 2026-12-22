package db

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

func seedMetaCollections() map[string]bool {
	return map[string]bool{
		"counters": true, "ev_schema_flag": true, "ev_config": true,
		migrationColl: true, anomalyColl: true, controlColl: true,
	}
}

func refuseOccupiedSeedTarget(db *store.DB) error {
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	allow := seedMetaCollections()
	for _, name := range names {
		if allow[name] || strings.HasPrefix(name, "legacy_") || strings.HasPrefix(name, "system.") {
			continue
		}
		n, err := db.Count(name, bson.M{})
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("目标库已有业务数据，seed 只初始化空库，拒绝补写")
		}
	}
	return nil
}

func Seed(db *store.DB) error {
	if err := refuseOccupiedSeedTarget(db); err != nil {
		return err
	}
	if err := seedAll(db); err != nil {
		return err
	}
	if err := backfillMedia(db); err != nil {
		return err
	}
	if err := seedV5(db); err != nil {
		return err
	}
	if err := padCourseData(db); err != nil {
		return err
	}
	if err := repairRefs(db); err != nil {
		return err
	}
	return db.AuditRefs()
}

func seedSupplement(db *store.DB) error {
	if err := backfillEBikeScale(db); err != nil {
		return err
	}
	if err := backfillActiveChargeCars(db); err != nil {
		return err
	}
	if err := backfillMedia(db); err != nil {
		return err
	}
	if err := seedV5(db); err != nil {
		return err
	}
	return padCourseData(db)
}

func weatherExpireOrZero(date string) time.Time {
	exp, err := biz.WeatherExpireAt(date)
	if err != nil {
		return time.Time{}
	}
	return exp
}

func insertID(db *store.DB, coll, key string, id int64, doc bson.M) error {
	doc[key] = id
	doc["_id"] = id
	return db.Insert(coll, doc)
}

func bumpSeq(db *store.DB, coll, key string) error {
	docs, err := db.Find(coll, bson.M{}, bson.D{{Key: key, Value: -1}}, 0, 1)
	if err != nil {
		return err
	}
	var max int64
	if len(docs) > 0 {
		max = store.Int64(docs[0], key)
	}
	return db.EnsureSeq(coll, max)
}

func usageCount(db *store.DB) int64 {
	docs, err := db.Find("ev_user_pass", bson.M{}, nil, 0, 0)
	if err != nil {
		return 0
	}
	var n int64
	for _, d := range docs {
		n += int64(len(store.SubList(d, "usages")))
	}
	return n
}

func syncCounters(db *store.DB) error {
	pairs := [][2]string{
		{"ev_school", "id"}, {"ev_campus", "id"}, {"sys_user", "user_id"}, {"ev_admin", "id"},
		{"ev_station", "station_id"}, {"ev_vehicle", "car_id"},
		{"ev_swap_cabinet", "id"}, {"ev_battery", "battery_id"}, {"ev_battery_swap", "swap_id"},
		{"ev_charging_order", "order_id"}, {"ev_ride_order", "ride_id"},
		{"ev_wallet_txn", "id"}, {"ev_pass_product", "id"}, {"ev_user_pass", "id"},
		{"ev_credit_log", "id"}, {"ev_credit_rule", "id"}, {"ev_learning_video", "id"}, {"ev_learning_record", "id"},
		{"ev_rfid_pass", "id"}, {"ev_rfid_access_log", "id"}, {"ev_car_mileage", "mileage_id"},
		{"ev_maintenance_station", "id"}, {"ev_maintenance_appointment", "id"},
		{"ev_tire_pressure", "id"}, {"ev_weather", "id"}, {"ev_city", "id"}, {"ev_sms_code", "id"},
		{"ev_home_pile", "id"}, {"ev_order_lock", "id"}, {"ev_fault_report", "id"},
	}
	for _, p := range pairs {
		if err := bumpSeq(db, p[0], p[1]); err != nil {
			return err
		}
	}
	brakeMax := maxSubDocID(db, "ev_ride_order", "brake_rating")
	if m := maxSubDocID(db, "ev_maintenance_appointment", "brake_rating"); m > brakeMax {
		brakeMax = m
	}
	embedded := []struct {
		counter string
		max     int64
	}{
		{"ev_pile", maxArrayID(db, "ev_station", "piles", "pile_id")},
		{"ev_private_vehicle", maxSubDocID(db, "ev_rfid_pass", "private_vehicle")},
		{"ev_realname", maxSubDocID(db, "sys_user", "realname")},
		{"ev_driver_license", maxSubDocID(db, "sys_user", "driver_license")},
		{"ev_brake_rating", brakeMax},
		{"ev_speed_period", maxArrayID(db, "ev_config", "periods", "id")},
		{"ev_maintenance_plan", maxArrayID(db, "ev_maintenance_station", "plans", "id")},
		{"ev_home_pile_share", maxArrayID(db, "ev_home_pile", "shares", "id")},
		{"ev_pass_usage", usageCount(db)},
	}
	for _, e := range embedded {
		if err := db.EnsureSeq(e.counter, e.max); err != nil {
			return err
		}
	}
	return nil
}

func nextSeedID(db *store.DB, coll, key string) int64 {
	docs, _ := db.Find(coll, bson.M{}, bson.D{{Key: key, Value: -1}}, 0, 1)
	if len(docs) == 0 {
		return 1
	}
	return store.Int64(docs[0], key) + 1
}

func backfillActiveChargeCars(db *store.DB) error {
	orders, err := db.Find("ev_charging_order", bson.M{"order_type": 1}, nil, 0, 0)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, order := range orders {
		uid := store.Int64(order, "user_id")
		carID := store.Int64(order, "car_id")
		if biz.UserCanChargeVehicle(db, carID, uid, now) {
			continue
		}
		cars, _ := db.Find("ev_vehicle", bson.M{"status": 1}, bson.D{{Key: "plate_nature", Value: -1}, {Key: "car_id", Value: 1}}, 0, 0)
		var next int64
		for _, car := range cars {
			if biz.UserCanChargeVehicle(db, store.Int64(car, "car_id"), uid, now) {
				next = store.Int64(car, "car_id")
				break
			}
		}
		if next == 0 {
			continue
		}
		fields := bson.M{"car_id": next}
		if carDoc, err := db.FindOne("ev_vehicle", bson.M{"car_id": next}); err == nil {
			fields["car"] = snapCarCharge(carDoc)
		}
		_, _ = db.Set("ev_charging_order", bson.M{"order_id": store.Int64(order, "order_id"), "order_type": 1}, fields)
		_, _ = db.Set("ev_vehicle", bson.M{"car_id": next}, bson.M{"status": 3})
		still, _ := db.Count("ev_charging_order", bson.M{"car_id": carID, "order_type": 1})
		if still == 0 {
			_, _ = db.Set("ev_vehicle", bson.M{"car_id": carID, "status": 3}, bson.M{"status": 1})
		}
	}
	return nil
}

func backfillEBikeScale(db *store.DB) error {
	stations, err := db.Find("ev_station", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, st := range stations {
		piles := store.SubList(st, "piles")
		changed := false
		for _, p := range piles {
			if store.Float(p, "capacity") >= 3 {
				cap := 0.24
				if store.Int64(p, "rate") == 1 {
					cap = 0.48
				}
				p["capacity"] = cap
				changed = true
			}
		}
		if changed {
			_, _ = db.Set("ev_station", bson.M{"station_id": store.Int64(st, "station_id")}, bson.M{"piles": piles})
		}
	}
	_, _ = db.SetMany("ev_home_pile", bson.M{"power": bson.M{"$gte": 3}}, bson.M{"power": 0.24})

	orders, err := db.Find("ev_charging_order", bson.M{"order_type": bson.M{"$in": []int{2, 3}}, "charging_duration": bson.M{"$gt": 0}}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, r := range orders {
		var rate int
		var capacity, battery, price float64
		if _, pile, err := store.FindPile(db, store.Int64(r, "pile_id")); err == nil {
			rate = int(store.Int64(pile, "rate"))
			capacity = store.Float(pile, "capacity")
		}
		if car, err := db.FindOne("ev_vehicle", bson.M{"car_id": store.Int64(r, "car_id")}); err == nil {
			battery = store.Float(car, "battery_capacity")
		}
		if st, err := db.FindOne("ev_station", bson.M{"station_id": store.Int64(r, "station_id")}); err == nil {
			price = biz.DocPrice(st, "electricity_price")
		}
		qty := biz.SessionKWh(store.Float(r, "charging_duration"), biz.PilePowerKW(rate, capacity), battery)
		if math.Abs(qty-store.Float(r, "charged_quantity")) < 0.01 {
			continue
		}
		elec := math.Round(qty*price*100) / 100
		svc := math.Round(qty*0.2*100) / 100
		total := math.Round((elec+svc)*100) / 100
		paidFen := biz.Fen(r, "payment_amount")
		elecFen, svcFen, totalFen := biz.YuanToFen(elec), biz.YuanToFen(svc), biz.YuanToFen(total)
		if paidFen > 0 {
			paidFen = totalFen
		}
		_, _ = db.Set("ev_charging_order", bson.M{"order_id": store.Int64(r, "order_id")}, bson.M{
			"charged_quantity": qty, "electricity_cost": elecFen, "service_fee": svcFen, "total_amount": totalFen, "payment_amount": paidFen,
		})
	}
	return nil
}

func backfillMedia(db *store.DB) error {
	if err := media.EnsureSeedFiles(); err != nil {
		return err
	}
	cars, err := db.Find("ev_vehicle", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, car := range cars {
		imgs := store.Strings(car, "image_paths")
		raw := store.Str(car, "image_paths")
		if len(imgs) > 0 && !(len(imgs) == 1 && (imgs[0] == "" || imgs[0] == "[]")) {
			continue
		}
		if raw != "" && raw != "[]" && raw != "null" {
			continue
		}
		brand := store.Str(car, "the_brand_of_the_vehicle")
		if brand == "" {
			brand = store.Str(car, "car_name")
		}
		_, _ = db.Set("ev_vehicle", bson.M{"car_id": store.Int64(car, "car_id")}, bson.M{"image_paths": []string{media.BrandImage(brand)}})
	}
	stations, err := db.Find("ev_station", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, st := range stations {
		if store.Str(st, "pic_path") != "" {
			continue
		}
		_, _ = db.Set("ev_station", bson.M{"station_id": store.Int64(st, "station_id")}, bson.M{"pic_path": media.StationImage(store.Str(st, "station_name"))})
	}
	_, _ = db.SetMany("sys_user", bson.M{"$or": []bson.M{{"avatar": ""}, {"avatar": nil}}}, bson.M{"avatar": media.SeedPath("avatar-default.jpg")})
	videos, err := db.Find("ev_learning_video", bson.M{}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, v := range videos {
		if store.Str(v, "cover") != "" {
			continue
		}
		_, _ = db.Set("ev_learning_video", bson.M{"id": store.Int64(v, "id")}, bson.M{"cover": media.LearnCover(store.Str(v, "title"))})
	}
	return nil
}

func seedAll(db *store.DB) error {
	rng := rand.New(rand.NewSource(42))
	now := time.Now().In(time.Local)
	academicYear := biz.CurrentAcademicYear(now)

	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	adminHash, _ := bcrypt.GenerateFromPassword([]byte(seedAdminPassword()), bcrypt.DefaultCost)

	if err := insertID(db, "ev_school", "id", 1, bson.M{"name": "阳光学院", "code": "YGU", "create_time": now}); err != nil {
		return err
	}
	campuses := []struct {
		name, addr string
		lon, lat   float64
	}{
		{"阳光学院（校本部）", "福州市马尾区登龙路99号", 119.447887, 26.005046},
		{"阳光学院（滨海校区）", "福州市长乐区古槐镇屿头村金滨路999号", 119.563298, 25.898735},
	}
	campusDocs := map[int64]bson.M{}
	for i, c := range campuses {
		id := int64(i + 1)
		if err := insertID(db, "ev_campus", "id", id, bson.M{
			"school_id": int64(1), "name": c.name, "address": c.addr, "longitude": c.lon, "latitude": c.lat, "create_time": now,
		}); err != nil {
			return err
		}
		campusDocs[id] = bson.M{"id": id, "name": c.name}
	}

	type userSpec struct {
		phone, nick, pwd string
		campusID         int64
	}
	users := []userSpec{
		{"13812340721", "同学", string(hash), 1},
		{"13812340000", "admin", string(hash), 1},
	}
	names := []string{"张伟", "李娜", "王芳", "刘洋", "陈静", "赵磊", "孙悦", "周涛"}
	for i, name := range names {
		campusID := int64(1)
		if i%2 == 0 {
			campusID = 2
		}
		users = append(users, userSpec{fmt.Sprintf("138000000%02d", i+1), name, string(hash), campusID})
	}

	phoneToUID := make(map[string]int64, len(users))
	userDocs := make(map[int64]bson.M, len(users))
	var txnID int64
	var creditLogID int64
	var realnameID int64
	for i, u := range users {
		uid := int64(i + 1)
		doc := bson.M{
			"user_name": u.phone, "nick_name": u.nick, "phonenumber": u.phone, "password": u.pwd,
			"avatar": media.SeedPath("avatar-default.jpg"), "email": "", "sex": "0", "status": "0",
			"school_id": int64(1), "campus_id": u.campusID, "create_time": now,
			"campus": campusDocs[u.campusID],
		}
		phoneToUID[u.phone] = uid

		balance := 50.0 + float64(rng.Intn(251))
		if u.phone == "13812340721" {
			balance = 200.0
		}
		balance = float64(int(balance*100+0.5)) / 100
		doc["wallet"] = bson.M{"balance": biz.YuanToFen(balance), "updated_at": now}

		score := 100
		if u.phone == "13800000001" {
			score = 55
		} else if u.phone == "13800000003" {
			score = 35
		}
		doc["credit"] = bson.M{"score": score, "academic_year": academicYear, "updated_at": now}

		if u.phone == "13800000003" {
			realnameID++
			doc["realname"] = bson.M{
				"id": realnameID, "id_type": 1, "real_name": u.nick, "id_number": "350102200001011235", "student_no": "20260003",
				"school_id": int64(1), "campus_id": int64(2), "status": 1, "reviewer": "种子数据",
				"reviewed_at": now, "create_time": now, "update_time": now,
				"id_front_img": "", "id_back_img": "", "student_card_img": "", "reject_reason": "",
			}
		}
		if err := insertID(db, "sys_user", "user_id", uid, doc); err != nil {
			return err
		}
		userDocs[uid] = bson.M{"user_id": uid, "nick_name": u.nick, "phonenumber": u.phone}

		txnID++
		if err := insertID(db, "ev_wallet_txn", "id", txnID, bson.M{
			"txn_no": fmt.Sprintf("TXNINIT%d", uid), "user_id": uid, "txn_type": 1, "amount": biz.YuanToFen(balance),
			"balance_before": int64(0), "balance_after": biz.YuanToFen(balance), "channel": "WECHAT", "ref_type": "", "ref_id": nil,
			"remark": "种子数据初始充值", "create_time": now,
		}); err != nil {
			return err
		}

		if u.phone == "13800000001" {
			creditLogID++
			if err := insertID(db, "ev_credit_log", "id", creditLogID, bson.M{
				"user_id": uid, "change_amount": -45, "before_score": 100, "after_score": 55, "type": 1,
				"reason": "超速行驶等多项违规", "ref_type": "RULE", "ref_id": nil, "operator": "系统", "create_time": now.Add(-48 * time.Hour),
			}); err != nil {
				return err
			}
		}
		if u.phone == "13800000003" {
			creditLogID++
			if err := insertID(db, "ev_credit_log", "id", creditLogID, bson.M{
				"user_id": uid, "change_amount": -65, "before_score": 100, "after_score": 35, "type": 1,
				"reason": "逆行/闯红灯及超时未还车", "ref_type": "RULE", "ref_id": nil, "operator": "系统", "create_time": now.Add(-72 * time.Hour),
			}); err != nil {
				return err
			}
		}
		userDocs[uid] = bson.M{"user_id": uid, "nick_name": u.nick, "phonenumber": u.phone}
	}

	if err := insertID(db, "ev_admin", "id", 1, bson.M{"username": "admin", "password": string(adminHash), "nickname": "系统管理员", "create_time": now}); err != nil {
		return err
	}

	passProducts := []struct {
		name             string
		count, validDays int
		price            float64
		desc             string
		sort             int
	}{
		{"月卡·10次", 10, 30, 15.00, "30天内有效10次骑行", 1},
		{"月卡·30次", 30, 30, 39.00, "30天内有效30次骑行", 2},
		{"月卡·60次", 60, 30, 69.00, "30天内有效60次骑行", 3},
		{"7日卡·10次", 10, 7, 9.90, "7天内有效10次骑行", 4},
	}
	for i, p := range passProducts {
		if err := insertID(db, "ev_pass_product", "id", int64(i+1), bson.M{
			"name": p.name, "count": p.count, "valid_days": p.validDays, "price": biz.YuanToFen(p.price),
			"description": p.desc, "active": 1, "sort": p.sort, "create_time": now,
		}); err != nil {
			return err
		}
	}

	creditRules := []struct {
		code, name string
		category   int
		points     int
		desc       string
	}{
		{"overspeed", "超速行驶", 1, 10, "在校园道路超速行驶"},
		{"passenger", "违规载人", 1, 10, "电动车违规载人"},
		{"red_light", "逆行/闯红灯", 1, 15, "逆行或闯红灯"},
		{"restricted_area", "进入禁行区", 1, 5, "驶入禁行区域"},
		{"illegal_park", "未按规定停放", 2, 5, "未停在指定区域"},
		{"overtime", "超时未还车", 2, 10, "超过约定时间未还车"},
		{"property_damage", "恶意破坏车辆", 2, 20, "故意损坏共享车辆"},
		{"account_lend", "转借账号", 2, 10, "将账号借给他人使用"},
		{"false_info", "虚假实名/证件", 2, 20, "提交虚假实名或证件信息"},
		{"unpaid", "欠费不支付", 2, 10, "骑行欠费长期未支付"},
	}
	for i, r := range creditRules {
		if err := insertID(db, "ev_credit_rule", "id", int64(i+1), bson.M{
			"code": r.code, "name": r.name, "category": r.category, "points": r.points,
			"description": r.desc, "enabled": 1, "create_time": now,
		}); err != nil {
			return err
		}
	}

	videos := []struct {
		title, desc string
		dur, points int
		sort        int
	}{
		{"安全骑行第一课", "基础安全知识与头盔佩戴", 90, 1, 1},
		{"校园电动车规范骑行", "校园内骑行规范与礼让行人", 180, 2, 2},
		{"事故预防与应急处理", "常见事故预防与紧急处置", 300, 2, 3},
	}
	for i, v := range videos {
		if err := insertID(db, "ev_learning_video", "id", int64(i+1), bson.M{
			"title": v.title, "description": v.desc, "duration_sec": v.dur, "points": v.points,
			"cover": media.LearnCover(v.title), "video_url": "", "enabled": 1, "sort": v.sort, "create_time": now,
		}); err != nil {
			return err
		}
	}

	periods := []bson.M{
		{
			"id": int64(1), "campus_id": nil, "name": "下课时段（上午）", "days_of_week": "1,2,3,4,5",
			"start_time": "11:40:00", "end_time": "12:10:00", "max_speed": 20, "enabled": 1, "create_time": now,
		},
		{
			"id": int64(2), "campus_id": nil, "name": "下课时段（傍晚）", "days_of_week": "1,2,3,4,5",
			"start_time": "17:20:00", "end_time": "17:50:00", "max_speed": 20, "enabled": 1, "create_time": now,
		},
	}
	if _, err := db.C("ev_config").UpdateOne(db.Ctx(), bson.M{"_id": "speed_periods"},
		bson.M{"$set": bson.M{"periods": periods}}, options.Update().SetUpsert(true)); err != nil {
		return err
	}

	uid1 := phoneToUID["13812340721"]
	uidZhang := phoneToUID["13800000001"]
	uid2 := phoneToUID["13800000001"]
	if err := insertID(db, "ev_rfid_pass", "id", 1, bson.M{
		"pass_no": "E2A1B3C4D5", "user_id": uid1, "status": 1, "remark": "",
		"issued_at": now, "create_time": now, "update_time": now,
		"private_vehicle": bson.M{
			"id": int64(1), "user_id": uid1, "plate_city": "福州", "plate_no": "A10001",
			"brand": "雅迪", "model": "冠能 T7", "color": "白", "vin": "VINSEED0001",
			"rfid_pass_id": int64(1), "status": 1, "create_time": now,
		},
	}); err != nil {
		return err
	}
	if err := insertID(db, "ev_rfid_access_log", "id", 1, bson.M{
		"pass_id": int64(1), "campus_id": int64(1), "gate_name": "东门", "direction": 1, "access_time": now.Add(-2 * time.Hour),
	}); err != nil {
		return err
	}
	if err := insertID(db, "ev_rfid_access_log", "id", 2, bson.M{
		"pass_id": int64(1), "campus_id": int64(1), "gate_name": "东门", "direction": 2, "access_time": now.Add(-90 * time.Minute),
	}); err != nil {
		return err
	}
	if err := insertID(db, "ev_rfid_pass", "id", 2, bson.M{
		"pass_no": "A1B2C3D4", "user_id": uidZhang, "status": 0, "remark": "待审核申请",
		"issued_at": nil, "create_time": now, "update_time": now,
		"private_vehicle": bson.M{
			"id": int64(2), "user_id": uidZhang, "plate_city": "福州", "plate_no": "A10002",
			"brand": "爱玛", "model": "爱玛 N110", "color": "黑", "vin": "VINSEED0002",
			"rfid_pass_id": int64(2), "status": 0, "create_time": now,
		},
	}); err != nil {
		return err
	}

	stations := []struct {
		name, addr      string
		lon, lat, price float64
		campusID        int64
	}{
		{"阳光学院东门充电站", "福州市马尾区登龙路99号东门", 119.449500, 26.005500, 1.20, 1},
		{"图书馆充电站", "福州市马尾区登龙路99号图书馆", 119.446500, 26.004500, 1.00, 1},
		{"滨海教学楼充电站", "福州市长乐区古槐镇金滨路999号", 119.564500, 25.899500, 1.30, 2},
		{"学生公寓充电站", "福州市长乐区古槐镇学生公寓", 119.562000, 25.897500, 1.50, 2},
	}
	stationIDs := make([]int64, 0, 4)
	stationCampus := make([]int64, 0, 4)
	stationDocs := map[int64]bson.M{}
	pileDocs := map[int64]bson.M{}
	states := []int{3, 3, 3, 2, 2, 2, 2, 5, 5, 1}
	pileCounts := []int{12, 10, 10, 10}
	pileIdx := 0
	var pileID int64
	for si, s := range stations {
		sid := int64(si + 1)
		doc := bson.M{
			"station_name": s.name, "address": s.addr, "longitude": s.lon, "latitude": s.lat,
			"electricity_price": biz.DecimalFromFloat(s.price), "pic_path": media.StationImage(s.name), "status": "0",
			"campus_id": s.campusID, "covered": 0, "create_time": now,
			"campus": campusDocs[s.campusID],
		}
		piles := make([]bson.M, 0, pileCounts[si])
		for j := 1; j <= pileCounts[si]; j++ {
			pileIdx++
			pileID++
			st := states[pileIdx%len(states)]
			rate := 1
			if j%3 == 0 {
				rate = 2
			}
			ptype := "2"
			if rate == 1 {
				ptype = "1"
			}
			volt := 1
			if j%4 == 0 {
				volt = 2
			}
			p := bson.M{
				"pile_id": pileID, "station_id": sid, "pile_name": fmt.Sprintf("%d号充电桩", j),
				"pile_no": fmt.Sprintf("CD-%c%03d", 'A'+si, j), "pile_type": ptype, "pile_state": st,
				"voltage": volt, "rate": rate, "capacity": biz.PilePowerKW(rate, 0),
				"addr": s.addr, "franchisees": "校园能源", "license_tag": "", "create_time": now,
			}
			piles = append(piles, p)
			pileDocs[pileID] = p
		}
		doc["piles"] = piles
		if err := insertID(db, "ev_station", "station_id", sid, doc); err != nil {
			return err
		}
		stationDocs[sid] = doc
		stationIDs = append(stationIDs, sid)
		stationCampus = append(stationCampus, s.campusID)
	}

	brands := []struct{ brand, model string }{
		{"雅迪", "冠能 T7"}, {"爱玛", "爱玛 N110"}, {"台铃", "台铃 超能版"},
		{"九号", "九号 F90"}, {"小牛", "小牛 UQi+"}, {"绿源", "绿源 S30"},
	}
	plateChars := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	genPlateSuffix := func(seed int) string {
		b := make([]byte, 5)
		x := seed
		for i := 0; i < 5; i++ {
			x = x*1103515245 + 12345
			idx := int((uint32(x) >> 16) % uint32(len(plateChars)))
			b[i] = plateChars[idx]
		}
		return string(b)
	}

	carIDs := make([]int64, 0, 60)
	carDocs := map[int64]bson.M{}
	for i := 1; i <= 60; i++ {
		b := brands[i%len(brands)]
		campusID := int64(1)
		if i > 30 {
			campusID = 2
		}
		plateNature := 1
		var owner any
		if i > 42 {
			plateNature = 2
			ownerID := int64(2 + (i-43)%9)
			if i == 43 {
				ownerID = 1
			}
			owner = ownerID
		}
		tier := (i - 1) % 3
		var rentPrice float64
		var condLabel string
		switch tier {
		case 0:
			condLabel = "经济型"
			rentPrice = 450 + float64(rng.Intn(71))
		case 1:
			condLabel = "标准型"
			rentPrice = 600 + float64(rng.Intn(81))
		default:
			condLabel = "豪华型"
			rentPrice = 800 + float64(rng.Intn(101))
		}
		licenseTag := fmt.Sprintf("福州·%s", genPlateSuffix(i*97+13))
		status := 1
		var curStation any
		if i == 5 {
			status = 2
		} else if i == 8 {
			status = 3
		} else if i == 12 {
			status = 4
		}
		if status == 1 && i%7 == 0 {
			stIdx := (i - 1) % 4
			if campusID == stationCampus[stIdx] {
				curStation = stationIDs[stIdx]
			} else {
				for idx, cid := range stationCampus {
					if cid == campusID {
						curStation = stationIDs[idx]
						break
					}
				}
			}
		}
		lon, lat := stations[0].lon, stations[0].lat
		for idx, cid := range stationCampus {
			if cid == campusID {
				lon, lat = stations[idx].lon, stations[idx].lat
				break
			}
		}
		if curStation != nil {
			for idx, sid := range stationIDs {
				if sid == curStation.(int64) {
					lon, lat = stations[idx].lon, stations[idx].lat
					break
				}
			}
		} else {
			lon += float64(i%5-2) * 0.00042
			lat += float64(i%7-3) * 0.00031
		}
		var stationSnap any
		if curStation != nil {
			stationSnap = snapStationVehicle(stationDocs[curStation.(int64)])
		}
		health := bson.M{
			"score": 80, "label": "良好", "tire_score": 90, "battery_score": 80,
			"brake_score": 80, "battery_soc": 80, "battery_health": 100, "battery_status": 0,
			"tire_warning": 0, "brake_count": 0, "offline": false, "offline_reason": "",
			"updated_at": now,
		}
		cid := int64(i)
		doc := bson.M{
			"car_name": b.brand, "car_models": b.model, "license_tag": licenseTag, "frame_number": fmt.Sprintf("FN%08d", i),
			"total_power": 400 + rng.Intn(800), "total_torque": 80 + rng.Intn(40), "battery_capacity": 1.0 + float64(rng.Intn(10))/10,
			"battery_brand": "宁德", "consume_electricity": 1.2, "standard_total_mileage": 60 + rng.Intn(60),
			"drive_type": "后轮驱动", "conductor": 1700 + rng.Intn(200), "wheelbase": 1200 + rng.Intn(100),
			"curb_weight": 55 + rng.Intn(15), "trunk_volume": 20, "the_brand_of_the_vehicle": b.brand,
			"unique_identification_of_the_vehicle": fmt.Sprintf("UID-%d", i),
			"image_paths":                          []string{media.BrandImage(b.brand)}, "status": status, "current_station_id": curStation,
			"longitude": lon, "latitude": lat, "campus_id": campusID, "plate_city": "福州", "plate_nature": int64(plateNature),
			"monthly_rent_price": biz.YuanToFen(rentPrice), "condition_label": condLabel, "owner_user_id": owner, "remark": "",
			"rent_user_id": nil, "rent_expire_time": nil,
			"campus": campusDocs[campusID], "station": stationSnap, "health": health,
			"create_time": now, "update_time": now,
		}
		doc["search_terms"] = store.VehicleSearchTerms(doc)
		if err := insertID(db, "ev_vehicle", "car_id", cid, doc); err != nil {
			return err
		}
		carDocs[cid] = doc
		carIDs = append(carIDs, cid)
	}

	var mileageID int64
	for _, cid := range carIDs {
		months := 6 + rng.Intn(7)
		base := 80.0 + float64(rng.Intn(50))
		for m := 0; m < months; m++ {
			rm := 202601 + m
			base += float64(5 + rng.Intn(25))
			mileageID++
			if err := insertID(db, "ev_car_mileage", "mileage_id", mileageID, bson.M{
				"car_id": cid, "car_mileage": base, "record_month": rm, "create_time": now.AddDate(0, -months+m, 0),
			}); err != nil {
				return err
			}
		}
	}

	batteryDocs := map[int64]bson.M{}
	for i := 1; i <= 30; i++ {
		st := 1 + i%4
		var vid, sid any
		if st == 2 && i <= len(carIDs) {
			vid = carIDs[i-1]
		}
		if st == 3 {
			sid = stationIDs[i%4]
		}
		doc := bson.M{
			"battery_no": fmt.Sprintf("BAT-%04d", i), "capacity": 1.5, "soc": 40 + rng.Intn(60), "health": 100,
			"status": st, "vehicle_id": vid, "station_id": sid, "cabinet_id": nil,
		}
		if err := insertID(db, "ev_battery", "battery_id", int64(i), doc); err != nil {
			return err
		}
		batteryDocs[int64(i)] = doc
	}

	for i := 1; i <= 20; i++ {
		uid := uid1
		if i%2 == 0 {
			uid = uid2
		}
		car := carIDs[i%len(carIDs)]
		sid := stationIDs[i%4]
		oldB := batteryDocs[int64(i)]
		newB := batteryDocs[int64(i+1)]
		if err := insertID(db, "ev_battery_swap", "swap_id", int64(i), bson.M{
			"swap_no": fmt.Sprintf("SW%06d", i), "user_id": uid, "vehicle_id": car,
			"old_battery_id": int64(i), "new_battery_id": int64(i + 1), "station_id": sid,
			"cabinet_id": nil, "amount": int64(0), "payment_method": "", "status": 1,
			"swap_time":   now.Add(-time.Duration(i) * 24 * time.Hour),
			"user":        snapUser(userDocs[uid]),
			"car":         snapCarBrief(carDocs[car]),
			"station":     snapStationBrief(stationDocs[sid]),
			"cabinet":     nil,
			"old_battery": snapBattery(oldB),
			"new_battery": snapBattery(newB),
		}); err != nil {
			return err
		}
	}

	var idlePiles []bson.M
	for _, p := range pileDocs {
		if store.Int64(p, "pile_state") == 3 {
			idlePiles = append(idlePiles, p)
		}
	}
	sort.Slice(idlePiles, func(i, j int) bool {
		return store.Int64(idlePiles[i], "pile_id") < store.Int64(idlePiles[j], "pile_id")
	})
	var orderID int64
	for k := 0; k < 2 && k < len(idlePiles); k++ {
		pp := idlePiles[k]
		car := carIDs[20+k]
		uidPick := uid1
		if k == 1 {
			uidPick = uid2
		}
		cars, _ := db.Find("ev_vehicle", bson.M{"status": 1}, bson.D{{Key: "plate_nature", Value: -1}, {Key: "car_id", Value: 1}}, 0, 0)
		for _, cdoc := range cars {
			if biz.UserCanChargeVehicle(db, store.Int64(cdoc, "car_id"), uidPick, now) {
				car = store.Int64(cdoc, "car_id")
				break
			}
		}
		carDoc := carDocs[car]
		if carDoc == nil {
			carDoc, _ = db.FindOne("ev_vehicle", bson.M{"car_id": car})
		}
		pid := store.Int64(pp, "pile_id")
		sid := store.Int64(pp, "station_id")
		bt := now.Add(-30 * time.Minute)
		orderID++
		if err := insertID(db, "ev_charging_order", "order_id", orderID, bson.M{
			"order_no": fmt.Sprintf("CO%s%03d", now.Format("20060102"), k+1), "user_id": uidPick, "car_id": car,
			"station_id": sid, "pile_id": pid, "order_type": 1,
			"charged_quantity": 0.0, "charging_duration": 0.0, "estimated_remaining_duration": 0.0,
			"electricity_cost": int64(0), "service_fee": int64(0), "total_amount": int64(0), "payment_amount": int64(0),
			"payment_method": "", "begin_time": bt, "end_time": nil, "payment_time": nil, "cancel_time": nil,
			"cancel_reason": "", "create_time": bt,
			"user":    snapUser(userDocs[uidPick]),
			"car":     snapCarCharge(carDoc),
			"station": snapStationCharge(stationDocs[sid]),
			"pile":    snapPile(pp),
		}); err != nil {
			return err
		}
		_, _ = store.SetPileState(db, pid, 2)
		pp["pile_state"] = 2
		_, _ = db.Set("ev_vehicle", bson.M{"car_id": car}, bson.M{"status": 3})
	}

	for i := 0; i < 28; i++ {
		ot := 3
		if i < 3 {
			ot = 2
		}
		pid := int64(i%42 + 1)
		pile := pileDocs[pid]
		var sid int64 = stationIDs[0]
		if pile != nil {
			sid = store.Int64(pile, "station_id")
		}
		car := carIDs[i%len(carIDs)]
		uid := uid1
		if i%3 == 0 {
			uid = uid2
		}
		dur := 40.0 + float64(rng.Intn(140))
		var rate int
		var capacity, battery float64
		if pile != nil {
			rate = int(store.Int64(pile, "rate"))
			capacity = store.Float(pile, "capacity")
		}
		if carDoc := carDocs[car]; carDoc != nil {
			battery = store.Float(carDoc, "battery_capacity")
		}
		qty := biz.SessionKWh(dur, biz.PilePowerKW(rate, capacity), battery)
		price := biz.DocPrice(stationDocs[sid], "electricity_price")
		if price == 0 {
			price = 1.2
		}
		elec := qty * price
		svc := qty * 0.2
		total := elec + svc
		bt := now.Add(-time.Duration(i+2) * 24 * time.Hour)
		et := bt.Add(time.Duration(dur) * time.Minute)
		var payAmt float64
		var payM string
		var payT any
		if ot == 3 {
			payAmt = total
			payM = "BALANCE"
			payT = et
		}
		orderID++
		if err := insertID(db, "ev_charging_order", "order_id", orderID, bson.M{
			"order_no": fmt.Sprintf("COH%05d", i), "user_id": uid, "car_id": car, "station_id": sid, "pile_id": pid,
			"order_type": ot, "charged_quantity": qty, "charging_duration": dur, "estimated_remaining_duration": 0.0,
			"electricity_cost": biz.YuanToFen(elec), "service_fee": biz.YuanToFen(svc), "total_amount": biz.YuanToFen(total), "payment_amount": biz.YuanToFen(payAmt),
			"payment_method": payM, "begin_time": bt, "end_time": et, "payment_time": payT, "cancel_time": nil,
			"cancel_reason": "", "create_time": bt,
			"user":    snapUser(userDocs[uid]),
			"car":     snapCarCharge(carDocs[car]),
			"station": snapStationCharge(stationDocs[sid]),
			"pile":    snapPile(pile),
		}); err != nil {
			return err
		}
	}

	userCampus := func(uid int64) int64 {
		for _, u := range users {
			if phoneToUID[u.phone] == uid {
				return u.campusID
			}
		}
		return 1
	}
	feeModes := []string{"BALANCE", "BALANCE", "CARD", "RENT", "BALANCE"}
	payMethods := map[string]string{"BALANCE": "BALANCE", "CARD": "CARD", "RENT": "RENT"}

	for i := 0; i < 25; i++ {
		st := 3
		if i == 0 {
			st = 1
			_, _ = db.Set("ev_vehicle", bson.M{"car_id": carIDs[4]}, bson.M{"status": 2, "current_station_id": nil})
		}
		car := carIDs[i%len(carIDs)]
		if i == 0 {
			car = carIDs[4]
		}
		uid := uid1
		if i%4 == 0 {
			uid = uid2
		}
		campusID := userCampus(uid)
		stIdx := i % len(stationIDs)
		for j := 0; j < len(stationIDs); j++ {
			idx := (stIdx + j) % len(stationIDs)
			if stationCampus[idx] == campusID {
				stIdx = idx
				break
			}
		}
		stt := stationIDs[stIdx]
		dur := 5.0 + float64(rng.Intn(40))
		dist := dur * 0.25
		amt := 3.0
		if dur > 20 {
			extra := int((dur - 20 + 9) / 10)
			amt += float64(extra)
		}
		feeMode := feeModes[i%len(feeModes)]
		payMethod := ""
		if st == 3 {
			payMethod = payMethods[feeMode]
			if payMethod == "" {
				payMethod = "BALANCE"
			}
		}
		if st == 1 {
			feeMode = "BALANCE"
		}
		start := now.Add(-time.Duration(i+1) * 3 * time.Hour)
		var end any
		var endSt any
		if st != 1 {
			endTime := start.Add(time.Duration(dur) * time.Minute)
			end = endTime
			endIdx := (stIdx + 1) % len(stationIDs)
			if stationCampus[endIdx] != campusID {
				for j := 0; j < len(stationIDs); j++ {
					if stationCampus[j] == campusID {
						endIdx = j
						break
					}
				}
			}
			endSt = stationIDs[endIdx]
		} else {
			start = now.Add(-15 * time.Minute)
		}
		var payT any
		if st == 3 && end != nil {
			payT = end
		}
		var endSnap any
		if endSt != nil {
			endSnap = snapStationBrief(stationDocs[endSt.(int64)])
		}
		if err := insertID(db, "ev_ride_order", "ride_id", int64(i+1), bson.M{
			"ride_no": fmt.Sprintf("RD%06d", i), "user_id": uid, "car_id": car, "campus_id": campusID,
			"start_station_id": stt, "end_station_id": endSt, "start_time": start, "end_time": end,
			"duration_min": dur, "distance_km": dist, "amount": biz.YuanToFen(amt), "status": st, "fee_mode": feeMode,
			"payment_method": payMethod, "user_pass_id": nil, "payment_time": payT, "cancel_time": nil,
			"cancel_reason": "", "create_time": start,
			"user":          snapUser(userDocs[uid]),
			"car":           snapCarRide(carDocs[car]),
			"campus":        campusDocs[campusID],
			"start_station": snapStationBrief(stationDocs[stt]),
			"end_station":   endSnap,
		}); err != nil {
			return err
		}
	}

	maintStations := []struct{ name, city, addr, phone string }{
		{"校园维保中心", "福州", "马尾区维保路1号", "0591-88880001"},
		{"学府路服务站", "福州", "登龙路120号", "0591-88880002"},
		{"滨海维保站", "福州", "长乐区金滨路50号", "0591-66660001"},
		{"校本部快修站", "福州", "马尾区东门内", "0591-55550001"},
	}
	maintIDs := make([]int64, 0, 4)
	maintDocs := map[int64]bson.M{}
	var planID int64
	for i, m := range maintStations {
		id := int64(i + 1)
		plans := make([]bson.M, 0, 2)
		for j := 1; j <= 2; j++ {
			mt := 0
			if j == 2 {
				mt = 1
			}
			planID++
			plans = append(plans, bson.M{
				"id": planID, "station_id": id, "plan_name": fmt.Sprintf("方案%d-%d", i+1, j), "maintenance_type": mt,
				"price": biz.YuanToFen(float64(99 + j*50)), "duration": 1 + j, "create_time": now,
			})
		}
		doc := bson.M{
			"service_station_name": m.name, "city": m.city, "address": m.addr, "phone": m.phone, "create_time": now,
			"plans": plans,
		}
		if err := insertID(db, "ev_maintenance_station", "id", id, doc); err != nil {
			return err
		}
		maintDocs[id] = doc
		maintIDs = append(maintIDs, id)
	}
	for i := 0; i < 6; i++ {
		sid := maintIDs[i%4]
		if err := insertID(db, "ev_maintenance_appointment", "id", int64(i+1), bson.M{
			"appoint_no": fmt.Sprintf("MA%04d", i), "user_id": uid1, "car_id": carIDs[i], "station_id": sid,
			"station_name": maintStations[i%4].name, "customer_name": "张伟", "customer_phone": "13800000001",
			"maintenance_time": now.Add(time.Duration(i+3) * 24 * time.Hour), "status": i % 4,
			"total_price": biz.YuanToFen(float64(99 + i*20)), "plan_id": nil, "payment_method": "", "payment_time": nil,
			"repair_note": "", "create_time": now,
			"user":    snapUser(userDocs[uid1]),
			"car":     snapCarBrief(carDocs[carIDs[i]]),
			"station": snapMaintStation(maintDocs[sid]),
			"plan":    nil,
		}); err != nil {
			return err
		}
	}

	tires := []string{"左前", "右前", "左后", "右后"}
	for i := 0; i < 20; i++ {
		if err := insertID(db, "ev_tire_pressure", "id", int64(i+1), bson.M{
			"car_id": carIDs[i%len(carIDs)], "tire_position": tires[i%4],
			"pressure": 2.2 + float64(rng.Intn(8))/10, "temperature": 20 + float64(rng.Intn(15)),
			"warning_level": i % 3, "create_time": now,
		}); err != nil {
			return err
		}
	}

	cities := []struct{ code, name, prov string }{
		{"350100", "福州", "福建"},
		{"210200", "大连", "辽宁"}, {"210100", "沈阳", "辽宁"}, {"110100", "北京", "北京"},
		{"310100", "上海", "上海"}, {"440100", "广州", "广东"}, {"440300", "深圳", "广东"},
		{"330100", "杭州", "浙江"}, {"510100", "成都", "四川"}, {"420100", "武汉", "湖北"}, {"610100", "西安", "陕西"},
	}
	for i, c := range cities {
		if err := insertID(db, "ev_city", "id", int64(i+1), bson.M{"code": c.code, "name": c.name, "province": c.prov}); err != nil {
			return err
		}
	}

	weathers := []string{"小雨", "多云", "阴", "晴", "小雪", "晴", "多云"}
	for d := 0; d < 7; d++ {
		dt := now.AddDate(0, 0, -d)
		if err := insertID(db, "ev_weather", "id", int64(d+1), bson.M{
			"city": "福州", "weather_date": dt.Format("2006-01-02"), "weather": weathers[d],
			"temperature": fmt.Sprintf("%d~%d℃", 12+d, 22+d), "wind": "东南风3级", "humidity": "70%",
			"expire_at": weatherExpireOrZero(dt.Format("2006-01-02")),
		}); err != nil {
			return err
		}
	}

	operCar := carIDs[0]
	create1 := now.Add(-48 * time.Hour)
	if err := insertID(db, "ev_fault_report", "id", 1, bson.M{
		"report_no": "FR_SEED_1", "user_id": uid1, "car_id": operCar, "source": "scan", "fault_type": 1,
		"description": "刹车异响", "images": []string{}, "location_text": "东门附近", "status": 2,
		"handler": "管理员", "handle_remark": "已更换刹车片", "order_id": nil,
		"car": snapCarBrief(carDocs[operCar]), "user": snapUser(userDocs[uid1]),
		"timeline":    []bson.M{{"status": 0, "handler": "", "remark": "提交故障上报", "time": create1}},
		"create_time": create1, "update_time": now.Add(-24 * time.Hour),
	}); err != nil {
		return err
	}
	create2 := now.Add(-12 * time.Hour)
	u3 := phoneToUID["13800000003"]
	if err := insertID(db, "ev_fault_report", "id", 2, bson.M{
		"report_no": "FR_SEED_2", "user_id": u3, "car_id": carIDs[1], "source": "card",
		"fault_type": 3, "description": "前轮胎压偏低", "images": []string{}, "location_text": "", "status": 0,
		"handler": "", "handle_remark": "", "order_id": nil,
		"car": snapCarBrief(carDocs[carIDs[1]]), "user": snapUser(userDocs[u3]),
		"timeline":    []bson.M{{"status": 0, "handler": "", "remark": "提交故障上报", "time": create2}},
		"create_time": create2, "update_time": create2,
	}); err != nil {
		return err
	}
	create3 := now.Add(-6 * time.Hour)
	u2 := phoneToUID["13800000002"]
	if err := insertID(db, "ev_fault_report", "id", 3, bson.M{
		"report_no": "FR_SEED_3", "user_id": u2, "car_id": carIDs[2], "source": "scan",
		"fault_type": 4, "description": "电池续航下降明显", "images": []string{}, "location_text": "", "status": 1,
		"handler": "", "handle_remark": "处理中", "order_id": nil,
		"car": snapCarBrief(carDocs[carIDs[2]]), "user": snapUser(userDocs[u2]),
		"timeline":    []bson.M{{"status": 0, "handler": "", "remark": "提交故障上报", "time": create3}},
		"create_time": create3, "update_time": now.Add(-3 * time.Hour),
	}); err != nil {
		return err
	}
	return syncCounters(db)
}
