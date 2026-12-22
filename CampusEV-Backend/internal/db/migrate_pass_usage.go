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

func passUsagePendingFilter() bson.M {
	return bson.M{
		"pass_usage": bson.M{"$exists": false},
		"status":     bson.M{"$nin": bson.A{1, int32(1), int64(1)}},
		"$or": bson.A{
			bson.M{"user_pass_id": bson.M{"$gt": 0}},
			bson.M{"payment_method": "CARD"},
			bson.M{"fee_mode": "CARD"},
		},
	}
}

func passUsageVersion() Version {
	return Version{
		ID:          versionPassUsage,
		Collections: []string{"ev_ride_order", "ev_user_pass"},
		Apply:       applyPassUsageBackfill,
		Pending:     map[string]bson.M{"ev_ride_order": passUsagePendingFilter()},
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
	filter := passUsageScanFilter(hits)
	blocked := run.Anomalies > 0
	for {
		docs, err := run.NextBatch(ctx, "ev_ride_order", filter)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			break
		}
		batchBlocked := false
		for _, ride := range docs {
			stop, err := backfillOneRide(ctx, db, run, ride, hits)
			if err != nil {
				return err
			}
			if stop {
				batchBlocked = true
			}
		}
		if batchBlocked {
			blocked = true
			return fmt.Errorf("次卡用量回填仍有未决异常")
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
	if err := reconcilePassUsage(ctx, db, run); err != nil {
		return err
	}
	if err := requireUsageRidesBackfilled(ctx, db, run, hits); err != nil {
		return err
	}
	if blocked || run.Anomalies > 0 {
		return fmt.Errorf("次卡用量回填仍有未决异常")
	}
	return nil
}

func passUsageScanFilter(hits map[int64][]usageHit) bson.M {
	filter := passUsagePendingFilter()
	ids := make([]int64, 0, len(hits))
	for rid := range hits {
		ids = append(ids, rid)
	}
	if len(ids) == 0 {
		return filter
	}
	or := append(bson.A{}, filter["$or"].(bson.A)...)
	or = append(or, bson.M{"ride_id": bson.M{"$in": ids}})
	filter["$or"] = or
	return filter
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

func backfillOneRide(ctx context.Context, db *store.DB, run *Run, ride bson.M, hits map[int64][]usageHit) (bool, error) {
	if store.Has(ride, "pass_usage") {
		return false, nil
	}
	status := store.Int64(ride, "status")
	if status == 1 {
		return false, nil
	}
	rid := store.Int64(ride, "ride_id")
	list := hits[rid]
	cardRide := store.Int64(ride, "user_pass_id") > 0 || store.Str(ride, "payment_method") == "CARD" || store.Str(ride, "fee_mode") == "CARD"
	if len(list) == 0 {
		if cardRide && (status == 2 || status == 3) {
			if err := run.LogAnomaly(ride["_id"], fmt.Sprintf("已结束次卡骑行缺少 pass_usage 且 usages 无匹配 ride_id=%d", rid)); err != nil {
				return true, err
			}
			return true, nil
		}
		return false, nil
	}
	if len(list) > 1 {
		if err := run.LogAnomaly(ride["_id"], fmt.Sprintf("同一 ride_id=%d 出现在多张卡的 usages 中", rid)); err != nil {
			return true, err
		}
		return true, nil
	}
	hit := list[0]
	if hit.userID != store.Int64(ride, "user_id") {
		if err := run.LogAnomaly(ride["_id"], fmt.Sprintf("usage 归属与骑行用户不符 ride_id=%d", rid)); err != nil {
			return true, err
		}
		return true, nil
	}
	if hit.usedAt == nil {
		if err := run.LogAnomaly(ride["_id"], fmt.Sprintf("usage 缺少 used_at ride_id=%d", rid)); err != nil {
			return true, err
		}
		return true, nil
	}
	if _, ok := hit.usedAt.(time.Time); !ok {
		if _, ok := hit.usedAt.(primitive.DateTime); !ok {
			if err := run.LogAnomaly(ride["_id"], fmt.Sprintf("usage used_at 不是日期 ride_id=%d", rid)); err != nil {
				return true, err
			}
			return true, nil
		}
	}
	err := conditionalUpdate(ctx, db, "ev_ride_order",
		bson.M{"_id": ride["_id"], "pass_usage": bson.M{"$exists": false}, "status": bson.M{"$nin": bson.A{1, int32(1), int64(1)}}},
		bson.M{"$set": bson.M{"pass_usage": bson.M{"user_pass_id": hit.passID, "used_at": hit.usedAt}}},
	)
	return false, err
}

func requireUsageRidesBackfilled(ctx context.Context, db *store.DB, run *Run, hits map[int64][]usageHit) error {
	for rid := range hits {
		n, err := db.CountCtx(ctx, "ev_ride_order", bson.M{
			"ride_id":    rid,
			"status":     bson.M{"$nin": bson.A{1, int32(1), int64(1)}},
			"pass_usage": bson.M{"$exists": false},
		})
		if err != nil {
			return err
		}
		if n > 0 {
			if err := run.LogAnomaly(rid, fmt.Sprintf("usages 指向的骑行单仍缺少 pass_usage ride_id=%d", rid)); err != nil {
				return err
			}
		}
	}
	return nil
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
