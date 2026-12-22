package store

import (
	"context"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Sub 读取嵌套子文档。文档模型里订单、用户、站点都把关联数据内嵌为子文档。
func Sub(doc bson.M, key string) bson.M {
	if doc == nil {
		return nil
	}
	switch v := doc[key].(type) {
	case bson.M:
		return v
	case map[string]any:
		return bson.M(v)
	default:
		return nil
	}
}

// SubList 读取嵌入数组（如站点下的充电桩、用户通行证的使用记录）。
func SubList(doc bson.M, key string) []bson.M {
	if doc == nil {
		return nil
	}
	var out []bson.M
	switch v := doc[key].(type) {
	case []bson.M:
		return v
	case []any:
		for _, item := range v {
			if m, ok := item.(bson.M); ok {
				out = append(out, m)
			} else if m, ok := item.(map[string]any); ok {
				out = append(out, bson.M(m))
			}
		}
	case bson.A:
		for _, item := range v {
			if m, ok := item.(bson.M); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

// SubInt / SubStr / SubFloat 读取子文档字段，子文档不存在时返回零值。
func SubInt(doc bson.M, key, field string) int64 {
	return Int64(Sub(doc, key), field)
}

func SubStr(doc bson.M, key, field string) string {
	return Str(Sub(doc, key), field)
}

func SubFloat(doc bson.M, key, field string) float64 {
	return Float(Sub(doc, key), field)
}

// SubTime 读取子文档里的时间字段。
func SubTime(doc bson.M, key, field string) (time.Time, bool) {
	return TimeVal(Sub(doc, key), field)
}

// FindPile 在站点文档的 piles 数组中按 pile_id 查找充电桩，返回所属站点与桩子文档。
func FindPile(d *DB, pileID int64) (bson.M, bson.M, error) {
	return FindPileCtx(d.Ctx(), d, pileID)
}

func FindPileCtx(ctx context.Context, d *DB, pileID int64) (bson.M, bson.M, error) {
	// 读取完整站点文档：调用方还需要 campus_id、station_name、electricity_price 等字段。
	var st bson.M
	if err := d.C("ev_station").FindOne(ctx, bson.M{"piles.pile_id": pileID}).Decode(&st); err != nil {
		return nil, nil, err
	}
	for _, p := range SubList(st, "piles") {
		if Int64(p, "pile_id") == pileID {
			return st, p, nil
		}
	}
	return st, nil, ErrNoDocuments
}

// SetPileState 用 arrayFilters 更新嵌入数组里指定充电桩的状态。
func SetPileState(d *DB, pileID int64, state int) (int64, error) {
	return SetPileStateCtx(d.Ctx(), d, pileID, state)
}

func SetPileStateCtx(ctx context.Context, d *DB, pileID int64, state int) (int64, error) {
	res, err := d.C("ev_station").UpdateOne(ctx,
		bson.M{"piles.pile_id": pileID},
		bson.M{"$set": bson.M{"piles.$[p].pile_state": state}},
		options.Update().SetArrayFilters(options.ArrayFilters{Filters: []any{bson.M{"p.pile_id": pileID}}}),
	)
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

// CompareSetPileState 原子地把桩从 from 状态改成 to 状态，用于抢占空闲桩。
func CompareSetPileState(d *DB, pileID int64, from, to int) (int64, error) {
	return CompareSetPileStateCtx(d.Ctx(), d, pileID, from, to)
}

func CompareSetPileStateCtx(ctx context.Context, d *DB, pileID int64, from, to int) (int64, error) {
	res, err := d.C("ev_station").UpdateOne(ctx,
		bson.M{"piles": bson.M{"$elemMatch": bson.M{"pile_id": pileID, "pile_state": from}}},
		bson.M{"$set": bson.M{"piles.$[p].pile_state": to}},
		options.Update().SetArrayFilters(options.ArrayFilters{Filters: []any{bson.M{"p.pile_id": pileID}}}),
	)
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

// PushArray 向嵌入数组追加元素，slice 为负时只保留最近 |slice| 条（有界数组）。
func (d *DB) PushArray(coll string, filter bson.M, field string, elem any, slice int) error {
	return d.PushArrayCtx(d.Ctx(), coll, filter, field, elem, slice)
}

func (d *DB) PushArrayCtx(ctx context.Context, coll string, filter bson.M, field string, elem any, slice int) error {
	_, err := d.PushArrayCtxN(ctx, coll, filter, field, elem, slice)
	return err
}

func (d *DB) PushArrayCtxN(ctx context.Context, coll string, filter bson.M, field string, elem any, slice int) (int64, error) {
	push := bson.M{"$each": []any{elem}}
	if slice != 0 {
		push["$slice"] = slice
	}
	res, err := d.C(coll).UpdateOne(ctx, filter, bson.M{"$push": bson.M{field: push}})
	if err != nil {
		return 0, err
	}
	return res.MatchedCount, nil
}

// SearchTerms 把中文/英文名称切成检索词数组：按空白分词后，每个词输出全部单字和 2-gram，
// 写入 search_terms 并建多键索引，用数组匹配代替未走索引的正则全表扫描。
func SearchTerms(s string) []string {
	tokens := strings.Fields(strings.ToLower(s))
	if len(tokens) == 0 {
		return []string{}
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(t string) {
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	for _, tok := range tokens {
		runes := []rune(tok)
		if len(runes) == 0 {
			continue
		}
		for _, r := range runes {
			add(string(r))
		}
		for i := 0; i+1 < len(runes); i++ {
			add(string(runes[i : i+2]))
		}
	}
	return out
}

// VehicleSearchTerms 为车辆生成检索词数组。
func VehicleSearchTerms(doc bson.M) []string {
	parts := []string{
		Str(doc, "car_name"), Str(doc, "car_models"), Str(doc, "license_tag"),
		Str(doc, "the_brand_of_the_vehicle"), Str(doc, "frame_number"),
		Str(doc, "unique_identification_of_the_vehicle"),
	}
	var terms []string
	seen := map[string]bool{}
	for _, p := range parts {
		for _, t := range SearchTerms(p) {
			if !seen[t] {
				seen[t] = true
				terms = append(terms, t)
			}
		}
	}
	if terms == nil {
		return []string{}
	}
	return terms
}

// EmbeddedLookup 通过嵌入子文档的字段反查父文档（如按 private_vehicle.id 查通行证）。
func (d *DB) EmbeddedLookup(coll, path string, id int64) (bson.M, error) {
	return d.FindOne(coll, bson.M{path: id})
}

// 保证 mongo 包被引用（FindOneAndUpdate 等直接用 d.C 时调用方需要）。
var _ = mongo.ErrNoDocuments
