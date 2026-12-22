package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/config"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func TestStartupDoesNotMutateData(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	mongoURI, redisAddr, redisDB := testdb.Env()
	opts := db.Options{MongoURI: mongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := db.Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := db.Seed(database); err != nil {
		t.Fatal(err)
	}
	baits := plantBackfillBaits(t, database)

	beforeBiz := snapshotBusiness(t, database)
	beforeMeta := snapshotMeta(t, database)

	startAndWaitWeather(t, database, mongoURI, redisAddr, redisDB)
	assertBaitsUnchanged(t, database, baits)
	afterFirstBiz := snapshotBusiness(t, database)
	afterFirstMeta := snapshotMeta(t, database)
	if beforeBiz != afterFirstBiz {
		t.Fatal("首次启动改动了天气同步以外的业务数据")
	}
	if beforeMeta != afterFirstMeta {
		t.Fatal("首次启动改动了集合、索引或模式标记")
	}

	startAndWaitWeather(t, database, mongoURI, redisAddr, redisDB)
	assertBaitsUnchanged(t, database, baits)
	afterSecondBiz := snapshotBusiness(t, database)
	afterSecondMeta := snapshotMeta(t, database)
	if afterFirstBiz != afterSecondBiz {
		t.Fatal("第二次启动改动了天气同步以外的业务数据")
	}
	if afterFirstMeta != afterSecondMeta {
		t.Fatal("第二次启动改动了集合、索引或模式标记")
	}

	empty := testdb.Open(t)
	if _, err := OpenForServe(serveCfg(empty.MDB.Name(), mongoURI, redisAddr, redisDB)); err == nil {
		t.Fatal("版本不足时应拒绝启动")
	}

	bad := testdb.Open(t)
	if _, err := bad.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "schema_version", "k": "schema_version", "v": "not-a-version"}); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenForServe(serveCfg(bad.MDB.Name(), mongoURI, redisAddr, redisDB)); err == nil {
		t.Fatal("非法版本应在监听前拒绝")
	}

	old := testdb.Open(t)
	if _, err := old.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "schema_version", "k": "schema_version", "v": "v5_schema"}); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenForServe(serveCfg(old.MDB.Name(), mongoURI, redisAddr, redisDB)); err == nil {
		t.Fatal("旧版本应在监听前拒绝")
	}
}

func serveCfg(dbName, mongoURI, redisAddr string, redisDB int) config.Config {
	return config.Config{
		MongoURI: mongoURI, MongoDB: dbName,
		RedisAddr: redisAddr, RedisDB: redisDB, JWTSecret: "test-secret-not-for-prod",
	}
}

type baitState struct {
	paidOrderID   int64
	paidQty       float64
	paidAmount    float64
	paidTotal     float64
	activeOrderID int64
	activeCarID   int64
	vehicleID     int64
	rideID        int64
	rideHasUser   bool
}

func plantBackfillBaits(t *testing.T, database *store.DB) baitState {
	t.Helper()
	paid, err := database.FindOne("ev_charging_order", bson.M{"order_type": 3, "charging_duration": bson.M{"$gt": 0}})
	if err != nil {
		paid, err = database.FindOne("ev_charging_order", bson.M{"order_type": 3})
	}
	if err != nil {
		t.Fatal("种子里应有已支付充电订单，不能用空库冒充启动检查")
	}
	paidID := store.Int64(paid, "order_id")
	if _, err := database.C("ev_charging_order").UpdateOne(context.Background(),
		bson.M{"order_id": paidID},
		bson.M{"$set": bson.M{"charged_quantity": 9.99, "payment_amount": int64(888), "total_amount": int64(888), "charging_duration": 40.0}},
	); err != nil {
		t.Fatal(err)
	}

	var activeID, activeCar int64
	active, err := database.FindOne("ev_charging_order", bson.M{"order_type": 1})
	if err != nil {
		t.Fatal("种子里应有进行中充电订单")
	}
	activeID = store.Int64(active, "order_id")
	activeCar = 999999
	if _, err := database.C("ev_charging_order").UpdateOne(context.Background(),
		bson.M{"order_id": activeID},
		bson.M{"$set": bson.M{"car_id": activeCar}},
	); err != nil {
		t.Fatal(err)
	}

	car, err := database.FindOne("ev_vehicle", bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	vehicleID := store.Int64(car, "car_id")
	if _, err := database.C("ev_vehicle").UpdateOne(context.Background(),
		bson.M{"car_id": vehicleID},
		bson.M{"$set": bson.M{"longitude": 0.0, "latitude": 0.0}},
	); err != nil {
		t.Fatal(err)
	}

	ride, err := database.FindOne("ev_ride_order", bson.M{})
	if err != nil {
		t.Fatal("种子里应有骑行订单")
	}
	rideID := store.Int64(ride, "ride_id")
	if _, err := database.C("ev_ride_order").UpdateOne(context.Background(),
		bson.M{"ride_id": rideID},
		bson.M{"$unset": bson.M{"user": ""}},
	); err != nil {
		t.Fatal(err)
	}

	return baitState{
		paidOrderID: paidID, paidQty: 9.99, paidAmount: 888, paidTotal: 888,
		activeOrderID: activeID, activeCarID: activeCar,
		vehicleID: vehicleID, rideID: rideID, rideHasUser: false,
	}
}

func assertBaitsUnchanged(t *testing.T, database *store.DB, bait baitState) {
	t.Helper()
	paid, err := database.FindOne("ev_charging_order", bson.M{"order_id": bait.paidOrderID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Float(paid, "charged_quantity") != bait.paidQty || store.Float(paid, "payment_amount") != bait.paidAmount || store.Float(paid, "total_amount") != bait.paidTotal {
		t.Fatal("启动回填改写了已支付充电订单金额")
	}
	active, err := database.FindOne("ev_charging_order", bson.M{"order_id": bait.activeOrderID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Int64(active, "car_id") != bait.activeCarID {
		t.Fatal("启动回填改写了进行中充电订单的车辆")
	}
	car, err := database.FindOne("ev_vehicle", bson.M{"car_id": bait.vehicleID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Float(car, "longitude") != 0 || store.Float(car, "latitude") != 0 {
		t.Fatal("启动回填改写了零坐标车辆")
	}
	ride, err := database.FindOne("ev_ride_order", bson.M{"ride_id": bait.rideID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Has(ride, "user") != bait.rideHasUser {
		t.Fatal("启动回填补写了骑行订单快照")
	}
}

func startAndWaitWeather(t *testing.T, database *store.DB, mongoURI, redisAddr string, redisDB int) {
	t.Helper()
	opened, err := OpenForServe(serveCfg(database.MDB.Name(), mongoURI, redisAddr, redisDB))
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux, err := AssembleMux(opened, serveCfg(database.MDB.Name(), mongoURI, redisAddr, redisDB))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	// 天气同步是启动后的正常业务写入，只允许改 ev_weather 及其计数器。
	// 必须等本轮同步结束，不能靠睡眠或上一次 Wait 已经返回。
	biz.StartWeatherSync(opened)
	if err := biz.WaitWeatherSync(20 * time.Second); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get("http://" + ln.Addr().String() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("healthz %d", resp.StatusCode)
	}
}

func snapshotBusiness(t *testing.T, database *store.DB) string {
	t.Helper()
	ctx := context.Background()
	names, err := database.MDB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	out := map[string]any{}
	for _, name := range names {
		if name == "ev_weather" {
			continue
		}
		filter := bson.M{}
		if name == "counters" {
			filter = bson.M{"_id": bson.M{"$ne": "ev_weather"}}
		}
		docs, err := database.Find(name, filter, bson.D{{Key: "_id", Value: 1}}, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = docs
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", raw)
}

func snapshotMeta(t *testing.T, database *store.DB) string {
	t.Helper()
	ctx := context.Background()
	names, err := database.MDB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	kept := make([]string, 0, len(names))
	out := map[string]any{}
	for _, name := range names {
		if name == "ev_weather" {
			continue
		}
		kept = append(kept, name)
		idxs, err := database.C(name).Indexes().List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var indexDocs []bson.M
		if err := idxs.All(ctx, &indexDocs); err != nil {
			t.Fatal(err)
		}
		sort.Slice(indexDocs, func(i, j int) bool {
			return store.Str(indexDocs[i], "name") < store.Str(indexDocs[j], "name")
		})
		out[name+"#indexes"] = indexDocs
		specs, err := database.MDB.ListCollectionSpecifications(ctx, bson.M{"name": name})
		if err != nil {
			t.Fatal(err)
		}
		if len(specs) == 1 {
			out[name+"#options"] = specs[0].Options
		}
	}
	out["#collections"] = kept
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", raw)
}
