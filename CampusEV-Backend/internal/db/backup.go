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
	Name             string            `json:"name"`
	Exists           bool              `json:"exists"`
	Count            int64             `json:"count"`
	File             string            `json:"file,omitempty"`
	SHA256           string            `json:"sha256,omitempty"`
	Options          json.RawMessage   `json:"options,omitempty"`
	Indexes          []json.RawMessage `json:"indexes,omitempty"`
	Validator        json.RawMessage   `json:"validator,omitempty"`
	ValidationLevel  string            `json:"validation_level,omitempty"`
	ValidationAction string            `json:"validation_action,omitempty"`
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

// RestoreCrashAfter 仅供测试：在指定步骤模拟进程退出，不走错误补偿。
var RestoreCrashAfter string

func crashIf(step string) {
	if RestoreCrashAfter != "" && RestoreCrashAfter == step {
		panic("restore-crash:" + step)
	}
}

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
		if coll == "" || isLegacyName(coll) || isControlName(coll) || seen[coll] {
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

func marshalExtJSON(v any) (json.RawMessage, error) {
	raw, err := bson.MarshalExtJSON(v, true, false)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func listIndexJSON(ctx context.Context, db *store.DB, name string) ([]json.RawMessage, error) {
	cur, err := db.C(name).Indexes().List(ctx)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []json.RawMessage
	for cur.Next(ctx) {
		ext, err := bson.MarshalExtJSON(cur.Current, true, false)
		if err != nil {
			return nil, err
		}
		out = append(out, ext)
	}
	return out, cur.Err()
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
	if len(specs) == 1 && len(specs[0].Options) > 0 {
		ext, err := bson.MarshalExtJSON(specs[0].Options, true, false)
		if err != nil {
			return meta, nil, err
		}
		meta.Options = ext
		var opts bson.M
		if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
			return meta, nil, err
		}
		if v, ok := opts["validator"]; ok && v != nil {
			raw, err := marshalExtJSON(v)
			if err != nil {
				return meta, nil, err
			}
			if string(raw) != "{}" && string(raw) != "null" {
				meta.Validator = raw
			}
		}
		if v, ok := opts["validationLevel"].(string); ok {
			meta.ValidationLevel = v
		}
		if v, ok := opts["validationAction"].(string); ok {
			meta.ValidationAction = v
		}
		if len(meta.Validator) > 0 {
			if meta.ValidationLevel == "" {
				meta.ValidationLevel = "strict"
			}
			if meta.ValidationAction == "" {
				meta.ValidationAction = "error"
			}
		}
	}
	indexes, err := listIndexJSON(ctx, db, name)
	if err != nil {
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
	st, err := loadControlState(db)
	if err != nil {
		return "", err
	}
	if st.Status == statusRestoring {
		return "", fmt.Errorf("恢复未完成，拒绝备份")
	}
	if version == "manual" && !controlIdle(st) {
		return "", fmt.Errorf("当前状态为 %s，拒绝手工备份", st.Status)
	}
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

func indexDocFromJSON(raw json.RawMessage) (bson.D, error) {
	var doc bson.D
	if err := bson.UnmarshalExtJSON(raw, true, &doc); err != nil {
		var m bson.M
		if err2 := json.Unmarshal(raw, &m); err2 != nil {
			return nil, fmt.Errorf("索引定义无法解析: %w", err)
		}
		b, err2 := bson.Marshal(m)
		if err2 != nil {
			return nil, err2
		}
		if err2 := bson.Unmarshal(b, &doc); err2 != nil {
			return nil, err2
		}
	}
	return doc, nil
}

func indexField(doc bson.D, key string) (any, bool) {
	for _, e := range doc {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

func indexNameOf(doc bson.D) string {
	v, ok := indexField(doc, "name")
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

func indexKeysOf(doc bson.D) (bson.D, error) {
	v, ok := indexField(doc, "key")
	if !ok {
		return nil, fmt.Errorf("索引缺少 key")
	}
	switch keys := v.(type) {
	case bson.D:
		return keys, nil
	case bson.M:
		return nil, fmt.Errorf("索引键丢失顺序")
	default:
		raw, err := bson.Marshal(bson.D{{Key: "key", Value: v}})
		if err != nil {
			return nil, err
		}
		var wrap struct {
			Key bson.D `bson:"key"`
		}
		if err := bson.Unmarshal(raw, &wrap); err != nil {
			return nil, fmt.Errorf("索引键无法按顺序还原: %w", err)
		}
		return wrap.Key, nil
	}
}

func validateIndexRebuildable(raw json.RawMessage) error {
	doc, err := indexDocFromJSON(raw)
	if err != nil {
		return err
	}
	name := indexNameOf(doc)
	if name == "" {
		return fmt.Errorf("索引缺少名称")
	}
	keys, err := indexKeysOf(doc)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return fmt.Errorf("索引 %s 缺少键", name)
	}
	_, err = indexModelFromDef(doc)
	return err
}

// ValidateBackup 在改库前核对清单、文件、校验和、文档数和索引可重建性。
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
	if len(man.Collections) == 0 {
		return nil, fmt.Errorf("备份清单缺少集合列表")
	}
	if len(man.Items) == 0 {
		return nil, fmt.Errorf("备份清单缺少集合元数据")
	}
	itemByName := map[string]collBackupMeta{}
	for _, item := range man.Items {
		if item.Name == "" {
			return nil, fmt.Errorf("备份清单含空集合名")
		}
		if isLegacyName(item.Name) {
			return nil, fmt.Errorf("备份清单不应包含 legacy 集合 %s", item.Name)
		}
		if isControlName(item.Name) {
			return nil, fmt.Errorf("备份清单不应包含控制集合 %s", item.Name)
		}
		if _, dup := itemByName[item.Name]; dup {
			return nil, fmt.Errorf("备份清单集合 %s 重复", item.Name)
		}
		itemByName[item.Name] = item
	}
	seenColl := map[string]bool{}
	for _, name := range man.Collections {
		if seenColl[name] {
			return nil, fmt.Errorf("备份清单集合列表重复 %s", name)
		}
		seenColl[name] = true
		if _, ok := itemByName[name]; !ok {
			return nil, fmt.Errorf("备份清单缺少集合 %s 的元数据", name)
		}
	}
	for name := range itemByName {
		if !seenColl[name] {
			return nil, fmt.Errorf("备份清单集合列表缺少 %s", name)
		}
	}
	loaded := &loadedBackup{Manifest: man, Docs: map[string][]bson.M{}}
	for _, name := range man.Collections {
		item := itemByName[name]
		if man.Counts != nil {
			if n, ok := man.Counts[name]; ok && n != item.Count {
				return nil, fmt.Errorf("集合 %s 计数与清单不一致", name)
			}
		}
		for _, idx := range item.Indexes {
			if err := validateIndexRebuildable(idx); err != nil {
				return nil, fmt.Errorf("集合 %s 索引不可重建: %w", name, err)
			}
		}
		if !item.Exists {
			if item.Count != 0 {
				return nil, fmt.Errorf("集合 %s 标记不存在但计数非零", name)
			}
			continue
		}
		if item.File == "" {
			return nil, fmt.Errorf("集合 %s 缺少数据文件", name)
		}
		if item.SHA256 == "" {
			return nil, fmt.Errorf("集合 %s 缺少校验和", name)
		}
		body, err := os.ReadFile(filepath.Join(dir, item.File))
		if err != nil {
			return nil, fmt.Errorf("备份缺少文件 %s: %w", item.File, err)
		}
		sum := sha256.Sum256(body)
		if item.SHA256 != hex.EncodeToString(sum[:]) {
			return nil, fmt.Errorf("备份文件 %s 校验和不匹配", item.File)
		}
		docs, err := unmarshalDocs(body)
		if err != nil {
			return nil, fmt.Errorf("备份文件 %s 损坏: %w", item.File, err)
		}
		if int64(len(docs)) != item.Count {
			return nil, fmt.Errorf("集合 %s 文档数与清单不一致", name)
		}
		loaded.Docs[name] = docs
	}
	return loaded, nil
}

func applyLoadedBackup(ctx context.Context, db *store.DB, loaded *loadedBackup, abortAfter int) error {
	applied := 0
	itemByName := map[string]collBackupMeta{}
	for _, item := range loaded.Manifest.Items {
		itemByName[item.Name] = item
	}
	for _, name := range loaded.Manifest.Collections {
		item := itemByName[name]
		if isLegacyName(item.Name) || isControlName(item.Name) {
			continue
		}
		if err := restoreOneCollection(ctx, db, item, loaded.Docs[item.Name]); err != nil {
			return err
		}
		crashIf("coll:" + item.Name)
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
	validator, err := decodeOptionalDoc(item.Validator)
	if err != nil {
		return err
	}
	if !exists {
		if err := db.MDB.CreateCollection(ctx, item.Name); err != nil {
			return err
		}
	} else {
		if err := relaxCollectionForRestore(ctx, db, item); err != nil {
			return err
		}
		if _, err := db.C(item.Name).DeleteMany(ctx, bson.M{}); err != nil {
			return err
		}
	}
	if len(docs) > 0 {
		items := make([]any, 0, len(docs))
		for _, doc := range docs {
			items = append(items, doc)
		}
		if _, err := db.C(item.Name).InsertMany(ctx, items); err != nil {
			return err
		}
	}
	if err := syncIndexes(ctx, db, item); err != nil {
		return err
	}
	return restoreValidator(ctx, db, item, validator)
}

func backupIndexNames(item collBackupMeta) map[string]bool {
	out := map[string]bool{"_id_": true}
	for _, raw := range item.Indexes {
		doc, err := indexDocFromJSON(raw)
		if err != nil {
			continue
		}
		if name := indexNameOf(doc); name != "" {
			out[name] = true
		}
	}
	return out
}

func relaxCollectionForRestore(ctx context.Context, db *store.DB, item collBackupMeta) error {
	if err := db.MDB.RunCommand(ctx, bson.D{
		{Key: "collMod", Value: item.Name},
		{Key: "validationLevel", Value: "off"},
	}).Err(); err != nil {
		return err
	}
	want := backupIndexNames(item)
	current, err := currentIndexDocs(ctx, db, item.Name)
	if err != nil {
		return err
	}
	for _, doc := range current {
		name := indexNameOf(doc)
		if name == "" || name == "_id_" || want[name] {
			continue
		}
		unique := false
		if v, ok := indexField(doc, "unique"); ok {
			unique, _ = v.(bool)
		}
		if !unique {
			continue
		}
		// 只去掉会挡住旧数据的新增唯一索引；恢复路径不删除备份中已有的旧索引。
		if _, err := db.C(item.Name).Indexes().DropOne(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func decodeOptionalDoc(raw json.RawMessage) (bson.D, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return nil, nil
	}
	var doc bson.D
	if err := bson.UnmarshalExtJSON(raw, true, &doc); err != nil {
		return nil, err
	}
	if len(doc) == 0 {
		return nil, nil
	}
	return doc, nil
}

func restoreValidator(ctx context.Context, db *store.DB, item collBackupMeta, validator bson.D) error {
	cmd := bson.D{{Key: "collMod", Value: item.Name}}
	if validator == nil {
		cmd = append(cmd, bson.E{Key: "validator", Value: bson.D{}})
	} else {
		cmd = append(cmd, bson.E{Key: "validator", Value: validator})
	}
	level := item.ValidationLevel
	action := item.ValidationAction
	if validator == nil {
		if level == "" {
			level = "off"
		}
	} else {
		if level == "" {
			level = "strict"
		}
		if action == "" {
			action = "error"
		}
	}
	if level != "" {
		cmd = append(cmd, bson.E{Key: "validationLevel", Value: level})
	}
	if action != "" {
		cmd = append(cmd, bson.E{Key: "validationAction", Value: action})
	}
	return db.MDB.RunCommand(ctx, cmd).Err()
}

func currentIndexDocs(ctx context.Context, db *store.DB, coll string) ([]bson.D, error) {
	raws, err := listIndexJSON(ctx, db, coll)
	if err != nil {
		return nil, err
	}
	out := make([]bson.D, 0, len(raws))
	for _, raw := range raws {
		doc, err := indexDocFromJSON(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, nil
}

func canonicalIndex(doc bson.D) (string, error) {
	name := indexNameOf(doc)
	keys, err := indexKeysOf(doc)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%v", k.Key, k.Value))
	}
	unique := false
	if v, ok := indexField(doc, "unique"); ok {
		unique, _ = v.(bool)
	}
	ttl := "none"
	if v, ok := indexField(doc, "expireAfterSeconds"); ok {
		ttl = fmt.Sprint(v)
	}
	partial := ""
	if v, ok := indexField(doc, "partialFilterExpression"); ok && v != nil {
		raw, err := bson.MarshalExtJSON(v, true, false)
		if err != nil {
			return "", err
		}
		partial = string(raw)
	}
	sparse := false
	if v, ok := indexField(doc, "sparse"); ok {
		sparse, _ = v.(bool)
	}
	return fmt.Sprintf("%s|%s|unique=%v|ttl=%s|partial=%s|sparse=%v", name, strings.Join(parts, ","), unique, ttl, partial, sparse), nil
}

func preflightIndexConflicts(ctx context.Context, db *store.DB, loaded *loadedBackup) error {
	itemByName := map[string]collBackupMeta{}
	for _, item := range loaded.Manifest.Items {
		itemByName[item.Name] = item
	}
	for _, name := range loaded.Manifest.Collections {
		item := itemByName[name]
		if !item.Exists {
			continue
		}
		exists, err := collectionExists(ctx, db, name)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		current, err := currentIndexDocs(ctx, db, name)
		if err != nil {
			return err
		}
		have := map[string]bson.D{}
		for _, doc := range current {
			n := indexNameOf(doc)
			if n == "" || n == "_id_" {
				continue
			}
			have[n] = doc
		}
		for _, raw := range item.Indexes {
			want, err := indexDocFromJSON(raw)
			if err != nil {
				return err
			}
			n := indexNameOf(want)
			if n == "" || n == "_id_" {
				continue
			}
			got, ok := have[n]
			if !ok {
				continue
			}
			wantSig, err := canonicalIndex(want)
			if err != nil {
				return err
			}
			gotSig, err := canonicalIndex(got)
			if err != nil {
				return err
			}
			if wantSig != gotSig {
				return fmt.Errorf("集合 %s 已有同名但定义不同的索引 %s，拒绝在改库前覆盖", name, n)
			}
		}
	}
	return nil
}

func syncIndexes(ctx context.Context, db *store.DB, item collBackupMeta) error {
	current, err := currentIndexDocs(ctx, db, item.Name)
	if err != nil {
		return err
	}
	have := map[string]bson.D{}
	for _, doc := range current {
		name := indexNameOf(doc)
		if name == "" || name == "_id_" {
			continue
		}
		have[name] = doc
	}
	for _, raw := range item.Indexes {
		want, err := indexDocFromJSON(raw)
		if err != nil {
			return err
		}
		name := indexNameOf(want)
		if name == "" || name == "_id_" {
			continue
		}
		if got, ok := have[name]; ok {
			wantSig, err := canonicalIndex(want)
			if err != nil {
				return err
			}
			gotSig, err := canonicalIndex(got)
			if err != nil {
				return err
			}
			if wantSig != gotSig {
				return fmt.Errorf("集合 %s 索引 %s 与备份定义不一致", item.Name, name)
			}
			continue
		}
		model, err := indexModelFromDef(want)
		if err != nil {
			return err
		}
		if _, err := db.C(item.Name).Indexes().CreateOne(ctx, model); err != nil {
			return err
		}
	}
	return nil
}

func indexModelFromDef(doc bson.D) (mongo.IndexModel, error) {
	keys, err := indexKeysOf(doc)
	if err != nil {
		return mongo.IndexModel{}, err
	}
	name := indexNameOf(doc)
	opt := options.Index().SetName(name)
	if v, ok := indexField(doc, "unique"); ok {
		if unique, _ := v.(bool); unique {
			opt.SetUnique(true)
		}
	}
	if v, ok := indexField(doc, "expireAfterSeconds"); ok {
		opt.SetExpireAfterSeconds(int32(store.Int64(bson.M{"v": v}, "v")))
	}
	if v, ok := indexField(doc, "partialFilterExpression"); ok && v != nil {
		opt.SetPartialFilterExpression(v)
	}
	if v, ok := indexField(doc, "sparse"); ok {
		if sparse, _ := v.(bool); sparse {
			opt.SetSparse(true)
		}
	}
	return mongo.IndexModel{Keys: keys, Options: opt}, nil
}

func collectionValidationMode(ctx context.Context, db *store.DB, name string) (string, string, error) {
	specs, err := db.MDB.ListCollectionSpecifications(ctx, bson.M{"name": name})
	if err != nil {
		return "", "", err
	}
	if len(specs) != 1 || len(specs[0].Options) == 0 {
		return "strict", "error", nil
	}
	var opts bson.M
	if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
		return "", "", err
	}
	level, _ := opts["validationLevel"].(string)
	action, _ := opts["validationAction"].(string)
	if level == "" {
		level = "strict"
	}
	if action == "" {
		action = "error"
	}
	return level, action, nil
}

func collectionValidator(ctx context.Context, db *store.DB, name string) (bool, error) {
	specs, err := db.MDB.ListCollectionSpecifications(ctx, bson.M{"name": name})
	if err != nil {
		return false, err
	}
	if len(specs) != 1 || len(specs[0].Options) == 0 {
		return false, nil
	}
	var opts bson.M
	if err := bson.Unmarshal(specs[0].Options, &opts); err != nil {
		return false, err
	}
	v, ok := opts["validator"]
	if !ok || v == nil {
		return false, nil
	}
	switch m := v.(type) {
	case bson.M:
		return len(m) > 0, nil
	case bson.D:
		return len(m) > 0, nil
	default:
		return true, nil
	}
}

func verifyRestored(ctx context.Context, db *store.DB, loaded *loadedBackup) error {
	itemByName := map[string]collBackupMeta{}
	for _, item := range loaded.Manifest.Items {
		itemByName[item.Name] = item
	}
	for _, name := range loaded.Manifest.Collections {
		item := itemByName[name]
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
		wantValidator := len(item.Validator) > 0 && string(item.Validator) != "{}" && string(item.Validator) != "null"
		gotValidator, err := collectionValidator(ctx, db, item.Name)
		if err != nil {
			return err
		}
		if wantValidator != gotValidator {
			return fmt.Errorf("恢复后集合 %s 校验器有无与备份不一致", item.Name)
		}
		gotLevel, gotAction, err := collectionValidationMode(ctx, db, item.Name)
		if err != nil {
			return err
		}
		wantLevel, wantAction := item.ValidationLevel, item.ValidationAction
		if wantValidator {
			if wantLevel == "" {
				wantLevel = "strict"
			}
			if wantAction == "" {
				wantAction = "error"
			}
		}
		if wantValidator && (gotLevel != wantLevel || gotAction != wantAction) {
			return fmt.Errorf("恢复后集合 %s 校验级别或动作不一致", item.Name)
		}
		current, err := currentIndexDocs(ctx, db, item.Name)
		if err != nil {
			return err
		}
		have := map[string]bson.D{}
		for _, doc := range current {
			n := indexNameOf(doc)
			if n == "" {
				continue
			}
			have[n] = doc
		}
		for _, raw := range item.Indexes {
			want, err := indexDocFromJSON(raw)
			if err != nil {
				return err
			}
			n := indexNameOf(want)
			got, ok := have[n]
			if !ok {
				return fmt.Errorf("恢复后集合 %s 缺少索引 %s", item.Name, n)
			}
			wantSig, err := canonicalIndex(want)
			if err != nil {
				return err
			}
			gotSig, err := canonicalIndex(got)
			if err != nil {
				return err
			}
			if wantSig != gotSig {
				return fmt.Errorf("恢复后集合 %s 索引 %s 定义不一致", item.Name, n)
			}
		}
	}
	return nil
}

func latestRollbackBackupID(db *store.DB, versions []Version) (string, string, error) {
	st, err := loadControlState(db)
	if err != nil {
		return "", "", err
	}
	if (st.Status == statusMigrating || st.Status == statusRestoring) && st.BackupID != "" {
		return st.BackupID, st.TargetVersion, nil
	}
	latestVer := ""
	latestBackup := ""
	rolledVer := ""
	rolledBackup := ""
	for _, ver := range versions {
		rec, err := loadRecord(db, ver.ID)
		if err != nil {
			return "", "", err
		}
		if rec == nil {
			continue
		}
		status := store.Str(rec, "status")
		if status == "done" || status == "running" || status == "blocked" {
			latestVer = ver.ID
			latestBackup = store.Str(rec, "backup_id")
		}
		if status == "rolled_back" && store.Str(rec, "backup_id") != "" {
			rolledVer = ver.ID
			rolledBackup = store.Str(rec, "backup_id")
		}
	}
	if latestBackup != "" {
		return latestBackup, latestVer, nil
	}
	return rolledBackup, rolledVer, nil
}

func refuseNonLatestVersionRestore(db *store.DB, loaded *loadedBackup, opts Options) error {
	version := loaded.Manifest.Version
	if version == "" || version == "manual" || version == "safety" {
		return nil
	}
	wantID, latest, err := latestRollbackBackupID(db, opts.Versions)
	if err != nil {
		return err
	}
	if wantID == "" {
		return nil
	}
	if loaded.Manifest.ID != wantID {
		return fmt.Errorf("只能用最近一次 up 的备份回滚（版本 %s，备份 %s），拒绝恢复 %s", latest, wantID, loaded.Manifest.ID)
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
	if err := saveRecord(db, version, bson.M{
		"version": version, "status": "rolled_back",
		"backup_id": loaded.Manifest.ID, "rolled_back_at": time.Now().UTC(),
	}); err != nil {
		return err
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

// RestoreBackup 按固定顺序恢复：校验整份备份、进入 restoring、改数据、核对并回到 idle。
func RestoreBackup(ctx context.Context, db *store.DB, root, backupID string, opts Options) error {
	if root == "" {
		root = defaultBackupRoot()
	}
	opts = normalizeOpts(opts)
	opts.BackupRoot = root
	if err := guardWriteHandle(ctx, db, opts); err != nil {
		return err
	}
	loaded, err := ValidateBackup(root, backupID)
	if err != nil {
		return err
	}
	st, err := loadControlState(db)
	if err != nil {
		return err
	}
	var run ControlState
	switch {
	case st.Status == statusRestoring:
		if st.BackupID != backupID {
			return fmt.Errorf("恢复中的状态只能由同一备份编号接续")
		}
		if holderAlive(st) {
			return fmt.Errorf("持有者仍在运行，拒绝抢占")
		}
		run, err = takeoverControl(db, statusRestoring, st.RunID, backupID)
		if err != nil {
			return err
		}
	case st.Status == statusMigrating:
		wantID, _, err := latestRollbackBackupID(db, opts.Versions)
		if err != nil {
			return err
		}
		if wantID != "" && wantID != backupID {
			return fmt.Errorf("迁移中只能用本次运行的备份回退")
		}
		if st.BackupID != "" && wantID == "" && st.BackupID != backupID {
			return fmt.Errorf("迁移中只能用本次运行的备份回退")
		}
		if holderAlive(st) {
			return fmt.Errorf("有活动的迁移任务，拒绝恢复")
		}
		if _, err := takeoverControl(db, statusMigrating, st.RunID, st.BackupID); err != nil {
			return err
		}
		run, err = beginRestoreFromMigrating(db, backupID)
		if err != nil {
			return err
		}
	default:
		if err := refuseNonLatestVersionRestore(db, loaded, opts); err != nil {
			return err
		}
		run, err = beginControl(db, statusRestoring, loaded.Manifest.Version, backupID)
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
	crashIf("locked")
	if err := preflightIndexConflicts(ctx, db, loaded); err != nil {
		return err
	}
	crashIf("validated")
	crashIf("marked")

	beforeLegacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return err
	}
	if err := applyLoadedBackup(ctx, db, loaded, RestoreAbortAfter); err != nil {
		return fmt.Errorf("恢复未完成，库保持不可启动，请重试 restore: %w", err)
	}
	if err := rollbackVersionState(db, loaded); err != nil {
		return fmt.Errorf("恢复未完成，库保持不可启动，请重试 restore: %w", err)
	}
	afterLegacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return fmt.Errorf("恢复未完成，库保持不可启动，请重试 restore: %w", err)
	}
	if len(beforeLegacy) != len(afterLegacy) {
		return fmt.Errorf("恢复后 legacy 集合数量变化，库保持不可启动，请重试 restore")
	}
	for name, n := range beforeLegacy {
		if afterLegacy[name] != n {
			return fmt.Errorf("恢复后 legacy 集合 %s 文档数变化，库保持不可启动，请重试 restore", name)
		}
	}
	crashIf("verified")
	if err := finishControl(db, run); err != nil {
		return err
	}
	finished = true
	return nil
}

func beginRestoreFromMigrating(db *store.DB, backupID string) (ControlState, error) {
	cur, err := loadControlState(db)
	if err != nil {
		return ControlState{}, err
	}
	next := cur
	next.Status = statusRestoring
	next.BackupID = backupID
	next.Holder = newHolder()
	next.PID = os.Getpid()
	if err := casControlState(db, statusMigrating, cur.RunID, next); err != nil {
		return ControlState{}, err
	}
	return next, nil
}

// DownPreview 列出用最近一次 up 备份回退时会丢失的内容。
func DownPreview(ctx context.Context, db *store.DB, opts Options) (string, string, error) {
	opts = normalizeOpts(opts)
	backupID, version, err := latestRollbackBackupID(db, opts.Versions)
	if err != nil {
		return "", "", err
	}
	if backupID == "" {
		return "", "", fmt.Errorf("没有可回退的 up 备份")
	}
	loaded, err := ValidateBackup(opts.BackupRoot, backupID)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "down 将恢复备份 %s（版本 %s）。升级后的新写入会丢失：\n", backupID, version)
	for _, item := range loaded.Manifest.Items {
		if isControlName(item.Name) {
			continue
		}
		exists, err := collectionExists(ctx, db, item.Name)
		if err != nil {
			return "", "", err
		}
		cur := int64(0)
		if exists {
			cur, err = db.CountCtx(ctx, item.Name, bson.M{})
			if err != nil {
				return "", "", err
			}
		}
		if !item.Exists || cur != item.Count {
			fmt.Fprintf(&b, "- %s 当前 %d 条，备份 %d 条\n", item.Name, cur, item.Count)
		}
	}
	return backupID, b.String(), nil
}

// Down 用最近一次 up 的备份做恢复。必须显式确认，且只能在停写期间使用。
func Down(ctx context.Context, db *store.DB, opts Options) error {
	opts = normalizeOpts(opts)
	if !opts.ConfirmDown {
		_, preview, err := DownPreview(ctx, db, opts)
		if err != nil {
			return err
		}
		return fmt.Errorf("down 会丢失升级后的写入，只能在停写期间使用。请先核对下列内容并传入确认参数:\n%s", preview)
	}
	backupID, _, err := DownPreview(ctx, db, opts)
	if err != nil {
		return err
	}
	return RestoreBackup(ctx, db, opts.BackupRoot, backupID, opts)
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
