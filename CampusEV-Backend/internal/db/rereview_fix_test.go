package db

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestRestoreCrashOnStartableDBBlocksStartup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "code": "OLD", "name": "old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_city").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "code": "OLD", "name": "old"}); err != nil {
		t.Fatal(err)
	}
	id, err := BackupCollections(ctx, database, nil, opts.BackupRoot, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_school").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"name": "new"}})
	_, _ = database.C("ev_city").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"name": "new"}})

	RestoreCrashAfter = "coll:sys_user"
	t.Cleanup(func() { RestoreCrashAfter = "" })
	func() {
		defer func() { _ = recover() }()
		_ = RestoreBackup(ctx, database, opts.BackupRoot, id, opts)
	}()
	RestoreCrashAfter = ""

	school, _ := database.FindOne("ev_school", bson.M{"id": int64(1)})
	city, _ := database.FindOne("ev_city", bson.M{"id": int64(1)})
	schoolName, cityName := store.Str(school, "name"), store.Str(city, "name")
	startupErr := RequireSchemaVersion(database)
	mixed := schoolName != cityName
	if mixed && startupErr == nil {
		t.Fatalf("恢复中途退出后半新半旧仍可启动: school=%s city=%s", schoolName, cityName)
	}
	if startupErr == nil && schoolName == "new" && cityName == "new" {
		t.Fatal("未完成的恢复不应表现为已回到备份却仍是新值")
	}
	if err := RestoreBackup(ctx, database, opts.BackupRoot, id, opts); err != nil {
		t.Fatalf("中断后重试恢复应成功: %v", err)
	}
	school, _ = database.FindOne("ev_school", bson.M{"id": int64(1)})
	city, _ = database.FindOne("ev_city", bson.M{"id": int64(1)})
	if store.Str(school, "name") != "old" || store.Str(city, "name") != "old" {
		t.Fatal("重试恢复后应回到完整旧状态")
	}
	if err := RequireSchemaVersion(database); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRefusesLiveMigrateLock(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	if err := database.MDB.CreateCollection(ctx, controlColl); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C(controlColl).InsertOne(ctx, bson.M{
		"_id": controlStateID, "status": statusMigrating, "run_id": "live-run", "target_version": "next",
		"holder": "live-owner", "pid": os.Getpid(), "heartbeat": time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("有活动迁移锁时恢复应拒绝")
	}
	lock, err := database.FindOne(controlColl, bson.M{"_id": controlStateID})
	if err != nil || store.Str(lock, "holder") != "live-owner" {
		t.Fatal("恢复清掉了别人的锁")
	}
	doc, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	if store.Str(doc, "mark") != "after" {
		t.Fatal("拒绝恢复后不应改数据")
	}
}

func TestRestoreRejectsManifestMissingItem(t *testing.T) {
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
	manPath := filepath.Join(root, id, "manifest.json")
	raw, err := os.ReadFile(manPath)
	if err != nil {
		t.Fatal(err)
	}
	var man map[string]any
	if err := json.Unmarshal(raw, &man); err != nil {
		t.Fatal(err)
	}
	items, _ := man["items"].([]any)
	kept := make([]any, 0, len(items))
	for _, item := range items {
		m, _ := item.(map[string]any)
		if m["name"] == "it_b" {
			continue
		}
		kept = append(kept, item)
	}
	man["items"] = kept
	out, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(manPath, out, 0644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("清单缺项应拒绝恢复")
	}
	a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	if store.Str(a, "mark") != "after" || store.Str(b, "mark") != "after" {
		t.Fatalf("缺项恢复留下半份数据: a=%s b=%s", store.Str(a, "mark"), store.Str(b, "mark"))
	}
}

func TestRestoreRebuildsCompoundIndexOnEmptyTarget(t *testing.T) {
	src := testdb.Open(t)
	ctx := context.Background()
	if err := src.MDB.CreateCollection(ctx, "it_idx"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.C("it_idx").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "z", Value: 1}, {Key: "a", Value: -1}},
		Options: options.Index().SetName("za_compound"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.C("it_idx").InsertOne(ctx, bson.M{"_id": int64(1), "z": 1, "a": 2}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, src, []string{"it_idx"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	dst := testdb.Open(t)
	if err := RestoreBackup(ctx, dst, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: dst.MDB.Name()}); err != nil {
		t.Fatalf("空目标应能重建复合索引: %v", err)
	}
	keys := indexKeyDoc(t, dst, "it_idx", "za_compound")
	if len(keys) != 2 || keys[0].Key != "z" || keys[1].Key != "a" {
		t.Fatalf("复合索引键顺序未还原: %#v", keys)
	}
}

func TestRestoreRejectsSameNameDifferentIndexKeys(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_idx").InsertOne(ctx, bson.M{"_id": int64(1), "a": 1, "b": 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_idx").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "a", Value: 1}}, Options: options.Index().SetName("same_name"),
	}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_idx"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_idx").Indexes().DropOne(ctx, "same_name"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_idx").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "b", Value: 1}}, Options: options.Index().SetName("same_name"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		keys := indexKeyDoc(t, database, "it_idx", "same_name")
		t.Fatalf("同名不同键索引应在改库前拒绝，实际键=%#v", keys)
	}
}

func TestRestoreRemovesValidatorAddedAfterBackup(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := database.MDB.CreateCollection(ctx, "it_val"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_val").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_val"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.MDB.RunCommand(ctx, bson.D{
		{Key: "collMod", Value: "it_val"},
		{Key: "validator", Value: bson.M{"$jsonSchema": bson.M{"bsonType": "object", "required": bson.A{"mark"}}}},
		{Key: "validationLevel", Value: "strict"},
	}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	if collectionHasValidator(t, database, "it_val") {
		t.Fatal("备份时没有校验器，恢复后不应留下后加的校验器")
	}
}

func TestRestoreRefusesNonLatestVersion(t *testing.T) {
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
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root, Versions: []Version{v1, v2}}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	rec, err := database.FindOne(migrationColl, bson.M{"_id": "ver_a"})
	if err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, store.Str(rec, "backup_id"), opts); err == nil {
		a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
		b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
		_ = Up(ctx, database, opts)
		a2, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
		b2, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
		t.Fatalf("非末版回滚应拒绝，恢复后 A=%d B=%d，再 up 后 A=%d B=%d",
			store.Int64(a, "applied"), store.Int64(b, "applied"),
			store.Int64(a2, "applied"), store.Int64(b2, "applied"))
	}
}

func TestResumeDoesNotOverwriteUnrelatedEdit(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
		t.Fatal(err)
	}
	crash := true
	ver := Version{
		ID: "it_unrelated", Collections: []string{"it_batch"},
		Pending: map[string]bson.M{"it_batch": {"applied": int64(0)}},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			docs, err := run.NextBatch(ctx, "it_batch", bson.M{})
			if err != nil {
				return err
			}
			if crash {
				crash = false
				return ErrInterrupted
			}
			for _, doc := range docs {
				if _, err := db.C("it_batch").UpdateOne(ctx, bson.M{"_id": doc["_id"], "applied": int64(0)}, bson.M{"$inc": bson.M{"applied": int64(1)}}); err != nil {
					return err
				}
			}
			return run.MarkBatch(docs)
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("应在未写入时中断")
	}
	if _, err := database.C("it_batch").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"note": "keep-me"}}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatal(err)
	}
	doc, _ := database.FindOne("it_batch", bson.M{"_id": int64(1)})
	if store.Str(doc, "note") != "keep-me" {
		t.Fatal("续跑用旧文档覆盖了中断期间的无关更新")
	}
}

func TestAnomalyClearRetriesOnce(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	ver := Version{
		ID: "it_clean", Collections: []string{"it_batch"},
		Pending: map[string]bson.M{},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			n, err := db.Count("it_batch", bson.M{})
			if err != nil {
				return err
			}
			if n == 0 {
				return run.LogAnomaly(int64(1), "need-clean")
			}
			return nil
		},
	}
	opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), Versions: []Version{ver}}
	if err := Up(ctx, database, opts); err == nil {
		t.Fatal("有异常应阻止完成")
	}
	if _, err := database.C(anomalyColl).DeleteMany(ctx, bson.M{"version": "it_clean"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": int64(1), "ok": true}); err != nil {
		t.Fatal(err)
	}
	if err := Up(ctx, database, opts); err != nil {
		t.Fatalf("清掉异常后第一次重试应成功: %v", err)
	}
}

func TestPrecheckCountsEachIDMismatchOnce(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("ev_school").InsertMany(ctx, []any{
		bson.M{"_id": int64(1), "id": int64(1), "code": "A"},
		bson.M{"_id": int64(2), "id": int64(1), "code": "B"},
	}); err != nil {
		t.Fatal(err)
	}
	rep, err := Precheck(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	if rep.IDMismatches["ev_school"] != 1 {
		t.Fatalf("一条主键不等应只计一次，得到 %d", rep.IDMismatches["ev_school"])
	}
}

func TestSeedRefusesCampusWithoutUsers(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if err := Up(ctx, database, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "name": "bait"}); err != nil {
		t.Fatal(err)
	}
	before, _ := database.Count("ev_school", bson.M{})
	if err := Seed(database); err == nil {
		t.Fatal("已有校区的库 seed 应拒绝")
	}
	after, _ := database.Count("ev_school", bson.M{})
	if after != before {
		t.Fatalf("seed 在拒绝前写入了学校: %d -> %d", before, after)
	}
}

func TestRestoreStepInterruptsStayConsistent(t *testing.T) {
	steps := []string{"locked", "validated", "marked", "coll:ev_school", "coll:sys_user", "coll:ev_city", "verified"}
	for _, step := range steps {
		t.Run(step, func(t *testing.T) {
			database := testdb.Open(t)
			ctx := context.Background()
			opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir()}
			if err := Up(ctx, database, opts); err != nil {
				t.Fatal(err)
			}
			if _, err := database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "code": "S1", "name": "old"}); err != nil {
				t.Fatal(err)
			}
			if _, err := database.C("ev_city").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "code": "C1", "name": "old"}); err != nil {
				t.Fatal(err)
			}
			id, err := BackupCollections(ctx, database, nil, opts.BackupRoot, "manual")
			if err != nil {
				t.Fatal(err)
			}
			_, _ = database.C("ev_school").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"name": "new"}})
			_, _ = database.C("ev_city").UpdateOne(ctx, bson.M{"id": int64(1)}, bson.M{"$set": bson.M{"name": "new"}})
			RestoreCrashAfter = step
			func() {
				defer func() { _ = recover() }()
				_ = RestoreBackup(ctx, database, opts.BackupRoot, id, opts)
			}()
			RestoreCrashAfter = ""
			school, _ := database.FindOne("ev_school", bson.M{"id": int64(1)})
			city, _ := database.FindOne("ev_city", bson.M{"id": int64(1)})
			sm, cm := store.Str(school, "name"), store.Str(city, "name")
			completeOld := sm == "old" && cm == "old"
			completeNew := sm == "new" && cm == "new"
			if !completeOld && !completeNew {
				if err := RequireSchemaVersion(database); err == nil {
					t.Fatalf("步骤 %s 中断后半新半旧仍可启动: school=%s city=%s", step, sm, cm)
				}
			}
			if err := RestoreBackup(ctx, database, opts.BackupRoot, id, opts); err != nil {
				t.Fatal(err)
			}
			school, _ = database.FindOne("ev_school", bson.M{"id": int64(1)})
			city, _ = database.FindOne("ev_city", bson.M{"id": int64(1)})
			if store.Str(school, "name") != "old" || store.Str(city, "name") != "old" {
				t.Fatal("重试后应是完整旧备份状态")
			}
			if err := RequireSchemaVersion(database); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func assertRestoreInterruptState(t *testing.T, database *store.DB, old, new string) {
	t.Helper()
	a, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	b, _ := database.FindOne("it_b", bson.M{"_id": int64(1)})
	am, bm := store.Str(a, "mark"), store.Str(b, "mark")
	completeOld := am == old && bm == old
	completeNew := am == new && bm == new
	if completeOld || completeNew {
		return
	}
	if err := RequireSchemaVersion(database); err == nil {
		t.Fatalf("半新半旧却允许启动: a=%s b=%s", am, bm)
	}
}

func indexKeyDoc(t *testing.T, database *store.DB, coll, name string) bson.D {
	t.Helper()
	cur, err := database.C(coll).Indexes().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for cur.Next(context.Background()) {
		var raw bson.Raw
		if err := cur.Decode(&raw); err != nil {
			t.Fatal(err)
		}
		if raw.Lookup("name").StringValue() != name {
			continue
		}
		var key bson.D
		if err := bson.Unmarshal(raw.Lookup("key").Document(), &key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	t.Fatalf("找不到索引 %s", name)
	return nil
}

func TestRestoreRebuildsUniquePartialTTLIndexes(t *testing.T) {
	src := testdb.Open(t)
	ctx := context.Background()
	if err := src.MDB.CreateCollection(ctx, "it_idx"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.C("it_idx").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("uk_code").SetUnique(true)},
		{Keys: bson.D{{Key: "campus_id", Value: 1}, {Key: "status", Value: -1}}, Options: options.Index().SetName("partial_campus").SetPartialFilterExpression(bson.M{"status": bson.M{"$gt": 0}})},
		{Keys: bson.D{{Key: "expire_at", Value: 1}}, Options: options.Index().SetName("ttl_expire").SetExpireAfterSeconds(0)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.C("it_idx").InsertOne(ctx, bson.M{"_id": int64(1), "code": "A", "campus_id": 1, "status": 1}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, src, []string{"it_idx"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	dst := testdb.Open(t)
	if err := RestoreBackup(ctx, dst, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: dst.MDB.Name()}); err != nil {
		t.Fatal(err)
	}
	uk := indexKeyDoc(t, dst, "it_idx", "uk_code")
	if len(uk) != 1 || uk[0].Key != "code" {
		t.Fatalf("唯一索引未还原: %#v", uk)
	}
	partial := indexKeyDoc(t, dst, "it_idx", "partial_campus")
	if len(partial) != 2 || partial[0].Key != "campus_id" || partial[1].Key != "status" {
		t.Fatalf("部分索引键顺序未还原: %#v", partial)
	}
	ttl := indexKeyDoc(t, dst, "it_idx", "ttl_expire")
	if len(ttl) != 1 || ttl[0].Key != "expire_at" {
		t.Fatalf("TTL 索引未还原: %#v", ttl)
	}
}

func TestRestoreRejectsMissingChecksum(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "before"}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	id, err := BackupCollections(ctx, database, []string{"it_a"}, root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "after"}})
	manPath := filepath.Join(root, id, "manifest.json")
	raw, err := os.ReadFile(manPath)
	if err != nil {
		t.Fatal(err)
	}
	var man map[string]any
	if err := json.Unmarshal(raw, &man); err != nil {
		t.Fatal(err)
	}
	items, _ := man["items"].([]any)
	for _, item := range items {
		m, _ := item.(map[string]any)
		if m["name"] == "it_a" {
			m["sha256"] = ""
		}
	}
	out, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(manPath, out, 0644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err == nil {
		t.Fatal("缺少校验和应拒绝恢复")
	}
	doc, _ := database.FindOne("it_a", bson.M{"_id": int64(1)})
	if store.Str(doc, "mark") != "after" {
		t.Fatal("缺校验和的恢复不应改数据")
	}
}

func TestResumeStepInterruptsStayConsistent(t *testing.T) {
	steps := []string{"next_batch", "marked"}
	for _, step := range steps {
		t.Run(step, func(t *testing.T) {
			database := testdb.Open(t)
			ctx := context.Background()
			if _, err := database.C("it_batch").InsertOne(ctx, bson.M{"_id": int64(1), "applied": int64(0)}); err != nil {
				t.Fatal(err)
			}
			ver := Version{
				ID: "it_resume_step", Collections: []string{"it_batch"},
				Pending: map[string]bson.M{"it_batch": {"applied": int64(0)}},
				Apply: func(ctx context.Context, db *store.DB, run *Run) error {
					for {
						docs, err := run.NextBatch(ctx, "it_batch", bson.M{})
						if err != nil {
							return err
						}
						if len(docs) == 0 {
							return nil
						}
						for _, doc := range docs {
							if _, err := db.C("it_batch").UpdateOne(ctx, bson.M{"_id": doc["_id"], "applied": int64(0)}, bson.M{"$inc": bson.M{"applied": int64(1)}}); err != nil {
								return err
							}
						}
						if err := run.MarkBatch(docs); err != nil {
							return err
						}
					}
				},
			}
			opts := Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: t.TempDir(), BatchSize: 1, Versions: []Version{ver}}
			ResumeCrashAfter = step
			func() {
				defer func() { _ = recover() }()
				_ = Up(ctx, database, opts)
			}()
			ResumeCrashAfter = ""
			if err := Up(ctx, database, opts); err != nil {
				t.Fatal(err)
			}
			doc, _ := database.FindOne("it_batch", bson.M{"_id": int64(1)})
			if store.Int64(doc, "applied") != 1 {
				t.Fatalf("续跑后 applied=%d，期望条件更新后仍为 1", store.Int64(doc, "applied"))
			}
		})
	}
}

func TestSmokeScriptCleansOnlyOwnKeys(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/smoke.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "FLUSHDB") {
		t.Fatal("smoke.sh 仍包含 FLUSHDB")
	}
	if strings.Contains(text, "mongo_users.sh") || strings.Contains(text, "redis_acl.sh") {
		t.Fatal("smoke.sh 仍调用共享账号脚本")
	}
	if !strings.Contains(text, "campus_ev_it_smoke_") || !strings.Contains(text, "EV_REDIS_KEY_PREFIX") {
		t.Fatal("smoke.sh 未使用本次独立库和键前缀")
	}
}

func collectionHasValidator(t *testing.T, database *store.DB, name string) bool {
	t.Helper()
	specs, err := database.MDB.ListCollectionSpecifications(context.Background(), bson.M{"name": name})
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 || len(specs[0].Options) == 0 {
		return false
	}
	var opts bson.M
	if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
		t.Fatal(err)
	}
	v, ok := opts["validator"]
	if !ok || v == nil {
		return false
	}
	switch m := v.(type) {
	case bson.M:
		return len(m) > 0
	case bson.D:
		return len(m) > 0
	default:
		return true
	}
}
