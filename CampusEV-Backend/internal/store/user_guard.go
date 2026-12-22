package store

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// GuardUserRef 确认用户仍在，并写一次用户文档，使引用写入与删除事务冲突。
func (d *DB) GuardUserRef(ctx context.Context, uid int64) error {
	if d == nil || uid <= 0 {
		return fmt.Errorf("用户不存在")
	}
	res, err := d.C("sys_user").UpdateOne(ctx, bson.M{"user_id": uid}, bson.M{"$inc": bson.M{"_ref_guard": 1}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return fmt.Errorf("用户不存在")
	}
	return nil
}

func userRefIDs(coll string, doc bson.M) []int64 {
	seen := map[int64]struct{}{}
	var out []int64
	for _, rule := range RefRules {
		if rule.Coll != coll || rule.Parent != "sys_user" {
			continue
		}
		if refMissing(doc, rule.Field) {
			continue
		}
		id := Int64(doc, rule.Field)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func (d *DB) guardDocUsers(ctx context.Context, coll string, doc bson.M) error {
	for _, uid := range userRefIDs(coll, doc) {
		if err := d.GuardUserRef(ctx, uid); err != nil {
			return err
		}
	}
	return nil
}

func inSession(ctx context.Context) bool {
	_, ok := ctx.(mongo.SessionContext)
	return ok
}

// withUserRefWrite 在同一事务里锁住文档将引用的用户，再执行写入。
func (d *DB) withUserRefWrite(ctx context.Context, coll string, doc bson.M, fn func(context.Context) error) error {
	uids := userRefIDs(coll, doc)
	run := func(ctx context.Context) error {
		for _, uid := range uids {
			if err := d.GuardUserRef(ctx, uid); err != nil {
				return err
			}
		}
		return fn(ctx)
	}
	if len(uids) == 0 || inSession(ctx) {
		return run(ctx)
	}
	return d.WithTxnCtx(ctx, func(ctx mongo.SessionContext) error {
		return run(ctx)
	})
}

// InsertForUser 在同一事务里确认用户仍在、写入用户文档，再插入引用文档。
func (d *DB) InsertForUser(coll string, uid int64, doc bson.M) error {
	return d.InsertForUserCtx(d.Ctx(), coll, uid, doc)
}

func (d *DB) InsertForUserCtx(ctx context.Context, coll string, uid int64, doc bson.M) error {
	run := func(ctx context.Context) error {
		if err := d.GuardUserRef(ctx, uid); err != nil {
			return err
		}
		return d.InsertCtx(ctx, coll, doc)
	}
	if inSession(ctx) {
		return run(ctx)
	}
	return d.WithTxnCtx(ctx, func(ctx mongo.SessionContext) error {
		return run(ctx)
	})
}

// InsertAutoForUser 与 InsertAuto 相同，但先在同一事务里锁住被引用用户。
func (d *DB) InsertAutoForUser(coll, idKey string, uid int64, doc bson.M) (int64, error) {
	return d.InsertAutoForUserCtx(d.Ctx(), coll, idKey, uid, doc)
}

func (d *DB) InsertAutoForUserCtx(ctx context.Context, coll, idKey string, uid int64, doc bson.M) (int64, error) {
	var id int64
	run := func(ctx context.Context) error {
		if err := d.guardDocUsers(ctx, coll, doc); err != nil {
			return err
		}
		if uid > 0 {
			if err := d.GuardUserRef(ctx, uid); err != nil {
				return err
			}
		}
		var err error
		id, err = d.InsertAutoCtx(ctx, coll, idKey, doc)
		return err
	}
	if inSession(ctx) {
		err := run(ctx)
		return id, err
	}
	err := d.WithTxnCtx(ctx, func(ctx mongo.SessionContext) error {
		return run(ctx)
	})
	return id, err
}
