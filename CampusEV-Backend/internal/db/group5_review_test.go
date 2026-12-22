package db

import (
	"context"
	"testing"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestRealnameUniqueScanKeepsConcurrentReview(t *testing.T) {
	database := testdb.Open(t)
	_, err := database.C("sys_user").InsertOne(database.Ctx(), bson.M{
		"_id": int64(1), "user_id": int64(1),
		"realname": bson.M{"id": int64(7), "id_number": "SCAN-ID", "student_no": "SCAN-SN", "status": 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	SetRealnameScanAfterRead(func() {
		n, err := biz.ReviewRealname(database, 7, true, "")
		if err != nil || n != 1 {
			t.Errorf("扫描中审核应成功: n=%d err=%v", n, err)
		}
	})
	defer SetRealnameScanAfterRead(nil)

	run := &Run{DB: database, Version: RealnameUniqueVersionID, BackupRoot: t.TempDir()}
	if err := RealnameUniqueVersion().Apply(database.Ctx(), database, run); err != nil {
		t.Fatal(err)
	}
	doc, err := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	rn := store.Sub(doc, "realname")
	if store.Int64(rn, "status") != 1 {
		t.Fatalf("扫描不得把已通过状态写回待审, got %v", rn["status"])
	}
	if _, ok := store.TimeVal(rn, "reviewed_at"); !ok {
		t.Fatal("扫描后应保留 reviewed_at")
	}
}

func TestRealnameUniqueSameNameDifferentKeyErrors(t *testing.T) {
	database := testdb.Open(t)
	_, err := database.C("sys_user").Indexes().CreateOne(database.Ctx(), mongo.IndexModel{
		Keys:    bson.D{{Key: "phonenumber", Value: 1}},
		Options: options.Index().SetName("uk_realname_id_number"),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("sys_user").InsertOne(database.Ctx(), bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001",
		"realname": bson.M{"id": int64(1), "id_number": "KEY-1", "student_no": "SN-1", "status": 1},
	})
	_, _ = database.C("sys_user").InsertOne(database.Ctx(), bson.M{
		"_id": int64(2), "user_id": int64(2), "phonenumber": "13900000002",
		"realname": bson.M{"id": int64(2), "id_number": "KEY-2", "student_no": "SN-2", "status": 1},
	})
	run := &Run{DB: database, Version: RealnameUniqueVersionID, BackupRoot: t.TempDir()}
	if err := RealnameUniqueVersion().Apply(database.Ctx(), database, run); err == nil {
		t.Fatal("同名但键不同的索引应报错，不能按名称跳过")
	}
}

func TestDefaultUpRegistersRealnameUniqueWithEmptyPending(t *testing.T) {
	ver := RealnameUniqueVersion()
	if ver.Pending == nil {
		t.Fatal("e_realname_unique 必须声明 Pending")
	}
	if len(ver.Pending) != 0 {
		t.Fatalf("只建索引的版本 Pending 应为空 map, got %#v", ver.Pending)
	}
	found := false
	for _, registered := range registeredVersions() {
		if registered.ID != RealnameUniqueVersionID {
			continue
		}
		found = true
		if registered.Pending == nil {
			t.Fatal("登记版本漏填 Pending")
		}
	}
	if !found {
		t.Fatal("registeredVersions 未登记 e_realname_unique")
	}

	database := testdb.Open(t)
	ctx := context.Background()
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": RealnameUniqueVersionID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(rec, "status") != "done" {
		t.Fatalf("e_realname_unique 状态=%s", store.Str(rec, "status"))
	}
	got, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	if got != RequiredSchemaVersion {
		t.Fatalf("模式版本=%s 需要 %s", got, RequiredSchemaVersion)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	cur, err := database.C("sys_user").Indexes().List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var idxs []bson.M
	if err := cur.All(ctx, &idxs); err != nil {
		t.Fatal(err)
	}
	haveID, haveSN := false, false
	for _, idx := range idxs {
		switch store.Str(idx, "name") {
		case "uk_realname_id_number":
			haveID = true
		case "uk_realname_student_no":
			haveSN = true
		}
	}
	if !haveID || !haveSN {
		t.Fatal("默认 up 后应建好实名部分唯一索引")
	}
}
