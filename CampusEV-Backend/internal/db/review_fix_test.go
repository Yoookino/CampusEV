package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestBackupRestoreKeepsIndexesValidatorsEmptyAndTypes(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, "it_a", options.CreateCollection().SetValidator(bson.M{
		"$jsonSchema": bson.M{"bsonType": "object", "required": bson.A{"mark"}},
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_a").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "mark", Value: 1}}, Options: options.Index().SetUnique(true).SetName("uniq_mark"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_a").InsertMany(ctx, []any{
		bson.M{"_id": int32(1), "mark": "a", "n": int32(7)},
		bson.M{"_id": int64(2), "mark": "b", "n": int64(8)},
		bson.M{"_id": int64(3), "mark": "c", "n": primitive.NewDecimal128(1, 0)},
		bson.M{"_id": int64(4), "mark": "d", "when": primitive.DateTime(1)},
		bson.M{"_id": int64(5), "mark": "e", "arr": bson.A{int32(1), "x"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.CreateCollection(ctx, "it_b"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("legacy_ev_wallet").InsertOne(ctx, bson.M{"_id": int64(1), "keep": true}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a", "it_b"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_a").UpdateOne(ctx, bson.M{"_id": int32(1)}, bson.M{"$set": bson.M{"mark": "changed"}}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	idx := indexNames(t, database, "it_a")
	if !idx["uniq_mark"] {
		t.Fatalf("恢复后丢失唯一索引: %v", idx)
	}
	names, err := database.MDB.ListCollectionNames(ctx, bson.M{"name": "it_b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatal("恢复后空集合消失")
	}
	if err := database.C("it_a").FindOne(ctx, bson.M{"mark": "a"}).Err(); err != nil {
		t.Fatal(err)
	}
	_, err = database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(99)})
	if err == nil {
		t.Fatal("恢复后校验器应继续拒绝缺字段文档")
	}
	n, _ := database.Count("legacy_ev_wallet", bson.M{"keep": true})
	if n != 1 {
		t.Fatal("恢复改动了 legacy")
	}
}

func TestRestoreRejectsMissingFileWithoutPartialWrite(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a", "it_b"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	_, _ = database.C("it_b").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	if err := os.Remove(filepath.Join(root, id, "it_b.json")); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("缺文件时应拒绝恢复")
	}
	a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Str(a, "mark") != "after" || store.Str(b, "mark") != "after" {
		t.Fatalf("缺文件恢复留下半份数据: a=%s b=%s", store.Str(a, "mark"), store.Str(b, "mark"))
	}
}

func TestRestoreThenUpDoesNotAllowEmptyStartup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": RequiredSchemaVersion})
	if err != nil {
		t.Fatal(err)
	}
	backupID := store.Str(rec, "backup_id")
	if backupID == "" {
		t.Fatal("缺少 backup_id")
	}
	if err := RestoreBackup(ctx, database, opts.BackupRoot, backupID, opts); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err == nil {
		names, _ := database.MDB.ListCollectionNames(ctx, bson.M{"name": "sys_user"})
		t.Fatalf("回滚到最近一次迁移前状态后不应允许启动, sys_user=%v", names)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	names, _ := database.MDB.ListCollectionNames(ctx, bson.M{"name": "sys_user"})
	if len(names) != 1 {
		t.Fatal("恢复后再次迁移应保留业务集合")
	}
}

func TestResumeRequiresCompleteBackupManifest(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	for i := int64(1); i <= 3; i++ {
		if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": i, "applied": int64(0)}); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	ver := countingVersion("it_resume_manifest", "it_batch")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root, BatchSize: 1, StopAfter: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应中断")
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": ver.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, store.Str(rec, "backup_id"), "manifest.json")); err != nil {
		t.Fatal(err)
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("缺少备份清单时不应续跑成功")
	}
}

func TestMigrateResumeAcrossCollections(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(7), "done": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "done": false}); err != nil {
		t.Fatal(err)
	}
	ver := Version{
		ID: "it_multi", Collections: []string{"it_a", "it_b"},
		Pending: map[string]bson.M{
			"it_a": {"done": bson.M{"$ne": true}},
			"it_b": {"done": bson.M{"$ne": true}},
		},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			for _, coll := range []string{"it_a", "it_b"} {
				for {
					docs, err := run.NextBatch(ctx, coll, bson.M{"done": bson.M{"$ne": true}})
					if err != nil {
						return err
					}
					if len(docs) == 0 {
						break
					}
					for _, doc := range docs {
						if _, err := db.C(coll).UpdateOne(ctx, bson.M{"_id": doc["_id"], "done": bson.M{"$ne": true}}, bson.M{"$set": bson.M{"done": true}}); err != nil {
							return err
						}
					}
					if err := run.MarkBatch(docs); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, StopAfter: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应在第一批后中断")
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	b, err := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if b["done"] != true {
		t.Fatalf("跨集合续跑漏处理 B: %#v", b["done"])
	}
}

func TestMigrateResumeRequiresPersistedProgress(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	for i := int64(1); i <= 4; i++ {
		if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": i, "applied": int64(0)}); err != nil {
			t.Fatal(err)
		}
	}
	ver := countingVersion("it_progress", "it_batch")
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 2, StopAfter: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应中断")
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": ver.ID})
	if err != nil {
		t.Fatal("中断后应已持久化进度")
	}
	if store.Int64(rec, "processed") != 2 {
		t.Fatalf("中断后进度 processed=%d", store.Int64(rec, "processed"))
	}
	opts.StopAfter = 0
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	docs, err := database.Find("it_batch", bson.M{}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		if store.Int64(doc, "applied") != 1 {
			t.Fatalf("文档 %v 被执行 %d 次", doc["_id"], store.Int64(doc, "applied"))
		}
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	docs, _ = database.Find("it_batch", bson.M{}, nil, 0, 0)
	for _, doc := range docs {
		if store.Int64(doc, "applied") != 1 {
			t.Fatal("重复执行再次改写了文档")
		}
	}
}

func TestMigrateWriteBeforeCheckpointIsIdempotent(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	crash := true
	ver := Version{
		ID: "it_crash", Collections: []string{"it_batch"},
		Pending: map[string]bson.M{"it_batch": {"applied": int64(0)}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			docs, err := run.NextBatch(ctx, "it_batch", bson.M{})
			if err != nil {
				return err
			}
			for _, doc := range docs {
				if _, err := db.C("it_batch").UpdateOne(ctx, bson.M{"_id": doc["_id"], "applied": int64(0)}, bson.M{"$inc": bson.M{"applied": int64(1)}}); err != nil {
					return err
				}
			}
			if crash {
				crash = false
				return ErrInterrupted
			}
			return run.MarkBatch(docs)
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应在断点前中断")
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc, _ := database.FindOne("it_batch", bson.M{"_id": int64(1)})
	if store.Int64(doc, "applied") != 1 {
		t.Fatalf("写成功但断点未记时重跑次数=%d，期望幂等后仍为 1", store.Int64(doc, "applied"))
	}
}

func TestUpOnExistingV6DoesNotMutateCoordinates(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "doc_model_v6", "k": "doc_model_v6", "v": "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_vehicle").InsertOne(ctx, bson.M{"_id": int64(1), "car_id": int64(1), "campus_id": int64(1), "license_tag": "TEST001", "plate_nature": 1, "longitude": 0.0, "latitude": 0.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "longitude": 119.4, "latitude": 26.0}); err != nil {
		t.Fatal(err)
	}
	err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()})
	car, _ := database.FindOne("ev_vehicle", bson.M{"car_id": int64(1)})
	if store.Float(car, "longitude") != 0 || store.Float(car, "latitude") != 0 {
		t.Fatal("已是 V6 的库执行 up 改写了零坐标")
	}
	if err == nil {
		t.Fatal("已完成 V6 的库不应通过 up 重跑初始化，应使用 stamp")
	}
}

func TestStampCannotClearBlockedAnomalies(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "doc_model_v6", "k": "doc_model_v6", "v": "1"}); err != nil {
		t.Fatal(err)
	}
	ver := Version{
		ID: "v6_schema", Collections: []string{"sys_user"},
		Pending: map[string]bson.M{},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			return run.LogAnomaly(int64(1), "blocked")
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("有异常应阻止完成")
	}
	if err := Stamp(database, opts); err == nil {
		t.Fatal("stamp 不能把 blocked 版本改成完成")
	}
	rec, _ := database.FindOne(migrationColl, bson.M{"_id": "v6_schema"})
	if store.Str(rec, "status") == "done" {
		t.Fatal("stamp 覆盖了异常版本状态")
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatal("有未决异常时不应允许启动")
	}
}

func TestUpRejectsPersistedAnomaliesAndUnknownVersion(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, anomalyColl); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C(anomalyColl).InsertOne(ctx, bson.M{"version": "v6_schema", "doc_id": int64(1), "message": "orphan"}); err != nil {
		t.Fatal(err)
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("已落库异常未清零时 up 不应成功")
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatal("有未决异常时不应允许启动")
	}

	other := testdb.Open(t)
	if _, err := other.C("ev_schema_flag").InsertOne(ctx, bson.M{"_id": "schema_version", "k": "schema_version", "v": "v9_future"}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, other, Options{MongoURI: testdb.DefaultMongoURI, DBName: other.MDB.Name(), BackupRoot: t.TempDir()}); err == nil {
		t.Fatal("未知更高版本不应被降级")
	}
	got, _ := CurrentSchemaVersion(other)
	if got != "v9_future" {
		t.Fatalf("未知版本被改成 %s", got)
	}
}

func TestStaleMigrateLockCanRecover(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, controlColl); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C(controlColl).InsertOne(ctx, bson.M{
		"_id": controlStateID, "status": statusMigrating, "run_id": "dead-run", "target_version": "v6_schema",
		"holder": "dead-owner", "pid": 999999, "heartbeat": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err != nil {
		t.Fatalf("遗留锁应可恢复: %v", err)
	}
}

func TestSeedRefusesNonEmptyBusinessDB(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := Seed(database); err != nil {
		t.Fatal(err)
	}
	paid, err := database.FindOne("ev_charging_order", bson.M{"order_type": 3})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_charging_order").UpdateOne(ctx, bson.M{"order_id": store.Int64(paid, "order_id")}, bson.M{"$set": bson.M{"charged_quantity": 9.99, "charging_duration": 40.0}})
	if err := Seed(database); err == nil {
		t.Fatal("非空业务库再次 seed 应拒绝")
	}
	again, _ := database.FindOne("ev_charging_order", bson.M{"order_id": store.Int64(paid, "order_id")})
	if store.Float(again, "charged_quantity") != 9.99 {
		t.Fatal("seed 回填改写了已有订单")
	}
}

func TestPrecheckReportsWalletMismatchesAndPlanPrices(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "wallet": bson.M{"balance": 3.0},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(2), "user_id": int64(2), "wallet": bson.M{"balance": 1.01},
		"realname": bson.M{"status": 1, "id_number": "ID2", "student_no": "S2"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(2), "amount": 1.00, "txn_type": 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_maintenance_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "plans": bson.A{bson.M{"id": int64(1), "price": 1.234}},
	}); err != nil {
		t.Fatal(err)
	}
	rep, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.TxnOK {
		t.Fatal("预检应实际验证事务")
	}
	if rep.WalletMismatchUsers != 2 {
		t.Fatalf("余额差异漏报: %d", rep.WalletMismatchUsers)
	}
	if rep.MoneyOverTwoDecimals["ev_maintenance_station.plans.price"] == 0 {
		t.Fatal("预检未覆盖维保方案价格")
	}
}

func TestRestoreRejectsCorruptFileWithoutPartialWrite(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a", "it_b"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	_, _ = database.C("it_b").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	if err := os.WriteFile(filepath.Join(root, id, "it_b.json"), []byte("{not-json"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("坏数据应拒绝恢复")
	}
	a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Str(a, "mark") != "after" || store.Str(b, "mark") != "after" {
		t.Fatalf("坏数据恢复留下半份数据: a=%s b=%s", store.Str(a, "mark"), store.Str(b, "mark"))
	}
}

func TestRestoreMidWriteRollsBackOrBlocksStartup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a", "it_b"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	_, _ = database.C("it_b").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	RestoreAbortAfter = 1
	t.Cleanup(func() { RestoreAbortAfter = 0 })
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("写入中途失败应返回错误")
	}
	a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Str(a, "mark") != "after" || store.Str(b, "mark") != "after" {
		if err := RequireSchemaVersion(database); err == nil {
			t.Fatalf("恢复中途失败后既未回到操作前，也未禁止启动: a=%s b=%s", store.Str(a, "mark"), store.Str(b, "mark"))
		}
	}
	RestoreAbortAfter = 0
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	a, _ = database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ = database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Str(a, "mark") != "before" || store.Str(b, "mark") != "before" {
		t.Fatal("失败后重试恢复应回到备份内容")
	}
}

func TestLiveMigrateLockRejected(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, controlColl); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C(controlColl).InsertOne(ctx, bson.M{
		"_id": controlStateID, "status": statusMigrating, "run_id": "live-run", "target_version": "v6_schema",
		"holder": "live-owner", "pid": os.Getpid(), "heartbeat": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err == nil {
		t.Fatal("仍存活的锁应拒绝并发迁移")
	}
}

func countingVersion(id, coll string) Version {
	return Version{
		ID: id, Collections: []string{coll},
		Pending: map[string]bson.M{coll: {"applied": int64(0)}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			for {
				docs, err := run.NextBatch(ctx, coll, bson.M{})
				if err != nil {
					return err
				}
				if len(docs) == 0 {
					return nil
				}
				for _, doc := range docs {
					if _, err := db.C(coll).UpdateOne(ctx, bson.M{"_id": doc["_id"], "applied": int64(0)}, bson.M{"$inc": bson.M{"applied": int64(1)}}); err != nil {
						return err
					}
				}
				if err := run.MarkBatch(docs); err != nil {
					return err
				}
			}
		},
	}
}

func indexNames(t *testing.T, database *store.DB, coll string) map[string]bool {
	t.Helper()
	cur, err := database.C(coll).Indexes().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var docs []bson.M
	if err := cur.All(context.Background(), &docs); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, d := range docs {
		out[store.Str(d, "name")] = true
	}
	return out
}
