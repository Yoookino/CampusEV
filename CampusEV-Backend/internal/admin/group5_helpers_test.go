package admin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"campus-ev/internal/auth"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func openAdmin(t *testing.T) (*Admin, *store.DB, *http.Cookie) {
	t.Helper()
	database := testdb.Open(t)
	seedAdminRefs(t, database)
	adm, err := New(database, auth.NewAdminStore())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := adm.Store.Create(1, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return adm, database, &http.Cookie{Name: "ev_admin_session", Value: tok}
}

func seedAdminRefs(t *testing.T, database *store.DB) {
	t.Helper()
	ctx := database.Ctx()
	_, _ = database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "name": "测试学校", "code": "T"})
	_, _ = database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "school_id": int64(1), "name": "旧校区"})
	_, _ = database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(2), "id": int64(2), "school_id": int64(1), "name": "新校区"})
}

func insertAdminUser(t *testing.T, database *store.DB, uid int64, phone string) {
	t.Helper()
	_, err := database.C("sys_user").InsertOne(database.Ctx(), bson.M{
		"_id": uid, "user_id": uid, "phonenumber": phone, "user_name": phone, "nick_name": "用户",
		"school_id": int64(1), "campus_id": int64(1),
		"wallet": bson.M{"balance": 10.0},
		"credit": bson.M{"score": int64(100), "academic_year": "2026-2027"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func adminGet(adm *Admin, cookie *http.Cookie, path string, h http.HandlerFunc) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func adminPost(adm *Admin, cookie *http.Cookie, path string, form url.Values, h http.HandlerFunc) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func flashOK(rec *httptest.ResponseRecorder) bool {
	loc := rec.Header().Get("Location")
	return strings.Contains(loc, "ok=0") == false && rec.Code == http.StatusFound
}

func flashMsg(rec *httptest.ResponseRecorder) string {
	loc := rec.Header().Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		return loc
	}
	return u.Query().Get("msg")
}
