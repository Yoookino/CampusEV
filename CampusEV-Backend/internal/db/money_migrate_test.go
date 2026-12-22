package db

import (
	"context"
	"testing"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func TestChargeAmountRound2KeepsOriginal(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_charging_order").InsertOne(ctx, bson.M{
		"_id": int64(1), "order_id": int64(1), "order_no": "C1", "user_id": int64(1), "order_type": 3,
		"payment_amount": 2.104, "total_amount": 2.104, "electricity_cost": 1.803, "service_fee": 0.301,
		"payment_method": "BALANCE",
		"station":        bson.M{"station_id": int64(1), "electricity_price": 1.236},
	}); err != nil {
		t.Fatal(err)
	}
	opts := moneyTestOpts(t, database)
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc, err := database.FindOne("ev_charging_order", bson.M{"order_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if biz.Fen(doc, "electricity_cost") != 180 || biz.Fen(doc, "service_fee") != 30 || biz.Fen(doc, "total_amount") != 210 || biz.Fen(doc, "payment_amount") != 210 {
		t.Fatalf("充电金额未按字段 round2 再转分: %#v", doc)
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": moneyVersionID})
	if err != nil {
		t.Fatal(err)
	}
	originals := asMapSlice(rec["round2_originals"])
	if len(originals) == 0 {
		t.Fatal("超过两位小数的原值没有写入迁移记录")
	}
	found := false
	for _, row := range originals {
		if store.Str(row, "field") == "electricity_cost" && store.Float(row, "original") == 1.803 {
			found = true
		}
	}
	if !found {
		t.Fatalf("迁移记录未保留电费原值: %#v", originals)
	}
}

func TestMoneyMigrationResume(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	opts := moneyTestOpts(t, database)
	opts.BatchSize = 1
	opts.StopAfter = 1
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	err := Up(ctx, database, opts)
	if err == nil {
		t.Fatal("应在第一批后中断")
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 2050 {
		t.Fatalf("续跑后余额=%d", biz.SubFen(user, "wallet", "balance"))
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 2050 {
		t.Fatal("重复执行把分又乘了 100")
	}

	ResumeCrashAfter = "next_batch"
	defer func() { ResumeCrashAfter = "" }()
	database2 := testdb.Open(t)
	plantYuanMoneyDB(t, database2)
	if err := stampV6Only(t, database2); err != nil {
		t.Fatal(err)
	}
	crashOpts := Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database2.MDB.Name(),
		BackupRoot: t.TempDir(), BatchSize: 1,
	}
	func() {
		defer func() { _ = recover() }()
		_ = Up(ctx, database2, crashOpts)
	}()
	ResumeCrashAfter = ""
	crashOpts.BatchSize = 100
	if err := Up(ctx, database2, crashOpts); err != nil {
		t.Fatal(err)
	}
	user, _ = database2.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 2050 {
		t.Fatalf("写成功但断点未记后续跑余额=%v", user["wallet"])
	}
}

func TestMoneyCutoverStopWriteRollback(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(99), "user_id": int64(99), "phonenumber": "13900000099",
		"wallet": bson.M{"balance": 1.001},
	}); err != nil {
		t.Fatal(err)
	}
	opts := moneyTestOpts(t, database)
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	err := Up(ctx, database, opts)
	if err == nil {
		t.Fatal("无法精确换算的金额应停止迁移")
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := userWalletBalance(user).(float64); !ok {
		t.Fatalf("停止后不应改写可换算余额，得到 %T", userWalletBalance(user))
	}

	database2 := testdb.Open(t)
	plantYuanMoneyDB(t, database2)
	if err := stampV6Only(t, database2); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	okOpts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database2.MDB.Name(), BackupRoot: root}
	if err := Up(ctx, database2, okOpts); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database2); err != nil {
		t.Fatal(err)
	}
	latest, err := database2.FindOne(migrationColl, bson.M{"_id": walletIdempotencyVersionID})
	if err != nil {
		t.Fatal(err)
	}
	moneyRec, err := database2.FindOne(migrationColl, bson.M{"_id": moneyVersionID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(moneyRec, "backup_id") == "" || store.Str(latest, "backup_id") == "" {
		t.Fatal("金额迁移应先备份")
	}
	if err := RestoreBackup(ctx, database2, root, store.Str(moneyRec, "backup_id"), okOpts); err == nil {
		t.Fatal("不能跳过最近一次 up 备份直接恢复更早版本")
	}
	if err := Down(ctx, database2, okOpts); err == nil {
		t.Fatal("未确认的 down 应拒绝")
	}
	okOpts.ConfirmDown = true
	if err := Down(ctx, database2, okOpts); err != nil {
		t.Fatal(err)
	}
	if err := Down(ctx, database2, okOpts); err != nil {
		t.Fatal(err)
	}
	if err := Down(ctx, database2, okOpts); err != nil {
		t.Fatal(err)
	}
	user, _ = database2.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := userWalletBalance(user).(float64); !ok {
		t.Fatalf("恢复后余额应回到 double 元，得到 %T %v", userWalletBalance(user), userWalletBalance(user))
	}
	st, _ := database2.FindOne("ev_station", bson.M{"station_id": int64(1)})
	if _, ok := st["electricity_price"].(float64); !ok {
		t.Fatalf("恢复后电价应回到 double，得到 %T", st["electricity_price"])
	}

	if err := Up(ctx, database2, okOpts); err != nil {
		t.Fatal(err)
	}
	if err := database2.MDB.RunCommand(ctx, bson.D{{Key: "collMod", Value: "sys_user"}, {Key: "validationLevel", Value: "off"}}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := database2.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": 20.5}}); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database2); err == nil {
		t.Fatal("启动检查应拒绝残留旧类型金额")
	}

}

func TestMoneyVersionsFillPendingFilters(t *testing.T) {
	money := moneyVersion()
	if money.Pending == nil {
		t.Fatal("金额迁移必须填写 Pending，不能为 nil")
	}
	if len(money.Pending) == 0 {
		t.Fatal("金额迁移有待迁文档，Pending 应给出过滤条件")
	}
	for _, coll := range moneyCollections {
		if _, ok := money.Pending[coll]; !ok {
			t.Fatalf("金额迁移 Pending 缺少集合 %s", coll)
		}
	}
	idem := walletIdempotencyVersion()
	if idem.Pending == nil {
		t.Fatal("幂等补键迁移必须填写 Pending，不能为 nil")
	}
	if _, ok := idem.Pending["ev_wallet_txn"]; !ok {
		t.Fatal("幂等补键 Pending 应过滤仍缺扣款键的流水")
	}
}

func TestMoneyPendingBlocksCompletion(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	ver := moneyVersion()
	ver.Apply = func(ctx context.Context, db *store.DB, run *Run) error {
		return nil
	}
	opts := Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(),
		Versions: []Version{v6SchemaVersion(), ver},
	}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("仍有旧类型金额时不能标记完成")
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := userWalletBalance(user).(float64); !ok {
		t.Fatalf("未完成迁移不应改写余额类型，得到 %T", userWalletBalance(user))
	}

	okOpts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: opts.BackupRoot}
	if err := Up(ctx, database, okOpts); err != nil {
		t.Fatal(err)
	}
	for coll, filter := range moneyVersion().Pending {
		n, err := database.Count(coll, filter)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("完成后 %s 仍有 %d 条符合迁移前条件", coll, n)
		}
	}
	n, err := database.Count("ev_wallet_txn", deductKeyPendingFilter())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("完成后仍有 %d 条扣款流水缺键", n)
	}
}

func TestMoneyReconcileKnownExceptions(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(11), "user_id": int64(11), "phonenumber": "13900000011", "nick_name": "补齐用户11",
		"wallet": bson.M{"balance": 41.0},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_charging_order").InsertOne(ctx, bson.M{
		"_id": int64(8), "order_id": int64(8), "order_no": "C8", "user_id": int64(1), "order_type": 3,
		"payment_method": "BALANCE", "payment_amount": 2.10, "total_amount": 2.10, "electricity_cost": 1.80, "service_fee": 0.30,
	}); err != nil {
		t.Fatal(err)
	}
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, moneyTestOpts(t, database)); err != nil {
		t.Fatal(err)
	}
	pad, _ := database.FindOne("sys_user", bson.M{"user_id": int64(11)})
	if biz.SubFen(pad, "wallet", "balance") != 4100 {
		t.Fatal("已知例外用户余额被改账")
	}

	database2 := testdb.Open(t)
	plantYuanMoneyDB(t, database2)
	if _, err := database2.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(12), "user_id": int64(12), "phonenumber": "13900000012",
		"wallet": bson.M{"balance": 9.0},
	}); err != nil {
		t.Fatal(err)
	}
	if err := stampV6Only(t, database2); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database2, moneyTestOpts(t, database2)); err != nil {
		t.Fatal(err)
	}
	if _, err := database2.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(12)}, bson.M{"$set": bson.M{"wallet.balance": int64(800)}}); err != nil {
		t.Fatal(err)
	}
	run := &Run{DB: database2, Version: moneyVersionID, Progress: map[string]collProgress{}}
	if err := reconcileMoney(ctx, database2, run); err != nil {
		t.Fatal(err)
	}
	if run.Anomalies == 0 {
		t.Fatal("已知用户差额变化后对账应失败")
	}
}

func plantYuanMoneyDB(t *testing.T, database *store.DB) {
	t.Helper()
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001",
		"wallet": bson.M{"balance": 20.50},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "txn_no": "T1", "user_id": int64(1), "txn_type": 1,
		"amount": 20.50, "balance_before": 0.0, "balance_after": 20.50, "channel": "WECHAT",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "station_id": int64(1), "station_name": "测试站", "electricity_price": 1.236,
		"piles": []bson.M{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_pass_product").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "name": "月卡", "count": 10, "valid_days": 30, "price": 9.9,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_vehicle").InsertOne(ctx, bson.M{
		"_id": int64(1), "car_id": int64(1), "license_tag": "TEST001", "plate_nature": 1, "monthly_rent_price": 600.0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_ride_order").InsertOne(ctx, bson.M{
		"_id": int64(1), "ride_id": int64(1), "ride_no": "R1", "user_id": int64(1), "status": 3, "amount": 3.0, "payment_method": "BALANCE",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_battery_swap").InsertOne(ctx, bson.M{
		"_id": int64(1), "swap_id": int64(1), "amount": 2.0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_maintenance_appointment").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "total_price": 99.0, "plan": bson.M{"id": int64(1), "price": 99.0},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_maintenance_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "plans": bson.A{bson.M{"id": int64(1), "price": 80.0}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_home_pile").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "shares": bson.A{bson.M{"id": int64(1), "price": 1.0}},
	}); err != nil {
		t.Fatal(err)
	}
}

func moneyTestOpts(t *testing.T, database *store.DB) Options {
	t.Helper()
	return Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
}

func stampV6Only(t *testing.T, database *store.DB) error {
	t.Helper()
	ctx := context.Background()
	if err := database.C("ev_schema_flag").Drop(ctx); err != nil && err.Error() != "ns not found" {
		// Drop on missing collection is fine.
	}
	if _, err := database.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "doc_model_v6", "k": "doc_model_v6", "v": "1"}); err != nil {
		if !store.IsDup(err) {
			return err
		}
	}
	return Stamp(database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()})
}

func userWalletBalance(user bson.M) any {
	w := store.Sub(user, "wallet")
	if w == nil {
		return nil
	}
	return w["balance"]
}
