package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type collBackupMeta struct {
	Name              string   `json:"name"`
	Exists            bool     `json:"exists"`
	Count             int64    `json:"count"`
	File              string   `json:"file,omitempty"`
	SHA256            string   `json:"sha256,omitempty"`
	Options           bson.M   `json:"options,omitempty"`
	Indexes           []bson.M `json:"indexes,omitempty"`
	Validator         bson.M   `json:"validator,omitempty"`
	ValidationLevel   string   `json:"validation_level,omitempty"`
	ValidationAction  string   `json:"validation_action,omitempty"`
}

type backupManifest struct {
	ID            string           `json:"id"`
	Version       string           `json:"version"`
	CreatedAt     time.Time        `json:"created_at"`
	SchemaVersion string           `json:"schema_version"`
	Counts        map[string]int64 `json:"counts"`
	Legacy        map[string]int64 `json:"legacy"`
	Collections   []string         `json:"collections"`
	Items         []collBackupMeta `json:"items"`
}

// RestoreAbortAfter 仅供测试：恢复写入这么多个集合后注入失败。0 表示不注入。
var RestoreAbortAfter int

func isLegacyName(name string) bool {
	return strings.HasPrefix(name, "legacy_")
}

func listLegacyCounts(ctx context.Context, db *store.DB) (map[string]int64, error) {
	names, err := db.MDB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, name := range names {
		if !isLegacyName(name) {
			continue
		}
		n, err := db.CountCtx(ctx, name, bson.M{})
		if err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, nil
}

func backupCollectionList(colls []string) []string {
	if len(colls) == 0 {
		colls = append([]string{}, collections...)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(colls)+3)
	for _, coll := range colls {
		if coll == "" || isLegacyName(coll) || seen[coll] {
			continue
		}
		seen[coll] = true
		out = append(out, coll)
	}
	for _, extra := range []string{"ev_schema_flag", migrationColl, anomalyColl} {
		if !seen[extra] {
			seen[extra] = true
			out = append(out, extra)
		}
	}
	return out
}

func collectionExists(ctx context.Context, db *store.DB, name string) (bool, error) {
	names, err := db.MDB.ListCollectionNames(ctx, bson.M{"name": name})
	if err != nil {
		return false, err
	}
	return len(names) == 1, nil
}

func readCollectionMeta(ctx context.Context, db *store.DB, name string) (collBackupMeta, []bson.M, error) {
	meta := collBackupMeta{Name: name}
	exists, err := collectionExists(ctx, db, name)
	if err != nil {
		return meta, nil, err
	}
	meta.Exists = exists
	if !exists {
		return meta, nil, nil
	}
	specs, err := db.MDB.ListCollectionSpecifications(ctx, bson.M{"name": name})
	if err != nil {
		return meta, nil, err
	}
	if len(specs) == 1 {
		if len(specs[0].Options) > 0 {
			var opts bson.M
			if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
				return meta, nil, err
			}
			meta.Options = opts
			if v, ok := opts["validator"].(bson.M); ok {
				meta.Validator = v
			}
			if v, ok := opts["validationLevel"].(string); ok {
				meta.ValidationLevel = v
			}
			if v, ok := opts["validationAction"].(string); ok {
				meta.ValidationAction = v
			}
		}
	}
	cur, err := db.C(name).Indexes().List(ctx)
	if err != nil {
		return meta, nil, err
	}
	var indexes []bson.M
	if err := cur.All(ctx, &indexes); err != nil {
		return meta, nil, err
	}
	meta.Indexes = indexes
	docs, err := db.FindCtx(ctx, name, bson.M{}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
	if err != nil {
		return meta, nil, err
	}
	if name == migrationColl {
		filtered := docs[:0]
		for _, doc := range docs {
			id := store.Str(doc, "_id")
			if strings.HasSuffix(id, ":lock") {
				continue
			}
			filtered = append(filtered, doc)
		}
		docs = filtered
	}
	meta.Count = int64(len(docs))
	return meta, docs, nil
}

// BackupCollections 备份将要修改的非 legacy 集合，并保存索引、校验器和集合存在性。
func BackupCollections(ctx context.Context, db *store.DB, colls []string, root, version string) (string, error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	id := fmt.Sprintf("%s-%d", version, time.Now().UTC().UnixNano())
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	legacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return "", err
	}
	schemaVer, err := CurrentSchemaVersion(db)
	if err != nil {
		return "", err
	}
	man := backupManifest{
		ID: id, Version: version, CreatedAt: time.Now().UTC(),
		SchemaVersion: schemaVer, Counts: map[string]int64{}, Legacy: legacy,
	}
	for _, coll := range backupCollectionList(colls) {
		meta, docs, err := readCollectionMeta(ctx, db, coll)
		if err != nil {
			return "", fmt.Errorf("读取集合 %s 失败: %w", coll, err)
		}
		man.Collections = append(man.Collections, coll)
		man.Counts[coll] = meta.Count
		if meta.Exists {
			raw, err := marshalDocs(docs)
			if err != nil {
				return "", err
			}
			file := coll + ".json"
			if err := os.WriteFile(filepath.Join(dir, file), raw, 0644); err != nil {
				return "", err
			}
			sum := sha256.Sum256(raw)
			meta.File = file
			meta.SHA256 = hex.EncodeToString(sum[:])
		}
		man.Items = append(man.Items, meta)
	}
	raw, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0644); err != nil {
		return "", err
	}
	if _, err := ValidateBackup(root, id); err != nil {
		return "", err
	}
	return id, nil
}

type loadedBackup struct {
	Manifest backupManifest
	Docs     map[string][]bson.M
}

// ValidateBackup 在改库前核对清单、文件、校验和与文档数。
func ValidateBackup(root, backupID string) (*loadedBackup, error) {
	if root == "" {
		root = defaultBackupRoot()
	}
	dir := filepath.Join(root, backupID)
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("找不到备份清单 %s: %w", backupID, err)
	}
	var man backupManifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return nil, fmt.Errorf("备份清单损坏: %w", err)
	}
	if man.ID != "" && man.ID != backupID {
		return nil, fmt.Errorf("备份清单编号不一致")
	}
	if len(man.Items) == 0 {
		return nil, fmt.Errorf("备份清单缺少集合元数据")
	}
	loaded := &loadedBackup{Manifest: man, Docs: map[string][]bson.M{}}
	for _, item := range man.Items {
		if isLegacyName(item.Name) {
			return nil, fmt.Errorf("备份清单不应包含 legacy 集合 %s", item.Name)
		}
		if !item.Exists {
			if item.Count != 0 {
				return nil, fmt.Errorf("集合 %s 标记不存在但计数非零", item.Name)
			}
			continue
		}
		if item.File == "" {
			return nil, fmt.Errorf("集合 %s 缺少数据文件", item.Name)
		}
		body, err := os.ReadFile(filepath.Join(dir, item.File))
		if err != nil {
			return nil, fmt.Errorf("备份缺少文件 %s: %w", item.File, err)
		}
		sum := sha256.Sum256(body)
		if item.SHA256 != "" && item.SHA256 != hex.EncodeToString(sum[:]) {
			return nil, fmt.Errorf("备份文件 %s 校验和不匹配", item.File)
		}
		docs, err := unmarshalDocs(body)
		if err != nil {
			return nil, fmt.Errorf("备份文件 %s 损坏: %w", item.File, err)
		}
		if int64(len(docs)) != item.Count {
			return nil, fmt.Errorf("集合 %s 文档数与清单不一致", item.Name)
		}
		loaded.Docs[item.Name] = docs
	}
	return loaded, nil
}

func setRestoreState(db *store.DB, state string) error {
	if state == "" {
		_, err := db.C("ev_schema_flag").DeleteOne(db.Ctx(), bson.M{"k": restoreStateKey})
		return err
	}
	return writeFlag(db, restoreStateKey, state)
}

func restoreState(db *store.DB) (string, error) {
	doc, err := db.FindOne("ev_schema_flag", bson.M{"k": restoreStateKey})
	if err == store.ErrNoDocuments {
		return "", nil
	}
	if err != nil {
		names, listErr := db.MDB.ListCollectionNames(db.Ctx(), bson.M{"name": "ev_schema_flag"})
		if listErr != nil {
			return "", err
		}
		if len(names) == 0 {
			return "", nil
		}
		return "", err
	}
	return store.Str(doc, "v"), nil
}

func applyLoadedBackup(ctx context.Context, db *store.DB, loaded *loadedBackup, abortAfter int) error {
	applied := 0
	for _, item := range loaded.Manifest.Items {
		if isLegacyName(item.Name) {
			continue
		}
		if err := restoreOneCollection(ctx, db, item, loaded.Docs[item.Name]); err != nil {
			return err
		}
		applied++
		if abortAfter > 0 && applied >= abortAfter {
			return fmt.Errorf("恢复写入中途失败")
		}
	}
	return verifyRestored(ctx, db, loaded)
}

func restoreOneCollection(ctx context.Context, db *store.DB, item collBackupMeta, docs []bson.M) error {
	exists, err := collectionExists(ctx, db, item.Name)
	if err != nil {
		return err
	}
	if !item.Exists {
		if exists {
			return db.MDB.Collection(item.Name).Drop(ctx)
		}
		return nil
	}
	if !exists {
		opts := options.CreateCollection()
		if item.Validator != nil {
			opts.SetValidator(item.Validator)
		}
		if item.ValidationLevel != "" {
			opts.SetValidationLevel(item.ValidationLevel)
		}
		if item.ValidationAction != "" {
			opts.SetValidationAction(item.ValidationAction)
		}
		if err := db.MDB.CreateCollection(ctx, item.Name, opts); err != nil {
			return err
		}
	} else {
		if _, err := db.C(item.Name).DeleteMany(ctx, bson.M{}); err != nil {
			return err
		}
		if item.Validator != nil {
			cmd := bson.D{
				{Key: "collMod", Value: item.Name},
				{Key: "validator", Value: item.Validator},
			}
			if item.ValidationLevel != "" {
				cmd = append(cmd, bson.E{Key: "validationLevel", Value: item.ValidationLevel})
			}
			if item.ValidationAction != "" {
				cmd = append(cmd, bson.E{Key: "validationAction", Value: item.ValidationAction})
			}
			if err := db.MDB.RunCommand(ctx, cmd).Err(); err != nil {
				return err
			}
		}
	}
	if err := syncIndexes(ctx, db, item); err != nil {
		return err
	}
	if item.Name == migrationColl {
		_, _ = db.C(migrationColl).DeleteMany(ctx, bson.M{"_id": bson.M{"$regex": ":lock$"}})
	}
	if len(docs) == 0 {
		return nil
	}
	items := make([]any, 0, len(docs))
	for _, doc := range docs {
		items = append(items, doc)
	}
	_, err = db.C(item.Name).InsertMany(ctx, items)
	return err
}

func syncIndexes(ctx context.Context, db *store.DB, item collBackupMeta) error {
	cur, err := db.C(item.Name).Indexes().List(ctx)
	if err != nil {
		return err
	}
	var current []bson.M
	if err := cur.All(ctx, &current); err != nil {
		return err
	}
	want := map[string]bson.M{}
	for _, idx := range item.Indexes {
		name := store.Str(idx, "name")
		if name == "" || name == "_id_" {
			continue
		}
		want[name] = idx
	}
	have := map[string]bool{}
	for _, idx := range current {
		name := store.Str(idx, "name")
		if name == "" || name == "_id_" {
			continue
		}
		have[name] = true
		if _, ok := want[name]; !ok {
			if _, err := db.C(item.Name).Indexes().DropOne(ctx, name); err != nil {
				return err
			}
		}
	}
	for name, idx := range want {
		if have[name] {
			continue
		}
		model, err := indexModelFromDoc(idx)
		if err != nil {
			return err
		}
		if _, err := db.C(item.Name).Indexes().CreateOne(ctx, model); err != nil {
			return err
		}
	}
	return nil
}

func indexModelFromDoc(idx bson.M) (mongo.IndexModel, error) {
	keys, ok := idx["key"]
	if !ok {
		return mongo.IndexModel{}, fmt.Errorf("索引缺少 key")
	}
	opt := options.Index().SetName(store.Str(idx, "name"))
	if unique, ok := idx["unique"].(bool); ok && unique {
		opt.SetUnique(true)
	}
	if exp, ok := idx["expireAfterSeconds"]; ok {
		opt.SetExpireAfterSeconds(int32(store.Int64(bson.M{"v": exp}, "v")))
	}
	if pf, ok := idx["partialFilterExpression"]; ok {
		opt.SetPartialFilterExpression(pf)
	}
	if sparse, ok := idx["sparse"].(bool); ok && sparse {
		opt.SetSparse(true)
	}
	return mongo.IndexModel{Keys: keys, Options: opt}, nil
}

func verifyRestored(ctx context.Context, db *store.DB, loaded *loadedBackup) error {
	for _, item := range loaded.Manifest.Items {
		exists, err := collectionExists(ctx, db, item.Name)
		if err != nil {
			return err
		}
		if exists != item.Exists {
			return fmt.Errorf("恢复后集合 %s 存在性不一致", item.Name)
		}
		if !item.Exists {
			continue
		}
		n, err := db.CountCtx(ctx, item.Name, bson.M{})
		if err != nil {
			return err
		}
		if n != item.Count {
			return fmt.Errorf("恢复后集合 %s 文档数=%d 期望 %d", item.Name, n, item.Count)
		}
	}
	return nil
}

func rollbackVersionState(db *store.DB, loaded *loadedBackup) error {
	schema := loaded.Manifest.SchemaVersion
	if schema == "" {
		_, _ = db.C("ev_schema_flag").DeleteOne(db.Ctx(), bson.M{"k": schemaVersionKey})
	} else if err := writeSchemaVersion(db, schema); err != nil {
		return err
	}
	version := loaded.Manifest.Version
	if version == "" || version == "manual" || version == "safety" {
		return saveRestoreAudit(db, loaded.Manifest.ID, "restored")
	}
	recs, err := db.Find(migrationColl, bson.M{"version": bson.M{"$exists": true}}, nil, 0, 0)
	if err != nil && err != store.ErrNoDocuments {
		// 集合可能刚被恢复成不存在。
		exists, existErr := collectionExists(context.Background(), db, migrationColl)
		if existErr != nil {
			return existErr
		}
		if !exists {
			return saveRestoreAudit(db, loaded.Manifest.ID, "restored")
		}
		return err
	}
	seen := false
	for _, rec := range recs {
		id := store.Str(rec, "_id")
		if strings.HasSuffix(id, ":lock") || strings.HasPrefix(id, "restore:") {
			continue
		}
		ver := store.Str(rec, "version")
		if ver == "" {
			ver = id
		}
		if !seen && ver != version && store.Str(rec, "backup_id") != loaded.Manifest.ID {
			continue
		}
		if ver == version {
			seen = true
		}
		if !seen {
			continue
		}
		if err := saveRecord(db, ver, bson.M{
			"version": ver, "status": "rolled_back",
			"backup_id": loaded.Manifest.ID, "rolled_back_at": time.Now().UTC(),
			"previous_status": store.Str(rec, "status"),
		}); err != nil {
			return err
		}
	}
	return saveRestoreAudit(db, loaded.Manifest.ID, "restored")
}

func saveRestoreAudit(db *store.DB, backupID, status string) error {
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	id := fmt.Sprintf("restore:%s:%d", backupID, time.Now().UTC().UnixNano())
	_, err := db.C(migrationColl).InsertOne(db.Ctx(), bson.M{
		"_id": id, "kind": "restore", "backup_id": backupID, "status": status, "at": time.Now().UTC(),
	})
	return err
}

// RestoreBackup 先完整校验备份，再恢复被改集合。失败时回到恢复前状态，或标记为不可启动。
func RestoreBackup(ctx context.Context, db *store.DB, root, backupID string, opts Options) error {
	if root == "" {
		root = defaultBackupRoot()
	}
	opts.BackupRoot = root
	if err := guardWriteHandle(ctx, db, normalizeOpts(opts)); err != nil {
		return err
	}
	loaded, err := ValidateBackup(root, backupID)
	if err != nil {
		return err
	}
	beforeLegacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return err
	}
	safetyRoot := filepath.Join(root, ".safety")
	safetyCols := append([]string{}, loaded.Manifest.Collections...)
	safetyID, err := BackupCollections(ctx, db, safetyCols, safetyRoot, "safety")
	if err != nil {
		return fmt.Errorf("无法保存恢复前快照: %w", err)
	}
	safety, err := ValidateBackup(safetyRoot, safetyID)
	if err != nil {
		return err
	}
	if err := ensureMetaCollections(db); err != nil {
		return err
	}
	if err := setRestoreState(db, "in_progress:"+backupID); err != nil {
		return err
	}
	applyErr := applyLoadedBackup(ctx, db, loaded, RestoreAbortAfter)
	if applyErr == nil {
		applyErr = rollbackVersionState(db, loaded)
	}
	afterLegacy, legErr := listLegacyCounts(ctx, db)
	if applyErr == nil && legErr != nil {
		applyErr = legErr
	}
	if applyErr == nil {
		if len(beforeLegacy) != len(afterLegacy) {
			applyErr = fmt.Errorf("恢复后 legacy 集合数量变化")
		} else {
			for name, n := range beforeLegacy {
				if afterLegacy[name] != n {
					applyErr = fmt.Errorf("恢复后 legacy 集合 %s 文档数变化", name)
					break
				}
			}
		}
	}
	if applyErr != nil {
		if rbErr := applyLoadedBackup(ctx, db, safety, 0); rbErr != nil {
			_ = setRestoreState(db, "failed:"+backupID)
			return fmt.Errorf("恢复失败且无法回到操作前状态，库已标记为不可启动: %v; 回退错误: %w", applyErr, rbErr)
		}
		_ = setRestoreState(db, "")
		_ = saveRestoreAudit(db, backupID, "restore_reverted")
		return fmt.Errorf("恢复失败，已回到恢复前状态: %w", applyErr)
	}
	if err := setRestoreState(db, ""); err != nil {
		return err
	}
	return nil
}

// LatestBackupID 返回某版本最近一次备份编号。
func LatestBackupID(root, version string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var latest string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), version+"-") {
			if e.Name() > latest {
				latest = e.Name()
			}
		}
	}
	if latest == "" {
		return "", fmt.Errorf("没有版本 %s 的备份", version)
	}
	return latest, nil
}

func marshalDocs(docs []bson.M) ([]byte, error) {
	if docs == nil {
		docs = []bson.M{}
	}
	parts := make([]bson.Raw, 0, len(docs))
	for _, doc := range docs {
		raw, err := bson.Marshal(doc)
		if err != nil {
			return nil, err
		}
		parts = append(parts, raw)
	}
	return bson.MarshalExtJSON(bson.M{"docs": parts}, true, false)
}

func unmarshalDocs(body []byte) ([]bson.M, error) {
	var wrap struct {
		Docs []bson.M `bson:"docs"`
	}
	if err := bson.UnmarshalExtJSON(body, true, &wrap); err != nil {
		return nil, err
	}
	if wrap.Docs == nil {
		return []bson.M{}, nil
	}
	return wrap.Docs, nil
}

func loadBackupDocs(root, backupID, coll string) ([]bson.M, error) {
	loaded, err := ValidateBackup(root, backupID)
	if err != nil {
		return nil, err
	}
	return loaded.Docs[coll], nil
}
