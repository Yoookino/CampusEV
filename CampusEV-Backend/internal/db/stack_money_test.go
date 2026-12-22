package db

import (
	"context"
	"strings"
	"testing"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestSettledMoneyValidatorsRejectYuanWrites(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := Up(ctx, database, moneyTestOpts(t, database)); err != nil {
		t.Fatal(err)
	}
	if got := collectionValidationLevel(t, database, "sys_user"); got != "moderate" {
		t.Fatalf("金额切换后校验级别=%s，期望 moderate", got)
	}
	if got := collectionValidationLevel(t, database, "ev_station"); got != "moderate" {
		t.Fatalf("电价校验级别=%s，期望 moderate", got)
	}

	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001",
		"wallet": bson.M{"balance": 12.50},
	}); err == nil {
		t.Fatal("切换后写入小数元余额应被拒绝")
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "txn_no": "T1", "user_id": int64(1), "txn_type": 1, "amount": 8.00,
	}); err == nil {
		t.Fatal("切换后写入小数元流水应被拒绝")
	}
	if _, err := database.C("ev_pass_product").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "count": 10, "valid_days": 30, "price": 9.9,
	}); err == nil {
		t.Fatal("切换后写入小数元卡券价格应被拒绝")
	}
	if _, err := database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "station_id": int64(1), "electricity_price": 1.236, "piles": []bson.M{},
	}); err == nil {
		t.Fatal("切换后写入 double 电价应被拒绝")
	}

	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(2), "user_id": int64(2), "phonenumber": "13900000002",
		"wallet": bson.M{"balance": int64(1250)},
	}); err != nil {
		t.Fatal("正常分余额写入被拒绝:", err)
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(2), "id": int64(2), "txn_no": "T2", "user_id": int64(2), "txn_type": 1,
		"amount": int64(1250), "balance_before": int64(0), "balance_after": int64(1250),
	}); err != nil {
		t.Fatal("正常分流水写入被拒绝:", err)
	}
	if _, err := database.C("ev_pass_product").InsertOne(ctx, bson.M{
		"_id": int64(2), "id": int64(2), "count": 10, "valid_days": 30, "price": int64(990),
	}); err != nil {
		t.Fatal("正常分卡券价格写入被拒绝:", err)
	}
	if _, err := database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(2), "station_id": int64(2), "electricity_price": biz.DecimalFromFloat(1.236), "piles": []bson.M{},
	}); err != nil {
		t.Fatal("Decimal128 电价写入被拒绝:", err)
	}
	if err := Seed(database); err == nil {
		t.Fatal("已有业务数据时 seed 应拒绝")
	}

	empty := testdb.Open(t)
	if err := Up(ctx, empty, moneyTestOpts(t, empty)); err != nil {
		t.Fatal(err)
	}
	if err := Seed(empty); err != nil {
		t.Fatal("切换后正常种子写入失败:", err)
	}
	user, err := empty.FindOne("sys_user", bson.M{"phonenumber": "13800000001"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := userWalletBalance(user).(int64); !ok {
		t.Fatalf("种子余额类型=%T", userWalletBalance(user))
	}
}

func TestPrecheckRecognizesYuanAndFen(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "wallet": bson.M{"balance": 20.50},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(1), "amount": 20.50, "txn_type": 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "station_id": int64(1), "electricity_price": 1.236,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_maintenance_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "plans": bson.A{bson.M{"id": int64(1), "price": 1.234}},
	}); err != nil {
		t.Fatal(err)
	}
	before, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if before.MoneyUnit != "yuan" {
		t.Fatalf("迁移前报告单位=%s", before.MoneyUnit)
	}
	if before.WalletMismatchUsers != 0 {
		t.Fatalf("迁移前元金额对账误报: %d", before.WalletMismatchUsers)
	}
	if before.MoneyOverTwoDecimals["ev_station.electricity_price"] != 0 {
		t.Fatal("三位小数电价被当成脏数据")
	}
	if before.MoneyOverTwoDecimals["ev_maintenance_station.plans.price"] == 0 {
		t.Fatal("超过两位小数的方案价应报出")
	}
	if !strings.Contains(FormatPrecheck(before), "money_unit=yuan") {
		t.Fatal("迁移前报告未按元展示")
	}

	if _, err := database.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(2050)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_wallet_txn").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"amount": int64(2050)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_station").UpdateOne(ctx, bson.M{"station_id": int64(1)}, bson.M{"$set": bson.M{"electricity_price": biz.DecimalFromFloat(1.236)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_maintenance_station").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"plans": bson.A{bson.M{"id": int64(1), "price": int64(123)}}}}); err != nil {
		t.Fatal(err)
	}
	after, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if after.MoneyUnit != "yuan" {
		t.Fatalf("迁移后报告单位=%s", after.MoneyUnit)
	}
	if after.WalletMismatchUsers != 0 {
		t.Fatalf("迁移后分金额对账误报: %d", after.WalletMismatchUsers)
	}
	if after.MoneyOverTwoDecimals["ev_station.electricity_price"] != 0 {
		t.Fatal("Decimal128 三位电价被当成脏数据")
	}
	if after.MoneyOverTwoDecimals["sys_user.wallet.balance"] != 0 {
		t.Fatal("整数分余额被当成超过两位小数")
	}
	if !strings.Contains(FormatPrecheck(after), "money_unit=yuan") {
		t.Fatal("迁移后报告未按元展示")
	}

	if _, err := database.C("ev_wallet_txn").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"amount": 20.50}}); err != nil {
		t.Fatal(err)
	}
	mixed, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if mixed.WalletMismatchUsers != 0 {
		t.Fatalf("分余额与元流水应按元对齐，误报 %d", mixed.WalletMismatchUsers)
	}

	if _, err := database.C("ev_charging_order").InsertOne(ctx, bson.M{
		"_id": int64(1), "order_id": int64(1), "user_id": int64(1), "order_type": 3,
		"payment_method": "BALANCE", "payment_amount": int64(210),
	}); err != nil {
		t.Fatal(err)
	}
	paid, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidWithoutDeduct == 0 {
		t.Fatal("分金额已支付订单未识别为缺少扣款")
	}
}

func TestUpgradeFromIntLongRunsMoneyVersions(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	throughIntLong := Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(),
		Versions: []Version{v6SchemaVersion(), indexesVersion(), weatherExpireVersion(), passUsageVersion(), intLongVersion()},
	}
	if err := Up(ctx, database, throughIntLong); err != nil {
		t.Fatal(err)
	}
	got, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	if got != versionIntLong {
		t.Fatalf("第②组完成后版本=%s", got)
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if _, ok := userWalletBalance(user).(float64); !ok {
		t.Fatalf("金额切换前余额应仍是元，得到 %T", userWalletBalance(user))
	}
	if err := Stamp(database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("已完成 t_int_long 的库不能用 stamp 覆盖")
	}
	if err := Up(ctx, database, moneyTestOpts(t, database)); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 2050 {
		t.Fatalf("升级后余额=%v", userWalletBalance(user))
	}
	st, _ := database.FindOne("ev_station", bson.M{"station_id": int64(1)})
	if _, ok := st["electricity_price"].(primitive.Decimal128); !ok {
		t.Fatalf("升级后电价类型=%T", st["electricity_price"])
	}
}

func TestStampThenUpFromV6ReachesMoneyVersions(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	plantYuanMoneyDB(t, database)
	if err := stampV6Only(t, database); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, moneyTestOpts(t, database)); err != nil {
		t.Fatal(err)
	}
	got, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	if got != RequiredSchemaVersion {
		t.Fatalf("stamp 后 up 版本=%s", got)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
}

func collectionValidationLevel(t *testing.T, database *store.DB, name string) string {
	t.Helper()
	specs, err := database.MDB.ListCollectionSpecifications(context.Background(), bson.M{"name": name})
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("集合 %s 不存在", name)
	}
	var opts bson.M
	if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
		t.Fatal(err)
	}
	level, _ := opts["validationLevel"].(string)
	return level
}
