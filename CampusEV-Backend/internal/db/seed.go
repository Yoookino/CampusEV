package db

import (
	"database/sql"
	"fmt"
	"math"
	"math/rand"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/media"
	"golang.org/x/crypto/bcrypt"
)

func Seed(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sys_user`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return seedSupplement(db)
	}
	if err := seedAll(db); err != nil {
		return err
	}
	if err := backfillMedia(db); err != nil {
		return err
	}
	return seedV5(db)
}

func seedSupplement(db *sql.DB) error {
	if err := backfillEBikeScale(db); err != nil {
		return err
	}
	if err := backfillActiveChargeCars(db); err != nil {
		return err
	}
	if err := backfillMedia(db); err != nil {
		return err
	}
	return seedV5(db)
}

func backfillActiveChargeCars(db *sql.DB) error {
	rows, err := db.Query(`SELECT order_id, user_id, car_id FROM ev_charging_order WHERE order_type=1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type active struct{ oid, uid, carID int64 }
	var list []active
	for rows.Next() {
		var a active
		if err := rows.Scan(&a.oid, &a.uid, &a.carID); err != nil {
			continue
		}
		list = append(list, a)
	}
	now := time.Now()
	for _, a := range list {
		if biz.UserCanChargeVehicle(db, a.carID, a.uid, now) {
			continue
		}
		var next int64
		err := db.QueryRow(`SELECT car_id FROM ev_vehicle
			WHERE status=1 AND (
				(plate_nature=2 AND owner_user_id=?)
				OR (rent_user_id=? AND rent_expire_time IS NOT NULL AND rent_expire_time>?)
			)
			ORDER BY plate_nature DESC, car_id LIMIT 1`, a.uid, a.uid, now).Scan(&next)
		if err != nil || next == 0 {
			continue
		}
		_, _ = db.Exec(`UPDATE ev_charging_order SET car_id=? WHERE order_id=? AND order_type=1`, next, a.oid)
		_, _ = db.Exec(`UPDATE ev_vehicle SET status=3 WHERE car_id=?`, next)
		var still int
		_ = db.QueryRow(`SELECT COUNT(*) FROM ev_charging_order WHERE car_id=? AND order_type=1`, a.carID).Scan(&still)
		if still == 0 {
			_, _ = db.Exec(`UPDATE ev_vehicle SET status=1 WHERE car_id=? AND status=3`, a.carID)
		}
	}
	return nil
}

func backfillEBikeScale(db *sql.DB) error {
	if _, err := db.Exec(`UPDATE ev_pile SET capacity = CASE WHEN rate=1 THEN 0.48 ELSE 0.24 END WHERE capacity >= 3`); err != nil {
		return err
	}
	_, _ = db.Exec(`UPDATE ev_home_pile SET power=0.24 WHERE power >= 3`)

	rows, err := db.Query(`SELECT o.order_id, o.pile_id, o.car_id, o.station_id, o.charged_quantity, o.charging_duration, o.order_type, o.payment_amount
		FROM ev_charging_order o WHERE o.order_type IN (2,3) AND o.charging_duration > 0`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		id, pileID, carID, stationID int64
		qty, dur, paid               float64
		orderType                    int
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.pileID, &r.carID, &r.stationID, &r.qty, &r.dur, &r.orderType, &r.paid); err != nil {
			continue
		}
		list = append(list, r)
	}
	for _, r := range list {
		var rate int
		var capacity, battery, price float64
		_ = db.QueryRow(`SELECT rate, capacity FROM ev_pile WHERE pile_id=?`, r.pileID).Scan(&rate, &capacity)
		_ = db.QueryRow(`SELECT battery_capacity FROM ev_vehicle WHERE car_id=?`, r.carID).Scan(&battery)
		_ = db.QueryRow(`SELECT electricity_price FROM ev_station WHERE station_id=?`, r.stationID).Scan(&price)
		qty := biz.SessionKWh(r.dur, biz.PilePowerKW(rate, capacity), battery)
		if math.Abs(qty-r.qty) < 0.01 {
			continue
		}
		elec := math.Round(qty*price*100) / 100
		svc := math.Round(qty*0.2*100) / 100
		total := math.Round((elec+svc)*100) / 100
		paid := r.paid
		if paid > 0 {
			paid = total
		}
		_, _ = db.Exec(`UPDATE ev_charging_order SET charged_quantity=?, electricity_cost=?, service_fee=?, total_amount=?, payment_amount=? WHERE order_id=?`,
			qty, elec, svc, total, paid, r.id)
	}
	return nil
}

func backfillMedia(db *sql.DB) error {
	if err := media.EnsureSeedFiles(); err != nil {
		return err
	}
	rows, err := db.Query(`SELECT car_id, COALESCE(the_brand_of_the_vehicle, car_name, ''), COALESCE(image_paths,'') FROM ev_vehicle`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var brand, imgs string
		if err := rows.Scan(&id, &brand, &imgs); err != nil {
			continue
		}
		if imgs != "" && imgs != "[]" && imgs != "null" {
			continue
		}
		path := media.BrandImage(brand)
		_, _ = db.Exec(`UPDATE ev_vehicle SET image_paths=? WHERE car_id=?`, fmt.Sprintf(`["%s"]`, path), id)
	}
	stRows, err := db.Query(`SELECT station_id, station_name, COALESCE(pic_path,'') FROM ev_station`)
	if err != nil {
		return err
	}
	defer stRows.Close()
	for stRows.Next() {
		var id int64
		var name, pic string
		if err := stRows.Scan(&id, &name, &pic); err != nil {
			continue
		}
		if pic != "" {
			continue
		}
		_, _ = db.Exec(`UPDATE ev_station SET pic_path=? WHERE station_id=?`, media.StationImage(name), id)
	}
	_, _ = db.Exec(`UPDATE sys_user SET avatar=? WHERE avatar='' OR avatar IS NULL`, media.SeedPath("avatar-default.jpg"))
	vRows, err := db.Query(`SELECT id, title, COALESCE(cover,'') FROM ev_learning_video`)
	if err != nil {
		return err
	}
	defer vRows.Close()
	for vRows.Next() {
		var id int64
		var title, cover string
		if err := vRows.Scan(&id, &title, &cover); err != nil {
			continue
		}
		if cover != "" {
			continue
		}
		_, _ = db.Exec(`UPDATE ev_learning_video SET cover=? WHERE id=?`, media.LearnCover(title), id)
	}
	return nil
}

func seedAll(db *sql.DB) error {
	rng := rand.New(rand.NewSource(42))
	now := time.Now().In(time.Local)
	academicYear := biz.CurrentAcademicYear(now)

	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	adminHash, _ := bcrypt.GenerateFromPassword([]byte(seedAdminPassword()), bcrypt.DefaultCost)

	_, err := db.Exec(`INSERT INTO ev_school (name, code, create_time) VALUES (?,?,?)`,
		"阳光学院", "YGU", now)
	if err != nil {
		return err
	}
	campuses := []struct {
		name, addr string
		lon, lat   float64
	}{
		{"阳光学院（校本部）", "福州市马尾区登龙路99号", 119.447887, 26.005046},
		{"阳光学院（滨海校区）", "福州市长乐区古槐镇屿头村金滨路999号", 119.563298, 25.898735},
	}
	for _, c := range campuses {
		_, err := db.Exec(`INSERT INTO ev_campus (school_id, name, address, longitude, latitude, create_time) VALUES (1,?,?,?,?,?)`,
			c.name, c.addr, c.lon, c.lat, now)
		if err != nil {
			return err
		}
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
		users = append(users, userSpec{
			fmt.Sprintf("138000000%02d", i+1), name, string(hash), campusID,
		})
	}

	phoneToUID := make(map[string]int64, len(users))
	for _, u := range users {
		res, err := db.Exec(`INSERT INTO sys_user (user_name,nick_name,phonenumber,password,avatar,email,sex,status,school_id,campus_id,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			u.phone, u.nick, u.phone, u.pwd, media.SeedPath("avatar-default.jpg"), "", "0", "0", 1, u.campusID, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		phoneToUID[u.phone] = id

		balance := 50.0 + float64(rng.Intn(251))
		if u.phone == "13812340721" {
			balance = 200.0
		}
		balance = float64(int(balance*100+0.5)) / 100
		_, err = db.Exec(`INSERT INTO ev_wallet (user_id, balance, updated_at) VALUES (?,?,?)`, id, balance, now)
		if err != nil {
			return err
		}
		txnNo := fmt.Sprintf("TXNINIT%d", id)
		_, err = db.Exec(`INSERT INTO ev_wallet_txn (txn_no,user_id,txn_type,amount,balance_before,balance_after,channel,ref_type,ref_id,remark,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			txnNo, id, 1, balance, 0, balance, "WECHAT", "", nil, "种子数据初始充值", now)
		if err != nil {
			return err
		}

		score := 100
		if u.phone == "13800000001" {
			score = 55
		} else if u.phone == "13800000003" {
			score = 35
		}
		_, err = db.Exec(`INSERT INTO ev_credit_account (user_id, score, academic_year, updated_at) VALUES (?,?,?,?)`,
			id, score, academicYear, now)
		if err != nil {
			return err
		}
		if u.phone == "13800000001" {
			_, err = db.Exec(`INSERT INTO ev_credit_log (user_id,change_amount,before_score,after_score,type,reason,ref_type,ref_id,operator,create_time) VALUES (?,?,?,?,?,?,?,?,?,?)`,
				id, -45, 100, 55, 1, "超速行驶等多项违规", "RULE", nil, "系统", now.Add(-48*time.Hour))
			if err != nil {
				return err
			}
		}
		if u.phone == "13800000003" {
			_, err = db.Exec(`INSERT INTO ev_credit_log (user_id,change_amount,before_score,after_score,type,reason,ref_type,ref_id,operator,create_time) VALUES (?,?,?,?,?,?,?,?,?,?)`,
				id, -65, 100, 35, 1, "逆行/闯红灯及超时未还车", "RULE", nil, "系统", now.Add(-72*time.Hour))
			if err != nil {
				return err
			}
			_, err = db.Exec(`INSERT INTO ev_realname (user_id,id_type,real_name,id_number,student_no,school_id,campus_id,status,reviewer,reviewed_at,create_time,update_time) VALUES (?,1,?,?,?,1,2,1,'种子数据',?,?,?)`,
				id, u.nick, "350102200001011235", "20260003", now, now, now)
			if err != nil {
				return err
			}
		}
	}

	_, err = db.Exec(`INSERT INTO ev_admin (username,password,nickname,create_time) VALUES (?,?,?,?)`,
		"admin", string(adminHash), "系统管理员", now)
	if err != nil {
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
	for _, p := range passProducts {
		_, err := db.Exec(`INSERT INTO ev_pass_product (name,count,valid_days,price,description,active,sort,create_time) VALUES (?,?,?,?,?,1,?,?)`,
			p.name, p.count, p.validDays, p.price, p.desc, p.sort, now)
		if err != nil {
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
	for _, r := range creditRules {
		_, err := db.Exec(`INSERT INTO ev_credit_rule (code,name,category,points,description,enabled,create_time) VALUES (?,?,?,?,?,1,?)`,
			r.code, r.name, r.category, r.points, r.desc, now)
		if err != nil {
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
	for _, v := range videos {
		_, err := db.Exec(`INSERT INTO ev_learning_video (title,description,duration_sec,points,cover,video_url,enabled,sort,create_time) VALUES (?,?,?,?,?,?,1,?,?)`,
			v.title, v.desc, v.dur, v.points, media.LearnCover(v.title), "", v.sort, now)
		if err != nil {
			return err
		}
	}

	_, err = db.Exec(`INSERT INTO ev_speed_period (campus_id,name,days_of_week,start_time,end_time,max_speed,enabled,create_time) VALUES (NULL,?,?,?,?,?,1,?)`,
		"下课时段（上午）", "1,2,3,4,5", "11:40:00", "12:10:00", 20, now)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO ev_speed_period (campus_id,name,days_of_week,start_time,end_time,max_speed,enabled,create_time) VALUES (NULL,?,?,?,?,?,1,?)`,
		"下课时段（傍晚）", "1,2,3,4,5", "17:20:00", "17:50:00", 20, now)
	if err != nil {
		return err
	}

	uid1 := phoneToUID["13812340721"]
	uidZhang := phoneToUID["13800000001"]
	passRes, err := db.Exec(`INSERT INTO ev_rfid_pass (pass_no,user_id,status,remark,issued_at,create_time,update_time) VALUES (?,?,1,?,?,?,?)`,
		"E2A1B3C4D5", uid1, "", now, now, now)
	if err != nil {
		return err
	}
	passID1, _ := passRes.LastInsertId()
	_, err = db.Exec(`INSERT INTO ev_rfid_access_log (pass_id,campus_id,gate_name,direction,access_time) VALUES (?,?,?,?,?)`,
		passID1, 1, "东门", 1, now.Add(-2*time.Hour))
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO ev_rfid_access_log (pass_id,campus_id,gate_name,direction,access_time) VALUES (?,?,?,?,?)`,
		passID1, 1, "东门", 2, now.Add(-90*time.Minute))
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO ev_rfid_pass (pass_no,user_id,status,remark,issued_at,create_time,update_time) VALUES (?,?,0,?,NULL,?,?)`,
		"A1B2C3D4", uidZhang, "待审核申请", now, now)
	if err != nil {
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
	for _, s := range stations {
		res, err := db.Exec(`INSERT INTO ev_station (station_name,address,longitude,latitude,electricity_price,pic_path,status,campus_id,create_time) VALUES (?,?,?,?,?,?,?,?,?)`,
			s.name, s.addr, s.lon, s.lat, s.price, media.StationImage(s.name), "0", s.campusID, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		stationIDs = append(stationIDs, id)
		stationCampus = append(stationCampus, s.campusID)
	}

	states := []int{3, 3, 3, 2, 2, 2, 2, 5, 5, 1}
	pileCounts := []int{12, 10, 10, 10}
	pileIdx := 0
	for si, sid := range stationIDs {
		for j := 1; j <= pileCounts[si]; j++ {
			pileIdx++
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
			_, err := db.Exec(`INSERT INTO ev_pile (station_id,pile_name,pile_no,pile_type,pile_state,voltage,rate,capacity,addr,franchisees,license_tag,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
				sid, fmt.Sprintf("%d号充电桩", j), fmt.Sprintf("CD-%c%03d", 'A'+si, j),
				ptype, st, volt, rate, biz.PilePowerKW(rate, 0), stations[si].addr, "校园能源", "", now)
			if err != nil {
				return err
			}
		}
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
	for i := 1; i <= 60; i++ {
		b := brands[i%len(brands)]
		campusID := int64(1)
		if i > 30 {
			campusID = 2
		}
		plateNature := 1
		var ownerID sql.NullInt64
		if i > 42 {
			plateNature = 2
			owner := int64(2 + (i-43)%9)
			if i == 43 {
				owner = 1
			}
			ownerID = sql.NullInt64{Int64: owner, Valid: true}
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
		var curStation sql.NullInt64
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
				curStation = sql.NullInt64{Int64: stationIDs[stIdx], Valid: true}
			} else {
				for idx, cid := range stationCampus {
					if cid == campusID {
						curStation = sql.NullInt64{Int64: stationIDs[idx], Valid: true}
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
		if curStation.Valid {
			for idx, sid := range stationIDs {
				if sid == curStation.Int64 {
					lon, lat = stations[idx].lon, stations[idx].lat
					break
				}
			}
		} else {
			lon += float64(i%5-2) * 0.00042
			lat += float64(i%7-3) * 0.00031
		}
		mile := 60 + rng.Intn(60)
		power := 400 + rng.Intn(800)
		res, err := db.Exec(`INSERT INTO ev_vehicle (car_name,car_models,license_tag,frame_number,total_power,total_torque,battery_capacity,battery_brand,consume_electricity,standard_total_mileage,drive_type,conductor,wheelbase,curb_weight,trunk_volume,the_brand_of_the_vehicle,unique_identification_of_the_vehicle,image_paths,status,current_station_id,longitude,latitude,campus_id,plate_city,plate_nature,monthly_rent_price,condition_label,owner_user_id,remark,create_time,update_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			b.brand, b.model, licenseTag, fmt.Sprintf("FN%08d", i),
			power, 80+rng.Intn(40), 1.0+float64(rng.Intn(10))/10, "宁德",
			1.2, mile, "后轮驱动", 1700+rng.Intn(200), 1200+rng.Intn(100), 55+rng.Intn(15), 20,
			b.brand, fmt.Sprintf("UID-%d", i), fmt.Sprintf(`["%s"]`, media.BrandImage(b.brand)), status, curStation, lon, lat, campusID, "福州", plateNature, rentPrice, condLabel, ownerID, "", now, now)
		if err != nil {
			return err
		}
		cid, _ := res.LastInsertId()
		carIDs = append(carIDs, cid)
	}

	for _, cid := range carIDs {
		months := 6 + rng.Intn(7)
		base := 80.0 + float64(rng.Intn(50))
		for m := 0; m < months; m++ {
			rm := 202601 + m
			base += float64(5 + rng.Intn(25))
			_, err := db.Exec(`INSERT INTO ev_car_mileage (car_id,car_mileage,record_month,create_time) VALUES (?,?,?,?)`,
				cid, base, rm, now.AddDate(0, -months+m, 0))
			if err != nil {
				return err
			}
		}
	}

	for i := 1; i <= 30; i++ {
		st := 1 + i%4
		var vid, sid sql.NullInt64
		if st == 2 && i <= len(carIDs) {
			vid = sql.NullInt64{Int64: carIDs[i-1], Valid: true}
		}
		if st == 3 {
			sid = sql.NullInt64{Int64: stationIDs[i%4], Valid: true}
		}
		_, err := db.Exec(`INSERT INTO ev_battery (battery_no,capacity,soc,status,vehicle_id,station_id) VALUES (?,?,?,?,?,?)`,
			fmt.Sprintf("BAT-%04d", i), 1.5, 40+rng.Intn(60), st, vid, sid)
		if err != nil {
			return err
		}
	}

	uid2 := phoneToUID["13800000001"]
	for i := 1; i <= 20; i++ {
		uid := uid1
		if i%2 == 0 {
			uid = uid2
		}
		_, err := db.Exec(`INSERT INTO ev_battery_swap (swap_no,user_id,vehicle_id,old_battery_id,new_battery_id,station_id,swap_time) VALUES (?,?,?,?,?,?,?)`,
			fmt.Sprintf("SW%06d", i), uid, carIDs[i%len(carIDs)], i, i+1, stationIDs[i%4], now.Add(-time.Duration(i)*24*time.Hour))
		if err != nil {
			return err
		}
	}

	pileRows, _ := db.Query(`SELECT pile_id, station_id FROM ev_pile WHERE pile_state=3 LIMIT 5`)
	var pilePairs [][2]int64
	for pileRows.Next() {
		var pid, sid int64
		_ = pileRows.Scan(&pid, &sid)
		pilePairs = append(pilePairs, [2]int64{pid, sid})
	}
	_ = pileRows.Close()

	for k := 0; k < 2 && k < len(pilePairs); k++ {
		pp := pilePairs[k]
		car := carIDs[20+k]
		uidPick := uid1
		if k == 1 {
			uidPick = uid2
		}
		_ = db.QueryRow(`SELECT car_id FROM ev_vehicle WHERE status=1 AND ((plate_nature=2 AND owner_user_id=?) OR (rent_user_id=? AND rent_expire_time>NOW())) ORDER BY plate_nature DESC, car_id LIMIT 1`, uidPick, uidPick).Scan(&car)
		uid := uid1
		if k == 1 {
			uid = uid2
		}
		bt := now.Add(-30 * time.Minute)
		_, err := db.Exec(`INSERT INTO ev_charging_order (order_no,user_id,car_id,station_id,pile_id,order_type,begin_time,create_time) VALUES (?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("CO%s%03d", now.Format("20060102"), k+1), uid, car, pp[1], pp[0], 1, bt, bt)
		if err != nil {
			return err
		}
		_, _ = db.Exec(`UPDATE ev_pile SET pile_state=2 WHERE pile_id=?`, pp[0])
		_, _ = db.Exec(`UPDATE ev_vehicle SET status=3 WHERE car_id=?`, car)
	}

	for i := 0; i < 28; i++ {
		ot := 3
		if i < 3 {
			ot = 2
		}
		var pid int64 = 1
		var sid int64 = stationIDs[0]
		_ = db.QueryRow(`SELECT pile_id, station_id FROM ev_pile LIMIT 1 OFFSET ?`, i%42).Scan(&pid, &sid)
		car := carIDs[i%len(carIDs)]
		uid := uid1
		if i%3 == 0 {
			uid = uid2
		}
		dur := 40.0 + float64(rng.Intn(140))
		var rate int
		var capacity, battery float64
		_ = db.QueryRow(`SELECT rate, capacity FROM ev_pile WHERE pile_id=?`, pid).Scan(&rate, &capacity)
		_ = db.QueryRow(`SELECT battery_capacity FROM ev_vehicle WHERE car_id=?`, car).Scan(&battery)
		qty := biz.SessionKWh(dur, biz.PilePowerKW(rate, capacity), battery)
		var price float64
		_ = db.QueryRow(`SELECT electricity_price FROM ev_station WHERE station_id=?`, sid).Scan(&price)
		elec := qty * price
		svc := qty * 0.2
		total := elec + svc
		bt := now.Add(-time.Duration(i+2) * 24 * time.Hour)
		et := bt.Add(time.Duration(dur) * time.Minute)
		var payAmt float64
		var payM string
		var payT sql.NullTime
		if ot == 3 {
			payAmt = total
			payM = "BALANCE"
			payT = sql.NullTime{Time: et, Valid: true}
		}
		_, err := db.Exec(`INSERT INTO ev_charging_order (order_no,user_id,car_id,station_id,pile_id,order_type,charged_quantity,charging_duration,electricity_cost,service_fee,total_amount,payment_amount,payment_method,begin_time,end_time,payment_time,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("COH%05d", i), uid, car, sid, pid, ot, qty, dur, elec, svc, total,
			payAmt, payM, bt, et, payT, bt)
		if err != nil {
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
	payMethods := map[string]string{
		"BALANCE": "BALANCE",
		"CARD":    "CARD",
		"RENT":    "RENT",
	}

	for i := 0; i < 25; i++ {
		st := 3
		if i == 0 {
			st = 1
			_, _ = db.Exec(`UPDATE ev_vehicle SET status=2, current_station_id=NULL WHERE car_id=?`, carIDs[4])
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
		var end sql.NullTime
		var endSt sql.NullInt64
		if st != 1 {
			end = sql.NullTime{Time: start.Add(time.Duration(dur) * time.Minute), Valid: true}
			endIdx := (stIdx + 1) % len(stationIDs)
			if stationCampus[endIdx] != campusID {
				for j := 0; j < len(stationIDs); j++ {
					if stationCampus[j] == campusID {
						endIdx = j
						break
					}
				}
			}
			endSt = sql.NullInt64{Int64: stationIDs[endIdx], Valid: true}
		} else {
			start = now.Add(-15 * time.Minute)
		}
		var payT sql.NullTime
		if st == 3 && end.Valid {
			payT = sql.NullTime{Time: end.Time, Valid: true}
		}
		_, err := db.Exec(`INSERT INTO ev_ride_order (ride_no,user_id,car_id,campus_id,start_station_id,end_station_id,start_time,end_time,duration_min,distance_km,amount,status,fee_mode,payment_method,user_pass_id,payment_time,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("RD%06d", i), uid, car, campusID, stt, endSt, start, end, dur, dist, amt, st, feeMode, payMethod, nil, payT, start)
		if err != nil {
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
	for _, m := range maintStations {
		res, err := db.Exec(`INSERT INTO ev_maintenance_station (service_station_name,city,address,phone,create_time) VALUES (?,?,?,?,?)`,
			m.name, m.city, m.addr, m.phone, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		maintIDs = append(maintIDs, id)
	}
	for i, mid := range maintIDs {
		for j := 1; j <= 2; j++ {
			mt := 0
			if j == 2 {
				mt = 1
			}
			_, err := db.Exec(`INSERT INTO ev_maintenance_plan (station_id,plan_name,maintenance_type,price,duration,create_time) VALUES (?,?,?,?,?,?)`,
				mid, fmt.Sprintf("方案%d-%d", i+1, j), mt, float64(99+j*50), 1+j, now)
			if err != nil {
				return err
			}
		}
	}
	for i := 0; i < 6; i++ {
		_, err := db.Exec(`INSERT INTO ev_maintenance_appointment (appoint_no,user_id,car_id,station_id,station_name,customer_name,customer_phone,maintenance_time,status,total_price,create_time) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("MA%04d", i), uid1, carIDs[i], maintIDs[i%4], maintStations[i%4].name,
			"张伟", "13800000001", now.Add(time.Duration(i+3)*24*time.Hour), i%4, float64(99+i*20), now)
		if err != nil {
			return err
		}
	}

	tires := []string{"左前", "右前", "左后", "右后"}
	for i := 0; i < 20; i++ {
		_, err := db.Exec(`INSERT INTO ev_tire_pressure (car_id,tire_position,pressure,temperature,warning_level,create_time) VALUES (?,?,?,?,?,?)`,
			carIDs[i%len(carIDs)], tires[i%4], 2.2+float64(rng.Intn(8))/10, 20+float64(rng.Intn(15)), i%3, now)
		if err != nil {
			return err
		}
	}

	cities := []struct{ code, name, prov string }{
		{"350100", "福州", "福建"},
		{"210200", "大连", "辽宁"}, {"210100", "沈阳", "辽宁"}, {"110100", "北京", "北京"},
		{"310100", "上海", "上海"}, {"440100", "广州", "广东"}, {"440300", "深圳", "广东"},
		{"330100", "杭州", "浙江"}, {"510100", "成都", "四川"}, {"420100", "武汉", "湖北"}, {"610100", "西安", "陕西"},
	}
	for _, c := range cities {
		_, err := db.Exec(`INSERT INTO ev_city (code,name,province) VALUES (?,?,?)`, c.code, c.name, c.prov)
		if err != nil {
			return err
		}
	}

	weathers := []string{"小雨", "多云", "阴", "晴", "小雪", "晴", "多云"}
	for d := 0; d < 7; d++ {
		dt := now.AddDate(0, 0, -d)
		_, err := db.Exec(`INSERT INTO ev_weather (city,weather_date,weather,temperature,wind,humidity) VALUES (?,?,?,?,?,?)`,
			"福州", dt.Format("2006-01-02"), weathers[d], fmt.Sprintf("%d~%d℃", 12+d, 22+d), "东南风3级", "70%")
		if err != nil {
			return err
		}
	}

	operCar := carIDs[0]
	_, err = db.Exec(`INSERT INTO ev_fault_report (report_no,user_id,car_id,source,fault_type,description,images,location_text,status,handler,handle_remark,create_time,update_time) VALUES (?,?,?,?,?,?,?,'东门附近',2,'管理员','已更换刹车片',?,?)`,
		fmt.Sprintf("FR_SEED_%d", 1), uid1, operCar, "scan", 1, "刹车异响", "[]", now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO ev_fault_report (report_no,user_id,car_id,source,fault_type,description,images,status,create_time,update_time) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		fmt.Sprintf("FR_SEED_%d", 2), phoneToUID["13800000003"], carIDs[1], "card", 3, "前轮胎压偏低", "[]", 0, now.Add(-12*time.Hour), now.Add(-12*time.Hour))
	if err != nil {
		return err
	}
	uid3 := phoneToUID["13800000002"]
	_, err = db.Exec(`INSERT INTO ev_fault_report (report_no,user_id,car_id,source,fault_type,description,images,status,handler,handle_remark,create_time,update_time) VALUES (?,?,?,?,?,?,?,1,'','处理中',?,?)`,
		fmt.Sprintf("FR_SEED_%d", 3), uid3, carIDs[2], "scan", 4, "电池续航下降明显", "[]", now.Add(-6*time.Hour), now.Add(-3*time.Hour))
	if err != nil {
		return err
	}

	return nil
}
