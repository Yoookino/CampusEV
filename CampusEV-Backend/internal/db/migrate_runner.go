package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"campus-ev/internal/localguard"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Version 描述一个可执行的迁移版本。后续组按同样结构追加。
type Version struct {
	ID          string
	Collections []string
	Apply       func(ctx context.Context, db *store.DB, run *Run) error
}

// Run 保存一次版本执行的进度，供分批和断点续跑使用。
type Run struct {
	DB         *store.DB
	Version    string
	BatchSize  int
	LastID     any
	Processed  int64
	Anomalies  int64
	StopAfter  int
	batchesRun int
}

// Options 控制迁移命令。
type Options struct {
	MongoURI   string
	DBName     string
	Authorize  bool
	BackupRoot string
	BatchSize  int
	StopAfter  int
	Versions   []Version
}

func defaultBackupRoot() string {
	if v := os.Getenv("EV_MIGRATE_BACKUP_DIR"); v != "" {
		return v
	}
	return filepath.Join("database", "backups")
}

func registeredVersions() []Version {
	return []Version{v6SchemaVersion()}
}

func v6SchemaVersion() Version {
	return Version{
		ID:          "v6_schema",
		Collections: append([]string{}, collections...),
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			_ = ctx
			if err := refuseUnsafeV6Rename(db); err != nil {
				return err
			}
			if err := Migrate(db); err != nil {
				return err
			}
			run.Processed = 1
			return nil
		},
	}
}

func normalizeOpts(opts Options) Options {
	if opts.BackupRoot == "" {
		opts.BackupRoot = defaultBackupRoot()
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 100
	}
	if len(opts.Versions) == 0 {
		opts.Versions = registeredVersions()
	}
	return opts
}

func guardWrite(opts Options) error {
	return localguard.AllowWrite(opts.MongoURI, opts.DBName, opts.Authorize)
}

// Up 按登记顺序执行尚未完成的版本。写入前检查本地库或授权标记，并先备份。
func Up(ctx context.Context, db *store.DB, opts Options) error {
	opts = normalizeOpts(opts)
	if err := guardWrite(opts); err != nil {
		return err
	}
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	for _, ver := range opts.Versions {
		if err := runVersion(ctx, db, ver, opts); err != nil {
			return err
		}
	}
	return writeSchemaVersion(db, opts.Versions[len(opts.Versions)-1].ID)
}

func ensureMetaCollections(db *store.DB) error {
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, name := range []string{migrationColl, anomalyColl, "ev_schema_flag"} {
		if have[name] {
			continue
		}
		if err := db.MDB.CreateCollection(db.Ctx(), name); err != nil {
			return err
		}
	}
	return nil
}

func runVersion(ctx context.Context, db *store.DB, ver Version, opts Options) error {
	rec, err := loadRecord(db, ver.ID)
	if err != nil {
		return err
	}
	if rec != nil && store.Str(rec, "status") == "done" {
		return nil
	}
	if err := acquireVersionLock(db, ver.ID); err != nil {
		return err
	}
	defer releaseVersionLock(db, ver.ID)
	backupID := ""
	if rec != nil {
		backupID = store.Str(rec, "backup_id")
	}
	if backupID == "" {
		backupID, err = BackupCollections(ctx, db, ver.Collections, opts.BackupRoot, ver.ID)
		if err != nil {
			return fmt.Errorf("版本 %s 没有可用备份，拒绝执行: %w", ver.ID, err)
		}
	} else if _, err := os.Stat(filepath.Join(opts.BackupRoot, backupID)); err != nil {
		return fmt.Errorf("版本 %s 的备份 %s 不可用，拒绝执行", ver.ID, backupID)
	}

	now := time.Now().UTC()
	start := bson.M{
		"version":       ver.ID,
		"status":        "running",
		"started_at":    now,
		"backup_id":     backupID,
		"processed":     int64(0),
		"anomaly_count": int64(0),
	}
	if rec != nil {
		start["processed"] = store.Int64(rec, "processed")
		start["last_id"] = rec["last_id"]
		start["started_at"] = rec["started_at"]
		start["anomaly_count"] = store.Int64(rec, "anomaly_count")
	}
	if err := saveRecord(db, ver.ID, start); err != nil {
		return err
	}

	run := &Run{
		DB:        db,
		Version:   ver.ID,
		BatchSize: opts.BatchSize,
		StopAfter: opts.StopAfter,
	}
	if rec != nil {
		run.LastID = rec["last_id"]
		run.Processed = store.Int64(rec, "processed")
		run.Anomalies = store.Int64(rec, "anomaly_count")
	}
	if err := ver.Apply(ctx, db, run); err != nil {
		_ = saveRecord(db, ver.ID, bson.M{
			"version": ver.ID, "status": "running", "started_at": start["started_at"],
			"backup_id": backupID, "processed": run.Processed, "last_id": run.LastID,
			"anomaly_count": run.Anomalies, "error": err.Error(),
		})
		return err
	}
	if run.Anomalies > 0 {
		_ = saveRecord(db, ver.ID, bson.M{
			"version": ver.ID, "status": "blocked", "started_at": start["started_at"],
			"backup_id": backupID, "processed": run.Processed, "last_id": run.LastID,
			"anomaly_count": run.Anomalies, "finished_at": time.Now().UTC(),
		})
		return fmt.Errorf("版本 %s 仍有 %d 条异常，未标记完成", ver.ID, run.Anomalies)
	}
	return saveRecord(db, ver.ID, bson.M{
		"version": ver.ID, "status": "done", "started_at": start["started_at"],
		"finished_at": time.Now().UTC(), "backup_id": backupID,
		"processed": run.Processed, "last_id": run.LastID, "anomaly_count": int64(0),
	})
}

func loadRecord(db *store.DB, version string) (bson.M, error) {
	doc, err := db.FindOne(migrationColl, bson.M{"_id": version})
	if err == store.ErrNoDocuments {
		return nil, nil
	}
	return doc, err
}

func saveRecord(db *store.DB, version string, fields bson.M) error {
	fields["_id"] = version
	_, err := db.C(migrationColl).UpdateOne(db.Ctx(), bson.M{"_id": version}, bson.M{"$set": fields}, options.Update().SetUpsert(true))
	return err
}

// SaveProgress 在每批成功后写入进度。
func (r *Run) SaveProgress() error {
	return saveRecord(r.DB, r.Version, bson.M{
		"version": r.Version, "status": "running",
		"processed": r.Processed, "last_id": r.LastID, "anomaly_count": r.Anomalies,
	})
}

// LogAnomaly 写入异常日志。异常未清零前版本不能完成。
func (r *Run) LogAnomaly(docID any, message string) error {
	r.Anomalies++
	_, err := r.DB.C(anomalyColl).InsertOne(r.DB.Ctx(), bson.M{
		"version": r.Version, "doc_id": docID, "message": message, "create_time": time.Now().UTC(),
	})
	return err
}

// NextBatch 按 _id 升序读取下一批尚未处理的文档。
func (r *Run) NextBatch(ctx context.Context, coll string, filter bson.M) ([]bson.M, error) {
	if filter == nil {
		filter = bson.M{}
	}
	if r.LastID != nil {
		filter = bson.M{"$and": bson.A{filter, bson.M{"_id": bson.M{"$gt": r.LastID}}}}
	}
	return r.DB.FindCtx(ctx, coll, filter, bson.D{{Key: "_id", Value: 1}}, 0, int64(r.BatchSize))
}

// MarkBatch 记录本批最后一条文档并落盘进度。若设置了 StopAfter，达到批次数后返回 errInterrupted。
func (r *Run) MarkBatch(docs []bson.M) error {
	if len(docs) == 0 {
		return nil
	}
	r.LastID = docs[len(docs)-1]["_id"]
	r.Processed += int64(len(docs))
	r.batchesRun++
	if err := r.SaveProgress(); err != nil {
		return err
	}
	if r.StopAfter > 0 && r.batchesRun >= r.StopAfter {
		return ErrInterrupted
	}
	return nil
}

// ErrInterrupted 表示测试或操作者主动中断，进度已保存，可续跑。
var ErrInterrupted = fmt.Errorf("迁移已中断，可从上次进度继续")

// Stamp 只登记版本，不改业务数据。用于已完成 V6 的现有库。
func Stamp(db *store.DB, opts Options) error {
	opts = normalizeOpts(opts)
	if err := guardWrite(opts); err != nil {
		return err
	}
	doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "doc_model_v6"})
	if err != nil || store.Str(doc, "v") != "1" {
		return fmt.Errorf("当前库尚未完成 V6（缺少 doc_model_v6=1），不能只登记版本。请运行: go run ./cmd/migrate up")
	}
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := saveRecord(db, "v6_schema", bson.M{
		"version": "v6_schema", "status": "done", "started_at": now, "finished_at": now,
		"processed": int64(0), "anomaly_count": int64(0), "stamp": true,
	}); err != nil {
		return err
	}
	return writeSchemaVersion(db, RequiredSchemaVersion)
}

func refuseUnsafeV6Rename(db *store.DB) error {
	if doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "doc_model_v6"}); err == nil && store.Str(doc, "v") == "1" {
		return nil
	}
	names, err := db.MDB.ListCollectionNames(db.Ctx(), bson.M{})
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, name := range legacyCollections {
		if have[name] {
			return fmt.Errorf("检测到未迁移集合 %s。V6 改名在去掉 dropTarget 之前不能通过新命令执行，以免覆盖 legacy 集合", name)
		}
	}
	return nil
}

func acquireVersionLock(db *store.DB, version string) error {
	_, err := db.C(migrationColl).InsertOne(db.Ctx(), bson.M{
		"_id": version + ":lock", "version": version, "locked_at": time.Now().UTC(),
	})
	if err != nil {
		if store.IsDup(err) {
			return fmt.Errorf("版本 %s 正在执行，拒绝并发迁移", version)
		}
		return err
	}
	return nil
}

func releaseVersionLock(db *store.DB, version string) {
	_, _ = db.C(migrationColl).DeleteOne(db.Ctx(), bson.M{"_id": version + ":lock"})
}
