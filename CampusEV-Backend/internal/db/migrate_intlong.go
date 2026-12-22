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

func bsonFieldTypeIs(path, typ string) bson.M {
	return bson.M{"$expr": bson.M{"$eq": bson.A{bson.M{"$type": "$" + path}, typ}}}
}

func intLongPending() map[string]bson.M {
	return map[string]bson.M{
		"sys_user": {"$or": bson.A{
			bsonFieldTypeIs("campus_id", "int"),
			bsonFieldTypeIs("school_id", "int"),
		}},
		"ev_vehicle": {"$or": bson.A{
			bsonFieldTypeIs("campus_id", "int"),
			bsonFieldTypeIs("plate_nature", "int"),
			bsonFieldTypeIs("image_paths", "string"),
		}},
		"ev_ride_order":     bsonFieldTypeIs("car.plate_nature", "int"),
		"ev_charging_order": bsonFieldTypeIs("car.plate_nature", "int"),
	}
}

func intLongVersion() Version {
	return Version{
		ID:          versionIntLong,
		Collections: []string{"sys_user", "ev_vehicle", "ev_ride_order", "ev_charging_order"},
		Apply:       applyIntLongCleanup,
		Pending:     intLongPending(),
	}
}

func applyIntLongCleanup(ctx context.Context, db *store.DB, run *Run) error {
	if err := countIntLongTypes(ctx, db); err != nil {
		return err
	}
	pending := intLongPending()
	for _, coll := range []string{"sys_user", "ev_vehicle", "ev_ride_order", "ev_charging_order"} {
		exists, err := collectionExists(ctx, db, coll)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		for {
			docs, err := run.NextBatch(ctx, coll, pending[coll])
			if err != nil {
				return err
			}
			if len(docs) == 0 {
				break
			}
			blocked := false
			for _, doc := range docs {
				stop, err := convertPendingDoc(ctx, db, run, coll, doc)
				if err != nil {
					return err
				}
				if stop {
					blocked = true
				}
			}
			if blocked {
				return fmt.Errorf("类型清洗仍有无法转换的文档")
			}
			if err := run.MarkBatch(docs); err != nil {
				return err
			}
		}
	}
	for _, field := range intLongFields() {
		if err := reportDirtyTypes(ctx, db, run, field); err != nil {
			return err
		}
	}
	if run.Anomalies > 0 {
		return fmt.Errorf("类型清洗仍有未决异常")
	}
	return nil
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
			if _, err := db.CountCtx(ctx, field.coll, bsonFieldTypeIs(field.path, typ)); err != nil {
				return err
			}
		}
	}
	return nil
}

func convertPendingDoc(ctx context.Context, db *store.DB, run *Run, coll string, doc bson.M) (bool, error) {
	blocked := false
	for _, field := range intLongFields() {
		if field.coll != coll {
			continue
		}
		stop, err := convertTypeDoc(ctx, db, run, field, doc)
		if err != nil {
			return true, err
		}
		if stop {
			blocked = true
		}
	}
	return blocked, nil
}

func convertTypeDoc(ctx context.Context, db *store.DB, run *Run, field typeField, doc bson.M) (bool, error) {
	if field.image {
		if _, ok := doc["image_paths"].(string); !ok {
			return false, nil
		}
		raw := store.Str(doc, "image_paths")
		arr := imagePathsFromString(raw)
		err := conditionalUpdate(ctx, db, field.coll,
			bson.M{"$and": bson.A{bson.M{"_id": doc["_id"]}, bsonFieldTypeIs("image_paths", "string")}},
			bson.M{"$set": bson.M{"image_paths": arr}},
		)
		return false, err
	}
	cur := nestedValue(doc, field.path)
	if cur == nil {
		return false, nil
	}
	if _, already := cur.(int64); already {
		return false, nil
	}
	n, ok := asInt32(cur)
	if !ok {
		if err := run.LogAnomaly(doc["_id"], fmt.Sprintf("%s.%s 不是可转换的 int", field.coll, field.path)); err != nil {
			return true, err
		}
		return true, nil
	}
	err := conditionalUpdate(ctx, db, field.coll,
		bson.M{"$and": bson.A{bson.M{"_id": doc["_id"]}, bsonFieldTypeIs(field.path, "int")}},
		bson.M{"$set": bson.M{field.path: int64(n)}},
	)
	return false, err
}

func reportDirtyTypes(ctx context.Context, db *store.DB, run *Run, field typeField) error {
	if field.image {
		return nil
	}
	exists, err := collectionExists(ctx, db, field.coll)
	if err != nil || !exists {
		return err
	}
	docs, err := db.FindCtx(ctx, field.coll, bson.M{"$and": bson.A{
		bson.M{field.path: bson.M{"$exists": true, "$nin": bson.A{nil}}},
		bson.M{"$nor": bson.A{bsonFieldTypeIs(field.path, "int"), bsonFieldTypeIs(field.path, "long")}},
	}}, bson.D{{Key: "_id", Value: 1}}, 0, 0)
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
