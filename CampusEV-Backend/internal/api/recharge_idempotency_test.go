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
	mux, token, database := setupRechargeAPI(t)
	_ = postRecharge(t, mux, token, 8, "WECHAT", "")
	req := httptest.NewRequest(http.MethodGet, "/dev-api/wallet", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	data := body["data"].(map[string]any)
	if asFloat(data["balance"]) != 8 {
		t.Fatalf("钱包接口余额=%v 期望 8 元", data["balance"])
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 800 {
		t.Fatalf("库内余额=%d 期望 800 分", biz.SubFen(user, "wallet", "balance"))
	}

	req = httptest.NewRequest(http.MethodGet, "/dev-api/bs-smart-charger/station/alllist", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	list := body["data"].([]any)
	if len(list) == 0 {
		t.Fatal("站点列表为空")
	}
	st := list[0].(map[string]any)
	if asFloat(st["electricityPrice"]) != 1.236 {
		t.Fatalf("接口电价=%v 期望 1.236", st["electricityPrice"])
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
