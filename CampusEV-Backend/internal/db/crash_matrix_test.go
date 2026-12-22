package db

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/event"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

func TestCrashMatrixKillsProcessAfterEachWrite(t *testing.T) {
	if os.Getenv("EV_CRASH_WORKER") == "1" {
		runCrashWorker(t)
		return
	}
	cases := []string{"up", "resume", "restore", "down"}
	for _, op := range cases {
		t.Run(op, func(t *testing.T) {
			for n := 1; n <= 80; n++ {
				database := testdb.Open(t)
				root := t.TempDir()
				setupCrashCase(t, database, root, op)
				cmd := exec.Command(os.Args[0], "-test.run=TestCrashMatrixKillsProcessAfterEachWrite", "-test.count=1")
				cmd.Env = append(os.Environ(),
					"EV_CRASH_WORKER=1",
					"EV_CRASH_OP="+op,
					"EV_CRASH_N="+strconv.Itoa(n),
					"EV_CRASH_DB="+database.MDB.Name(),
					"EV_CRASH_ROOT="+root,
					"EV_TEST_MONGO_URI="+testdb.DefaultMongoURI,
				)
				out, err := cmd.CombinedOutput()
				if err == nil {
					retryCrashCase(t, database, root, op)
					assertCrashCaseDone(t, database, op)
					return
				}
				if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 73 {
					t.Fatalf("子进程异常退出 n=%d err=%v out=%s", n, err, out)
				}
				startupErr := RequireSchemaVersion(database)
				complete := crashCaseComplete(t, database, op)
				if !complete && startupErr == nil {
					t.Fatalf("%s 第 %d 次写入后数据不完整却允许启动", op, n)
				}
				retryCrashCase(t, database, root, op)
				assertCrashCaseDone(t, database, op)
			}
			t.Fatal("写入点超过上限仍未完成")
		})
	}
}

func setupCrashCase(t *testing.T, database *store.DB, root, op string) {
	t.Helper()
	ctx := context.Background()
	switch op {
	case "up":
		if _, err := database.C("it_crash").InsertMany(ctx, []any{
			bson.M{"_id": int64(1), "applied": int64(0)},
			bson.M{"_id": int64(2), "applied": int64(0)},
			bson.M{"_id": int64(3), "applied": int64(0)},
		}); err != nil {
			t.Fatal(err)
		}
	case "resume":
		if _, err := database.C("it_crash").InsertMany(ctx, []any{
			bson.M{"_id": int64(1), "applied": int64(0)},
			bson.M{"_id": int64(2), "applied": int64(0)},
			bson.M{"_id": int64(3), "applied": int64(0)},
		}); err != nil {
			t.Fatal(err)
		}
		opts := crashOpts(database, root)
		opts.StopAfter = 1
		if err := Up(ctx, database, opts); err == nil {
			t.Fatal("应先提交第一批")
		}
	case "restore":
		if _, err := database.C("it_a").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "old"}); err != nil {
			t.Fatal(err)
		}
		if _, err := database.C("it_b").InsertOne(ctx, bson.M{"_id": int64(1), "mark": "old"}); err != nil {
			t.Fatal(err)
		}
		if _, err := BackupCollections(ctx, database, []string{"it_a", "it_b"}, root, "manual"); err != nil {
			t.Fatal(err)
		}
		_, _ = database.C("it_a").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "new"}})
		_, _ = database.C("it_b").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"mark": "new"}})
	case "down":
		if _, err := database.C("it_crash").InsertMany(ctx, []any{
			bson.M{"_id": int64(1), "applied": int64(0)},
			bson.M{"_id": int64(2), "applied": int64(0)},
		}); err != nil {
			t.Fatal(err)
		}
		if err := Up(ctx, database, crashOpts(database, root)); err != nil {
			t.Fatal(err)
		}
		if _, err := database.C("it_crash").UpdateOne(ctx, bson.M{"_id": int64(1)}, bson.M{"$set": bson.M{"note": "later"}}); err != nil {
			t.Fatal(err)
		}
	}
}

func crashOpts(database *store.DB, root string) Options {
	return Options{
		MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name(), BackupRoot: root,
		BatchSize: 2, Versions: []Version{countingVersion("it_crash_ver", "it_crash")},
	}
}

func retryCrashCase(t *testing.T, database *store.DB, root, op string) {
	t.Helper()
	ctx := context.Background()
	switch op {
	case "up", "resume":
		if err := Up(ctx, database, crashOpts(database, root)); err != nil {
			t.Fatalf("重试 %s 失败: %v", op, err)
		}
	case "restore":
		id, err := LatestBackupID(root, "manual")
		if err != nil {
			t.Fatal(err)
		}
		if err := RestoreBackup(ctx, database, root, id, Options{MongoURI: testdb.DefaultMongoURI, DBName: database.MDB.Name()}); err != nil {
			t.Fatalf("重试 restore 失败: %v", err)
		}
	case "down":
		opts := crashOpts(database, root)
		opts.ConfirmDown = true
		if err := Down(ctx, database, opts); err != nil {
			t.Fatalf("重试 down 失败: %v", err)
		}
	}
}

func crashCaseComplete(t *testing.T, database *store.DB, op string) bool {
	t.Helper()
	switch op {
	case "up", "resume":
		docs, err := database.Find("it_crash", bson.M{}, nil, 0, 0)
		if err != nil || len(docs) != 3 {
			return false
		}
		for _, doc := range docs {
			if store.Int64(doc, "applied") != 1 {
				return false
			}
		}
		st, err := loadControlState(database)
		return err == nil && controlIdle(st)
	case "restore":
		a, errA := database.FindOne("it_a", bson.M{"_id": int64(1)})
		b, errB := database.FindOne("it_b", bson.M{"_id": int64(1)})
		st, err := loadControlState(database)
		return errA == nil && errB == nil && store.Str(a, "mark") == "old" && store.Str(b, "mark") == "old" && err == nil && controlIdle(st)
	case "down":
		docs, err := database.Find("it_crash", bson.M{}, nil, 0, 0)
		if err != nil || len(docs) != 2 {
			return false
		}
		for _, doc := range docs {
			if store.Int64(doc, "applied") != 0 || store.Str(doc, "note") != "" {
				return false
			}
		}
		st, err := loadControlState(database)
		return err == nil && controlIdle(st)
	}
	return false
}

func assertCrashCaseDone(t *testing.T, database *store.DB, op string) {
	t.Helper()
	if !crashCaseComplete(t, database, op) {
		t.Fatalf("%s 重试后未回到完整状态", op)
	}
}

func runCrashWorker(t *testing.T) {
	t.Helper()
	n, _ := strconv.Atoi(os.Getenv("EV_CRASH_N"))
	op := os.Getenv("EV_CRASH_OP")
	dbName := os.Getenv("EV_CRASH_DB")
	root := os.Getenv("EV_CRASH_ROOT")
	ctx := context.Background()
	seen := 0
	mon := &event.CommandMonitor{Succeeded: func(_ context.Context, e *event.CommandSucceededEvent) {
		switch e.CommandName {
		case "insert", "update", "delete", "findAndModify", "create", "collMod", "createIndexes", "drop", "dropIndexes":
			seen++
			if seen == n {
				os.Exit(73)
			}
		}
	}}
	uri := testdb.DefaultMongoURI
	if v := os.Getenv("EV_TEST_MONGO_URI"); v != "" {
		uri = v
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetMonitor(mon))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		t.Fatal(err)
	}
	database := &store.DB{Client: client, MDB: client.Database(dbName)}
	switch op {
	case "up", "resume":
		_ = Up(ctx, database, crashOpts(database, root))
	case "restore":
		id, err := LatestBackupID(root, "manual")
		if err != nil {
			t.Fatal(err)
		}
		_ = RestoreBackup(ctx, database, root, id, Options{MongoURI: uri, DBName: dbName})
	case "down":
		opts := crashOpts(database, root)
		opts.MongoURI = uri
		opts.ConfirmDown = true
		_ = Down(ctx, database, opts)
	}
}
