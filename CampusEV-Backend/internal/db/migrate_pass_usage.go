package db

import (
	"context"
	"fmt"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const versionPassUsage = "g_pass_usage"

type usageHit struct {
	passID int64
	userID int64
	usedAt any
}

func passUsageVersion() Version {
	return Version{
		ID:          versionPassUsage,
		Collections: []string{"ev_ride_order", "ev_user_pass"},
		Apply:       applyPassUsageBackfill,
	}
}

func applyPassUsageBackfill(ctx context.Context, db *store.DB, run *Run) error {
	hits, err := loadCurrentUsages(ctx, db)
	if err != nil {
		return err
	}
	if err := reportOrphanUsages(ctx, db, run, hits); err != nil {
		return err
	}
	resetScanProgress(run)
	for {
		docs, err := run.NextBatch(ctx, "ev_ride_order", bson.M{})
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			break
		}
		for _, ride := range docs {
			if err := backfillOneRide(ctx, db, run, ride, hits); err != nil {
				return err
			}
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
	return reconcilePassUsage(ctx, db, run)
}

func loadCurrentUsages(ctx context.Context, db *store.DB) (map[int64][]usageHit, error) {
	out := map[int64][]usageHit{}
	exists, err := collectionExists(ctx, db, "ev_user_pass")
	if err != nil || !exists {
		return out, err
	}
	docs, err := db.FindCtx(ctx, "ev_user_pass", bson.M{}, nil, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, pass := range docs {
		passID := store.Int64(pass, "id")
		uid := store.Int64(pass, "user_id")
		for _, u := range store.SubList(pass, "usages") {
			rid := store.Int64(u, "ride_id")
			if rid == 0 {
				continue
			}
			out[rid] = append(out[rid], usageHit{passID: passID, userID: uid, usedAt: u["used_at"]})
		}
	}
	return out, nil
}

func reportOrphanUsages(ctx context.Context, db *store.DB, run *Run, hits map[int64][]usageHit) error {
	for rid, list := range hits {
		n, err := db.CountCtx(ctx, "ev_ride_order", bson.M{"ride_id": rid})
		if err != nil {
			return err
		}
		if n == 0 {
			if err := run.LogAnomaly(rid, fmt.Sprintf("usage 对不上骑行单 ride_id=%d pass=%d", rid, list[0].passID)); err != nil {
				return err
			}
		}
	}
	return nil
}

func backfillOneRide(ctx context.Context, db *store.DB, run *Run, ride bson.M, hits map[int64][]usageHit) error {
	if store.Has(ride, "pass_usage") {
		return nil
	}
	status := store.Int64(ride, "status")
	if status == 1 {
		return nil
	}
	rid := store.Int64(ride, "ride_id")
	list := hits[rid]
	cardRide := store.Int64(ride, "user_pass_id") > 0 || store.Str(ride, "payment_method") == "CARD" || store.Str(ride, "fee_mode") == "CARD"
	if len(list) == 0 {
		if cardRide && (status == 2 || status == 3) {
			return run.LogAnomaly(ride["_id"], fmt.Sprintf("已结束次卡骑行缺少 pass_usage 且 usages 无匹配 ride_id=%d", rid))
		}
		return nil
	}
	if len(list) > 1 {
		return run.LogAnomaly(ride["_id"], fmt.Sprintf("同一 ride_id=%d 出现在多张卡的 usages 中", rid))
	}
	hit := list[0]
	if hit.userID != store.Int64(ride, "user_id") {
		return run.LogAnomaly(ride["_id"], fmt.Sprintf("usage 归属与骑行用户不符 ride_id=%d", rid))
	}
	if hit.usedAt == nil {
		return run.LogAnomaly(ride["_id"], fmt.Sprintf("usage 缺少 used_at ride_id=%d", rid))
	}
	if _, ok := hit.usedAt.(time.Time); !ok {
		if _, ok := hit.usedAt.(primitive.DateTime); !ok {
			return run.LogAnomaly(ride["_id"], fmt.Sprintf("usage used_at 不是日期 ride_id=%d", rid))
		}
	}
	_, err := db.C("ev_ride_order").UpdateOne(ctx,
		bson.M{"_id": ride["_id"], "pass_usage": bson.M{"$exists": false}, "status": bson.M{"$ne": int64(1)}},
		bson.M{"$set": bson.M{"pass_usage": bson.M{"user_pass_id": hit.passID, "used_at": hit.usedAt}}},
	)
	return err
}

// ReconcilePassUsage 按卡汇总已完成次卡骑行的 pass_usage，应等于 total_count-remaining_count。
func ReconcilePassUsage(ctx context.Context, db *store.DB) error {
	return reconcilePassUsage(ctx, db, nil)
}

func reconcilePassUsage(ctx context.Context, db *store.DB, run *Run) error {
	exists, err := collectionExists(ctx, db, "ev_user_pass")
	if err != nil || !exists {
		return err
	}
	passes, err := db.FindCtx(ctx, "ev_user_pass", bson.M{"kind": bson.M{"$in": bson.A{1, int32(1), int64(1)}}}, nil, 0, 0)
	if err != nil {
		return err
	}
	for _, pass := range passes {
		passID := store.Int64(pass, "id")
		want := store.Int64(pass, "total_count") - store.Int64(pass, "remaining_count")
		n, err := db.CountCtx(ctx, "ev_ride_order", bson.M{
			"status":                  3,
			"pass_usage.user_pass_id": bson.M{"$gt": 0, "$eq": passID},
		})
		if err != nil {
			return err
		}
		if n != want {
			msg := fmt.Sprintf("卡 %d 对账不符: pass_usage=%d total-remaining=%d", passID, n, want)
			if run != nil {
				if err := run.LogAnomaly(passID, msg); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("%s", msg)
		}
	}
	return nil
}
