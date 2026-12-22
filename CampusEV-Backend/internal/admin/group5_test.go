package admin

import (
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestDeleteUserKeepsLedger(t *testing.T) {
	adm, database, cookie := openAdmin(t)

	insertAdminUser(t, database, 101, "13900000101")
	_, _ = database.C("ev_wallet_txn").InsertOne(database.Ctx(), bson.M{"_id": int64(1), "id": int64(1), "user_id": int64(101), "txn_no": "T1", "amount": 1.0})
	_, _ = database.C("ev_user_pass").InsertOne(database.Ctx(), bson.M{"_id": int64(1), "id": int64(1), "user_id": int64(101), "remaining_count": 1, "kind": 1, "status": 1})
	_, _ = database.C("ev_sms_code").InsertOne(database.Ctx(), bson.M{"_id": int64(1), "id": int64(1), "phone": "13900000101", "code": "111111", "used": 0, "expire_time": time.Now().Add(time.Hour)})
	rec := adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"101"}}, adm.UserDelete)
	if flashOK(rec) {
		t.Fatal("有流水和卡券的用户不能删除")
	}
	if n, _ := database.Count("sys_user", bson.M{"user_id": int64(101)}); n != 1 {
		t.Fatal("拒绝后用户应仍在")
	}
	if n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(101)}); n != 1 {
		t.Fatal("拒绝后流水条数应不变")
	}
	if n, _ := database.Count("ev_sms_code", bson.M{"phone": "13900000101"}); n != 1 {
		t.Fatal("拒绝后短信应仍在")
	}

	insertAdminUser(t, database, 102, "13900000102")
	_, _ = database.C("ev_wallet_txn").InsertOne(database.Ctx(), bson.M{"_id": int64(2), "id": int64(2), "user_id": int64(102), "txn_no": "T2", "amount": 1.0})
	rec = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"102"}}, adm.UserDelete)
	if flashOK(rec) {
		t.Fatal("仅有流水的用户不能删除")
	}
	if n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(102)}); n != 1 {
		t.Fatal("仅流水用户拒绝后流水应仍在")
	}

	insertAdminUser(t, database, 103, "13900000103")
	_, _ = database.C("ev_credit_log").InsertOne(database.Ctx(), bson.M{"_id": int64(3), "id": int64(3), "user_id": int64(103), "change_amount": 1})
	rec = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"103"}}, adm.UserDelete)
	if flashOK(rec) {
		t.Fatal("仅有信用日志的用户不能删除")
	}
	if n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(103)}); n != 1 {
		t.Fatal("拒绝后信用日志应仍在")
	}

	insertAdminUser(t, database, 104, "13900000104")
	_, _ = database.C("ev_learning_record").InsertOne(database.Ctx(), bson.M{"_id": int64(4), "id": int64(4), "user_id": int64(104), "video_id": int64(1)})
	rec = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"104"}}, adm.UserDelete)
	if flashOK(rec) {
		t.Fatal("有其他引用的用户不能删除")
	}

	insertAdminUser(t, database, 105, "13900000105")
	_, _ = database.C("ev_sms_code").InsertOne(database.Ctx(), bson.M{"_id": int64(5), "id": int64(5), "phone": "13900000105", "code": "222222", "used": 0, "expire_time": time.Now().Add(time.Hour)})
	rec = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"105"}}, adm.UserDelete)
	if !flashOK(rec) {
		t.Fatalf("无引用用户应删除成功: %s", flashMsg(rec))
	}
	if n, _ := database.Count("sys_user", bson.M{"user_id": int64(105)}); n != 0 {
		t.Fatal("无引用用户应已删除")
	}
	if n, _ := database.Count("ev_sms_code", bson.M{"phone": "13900000105"}); n != 0 {
		t.Fatal("删除成功后才清短信")
	}

	insertAdminUser(t, database, 106, "13900000106")
	SetAdminFailpoint("after_user_delete")
	rec = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"106"}}, adm.UserDelete)
	SetAdminFailpoint("")
	if flashOK(rec) {
		t.Fatal("删除写后注入失败应拒绝")
	}
	if n, _ := database.Count("sys_user", bson.M{"user_id": int64(106)}); n != 1 {
		t.Fatal("删除失败后用户应回滚仍在")
	}

	insertAdminUser(t, database, 107, "13900000107")
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_ = adminPost(adm, cookie, "/admin/users/delete", url.Values{"id": {"107"}}, adm.UserDelete)
	}()
	go func() {
		defer wg.Done()
		<-start
		_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(107)}, bson.M{"$inc": bson.M{"wallet.balance": 1}})
		_ = database.InsertForUserCtx(database.Ctx(), "ev_wallet_txn", int64(107), bson.M{"_id": int64(7), "id": int64(7), "user_id": int64(107), "txn_no": "T7", "amount": 1.0})
	}()
	close(start)
	wg.Wait()
	userLeft, _ := database.Count("sys_user", bson.M{"user_id": int64(107)})
	txnLeft, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(107)})
	if txnLeft > 0 && userLeft == 0 {
		t.Fatal("并发后不能留下无主账本")
	}
	if userLeft == 0 && txnLeft != 0 {
		t.Fatal("删除成功时不应留下流水")
	}
}

func TestPrivateVehicleEditKeepsPassUser(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	enablePrivateVehicleIndex(t, database)
	insertAdminUser(t, database, 201, "13900000201")
	insertAdminUser(t, database, 202, "13900000202")
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(1), "id": int64(1), "pass_no": "P1", "user_id": int64(201), "status": 1,
		"private_vehicle": bson.M{"id": int64(9), "user_id": int64(201), "plate_no": "OLD", "brand": "品牌", "model": "M", "rfid_pass_id": int64(1), "status": 1},
	})
	form := url.Values{
		"id": {"9"}, "old_rfid_pass_id": {"1"}, "user_id": {"201"}, "plate_city": {"福州"}, "plate_no": {"NEW"},
		"brand": {"品牌"}, "model": {"M2"}, "color": {"红"}, "vin": {"V"}, "rfid_pass_id": {"1"},
	}
	rec := adminPost(adm, cookie, "/admin/private-vehicles/save", form, adm.PrivateVehicleSave)
	if !flashOK(rec) {
		t.Fatalf("普通编辑应成功: %s", flashMsg(rec))
	}
	pass, _ := database.FindOne("ev_rfid_pass", bson.M{"id": int64(1)})
	if store.Int64(pass, "user_id") != 201 {
		t.Fatalf("普通编辑不得改变通行证所属用户, got %d", store.Int64(pass, "user_id"))
	}
	if store.SubStr(pass, "private_vehicle", "plate_no") != "NEW" {
		t.Fatal("普通编辑应更新车牌")
	}

	form.Set("user_id", "202")
	rec = adminPost(adm, cookie, "/admin/private-vehicles/save", form, adm.PrivateVehicleSave)
	if flashOK(rec) {
		t.Fatal("表单用户与通行证用户不符时应拒绝")
	}
	pass, _ = database.FindOne("ev_rfid_pass", bson.M{"id": int64(1)})
	if store.Int64(pass, "user_id") != 201 || store.SubInt(pass, "private_vehicle", "user_id") != 201 {
		t.Fatal("拒绝后归属应保持原样")
	}
}

func TestPrivateVehicleRebindRollback(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	enablePrivateVehicleIndex(t, database)
	insertAdminUser(t, database, 211, "13900000211")
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(11), "id": int64(11), "pass_no": "P11", "user_id": int64(211), "status": 1,
		"private_vehicle": bson.M{"id": int64(19), "user_id": int64(211), "plate_no": "CAR", "brand": "品牌", "model": "M", "rfid_pass_id": int64(11), "status": 1, "create_time": time.Now()},
	})
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(12), "id": int64(12), "pass_no": "P12", "user_id": int64(211), "status": 1,
	})
	_, _ = database.C("ev_rfid_pass").InsertOne(database.Ctx(), bson.M{
		"_id": int64(13), "id": int64(13), "pass_no": "P13", "user_id": int64(211), "status": 1,
	})

	form := url.Values{
		"id": {"19"}, "old_rfid_pass_id": {"11"}, "user_id": {"211"}, "plate_city": {"福州"}, "plate_no": {"CAR"},
		"brand": {"品牌"}, "model": {"M"}, "rfid_pass_id": {"12"},
	}
	SetAdminFailpoint("after_rebind_old")
	rec := adminPost(adm, cookie, "/admin/private-vehicles/save", form, adm.PrivateVehicleSave)
	SetAdminFailpoint("")
	if flashOK(rec) {
		t.Fatal("换绑第一写后失败应回滚")
	}
	assertSingleBind(t, database, 19, 11)

	SetAdminFailpoint("after_rebind_new")
	rec = adminPost(adm, cookie, "/admin/private-vehicles/save", form, adm.PrivateVehicleSave)
	SetAdminFailpoint("")
	if flashOK(rec) {
		t.Fatal("换绑第二写后失败应回滚")
	}
	assertSingleBind(t, database, 19, 11)

	rec = adminPost(adm, cookie, "/admin/private-vehicles/save", form, adm.PrivateVehicleSave)
	if !flashOK(rec) {
		t.Fatalf("换绑应成功: %s", flashMsg(rec))
	}
	assertSingleBind(t, database, 19, 12)
	old, _ := database.FindOne("ev_rfid_pass", bson.M{"id": int64(11)})
	neu, _ := database.FindOne("ev_rfid_pass", bson.M{"id": int64(12)})
	if store.Int64(old, "user_id") != 211 || store.Int64(neu, "user_id") != 211 {
		t.Fatal("换绑不得改变两张证的所属用户")
	}

	_, _ = database.C("ev_rfid_pass").UpdateOne(database.Ctx(), bson.M{"id": int64(12)}, bson.M{"$unset": bson.M{"private_vehicle": ""}})
	_, _ = database.C("ev_rfid_pass").UpdateOne(database.Ctx(), bson.M{"id": int64(11)}, bson.M{"$set": bson.M{
		"private_vehicle": bson.M{"id": int64(19), "user_id": int64(211), "plate_no": "CAR", "brand": "品牌", "model": "M", "rfid_pass_id": int64(11), "status": 1},
	}})
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		f := url.Values{"id": {"19"}, "old_rfid_pass_id": {"11"}, "user_id": {"211"}, "plate_city": {"福州"}, "plate_no": {"CAR"}, "brand": {"品牌"}, "model": {"M"}, "rfid_pass_id": {"12"}}
		_ = adminPost(adm, cookie, "/admin/private-vehicles/save", f, adm.PrivateVehicleSave)
	}()
	go func() {
		defer wg.Done()
		<-start
		f := url.Values{"id": {"19"}, "old_rfid_pass_id": {"12"}, "user_id": {"211"}, "plate_city": {"福州"}, "plate_no": {"CAR"}, "brand": {"品牌"}, "model": {"M"}, "rfid_pass_id": {"13"}}
		_ = adminPost(adm, cookie, "/admin/private-vehicles/save", f, adm.PrivateVehicleSave)
	}()
	close(start)
	wg.Wait()
	n := countVehicleBinds(t, database, 19)
	if n != 1 {
		t.Fatalf("并发换往不同证后应恰有一份绑定, got %d", n)
	}
}

func enablePrivateVehicleIndex(t *testing.T, database *store.DB) {
	t.Helper()
	_, err := database.C("ev_rfid_pass").Indexes().CreateOne(database.Ctx(), mongo.IndexModel{
		Keys: bson.D{{Key: "private_vehicle.id", Value: 1}},
		Options: options.Index().SetName("uk_private_vehicle_id").SetUnique(true).
			SetPartialFilterExpression(bson.M{"private_vehicle.id": bson.M{"$gt": 0}}),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func countVehicleBinds(t *testing.T, database *store.DB, vehicleID int64) int {
	t.Helper()
	n, err := database.Count("ev_rfid_pass", bson.M{"private_vehicle.id": vehicleID})
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func assertSingleBind(t *testing.T, database *store.DB, vehicleID, passID int64) {
	t.Helper()
	if n := countVehicleBinds(t, database, vehicleID); n != 1 {
		t.Fatalf("应恰有一份绑定, got %d", n)
	}
	pass, err := database.FindOne("ev_rfid_pass", bson.M{"private_vehicle.id": vehicleID})
	if err != nil || store.Int64(pass, "id") != passID {
		t.Fatalf("绑定应留在通行证 %d, got %v err=%v", passID, pass["id"], err)
	}
}

func seedChargeOrder(t *testing.T, database *store.DB) {
	t.Helper()
	ctx := database.Ctx()
	insertAdminUser(t, database, 301, "13900000301")
	insertAdminUser(t, database, 302, "13900000302")
	_, _ = database.C("ev_vehicle").InsertOne(ctx, bson.M{"_id": int64(1), "car_id": int64(1), "license_tag": "OLD-CAR", "plate_nature": int64(1), "campus_id": int64(1), "car_name": "旧车"})
	_, _ = database.C("ev_vehicle").InsertOne(ctx, bson.M{"_id": int64(2), "car_id": int64(2), "license_tag": "NEW-CAR", "plate_nature": int64(1), "campus_id": int64(1), "car_name": "新车"})
	_, _ = database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "station_id": int64(1), "station_name": "旧站", "campus_id": int64(1), "electricity_price": 1.2,
		"piles": []bson.M{{"pile_id": int64(1), "pile_no": "P-OLD", "pile_name": "旧桩", "pile_state": 1, "rate": 1, "voltage": 1}},
	})
	_, _ = database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(2), "station_id": int64(2), "station_name": "新站", "campus_id": int64(1), "electricity_price": 2.2,
		"piles": []bson.M{{"pile_id": int64(2), "pile_no": "P-NEW", "pile_name": "新桩", "pile_state": 1, "rate": 1, "voltage": 1}},
	})
	_, err := database.C("ev_charging_order").InsertOne(ctx, bson.M{
		"_id": int64(50), "order_id": int64(50), "order_no": "CO50", "user_id": int64(301), "car_id": int64(1),
		"station_id": int64(1), "pile_id": int64(1), "order_type": 3,
		"electricity_cost": int64(180), "service_fee": int64(30), "total_amount": int64(210), "payment_amount": int64(210),
		"user":    bson.M{"user_id": int64(301), "nick_name": "历史用户", "phonenumber": "13900000301"},
		"car":     bson.M{"car_id": int64(1), "car_name": "历史车", "license_tag": "HIST-CAR"},
		"station": bson.M{"station_id": int64(1), "station_name": "历史站", "electricity_price": 1.11},
		"pile":    bson.M{"pile_id": int64(1), "pile_name": "历史桩", "pile_no": "HIST-P"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAdminChargeOrderSaveRequiresOldStatus(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	seedChargeOrder(t, database)
	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(301)}, bson.M{"$set": bson.M{"nick_name": "已改名"}})
	_, _ = database.C("ev_station").UpdateOne(database.Ctx(), bson.M{"station_id": int64(1)}, bson.M{"$set": bson.M{"station_name": "已改站名", "electricity_price": 9.9}})

	form := url.Values{
		"id": {"50"}, "old_order_type": {"3"}, "old_user_id": {"301"}, "old_car_id": {"1"},
		"old_station_id": {"1"}, "old_pile_id": {"1"}, "order_no": {"CO50"},
		"user_id": {"301"}, "car_id": {"1"}, "station_id": {"1"}, "pile_id": {"1"},
		"order_type": {"4"}, "total_amount": {"8.8"}, "payment_amount": {"8.8"},
		"electricity_cost": {"7"}, "service_fee": {"1.8"},
	}
	_, _ = database.C("ev_charging_order").UpdateOne(database.Ctx(), bson.M{"order_id": int64(50)}, bson.M{"$set": bson.M{"order_type": 2}})
	rec := adminPost(adm, cookie, "/admin/charging-orders/save", form, adm.ChargingOrderSave)
	if flashOK(rec) {
		t.Fatal("打开表单后状态已变，过时保存应失败")
	}
	doc, _ := database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.Int64(doc, "order_type") != 2 {
		t.Fatalf("失败后应保持并发写下的状态, got %v", doc["order_type"])
	}

	_, _ = database.C("ev_charging_order").UpdateOne(database.Ctx(), bson.M{"order_id": int64(50)}, bson.M{"$set": bson.M{"order_type": 3}})
	form.Set("order_type", "4")
	form.Set("total_amount", "8.8")
	rec = adminPost(adm, cookie, "/admin/charging-orders/save", form, adm.ChargingOrderSave)
	if !flashOK(rec) {
		t.Fatalf("匹配旧状态时应能改金额和状态: %s", flashMsg(rec))
	}
	doc, _ = database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.Int64(doc, "order_type") != 4 || store.Int64(doc, "total_amount") != 880 {
		t.Fatalf("状态和金额应已更新: %+v", doc)
	}
	if store.SubStr(doc, "user", "nick_name") != "历史用户" || store.SubStr(doc, "station", "station_name") != "历史站" {
		t.Fatalf("只改金额状态时快照应保持原样: user=%v station=%v", doc["user"], doc["station"])
	}
}

func TestAdminChargeOrderSaveRewritesSnapshotOnlyWhenIDChanges(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	seedChargeOrder(t, database)
	form := url.Values{
		"id": {"50"}, "old_order_type": {"3"}, "old_user_id": {"301"}, "old_car_id": {"1"},
		"old_station_id": {"1"}, "old_pile_id": {"1"}, "order_no": {"CO50"},
		"user_id": {"301"}, "car_id": {"1"}, "station_id": {"2"}, "pile_id": {"2"},
		"order_type": {"3"}, "total_amount": {"2.1"}, "payment_amount": {"2.1"},
		"electricity_cost": {"1.8"}, "service_fee": {"0.3"},
	}
	rec := adminPost(adm, cookie, "/admin/charging-orders/save", form, adm.ChargingOrderSave)
	if !flashOK(rec) {
		t.Fatalf("更换站点应成功: %s", flashMsg(rec))
	}
	doc, _ := database.FindOne("ev_charging_order", bson.M{"order_id": int64(50)})
	if store.SubStr(doc, "station", "station_name") != "新站" {
		t.Fatalf("站点编号变化后应重写站点快照: %v", doc["station"])
	}
	if store.SubStr(doc, "pile", "pile_no") != "P-NEW" {
		t.Fatalf("桩编号变化后应重写桩快照: %v", doc["pile"])
	}
	if store.SubStr(doc, "user", "nick_name") != "历史用户" || store.SubStr(doc, "car", "license_tag") != "HIST-CAR" {
		t.Fatalf("未改编号的快照应保持原样: user=%v car=%v", doc["user"], doc["car"])
	}
}

func TestAdminRideOrderSaveRequiresOldStatus(t *testing.T) {
	adm, database, cookie := openAdmin(t)
	ctx := database.Ctx()
	insertAdminUser(t, database, 401, "13900000401")
	_, _ = database.C("ev_vehicle").InsertOne(ctx, bson.M{"_id": int64(8), "car_id": int64(8), "license_tag": "RIDE", "plate_nature": int64(1), "campus_id": int64(1)})
	_, _ = database.C("ev_station").InsertOne(ctx, bson.M{"_id": int64(8), "station_id": int64(8), "station_name": "起点旧", "campus_id": int64(1)})
	_, _ = database.C("ev_station").InsertOne(ctx, bson.M{"_id": int64(9), "station_id": int64(9), "station_name": "终点新", "campus_id": int64(1)})
	_, err := database.C("ev_ride_order").InsertOne(ctx, bson.M{
		"_id": int64(80), "ride_id": int64(80), "ride_no": "RD80", "user_id": int64(401), "car_id": int64(8),
		"campus_id": int64(1), "status": 3, "amount": int64(150), "start_station_id": int64(8), "end_station_id": int64(8),
		"user":          bson.M{"user_id": int64(401), "nick_name": "历史骑行用户", "phonenumber": "13900000401"},
		"car":           bson.M{"car_id": int64(8), "license_tag": "HIST-RIDE"},
		"campus":        bson.M{"id": int64(1), "name": "历史校区"},
		"start_station": bson.M{"station_id": int64(8), "station_name": "历史起点"},
		"end_station":   bson.M{"station_id": int64(8), "station_name": "历史终点"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_campus").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"name": "已改校区"}})

	form := url.Values{
		"id": {"80"}, "old_status": {"3"}, "old_user_id": {"401"}, "old_car_id": {"8"},
		"old_campus_id": {"1"}, "old_start_station_id": {"8"}, "old_end_station_id": {"8"}, "old_user_pass_id": {""},
		"ride_no": {"RD80"},
		"user_id": {"401"}, "car_id": {"8"}, "campus_id": {"1"},
		"start_station_id": {"8"}, "end_station_id": {"8"},
		"status": {"4"}, "amount": {"6.6"}, "fee_mode": {"BALANCE"},
	}
	_, _ = database.C("ev_ride_order").UpdateOne(ctx, bson.M{"ride_id": int64(80)}, bson.M{"$set": bson.M{"status": 2}})
	rec := adminPost(adm, cookie, "/admin/ride-orders/save", form, adm.RideOrderSave)
	if flashOK(rec) {
		t.Fatal("骑行单过时保存应失败")
	}
	doc, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(80)})
	if store.Int64(doc, "status") != 2 {
		t.Fatal("失败后应保持并发状态")
	}

	_, _ = database.C("ev_ride_order").UpdateOne(ctx, bson.M{"ride_id": int64(80)}, bson.M{"$set": bson.M{"status": 3}})
	rec = adminPost(adm, cookie, "/admin/ride-orders/save", form, adm.RideOrderSave)
	if !flashOK(rec) {
		t.Fatalf("匹配旧状态应能改金额和状态: %s", flashMsg(rec))
	}
	doc, _ = database.FindOne("ev_ride_order", bson.M{"ride_id": int64(80)})
	if store.Int64(doc, "status") != 4 || store.Int64(doc, "amount") != 660 {
		t.Fatal("骑行单状态和金额应更新")
	}
	if store.SubStr(doc, "campus", "name") != "历史校区" || store.SubStr(doc, "user", "nick_name") != "历史骑行用户" {
		t.Fatalf("编号未变时快照应保持: campus=%v user=%v", doc["campus"], doc["user"])
	}

	form.Set("old_status", "4")
	form.Set("end_station_id", "9")
	form.Set("status", "4")
	rec = adminPost(adm, cookie, "/admin/ride-orders/save", form, adm.RideOrderSave)
	if !flashOK(rec) {
		t.Fatalf("更换终点站应成功: %s", flashMsg(rec))
	}
	doc, _ = database.FindOne("ev_ride_order", bson.M{"ride_id": int64(80)})
	if store.SubStr(doc, "end_station", "station_name") != "终点新" {
		t.Fatalf("终点编号变化后应重写终点快照: %v", doc["end_station"])
	}
	if store.SubStr(doc, "start_station", "station_name") != "历史起点" {
		t.Fatalf("起点编号未变时快照应保持: %v", doc["start_station"])
	}
}

var _ = http.MethodPost
