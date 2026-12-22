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

	"campus-ev/internal/api"
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestRechargeWithoutKeyUnchanged(t *testing.T) {
	mux, token, database := setupRechargeAPI(t)
	first := postRecharge(t, mux, token, 10, "WECHAT", "")
	second := postRecharge(t, mux, token, 10, "WECHAT", "")
	if first["txnNo"] == second["txnNo"] {
		t.Fatal("不传幂等键的两次充值应是两笔")
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(1), "txn_type": 1})
	if n != 2 {
		t.Fatalf("不传键流水=%d 期望 2", n)
	}
	if first["balance"] != 10.0 && first["balance"] != 10 {
		// JSON numbers decode as float64
	}
	if asFloat(first["balance"]) != 10 || asFloat(second["balance"]) != 20 {
		t.Fatalf("不传键余额=%v 然后 %v", first["balance"], second["balance"])
	}
}

func TestRechargeSameKeyOnce(t *testing.T) {
	mux, token, database := setupRechargeAPI(t)
	first := postRecharge(t, mux, token, 12.5, "ALIPAY", "click-1")
	second := postRecharge(t, mux, token, 12.5, "ALIPAY", "click-1")
	if first["txnNo"] != second["txnNo"] {
		t.Fatalf("同键重放流水号不同: %v vs %v", first["txnNo"], second["txnNo"])
	}
	if asFloat(second["balance"]) != 12.5 {
		t.Fatalf("同键重放后余额=%v", second["balance"])
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(1), "txn_type": 1})
	if n != 1 {
		t.Fatalf("同键入账次数=%d", n)
	}

	var wg sync.WaitGroup
	results := make([]map[string]any, 2)
	errs := make([]error, 2)
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = postRechargeErr(mux, token, 3, "WECHAT", "concurrent-1")
		}(i)
	}
	wg.Wait()
	ok := 0
	var txn any
	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			continue
		}
		ok++
		if txn == nil {
			txn = results[i]["txnNo"]
		} else if results[i]["txnNo"] != txn {
			t.Fatal("并发同键返回了不同流水号")
		}
	}
	if ok == 0 {
		t.Fatalf("并发同键全部失败: %v %v", errs[0], errs[1])
	}
	n, _ = database.Count("ev_wallet_txn", bson.M{"idempotency_key": "RECHARGE:1:concurrent-1"})
	if n != 1 {
		t.Fatalf("并发同键流水=%d", n)
	}

	bad := postRechargeCode(t, mux, token, 9, "WECHAT", "click-1")
	if bad == 200 {
		t.Fatal("同键不同金额应失败")
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 1550 {
		t.Fatalf("冲突后余额=%d 期望 1550", biz.SubFen(user, "wallet", "balance"))
	}
}

func TestRechargeKeyConflictOutsideTxn(t *testing.T) {
	_, _, database := setupRechargeAPI(t)
	_, txnNo, err := biz.WalletRechargeKeyed(database, 1, 6, "WECHAT", "out-1")
	if err != nil {
		t.Fatal(err)
	}
	err = database.WithTxn(func(ctx mongo.SessionContext) error {
		_, _, e := biz.WalletRechargeTxKeyed(ctx, database, 1, 6, "WECHAT", "RECHARGE:1:out-1")
		return e
	})
	if err == nil || !store.IsDup(err) {
		t.Fatalf("事务内重复键应失败，得到 %v", err)
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 600 {
		t.Fatal("事务内重复键没有回滚余额")
	}
	bal, got, err := biz.WalletRechargeKeyed(database, 1, 6, "WECHAT", "out-1")
	if err != nil {
		t.Fatal(err)
	}
	if got != txnNo || bal != 6 {
		t.Fatalf("事务外确认得到 txn=%s bal=%v 期望 %s / 6", got, bal, txnNo)
	}

	// 反证：若在事务内把重复键当成成功，余额会被加第二次。
	n, _ := database.Count("ev_wallet_txn", bson.M{"idempotency_key": "RECHARGE:1:out-1"})
	if n != 1 {
		t.Fatal("重复键确认后流水不是一条")
	}
}

func TestAPIJSONStillYuan(t *testing.T) {
	mux, token, database := setupMoneyJSONAPI(t)

	wallet := getAPIData(t, mux, token, "/dev-api/wallet").(map[string]any)
	assertJSONNumber(t, "wallet.balance", wallet["balance"], 12.5)
	assertJSONNumber(t, "wallet.totalRecharge", wallet["totalRecharge"], 8)
	assertJSONNumber(t, "wallet.totalSpend", wallet["totalSpend"], 3)
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 1250 {
		t.Fatalf("库内余额=%d 期望 1250 分", biz.SubFen(user, "wallet", "balance"))
	}

	txns := getAPIData(t, mux, token, "/dev-api/wallet/transactions").([]any)
	if len(txns) != 2 {
		t.Fatalf("流水条数=%d", len(txns))
	}
	firstTxn := txns[0].(map[string]any)
	assertJSONNumber(t, "txn.amount", firstTxn["amount"], -3)
	assertJSONNumber(t, "txn.balanceBefore", firstTxn["balanceBefore"], 15.5)
	assertJSONNumber(t, "txn.balanceAfter", firstTxn["balanceAfter"], 12.5)

	recharge := postRecharge(t, mux, token, 1.25, "WECHAT", "")
	assertJSONNumber(t, "recharge.balance", recharge["balance"], 13.75)

	info := getAPIBody(t, mux, token, "/dev-api/getInfo")
	assertJSONNumber(t, "getInfo.balance", info["balance"], 13.75)

	stations := getAPIData(t, mux, token, "/dev-api/bs-smart-charger/station/alllist").([]any)
	if len(stations) == 0 {
		t.Fatal("站点列表为空")
	}
	st := stations[0].(map[string]any)
	assertJSONNumber(t, "station.electricityPrice", st["electricityPrice"], 1.236)

	orders := getAPIData(t, mux, token, "/dev-api/bs-smart-charger/orders/list").([]any)
	if len(orders) == 0 {
		t.Fatal("充电订单列表为空")
	}
	order := orders[0].(map[string]any)
	assertJSONNumber(t, "order.totalOrderAmount", order["totalOrderAmount"], 2.10)
	assertJSONNumber(t, "order.electricityCost", order["electricityCost"], 1.80)
	assertJSONNumber(t, "order.serviceFee", order["serviceFee"], 0.30)
	assertJSONNumber(t, "order.paymentAmount", order["paymentAmount"], 2.10)
	assertJSONNumber(t, "order.paidAmount", order["paidAmount"], 2.10)
	assertJSONNumber(t, "order.actualPaymentAmount", order["actualPaymentAmount"], 2.10)

	rides := getAPIData(t, mux, token, "/dev-api/ride/orders").([]any)
	if len(rides) == 0 {
		t.Fatal("骑行订单列表为空")
	}
	ride := rides[0].(map[string]any)
	assertJSONNumber(t, "ride.amount", ride["amount"], 3.5)

	passes := getAPIData(t, mux, token, "/dev-api/pass/products").([]any)
	if len(passes) == 0 {
		t.Fatal("卡券产品为空")
	}
	pass := passes[0].(map[string]any)
	assertJSONNumber(t, "pass.price", pass["price"], 9.9)

	appoints := getAPIData(t, mux, token, "/dev-api/bs-vehicle-owner/maintenance-appointment/list").([]any)
	if len(appoints) == 0 {
		t.Fatal("维保预约为空")
	}
	appoint := appoints[0].(map[string]any)
	assertJSONNumber(t, "appoint.totalPrice", appoint["totalPrice"], 99)

	plans := getAPIData(t, mux, token, "/dev-api/bs-vehicle-owner/maintenance-plan/list").([]any)
	if len(plans) == 0 {
		t.Fatal("维保方案为空")
	}
	plan := plans[0].(map[string]any)
	assertJSONNumber(t, "plan.price", plan["price"], 80)

	swaps := getAPIData(t, mux, token, "/dev-api/swap/records").([]any)
	if len(swaps) == 0 {
		t.Fatal("换电记录为空")
	}
	swap := swaps[0].(map[string]any)
	assertJSONNumber(t, "swap.amount", swap["amount"], 2)

	cars := getAPIBody(t, mux, token, "/dev-api/bs-car/car/list?pageNum=1&pageSize=10")
	rows := cars["rows"].([]any)
	if len(rows) == 0 {
		t.Fatal("车辆列表为空")
	}
	car := rows[0].(map[string]any)
	assertJSONNumber(t, "car.monthlyRentPrice", car["monthlyRentPrice"], 600)
}

func setupMoneyJSONAPI(t *testing.T) (*http.ServeMux, string, *store.DB) {
	t.Helper()
	mux, token, database := setupRechargeAPI(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{"wallet.balance": int64(1250)}}); err != nil {
		t.Fatal(err)
	}
	docs := []struct {
		coll string
		doc  bson.M
	}{
		{"ev_wallet_txn", bson.M{"_id": int64(101), "id": int64(101), "txn_no": "WR1", "user_id": int64(1), "txn_type": 1, "amount": int64(800), "balance_before": int64(750), "balance_after": int64(1550), "channel": "WECHAT"}},
		{"ev_wallet_txn", bson.M{"_id": int64(102), "id": int64(102), "txn_no": "WD1", "user_id": int64(1), "txn_type": 2, "amount": int64(-300), "balance_before": int64(1550), "balance_after": int64(1250), "channel": "SYSTEM"}},
		{"ev_charging_order", bson.M{
			"_id": int64(1), "order_id": int64(1), "order_no": "C1", "user_id": int64(1), "order_type": 3,
			"station_id": int64(1), "pile_id": int64(1), "car_id": int64(1),
			"charged_quantity": 1.5, "charging_duration": 20.0,
			"electricity_cost": int64(180), "service_fee": int64(30), "total_amount": int64(210), "payment_amount": int64(210),
			"station": bson.M{"station_id": int64(1), "station_name": "测试站", "electricity_price": biz.DecimalFromFloat(1.236)},
			"pile":    bson.M{"pile_id": int64(1), "pile_name": "1号桩", "pile_no": "P1"},
			"car":     bson.M{"car_id": int64(1), "license_tag": "TEST1", "car_models": "M1"},
		}},
		{"ev_ride_order", bson.M{"_id": int64(1), "ride_id": int64(1), "ride_no": "R1", "user_id": int64(1), "car_id": int64(1), "amount": int64(350), "status": 3, "duration_min": 12.0, "distance_km": 1.2}},
		{"ev_pass_product", bson.M{"_id": int64(1), "id": int64(1), "name": "月卡", "count": 10, "valid_days": 30, "price": int64(990), "active": 1, "sort": 1}},
		{"ev_maintenance_appointment", bson.M{"_id": int64(1), "id": int64(1), "appoint_no": "A1", "user_id": int64(1), "car_id": int64(1), "station_id": int64(1), "total_price": int64(9900), "status": 0}},
		{"ev_maintenance_station", bson.M{"_id": int64(1), "id": int64(1), "service_station_name": "维保站", "plans": bson.A{bson.M{"id": int64(1), "station_id": int64(1), "plan_name": "常规", "maintenance_type": 0, "price": int64(8000), "duration": 1}}}},
		{"ev_battery_swap", bson.M{"_id": int64(1), "swap_id": int64(1), "swap_no": "SW1", "user_id": int64(1), "vehicle_id": int64(1), "amount": int64(200), "payment_method": "BALANCE"}},
		{"ev_vehicle", bson.M{"_id": int64(1), "car_id": int64(1), "car_name": "测试车", "license_tag": "TEST1", "plate_nature": int64(1), "status": 1, "monthly_rent_price": int64(60000), "campus_id": int64(1)}},
	}
	for _, item := range docs {
		if _, err := database.C(item.coll).InsertOne(ctx, item.doc); err != nil {
			t.Fatal(err)
		}
	}
	return mux, token, database
}

func getAPIBody(t *testing.T, mux *http.ServeMux, token, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s JSON: %v body=%s", path, err, rec.Body.String())
	}
	if asFloat(body["code"]) != 200 && body["code"] != nil {
		t.Fatalf("%s 失败: %v", path, body)
	}
	return body
}

func getAPIData(t *testing.T, mux *http.ServeMux, token, path string) any {
	t.Helper()
	body := getAPIBody(t, mux, token, path)
	if body["data"] == nil {
		t.Fatalf("%s 没有 data: %v", path, body)
	}
	return body["data"]
}

func assertJSONNumber(t *testing.T, name string, got any, want float64) {
	t.Helper()
	n, ok := got.(float64)
	if !ok {
		t.Fatalf("%s 类型=%T 值=%v，期望 JSON 数字", name, got, got)
	}
	if n != want {
		t.Fatalf("%s=%v 期望 %v", name, n, want)
	}
}

func setupRechargeAPI(t *testing.T) (*http.ServeMux, string, *store.DB) {
	t.Helper()
	database := testdb.Open(t)
	ctx := context.Background()
	opts := db.Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := db.Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001", "user_name": "u1",
		"wallet": bson.M{"balance": int64(0)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "station_id": int64(1), "station_name": "测试站", "campus_id": int64(1),
		"electricity_price": biz.DecimalFromFloat(1.236), "status": "0", "piles": []bson.M{},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := database.C("ev_wallet_txn").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "idempotency_key", Value: 1}},
		Options: options.Index().SetName("uk_wallet_idempotency_key").SetUnique(true).
			SetPartialFilterExpression(bson.M{"idempotency_key": bson.M{"$gt": ""}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.IssueToken("test-secret", 1)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api.Register(mux, &api.API{DB: database, JWTSecret: "test-secret"})
	return mux, token, database
}

func postRecharge(t *testing.T, mux *http.ServeMux, token string, amount float64, channel, key string) map[string]any {
	t.Helper()
	data, err := postRechargeErr(mux, token, amount, channel, key)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func postRechargeErr(mux *http.ServeMux, token string, amount float64, channel, key string) (map[string]any, error) {
	payload, _ := json.Marshal(map[string]any{"amount": amount, "channel": channel})
	req := httptest.NewRequest(http.MethodPost, "/dev-api/wallet/recharge", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return nil, err
	}
	if asFloat(body["code"]) != 200 {
		return nil, fmt.Errorf("充值失败: %v", body["msg"])
	}
	data, _ := body["data"].(map[string]any)
	return data, nil
}

func postRechargeCode(t *testing.T, mux *http.ServeMux, token string, amount float64, channel, key string) float64 {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{"amount": amount, "channel": channel})
	req := httptest.NewRequest(http.MethodPost, "/dev-api/wallet/recharge", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return asFloat(body["code"])
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}
