package db

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

type backupManifest struct {
	ID          string           `json:"id"`
	Version     string           `json:"version"`
	CreatedAt   time.Time        `json:"created_at"`
	Counts      map[string]int64 `json:"counts"`
	Legacy      map[string]int64 `json:"legacy"`
	Collections []string         `json:"collections"`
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

// BackupCollections 备份将要修改的非 legacy 集合，并记录文档数。
func BackupCollections(ctx context.Context, db *store.DB, colls []string, root, version string) (string, error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	id := fmt.Sprintf("%s-%d", version, time.Now().UTC().UnixNano())
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	if len(colls) == 0 {
		colls = append([]string{}, collections...)
	}
	legacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return "", err
	}
	man := backupManifest{
		ID: id, Version: version, CreatedAt: time.Now().UTC(),
		Counts: map[string]int64{}, Legacy: legacy,
	}
	seen := map[string]bool{}
	for _, coll := range colls {
		if coll == "" || isLegacyName(coll) || seen[coll] {
			continue
		}
		seen[coll] = true
		man.Collections = append(man.Collections, coll)
		docs, err := db.FindCtx(ctx, coll, bson.M{}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
		if err != nil {
			// 集合尚不存在时按空备份。
			docs = nil
		}
		man.Counts[coll] = int64(len(docs))
		raw, err := marshalDocs(docs)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, coll+".json"), raw, 0644); err != nil {
			return "", err
		}
	}
	raw, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0644); err != nil {
		return "", err
	}
	return id, nil
}

// RestoreBackup 用指定备份恢复被改集合。不触碰 legacy_ev_*。
func RestoreBackup(ctx context.Context, db *store.DB, root, backupID string, opts Options) error {
	if root == "" {
		root = defaultBackupRoot()
	}
	opts.BackupRoot = root
	if err := guardWrite(normalizeOpts(opts)); err != nil {
		return err
	}
	dir := filepath.Join(root, backupID)
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return fmt.Errorf("找不到备份 %s: %w", backupID, err)
	}
	var man backupManifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return err
	}
	beforeLegacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return err
	}
	for _, coll := range man.Collections {
		if isLegacyName(coll) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, coll+".json"))
		if err != nil {
			return err
		}
		docs, err := unmarshalDocs(body)
		if err != nil {
			return err
		}
		if err := db.MDB.Collection(coll).Drop(ctx); err != nil {
			return err
		}
		if len(docs) == 0 {
			continue
		}
		items := make([]any, 0, len(docs))
		for _, doc := range docs {
			items = append(items, doc)
		}
		if _, err := db.C(coll).InsertMany(ctx, items); err != nil {
			return err
		}
	}
	afterLegacy, err := listLegacyCounts(ctx, db)
	if err != nil {
		return err
	}
	if len(beforeLegacy) != len(afterLegacy) {
		return fmt.Errorf("恢复后 legacy 集合数量变化")
	}
	for name, n := range beforeLegacy {
		if afterLegacy[name] != n {
			return fmt.Errorf("恢复后 legacy 集合 %s 文档数变化", name)
		}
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
