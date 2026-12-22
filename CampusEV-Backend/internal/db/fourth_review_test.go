package db

import (
	"context"
	"testing"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func TestMissingPendingRefusesUpAndLeavesVersionUnchanged(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_missing_pending").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	before, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	ver := Version{
		ID: "it_missing_pending", Collections: []string{"it_missing_pending"},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			return nil
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("漏填 Pending 时 up 应拒绝执行")
	}
	after, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("漏填 Pending 后模式版本从 %q 变成 %q", before, after)
	}
	rec, err := loadRecord(database, ver.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil && store.Str(rec, "status") == "done" {
		t.Fatal("漏填 Pending 后版本被标成 done")
	}
	doc, err := database.FindOne("it_missing_pending", bson.M{"_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if store.Int64(doc, "applied") != 0 {
		t.Fatal("漏填 Pending 后业务文档被改写")
	}
}

func TestEmptyApplyWithPendingDocsCannotMarkDone(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_empty_apply").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	ver := Version{
		ID: "it_empty_apply", Collections: []string{"it_empty_apply"},
		Pending: map[string]bson.M{"it_empty_apply": {"applied": int64(0)}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			return nil
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("Apply 空跑但仍有待迁文档时不能标成 done")
	}
	rec, err := loadRecord(database, ver.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil && store.Str(rec, "status") == "done" {
		t.Fatal("仍有待迁文档时版本被标成 done")
	}
	got, err := CurrentSchemaVersion(database)
	if err != nil {
		t.Fatal(err)
	}
	if got == ver.ID {
		t.Fatal("仍有待迁文档时不应登记该版本")
	}
}
