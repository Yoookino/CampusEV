package db

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func group2Opts(t *testing.T, db *store.DB, versions []Version) Options {
	t.Helper()
	return Options{
		MongoURI: testdb.DefaultMongoURI, DBName: db.MDB.Name(),
		BackupRoot: t.TempDir(), Versions: versions, BatchSize: 2,
	}
}

func insertDoc(t *testing.T, db *store.DB, coll string, doc bson.M) {
	t.Helper()
	if _, err := db.C(coll).InsertOne(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
}

func TestRegisteredVersionsDeclarePending(t *testing.T) {
	want := []string{"v6_schema", versionIndexes, versionWeatherExpire, versionPassUsage, versionIntLong, moneyVersionID, walletIdempotencyVersionID, RealnameUniqueVersionID}
	got := registeredVersions()
	if len(got) != len(want) {
		t.Fatalf("登记版本数=%d want %d", len(got), len(want))
	}
	for i, ver := range got {
		if ver.ID != want[i] {
			t.Fatalf("登记顺序[%d]=%s want %s", i, ver.ID, want[i])
		}
		if ver.Pending == nil {
			t.Fatalf("版本 %s 未声明 Pending", ver.ID)
		}
	}
	if len(indexesVersion().Pending) != 0 {
		t.Fatal("只建索引和改校验器的版本应使用空 Pending map")
	}
}

func TestBusinessIDIndexesExplain(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001"})
	insertDoc(t, database, "ev_vehicle", bson.M{"_id": int64(2), "car_id": int64(2), "license_tag": "TEST002", "plate_nature": int64(1)})
	insertDoc(t, database, "ev_station", bson.M{"_id": int64(3), "station_id": int64(3)})
	insertDoc(t, database, "ev_campus", bson.M{"_id": int64(4), "id": int64(4), "name": "示例校区"})
	insertDoc(t, database, "ev_school", bson.M{"_id": int64(5), "id": int64(5), "code": "S5"})
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(6), "ride_id": int64(6), "ride_no": "RD6", "user_id": int64(1), "car_id": int64(2), "status": 3, "pass_usage": bson.M{"user_pass_id": int64(9), "used_at": time.Now()}})
	insertDoc(t, database, "ev_charging_order", bson.M{"_id": int64(7), "order_id": int64(7), "order_no": "CO7", "user_id": int64(1), "order_type": 3, "car_id": int64(2), "pile_id": int64(8)})
	insertDoc(t, database, "ev_battery", bson.M{"_id": int64(8), "battery_id": int64(8), "battery_no": "B8"})
	insertDoc(t, database, "ev_user_pass", bson.M{"_id": int64(9), "id": int64(9), "user_id": int64(1), "remaining_count": 1, "kind": 1, "total_count": 1})
	insertDoc(t, database, "ev_rfid_pass", bson.M{"_id": int64(10), "id": int64(10), "pass_no": "P10", "status": 1, "user_id": int64(1), "private_vehicle": bson.M{"id": int64(11)}})
	insertDoc(t, database, "ev_rfid_access_log", bson.M{"_id": int64(12), "id": int64(12), "pass_id": int64(10), "access_time": time.Now()})
	insertDoc(t, database, "ev_fault_report", bson.M{"_id": int64(13), "id": int64(13), "report_no": "FR13", "fault_type": 1, "status": 0, "user_id": int64(1), "car_id": int64(2)})
	insertDoc(t, database, "ev_maintenance_appointment", bson.M{"_id": int64(14), "id": int64(14), "user_id": int64(1)})
	insertDoc(t, database, "ev_credit_log", bson.M{"_id": int64(15), "id": int64(15), "user_id": int64(1)})
	insertDoc(t, database, "ev_tire_pressure", bson.M{"_id": int64(16), "id": int64(16), "car_id": int64(2)})
	insertDoc(t, database, "ev_swap_cabinet", bson.M{"_id": int64(17), "id": int64(17), "cabinet_no": "C17", "campus_id": int64(4), "station_id": int64(3), "status": 1})
	insertDoc(t, database, "ev_home_pile", bson.M{"_id": int64(18), "id": int64(18), "user_id": int64(1)})
	insertDoc(t, database, "ev_learning_record", bson.M{"_id": int64(19), "id": int64(19), "user_id": int64(1), "video_id": int64(1), "create_time": time.Now()})
	insertDoc(t, database, "ev_battery_swap", bson.M{"_id": int64(20), "swap_id": int64(20), "user_id": int64(1)})
	insertDoc(t, database, "ev_order_lock", bson.M{"_id": int64(21), "id": int64(21), "vehicle_id": int64(2), "order_type": 1, "order_id": int64(6), "status": 0, "user_id": int64(1)})
	insertDoc(t, database, "ev_sms_code", bson.M{"_id": int64(22), "id": int64(22), "phone": "13900001001", "expire_time": time.Now().Add(time.Hour)})
	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(23), "id": int64(23), "city": "福州", "weather_date": "2026-12-01", "expire_at": time.Now().Add(24 * time.Hour)})

	if _, err := database.C("sys_user").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "phonenumber", Value: 1}}, Options: options.Index().SetName("uk_phone").SetUnique(true),
	}); err != nil {
		t.Fatal(err)
	}

	if err := Up(ctx, database, group2Opts(t, database, []Version{indexesVersion()})); err != nil {
		t.Fatal(err)
	}

	assertIXScan(t, database, "sys_user", bson.M{"user_id": int64(1)}, "uk_user_id")
	assertIXScan(t, database, "ev_vehicle", bson.M{"car_id": int64(2)}, "uk_car_id")
	assertIXScan(t, database, "ev_station", bson.M{"station_id": int64(3)}, "uk_station_id")
	assertIXScan(t, database, "ev_campus", bson.M{"id": int64(4)}, "uk_campus_id")
	assertIXScan(t, database, "ev_school", bson.M{"id": int64(5)}, "uk_school_id")
	assertIXScan(t, database, "ev_ride_order", bson.M{"ride_id": int64(6)}, "uk_ride_id")
	assertIXScan(t, database, "ev_charging_order", bson.M{"order_id": int64(7)}, "uk_order_id")
	assertIXScan(t, database, "ev_battery", bson.M{"battery_id": int64(8)}, "uk_battery_id")
	assertIXScan(t, database, "ev_user_pass", bson.M{"id": int64(9)}, "uk_user_pass_id")
	assertIXScan(t, database, "ev_rfid_pass", bson.M{"id": int64(10)}, "uk_rfid_pass_id")
	assertIXScan(t, database, "ev_rfid_pass", bson.M{"private_vehicle.id": bson.M{"$gt": 0, "$eq": int64(11)}}, "uk_private_vehicle_id")
	assertIXScan(t, database, "ev_ride_order", bson.M{"pass_usage.user_pass_id": bson.M{"$gt": 0, "$eq": int64(9)}}, "idx_pass_usage_pass")
	assertIXScan(t, database, "ev_rfid_pass", bson.M{"user_id": int64(1)}, "idx_rfid_user_id")
	assertIXScan(t, database, "ev_learning_record", bson.M{"user_id": int64(1), "video_id": int64(1), "create_time": bson.M{"$gte": time.Now().Add(-time.Hour)}}, "idx_learning_user_video_time")
	assertIXScan(t, database, "ev_order_lock", bson.M{"order_type": 1, "order_id": int64(6), "status": 0}, "idx_lock_order")

	if !indexExists(t, database, "sys_user", "uk_phone") {
		t.Fatal("旧索引 uk_phone 被删除")
	}
	assertTTL(t, database, "ev_sms_code", "ttl_sms_expire", 0)
	assertTTL(t, database, "ev_weather", "ttl_weather_expire", 0)
	assertTTL(t, database, "ev_rfid_access_log", "ttl_access_time", 180*24*3600)
	if lockHasTTL(t, database) {
		t.Fatal("锁集合不应有 TTL")
	}

	_, err := database.C("sys_user").InsertOne(ctx, bson.M{"_id": int64(99), "phonenumber": "13900001099", "wallet": bson.M{"balance": 1.5}})
	if err != nil {
		t.Fatal("宽松校验器不应拒绝现有合法写入:", err)
	}
	_, err = database.C("ev_wallet_txn").InsertOne(ctx, bson.M{"_id": int64(1), "txn_no": "T1", "user_id": int64(1), "txn_type": 1, "amount": 1.5})
	if err != nil {
		t.Fatal("金额切换前流水仍允许 double:", err)
	}
	_, err = database.C("ev_ride_order").InsertOne(ctx, bson.M{"_id": int64(100), "ride_no": "RD100", "user_id": int64(1), "status": 3, "pass_usage": bson.M{"user_pass_id": int64(9)}})
	if err == nil {
		t.Fatal("缺少 used_at 的 pass_usage 应被校验器拒绝")
	}

	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(24), "id": int64(24), "city": "福州", "weather_date": "2020-01-01", "expire_at": time.Now().Add(-time.Hour)})
	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(25), "id": int64(25), "city": "福州", "weather_date": "2026-12-21", "expire_at": time.Now().Add(48 * time.Hour)})
	deadline := time.Now().Add(75 * time.Second)
	for time.Now().Before(deadline) {
		n, _ := database.Count("ev_weather", bson.M{"_id": int64(24)})
		if n == 0 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if n, _ := database.Count("ev_weather", bson.M{"_id": int64(24)}); n != 0 {
		t.Fatal("过期天气文档应被 TTL 删除")
	}
	if n, _ := database.Count("ev_weather", bson.M{"_id": int64(25)}); n != 1 {
		t.Fatal("未过期天气文档应保留")
	}

	insertDoc(t, database, "ev_order_lock", bson.M{"_id": int64(31), "id": int64(31), "vehicle_id": int64(40), "status": 1, "user_id": int64(1)})
	_, err = database.C("ev_order_lock").InsertOne(ctx, bson.M{"_id": int64(32), "id": int64(32), "vehicle_id": int64(40), "status": 1, "user_id": int64(2)})
	if err == nil {
		t.Fatal("同一车辆两条有效锁应被唯一索引拒绝")
	}
	insertDoc(t, database, "ev_order_lock", bson.M{"_id": int64(33), "id": int64(33), "vehicle_id": int64(40), "status": 0, "user_id": int64(2)})

	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(41), "ride_id": int64(41), "ride_no": "RD41", "user_id": int64(50), "car_id": int64(51), "status": 1})
	_, err = database.C("ev_ride_order").InsertOne(ctx, bson.M{"_id": int64(42), "ride_id": int64(42), "ride_no": "RD42", "user_id": int64(50), "car_id": int64(52), "status": 1})
	if err == nil {
		t.Fatal("同一用户两张进行中骑行应被拒绝")
	}
	_, err = database.C("ev_ride_order").InsertOne(ctx, bson.M{"_id": int64(43), "ride_id": int64(43), "ride_no": "RD43", "user_id": int64(53), "car_id": int64(51), "status": 1})
	if err == nil {
		t.Fatal("同一车辆两张进行中骑行应被拒绝")
	}
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(44), "ride_id": int64(44), "ride_no": "RD44", "user_id": int64(50), "car_id": int64(51), "status": 3})

	insertDoc(t, database, "ev_charging_order", bson.M{"_id": int64(61), "order_id": int64(61), "order_no": "CO61", "user_id": int64(70), "car_id": int64(71), "pile_id": int64(72), "order_type": 1})
	_, err = database.C("ev_charging_order").InsertOne(ctx, bson.M{"_id": int64(62), "order_id": int64(62), "order_no": "CO62", "user_id": int64(70), "car_id": int64(73), "pile_id": int64(74), "order_type": 1})
	if err == nil {
		t.Fatal("同一用户两张进行中充电应被拒绝")
	}
	_, err = database.C("ev_charging_order").InsertOne(ctx, bson.M{"_id": int64(63), "order_id": int64(63), "order_no": "CO63", "user_id": int64(75), "car_id": int64(71), "pile_id": int64(76), "order_type": 1})
	if err == nil {
		t.Fatal("同一车辆两张进行中充电应被拒绝")
	}
	_, err = database.C("ev_charging_order").InsertOne(ctx, bson.M{"_id": int64(64), "order_id": int64(64), "order_no": "CO64", "user_id": int64(77), "car_id": int64(78), "pile_id": int64(72), "order_type": 1})
	if err == nil {
		t.Fatal("同一充电桩两张进行中充电应被拒绝")
	}
	insertDoc(t, database, "ev_charging_order", bson.M{"_id": int64(65), "order_id": int64(65), "order_no": "CO65", "user_id": int64(70), "car_id": int64(71), "pile_id": int64(72), "order_type": 3})
}

func TestIndexMigrationResumeAndRollback(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001"})
	opts := group2Opts(t, database, []Version{indexesVersion()})
	opts.StopAfter = 1
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应在第一批索引后中断")
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if !indexExists(t, database, "sys_user", "uk_user_id") {
		t.Fatal("续跑后应建成业务编号索引")
	}

	dup := testdb.Open(t)
	insertDoc(t, dup, "sys_user", bson.M{"_id": int64(1), "user_id": int64(7), "phonenumber": "13900001001"})
	insertDoc(t, dup, "sys_user", bson.M{"_id": int64(2), "user_id": int64(7), "phonenumber": "13900001002"})
	err := Up(ctx, dup, group2Opts(t, dup, []Version{indexesVersion()}))
	if err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("发现重复应停止并列出编号, err=%v", err)
	}
	if n, _ := dup.Count("sys_user", bson.M{}); n != 2 {
		t.Fatal("查重失败时不应删改数据")
	}

	missing := testdb.Open(t)
	insertDoc(t, missing, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001"})
	bad := group2Opts(t, missing, []Version{indexesVersion()})
	if err := Up(ctx, missing, bad); err != nil {
		t.Fatal(err)
	}
	if err := Down(ctx, missing, Options{MongoURI: testdb.DefaultMongoURI, DBName: missing.MDB.Name(), BackupRoot: bad.BackupRoot, Versions: bad.Versions, ConfirmDown: true}); err != nil {
		t.Fatal(err)
	}
}

func TestPassUsageBackfillFromUsagesOnly(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	used := time.Now().Add(-time.Hour)
	insertDoc(t, database, "ev_user_pass", bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(8), "kind": 1, "status": 1,
		"total_count": 2, "remaining_count": 0,
		"usages": bson.A{bson.M{"ride_id": int64(11), "used_at": used}},
	})
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(11), "ride_id": int64(11), "ride_no": "RD11", "user_id": int64(8), "status": 3, "payment_method": "CARD", "user_pass_id": int64(1)})
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(12), "ride_id": int64(12), "ride_no": "RD12", "user_id": int64(8), "status": 1, "user_pass_id": int64(1)})
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(13), "ride_id": int64(13), "ride_no": "RD13", "user_id": int64(8), "status": 3, "pass_usage": bson.M{"user_pass_id": int64(1), "used_at": used}, "payment_method": "CARD"})
	insertDoc(t, database, "legacy_ev_pass_usage", bson.M{"_id": int64(99), "ride_id": int64(11), "user_pass_id": int64(77), "used_at": used})

	if err := Up(ctx, database, group2Opts(t, database, []Version{indexesVersion(), passUsageVersion()})); err != nil {
		t.Fatal(err)
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(11)})
	if store.SubInt(ride, "pass_usage", "user_pass_id") != 1 {
		t.Fatalf("应从 usages 回填 pass_usage, got %#v", ride["pass_usage"])
	}
	active, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(12)})
	if store.Has(active, "pass_usage") {
		t.Fatal("进行中骑行不应回填")
	}
	kept, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(13)})
	if store.SubInt(kept, "pass_usage", "user_pass_id") != 1 {
		t.Fatal("已有 pass_usage 不应被覆盖")
	}
	pass, _ := database.FindOne("ev_user_pass", bson.M{"id": int64(1)})
	if store.Int64(pass, "remaining_count") != 0 {
		t.Fatal("回填不应改 remaining_count")
	}
	if n, _ := database.Count("legacy_ev_pass_usage", bson.M{}); n != 1 {
		t.Fatal("回填不应改 legacy")
	}

	over := testdb.Open(t)
	usages := bson.A{}
	for i := int64(1); i <= 100; i++ {
		usages = append(usages, bson.M{"ride_id": i, "used_at": used})
		insertDoc(t, over, "ev_ride_order", bson.M{"_id": i, "ride_id": i, "ride_no": fmt.Sprintf("RD%d", i), "user_id": int64(1), "status": 3, "payment_method": "CARD", "pass_usage": bson.M{"user_pass_id": int64(1), "used_at": used}})
	}
	insertDoc(t, over, "ev_ride_order", bson.M{"_id": int64(101), "ride_id": int64(101), "ride_no": "RD101", "user_id": int64(1), "status": 3, "payment_method": "CARD", "pass_usage": bson.M{"user_pass_id": int64(1), "used_at": used}})
	insertDoc(t, over, "ev_user_pass", bson.M{"_id": int64(1), "id": int64(1), "user_id": int64(1), "kind": 1, "total_count": 101, "remaining_count": 0, "usages": usages})
	if err := ReconcilePassUsage(ctx, over); err != nil {
		t.Fatal("超过 100 次后仍应按 pass_usage 对账:", err)
	}
}

func TestPassUsageBackfillResume(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	used := time.Now()
	insertDoc(t, database, "ev_user_pass", bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(1), "kind": 1, "total_count": 3, "remaining_count": 0,
		"usages": bson.A{
			bson.M{"ride_id": int64(1), "used_at": used},
			bson.M{"ride_id": int64(2), "used_at": used},
			bson.M{"ride_id": int64(3), "used_at": used},
		},
	})
	for i := int64(1); i <= 3; i++ {
		insertDoc(t, database, "ev_ride_order", bson.M{"_id": i, "ride_id": i, "ride_no": fmt.Sprintf("RD%d", i), "user_id": int64(1), "status": 3, "payment_method": "CARD", "user_pass_id": int64(1)})
	}
	opts := group2Opts(t, database, []Version{passUsageVersion()})
	opts.StopAfter = 1
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应中断")
	}
	if _, err := database.Set("ev_ride_order", bson.M{"ride_id": int64(3)}, bson.M{"remark": "keep-me"}); err != nil {
		t.Fatal(err)
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(3)})
	if store.Str(ride, "remark") != "keep-me" {
		t.Fatal("续跑覆盖了无关更新")
	}
	if store.SubInt(ride, "pass_usage", "user_pass_id") != 1 {
		t.Fatal("续跑后应补齐 pass_usage")
	}
	if n, _ := database.Count("ev_ride_order", passUsagePendingFilter()); n != 0 {
		t.Fatal("完成后仍有符合迁移前条件的骑行单")
	}
	opts.ConfirmDown = true
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	restored, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(1)})
	if store.Has(restored, "pass_usage") {
		t.Fatal("恢复后应回到回填前")
	}
}

func TestWeatherExpireBackfillResume(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	keep := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(1), "id": int64(1), "city": "福州", "weather_date": "2026-01-01"})
	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(2), "id": int64(2), "city": "福州", "weather_date": "2026-01-02"})
	insertDoc(t, database, "ev_weather", bson.M{"_id": int64(3), "id": int64(3), "city": "福州", "weather_date": "2026-01-03", "expire_at": keep, "note": "orig"})
	opts := group2Opts(t, database, []Version{weatherExpireVersion()})
	opts.StopAfter = 1
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应中断")
	}
	if _, err := database.Set("ev_weather", bson.M{"id": int64(3)}, bson.M{"note": "edited"}); err != nil {
		t.Fatal(err)
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc1, _ := database.FindOne("ev_weather", bson.M{"id": int64(1)})
	exp, ok := store.TimeVal(doc1, "expire_at")
	want, _ := biz.WeatherExpireAt("2026-01-01")
	if !ok || !exp.Equal(want) {
		t.Fatalf("expire_at=%v want %v", exp, want)
	}
	doc3, _ := database.FindOne("ev_weather", bson.M{"id": int64(3)})
	got, _ := store.TimeVal(doc3, "expire_at")
	if !got.Equal(keep) || store.Str(doc3, "note") != "edited" {
		t.Fatal("已有 expire_at 或中断期间的无关修改被覆盖")
	}

	bad := testdb.Open(t)
	insertDoc(t, bad, "ev_weather", bson.M{"_id": int64(1), "id": int64(1), "city": "福州", "weather_date": "not-a-date"})
	if err := Up(ctx, bad, group2Opts(t, bad, []Version{weatherExpireVersion()})); err == nil {
		t.Fatal("非法日期应记异常并阻止完成")
	}

	if n, _ := database.Count("ev_weather", weatherExpirePending()); n != 0 {
		t.Fatal("完成后仍有缺少 expire_at 的天气文档")
	}
	opts.ConfirmDown = true
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	rolled, _ := database.FindOne("ev_weather", bson.M{"id": int64(1)})
	if store.Has(rolled, "expire_at") {
		t.Fatal("down 后应回到回填前")
	}
}

func TestV6RenameStopsWhenLegacyExists(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001"})
	insertDoc(t, database, "ev_wallet", bson.M{"_id": int64(1), "user_id": int64(1), "balance": 1.0, "mark": "old-wallet"})
	insertDoc(t, database, "legacy_ev_wallet", bson.M{"_id": int64(9), "keep": true, "mark": "legacy-wallet"})
	beforeOld, err := database.FindOne("ev_wallet", bson.M{"_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	beforeLegacy, err := database.FindOne("legacy_ev_wallet", bson.M{"_id": int64(9)})
	if err != nil {
		t.Fatal(err)
	}
	err = Migrate(database)
	if err == nil {
		t.Fatal("目标 legacy 已存在时应停止")
	}
	afterOld, err := database.FindOne("ev_wallet", bson.M{"_id": int64(1)})
	if err != nil {
		t.Fatal("旧名集合 ev_wallet 应保持存在")
	}
	afterLegacy, err := database.FindOne("legacy_ev_wallet", bson.M{"_id": int64(9)})
	if err != nil {
		t.Fatal("已有 legacy_ev_wallet 应保持存在")
	}
	if fmt.Sprint(beforeOld) != fmt.Sprint(afterOld) {
		t.Fatalf("ev_wallet 数据被改动: before=%v after=%v", beforeOld, afterOld)
	}
	if fmt.Sprint(beforeLegacy) != fmt.Sprint(afterLegacy) {
		t.Fatalf("legacy_ev_wallet 数据被改动: before=%v after=%v", beforeLegacy, afterLegacy)
	}
	if n, _ := database.Count("ev_wallet", bson.M{}); n != 1 {
		t.Fatal("停止后旧集合文档数应保持")
	}
	if n, _ := database.Count("legacy_ev_wallet", bson.M{}); n != 1 {
		t.Fatal("停止后 legacy 集合文档数应保持")
	}
	_ = ctx
}

func TestV6OrphanRatingNotReattached(t *testing.T) {
	database := testdb.Open(t)
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001"})
	insertDoc(t, database, "ev_ride_order", bson.M{"_id": int64(5), "ride_id": int64(5), "ride_no": "RD5", "user_id": int64(1), "status": 3})
	insertDoc(t, database, "ev_brake_rating", bson.M{"_id": int64(1), "id": int64(1), "ride_id": int64(404), "user_id": int64(1), "car_id": int64(1), "score": 5, "comment": "orphan"})
	err := EnsureDocModelV6(database)
	if err == nil {
		t.Fatal("孤立评分应阻止标记完成")
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(5)})
	if store.Has(ride, "brake_rating") {
		t.Fatal("孤立评分被改挂到其他订单")
	}
	n1, _ := database.Count("ev_brake_rating", bson.M{"ride_id": int64(404)})
	n2, _ := database.Count("legacy_ev_brake_rating", bson.M{"ride_id": int64(404)})
	if n1+n2 != 1 {
		t.Fatal("孤立评分原记录应保留")
	}
}

func TestIntLongCleanupResume(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001", "campus_id": int32(2), "school_id": int32(1), "wallet": bson.M{"balance": 3.5}})
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(2), "user_id": int64(2), "phonenumber": "13900001002", "campus_id": int32(3), "school_id": int64(1)})
	insertDoc(t, database, "ev_vehicle", bson.M{"_id": int64(1), "car_id": int64(1), "license_tag": "T1", "plate_nature": int32(1), "campus_id": int32(2), "image_paths": "a.png"})
	insertDoc(t, database, "ev_vehicle", bson.M{"_id": int64(2), "car_id": int64(2), "license_tag": "T2", "plate_nature": int64(1), "campus_id": int64(2), "image_paths": []string{"b.png"}})
	opts := group2Opts(t, database, []Version{intLongVersion()})
	opts.StopAfter = 1
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应中断")
	}
	if _, err := database.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(2)}, bson.M{"$set": bson.M{"nick_name": "keep"}}); err != nil {
		t.Fatal(err)
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	u1, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := u1["campus_id"].(int64); !ok {
		t.Fatalf("campus_id 应为 long, got %T", u1["campus_id"])
	}
	if store.SubFloat(u1, "wallet", "balance") != 3.5 {
		t.Fatal("清洗不应改金额")
	}
	u2, _ := database.FindOne("sys_user", bson.M{"user_id": int64(2)})
	if store.Str(u2, "nick_name") != "keep" {
		t.Fatal("续跑覆盖了无关更新")
	}
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if _, ok := car["plate_nature"].(int64); !ok {
		t.Fatalf("plate_nature 应为 long, got %T", car["plate_nature"])
	}
	imgs := store.Strings(car, "image_paths")
	if len(imgs) != 1 || imgs[0] != "a.png" {
		t.Fatalf("image_paths=%v", car["image_paths"])
	}
	for coll, filter := range intLongPending() {
		if n, _ := database.Count(coll, filter); n != 0 {
			t.Fatalf("%s 完成后仍有 %d 条符合迁移前条件", coll, n)
		}
	}
}

func TestIntLongCleanupRollback(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertDoc(t, database, "sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001", "campus_id": int32(2), "school_id": int32(1)})
	insertDoc(t, database, "legacy_ev_wallet", bson.M{"_id": int64(1), "keep": true})
	opts := group2Opts(t, database, []Version{intLongVersion()})
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	opts.ConfirmDown = true
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	u1, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := u1["campus_id"].(int32); !ok {
		t.Fatalf("回滚后 campus_id 应回到 int, got %T", u1["campus_id"])
	}
	if n, _ := database.Count("legacy_ev_wallet", bson.M{"keep": true}); n != 1 {
		t.Fatal("回滚不应改 legacy")
	}
}

func assertIXScan(t *testing.T, db *store.DB, coll string, filter bson.M, indexName string) {
	t.Helper()
	var raw bson.M
	err := db.MDB.RunCommand(context.Background(), bson.D{
		{Key: "explain", Value: bson.D{
			{Key: "find", Value: coll},
			{Key: "filter", Value: filter},
		}},
		{Key: "verbosity", Value: "executionStats"},
	}).Decode(&raw)
	if err != nil {
		t.Fatal(err)
	}
	plan := fmt.Sprint(raw)
	if strings.Contains(plan, "COLLSCAN") && !strings.Contains(plan, "IXSCAN") {
		t.Fatalf("%s %v 仍是 COLLSCAN: %s", coll, filter, plan)
	}
	if !strings.Contains(plan, indexName) {
		t.Fatalf("%s 未使用索引 %s: %s", coll, indexName, plan)
	}
	if !strings.Contains(plan, "IXSCAN") {
		t.Fatalf("%s 未走 IXSCAN: %s", coll, plan)
	}
}

func indexExists(t *testing.T, db *store.DB, coll, name string) bool {
	t.Helper()
	idxs, err := listIndexDocs(context.Background(), db, coll)
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range idxs {
		if store.Str(idx, "name") == name {
			return true
		}
	}
	return false
}

func assertTTL(t *testing.T, db *store.DB, coll, name string, expire int32) {
	t.Helper()
	idxs, err := listIndexDocs(context.Background(), db, coll)
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range idxs {
		if store.Str(idx, "name") != name {
			continue
		}
		got, ok := expireSeconds(idx["expireAfterSeconds"])
		if !ok || got != expire {
			t.Fatalf("%s.%s expireAfterSeconds=%v", coll, name, idx["expireAfterSeconds"])
		}
		return
	}
	t.Fatalf("缺少 TTL 索引 %s.%s", coll, name)
}

func lockHasTTL(t *testing.T, db *store.DB) bool {
	t.Helper()
	idxs, err := listIndexDocs(context.Background(), db, "ev_order_lock")
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range idxs {
		if _, ok := idx["expireAfterSeconds"]; ok {
			return true
		}
	}
	return false
}
