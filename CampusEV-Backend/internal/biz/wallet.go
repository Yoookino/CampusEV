package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var walletFailpoint string

// SetWalletFailpoint 仅供测试在指定写点注入失败。空字符串表示关闭。
func SetWalletFailpoint(step string) {
	walletFailpoint = step
}

func hitWalletFailpoint(step string) error {
	if walletFailpoint == step {
		return fmt.Errorf("wallet-fail:%s", step)
	}
	return nil
}

func WalletBalance(db *store.DB, uid int64) (float64, error) {
	doc, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err == store.ErrNoDocuments {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return store.SubFloat(doc, "wallet", "balance"), nil
}

func EnsureWallet(db *store.DB, uid int64) error {
	return EnsureWalletCtx(db.Ctx(), db, uid)
}

func EnsureWalletCtx(ctx context.Context, db *store.DB, uid int64) error {
	user, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
	if err == store.ErrNoDocuments {
		return fmt.Errorf("用户不存在")
	}
	if err != nil {
		return err
	}
	if store.Sub(user, "wallet") != nil {
		return nil
	}
	_, err = db.SetIfMissingCtx(ctx, "sys_user", bson.M{"user_id": uid}, "wallet", bson.M{"balance": 0.0, "updated_at": timefmt.Now()})
	return err
}

func WalletRecharge(db *store.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	amount = Round2(amount)
	if err = EnsureWallet(db, uid); err != nil {
		return
	}
	unlock, ok := db.PayLock(fmt.Sprintf("pay:wallet:%d", uid), 15*time.Second)
	if !ok {
		return 0, "", fmt.Errorf("支付处理中，请勿重复提交")
	}
	defer unlock()
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		var e error
		balance, txnNo, e = WalletRechargeTx(ctx, db, uid, amount, channel)
		return e
	})
	return
}

// WalletRechargeTx 在调用方事务内增加余额并插入流水。不开启事务，也不获取 Redis 支付锁。
func WalletRechargeTx(ctx context.Context, db *store.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	amount = Round2(amount)
	now := time.Now().In(time.Local)
	var updated bson.M
	err = db.C("sys_user").FindOneAndUpdate(ctx, bson.M{"user_id": uid},
		bson.M{
			"$inc": bson.M{"wallet.balance": amount},
			"$set": bson.M{"wallet.updated_at": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return 0, "", err
	}
	if err = hitWalletFailpoint("after_balance"); err != nil {
		return 0, "", err
	}
	rawAfter := store.SubFloat(updated, "wallet", "balance")
	after := Round2(rawAfter)
	before := Round2(after - amount)
	if rawAfter != after {
		if _, err = db.C("sys_user").UpdateOne(ctx, bson.M{"user_id": uid},
			bson.M{"$set": bson.M{"wallet.balance": after}}); err != nil {
			return 0, "", err
		}
	}
	if err = hitWalletFailpoint("after_round"); err != nil {
		return 0, "", err
	}
	txnNo = fmt.Sprintf("WR%d%d", uid, now.UnixNano())
	id, err := db.NextID("ev_wallet_txn")
	if err != nil {
		return 0, "", err
	}
	txn := bson.M{
		"_id": id, "id": id, "txn_no": txnNo, "user_id": uid, "txn_type": 1,
		"amount": amount, "balance_before": before, "balance_after": after,
		"channel": channel, "ref_type": "", "remark": "余额充值", "create_time": now,
	}
	if err = db.InsertForUserCtx(ctx, "ev_wallet_txn", uid, txn); err != nil {
		return 0, "", err
	}
	if err = hitWalletFailpoint("after_txn"); err != nil {
		return 0, "", err
	}
	return after, txnNo, nil
}

func WalletDeduct(db *store.DB, uid int64, amount float64, refType string, refID int64, remark string) error {
	amount = Round2(amount)
	if err := EnsureWallet(db, uid); err != nil {
		return err
	}
	unlock, ok := db.PayLock(fmt.Sprintf("pay:wallet:%d", uid), 15*time.Second)
	if !ok {
		return fmt.Errorf("支付处理中，请勿重复提交")
	}
	defer unlock()
	return db.WithTxn(func(ctx mongo.SessionContext) error {
		return WalletDeductTx(ctx, db, uid, amount, refType, refID, remark)
	})
}

// WalletDeductTx 在调用方事务内条件扣减余额并插入流水。不开启事务，也不获取 Redis 支付锁。
func WalletDeductTx(ctx context.Context, db *store.DB, uid int64, amount float64, refType string, refID int64, remark string) error {
	amount = Round2(amount)
	now := time.Now().In(time.Local)
	var updated bson.M
	err := db.C("sys_user").FindOneAndUpdate(ctx,
		bson.M{"user_id": uid, "wallet.balance": bson.M{"$gte": amount}},
		bson.M{
			"$inc": bson.M{"wallet.balance": -amount},
			"$set": bson.M{"wallet.updated_at": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err == mongo.ErrNoDocuments {
		return fmt.Errorf("余额不足")
	}
	if err != nil {
		return err
	}
	if err = hitWalletFailpoint("after_balance"); err != nil {
		return err
	}
	rawAfter := store.SubFloat(updated, "wallet", "balance")
	after := Round2(rawAfter)
	before := Round2(after + amount)
	if rawAfter != after {
		if _, err = db.C("sys_user").UpdateOne(ctx, bson.M{"user_id": uid},
			bson.M{"$set": bson.M{"wallet.balance": after}}); err != nil {
			return err
		}
	}
	if err = hitWalletFailpoint("after_round"); err != nil {
		return err
	}
	txnNo := fmt.Sprintf("WD%d%d", uid, now.UnixNano())
	id, err := db.NextID("ev_wallet_txn")
	if err != nil {
		return err
	}
	txn := bson.M{
		"_id": id, "id": id, "txn_no": txnNo, "user_id": uid, "txn_type": 2,
		"amount": -amount, "balance_before": before, "balance_after": after,
		"channel": "SYSTEM", "ref_type": refType, "ref_id": refID, "remark": remark, "create_time": now,
	}
	if err = db.InsertForUserCtx(ctx, "ev_wallet_txn", uid, txn); err != nil {
		return err
	}
	return hitWalletFailpoint("after_txn")
}

func WalletTotals(db *store.DB, uid int64) (totalRecharge, totalSpend float64, err error) {
	docs, err := db.Find("ev_wallet_txn", bson.M{"user_id": uid}, nil, 0, 0)
	if err != nil {
		return 0, 0, err
	}
	for _, doc := range docs {
		amt := store.Float(doc, "amount")
		switch store.Int64(doc, "txn_type") {
		case 1:
			totalRecharge += amt
		case 2:
			if amt < 0 {
				totalSpend += -amt
			} else {
				totalSpend += amt
			}
		}
	}
	return Round2(totalRecharge), Round2(totalSpend), nil
}
