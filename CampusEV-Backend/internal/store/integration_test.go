package store_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/localguard"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestLocalReplicaSetAndRedis(t *testing.T) {
	if err := localguard.RequireLocalMongo("mongodb://127.0.0.1:27017,example.invalid:27017/?replicaSet=rs0"); err == nil {
		t.Fatal("混合主机列表应在连接前失败")
	}
	if err := localguard.RequireLocalMongo(""); err == nil {
		t.Fatal("空 Mongo 配置应失败，不能回落默认库")
	}
	if err := localguard.RequireLocalRedis(""); err == nil {
		t.Fatal("空 Redis 配置应失败")
	}
	if err := localguard.AllowWrite(testdb.DefaultMongoURI, "campus_ev_prod", false); err == nil {
		t.Fatal("非测试库名应拒绝写入")
	}

	database := testdb.Open(t)
	ctx := context.Background()
	var hello bson.M
	if err := database.Client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		t.Fatal(err)
	}
	if store.Str(hello, "setName") == "" {
		t.Fatal("本地 MongoDB 不是副本集，事务不可用")
	}
	if err := testdb.RequireReplicaSetLocal(ctx, database); err != nil {
		t.Fatal(err)
	}

	key := "it:" + database.MDB.Name()
	if err := database.Redis.Set(ctx, key, "ok", time.Minute).Err(); err != nil {
		t.Fatalf("本地 Redis 写入失败: %v", err)
	}
	got, err := database.Redis.Get(ctx, key).Result()
	if err != nil || got != "ok" {
		t.Fatalf("本地 Redis 读取失败: %v %s", err, got)
	}
	_ = database.Redis.Del(ctx, key).Err()

	if err := database.WithTxn(func(ctx mongo.SessionContext) error {
		_, err := database.C("it_probe").InsertOne(ctx, bson.M{"_id": 1, "ok": true})
		return err
	}); err != nil {
		t.Fatalf("副本集事务提交失败: %v", err)
	}
	if err := database.WithTxn(func(ctx mongo.SessionContext) error {
		_, err := database.C("it_probe").InsertOne(ctx, bson.M{"_id": 2, "ok": true})
		if err != nil {
			return err
		}
		return fmt.Errorf("rollback")
	}); err == nil {
		t.Fatal("事务应回滚")
	}
	n, _ := database.Count("it_probe", bson.M{"_id": 2})
	if n != 0 {
		t.Fatal("事务回滚后文档仍在")
	}

	other := testdb.Open(t)
	if _, err := other.C("it_probe").InsertOne(ctx, bson.M{"_id": 1, "from": "other"}); err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.Drop(ctx); err != nil {
		t.Fatal(err)
	}
	n, _ = other.Count("it_probe", bson.M{"from": "other"})
	if n != 1 {
		t.Fatal("清理一个测试库不应删掉另一个测试的数据")
	}
}

func TestIndependentNamespacesConcurrent(t *testing.T) {
	a := testdb.Open(t)
	b := testdb.Open(t)
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	run := func(database *store.DB, mark string) {
		defer wg.Done()
		if _, err := database.C("it_iso").InsertOne(context.Background(), bson.M{"_id": 1, "mark": mark}); err != nil {
			errCh <- err
			return
		}
		time.Sleep(50 * time.Millisecond)
		doc, err := database.FindOne("it_iso", bson.M{"_id": 1})
		if err != nil {
			errCh <- err
			return
		}
		if store.Str(doc, "mark") != mark {
			errCh <- fmt.Errorf("并发测试互相覆盖: %s", mark)
		}
	}
	wg.Add(2)
	go run(a, "a")
	go run(b, "b")
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestHelpersUseCallerContext(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1001), "user_id": int64(1001), "phonenumber": "13900001001",
		"wallet": bson.M{"balance": int64(2000)},
	}); err != nil {
		t.Fatal(err)
	}

	err := database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, err := database.SetCtx(ctx, "sys_user", bson.M{"user_id": int64(1001)}, bson.M{"nick_name": "txn"}); err != nil {
			return err
		}
		if _, err := database.InsertAutoCtx(ctx, "ev_credit_log", "id", bson.M{
			"user_id": int64(1001), "change_amount": 1, "reason": "txn",
		}); err != nil {
			return err
		}
		if err := biz.WalletDeductTx(ctx, database, 1001, 3, "RIDE", 9, "txn"); err != nil {
			return err
		}
		return fmt.Errorf("inject fail")
	})
	if err == nil {
		t.Fatal("事务应失败")
	}
	assertWallet(t, database, 1001, 20, 0)
	user, err := database.FindOne("sys_user", bson.M{"user_id": int64(1001)})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(user, "nick_name") == "txn" {
		t.Fatal("SetCtx 写入未被回滚")
	}
	n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(1001)})
	if n != 0 {
		t.Fatalf("InsertAutoCtx 写入未回滚: %d", n)
	}

	err = database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, _, err := biz.WalletRechargeTx(ctx, database, 1001, 5, "WECHAT"); err != nil {
			return err
		}
		return fmt.Errorf("inject fail")
	})
	if err == nil {
		t.Fatal("充值事务应失败")
	}
	assertWallet(t, database, 1001, 20, 0)

	err = database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, err := database.Set("sys_user", bson.M{"user_id": int64(1001)}, bson.M{"nick_name": "outside"}); err != nil {
			return err
		}
		if _, err := database.InsertAuto("ev_credit_log", "id", bson.M{
			"user_id": int64(1001), "change_amount": 1, "reason": "outside",
		}); err != nil {
			return err
		}
		return fmt.Errorf("inject fail")
	})
	if err == nil {
		t.Fatal("反例事务应失败")
	}
	user, err = database.FindOne("sys_user", bson.M{"user_id": int64(1001)})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(user, "nick_name") != "outside" {
		t.Fatal("误用旧 Set 时应能发现写入落在事务外")
	}
	n, _ = database.Count("ev_credit_log", bson.M{"reason": "outside"})
	if n != 1 {
		t.Fatal("误用旧 InsertAuto 时应能发现写入落在事务外")
	}

	err = database.WithTxn(func(ctx mongo.SessionContext) error {
		if err := biz.WalletDeduct(database, 1001, 2, "RIDE", 11, "legacy-deduct"); err != nil {
			return err
		}
		return fmt.Errorf("inject fail")
	})
	if err == nil {
		t.Fatal("误用旧 WalletDeduct 的外层事务应失败")
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1001)})
	if biz.SubFen(user, "wallet", "balance") == 2000 {
		t.Fatal("误用旧 WalletDeduct 时应能发现扣款落在外层事务外")
	}
	n, _ = database.Count("ev_wallet_txn", bson.M{"remark": "legacy-deduct"})
	if n != 1 {
		t.Fatal("误用旧 WalletDeduct 时应能发现流水落在外层事务外")
	}

	if _, err := database.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(1001)}, bson.M{"$set": bson.M{"wallet.balance": int64(2000)}}); err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_wallet_txn").DeleteMany(ctx, bson.M{"user_id": int64(1001)})

	err = database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, _, err := biz.WalletRecharge(database, 1001, 4, "WECHAT"); err != nil {
			return err
		}
		return fmt.Errorf("inject fail")
	})
	if err == nil {
		t.Fatal("误用旧 WalletRecharge 的外层事务应失败")
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1001)})
	if biz.SubFen(user, "wallet", "balance") == 2000 {
		t.Fatal("误用旧 WalletRecharge 时应能发现充值落在外层事务外")
	}
	n, _ = database.Count("ev_wallet_txn", bson.M{"user_id": int64(1001), "txn_type": 1})
	if n != 1 {
		t.Fatal("误用旧 WalletRecharge 时应能发现流水落在外层事务外")
	}
}

func assertWallet(t *testing.T, database *store.DB, uid int64, balance float64, txns int64) {
	t.Helper()
	user, err := database.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		t.Fatal(err)
	}
	if biz.SubYuan(user, "wallet", "balance") != balance {
		t.Fatalf("余额=%v 期望 %v", biz.SubYuan(user, "wallet", "balance"), balance)
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": uid})
	if n != txns {
		t.Fatalf("流水条数=%d 期望 %d", n, txns)
	}
}

func TestMigratePrecheckReadOnly(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001",
		"wallet":   bson.M{"balance": 10.0},
		"realname": bson.M{"status": 1, "id_number": "ID1", "student_no": "S1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("legacy_ev_wallet").InsertOne(ctx, bson.M{"_id": int64(1), "user_id": int64(1), "balance": 10.0}); err != nil {
		t.Fatal(err)
	}
	beforeUser, _ := database.Count("sys_user", bson.M{})
	beforeLegacy, _ := database.Count("legacy_ev_wallet", bson.M{})
	beforeCols, err := database.MDB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := db.Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.ReplicaSetOK {
		t.Fatal("预检应确认副本集")
	}
	afterUser, _ := database.Count("sys_user", bson.M{})
	afterLegacy, _ := database.Count("legacy_ev_wallet", bson.M{})
	afterCols, _ := database.MDB.ListCollectionNames(ctx, bson.M{})
	if beforeUser != afterUser || beforeLegacy != afterLegacy {
		t.Fatal("只读预检改动了文档数")
	}
	if len(beforeCols) != len(afterCols) {
		t.Fatal("只读预检创建或删除了集合")
	}
	for _, name := range afterCols {
		if name == "ev_schema_migration" || name == "ev_migrate_anomaly" {
			t.Fatal("只读预检写入了迁移进度集合")
		}
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubFloat(user, "wallet", "balance") != 10 {
		t.Fatal("只读预检改动了余额")
	}
}

func TestCheckRefsUsesSessionContext(t *testing.T) {
	database := testdb.Open(t)
	err := database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, err := database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "code": "S", "name": "示例学校"}); err != nil {
			return err
		}
		if _, err := database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "school_id": int64(1), "name": "示例校区"}); err != nil {
			return err
		}
		if err := database.InsertCtx(ctx, "sys_user", bson.M{
			"_id": int64(2002), "user_id": int64(2002), "phonenumber": "13900002002",
			"school_id": int64(1), "campus_id": int64(1),
			"wallet": bson.M{"balance": 1.0},
		}); err != nil {
			return err
		}
		if err := database.CheckRefs(ctx, "ev_wallet_txn", bson.M{"user_id": int64(2002)}); err != nil {
			return fmt.Errorf("同一 session 应看见本事务尚未提交的用户: %w", err)
		}
		if err := database.CheckRefs(database.Ctx(), "ev_wallet_txn", bson.M{"user_id": int64(2002)}); err == nil {
			return fmt.Errorf("事务外 context 不应看见未提交用户")
		}
		if err := database.InsertCtx(ctx, "ev_station", bson.M{
			"_id": int64(3001), "station_id": int64(3001), "campus_id": int64(1),
			"piles": []bson.M{{"pile_id": int64(3101), "pile_state": 1, "rate": 1, "voltage": 1}},
		}); err != nil {
			return err
		}
		if err := database.InsertCtx(ctx, "ev_vehicle", bson.M{
			"_id": int64(4001), "car_id": int64(4001), "campus_id": int64(1),
			"license_tag": "TEST001", "plate_nature": 1,
		}); err != nil {
			return err
		}
		charge := bson.M{
			"user_id": int64(2002), "car_id": int64(4001), "station_id": int64(3001),
			"pile_id": int64(3101), "order_type": 1, "order_no": "C1",
		}
		if err := database.CheckRefs(ctx, "ev_charging_order", charge); err != nil {
			return fmt.Errorf("同一 session 应看见未提交站点上的嵌入桩: %w", err)
		}
		if err := database.CheckRefs(database.Ctx(), "ev_charging_order", charge); err == nil {
			return fmt.Errorf("事务外 context 不应看见未提交站点桩")
		}

		if err := database.InsertCtx(ctx, "ev_maintenance_station", bson.M{
			"_id": int64(5001), "id": int64(5001),
			"plans": []bson.M{{"id": int64(5101), "plan_name": "示例方案"}},
		}); err != nil {
			return err
		}
		appoint := bson.M{
			"user_id": int64(2002), "car_id": int64(4001), "station_id": int64(5001), "plan_id": int64(5101),
		}
		if err := database.CheckRefs(ctx, "ev_maintenance_appointment", appoint); err != nil {
			return fmt.Errorf("同一 session 应看见未提交服务站上的方案: %w", err)
		}
		if err := database.CheckRefs(database.Ctx(), "ev_maintenance_appointment", appoint); err == nil {
			return fmt.Errorf("事务外 context 不应看见未提交维保方案")
		}

		if err := database.InsertCtx(ctx, "ev_ride_order", bson.M{
			"_id": int64(6001), "ride_id": int64(6001), "user_id": int64(2002),
			"car_id": int64(4001), "campus_id": int64(1), "status": 1,
		}); err != nil {
			return err
		}
		lock := bson.M{"order_id": int64(6001), "order_type": "ride", "user_id": int64(2002), "vehicle_id": int64(4001)}
		if err := database.CheckRefs(ctx, "ev_order_lock", lock); err != nil {
			return fmt.Errorf("同一 session 应看见未提交骑行单: %w", err)
		}
		if err := database.CheckRefs(database.Ctx(), "ev_order_lock", lock); err == nil {
			return fmt.Errorf("事务外 context 不应看见未提交骑行单")
		}
		fault := bson.M{"user_id": int64(2002), "car_id": int64(4001), "order_id": int64(6001)}
		if err := database.CheckRefs(ctx, "ev_fault_report", fault); err != nil {
			return fmt.Errorf("同一 session 应看见未提交订单以供故障申报引用: %w", err)
		}
		if err := database.CheckRefs(database.Ctx(), "ev_fault_report", fault); err == nil {
			return fmt.Errorf("事务外 context 不应看见未提交订单")
		}

		if err := database.InsertCtx(ctx, "ev_wallet_txn", bson.M{
			"_id": int64(9001), "id": int64(9001), "txn_no": "T1", "user_id": int64(2002),
			"txn_type": 1, "amount": 1.0,
		}); err != nil {
			return err
		}
		if _, err := database.SetCtx(ctx, "ev_wallet_txn", bson.M{"id": int64(9001)}, bson.M{"user_id": int64(2002)}); err != nil {
			return err
		}
		if _, err := database.DeleteOneCtx(ctx, "sys_user", bson.M{"user_id": int64(2002)}); err == nil {
			return fmt.Errorf("仍被本事务流水引用的用户不能删除")
		}
		return fmt.Errorf("rollback")
	})
	if err == nil || err.Error() != "rollback" {
		t.Fatalf("期望回滚，得到 %v", err)
	}
	n, _ := database.Count("sys_user", bson.M{"user_id": int64(2002)})
	if n != 0 {
		t.Fatal("回滚后用户仍在")
	}

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := database.CheckRefs(cancelCtx, "ev_wallet_txn", bson.M{"user_id": int64(1)}); err == nil {
		t.Fatal("取消的 ctx 应传到引用检查")
	}
	if err := database.CheckRefs(cancelCtx, "ev_charging_order", bson.M{
		"user_id": int64(1), "car_id": int64(1), "station_id": int64(1), "pile_id": int64(1),
	}); err == nil {
		t.Fatal("取消的 ctx 应传到站桩特殊查询")
	}
	if err := database.CheckRefs(cancelCtx, "ev_maintenance_appointment", bson.M{
		"user_id": int64(1), "car_id": int64(1), "station_id": int64(1), "plan_id": int64(1),
	}); err == nil {
		t.Fatal("取消的 ctx 应传到维保方案特殊查询")
	}
}
