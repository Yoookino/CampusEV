package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"campus-ev/internal/admin"
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

func TestAdminMoneyDisplayAndAdjust(t *testing.T) {
	mux, cookie, database := setupAdminMoney(t)

	dash := getAdminHTML(t, mux, cookie, "/admin")
	if !strings.Contains(dash, "2.10") {
		t.Fatalf("看板未按元展示充电金额或营收: %s", clipHTML(dash))
	}
	if !strings.Contains(dash, "3.50") {
		t.Fatalf("看板未按元展示骑行金额: %s", clipHTML(dash))
	}

	users := getAdminHTML(t, mux, cookie, "/admin/users")
	if !strings.Contains(users, "12.50") {
		t.Fatalf("用户列表余额未按元展示: %s", clipHTML(users))
	}

	wallet := getAdminHTML(t, mux, cookie, "/admin/wallet")
	if !strings.Contains(wallet, "12.50") || !strings.Contains(wallet, "8.00") || !strings.Contains(wallet, "3.00") {
		t.Fatalf("钱包页余额或累计未按元展示: %s", clipHTML(wallet))
	}

	txns := getAdminHTML(t, mux, cookie, "/admin/wallet/transactions?user_id=1")
	if !strings.Contains(txns, "-3.00") || !strings.Contains(txns, "15.50") || !strings.Contains(txns, "12.50") {
		t.Fatalf("钱包流水未按元展示: %s", clipHTML(txns))
	}

	orders := getAdminHTML(t, mux, cookie, "/admin/charging-orders")
	if !strings.Contains(orders, "2.10") {
		t.Fatalf("充电订单列表未按元展示: %s", clipHTML(orders))
	}
	detail := getAdminHTML(t, mux, cookie, "/admin/charging-orders/detail?id=1")
	if !strings.Contains(detail, "1.80") || !strings.Contains(detail, "0.30") || !strings.Contains(detail, "2.10") {
		t.Fatalf("充电订单详情未按元展示: %s", clipHTML(detail))
	}

	rides := getAdminHTML(t, mux, cookie, "/admin/ride-orders")
	if !strings.Contains(rides, "3.50") {
		t.Fatalf("骑行订单列表未按元展示: %s", clipHTML(rides))
	}

	passes := getAdminHTML(t, mux, cookie, "/admin/pass-products")
	if !strings.Contains(passes, "9.90") {
		t.Fatalf("卡券列表未按元展示: %s", clipHTML(passes))
	}

	stations := getAdminHTML(t, mux, cookie, "/admin/stations")
	if !strings.Contains(stations, "1.236") {
		t.Fatalf("站点列表电价丢失三位小数: %s", clipHTML(stations))
	}

	vehicles := getAdminHTML(t, mux, cookie, "/admin/vehicles")
	if !strings.Contains(vehicles, "600.00") {
		t.Fatalf("车辆月租未按元展示: %s", clipHTML(vehicles))
	}

	maint := getAdminHTML(t, mux, cookie, "/admin/maintenance")
	if !strings.Contains(maint, "99.00") {
		t.Fatalf("维保预约未按元展示: %s", clipHTML(maint))
	}

	postAdminForm(t, mux, cookie, "/admin/wallet/adjust", url.Values{
		"user_id": {"1"}, "amount": {"1.50"}, "remark": {"测试调账"},
	})
	user, err := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if biz.SubFen(user, "wallet", "balance") != 1400 {
		t.Fatalf("调账后库内余额=%d 期望 1400 分", biz.SubFen(user, "wallet", "balance"))
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(1), "txn_type": 4, "amount": int64(150)})
	if n != 1 {
		t.Fatalf("调账流水=%d", n)
	}
	wallet = getAdminHTML(t, mux, cookie, "/admin/wallet")
	if !strings.Contains(wallet, "14.00") {
		t.Fatalf("调账后钱包页未显示 14.00: %s", clipHTML(wallet))
	}

	postAdminForm(t, mux, cookie, "/admin/wallet/adjust", url.Values{
		"user_id": {"1"}, "amount": {"-99"}, "remark": {"超额扣减"},
	})
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if biz.SubFen(user, "wallet", "balance") != 1400 {
		t.Fatal("余额不足的调账改写了余额")
	}
}

func setupAdminMoney(t *testing.T) (*http.ServeMux, *http.Cookie, *store.DB) {
	t.Helper()
	database := testdb.Open(t)
	ctx := context.Background()
	opts := db.Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := db.Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("admin-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	inserts := []struct {
		coll string
		doc  bson.M
	}{
		{"ev_admin", bson.M{"_id": int64(1), "id": int64(1), "username": "admin", "password": string(hash)}},
		{"sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001", "nick_name": "测试用户", "user_name": "u1", "wallet": bson.M{"balance": int64(1250)}}},
		{"ev_wallet_txn", bson.M{"_id": int64(101), "id": int64(101), "txn_no": "WR1", "user_id": int64(1), "txn_type": 1, "amount": int64(800), "balance_before": int64(750), "balance_after": int64(1550), "channel": "WECHAT"}},
		{"ev_wallet_txn", bson.M{"_id": int64(102), "id": int64(102), "txn_no": "WD1", "user_id": int64(1), "txn_type": 2, "amount": int64(-300), "balance_before": int64(1550), "balance_after": int64(1250), "channel": "SYSTEM"}},
		{"ev_station", bson.M{"_id": int64(1), "station_id": int64(1), "station_name": "测试站", "campus_id": int64(1), "electricity_price": biz.DecimalFromFloat(1.236), "status": "0", "piles": []bson.M{}}},
		{"ev_charging_order", bson.M{
			"_id": int64(1), "order_id": int64(1), "order_no": "C1", "user_id": int64(1), "order_type": 3,
			"station_id": int64(1), "pile_id": int64(1), "car_id": int64(1),
			"charged_quantity": 1.5, "charging_duration": 20.0,
			"electricity_cost": int64(180), "service_fee": int64(30), "total_amount": int64(210), "payment_amount": int64(210),
		}},
		{"ev_ride_order", bson.M{"_id": int64(1), "ride_id": int64(1), "ride_no": "R1", "user_id": int64(1), "amount": int64(350), "status": 3, "duration_min": 12.0, "distance_km": 1.2}},
		{"ev_pass_product", bson.M{"_id": int64(1), "id": int64(1), "name": "月卡", "count": 10, "valid_days": 30, "price": int64(990), "active": 1, "sort": 1}},
		{"ev_vehicle", bson.M{"_id": int64(1), "car_id": int64(1), "car_name": "测试车", "license_tag": "TEST1", "plate_nature": int64(1), "status": 1, "monthly_rent_price": int64(60000)}},
		{"ev_maintenance_appointment", bson.M{"_id": int64(1), "id": int64(1), "appoint_no": "A1", "user_id": int64(1), "total_price": int64(9900), "status": 0}},
	}
	for _, item := range inserts {
		if _, err := database.C(item.coll).InsertOne(ctx, item.doc); err != nil {
			t.Fatal(err)
		}
	}
	adm, err := admin.New(database, auth.NewAdminStore())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	adm.Register(mux)
	form := url.Values{"username": {"admin"}, "password": {"admin-pass"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "ev_admin_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatalf("管理端登录未写入会话: status=%d body=%s", rec.Code, rec.Body.String())
	}
	return mux, cookie, database
}

func getAdminHTML(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, path string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func postAdminForm(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, path string, form url.Values) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 && rec.Code != 302 {
		t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
	}
}

func clipHTML(s string) string {
	if len(s) > 400 {
		return s[:400]
	}
	return s
}
