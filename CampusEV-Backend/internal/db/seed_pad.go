package db

import (
	"fmt"
	"time"

	"campus-ev/internal/media"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

const courseMinDocs = 20

func padCourseData(db *store.DB) error {
	now := time.Now().In(time.Local)
	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	adminHash, _ := bcrypt.GenerateFromPassword([]byte(seedAdminPassword()), bcrypt.DefaultCost)

	if err := padUntil(db, "ev_school", "id", func(id int64) bson.M {
		return bson.M{"name": fmt.Sprintf("合作院校%02d", id), "code": fmt.Sprintf("SCH%02d", id), "create_time": now}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_campus", "id", func(id int64) bson.M {
		return bson.M{
			"school_id": int64(1), "name": fmt.Sprintf("阳光学院扩展校区%02d", id),
			"address": fmt.Sprintf("福州市扩展校区地址%02d", id), "longitude": 119.45 + float64(id)*0.001,
			"latitude": 26.00 + float64(id)*0.001, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUsers(db, hash, now); err != nil {
		return err
	}
	if err := padUntil(db, "ev_admin", "id", func(id int64) bson.M {
		return bson.M{"username": fmt.Sprintf("ops%02d", id), "password": string(adminHash), "nickname": fmt.Sprintf("运维账号%02d", id), "create_time": now}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_station", "station_id", func(id int64) bson.M {
		campus := int64(1)
		if id%2 == 0 {
			campus = 2
		}
		name := fmt.Sprintf("扩展充电站%02d", id)
		return bson.M{
			"station_name": name, "address": fmt.Sprintf("校园扩展地址%02d", id), "longitude": 119.448 + float64(id)*0.0003,
			"latitude": 26.005 + float64(id)*0.0002, "electricity_price": 1.1, "pic_path": media.StationImage(name),
			"status": "0", "campus_id": campus, "covered": int(id % 2), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_swap_cabinet", "id", func(id int64) bson.M {
		return bson.M{
			"cabinet_no": fmt.Sprintf("CAB-%02d", id), "name": fmt.Sprintf("扩展换电柜%02d", id), "campus_id": int64(1 + id%2),
			"station_id": int64(1), "address": fmt.Sprintf("换电点%02d", id), "longitude": 119.45, "latitude": 26.00,
			"status": 1, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_pass_product", "id", func(id int64) bson.M {
		return bson.M{
			"name": fmt.Sprintf("扩展次卡%02d", id), "count": 5 + int(id), "valid_days": 7 + int(id%20),
			"price": 5 + float64(id), "description": "课程补齐卡券产品", "active": 1, "sort": int(id), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_credit_rule", "id", func(id int64) bson.M {
		return bson.M{
			"code": fmt.Sprintf("rule_%02d", id), "name": fmt.Sprintf("扩展扣分规则%02d", id), "category": 1 + int(id%2),
			"points": 3 + int(id%8), "description": "课程补齐信用规则", "enabled": 1, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_learning_video", "id", func(id int64) bson.M {
		title := fmt.Sprintf("安全学习视频%02d", id)
		return bson.M{
			"title": title, "description": "课程补齐学习视频", "duration_sec": 60 + int(id)*10, "points": 1 + int(id%2),
			"cover": media.LearnCover(title), "video_url": "", "enabled": 1, "sort": int(id), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_speed_period", "id", func(id int64) bson.M {
		return bson.M{
			"campus_id": int64(1 + id%2), "name": fmt.Sprintf("扩展限速时段%02d", id), "days_of_week": "1,2,3,4,5",
			"start_time": "08:00:00", "end_time": "09:00:00", "max_speed": 15 + int(id%10), "enabled": 1, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_maintenance_station", "id", func(id int64) bson.M {
		return bson.M{
			"service_station_name": fmt.Sprintf("扩展维保站%02d", id), "city": "福州",
			"address": fmt.Sprintf("维保地址%02d", id), "phone": fmt.Sprintf("0591-8800%04d", id), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_maintenance_plan", "id", func(id int64) bson.M {
		return bson.M{
			"station_id": int64(1 + (id-1)%4), "plan_name": fmt.Sprintf("扩展维保方案%02d", id),
			"maintenance_type": int(id % 2), "price": 80 + float64(id)*3, "duration": 1 + int(id%3), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_city", "id", func(id int64) bson.M {
		return bson.M{"code": fmt.Sprintf("9%05d", id), "name": fmt.Sprintf("扩展城市%02d", id), "province": "福建"}
	}); err != nil {
		return err
	}

	users, _ := db.Find("sys_user", bson.M{}, bson.D{{Key: "user_id", Value: 1}}, 0, 0)
	if err := padRelated(db, users, now); err != nil {
		return err
	}
	return syncCounters(db)
}

func padUntil(db *store.DB, coll, key string, build func(int64) bson.M) error {
	n, err := db.Count(coll, bson.M{})
	if err != nil {
		return err
	}
	for n < courseMinDocs {
		id := nextSeedID(db, coll, key)
		if err := insertID(db, coll, key, id, build(id)); err != nil {
			return err
		}
		n++
	}
	return nil
}

func padUsers(db *store.DB, hash []byte, now time.Time) error {
	n, err := db.Count("sys_user", bson.M{})
	if err != nil {
		return err
	}
	// 演示账号不预置实名，其余用户实名要满 20 条，因此用户数至少 21。
	for n < courseMinDocs+1 {
		id := nextSeedID(db, "sys_user", "user_id")
		phone := fmt.Sprintf("139%08d", id)
		if err := insertID(db, "sys_user", "user_id", id, bson.M{
			"user_name": phone, "nick_name": fmt.Sprintf("补齐用户%02d", id), "phonenumber": phone, "password": string(hash),
			"avatar": media.SeedPath("avatar-default.jpg"), "email": "", "sex": "0", "status": "0",
			"school_id": int64(1), "campus_id": int64(1 + id%2), "create_time": now,
		}); err != nil {
			return err
		}
		if err := db.Insert("ev_wallet", bson.M{"_id": id, "user_id": id, "balance": 30.0 + float64(id), "updated_at": now}); err != nil && !store.IsDup(err) {
			return err
		}
		if err := db.Insert("ev_credit_account", bson.M{"_id": id, "user_id": id, "score": 80 + int(id%20), "academic_year": "", "updated_at": now}); err != nil && !store.IsDup(err) {
			return err
		}
		n++
	}
	return nil
}

func padRelated(db *store.DB, users []bson.M, now time.Time) error {
	uid := func(i int) int64 {
		if len(users) == 0 {
			return 1
		}
		return store.Int64(users[i%len(users)], "user_id")
	}
	if err := padUntil(db, "ev_wallet_txn", "id", func(id int64) bson.M {
		u := uid(int(id))
		return bson.M{
			"txn_no": fmt.Sprintf("TXNPAD%04d", id), "user_id": u, "txn_type": 1, "amount": 10.0,
			"balance_before": 20.0, "balance_after": 30.0, "channel": "WECHAT", "ref_type": "", "remark": "课程补齐流水", "create_time": now.Add(-time.Duration(id) * time.Hour),
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_user_pass", "id", func(id int64) bson.M {
		return bson.M{
			"user_id": uid(int(id)), "product_id": int64(1), "name": "月卡·10次", "kind": 1, "vehicle_id": nil,
			"total_count": 10, "remaining_count": 10 - int(id%5), "start_time": now.AddDate(0, 0, -int(id)),
			"expire_time": now.AddDate(0, 0, 30), "status": 1, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_pass_usage", "id", func(id int64) bson.M {
		return bson.M{"user_id": uid(int(id)), "user_pass_id": id, "ride_id": int64(1 + id%20), "used_at": now.Add(-time.Duration(id) * time.Hour)}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_credit_log", "id", func(id int64) bson.M {
		return bson.M{
			"user_id": uid(int(id)), "change_amount": -2, "before_score": 90, "after_score": 88, "type": 1,
			"reason": "课程补齐信用流水", "ref_type": "RULE", "operator": "系统", "create_time": now.Add(-time.Duration(id) * time.Hour),
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_learning_record", "id", func(id int64) bson.M {
		return bson.M{"user_id": uid(int(id)), "video_id": int64(1 + id%3), "points": 1, "create_time": now.Add(-time.Duration(id) * time.Hour)}
	}); err != nil {
		return err
	}
	for i := 0; i < len(users); i++ {
		u := users[i]
		userID := store.Int64(u, "user_id")
		// 演示账号 13812340721 留给登录后自行提交实名，避免冒烟和自动审核被种子拦住。
		if userID == 1 || db.Exists("ev_realname", bson.M{"user_id": userID}) {
			continue
		}
		n, _ := db.Count("ev_realname", bson.M{})
		if n >= courseMinDocs {
			break
		}
		id := nextSeedID(db, "ev_realname", "id")
		if err := insertID(db, "ev_realname", "id", id, bson.M{
			"user_id": userID, "id_type": 1, "real_name": store.Str(u, "nick_name"), "id_number": fmt.Sprintf("35010220000202%04d", userID),
			"student_no": fmt.Sprintf("2027%04d", userID), "school_id": int64(1), "campus_id": store.Int64(u, "campus_id"),
			"status": 1, "reviewer": "种子数据", "reviewed_at": now, "create_time": now, "update_time": now,
			"id_front_img": "", "id_back_img": "", "student_card_img": "", "reject_reason": "",
		}); err != nil {
			return err
		}
	}
	if err := padUntil(db, "ev_driver_license", "id", func(id int64) bson.M {
		return bson.M{
			"user_id": uid(int(id)), "license_no": fmt.Sprintf("D%08d", id), "license_class": "D",
			"valid_from": now.AddDate(-1, 0, 0), "valid_until": now.AddDate(5, 0, 0), "image_path": "",
			"status": 1, "reject_reason": "", "reviewer": "种子数据", "reviewed_at": now, "create_time": now, "update_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_rfid_pass", "id", func(id int64) bson.M {
		return bson.M{
			"pass_no": fmt.Sprintf("RFID%06d", id), "user_id": uid(int(id)), "status": 1, "remark": "课程补齐通行证",
			"issued_at": now, "create_time": now, "update_time": now,
		}
	}); err != nil {
		return err
	}
	passes, _ := db.Find("ev_rfid_pass", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err := padUntil(db, "ev_private_vehicle", "id", func(id int64) bson.M {
		passID := int64(1)
		if int(id) <= len(passes) {
			passID = store.Int64(passes[id-1], "id")
		} else if len(passes) > 0 {
			passID = store.Int64(passes[int(id-1)%len(passes)], "id")
		}
		return bson.M{
			"user_id": uid(int(id)), "plate_city": "福州", "plate_no": fmt.Sprintf("A%05d", id),
			"brand": "雅迪", "model": "私人车", "color": "白", "vin": fmt.Sprintf("VINPAD%06d", id),
			"rfid_pass_id": passID, "status": 1, "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_rfid_access_log", "id", func(id int64) bson.M {
		return bson.M{
			"pass_id": int64(1), "campus_id": int64(1), "gate_name": fmt.Sprintf("门岗%02d", 1+id%4),
			"direction": 1 + int(id%2), "access_time": now.Add(-time.Duration(id) * time.Hour),
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_maintenance_appointment", "id", func(id int64) bson.M {
		return bson.M{
			"appoint_no": fmt.Sprintf("MAPAD%04d", id), "user_id": uid(int(id)), "car_id": int64(1 + id%60),
			"station_id": int64(1 + id%4), "station_name": "扩展维保站", "customer_name": "补齐联系人",
			"customer_phone": "13800000001", "maintenance_time": now.Add(time.Duration(id) * 24 * time.Hour),
			"status": int(id % 4), "total_price": 99 + float64(id), "create_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_weather", "id", func(id int64) bson.M {
		return bson.M{
			"city": "福州", "weather_date": now.AddDate(0, 0, -int(id)).Format("2006-01-02"),
			"weather": "多云", "temperature": "15~23℃", "wind": "东南风2级", "humidity": "68%",
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_sms_code", "id", func(id int64) bson.M {
		return bson.M{"phone": fmt.Sprintf("139%08d", id), "code": fmt.Sprintf("%06d", 100000+id), "expire_time": now.Add(10 * time.Minute), "used": 1}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_home_pile", "id", func(id int64) bson.M {
		return bson.M{"user_id": uid(int(id)), "pile_no": fmt.Sprintf("HP%04d", id), "name": fmt.Sprintf("家用桩%02d", id), "power": 0.24, "status": 1, "create_time": now}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_home_pile_share", "id", func(id int64) bson.M {
		return bson.M{"home_pile_id": id, "owner_user_id": uid(int(id)), "address": fmt.Sprintf("宿舍楼%02d", id), "price": 1.0, "available": 1, "create_time": now}
	}); err != nil {
		return err
	}
	rides, _ := db.Find("ev_ride_order", bson.M{}, bson.D{{Key: "ride_id", Value: 1}}, 0, 0)
	if err := padUntil(db, "ev_order_lock", "id", func(id int64) bson.M {
		rideID := id
		carID := int64(1 + id%60)
		userID := uid(int(id))
		if len(rides) > 0 {
			ride := rides[int(id-1)%len(rides)]
			rideID = store.Int64(ride, "ride_id")
			carID = store.Int64(ride, "car_id")
			userID = store.Int64(ride, "user_id")
		}
		return bson.M{
			"user_id": userID, "vehicle_id": carID, "order_type": "ride", "order_id": rideID,
			"locked_at": now.Add(-time.Duration(id) * time.Minute), "expire_at": now.Add(-time.Duration(id) * time.Minute),
			"status": 0, "release_reason": "seed", "release_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padUntil(db, "ev_fault_report", "id", func(id int64) bson.M {
		return bson.M{
			"report_no": fmt.Sprintf("FR_PAD_%02d", id), "user_id": uid(int(id)), "car_id": int64(1 + id%60),
			"source": "scan", "fault_type": 1 + int(id%6), "description": "课程补齐故障记录", "images": "[]",
			"location_text": "校园内", "status": int(id % 4), "handler": "管理员", "handle_remark": "已记录",
			"create_time": now.Add(-time.Duration(id) * time.Hour), "update_time": now,
		}
	}); err != nil {
		return err
	}
	if err := padBrakeRatings(db, now); err != nil {
		return err
	}
	return nil
}

func padBrakeRatings(db *store.DB, now time.Time) error {
	n, err := db.Count("ev_brake_rating", bson.M{})
	if err != nil {
		return err
	}
	rides, err := db.Find("ev_ride_order", bson.M{}, bson.D{{Key: "ride_id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	rated := map[int64]bool{}
	existing, _ := db.Find("ev_brake_rating", bson.M{}, nil, 0, 0)
	for _, row := range existing {
		rated[store.Int64(row, "ride_id")] = true
	}
	for n < courseMinDocs {
		var ride bson.M
		for _, item := range rides {
			if !rated[store.Int64(item, "ride_id")] {
				ride = item
				break
			}
		}
		if ride == nil {
			return fmt.Errorf("刹车评分无法补齐：没有可关联的骑行订单")
		}
		id := nextSeedID(db, "ev_brake_rating", "id")
		rideID := store.Int64(ride, "ride_id")
		if err := insertID(db, "ev_brake_rating", "id", id, bson.M{
			"user_id": store.Int64(ride, "user_id"), "car_id": store.Int64(ride, "car_id"), "ride_id": rideID,
			"score": 1 + int(id%5), "comment": "课程补齐刹车评分", "create_time": now,
		}); err != nil {
			return err
		}
		rated[rideID] = true
		n++
	}
	return nil
}
