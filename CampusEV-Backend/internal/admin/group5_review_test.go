package admin

import (
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

var hiddenInput = regexp.MustCompile(`name="([^"]+)" value="([^"]*)"`)

func hiddenFields(html string) url.Values {
	out := url.Values{}
	for _, m := range hiddenInput.FindAllStringSubmatch(html, -1) {
		out.Set(m[1], m[2])
	}
	return out
}

func TestDeleteUserConcurrentRefInsert(t *testing.T) {
	for round := 0; round < 8; round++ {
		adm, database, cookie := openAdmin(t)
		uid := int64(510 + round)
		insertAdminUser(t, database, uid, "13900000510")
		_, _ = database.C("ev_vehicle").InsertOne(database.Ctx(), bson.M{"_id": int64(1), "car_id": int64(1), "license_tag": "DEL", "plate_nature": int64(1), "campus_id": int64(1)})
		_, _ = database.C("ev_station").InsertOne(database.Ctx(), bson.M{"_id": int64(1), "station_id": int64(1), "station_name": "删测站", "campus_id": int64(1)})

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(4)
		go func() {
			defer wg.Done()
			<-start
			_ = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {strconv.FormatInt(uid, 10)}}, adm.UserDelete)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = database.InsertAutoForUser("ev_wallet_txn", "id", uid, bson.M{"user_id": uid, "txn_no": "C", "amount": 1.0})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = database.InsertAutoForUser("ev_ride_order", "ride_id", uid, bson.M{"user_id": uid, "car_id": int64(1), "campus_id": int64(1), "status": 3})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = database.InsertAutoForUser("ev_charging_order", "order_id", uid, bson.M{"user_id": uid, "car_id": int64(1), "station_id": int64(1), "order_type": 3})
		}()
		close(start)
		wg.Wait()

		user, err := database.FindOne("sys_user", bson.M{"user_id": uid})
		userGone := err != nil || user == nil
		walletN, _ := database.Count("ev_wallet_txn", bson.M{"user_id": uid})
		rideN, _ := database.Count("ev_ride_order", bson.M{"user_id": uid})
		chargeN, _ := database.Count("ev_charging_order", bson.M{"user_id": uid})
		refs := walletN + rideN + chargeN
		if userGone && refs > 0 {
			t.Fatalf("round %d 删除后留下无主引用 wallet=%d ride=%d charge=%d", round, walletN, rideN, chargeN)
		}
		if !userGone && refs == 0 {
			// 插入全部失败时用户可以仍在；只要没有无主引用即可。
		}
		if refs > 0 && userGone {
			t.Fatalf("round %d 引用与用户必须同在或同不在", round)
		}
	}
}

func TestDeleteUserConcurrentRecharge(t *testing.T) {
	for round := 0; round < 8; round++ {
		adm, database, cookie := openAdmin(t)
		uid := int64(530 + round)
		insertAdminUser(t, database, uid, "13900000530")

		var wg sync.WaitGroup
		start := make(chan struct{})
		var rechargeErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_ = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {strconv.FormatInt(uid, 10)}}, adm.UserDelete)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _, rechargeErr = biz.WalletRecharge(database, uid, 5, "TEST")
		}()
		close(start)
		wg.Wait()

		user, err := database.FindOne("sys_user", bson.M{"user_id": uid})
		userGone := err != nil || user == nil
		n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": uid})
		if userGone && n > 0 {
			t.Fatalf("round %d 用户已删但仍有充值流水 %d", round, n)
		}
		if !userGone && rechargeErr == nil && n == 0 {
			t.Fatalf("round %d 充值成功但没有流水", round)
		}
		if userGone && rechargeErr == nil {
			t.Fatalf("round %d 用户已删但充值报成功", round)
		}
	}
}

func TestAdminChargeOrderSaveRequiresOpenedAssociations(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	seedChargeOrder(t, database)
	rec := adminGet(adm, cookie, "/admin/charging-orders/edit?id=50", adm.ChargingOrderForm)
	if rec.Code != 200 {
		t.Fatalf("打开充电订单表单失败: %d", rec.Code)
	}
	opened := hiddenFields(rec.Body.String())
	if opened.Get("old_user_id") != "301" || opened.Get("old_order_type") != "3" {
		t.Fatalf("打开时应带上关联编号: %v", opened)
	}

	_, _ = database.C("ev_charging_order").UpdateOne(database.Ctx(), bson.M{"order_id": int64(50)}, bson.M{"$set": bson.M{
		"user_id": int64(302), "total_amount": 9.9,
		"user": bson.M{"user_id": int64(302), "nick_name": "并发用户", "phonenumber": "13900000302"},
	}})
	form := url.Values{
		"id": {"50"}, "old_order_type": {opened.Get("old_order_type")},
		"old_user_id": {opened.Get("old_user_id")}, "old_car_id": {opened.Get("old_car_id")},
		"old_station_id": {opened.Get("old_station_id")}, "old_pile_id": {opened.Get("old_pile_id")},
		"order_no": {"CO50"}, "user_id": {"301"}, "car_id": {"1"}, "station_id": {"1"}, "pile_id": {"1"},
		"order_type": {"3"}, "total_amount": {"8.8"}, "payment_amount": {"8.8"},
	}
	save := adminPost(adm, cookie, "/admin/charging-orders/save", form, adm.ChargingOrderSave)
	if flashOK(save) {
		t.Fatal("打开后用户已被改过，过时保存应失败")
	}
	doc, _ := database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.Int64(doc, "user_id") != store.SubInt(doc, "user", "user_id") {
		t.Fatalf("user_id 与快照必须一致: user_id=%d snap=%d", store.Int64(doc, "user_id"), store.SubInt(doc, "user", "user_id"))
	}

	_, _ = database.C("ev_charging_order").UpdateOne(database.Ctx(), bson.M{"order_id": int64(50)}, bson.M{"$set": bson.M{
		"user_id": int64(301), "total_amount": 2.1,
		"user": bson.M{"user_id": int64(301), "nick_name": "历史用户", "phonenumber": "13900000301"},
	}})
	rec = adminGet(adm, cookie, "/admin/charging-orders/edit?id=50", adm.ChargingOrderForm)
	opened = hiddenFields(rec.Body.String())
	base := url.Values{
		"id": {"50"}, "old_order_type": {opened.Get("old_order_type")},
		"old_user_id": {opened.Get("old_user_id")}, "old_car_id": {opened.Get("old_car_id")},
		"old_station_id": {opened.Get("old_station_id")}, "old_pile_id": {opened.Get("old_pile_id")},
		"order_no": {"CO50"}, "car_id": {"1"}, "station_id": {"1"}, "pile_id": {"1"},
		"order_type": {"3"}, "payment_amount": {"2.1"},
	}
	keep := cloneValues(base)
	keep.Set("user_id", "301")
	keep.Set("total_amount", "3.3")
	change := cloneValues(base)
	change.Set("user_id", "302")
	change.Set("total_amount", "4.4")

	var wg sync.WaitGroup
	start := make(chan struct{})
	ok := make([]bool, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		ok[0] = flashOK(adminPost(adm, cookie, "/admin/charging-orders/save", keep, adm.ChargingOrderSave))
	}()
	go func() {
		defer wg.Done()
		<-start
		ok[1] = flashOK(adminPost(adm, cookie, "/admin/charging-orders/save", change, adm.ChargingOrderSave))
	}()
	close(start)
	wg.Wait()
	doc, _ = database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.Int64(doc, "user_id") != store.SubInt(doc, "user", "user_id") {
		t.Fatalf("并发保存后 user_id 与快照分叉: user_id=%d snap=%v ok=%v", store.Int64(doc, "user_id"), doc["user"], ok)
	}

	_, _ = database.C("ev_charging_order").UpdateOne(database.Ctx(), bson.M{"order_id": int64(50)}, bson.M{"$set": bson.M{
		"user_id": int64(301),
		"user":    bson.M{"user_id": int64(301), "nick_name": "历史用户", "phonenumber": "13900000301"},
	}})
	rec = adminGet(adm, cookie, "/admin/charging-orders/edit?id=50", adm.ChargingOrderForm)
	opened = hiddenFields(rec.Body.String())
	to302 := url.Values{
		"id": {"50"}, "old_order_type": {opened.Get("old_order_type")},
		"old_user_id": {opened.Get("old_user_id")}, "old_car_id": {opened.Get("old_car_id")},
		"old_station_id": {opened.Get("old_station_id")}, "old_pile_id": {opened.Get("old_pile_id")},
		"order_no": {"CO50"}, "user_id": {"302"}, "car_id": {"1"}, "station_id": {"1"}, "pile_id": {"1"},
		"order_type": {"3"}, "total_amount": {"5.5"}, "payment_amount": {"5.5"},
	}
	start = make(chan struct{})
	ok = make([]bool, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		ok[0] = flashOK(adminPost(adm, cookie, "/admin/charging-orders/save", to302, adm.ChargingOrderSave))
	}()
	go func() {
		defer wg.Done()
		<-start
		ok[1] = flashOK(adminPost(adm, cookie, "/admin/charging-orders/save", to302, adm.ChargingOrderSave))
	}()
	close(start)
	wg.Wait()
	if ok[0] && ok[1] {
		t.Fatal("两个保存都改用户时，至多一次成功")
	}
	doc, _ = database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.Int64(doc, "user_id") != store.SubInt(doc, "user", "user_id") {
		t.Fatalf("并发改用户后 user_id 与快照分叉: user_id=%d snap=%v", store.Int64(doc, "user_id"), doc["user"])
	}
}

func TestAdminRideOrderSaveRequiresOpenedAssociations(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	ctx := database.Ctx()
	insertAdminUser(t, database, 401, "13900000401")
	insertAdminUser(t, database, 402, "13900000402")
	_, _ = database.C("ev_vehicle").InsertOne(ctx, bson.M{"_id": int64(8), "car_id": int64(8), "license_tag": "RIDE", "plate_nature": int64(1), "campus_id": int64(1)})
	_, _ = database.C("ev_station").InsertOne(ctx, bson.M{"_id": int64(8), "station_id": int64(8), "station_name": "起点旧", "campus_id": int64(1)})
	_, err := database.C("ev_ride_order").InsertOne(ctx, bson.M{
		"_id": int64(80), "ride_id": int64(80), "ride_no": "RD80", "user_id": int64(401), "car_id": int64(8),
		"campus_id": int64(1), "status": 3, "amount": 1.5, "start_station_id": int64(8), "end_station_id": int64(8),
		"user": bson.M{"user_id": int64(401), "nick_name": "历史骑行用户"},
		"car":  bson.M{"car_id": int64(8), "license_tag": "HIST-RIDE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := adminGet(adm, cookie, "/admin/ride-orders/edit?id=80", adm.RideOrderForm)
	opened := hiddenFields(rec.Body.String())
	_, _ = database.C("ev_ride_order").UpdateOne(ctx, bson.M{"ride_id": int64(80)}, bson.M{"$set": bson.M{
		"user_id": int64(402), "amount": 9.9,
		"user": bson.M{"user_id": int64(402), "nick_name": "并发骑行用户"},
	}})
	form := url.Values{
		"id": {"80"}, "old_status": {opened.Get("old_status")}, "old_user_id": {opened.Get("old_user_id")},
		"old_car_id": {opened.Get("old_car_id")}, "old_campus_id": {opened.Get("old_campus_id")},
		"old_start_station_id": {opened.Get("old_start_station_id")}, "old_end_station_id": {opened.Get("old_end_station_id")},
		"old_user_pass_id": {opened.Get("old_user_pass_id")},
		"ride_no":          {"RD80"}, "user_id": {"401"}, "car_id": {"8"}, "campus_id": {"1"},
		"start_station_id": {"8"}, "end_station_id": {"8"}, "status": {"3"}, "amount": {"6.6"},
	}
	if flashOK(adminPost(adm, cookie, "/admin/ride-orders/save", form, adm.RideOrderSave)) {
		t.Fatal("打开后用户已被改过，骑行过时保存应失败")
	}
	doc, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(80)})
	if store.Int64(doc, "user_id") != store.SubInt(doc, "user", "user_id") {
		t.Fatalf("骑行 user_id 与快照必须一致: %v", doc)
	}
}

func TestMaintAdminSaveRequiresOldStatus(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	insertAdminUser(t, database, 601, "13900000601")
	_, _ = database.C("ev_vehicle").InsertOne(database.Ctx(), bson.M{"_id": int64(6), "car_id": int64(6), "license_tag": "MAINT", "plate_nature": int64(1), "campus_id": int64(1)})
	_, _ = database.C("ev_maintenance_station").InsertOne(database.Ctx(), bson.M{"_id": int64(6), "id": int64(6), "service_station_name": "维保站"})
	when := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	_, err := database.C("ev_maintenance_appointment").InsertOne(database.Ctx(), bson.M{
		"_id": int64(60), "id": int64(60), "appoint_no": "MA60", "user_id": int64(601), "car_id": int64(6),
		"station_id": int64(6), "status": 0, "maintenance_time": when, "total_price": 10.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := adminGet(adm, cookie, "/admin/maintenance/edit?id=60", adm.MaintAppointForm)
	opened := hiddenFields(rec.Body.String())
	if opened.Get("old_status") != "0" {
		t.Fatalf("打开时应记下状态: %v", opened)
	}
	st := adminPost(adm, cookie, "/admin/maintenance/status", url.Values{"id": {"60"}, "status": {"1"}}, adm.MaintStatus)
	if !flashOK(st) {
		t.Fatalf("推进到待支付应成功: %s", flashMsg(st))
	}
	form := url.Values{
		"id": {"60"}, "old_status": {opened.Get("old_status")}, "appoint_no": {"MA60"},
		"user_id": {"601"}, "car_id": {"6"}, "station_id": {"6"},
		"maintenance_time": {"2026-12-22T10:00"}, "status": {"1"}, "total_price": {"10"},
	}
	if flashOK(adminPost(adm, cookie, "/admin/maintenance/save", form, adm.MaintAppointSave)) {
		t.Fatal("推进后带打开时状态的保存应失败")
	}
	doc, _ := database.FindOne("ev_maintenance_appointment", bson.M{"id": int64(60)})
	if store.Int64(doc, "status") != 1 {
		t.Fatalf("过时保存不得把状态写回, got %v", doc["status"])
	}

	form.Set("old_status", "1")
	form.Set("maintenance_time", "")
	if flashOK(adminPost(adm, cookie, "/admin/maintenance/save", form, adm.MaintAppointSave)) {
		t.Fatal("空时间编辑应拒绝")
	}
	doc, _ = database.FindOne("ev_maintenance_appointment", bson.M{"id": int64(60)})
	got, ok := store.TimeVal(doc, "maintenance_time")
	if !ok || got.IsZero() {
		t.Fatal("空时间不得清空原预约时间")
	}
	form.Set("maintenance_time", "not-a-time")
	if flashOK(adminPost(adm, cookie, "/admin/maintenance/save", form, adm.MaintAppointSave)) {
		t.Fatal("非法时间编辑应拒绝")
	}
	doc, _ = database.FindOne("ev_maintenance_appointment", bson.M{"id": int64(60)})
	got, ok = store.TimeVal(doc, "maintenance_time")
	if !ok || got.IsZero() {
		t.Fatal("非法时间不得清空原预约时间")
	}
}

func TestDeleteUserConcurrentGenericInsertAndOwnerSet(t *testing.T) {
	for round := 0; round < 8; round++ {
		adm, database, cookie := openAdmin(t)
		uid := int64(710 + round)
		insertAdminUser(t, database, uid, "13900000710")
		_, _ = database.C("ev_vehicle").InsertOne(database.Ctx(), bson.M{
			"_id": int64(71), "car_id": int64(71), "car_name": "车主车", "license_tag": "OWN71",
			"plate_nature": int64(2), "campus_id": int64(1), "monthly_rent_price": 600.0, "status": 1,
		})

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(5)
		go func() {
			defer wg.Done()
			<-start
			_ = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {strconv.FormatInt(uid, 10)}}, adm.UserDelete)
		}()
		go func() {
			defer wg.Done()
			<-start
			_ = database.Insert("ev_wallet_txn", bson.M{
				"_id": int64(7100 + round), "id": int64(7100 + round), "txn_no": "G", "user_id": uid, "amount": 1.0,
			})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = database.InsertAuto("ev_credit_log", "id", bson.M{"user_id": uid, "change_amount": 1, "reason": "generic"})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = database.Set("ev_vehicle", bson.M{"car_id": int64(71)}, bson.M{"rent_user_id": uid, "rent_expire_time": time.Now().Add(24 * time.Hour)})
		}()
		go func() {
			defer wg.Done()
			<-start
			form := url.Values{
				"id": {"71"}, "car_name": {"车主车"}, "license_tag": {"OWN71"}, "plate_nature": {"2"},
				"campus_id": {"1"}, "monthly_rent_price": {"600"}, "status": {"1"}, "owner_user_id": {strconv.FormatInt(uid, 10)},
			}
			_ = adminPost(adm, cookie, "/admin/vehicles/save", form, adm.VehicleSave)
		}()
		close(start)
		wg.Wait()

		user, err := database.FindOne("sys_user", bson.M{"user_id": uid})
		userGone := err != nil || user == nil
		walletN, _ := database.Count("ev_wallet_txn", bson.M{"user_id": uid})
		logN, _ := database.Count("ev_credit_log", bson.M{"user_id": uid})
		rentN, _ := database.Count("ev_vehicle", bson.M{"rent_user_id": uid})
		ownerN, _ := database.Count("ev_vehicle", bson.M{"owner_user_id": uid})
		refs := walletN + logN + rentN + ownerN
		if userGone && refs > 0 {
			t.Fatalf("round %d 删除后留下孤儿 wallet=%d log=%d rent=%d owner=%d", round, walletN, logN, rentN, ownerN)
		}
	}
}

func cloneValues(in url.Values) url.Values {
	out := url.Values{}
	for k, vs := range in {
		out[k] = append([]string{}, vs...)
	}
	return out
}
