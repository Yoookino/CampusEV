package db

import (
	"context"
	"os"
	"testing"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func TestMigrateRefuseNonLocalWrite(t *testing.T) {
	database := testdb.Open(t)
	err := Up(context.Background(), database, Options{
		MongoURI: "mongodb://203.0.113.10:27017/?replicaSet=rs0",
		DBName:   database.MDB.Name(),
	})
	if err == nil {
		t.Fatal("非本地库应拒绝写入")
	}
}

func TestMigrateResumeAfterInterrupt(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	for i := int64(1); i <= 5; i++ {
		if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": i, "n": i}); err != nil {
			t.Fatal(err)
		}
	}
	backupRoot := t.TempDir()
	ver := Version{
		ID:          "it_batch",
		Collections: []string{"it_batch"},
		Pending:     map[string]bson.M{"it_batch": {"done": bson.M{"$ne": true}}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			for {
				docs, err := run.NextBatch(ctx, "it_batch", bson.M{"done": bson.M{"$ne": true}})
				if err != nil {
					return err
				}
				if len(docs) == 0 {
					return nil
				}
				for _, doc := range docs {
					if _, err := db.SetCtx(ctx, "it_batch", bson.M{"_id": doc["_id"]}, bson.M{"done": true}); err != nil {
						return err
					}
				}
				if err := run.MarkBatch(docs); err != nil {
					return err
				}
			}
		},
	}
	opts := Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(),
		BackupRoot: backupRoot, BatchSize: 2, StopAfter: 1, Versions: []Version{ver},
	}
	err := Up(ctx, database, opts)
	if err == nil {
		t.Fatal("应在第一批后中断")
	}
	done, _ := database.Count("it_batch", bson.M{"done": true})
	if done != 2 {
		t.Fatalf("中断后应完成 2 条，得到 %d", done)
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": "it_batch"})
	if err != nil {
		t.Fatal("中断后应已持久化进度")
	}
	if store.Int64(rec, "processed") != 2 {
		t.Fatalf("中断后进度 processed=%d，SaveProgress 必须真正落盘", store.Int64(rec, "processed"))
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	done, _ = database.Count("it_batch", bson.M{"done": true})
	if done != 5 {
		t.Fatalf("续跑后应完成 5 条，得到 %d", done)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	again, _ := database.Count("it_batch", bson.M{"done": true})
	if again != 5 {
		t.Fatal("重复执行不应改已完成文档计数")
	}
	rec, err = database.FindOne(migrationColl, bson.M{"_id": "it_batch"})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(rec, "status") != "done" {
		t.Fatalf("重复执行后状态=%s", store.Str(rec, "status"))
	}
}

func TestBackupAndRestore(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{"_id": int64(1), "user_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("legacy_ev_wallet").InsertOne(ctx, bson.M{"_id": int64(1), "keep": true}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"sys_user"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Set("sys_user", bson.M{"user_id": int64(1)}, bson.M{"mark": "after"}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	doc, err := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if store.Str(doc, "mark") != "before" {
		t.Fatalf("恢复后 mark=%s", store.Str(doc, "mark"))
	}
	n, _ := database.Count("legacy_ev_wallet", bson.M{"keep": true})
	if n != 1 {
		t.Fatal("恢复不应改 legacy 集合")
	}
}

func TestEmptyDBInitWithMigrateAndSeed(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	opts := Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(),
		BackupRoot: t.TempDir(),
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	if err := Seed(database); err != nil {
		t.Fatal(err)
	}
	n, err := database.Count("sys_user", bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("空库经迁移和种子后应有用户")
	}
}

func TestRefuseUnsafeV6Rename(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("ev_wallet").InsertOne(ctx, bson.M{"_id": int64(1), "user_id": int64(1), "balance": 1.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("legacy_ev_wallet").InsertOne(ctx, bson.M{"_id": int64(1), "keep": true}); err != nil {
		t.Fatal(err)
	}
	err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()})
	if err == nil {
		t.Fatal("未去掉 dropTarget 前应拒绝执行旧集合改名")
	}
	n, _ := database.Count("legacy_ev_wallet", bson.M{"keep": true})
	if n != 1 {
		t.Fatal("拒绝改名后 legacy 集合应保持不变")
	}
	n, _ = database.Count("ev_wallet", bson.M{})
	if n != 1 {
		t.Fatal("拒绝改名后旧集合应保持不变")
	}
}

func TestStampDoesNotMutateBusinessData(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.C("ev_schema_flag").Drop(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "doc_model_v6", "k": "doc_model_v6", "v": "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{"_id": int64(1), "user_id": int64(1), "mark": "keep"}); err != nil {
		t.Fatal(err)
	}
	if err := Stamp(database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	doc, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.Str(doc, "mark") != "keep" {
		t.Fatal("stamp 改动了业务数据")
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatal("stamp 只登记 v6_schema，后续版本完成前不能按新版本启动")
	}
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	doc, _ = database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.Str(doc, "mark") != "keep" {
		t.Fatal("stamp 之后的后续迁移改动了无关业务字段")
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	testdb.RequireLocalForMain()
	os.Exit(m.Run())
}
