package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"campus-ev/internal/auth"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func TestMain(m *testing.M) {
	testdb.RequireLocalForMain()
	os.Exit(m.Run())
}

func TestCampusRenameKeepsOrderSnapshot(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insert := func(coll string, doc bson.M) {
		t.Helper()
		if _, err := database.C(coll).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	insert("ev_school", bson.M{"_id": int64(1), "id": int64(1), "code": "S1", "name": "示例学校"})
	insert("ev_campus", bson.M{"_id": int64(1), "id": int64(1), "school_id": int64(1), "name": "旧校区", "address": "a", "longitude": 1.0, "latitude": 2.0})
	insert("ev_campus", bson.M{"_id": int64(2), "id": int64(2), "school_id": int64(1), "name": "另一校区", "address": "b", "longitude": 1.0, "latitude": 2.0})
	insert("sys_user", bson.M{"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001", "campus_id": int64(1), "campus": bson.M{"id": int64(1), "name": "旧校区"}})
	insert("sys_user", bson.M{"_id": int64(2), "user_id": int64(2), "phonenumber": "13900001002", "campus_id": int64(2), "campus": bson.M{"id": int64(2), "name": "另一校区"}})
	insert("ev_vehicle", bson.M{"_id": int64(1), "car_id": int64(1), "license_tag": "T1", "plate_nature": int64(1), "campus_id": int64(1), "campus": bson.M{"id": int64(1), "name": "旧校区"}})
	insert("ev_station", bson.M{"_id": int64(1), "station_id": int64(1), "campus_id": int64(1), "campus": bson.M{"id": int64(1), "name": "旧校区"}})
	insert("ev_ride_order", bson.M{"_id": int64(1), "ride_id": int64(1), "ride_no": "RD1", "user_id": int64(1), "car_id": int64(1), "campus_id": int64(1), "status": 3, "campus": bson.M{"id": int64(1), "name": "旧校区"}})
	insert("ev_charging_order", bson.M{"_id": int64(1), "order_id": int64(1), "order_no": "CO1", "user_id": int64(1), "order_type": 3, "campus": bson.M{"id": int64(1), "name": "旧校区"}})

	adm, err := New(database, auth.NewAdminStore())
	if err != nil {
		t.Fatal(err)
	}
	token, err := adm.Store.Create(1, "admin")
	if err != nil {
		t.Fatal(err)
	}

	CampusRenameFailAfter = "after_user"
	rec := postCampus(t, adm, token, "1", "新校区")
	CampusRenameFailAfter = ""
	if rec.Code != http.StatusFound && rec.Code != http.StatusOK {
		t.Fatalf("失败保存状态码 %d", rec.Code)
	}
	campus, _ := database.FindOne("ev_campus", bson.M{"id": int64(1)})
	if store.Str(campus, "name") != "旧校区" {
		t.Fatal("注错后校区主文档应回滚")
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubStr(user, "campus", "name") != "旧校区" {
		t.Fatal("注错后用户快照应回滚")
	}

	postCampus(t, adm, token, "1", "新校区")
	campus, _ = database.FindOne("ev_campus", bson.M{"id": int64(1)})
	if store.Str(campus, "name") != "新校区" {
		t.Fatal("校区名未更新")
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubStr(user, "campus", "name") != "新校区" {
		t.Fatal("当前用户快照未同步")
	}
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if store.SubStr(car, "campus", "name") != "新校区" {
		t.Fatal("当前车辆快照未同步")
	}
	st, _ := database.FindOne("ev_station", bson.M{"station_id": int64(1)})
	if store.SubStr(st, "campus", "name") != "新校区" {
		t.Fatal("当前站点快照未同步")
	}
	ride, _ := database.FindOne("ev_ride_order", bson.M{"ride_id": int64(1)})
	if store.SubStr(ride, "campus", "name") != "旧校区" {
		t.Fatal("历史骑行订单校区名被回写")
	}
	other, _ := database.FindOne("sys_user", bson.M{"user_id": int64(2)})
	if store.SubStr(other, "campus", "name") != "另一校区" {
		t.Fatal("其他校区被误同步")
	}

	done := make(chan struct{}, 2)
	go func() { postCampus(t, adm, token, "1", "并发甲"); done <- struct{}{} }()
	go func() { postCampus(t, adm, token, "1", "并发乙"); done <- struct{}{} }()
	<-done
	<-done
	campus, _ = database.FindOne("ev_campus", bson.M{"id": int64(1)})
	final := store.Str(campus, "name")
	if final != "并发甲" && final != "并发乙" {
		t.Fatalf("并发改名后主文档=%s", final)
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubStr(user, "campus", "name") != final {
		t.Fatal("并发改名后当前快照与主文档不一致")
	}
	ride, _ = database.FindOne("ev_ride_order", bson.M{"ride_id": int64(1)})
	if store.SubStr(ride, "campus", "name") != "旧校区" {
		t.Fatal("并发改名回写了历史订单")
	}
}

func postCampus(t *testing.T, adm *Admin, token, id, name string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{}
	form.Set("id", id)
	form.Set("name", name)
	form.Set("school_id", "1")
	form.Set("address", "a")
	form.Set("longitude", "1")
	form.Set("latitude", "2")
	req := httptest.NewRequest(http.MethodPost, "/admin/campuses/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "ev_admin_session", Value: token})
	rec := httptest.NewRecorder()
	adm.AdminCampusSave(rec, req)
	return rec
}
