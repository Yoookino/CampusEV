package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"campus-ev/internal/localguard"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Version 描述一个可执行的迁移版本。后续组按同样结构追加。
// Pending 必填。nil 表示未声明，Up 拒绝执行。空 map 表示没有待迁文档，例如只建索引或改校验器。
// 有集合和过滤条件时，完成前逐项计数，任何一项不为 0 都不能标成 done。
type Version struct {
	ID          string
	Collections []string
	Apply       func(ctx context.Context, db *store.DB, run *Run) error
	Pending     map[string]bson.M
}

type collProgress struct {
	LastID    any   `bson:"last_id"`
	Processed int64 `bson:"processed"`
}

// Run 保存一次版本执行的进度，供分批和断点续跑使用。
type Run struct {
	DB           *store.DB
	Version      string
	BatchSize    int
	LastID       any
	LastColl     string
	Processed    int64
	Anomalies    int64
	StopAfter    int
	BackupRoot   string
	BackupID     string
	Progress     map[string]collProgress
	InFlightColl string
	InFlightIDs  []any
	batchesRun   int
}

// Options 控制迁移命令。
type Options struct {
	MongoURI    string
	DBName      string
	Authorize   bool
	BackupRoot  string
	BatchSize   int
	StopAfter   int
	Versions    []Version
	ConfirmDown bool
}

func defaultBackupRoot() string {
	if v := os.Getenv("EV_MIGRATE_BACKUP_DIR"); v != "" {
		return v
	}
	return filepath.Join("database", "backups")
}

// DefaultBackupRoot 返回备份与恢复共用的目录。
func DefaultBackupRoot() string {
	return defaultBackupRoot()
}

func registeredVersions() []Version {
	return []Version{v6SchemaVersion(), indexesVersion(), weatherExpireVersion(), passUsageVersion(), intLongVersion(), moneyVersion(), walletIdempotencyVersion(), RealnameUniqueVersion()}
}

func v6SchemaVersion() Version {
	return Version{
		ID:          "v6_schema",
		Collections: append([]string{}, collections...),
		Pending:     map[string]bson.M{},
		Apply: func(ctx context.Context, db *store.DB, run *Run) error {
			_ = ctx
			if err := refuseUnsafeV6Rename(db); err != nil {
				return err
			}
			if err := Migrate(db); err != nil {
				return err
			}
			run.Processed = 1
			return run.SaveProgress()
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

func guardWriteHandle(ctx context.Context, db *store.DB, opts Options) error {
	if err := guardWrite(opts); err != nil {
		return err
	}
	if db == nil || db.MDB == nil {
		return fmt.Errorf("缺少数据库句柄")
	}
	if db.MDB.Name() != opts.DBName {
		return fmt.Errorf("实际库名 %s 与目标库名 %s 不一致", db.MDB.Name(), opts.DBName)
	}
	return verifyLocalTopology(ctx, db)
}

// VerifyConnectedLocal 在拨号后核对实际库拓扑，成员必须都在本机。
func VerifyConnectedLocal(ctx context.Context, db *store.DB) error {
	return verifyLocalTopology(ctx, db)
}

func verifyLocalTopology(ctx context.Context, db *store.DB) error {
	var hello struct {
		SetName  string   `bson:"setName"`
		Hosts    []string `bson:"hosts"`
		Passives []string `bson:"passives"`
		Arbiters []string `bson:"arbiters"`
		Me       string   `bson:"me"`
		Primary  string   `bson:"primary"`
	}
	if err := db.Client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return err
	}
	if hello.SetName == "" {
		return fmt.Errorf("本地 MongoDB 不是副本集，拒绝降级为无事务模式")
	}
	hosts := append([]string{}, hello.Hosts...)
	hosts = append(hosts, hello.Passives...)
	hosts = append(hosts, hello.Arbiters...)
	if hello.Me != "" {
		hosts = append(hosts, hello.Me)
	}
	if hello.Primary != "" {
		hosts = append(hosts, hello.Primary)
	}
	return localguard.CheckDiscoveredHosts(hosts)
}

func registeredIDs(versions []Version) []string {
	out := make([]string, 0, len(versions))
	for _, v := range versions {
		out = append(out, v.ID)
	}
	return out
}

func isRegisteredVersion(id string, versions []Version) bool {
	for _, v := range versions {
		if v.ID == id {
			return true
		}
	}
	return false
}

func existingV6(db *store.DB) bool {
	doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "doc_model_v6"})
	return err == nil && store.Str(doc, "v") == "1"
}

func persistedAnomalyCount(db *store.DB, version string) (int64, error) {
	exists, err := collectionExists(context.Background(), db, anomalyColl)
	if err != nil {
		return 0, err
	}
	if !exists {
		return 0, nil
	}
	filter := bson.M{}
	if version != "" {
		filter["version"] = version
	}
	return db.CountCtx(context.Background(), anomalyColl, filter)
}

func classifyAndGuardUp(db *store.DB, opts Options, customVersions bool) error {
	got, err := CurrentSchemaVersion(db)
	if err != nil {
		return err
	}
	if got != "" && got != RequiredSchemaVersion && !isRegisteredVersion(got, opts.Versions) {
		return fmt.Errorf("当前模式版本 %s 无法由本程序处理，拒绝降级或覆盖", got)
	}
	st, err := loadControlState(db)
	if err != nil {
		return err
	}
	if st.Status == statusRestoring {
		return fmt.Errorf("恢复未完成，拒绝迁移。请用同一备份重试 restore")
	}
	if st.Status == statusMigrating && holderAlive(st) {
		return fmt.Errorf("迁移任务仍在运行，拒绝并发")
	}
	n, err := persistedAnomalyCount(db, "")
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("仍有 %d 条未决迁移异常，拒绝标记完成。处理异常并删除对应记录后可重新验收", n)
	}
	if !customVersions && existingV6(db) {
		rec, err := loadRecord(db, "v6_schema")
		if err != nil {
			return err
		}
		if rec == nil || (store.Str(rec, "status") != "done" && store.Str(rec, "status") != "running" && store.Str(rec, "status") != "rolled_back") {
			return fmt.Errorf("当前库已完成 V6，不能通过 up 重跑初始化。请运行: go run ./cmd/migrate stamp")
		}
		if rec == nil {
			return fmt.Errorf("当前库已完成 V6，不能通过 up 重跑初始化。请运行: go run ./cmd/migrate stamp")
		}
	}
	return nil
}

func sameApply(a, b Version) bool {
	return a.ID == b.ID && fmt.Sprintf("%p", a.Apply) == fmt.Sprintf("%p", b.Apply)
}

// Up 按登记顺序执行尚未完成的版本。写入前检查本地库或授权标记，并先备份。
func Up(ctx context.Context, db *store.DB, opts Options) error {
	customVersions := len(opts.Versions) > 0
	opts = normalizeOpts(opts)
	if err := guardWriteHandle(ctx, db, opts); err != nil {
		return err
	}
	if err := classifyAndGuardUp(db, opts, customVersions); err != nil {
		return err
	}
	if err := requireDeclaredPending(opts.Versions); err != nil {
		return err
	}
	st, err := loadControlState(db)
	if err != nil {
		return err
	}
	var run ControlState
	continuing := false
	if st.Status == statusMigrating {
		run, err = takeoverControl(db, statusMigrating, st.RunID, st.BackupID)
		if err != nil {
			return err
		}
		continuing = true
	} else {
		target := opts.Versions[len(opts.Versions)-1].ID
		run, err = beginControl(db, statusMigrating, target, "")
		if err != nil {
			return err
		}
	}
	finished := false
	defer func() {
		if !finished {
			markHolderStopped(db, run)
		}
	}()
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	for _, ver := range opts.Versions {
		backupID, err := runVersion(ctx, db, ver, opts, &run, continuing)
		if err != nil {
			return err
		}
		if backupID != "" && run.BackupID != backupID {
			run, err = updateControlBackup(db, run, backupID)
			if err != nil {
				return err
			}
		}
	}
	n, err := persistedAnomalyCount(db, "")
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("仍有 %d 条未决迁移异常，未登记模式版本", n)
	}
	if err := writeSchemaVersion(db, opts.Versions[len(opts.Versions)-1].ID); err != nil {
		return err
	}
	if err := finishControl(db, run); err != nil {
		return err
	}
	finished = true
	return nil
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
	for _, name := range []string{migrationColl, anomalyColl, "ev_schema_flag", controlColl} {
		if have[name] {
			continue
		}
		if err := db.MDB.CreateCollection(db.Ctx(), name); err != nil {
			return err
		}
	}
	return nil
}

func runVersion(ctx context.Context, db *store.DB, ver Version, opts Options, ctrl *ControlState, continuing bool) (string, error) {
	rec, err := loadRecord(db, ver.ID)
	if err != nil {
		return "", err
	}
	if rec != nil && store.Str(rec, "status") == "done" {
		return store.Str(rec, "backup_id"), nil
	}
	if rec != nil && store.Str(rec, "status") == "blocked" {
		n, err := persistedAnomalyCount(db, ver.ID)
		if err != nil {
			return "", err
		}
		if n > 0 {
			return "", fmt.Errorf("版本 %s 仍有未决异常，不能继续完成", ver.ID)
		}
	}

	backupID := ""
	if continuing && rec != nil && store.Str(rec, "status") != "rolled_back" {
		backupID = store.Str(rec, "backup_id")
	}
	if backupID == "" {
		backupID, err = BackupCollections(ctx, db, ver.Collections, opts.BackupRoot, ver.ID)
		if err != nil {
			return "", fmt.Errorf("版本 %s 没有可用备份，拒绝执行: %w", ver.ID, err)
		}
	} else if _, err := ValidateBackup(opts.BackupRoot, backupID); err != nil {
		return "", fmt.Errorf("版本 %s 的备份 %s 不可用，拒绝执行: %w", ver.ID, backupID, err)
	}
	if ctrl != nil && backupID != "" && ctrl.BackupID != backupID {
		next, err := updateControlBackup(db, *ctrl, backupID)
		if err != nil {
			return "", err
		}
		*ctrl = next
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
	progress := map[string]collProgress{}
	reset := rec == nil || store.Str(rec, "status") == "rolled_back" || !continuing
	if rec != nil && !reset {
		start["processed"] = store.Int64(rec, "processed")
		start["last_id"] = rec["last_id"]
		start["started_at"] = rec["started_at"]
		start["anomaly_count"] = store.Int64(rec, "anomaly_count")
		progress = loadProgressMap(rec)
	}
	if err := saveRecord(db, ver.ID, start); err != nil {
		return "", err
	}

	run := &Run{
		DB:         db,
		Version:    ver.ID,
		BatchSize:  opts.BatchSize,
		StopAfter:  opts.StopAfter,
		BackupRoot: opts.BackupRoot,
		BackupID:   backupID,
		Progress:   progress,
	}
	if rec != nil && !reset {
		run.LastID = rec["last_id"]
		run.LastColl = store.Str(rec, "last_coll")
		run.Processed = store.Int64(rec, "processed")
		run.InFlightColl = store.Str(rec, "in_flight_coll")
		run.InFlightIDs = asAnySlice(rec["in_flight_ids"])
	}
	nAnom, err := persistedAnomalyCount(db, ver.ID)
	if err != nil {
		return "", err
	}
	run.Anomalies = nAnom
	if err := run.clearInFlight(); err != nil {
		return "", err
	}
	if err := ver.Apply(ctx, db, run); err != nil {
		_ = saveRecord(db, ver.ID, bson.M{
			"version": ver.ID, "status": "running", "started_at": start["started_at"],
			"backup_id": backupID, "error": err.Error(),
		})
		return "", err
	}
	n, err := persistedAnomalyCount(db, ver.ID)
	if err != nil {
		return "", err
	}
	if n > 0 {
		_ = saveRecord(db, ver.ID, bson.M{
			"version": ver.ID, "status": "blocked", "started_at": start["started_at"],
			"backup_id": backupID, "processed": run.Processed, "last_id": run.LastID,
			"progress": run.Progress, "anomaly_count": n, "finished_at": time.Now().UTC(),
		})
		return "", fmt.Errorf("版本 %s 仍有 %d 条异常，未标记完成", ver.ID, n)
	}
	if err := acceptVersion(ctx, db, ver, backupID, opts.BackupRoot); err != nil {
		return "", err
	}
	if err := saveRecord(db, ver.ID, bson.M{
		"version": ver.ID, "status": "done", "started_at": start["started_at"],
		"finished_at": time.Now().UTC(), "backup_id": backupID,
		"processed": run.Processed, "last_id": run.LastID, "last_coll": run.LastColl,
		"progress": run.Progress, "anomaly_count": int64(0),
	}); err != nil {
		return "", err
	}
	return backupID, nil
}

func requireDeclaredPending(versions []Version) error {
	for _, ver := range versions {
		if ver.Pending == nil {
			return fmt.Errorf("版本 %s 未声明 Pending，拒绝执行。没有待迁文档时请显式写成空 map；有待迁文档时按集合给出迁移前过滤条件", ver.ID)
		}
	}
	return nil
}

func acceptVersion(ctx context.Context, db *store.DB, ver Version, backupID, backupRoot string) error {
	legacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return err
	}
	if backupID != "" {
		loaded, err := ValidateBackup(backupRoot, backupID)
		if err != nil {
			return err
		}
		if len(loaded.Manifest.Legacy) != len(legacy) {
			return fmt.Errorf("版本 %s 验收失败：legacy 集合数量与备份基线不一致", ver.ID)
		}
		for name, n := range loaded.Manifest.Legacy {
			if legacy[name] != n {
				return fmt.Errorf("版本 %s 验收失败：legacy 集合 %s 文档数变化", ver.ID, name)
			}
		}
	}
	if ver.Pending == nil {
		return fmt.Errorf("版本 %s 未声明 Pending，不能标记完成", ver.ID)
	}
	for coll, filter := range ver.Pending {
		n, err := db.CountCtx(ctx, coll, filter)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("版本 %s 仍有 %d 条符合迁移前条件的文档，不能标记完成", ver.ID, n)
		}
	}
	if ver.ID == "v6_schema" && sameApply(ver, v6SchemaVersion()) {
		names, err := db.MDB.ListCollectionNames(ctx, bson.M{"name": "sys_user"})
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return fmt.Errorf("版本 %s 验收失败：缺少 sys_user", ver.ID)
		}
	}
	return nil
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

func loadProgressMap(rec bson.M) map[string]collProgress {
	out := map[string]collProgress{}
	raw, ok := rec["progress"]
	if !ok || raw == nil {
		return out
	}
	switch m := raw.(type) {
	case bson.M:
		for coll, v := range m {
			out[coll] = decodeCollProgress(v)
		}
	case map[string]any:
		for coll, v := range m {
			out[coll] = decodeCollProgress(v)
		}
	}
	return out
}

func decodeCollProgress(v any) collProgress {
	switch m := v.(type) {
	case bson.M:
		return collProgress{LastID: m["last_id"], Processed: store.Int64(m, "processed")}
	case map[string]any:
		return collProgress{LastID: m["last_id"], Processed: store.Int64(bson.M(m), "processed")}
	default:
		return collProgress{}
	}
}

func asAnySlice(v any) []any {
	switch s := v.(type) {
	case bson.A:
		return []any(s)
	case []any:
		return s
	default:
		return nil
	}
}

// SaveProgress 在每批成功后写入进度。
func (r *Run) SaveProgress() error {
	return saveRecord(r.DB, r.Version, bson.M{
		"version": r.Version, "status": "running",
		"processed": r.Processed, "last_id": r.LastID, "last_coll": r.LastColl,
		"progress": r.Progress, "anomaly_count": r.Anomalies,
		"in_flight_coll": r.InFlightColl, "in_flight_ids": r.InFlightIDs,
	})
}

// ResumeCrashAfter 仅供测试：在续跑步骤后模拟进程退出。
var ResumeCrashAfter string

func resumeCrashIf(step string) {
	if ResumeCrashAfter != "" && ResumeCrashAfter == step {
		panic("resume-crash:" + step)
	}
}

// clearInFlight 只清掉未完成批次标记，不回放旧文档。
// 续跑依赖处理函数对仍符合迁移前条件的文档做条件更新，避免覆盖中断期间的无关修改。
func (r *Run) clearInFlight() error {
	if r.InFlightColl == "" && len(r.InFlightIDs) == 0 {
		return nil
	}
	r.InFlightColl = ""
	r.InFlightIDs = nil
	return r.SaveProgress()
}

// LogAnomaly 写入异常日志。异常未清零前版本不能完成。
func (r *Run) LogAnomaly(docID any, message string) error {
	r.Anomalies++
	_, err := r.DB.C(anomalyColl).InsertOne(r.DB.Ctx(), bson.M{
		"version": r.Version, "doc_id": docID, "message": message, "create_time": time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	return r.SaveProgress()
}

// NextBatch 按 _id 升序读取下一批尚未处理的文档。
func (r *Run) NextBatch(ctx context.Context, coll string, filter bson.M) ([]bson.M, error) {
	if filter == nil {
		filter = bson.M{}
	}
	docs, err := r.DB.FindCtx(ctx, coll, filter, bson.D{{Key: "_id", Value: 1}}, 0, 0)
	if err != nil {
		return nil, err
	}
	sortDocsByID(docs)
	if p, ok := r.Progress[coll]; ok && p.LastID != nil {
		kept := docs[:0]
		for _, doc := range docs {
			if compareIDs(doc["_id"], p.LastID) > 0 {
				kept = append(kept, doc)
			}
		}
		docs = kept
	}
	if r.BatchSize > 0 && len(docs) > r.BatchSize {
		docs = docs[:r.BatchSize]
	}
	r.LastColl = coll
	if len(docs) == 0 {
		return docs, nil
	}
	ids := make([]any, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc["_id"])
	}
	r.InFlightColl = coll
	r.InFlightIDs = ids
	if err := r.SaveProgress(); err != nil {
		return nil, err
	}
	resumeCrashIf("next_batch")
	return docs, nil
}

// MarkBatch 记录本批最后一条文档并落盘进度。若设置了 StopAfter，达到批次数后返回 errInterrupted。
func (r *Run) MarkBatch(docs []bson.M) error {
	if len(docs) == 0 {
		return nil
	}
	coll := r.LastColl
	if coll == "" {
		coll = r.InFlightColl
	}
	last := docs[len(docs)-1]["_id"]
	p := r.Progress[coll]
	p.LastID = last
	p.Processed += int64(len(docs))
	if r.Progress == nil {
		r.Progress = map[string]collProgress{}
	}
	r.Progress[coll] = p
	r.LastID = last
	r.Processed += int64(len(docs))
	r.batchesRun++
	r.InFlightColl = ""
	r.InFlightIDs = nil
	if err := r.SaveProgress(); err != nil {
		return err
	}
	resumeCrashIf("marked")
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
	if err := guardWriteHandle(context.Background(), db, opts); err != nil {
		return err
	}
	doc, err := db.FindOne("ev_schema_flag", bson.M{"k": "doc_model_v6"})
	if err != nil || store.Str(doc, "v") != "1" {
		return fmt.Errorf("当前库尚未完成 V6（缺少 doc_model_v6=1），不能只登记版本。请运行: go run ./cmd/migrate up")
	}
	if err := requireIdleControl(db, "登记"); err != nil {
		return err
	}
	got, err := CurrentSchemaVersion(db)
	if err != nil {
		return err
	}
	if got != "" && got != "v6_schema" && got != RequiredSchemaVersion {
		return fmt.Errorf("当前模式版本 %s 不能用 stamp 覆盖", got)
	}
	n, err := persistedAnomalyCount(db, "")
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("仍有 %d 条未决异常，不能登记完成", n)
	}
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	rec, err := loadRecord(db, "v6_schema")
	if err != nil {
		return err
	}
	if rec != nil {
		status := store.Str(rec, "status")
		if status == "running" || status == "blocked" {
			return fmt.Errorf("版本 v6_schema 当前状态为 %s，stamp 不能覆盖", status)
		}
	}
	now := time.Now().UTC()
	if err := saveRecord(db, "v6_schema", bson.M{
		"version": "v6_schema", "status": "done", "started_at": now, "finished_at": now,
		"processed": int64(0), "anomaly_count": int64(0), "stamp": true,
	}); err != nil {
		return err
	}
	return writeSchemaVersion(db, "v6_schema")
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

func sortDocsByID(docs []bson.M) {
	for i := 1; i < len(docs); i++ {
		j := i
		for j > 0 && compareIDs(docs[j]["_id"], docs[j-1]["_id"]) < 0 {
			docs[j], docs[j-1] = docs[j-1], docs[j]
			j--
		}
	}
}

func compareIDs(a, b any) int {
	ra, rb := bsonTypeRank(a), bsonTypeRank(b)
	if ra != rb {
		if ra < rb {
			return -1
		}
		return 1
	}
	switch av := a.(type) {
	case int32:
		return cmpInt64(int64(av), toInt64(b))
	case int64:
		return cmpInt64(av, toInt64(b))
	case int:
		return cmpInt64(int64(av), toInt64(b))
	case float64:
		bv, _ := b.(float64)
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
		return 0
	case string:
		bv, _ := b.(string)
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
		return 0
	default:
		as, bs := fmt.Sprint(a), fmt.Sprint(b)
		if as < bs {
			return -1
		}
		if as > bs {
			return 1
		}
		return 0
	}
}

func bsonTypeRank(v any) int {
	switch v.(type) {
	case nil:
		return 1
	case int32, int64, int, float64:
		return 2
	case string:
		return 3
	case bson.M, bson.D:
		return 4
	case bson.A, []any:
		return 5
	default:
		return 6
	}
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int32:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil
}
