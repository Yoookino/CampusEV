package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func WalletBalance(db *store.DB, uid int64) (float64, error) {
	doc, err := db.FindOne("ev_wallet", bson.M{"user_id": uid})
	if err == store.ErrNoDocuments {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return store.Float(doc, "balance"), nil
}

func EnsureWallet(db *store.DB, uid int64) error {
	if db.Exists("ev_wallet", bson.M{"user_id": uid}) {
		return nil
	}
	err := db.Insert("ev_wallet", bson.M{"_id": uid, "user_id": uid, "balance": 0.0, "updated_at": timefmt.Now()})
	if store.IsDup(err) {
		return nil
	}
	return err
}

func WalletRecharge(db *store.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	if err = EnsureWallet(db, uid); err != nil {
		return
	}
	unlock, ok := db.PayLock(fmt.Sprintf("pay:wallet:%d", uid), 15*time.Second)
	if !ok {
		return 0, "", fmt.Errorf("支付处理中，请勿重复提交")
	}
	defer unlock()
	err = db.WithTxn(func(ctx mongo.SessionContext) error {
		var wallet bson.M
		if e := db.C("ev_wallet").FindOne(ctx, bson.M{"user_id": uid}).Decode(&wallet); e != nil {
			return e
		}
		before := store.Float(wallet, "balance")
		after := Round2(before + amount)
		now := time.Now().In(time.Local)
		txnNo = fmt.Sprintf("WR%d%d", uid, now.UnixNano())
		id, e := db.NextID("ev_wallet_txn")
		if e != nil {
			return e
		}
		txn := bson.M{
			"_id": id, "id": id, "txn_no": txnNo, "user_id": uid, "txn_type": 1,
			"amount": amount, "balance_before": before, "balance_after": after,
			"channel": channel, "ref_type": "", "remark": "余额充值", "create_time": now,
		}
		if e = db.InsertCtx(ctx, "ev_wallet_txn", txn); e != nil {
			return e
		}
		_, e = db.C("ev_wallet").UpdateOne(ctx, bson.M{"user_id": uid}, bson.M{"$set": bson.M{"balance": after, "updated_at": now}})
		if e != nil {
			return e
		}
		balance = after
		return nil
	})
	return
}

func WalletDeduct(db *store.DB, uid int64, amount float64, refType string, refID int64, remark string) error {
	if err := EnsureWallet(db, uid); err != nil {
		return err
	}
	unlock, ok := db.PayLock(fmt.Sprintf("pay:wallet:%d", uid), 15*time.Second)
	if !ok {
		return fmt.Errorf("支付处理中，请勿重复提交")
	}
	defer unlock()
	return db.WithTxn(func(ctx mongo.SessionContext) error {
		var wallet bson.M
		if err := db.C("ev_wallet").FindOne(ctx, bson.M{"user_id": uid}).Decode(&wallet); err != nil {
			return err
		}
		before := store.Float(wallet, "balance")
		if before < amount {
			return fmt.Errorf("余额不足")
		}
		after := Round2(before - amount)
		now := time.Now().In(time.Local)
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
		if err = db.InsertCtx(ctx, "ev_wallet_txn", txn); err != nil {
			return err
		}
		_, err = db.C("ev_wallet").UpdateOne(ctx, bson.M{"user_id": uid, "balance": bson.M{"$gte": amount}}, bson.M{"$set": bson.M{"balance": after, "updated_at": now}})
		return err
	})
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
