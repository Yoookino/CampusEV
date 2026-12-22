package db

import (
	"context"
	"fmt"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const RealnameUniqueVersionID = "e_realname_unique"

// RealnameUniqueVersion 查重后建立证件号、学号部分唯一索引。
// 注册进默认迁移列表需要改第①组的 registeredVersions，本组不改那些文件。
func RealnameUniqueVersion() Version {
	return Version{
		ID:          RealnameUniqueVersionID,
		Collections: []string{"sys_user"},
		Apply:       applyRealnameUniqueIndexes,
	}
}

func applyRealnameUniqueIndexes(ctx context.Context, db *store.DB, run *Run) error {
	if run.BatchSize <= 0 {
		run.BatchSize = 100
	}
	if run.Progress == nil {
		run.Progress = map[string]collProgress{}
	}
	if err := scanRealnameUniqueDomain(ctx, db, run); err != nil {
		return err
	}
	if err := rejectRealnameDuplicates(ctx, db, run, "realname.id_number"); err != nil {
		return err
	}
	if err := rejectRealnameDuplicates(ctx, db, run, "realname.student_no"); err != nil {
		return err
	}
	if run.Anomalies > 0 {
		return fmt.Errorf("实名有效域存在重复，停止建索引")
	}
	if err := createRealnamePartialUnique(ctx, db, "realname.id_number", "uk_realname_id_number"); err != nil {
		return err
	}
	if err := hitRealnameIndexFailpoint("after_id_index"); err != nil {
		return err
	}
	if err := createRealnamePartialUnique(ctx, db, "realname.student_no", "uk_realname_student_no"); err != nil {
		return err
	}
	return run.SaveProgress()
}

// scanRealnameUniqueDomain 按 _id 分批重读用户。只处理仍处于待审/通过的文档；
// 本版本不改写用户字段，条件匹配用于确认文档仍符合建索引前的有效域。
func scanRealnameUniqueDomain(ctx context.Context, db *store.DB, run *Run) error {
	for {
		docs, err := run.NextBatch(ctx, "sys_user", bson.M{})
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		for _, snap := range docs {
			if err := confirmRealnameStillActive(ctx, db, snap); err != nil {
				return err
			}
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
}

func confirmRealnameStillActive(ctx context.Context, db *store.DB, snap bson.M) error {
	live, err := db.FindOneCtx(ctx, "sys_user", bson.M{"_id": snap["_id"]})
	if err == store.ErrNoDocuments {
		return nil
	}
	if err != nil {
		return err
	}
	realname := store.Sub(live, "realname")
	if realname == nil {
		return nil
	}
	status := store.Int64(realname, "status")
	if status != 0 && status != 1 {
		return nil
	}
	statusVal, ok := realname["status"]
	if !ok {
		return nil
	}
	// 条件更新：仅当文档仍处于迁移前有效域时才匹配。写回当前状态，不改业务含义。
	_, err = db.C("sys_user").UpdateOne(ctx, bson.M{
		"_id":             live["_id"],
		"realname.status": bson.M{"$in": []int{0, 1}},
	}, bson.M{"$set": bson.M{"realname.status": statusVal}})
	return err
}

func rejectRealnameDuplicates(ctx context.Context, db *store.DB, run *Run, field string) error {
	cur, err := db.C("sys_user").Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{
			"realname.status": bson.M{"$in": []int{0, 1}},
			field:             bson.M{"$gt": ""},
		}}},
		{{Key: "$group", Value: bson.M{"_id": "$" + field, "n": bson.M{"$sum": 1}}}},
		{{Key: "$match", Value: bson.M{"n": bson.M{"$gt": 1}}}},
	})
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		if err := run.LogAnomaly(field, "未驳回实名在有效域存在重复，停止建索引"); err != nil {
			return err
		}
	}
	return cur.Err()
}

func createRealnamePartialUnique(ctx context.Context, db *store.DB, field, name string) error {
	cur, err := db.C("sys_user").Indexes().List(ctx)
	if err != nil {
		return err
	}
	var existing []bson.M
	if err := cur.All(ctx, &existing); err != nil {
		return err
	}
	for _, idx := range existing {
		if store.Str(idx, "name") == name {
			return nil
		}
	}
	_, err = db.C("sys_user").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: field, Value: 1}},
		Options: options.Index().
			SetName(name).
			SetUnique(true).
			SetPartialFilterExpression(bson.M{
				"realname.status": bson.M{"$in": []int{0, 1}},
				field:             bson.M{"$gt": ""},
			}),
	})
	if err != nil {
		return fmt.Errorf("index sys_user.%s: %w", name, err)
	}
	return nil
}

var realnameIndexFailpoint string

// SetRealnameIndexFailpoint 仅供测试在建索引中途注入失败。
func SetRealnameIndexFailpoint(step string) {
	realnameIndexFailpoint = step
}

func hitRealnameIndexFailpoint(step string) error {
	if realnameIndexFailpoint == step {
		return fmt.Errorf("realname-index-fail:%s", step)
	}
	return nil
}
