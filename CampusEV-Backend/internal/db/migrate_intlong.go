package db

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

const versionIntLong = "t_int_long"

type typeField struct {
	coll  string
	path  string
	image bool
}

func intLongFields() []typeField {
	return []typeField{
		{coll: "sys_user", path: "campus_id"},
		{coll: "sys_user", path: "school_id"},
		{coll: "ev_vehicle", path: "campus_id"},
		{coll: "ev_vehicle", path: "plate_nature"},
		{coll: "ev_vehicle", path: "image_paths", image: true},
		{coll: "ev_ride_order", path: "car.plate_nature"},
		{coll: "ev_charging_order", path: "car.plate_nature"},
	}
}

func intLongVersion() Version {
	return Version{
		ID:          versionIntLong,
		Collections: []string{"sys_user", "ev_vehicle", "ev_ride_order", "ev_charging_order"},
		Apply:       applyIntLongCleanup,
	}
}

func applyIntLongCleanup(ctx context.Context, db *store.DB, run *Run) error {
	resetScanProgress(run)
	if err := countIntLongTypes(ctx, db); err != nil {
		return err
	}
	for _, field := range intLongFields() {
		if err := cleanTypeField(ctx, db, run, field); err != nil {
			return err
		}
	}
	return nil
}

func resetScanProgress(run *Run) {
	run.Progress = map[string]collProgress{}
	run.LastID = nil
	run.LastColl = ""
}

func countIntLongTypes(ctx context.Context, db *store.DB) error {
	for _, field := range intLongFields() {
		exists, err := collectionExists(ctx, db, field.coll)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		for _, typ := range []string{"int", "long", "string", "array", "double"} {
			if _, err := db.CountCtx(ctx, field.coll, bson.M{field.path: bson.M{"$type": typ}}); err != nil {
				return err
			}
		}
	}
	return nil
}

func cleanTypeField(ctx context.Context, db *store.DB, run *Run, field typeField) error {
	progressKey := field.coll + "." + field.path
	for {
		filter := bson.M{field.path: bson.M{"$type": "int"}}
		if field.image {
			filter = bson.M{field.path: bson.M{"$type": "string"}}
		}
		docs, err := nextTypeBatch(ctx, db, run, field, progressKey, filter)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			break
		}
		for _, doc := range docs {
			if err := convertTypeDoc(ctx, db, run, field, doc); err != nil {
				return err
			}
		}
		if err := markTypeBatch(run, progressKey, docs); err != nil {
			return err
		}
	}
	return reportDirtyTypes(ctx, db, run, field)
}

func nextTypeBatch(ctx context.Context, db *store.DB, run *Run, field typeField, progressKey string, filter bson.M) ([]bson.M, error) {
	if p, ok := run.Progress[progressKey]; ok && p.LastID != nil {
		filter = bson.M{"$and": bson.A{filter, bson.M{"_id": bson.M{"$gt": p.LastID}}}}
	}
	exists, err := collectionExists(ctx, db, field.coll)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	docs, err := db.FindCtx(ctx, field.coll, filter, bson.D{{Key: "_id", Value: 1}}, 0, int64(run.BatchSize))
	if err != nil {
		return nil, err
	}
	run.LastColl = progressKey
	if len(docs) == 0 {
		return docs, nil
	}
	ids := make([]any, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc["_id"])
	}
	run.InFlightColl = progressKey
	run.InFlightIDs = ids
	if err := run.SaveProgress(); err != nil {
		return nil, err
	}
	return docs, nil
}

func markTypeBatch(run *Run, progressKey string, docs []bson.M) error {
	if len(docs) == 0 {
		return nil
	}
	last := docs[len(docs)-1]["_id"]
	p := run.Progress[progressKey]
	p.LastID = last
	p.Processed += int64(len(docs))
	if run.Progress == nil {
		run.Progress = map[string]collProgress{}
	}
	run.Progress[progressKey] = p
	run.LastID = last
	run.LastColl = progressKey
	run.Processed += int64(len(docs))
	run.batchesRun++
	run.InFlightColl = ""
	run.InFlightIDs = nil
	if err := run.SaveProgress(); err != nil {
		return err
	}
	if run.StopAfter > 0 && run.batchesRun >= run.StopAfter {
		return ErrInterrupted
	}
	return nil
}

func convertTypeDoc(ctx context.Context, db *store.DB, run *Run, field typeField, doc bson.M) error {
	if field.image {
		raw := store.Str(doc, "image_paths")
		arr := imagePathsFromString(raw)
		_, err := db.C(field.coll).UpdateOne(ctx,
			bson.M{"_id": doc["_id"], "image_paths": bson.M{"$type": "string"}},
			bson.M{"$set": bson.M{"image_paths": arr}},
		)
		return err
	}
	cur := nestedValue(doc, field.path)
	n, ok := asInt32(cur)
	if !ok {
		return run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s 不是可转换的 int", field.coll, field.path))
	}
	_, err := db.C(field.coll).UpdateOne(ctx,
		bson.M{"_id": doc["_id"], field.path: bson.M{"$type": "int"}},
		bson.M{"$set": bson.M{field.path: int64(n)}},
	)
	return err
}

func reportDirtyTypes(ctx context.Context, db *store.DB, run *Run, field typeField) error {
	if field.image {
		return nil
	}
	exists, err := collectionExists(ctx, db, field.coll)
	if err != nil || !exists {
		return err
	}
	docs, err := db.FindCtx(ctx, field.coll, bson.M{
		field.path: bson.M{"$exists": true, "$nin": bson.A{nil}, "$not": bson.M{"$type": bson.A{"int", "long"}}},
	}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s 类型无法统一为 long", field.coll, field.path)); err != nil {
			return err
		}
	}
	return nil
}

func nestedValue(doc bson.M, path string) any {
	cur := any(doc)
	for _, p := range strings.Split(path, ".") {
		switch m := cur.(type) {
		case bson.M:
			cur = m[p]
		case map[string]any:
			cur = m[p]
		default:
			return nil
		}
	}
	return cur
}

func asInt32(v any) (int32, bool) {
	switch n := v.(type) {
	case int32:
		return n, true
	case int:
		return int32(n), true
	default:
		return 0, false
	}
}

func imagePathsFromString(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(s), &arr); err == nil {
		if arr == nil {
			return []string{}
		}
		return arr
	}
	return []string{s}
}
