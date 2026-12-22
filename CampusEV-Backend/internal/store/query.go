package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var ErrNoDocuments = mongo.ErrNoDocuments

func (d *DB) FindOne(coll string, filter bson.M) (bson.M, error) {
	return d.FindOneCtx(d.Ctx(), coll, filter)
}

func (d *DB) FindOneCtx(ctx context.Context, coll string, filter bson.M) (bson.M, error) {
	var doc bson.M
	err := d.C(coll).FindOne(ctx, filter).Decode(&doc)
	return doc, err
}

func (d *DB) Find(coll string, filter bson.M, sort bson.D, skip, limit int64) ([]bson.M, error) {
	return d.FindCtx(d.Ctx(), coll, filter, sort, skip, limit)
}

func (d *DB) FindCtx(ctx context.Context, coll string, filter bson.M, sort bson.D, skip, limit int64) ([]bson.M, error) {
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
	cur, err := d.C(coll).Find(ctx, filter, opt)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []bson.M
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []bson.M{}
	}
	return out, nil
}

func (d *DB) Count(coll string, filter bson.M) (int64, error) {
	return d.CountCtx(d.Ctx(), coll, filter)
}

func (d *DB) CountCtx(ctx context.Context, coll string, filter bson.M) (int64, error) {
	if filter == nil {
		filter = bson.M{}
	}
	return d.C(coll).CountDocuments(ctx, filter)
}

func (d *DB) Insert(coll string, doc bson.M) error {
	return d.InsertCtx(d.Ctx(), coll, doc)
}

func (d *DB) InsertCtx(ctx context.Context, coll string, doc bson.M) error {
	return d.withUserRefWrite(ctx, coll, doc, func(ctx context.Context) error {
		if err := d.CheckRefs(ctx, coll, doc); err != nil {
			return err
		}
		_, err := d.C(coll).InsertOne(ctx, doc)
		return err
	})
}

func (d *DB) InsertAuto(coll, idKey string, doc bson.M) (int64, error) {
	return d.InsertAutoCtx(d.Ctx(), coll, idKey, doc)
}

// InsertAutoCtx 在事务外取号，再用调用方的 ctx 做引用检查和插入。
// 每次都生成一致的 _id 与业务编号，不把上次失败写进调用方 map 的旧编号带进重试。
func (d *DB) InsertAutoCtx(ctx context.Context, coll, idKey string, doc bson.M) (int64, error) {
	if doc == nil {
		return 0, fmt.Errorf("插入文档不能为空")
	}
	if rawID, ok := doc["_id"]; ok {
		if rawKey, ok := doc[idKey]; ok && Int64(bson.M{"v": rawID}, "v") != Int64(bson.M{"v": rawKey}, "v") {
			return 0, fmt.Errorf("%s 的 _id 与 %s 不一致", coll, idKey)
		}
	}
	id, err := d.NextID(coll)
	if err != nil {
		return 0, err
	}
	write := bson.M{}
	for k, v := range doc {
		write[k] = v
	}
	write[idKey] = id
	write["_id"] = id
	if err := d.InsertCtx(ctx, coll, write); err != nil {
		return 0, err
	}
	return id, nil
}

func (d *DB) Set(coll string, filter, fields bson.M) (int64, error) {
	return d.SetCtx(d.Ctx(), coll, filter, fields)
}

func (d *DB) SetCtx(ctx context.Context, coll string, filter, fields bson.M) (int64, error) {
	var n int64
	err := d.withUserRefWrite(ctx, coll, fields, func(ctx context.Context) error {
		if err := d.checkUpdatedRefs(ctx, coll, filter, fields); err != nil {
			return err
		}
		res, err := d.C(coll).UpdateOne(ctx, filter, bson.M{"$set": fields})
		if err != nil {
			return err
		}
		n = res.MatchedCount
		return nil
	})
	return n, err
}

func (d *DB) SetMany(coll string, filter, fields bson.M) (int64, error) {
	return d.SetManyCtx(d.Ctx(), coll, filter, fields)
}

func (d *DB) SetManyCtx(ctx context.Context, coll string, filter, fields bson.M) (int64, error) {
	var n int64
	err := d.withUserRefWrite(ctx, coll, fields, func(ctx context.Context) error {
		if err := d.checkUpdatedRefs(ctx, coll, filter, fields); err != nil {
			return err
		}
		res, err := d.C(coll).UpdateMany(ctx, filter, bson.M{"$set": fields})
		if err != nil {
			return err
		}
		n = res.ModifiedCount
		return nil
	})
	return n, err
}

func (d *DB) DeleteOne(coll string, filter bson.M) (int64, error) {
	return d.DeleteOneCtx(d.Ctx(), coll, filter)
}

func (d *DB) DeleteOneCtx(ctx context.Context, coll string, filter bson.M) (int64, error) {
	if err := d.checkDeleteRefs(ctx, coll, filter); err != nil {
		return 0, err
	}
	res, err := d.C(coll).DeleteOne(ctx, filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func (d *DB) DeleteMany(coll string, filter bson.M) (int64, error) {
	return d.DeleteManyCtx(d.Ctx(), coll, filter)
}

func (d *DB) DeleteManyCtx(ctx context.Context, coll string, filter bson.M) (int64, error) {
	if err := d.checkDeleteRefs(ctx, coll, filter); err != nil {
		return 0, err
	}
	res, err := d.C(coll).DeleteMany(ctx, filter)
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

func (d *DB) Inc(coll string, filter bson.M, field string, delta float64) error {
	return d.IncCtx(d.Ctx(), coll, filter, field, delta)
}

func (d *DB) IncCtx(ctx context.Context, coll string, filter bson.M, field string, delta float64) error {
	_, err := d.IncCtxN(ctx, coll, filter, field, delta)
	return err
}

func (d *DB) IncCtxN(ctx context.Context, coll string, filter bson.M, field string, delta float64) (int64, error) {
	res, err := d.C(coll).UpdateOne(ctx, filter, bson.M{"$inc": bson.M{field: delta}})
	if err != nil {
		return 0, err
	}
	return res.MatchedCount, nil
}

func (d *DB) SetIf(coll string, filter, fields bson.M) (int64, error) {
	return d.SetIfCtx(d.Ctx(), coll, filter, fields)
}

func (d *DB) SetIfCtx(ctx context.Context, coll string, filter, fields bson.M) (int64, error) {
	if err := d.checkUpdatedRefs(ctx, coll, filter, fields); err != nil {
		return 0, err
	}
	res, err := d.C(coll).UpdateOne(ctx, filter, bson.M{"$set": fields})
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
	return d.ExistsCtx(d.Ctx(), coll, filter)
}

func (d *DB) ExistsCtx(ctx context.Context, coll string, filter bson.M) bool {
	ok, err := d.ExistsCtxErr(ctx, coll, filter)
	return err == nil && ok
}

func (d *DB) ExistsCtxErr(ctx context.Context, coll string, filter bson.M) (bool, error) {
	n, err := d.CountCtx(ctx, coll, filter)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (d *DB) Sum(coll, field string, filter bson.M) float64 {
	return d.SumCtx(d.Ctx(), coll, field, filter)
}

func (d *DB) SumCtx(ctx context.Context, coll, field string, filter bson.M) float64 {
	v, err := d.SumCtxErr(ctx, coll, field, filter)
	if err != nil {
		return 0
	}
	return v
}

func (d *DB) SumCtxErr(ctx context.Context, coll, field string, filter bson.M) (float64, error) {
	if filter == nil {
		filter = bson.M{}
	}
	cur, err := d.C(coll).Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$group", Value: bson.M{"_id": nil, "s": bson.M{"$sum": "$" + field}}}},
	})
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)
	var row bson.M
	if cur.Next(ctx) {
		if err := cur.Decode(&row); err != nil {
			return 0, err
		}
		return Float(row, "s"), nil
	}
	if err := cur.Err(); err != nil {
		return 0, err
	}
	return 0, nil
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
	return d.FindOneProjectedCtx(d.Ctx(), coll, filter, projection)
}

func (d *DB) FindOneProjectedCtx(ctx context.Context, coll string, filter, projection bson.M) (bson.M, error) {
	var doc bson.M
	err := d.C(coll).FindOne(ctx, filter, options.FindOne().SetProjection(projection)).Decode(&doc)
	return doc, err
}

// Aggregate 执行聚合管道（$facet / $group / $lookup 等）。
func (d *DB) Aggregate(coll string, pipeline mongo.Pipeline) ([]bson.M, error) {
	return d.AggregateCtx(d.Ctx(), coll, pipeline)
}

func (d *DB) AggregateCtx(ctx context.Context, coll string, pipeline mongo.Pipeline) ([]bson.M, error) {
	cur, err := d.C(coll).Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []bson.M
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []bson.M{}
	}
	return out, nil
}

// UpdateReturning 执行 findOneAndUpdate 并返回更新后的文档，用于原子读改写。
func (d *DB) UpdateReturning(coll string, filter, update bson.M) (bson.M, error) {
	return d.UpdateReturningCtx(d.Ctx(), coll, filter, update)
}

func (d *DB) UpdateReturningCtx(ctx context.Context, coll string, filter, update bson.M) (bson.M, error) {
	opt := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var doc bson.M
	err := d.C(coll).FindOneAndUpdate(ctx, filter, update, opt).Decode(&doc)
	return doc, err
}

// UpdateReturningOpts 可传入 pipeline 更新或自定义选项的 findOneAndUpdate。
func (d *DB) UpdateReturningOpts(coll string, filter any, update any, opt *options.FindOneAndUpdateOptions) (bson.M, error) {
	return d.UpdateReturningOptsCtx(d.Ctx(), coll, filter, update, opt)
}

func (d *DB) UpdateReturningOptsCtx(ctx context.Context, coll string, filter any, update any, opt *options.FindOneAndUpdateOptions) (bson.M, error) {
	if opt == nil {
		opt = options.FindOneAndUpdate()
	}
	opt.SetReturnDocument(options.After)
	var doc bson.M
	err := d.C(coll).FindOneAndUpdate(ctx, filter, update, opt).Decode(&doc)
	return doc, err
}

// SetIfMissing 仅当字段不存在时写入默认子文档，避免覆盖已有数据。
func (d *DB) SetIfMissing(coll string, filter bson.M, field string, value any) (int64, error) {
	return d.SetIfMissingCtx(d.Ctx(), coll, filter, field, value)
}

func (d *DB) SetIfMissingCtx(ctx context.Context, coll string, filter bson.M, field string, value any) (int64, error) {
	f := bson.M{}
	for k, v := range filter {
		f[k] = v
	}
	f[field] = bson.M{"$exists": false}
	res, err := d.C(coll).UpdateOne(ctx, f, bson.M{"$set": bson.M{field: value}})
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
