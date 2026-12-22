package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"campus-ev/internal/auth"
	"campus-ev/internal/db"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

const testJWT = "group5-test-secret"

func openAPI(t *testing.T) (*API, *store.DB) {
	t.Helper()
	database := testdb.Open(t)
	seedSchoolCampus(t, database)
	return &API{DB: database, JWTSecret: testJWT}, database
}

func seedSchoolCampus(t *testing.T, database *store.DB) {
	t.Helper()
	ctx := database.Ctx()
	if _, err := database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "name": "测试学校", "code": "T"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "school_id": int64(1), "name": "测试校区"}); err != nil {
		t.Fatal(err)
	}
}

func insertUser(t *testing.T, database *store.DB, uid int64, phone string) {
	t.Helper()
	_, err := database.C("sys_user").InsertOne(database.Ctx(), bson.M{
		"_id": uid, "user_id": uid, "phonenumber": phone, "user_name": phone, "nick_name": "测试",
		"school_id": int64(1), "campus_id": int64(1), "status": "0",
		"wallet": bson.M{"balance": 0.0},
		"credit": bson.M{"score": int64(100), "academic_year": "2026-2027"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func authReq(t *testing.T, method, path string, uid int64, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	tok, err := auth.IssueToken(testJWT, uid)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func decodeAPI(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return out
}

func applyRealnameIndexes(t *testing.T, database *store.DB) {
	t.Helper()
	run := &db.Run{DB: database, Version: db.RealnameUniqueVersionID, BackupRoot: t.TempDir()}
	if err := db.RealnameUniqueVersion().Apply(database.Ctx(), database, run); err != nil {
		t.Fatal(err)
	}
}

func realnameBody(idNumber, studentNo string) map[string]any {
	return map[string]any{
		"idType": 1, "realName": "测试", "idNumber": idNumber, "studentNo": studentNo,
		"schoolId": 1, "campusId": 1,
	}
}

func licenseBody(no string) map[string]any {
	until := time.Now().Add(365 * 24 * time.Hour).Format("2006-01-02")
	return map[string]any{
		"licenseNo": no, "licenseClass": "D", "validFrom": "2024-01-01", "validUntil": until, "imagePath": "/x",
	}
}
