package biz_test

import (
	"context"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func setupBizTxn(t *testing.T) *store.DB {
	t.Helper()
	database := testdb.Open(t)
	ctx := context.Background()
	opts := db.Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := db.Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	mustBizInsert(t, database, "ev_campus", bson.M{"_id": int64(1), "id": int64(1), "name": "校区", "school_id": int64(1)})
	mustBizInsert(t, database, "sys_user", bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001", "campus_id": int64(1),
		"wallet": bson.M{"balance": int64(100000)},
	})
	mustBizInsert(t, database, "sys_user", bson.M{
		"_id": int64(2), "user_id": int64(2), "phonenumber": "13900000002", "campus_id": int64(1),
		"wallet": bson.M{"balance": int64(100000)},
	})
	mustBizInsert(t, database, "ev_station", bson.M{
		"_id": int64(1), "station_id": int64(1), "station_name": "站点A", "campus_id": int64(1),
		"longitude": 119.3, "latitude": 26.1, "piles": []bson.M{
			{"pile_id": int64(1), "pile_state": 2, "station_id": int64(1)},
		},
	})
	mustBizInsert(t, database, "ev_vehicle", bson.M{
		"_id": int64(1), "car_id": int64(1), "car_name": "车1", "license_tag": "T1", "plate_nature": int64(1),
		"status": 2, "campus_id": int64(1), "monthly_rent_price": int64(1000),
	})
	return database
}

func mustBizInsert(t *testing.T, database *store.DB, coll string, doc bson.M) {
	t.Helper()
	if _, err := database.C(coll).InsertOne(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
}

func TestRideEndSucceedsWhenForeignLockHeld(t *testing.T) {
	database := setupBizTxn(t)
	now := time.Now()
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(1), "ride_id": int64(1), "ride_no": "R1", "user_id": int64(1), "car_id": int64(1),
		"campus_id": int64(1), "status": 1, "fee_mode": "BALANCE", "start_time": now.Add(-5 * time.Minute),
	})
	mustBizInsert(t, database, "ev_order_lock", bson.M{
		"_id": int64(9), "id": int64(9), "user_id": int64(2), "vehicle_id": int64(1),
		"order_type": "ride", "order_id": int64(99), "status": 1, "expire_at": now.Add(20 * time.Minute),
	})
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(99), "ride_id": int64(99), "ride_no": "R99", "user_id": int64(2), "car_id": int64(1),
		"campus_id": int64(1), "status": 2, "amount": int64(300),
	})
	if _, err := database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(0)}}); err != nil {
		t.Fatal(err)
	}
	st := bson.M{"station_id": int64(1), "station_name": "站点A", "longitude": 119.3, "latitude": 26.1}
	out, err := biz.EndRide(database, biz.RideEndInput{
		UID: 1, RideID: 1, StationID: 1, Station: st, Mins: 5, Dist: 1.25, FeeFen: 300,
	})
	if err != nil {
		t.Fatalf("他人锁占用时还车失败: %v", err)
	}
	if out.Status != 2 {
		t.Fatalf("余额不足应待支付, status=%d", out.Status)
	}
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if store.Int64(car, "status") != 1 {
		t.Fatalf("还车后车辆未释放: %v", car["status"])
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(1)})
	if ride["lock_anomaly"] != true {
		t.Fatalf("未标记 lock_anomaly: %v", ride["lock_anomaly"])
	}
	foreign, _ := database.FindOne("ev_order_lock", bson.M{"id": int64(9)})
	if store.Int64(foreign, "status") != 1 {
		t.Fatal("他人有效锁被改写")
	}
	n, _ := database.Count("ev_order_lock_anomaly", bson.M{"order_id": int64(1), "exist_lock_id": int64(9)})
	if n != 1 {
		t.Fatalf("异常记录=%d", n)
	}
}

func TestSwapRollbackCoversEachWrite(t *testing.T) {
	database := setupBizTxn(t)
	mustBizInsert(t, database, "ev_swap_cabinet", bson.M{"_id": int64(1), "id": int64(1), "name": "柜1", "campus_id": int64(1), "status": 1, "station_id": int64(1)})
	mustBizInsert(t, database, "ev_battery", bson.M{"_id": int64(1), "battery_id": int64(1), "battery_no": "B1", "vehicle_id": int64(1), "status": 2, "soc": 30, "health": 90, "capacity": 1.5})
	mustBizInsert(t, database, "ev_battery", bson.M{"_id": int64(2), "battery_id": int64(2), "battery_no": "B2", "cabinet_id": int64(1), "status": 1, "soc": 90, "health": 90, "capacity": 1.5, "vehicle_id": nil})
	if _, err := database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1, "plate_nature": int64(2), "owner_user_id": int64(1)}}); err != nil {
		t.Fatal(err)
	}
	biz.SetTxnFailpoint("swap_new")
	_, err := biz.PerformSwap(database, 1, 1, 1)
	biz.SetTxnFailpoint("")
	if err == nil {
		t.Fatal("换电注错仍成功")
	}
	neu, _ := database.FindOne("ev_battery", bson.M{"battery_id": int64(2)})
	if store.Int64(neu, "status") != 1 || store.Has(neu, "vehicle_id") && store.Int64(neu, "vehicle_id") != 0 {
		t.Fatalf("新电池未回滚: %v", neu)
	}
	n, _ := database.Count("ev_battery_swap", bson.M{})
	if n != 0 {
		t.Fatal("换电失败留下记录")
	}
}

func TestPassBuyRollback(t *testing.T) {
	database := setupBizTxn(t)
	mustBizInsert(t, database, "ev_pass_product", bson.M{"_id": int64(1), "id": int64(1), "name": "次卡", "count": 5, "valid_days": 30, "price": int64(990), "active": 1})
	before, _ := biz.WalletBalanceFen(database, 1)
	biz.SetTxnFailpoint("pass_insert")
	_, err := biz.BuyPass(database, 1, 1, 1)
	biz.SetTxnFailpoint("")
	if err == nil {
		t.Fatal("购卡注错仍成功")
	}
	n, _ := database.Count("ev_user_pass", bson.M{"user_id": int64(1)})
	if n != 0 {
		t.Fatal("购卡失败留下卡")
	}
	after, _ := biz.WalletBalanceFen(database, 1)
	if after != before {
		t.Fatal("购卡失败扣了余额")
	}
}

func TestRentRollback(t *testing.T) {
	database := setupBizTxn(t)
	if _, err := database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1}}); err != nil {
		t.Fatal(err)
	}
	biz.SetTxnFailpoint("rent_vehicle")
	_, err := biz.RentMonthly(database, biz.RentInput{UID: 1, VehicleID: 1, Months: 1})
	biz.SetTxnFailpoint("")
	if err == nil {
		t.Fatal("月租注错仍成功")
	}
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if store.Has(car, "rent_user_id") && store.Int64(car, "rent_user_id") != 0 {
		t.Fatalf("月租失败仍占用: %v", car["rent_user_id"])
	}
}

func TestMaintPayIdempotent(t *testing.T) {
	database := setupBizTxn(t)
	mustBizInsert(t, database, "ev_maintenance_appointment", bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(1), "car_id": int64(1), "status": 2, "total_price": int64(100),
	})
	before, _ := biz.WalletBalanceFen(database, 1)
	if _, err := biz.PayMaint(database, 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := biz.PayMaint(database, 1, 1); err == nil {
		t.Fatal("重复维保支付应失败")
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"idempotency_key": "MAINT:1"})
	if n != 1 {
		t.Fatalf("维保流水=%d", n)
	}
	after, _ := biz.WalletBalanceFen(database, 1)
	if after != before-100 {
		t.Fatalf("维保扣款异常 before=%d after=%d", before, after)
	}
}

func TestExpiredLockReleasedBeforeInsert(t *testing.T) {
	database := setupBizTxn(t)
	now := time.Now()
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(1), "ride_id": int64(1), "ride_no": "R1", "user_id": int64(1), "car_id": int64(1),
		"campus_id": int64(1), "status": 1, "fee_mode": "BALANCE", "start_time": now.Add(-5 * time.Minute),
	})
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(50), "ride_id": int64(50), "ride_no": "R50", "user_id": int64(2), "car_id": int64(1),
		"campus_id": int64(1), "status": 2, "amount": int64(300),
	})
	mustBizInsert(t, database, "ev_order_lock", bson.M{
		"_id": int64(8), "id": int64(8), "user_id": int64(2), "vehicle_id": int64(1),
		"order_type": "ride", "order_id": int64(50), "status": 1, "expire_at": now.Add(-time.Minute),
	})
	if _, err := database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(0)}}); err != nil {
		t.Fatal(err)
	}
	st := bson.M{"station_id": int64(1), "station_name": "站点A", "longitude": 119.3, "latitude": 26.1}
	out, err := biz.EndRide(database, biz.RideEndInput{
		UID: 1, RideID: 1, StationID: 1, Station: st, Mins: 5, Dist: 1.25, FeeFen: 300,
	})
	if err != nil {
		t.Fatalf("过期锁未释放导致还车失败: %v", err)
	}
	if out.Status != 2 {
		t.Fatalf("余额不足应待支付, status=%d", out.Status)
	}
	old, _ := database.FindOne("ev_order_lock", bson.M{"id": int64(8)})
	if store.Int64(old, "status") != 0 {
		t.Fatalf("过期锁仍占用: %v", old["status"])
	}
	cancelled, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(50)})
	if store.Int64(cancelled, "status") != 4 {
		t.Fatalf("过期锁自己的待支付单未取消: %v", cancelled["status"])
	}
	n, _ := database.Count("ev_order_lock", bson.M{"vehicle_id": int64(1), "status": 1, "order_id": int64(1)})
	if n != 1 {
		t.Fatalf("新待支付锁未插入: %d", n)
	}
}

func TestChargeStopSucceedsWhenForeignLockHeld(t *testing.T) {
	database := setupBizTxn(t)
	now := time.Now()
	if _, err := database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 3}}); err != nil {
		t.Fatal(err)
	}
	mustBizInsert(t, database, "ev_charging_order", bson.M{
		"_id": int64(31), "order_id": int64(31), "order_no": "C31", "user_id": int64(1), "car_id": int64(1),
		"station_id": int64(1), "pile_id": int64(1), "order_type": 1, "begin_time": now.Add(-10 * time.Minute),
	})
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(99), "ride_id": int64(99), "ride_no": "R99", "user_id": int64(2), "car_id": int64(1),
		"campus_id": int64(1), "status": 2, "amount": int64(300),
	})
	mustBizInsert(t, database, "ev_order_lock", bson.M{
		"_id": int64(9), "id": int64(9), "user_id": int64(2), "vehicle_id": int64(1),
		"order_type": "ride", "order_id": int64(99), "status": 1, "expire_at": now.Add(20 * time.Minute),
	})
	if err := biz.EndCharging(database, biz.ChargeEndInput{
		UID: 1, OrderID: 31, PileID: 1, CarID: 1, Qty: 0.1, Mins: 10, ElecFen: 12, SvcFen: 2, TotalFen: 14,
	}); err != nil {
		t.Fatalf("他人锁占用时停充失败: %v", err)
	}
	order, _ := database.FindOne("ev_charging_order", bson.M{"order_id": int64(31)})
	if store.Int64(order, "order_type") != 2 {
		t.Fatalf("停充后订单仍为 %v", order["order_type"])
	}
	if order["lock_anomaly"] != true {
		t.Fatalf("未标记 lock_anomaly: %v", order["lock_anomaly"])
	}
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if store.Int64(car, "status") != 1 {
		t.Fatalf("停充后车辆未释放: %v", car["status"])
	}
	_, pile, err := store.FindPile(database, 1)
	if err != nil || store.Int64(pile, "pile_state") != 3 {
		t.Fatalf("停充后桩未释放: %v %v", err, pile)
	}
	foreign, _ := database.FindOne("ev_order_lock", bson.M{"id": int64(9)})
	if store.Int64(foreign, "status") != 1 {
		t.Fatal("他人有效锁被改写")
	}
	n, _ := database.Count("ev_order_lock_anomaly", bson.M{"order_type": "charging", "order_id": int64(31), "exist_lock_id": int64(9)})
	if n != 1 {
		t.Fatalf("异常记录=%d", n)
	}
}

func TestLockAnomalyOrderCancelledAfterPayWindow(t *testing.T) {
	database := setupBizTxn(t)
	old := time.Now().Add(-time.Duration(biz.PayLockMinutes()+1) * time.Minute)
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(41), "ride_id": int64(41), "ride_no": "R41", "user_id": int64(1), "car_id": int64(1),
		"campus_id": int64(1), "status": 2, "amount": int64(300), "lock_anomaly": true, "end_time": old,
	})
	if err := biz.ReleaseExpiredLocks(database); err != nil {
		t.Fatal(err)
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(41)})
	if store.Int64(ride, "status") != 4 {
		t.Fatalf("超时异常单未取消: %v", ride["status"])
	}
}

func TestHistoricalPendingOrderNotCancelled(t *testing.T) {
	database := setupBizTxn(t)
	old := time.Now().Add(-time.Duration(biz.PayLockMinutes()+1) * time.Minute)
	mustBizInsert(t, database, "ev_ride_order", bson.M{
		"_id": int64(42), "ride_id": int64(42), "ride_no": "R42", "user_id": int64(1), "car_id": int64(1),
		"campus_id": int64(1), "status": 2, "amount": int64(300), "end_time": old,
	})
	if err := biz.ReleaseExpiredLocks(database); err != nil {
		t.Fatal(err)
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(42)})
	if store.Int64(ride, "status") != 2 {
		t.Fatalf("无标记历史待支付单被取消: %v", ride["status"])
	}
}

func TestRedisUnlockChecksToken(t *testing.T) {
	database := testdb.Open(t)
	unlockA, ok := database.VehicleLock(7, 200*time.Millisecond)
	if !ok {
		t.Fatal("第一次短锁失败")
	}
	time.Sleep(350 * time.Millisecond)
	unlockB, ok := database.VehicleLock(7, 3*time.Second)
	if !ok {
		t.Fatal("过期后重取短锁失败")
	}
	unlockA()
	key := database.RedisKey("lock:vehicle:7")
	got, err := database.Redis.Get(context.Background(), key).Result()
	if err != nil || got == "" {
		t.Fatalf("旧请求释放删掉了新锁: %v %q", err, got)
	}
	unlockB()
	if n, _ := database.Redis.Exists(context.Background(), key).Result(); n != 0 {
		t.Fatal("持有者释放后短锁仍在")
	}
}
