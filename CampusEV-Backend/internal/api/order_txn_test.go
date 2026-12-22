package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/api"
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

type txnEnv struct {
	mux      *http.ServeMux
	token    map[int64]string
	database *store.DB
}

func setupTxnAPI(t *testing.T) *txnEnv {
	t.Helper()
	database := testdb.Open(t)
	ctx := context.Background()
	opts := db.Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := db.Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	mustInsert(t, database, "ev_campus", bson.M{"_id": int64(1), "id": int64(1), "name": "校区", "school_id": int64(1)})
	mustInsert(t, database, "ev_school", bson.M{"_id": int64(1), "id": int64(1), "name": "学校"})
	for _, uid := range []int64{1, 2} {
		mustInsert(t, database, "sys_user", bson.M{
			"_id": uid, "user_id": uid, "phonenumber": fmt.Sprintf("1390000000%d", uid), "user_name": fmt.Sprintf("u%d", uid),
			"nick_name": fmt.Sprintf("用户%d", uid), "campus_id": int64(1), "school_id": int64(1),
			"campus":   bson.M{"id": int64(1), "name": "校区"},
			"wallet":   bson.M{"balance": int64(100000)},
			"realname": bson.M{"status": 1},
			"credit":   bson.M{"score": 100},
		})
	}
	mustInsert(t, database, "ev_station", bson.M{
		"_id": int64(1), "station_id": int64(1), "station_name": "站点A", "campus_id": int64(1),
		"longitude": 119.3, "latitude": 26.1, "electricity_price": biz.DecimalFromFloat(1.20), "status": "0",
		"piles": []bson.M{
			{"pile_id": int64(1), "pile_name": "1号桩", "pile_no": "P1", "pile_state": 3, "rate": 1, "capacity": 0.48, "station_id": int64(1)},
			{"pile_id": int64(2), "pile_name": "2号桩", "pile_no": "P2", "pile_state": 3, "rate": 1, "capacity": 0.48, "station_id": int64(1)},
		},
	})
	for _, carID := range []int64{1, 2, 3} {
		mustInsert(t, database, "ev_vehicle", bson.M{
			"_id": carID, "car_id": carID, "car_name": fmt.Sprintf("车%d", carID), "license_tag": fmt.Sprintf("T%d", carID),
			"plate_nature": int64(1), "status": 1, "campus_id": int64(1), "current_station_id": int64(1),
			"battery_capacity": 1.5, "monthly_rent_price": int64(60000),
			"station": bson.M{"station_id": int64(1), "station_name": "站点A"},
		})
	}
	tokens := map[int64]string{}
	for _, uid := range []int64{1, 2} {
		tok, err := auth.IssueToken("test-secret", uid)
		if err != nil {
			t.Fatal(err)
		}
		tokens[uid] = tok
	}
	mux := http.NewServeMux()
	api.Register(mux, &api.API{DB: database, JWTSecret: "test-secret"})
	return &txnEnv{mux: mux, token: tokens, database: database}
}

func mustInsert(t *testing.T, database *store.DB, coll string, doc bson.M) {
	t.Helper()
	if _, err := database.C(coll).InsertOne(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
}

func postJSON(t *testing.T, mux *http.ServeMux, token, path string, body any) map[string]any {
	t.Helper()
	return doJSON(t, mux, token, http.MethodPost, path, body)
}

func putJSON(t *testing.T, mux *http.ServeMux, token, path string, body any) map[string]any {
	t.Helper()
	return doJSON(t, mux, token, http.MethodPut, path, body)
}

func doJSON(t *testing.T, mux *http.ServeMux, token, method, path string, body any) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s JSON: %v body=%s", path, err, rec.Body.String())
	}
	return out
}

func codeOf(body map[string]any) float64 {
	return asFloat(body["code"])
}

func startRideHTTP(t *testing.T, env *txnEnv, uid, carID int64) int64 {
	t.Helper()
	body := postJSON(t, env.mux, env.token[uid], "/dev-api/ride/start", map[string]any{"carId": carID, "stationId": 1})
	if codeOf(body) != 200 {
		t.Fatalf("开锁失败: %v", body)
	}
	data := body["data"].(map[string]any)
	return int64(asFloat(data["rideId"]))
}

func walletFen(t *testing.T, database *store.DB, uid int64) int64 {
	t.Helper()
	doc, err := database.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		t.Fatal(err)
	}
	return biz.SubFen(doc, "wallet", "balance")
}

func TestPayConcurrentIdempotent(t *testing.T) {
	env := setupTxnAPI(t)
	rideID := startRideHTTP(t, env, 1, 1)
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": rideID}, bson.M{"$set": bson.M{
		"status": 2, "amount": int64(300), "end_time": time.Now(),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1}}); err != nil {
		t.Fatal(err)
	}
	before := walletFen(t, env.database, 1)
	var wg sync.WaitGroup
	codes := make([]float64, 8)
	wg.Add(8)
	for i := 0; i < 8; i++ {
		go func(i int) {
			defer wg.Done()
			codes[i] = codeOf(postJSON(t, env.mux, env.token[1], "/dev-api/ride/pay", map[string]any{"rideId": rideID}))
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		}
	}
	if ok < 1 {
		t.Fatalf("并发支付无一成功: %v", codes)
	}
	ride, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": rideID})
	if store.Int64(ride, "status") != 3 {
		t.Fatalf("支付后状态=%v", ride["status"])
	}
	n, _ := env.database.Count("ev_wallet_txn", bson.M{"idempotency_key": fmt.Sprintf("RIDE:%d", rideID)})
	if n != 1 {
		t.Fatalf("流水条数=%d", n)
	}
	if walletFen(t, env.database, 1) != before-300 {
		t.Fatalf("余额扣了多次: before=%d after=%d", before, walletFen(t, env.database, 1))
	}

	mustInsert(t, env.database, "ev_charging_order", bson.M{
		"_id": int64(80), "order_id": int64(80), "order_no": "C80", "user_id": int64(1), "car_id": int64(2),
		"station_id": int64(1), "pile_id": int64(1), "order_type": 2, "total_amount": int64(210),
	})
	before = walletFen(t, env.database, 1)
	wg.Add(6)
	ccodes := make([]float64, 6)
	for i := 0; i < 6; i++ {
		go func(i int) {
			defer wg.Done()
			ccodes[i] = codeOf(putJSON(t, env.mux, env.token[1], "/dev-api/bs-smart-charger/orders/payment", map[string]any{"chargingOrdersId": 80}))
		}(i)
	}
	wg.Wait()
	n, _ = env.database.Count("ev_wallet_txn", bson.M{"idempotency_key": "CHARGING:80"})
	if n != 1 {
		t.Fatalf("充电并发流水=%d codes=%v", n, ccodes)
	}
	if walletFen(t, env.database, 1) != before-210 {
		t.Fatalf("充电并发超扣")
	}

	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(2)}, bson.M{"$set": bson.M{"wallet.balance": int64(300)}}); err != nil {
		t.Fatal(err)
	}
	mustInsert(t, env.database, "ev_ride_order", bson.M{"_id": int64(201), "ride_id": int64(201), "ride_no": "R201", "user_id": int64(2), "car_id": int64(2), "campus_id": int64(1), "status": 2, "amount": int64(300)})
	mustInsert(t, env.database, "ev_ride_order", bson.M{"_id": int64(202), "ride_id": int64(202), "ride_no": "R202", "user_id": int64(2), "car_id": int64(3), "campus_id": int64(1), "status": 2, "amount": int64(300)})
	wg.Add(2)
	var a, b float64
	go func() {
		defer wg.Done()
		a = codeOf(postJSON(t, env.mux, env.token[2], "/dev-api/ride/pay", map[string]any{"rideId": 201}))
	}()
	go func() {
		defer wg.Done()
		b = codeOf(postJSON(t, env.mux, env.token[2], "/dev-api/ride/pay", map[string]any{"rideId": 202}))
	}()
	wg.Wait()
	paid := 0
	for _, id := range []int64{201, 202} {
		doc, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": id})
		if store.Int64(doc, "status") == 3 {
			paid++
		}
	}
	if paid != 1 {
		t.Fatalf("最后余额应只够一单 paid=%d a=%v b=%v bal=%d", paid, a, b, walletFen(t, env.database, 2))
	}
}

func TestPayRollbackCoversEachWrite(t *testing.T) {
	env := setupTxnAPI(t)
	mustInsert(t, env.database, "ev_ride_order", bson.M{
		"_id": int64(11), "ride_id": int64(11), "ride_no": "R11", "user_id": int64(1), "car_id": int64(1), "campus_id": int64(1),
		"status": 2, "amount": int64(300),
	})
	before := walletFen(t, env.database, 1)
	for _, step := range []string{"pay_order", "wallet_balance", "wallet_txn"} {
		biz.SetTxnFailpoint(step)
		body := postJSON(t, env.mux, env.token[1], "/dev-api/ride/pay", map[string]any{"rideId": 11})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("注错 %s 仍成功", step)
		}
		ride, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": int64(11)})
		if store.Int64(ride, "status") != 2 {
			t.Fatalf("注错 %s 后订单状态=%v", step, ride["status"])
		}
		if walletFen(t, env.database, 1) != before {
			t.Fatalf("注错 %s 后余额变化", step)
		}
		n, _ := env.database.Count("ev_wallet_txn", bson.M{"user_id": int64(1), "ref_id": int64(11)})
		if n != 0 {
			t.Fatalf("注错 %s 留下流水", step)
		}
	}
	mustInsert(t, env.database, "ev_charging_order", bson.M{
		"_id": int64(12), "order_id": int64(12), "order_no": "C12", "user_id": int64(1), "car_id": int64(1),
		"station_id": int64(1), "pile_id": int64(1), "order_type": 2, "total_amount": int64(210),
	})
	for _, step := range []string{"pay_order", "wallet_balance", "wallet_txn"} {
		biz.SetTxnFailpoint(step)
		body := putJSON(t, env.mux, env.token[1], "/dev-api/bs-smart-charger/orders/payment", map[string]any{"chargingOrdersId": 12})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("充电注错 %s 仍成功", step)
		}
		order, _ := env.database.FindOne("ev_charging_order", bson.M{"order_id": int64(12)})
		if store.Int64(order, "order_type") != 2 {
			t.Fatalf("充电注错 %s 后状态=%v", step, order["order_type"])
		}
		if walletFen(t, env.database, 1) != before {
			t.Fatalf("充电注错 %s 后余额变化", step)
		}
	}
}

func TestDuplicateKeyConfirmedOutsideTxn(t *testing.T) {
	env := setupTxnAPI(t)
	mustInsert(t, env.database, "ev_ride_order", bson.M{
		"_id": int64(21), "ride_id": int64(21), "ride_no": "R21", "user_id": int64(1), "car_id": int64(1), "campus_id": int64(1),
		"status": 2, "amount": int64(300),
	})
	mustInsert(t, env.database, "ev_wallet_txn", bson.M{
		"_id": int64(21), "id": int64(21), "txn_no": "WD21", "user_id": int64(1), "txn_type": 2,
		"amount": int64(-300), "ref_type": "RIDE", "ref_id": int64(21), "idempotency_key": "RIDE:21",
	})
	before := walletFen(t, env.database, 1)
	if err := biz.PayRide(env.database, 1, 21); err == nil {
		t.Fatal("缺已支付状态时不得因重复键确认成功")
	}
	ride, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": int64(21)})
	if store.Int64(ride, "status") != 2 {
		t.Fatal("冲突后订单被改成已支付")
	}
	if walletFen(t, env.database, 1) != before {
		t.Fatal("冲突后余额被扣")
	}

	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": int64(21)}, bson.M{"$set": bson.M{"status": 3}}); err != nil {
		t.Fatal(err)
	}
	if err := biz.PayRide(env.database, 1, 21); err != nil {
		t.Fatalf("已支付且流水匹配应确认成功: %v", err)
	}

	mustInsert(t, env.database, "ev_ride_order", bson.M{
		"_id": int64(22), "ride_id": int64(22), "ride_no": "R22", "user_id": int64(1), "car_id": int64(1), "campus_id": int64(1),
		"status": 3, "amount": int64(300),
	})
	mustInsert(t, env.database, "ev_wallet_txn", bson.M{
		"_id": int64(22), "id": int64(22), "txn_no": "WD22", "user_id": int64(2), "txn_type": 2,
		"amount": int64(-300), "ref_type": "RIDE", "ref_id": int64(22), "idempotency_key": "RIDE:22",
	})
	if err := biz.PayRide(env.database, 1, 22); err == nil {
		t.Fatal("错用户流水不得确认成功")
	}
	mustInsert(t, env.database, "ev_ride_order", bson.M{
		"_id": int64(23), "ride_id": int64(23), "ride_no": "R23", "user_id": int64(1), "car_id": int64(1), "campus_id": int64(1),
		"status": 3, "amount": int64(300),
	})
	mustInsert(t, env.database, "ev_wallet_txn", bson.M{
		"_id": int64(23), "id": int64(23), "txn_no": "WD23", "user_id": int64(1), "txn_type": 2,
		"amount": int64(-100), "ref_type": "RIDE", "ref_id": int64(23), "idempotency_key": "RIDE:23",
	})
	if err := biz.PayRide(env.database, 1, 23); err == nil {
		t.Fatal("错金额流水不得确认成功")
	}
}

func TestRideEndAndChargeStopRollback(t *testing.T) {
	env := setupTxnAPI(t)
	rideID := startRideHTTP(t, env, 1, 1)
	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(0)}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"ride_end_order", "ride_end_settle", "ride_end_vehicle", "lock_insert"} {
		biz.SetTxnFailpoint(step)
		body := postJSON(t, env.mux, env.token[1], "/dev-api/ride/end", map[string]any{"rideId": rideID, "stationId": 1})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("还车注错 %s 仍成功", step)
		}
		ride, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": rideID})
		if store.Int64(ride, "status") != 1 {
			t.Fatalf("还车注错 %s 后订单=%v", step, ride["status"])
		}
		car, _ := env.database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
		if store.Int64(car, "status") != 2 {
			t.Fatalf("还车注错 %s 后车辆=%v", step, car["status"])
		}
		n, _ := env.database.Count("ev_order_lock", bson.M{"order_id": rideID, "status": 1})
		if n != 0 {
			t.Fatalf("还车注错 %s 留下锁", step)
		}
	}

	mustInsert(t, env.database, "ev_charging_order", bson.M{
		"_id": int64(31), "order_id": int64(31), "order_no": "C31", "user_id": int64(2), "car_id": int64(2),
		"station_id": int64(1), "pile_id": int64(1), "order_type": 1, "begin_time": time.Now().Add(-10 * time.Minute),
		"pile":    bson.M{"pile_id": int64(1), "rate": 1, "capacity": 0.48},
		"station": bson.M{"station_id": int64(1), "electricity_price": biz.DecimalFromFloat(1.2)},
		"car":     bson.M{"car_id": int64(2), "battery_capacity": 1.5},
	})
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(2)}, bson.M{"$set": bson.M{"status": 3}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.database.C("ev_station").UpdateOne(context.Background(), bson.M{"station_id": int64(1), "piles.pile_id": int64(1)}, bson.M{"$set": bson.M{"piles.$.pile_state": 2}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"charge_end_order", "charge_end_pile", "charge_end_vehicle", "lock_insert"} {
		biz.SetTxnFailpoint(step)
		body := putJSON(t, env.mux, env.token[2], "/dev-api/bs-smart-charger/orders", map[string]any{"carId": 2, "chargingPileId": 1})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("停充注错 %s 仍成功", step)
		}
		order, _ := env.database.FindOne("ev_charging_order", bson.M{"order_id": int64(31)})
		if store.Int64(order, "order_type") != 1 {
			t.Fatalf("停充注错 %s 后订单=%v", step, order["order_type"])
		}
		car, _ := env.database.FindOne("ev_vehicle", bson.M{"car_id": int64(2)})
		if store.Int64(car, "status") != 3 {
			t.Fatalf("停充注错 %s 后车辆=%v", step, car["status"])
		}
		st, pile, _ := store.FindPile(env.database, 1)
		_ = st
		if store.Int64(pile, "pile_state") != 2 {
			t.Fatalf("停充注错 %s 后桩=%v", step, pile["pile_state"])
		}
	}
}

func TestRideEndCardConsumeConditions(t *testing.T) {
	env := setupTxnAPI(t)
	now := time.Now()
	mustInsert(t, env.database, "ev_user_pass", bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(1), "kind": 1, "status": 1, "remaining_count": 1,
		"expire_time": now.Add(24 * time.Hour), "usages": []bson.M{},
	})
	rideID := startRideHTTP(t, env, 1, 1)
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": rideID}, bson.M{"$set": bson.M{"fee_mode": "CARD", "user_pass_id": int64(1)}}); err != nil {
		t.Fatal(err)
	}
	body := postJSON(t, env.mux, env.token[1], "/dev-api/ride/end", map[string]any{"rideId": rideID, "stationId": 1})
	if codeOf(body) != 200 {
		t.Fatalf("末次核销失败: %v", body)
	}
	pass, _ := env.database.FindOne("ev_user_pass", bson.M{"id": int64(1)})
	if store.Int64(pass, "remaining_count") != 0 || store.Int64(pass, "status") != 2 {
		t.Fatalf("末次核销后卡=%v/%v", pass["remaining_count"], pass["status"])
	}
	ride, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": rideID})
	if store.Int64(ride, "status") != 3 || store.Str(ride, "payment_method") != "CARD" {
		t.Fatalf("核销后订单=%v %v", ride["status"], ride["payment_method"])
	}

	mustInsert(t, env.database, "ev_user_pass", bson.M{
		"_id": int64(2), "id": int64(2), "user_id": int64(2), "kind": 1, "status": 1, "remaining_count": 2,
		"expire_time": now.Add(24 * time.Hour), "usages": []bson.M{},
	})
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1, "current_station_id": int64(1)}}); err != nil {
		t.Fatal(err)
	}
	ride2 := startRideHTTP(t, env, 1, 1)
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": ride2}, bson.M{"$set": bson.M{"fee_mode": "CARD", "user_pass_id": int64(2)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(0)}}); err != nil {
		t.Fatal(err)
	}
	body = postJSON(t, env.mux, env.token[1], "/dev-api/ride/end", map[string]any{"rideId": ride2, "stationId": 1})
	if codeOf(body) != 200 {
		t.Fatalf("异主卡还车失败: %v", body)
	}
	pass2, _ := env.database.FindOne("ev_user_pass", bson.M{"id": int64(2)})
	if store.Int64(pass2, "remaining_count") != 2 {
		t.Fatal("异主卡被扣次")
	}
	rideDoc, _ := env.database.FindOne("ev_ride_order", bson.M{"ride_id": ride2})
	if store.Int64(rideDoc, "status") != 2 {
		t.Fatalf("异主卡且余额不足应待支付, 得到 %v", rideDoc["status"])
	}
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": ride2}, bson.M{"$set": bson.M{"status": 4}}); err != nil {
		t.Fatal(err)
	}
	_ = biz.ReleaseLockByOrder(env.database, "ride", ride2, "cancelled")
	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(100000)}}); err != nil {
		t.Fatal(err)
	}

	mustInsert(t, env.database, "ev_user_pass", bson.M{
		"_id": int64(3), "id": int64(3), "user_id": int64(1), "kind": 1, "status": 1, "remaining_count": 2,
		"expire_time": now.Add(-time.Hour), "usages": []bson.M{},
	})
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1, "current_station_id": int64(1)}}); err != nil {
		t.Fatal(err)
	}
	ride3 := startRideHTTP(t, env, 1, 1)
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": ride3}, bson.M{"$set": bson.M{"fee_mode": "CARD", "user_pass_id": int64(3)}}); err != nil {
		t.Fatal(err)
	}
	body = postJSON(t, env.mux, env.token[1], "/dev-api/ride/end", map[string]any{"rideId": ride3, "stationId": 1})
	if codeOf(body) != 200 {
		t.Fatalf("过期卡还车失败: %v", body)
	}
	pass3, _ := env.database.FindOne("ev_user_pass", bson.M{"id": int64(3)})
	if store.Int64(pass3, "remaining_count") != 2 {
		t.Fatal("过期卡被扣次")
	}
	if _, err := env.database.C("ev_ride_order").UpdateOne(context.Background(), bson.M{"ride_id": ride3}, bson.M{"$set": bson.M{"status": 4}}); err != nil {
		t.Fatal(err)
	}
	_ = biz.ReleaseLockByOrder(env.database, "ride", ride3, "cancelled")
	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(100000)}}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{"status": 1, "current_station_id": int64(1)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(100000)}}); err != nil {
		t.Fatal(err)
	}
	ride4 := startRideHTTP(t, env, 1, 1)
	codes := make([]float64, 6)
	wg.Add(6)
	for i := 0; i < 6; i++ {
		go func(i int) {
			defer wg.Done()
			codes[i] = codeOf(postJSON(t, env.mux, env.token[1], "/dev-api/ride/end", map[string]any{"rideId": ride4, "stationId": 1}))
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("并发还车成功次数=%d codes=%v", ok, codes)
	}
}

func TestRideStartConcurrentSingleActive(t *testing.T) {
	env := setupTxnAPI(t)
	var wg sync.WaitGroup
	codes := make([]float64, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		codes[0] = codeOf(postJSON(t, env.mux, env.token[1], "/dev-api/ride/start", map[string]any{"carId": 1, "stationId": 1}))
	}()
	go func() {
		defer wg.Done()
		codes[1] = codeOf(postJSON(t, env.mux, env.token[1], "/dev-api/ride/start", map[string]any{"carId": 2, "stationId": 1}))
	}()
	wg.Wait()
	n, _ := env.database.Count("ev_ride_order", bson.M{"user_id": int64(1), "status": 1})
	if n != 1 {
		t.Fatalf("同用户进行中骑行=%d codes=%v", n, codes)
	}

	env2 := setupTxnAPI(t)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = postJSON(t, env2.mux, env2.token[1], "/dev-api/ride/start", map[string]any{"carId": 1, "stationId": 1})
	}()
	go func() {
		defer wg.Done()
		_ = postJSON(t, env2.mux, env2.token[2], "/dev-api/ride/start", map[string]any{"carId": 1, "stationId": 1})
	}()
	wg.Wait()
	n, _ = env2.database.Count("ev_ride_order", bson.M{"car_id": int64(1), "status": 1})
	if n != 1 {
		t.Fatalf("同车进行中骑行=%d", n)
	}
}

func TestChargeStartRollbackPileAndVehicle(t *testing.T) {
	env := setupTxnAPI(t)
	if _, err := env.database.C("ev_vehicle").UpdateOne(context.Background(), bson.M{"car_id": int64(1)}, bson.M{"$set": bson.M{
		"plate_nature": int64(2), "owner_user_id": int64(1),
	}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"charge_start_pile", "charge_start_vehicle", "charge_start_order"} {
		biz.SetTxnFailpoint(step)
		body := postJSON(t, env.mux, env.token[1], "/dev-api/bs-smart-charger/orders", map[string]any{
			"chargingStationId": 1, "chargingPileId": 1, "carId": 1,
		})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("开始充电注错 %s 仍成功", step)
		}
		_, pile, _ := store.FindPile(env.database, 1)
		if store.Int64(pile, "pile_state") != 3 {
			t.Fatalf("注错 %s 后桩=%v", step, pile["pile_state"])
		}
		_, pile2, _ := store.FindPile(env.database, 2)
		if store.Int64(pile2, "pile_state") != 3 {
			t.Fatalf("注错 %s 误改同站另一桩", step)
		}
		car, _ := env.database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
		if store.Int64(car, "status") != 1 {
			t.Fatalf("注错 %s 后车辆=%v", step, car["status"])
		}
		n, _ := env.database.Count("ev_charging_order", bson.M{"user_id": int64(1)})
		if n != 0 {
			t.Fatalf("注错 %s 留下充电单", step)
		}
	}
}

func TestRideStartRollbackVehicle(t *testing.T) {
	env := setupTxnAPI(t)
	for _, step := range []string{"ride_start_vehicle", "ride_start_order"} {
		biz.SetTxnFailpoint(step)
		body := postJSON(t, env.mux, env.token[1], "/dev-api/ride/start", map[string]any{"carId": 1, "stationId": 1})
		biz.SetTxnFailpoint("")
		if codeOf(body) == 200 {
			t.Fatalf("开锁注错 %s 仍成功", step)
		}
		car, _ := env.database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
		if store.Int64(car, "status") != 1 {
			t.Fatalf("注错 %s 后车辆=%v", step, car["status"])
		}
		n, _ := env.database.Count("ev_ride_order", bson.M{"user_id": int64(1)})
		if n != 0 {
			t.Fatalf("注错 %s 留下骑行单", step)
		}
	}
}
