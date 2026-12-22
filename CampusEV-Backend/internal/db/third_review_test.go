package db

import (
	"context"
	"os"
	"testing"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestRestoreDropsBlockingUniqueIndexThenRestoresBackupIndexes(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_u").InsertMany(ctx, []any{
		bson.M{"_id": int64(1), "v": int64(1)},
		bson.M{"_id": int64(2), "v": int64(1)},
	}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_u"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_u").UpdateOne(ctx, bson.M{"_id": int64(2)}, bson.M{"$set": bson.M{"v": int64(2)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_u").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "v", Value: 1}}, Options: options.Index().SetName("uk_v").SetUnique(true),
	}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	n, _ := database.Count("it_u", bson.M{"v": int64(1)})
	if n != 2 {
		t.Fatalf("恢复后应回到两行相同旧值，得到 %d", n)
	}
}

func TestRestoreKeepsDefaultStrictValidator(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, "it_val"); err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.RunCommand(ctx, bson.D{
		{Key: "collMod", Value: "it_val"},
		{Key: "validator", Value: bson.M{"x": bson.M{"$gt": 0}}},
	}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_val").InsertOne(ctx, bson.M{"_id": int64(1), "x": 1}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_val"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.RunCommand(ctx, bson.D{
		{Key: "collMod", Value: "it_val"},
		{Key: "validationLevel", Value: "off"},
	}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_val").InsertOne(ctx, bson.M{"_id": int64(2), "x": 0}); err == nil {
		t.Fatal("恢复后默认严格校验应继续拒绝非法文档")
	}
}

func TestNextBatchHandlesMixedIDTypes(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_mix").InsertMany(ctx, []any{
		bson.M{"_id": int64(1), "applied": int64(0)},
		bson.M{"_id": "s2", "applied": int64(0)},
	}); err != nil {
		t.Fatal(err)
	}
	ver := countingVersion("it_mix", "it_mix")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	docs, err := database.Find("it_mix", bson.M{}, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 {
		t.Fatalf("应处理 2 条，得到 %d", len(docs))
	}
	for _, doc := range docs {
		if store.Int64(doc, "applied") != 1 {
			t.Fatalf("混合主键漏处理: %#v", doc)
		}
	}
}

func TestPendingDocsBlockCompletion(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_pending").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	ver := Version{
		ID: "it_pending", Collections: []string{"it_pending"},
		Pending: map[string]bson.M{"it_pending": {"applied": int64(0)}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			return nil
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("仍有迁移前文档时不能标记完成")
	}
}

func TestMarkBatchRequiredWhenSaveProgressRemoved(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	for i := int64(1); i <= 3; i++ {
		if _, err := database.C("it_mark").InsertOne(ctx, bson.M{"_id": i, "applied": int64(0)}); err != nil {
			t.Fatal(err)
		}
	}
	ver := countingVersion("it_mark", "it_mark")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, StopAfter: 1, Versions: []Version{ver}}
	ResumeCrashAfter = "marked"
	func() {
		defer func() { _ = recover() }()
		_ = Up(ctx, database, opts)
	}()
	ResumeCrashAfter = ""
	rec, err := database.FindOne(migrationColl, bson.M{"_id": ver.ID})
	if err != nil {
		t.Fatal(err)
	}
	if store.Int64(rec, "processed") != 1 {
		t.Fatalf("MarkBatch 后进度 processed=%d，SaveProgress 必须真正落盘", store.Int64(rec, "processed"))
	}
}

func TestRestoreRejectsDifferentBackupWhileRestoring(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "old"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	idA, err := BackupCollections(ctx, database, []string{"it_a"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_c").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "c"}); err != nil {
		t.Fatal(err)
	}
	idC, err := BackupCollections(ctx, database, []string{"it_c"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "new"}})
	RestoreCrashAfter = "coll:it_a"
	func() {
		defer func() { _ = recover() }()
		_ = RestoreBackup(ctx, database, root, idA, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()})
	}()
	RestoreCrashAfter = ""
	if err := RestoreBackup(ctx, database, root, idC, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("恢复中换备份应拒绝")
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatal("换备份失败后仍应禁止启动")
	}
}

func TestDownRequiresConfirmAndRestoresLatestUpBackup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ver := countingVersion("ver_down", "it_a")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"note": "later"}}); err != nil {
		t.Fatal(err)
	}
	if err := Down(ctx, database, opts); err == nil {
		t.Fatal("未确认的 down 应拒绝")
	}
	opts.ConfirmDown = true
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	if store.Int64(doc, "applied") != 0 || store.Str(doc, "note") != "" {
		t.Fatal("down 应回到最近一次 up 的备份")
	}
}

func TestLiveRestoreCannotBePreempted(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "old"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.CreateCollection(ctx, controlColl); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C(controlColl).InsertOne(ctx, bson.M{
		"_id": controlStateID, "status": statusRestoring, "run_id": "live-restore",
		"backup_id": id, "holder": "live-owner", "pid": os.Getpid(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("活动恢复不应被抢占")
	}
	st, err := database.FindOne(controlColl, bson.M{"_id": controlStateID})
	if err != nil || store.Str(st, "holder") != "live-owner" {
		t.Fatal("抢占失败后持有者应保持不变")
	}
}

func TestLaterVersionMigratingBlocksStartup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_next").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	ver := countingVersion("v7_next", "it_next")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, StopAfter: 1, Versions: []Version{v6SchemaVersion(), ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("后续版本应在第一批后中断")
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatal("后续版本迁移中时旧服务不应启动")
	}
	if err := Stamp(database, opts); err == nil {
		t.Fatal("后续版本迁移中时 stamp 应拒绝")
	}
}

func TestRestoreAcceptsRunningLatestVersionBackup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	v1 := countingVersion("ver_a", "it_a")
	v2 := countingVersion("ver_b", "it_b")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root, BatchSize: 1, Versions: []Version{v1, v2}}
	if err := Up(ctx, database, Options{MongoURI: opts.MongoURI, DBName: opts.DBName, BackupRoot: root, Versions: []Version{v1}}); err != nil {
		t.Fatal(err)
	}
	opts.StopAfter = 1
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("第二版应中断")
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": "ver_b"})
	if err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, store.Str(rec, "backup_id"), opts); err != nil {
		t.Fatalf("未完成的最新版本应能用本次备份回退: %v", err)
	}
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Int64(b, "applied") != 0 {
		t.Fatal("回退后第二版数据应回到备份")
	}
}

func TestSecondUpUsesFreshBackup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ver := countingVersion("ver_fresh", "it_a")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	opts.ConfirmDown = true
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"note": "keep"}}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := Down(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	if store.Str(doc, "note") != "keep" {
		t.Fatal("第二次 up 复用了旧备份，中间更新丢失")
	}
}
