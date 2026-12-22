package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrNoDocuments = mongo.ErrNoDocuments

func (d *DB) FindOne(coll string, filter bson.M) (bson.M, error) {
	var doc bson.M
	err := d.C(coll).FindOne(d.Ctx(), filter).Decode(&doc)
	return doc, err
}

func (d *DB) Find(coll string, filter bson.M, sort bson.D, skip, limit int64) ([]bson.M, error) {
	opt := options.Find()
	if len(sort) > 0 {
		opt.SetSort(sort)
	}
	if skip > 0 {
		opt.SetSkip(skip)
	}
	if limit > 0 {
		opt.SetLimit(limit)
	}
	cur, err := d.C(coll).Find(d.Ctx(), filter, opt)
	if err != nil {
		return nil, err
	}
	defer cur.Close(d.Ctx())
	var out []bson.M
	if err := cur.All(d.Ctx(), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []bson.M{}
	}
	return out, nil
}

func (d *DB) Count(coll string, filter bson.M) (int64, error) {
	if filter == nil {
		filter = bson.M{}
	}
	return d.C(coll).CountDocuments(d.Ctx(), filter)
}

func (d *DB) Insert(coll string, doc bson.M) error {
	return d.InsertCtx(d.Ctx(), coll, doc)
}

func (d *DB) InsertCtx(ctx context.Context, coll string, doc bson.M) error {
	if err := d.CheckRefs(ctx, coll, doc); err != nil {
		return err
	}
	_, err := d.C(coll).InsertOne(ctx, doc)
	return err
}

func (d *DB) InsertAuto(coll, idKey string, doc bson.M) (int64, error) {
	id, err := d.NextID(coll)
	if err != nil {
		return 0, err
	}
	doc[idKey] = id
	if _, ok := doc["_id"]; !ok {
		doc["_id"] = id
	}
	if err := d.Insert(coll, doc); err != nil {
		return 0, err
	}
	return id, nil
}

func (d *DB) Set(coll string, filter, fields bson.M) (int64, error) {
	if err := d.checkUpdatedRefs(d.Ctx(), coll, filter, fields); err != nil {
		return 0, err
	}
	res, err := d.C(coll).UpdateOne(d.Ctx(), filter, bson.M{"$set": fields})
	if err != nil {
		return 0, err
	}
	return res.MatchedCount, nil
}

func (d *DB) SetMany(coll string, filter, fields bson.M) (int64, error) {
	if err := d.checkUpdatedRefs(d.Ctx(), coll, filter, fields); err != nil {
		return 0, err
	}
	res, err := d.C(coll).UpdateMany(d.Ctx(), filter, bson.M{"$set": fields})
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

func (d *DB) DeleteOne(coll string, filter bson.M) (int64, error) {
	if err := d.checkDeleteRefs(d.Ctx(), coll, filter); err != nil {
		return 0, err
	}
	res, err := d.C(coll).DeleteOne(d.Ctx(), filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func (d *DB) DeleteMany(coll string, filter bson.M) (int64, error) {
	if err := d.checkDeleteRefs(d.Ctx(), coll, filter); err != nil {
		return 0, err
	}
	res, err := d.C(coll).DeleteMany(d.Ctx(), filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func (d *DB) Inc(coll string, filter bson.M, field string, delta float64) error {
	_, err := d.C(coll).UpdateOne(d.Ctx(), filter, bson.M{"$inc": bson.M{field: delta}})
	return err
}

func (d *DB) SetIf(coll string, filter, fields bson.M) (int64, error) {
	if err := d.checkUpdatedRefs(d.Ctx(), coll, filter, fields); err != nil {
		return 0, err
	}
	res, err := d.C(coll).UpdateOne(d.Ctx(), filter, bson.M{"$set": fields})
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

func NameOf(d *DB, coll string, key string, id int64, nameKey string) string {
	if id == 0 {
		return ""
	}
	doc, err := d.FindOne(coll, bson.M{key: id})
	if err != nil {
		return ""
	}
	return Str(doc, nameKey)
}

func Regex(s string) bson.M {
	return bson.M{"$regex": s, "$options": "i"}
}

func (d *DB) Exists(coll string, filter bson.M) bool {
	n, err := d.Count(coll, filter)
	return err == nil && n > 0
}

func (d *DB) Sum(coll, field string, filter bson.M) float64 {
	if filter == nil {
		filter = bson.M{}
	}
	cur, err := d.C(coll).Aggregate(d.Ctx(), mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$group", Value: bson.M{"_id": nil, "s": bson.M{"$sum": "$" + field}}}},
	})
	if err != nil {
		return 0
	}
	defer cur.Close(d.Ctx())
	var row bson.M
	if cur.Next(d.Ctx()) {
		_ = cur.Decode(&row)
		return Float(row, "s")
	}
	return 0
}

func Int64(doc bson.M, key string) int64 {
	if doc == nil {
		return 0
	}
	return toInt64(doc[key])
}

func Float(doc bson.M, key string) float64 {
	if doc == nil {
		return 0
	}
	return toFloat(doc[key])
}

func Str(doc bson.M, key string) string {
	if doc == nil || doc[key] == nil {
		return ""
	}
	switch v := doc[key].(type) {
	case string:
		return v
	default:
		return ""
	}
}

func TimeVal(doc bson.M, key string) (time.Time, bool) {
	if doc == nil || doc[key] == nil {
		return time.Time{}, false
	}
	switch v := doc[key].(type) {
	case time.Time:
		return v, true
	case primitive.DateTime:
		return v.Time(), true
	case string:
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", v, time.Local); err == nil {
			return t, true
		}
		if t, err := time.Parse("15:04:05", v); err == nil {
			return t, true
		}
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func Has(doc bson.M, key string) bool {
	return doc != nil && doc[key] != nil
}

func Strings(doc bson.M, key string) []string {
	if doc == nil || doc[key] == nil {
		return nil
	}
	switch v := doc[key].(type) {
	case []string:
		return v
	case primitive.A:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		return []string{v}
	default:
		return nil
	}
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	case primitive.Decimal128:
		f, _ := strconv.ParseFloat(n.String(), 64)
		return int64(f)
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	default:
		return 0
	}
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case primitive.Decimal128:
		f, _ := strconv.ParseFloat(n.String(), 64)
		return f
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	default:
		return 0
	}
}

func IsDup(err error) bool {
	var we mongo.WriteException
	if errors.As(err, &we) {
		for _, e := range we.WriteErrors {
			if e.Code == 11000 {
				return true
			}
		}
	}
	return mongo.IsDuplicateKeyError(err)
}

// FindOneProjected 只取需要的字段，适合读取大文档里的子文档。
func (d *DB) FindOneProjected(coll string, filter, projection bson.M) (bson.M, error) {
	var doc bson.M
	err := d.C(coll).FindOne(d.Ctx(), filter, options.FindOne().SetProjection(projection)).Decode(&doc)
	return doc, err
}

// Aggregate 执行聚合管道（$facet / $group / $lookup 等）。
func (d *DB) Aggregate(coll string, pipeline mongo.Pipeline) ([]bson.M, error) {
	cur, err := d.C(coll).Aggregate(d.Ctx(), pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(d.Ctx())
	var out []bson.M
	if err := cur.All(d.Ctx(), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []bson.M{}
	}
	return out, nil
}

// UpdateReturning 执行 findOneAndUpdate 并返回更新后的文档，用于原子读改写。
func (d *DB) UpdateReturning(coll string, filter, update bson.M) (bson.M, error) {
	opt := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var doc bson.M
	err := d.C(coll).FindOneAndUpdate(d.Ctx(), filter, update, opt).Decode(&doc)
	return doc, err
}

// UpdateReturningOpts 可传入 pipeline 更新或自定义选项的 findOneAndUpdate。
func (d *DB) UpdateReturningOpts(coll string, filter any, update any, opt *options.FindOneAndUpdateOptions) (bson.M, error) {
	if opt == nil {
		opt = options.FindOneAndUpdate()
	}
	opt.SetReturnDocument(options.After)
	var doc bson.M
	err := d.C(coll).FindOneAndUpdate(d.Ctx(), filter, update, opt).Decode(&doc)
	return doc, err
}

// SetIfMissing 仅当字段不存在时写入默认子文档，避免覆盖已有数据。
func (d *DB) SetIfMissing(coll string, filter bson.M, field string, value any) (int64, error) {
	f := bson.M{}
	for k, v := range filter {
		f[k] = v
	}
	f[field] = bson.M{"$exists": false}
	res, err := d.C(coll).UpdateOne(d.Ctx(), f, bson.M{"$set": bson.M{field: value}})
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

func IsValidation(err error) bool {
	var we mongo.WriteException
	if errors.As(err, &we) {
		for _, e := range we.WriteErrors {
			if e.Code == 121 {
				return true
			}
		}
	}
	return false
}
