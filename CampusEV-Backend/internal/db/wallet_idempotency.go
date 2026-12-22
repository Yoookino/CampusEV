package db

import (
	"context"
	"fmt"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const walletIdempotencyVersionID = "v8_wallet_idempotency"

func walletIdempotencyVersion() Version {
	return Version{
		ID:          walletIdempotencyVersionID,
		Collections: []string{"ev_wallet_txn"},
		Apply:       applyWalletIdempotency,
		Pending:     map[string]bson.M{"ev_wallet_txn": deductKeyPendingFilter()},
	}
}

func deductKeyPendingFilter() bson.M {
	return bson.M{
		"txn_type": 2,
		"$or": bson.A{
			bson.M{"idempotency_key": bson.M{"$exists": false}},
			bson.M{"idempotency_key": ""},
		},
	}
}

func applyWalletIdempotency(ctx context.Context, db *store.DB, run *Run) error {
	if walletIdempotencyVersion().Pending == nil {
		return fmt.Errorf("幂等补键迁移未填写 Pending")
	}
	if err := backfillDeductKeys(ctx, db, run); err != nil {
		return err
	}
	if run.Anomalies > 0 {
		return fmt.Errorf("扣款流水补键存在异常")
	}
	if err := ensureRechargeIdempotencyIndex(ctx, db); err != nil {
		return err
	}
	return nil
}

func backfillDeductKeys(ctx context.Context, db *store.DB, run *Run) error {
	filter := deductKeyPendingFilter()
	for {
		docs, err := run.NextBatch(ctx, "ev_wallet_txn", filter)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		for _, doc := range docs {
			key, reason := deductIdempotencyKey(ctx, db, doc)
			if reason != "" {
				if err := run.LogAnomaly(doc["_id"], reason); err != nil {
					return err
				}
				continue
			}
			res, err := db.C("ev_wallet_txn").UpdateOne(ctx,
				bson.M{"_id": doc["_id"], "txn_type": 2, "$or": bson.A{
					bson.M{"idempotency_key": bson.M{"$exists": false}},
					bson.M{"idempotency_key": ""},
				}},
				bson.M{"$set": bson.M{"idempotency_key": key}},
			)
			if err != nil {
				return err
			}
			if res.MatchedCount == 0 {
				continue
			}
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
}

func deductIdempotencyKey(ctx context.Context, db *store.DB, doc bson.M) (string, string) {
	refType := store.Str(doc, "ref_type")
	refID := store.Int64(doc, "ref_id")
	switch refType {
	case "CHARGING", "RIDE", "SWAP", "PASS", "RENT", "MAINT":
	default:
		return "", fmt.Sprintf("扣款流水 %v 无法唯一对应业务键", doc["_id"])
	}
	if refID <= 0 {
		return "", fmt.Sprintf("扣款流水 %v 缺少业务编号", doc["_id"])
	}
	n, err := db.CountCtx(ctx, "ev_wallet_txn", bson.M{"txn_type": 2, "ref_type": refType, "ref_id": refID})
	if err != nil {
		return "", err.Error()
	}
	if n != 1 {
		return "", fmt.Sprintf("扣款流水 %s:%d 对应 %d 条，不能补键", refType, refID, n)
	}
	return fmt.Sprintf("%s:%d", refType, refID), ""
}

func ensureRechargeIdempotencyIndex(ctx context.Context, db *store.DB) error {
	_, err := db.C("ev_wallet_txn").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "idempotency_key", Value: 1}},
		Options: options.Index().
			SetName("uk_wallet_idempotency_key").
			SetUnique(true).
			SetPartialFilterExpression(bson.M{"idempotency_key": bson.M{"$gt": ""}}),
	})
	return err
}
