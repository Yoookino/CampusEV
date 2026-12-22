package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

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
	fen, err := WalletBalanceFen(db, uid)
	return FenToYuan(fen), err
}

func WalletBalanceFen(db *store.DB, uid int64) (int64, error) {
	return WalletBalanceFenCtx(db.Ctx(), db, uid)
}

func WalletBalanceFenCtx(ctx context.Context, db *store.DB, uid int64) (int64, error) {
	doc, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
	if err == store.ErrNoDocuments {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return SubFen(doc, "wallet", "balance"), nil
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
	_, err = db.SetIfMissingCtx(ctx, "sys_user", bson.M{"user_id": uid}, "wallet", bson.M{"balance": int64(0), "updated_at": timefmt.Now()})
	return err
}

func WalletRecharge(db *store.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	return WalletRechargeKeyed(db, uid, amount, channel, "")
}

// WalletRechargeKeyed 充值。idemHeader 为空时行为与原来相同；非空时同一键只入账一次。
func WalletRechargeKeyed(db *store.DB, uid int64, amount float64, channel, idemHeader string) (balance float64, txnNo string, err error) {
	amount = Round2(amount)
	key, err := RechargeIdempotencyKey(uid, idemHeader)
	if err != nil {
		return 0, "", err
	}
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
		balance, txnNo, e = WalletRechargeTxKeyed(ctx, db, uid, amount, channel, key)
		return e
	})
	if err != nil && key != "" && store.IsDup(err) {
		return confirmRechargeOutsideTxn(db, uid, amount, channel, key)
	}
	return
}

// RechargeIdempotencyKey 把头值收成流水幂等键。空值按未传处理。
func RechargeIdempotencyKey(uid int64, header string) (string, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", nil
	}
	if len(header) < 1 || len(header) > 128 {
		return "", fmt.Errorf("Idempotency-Key 无效")
	}
	for _, r := range header {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) {
			return "", fmt.Errorf("Idempotency-Key 无效")
		}
	}
	return fmt.Sprintf("RECHARGE:%d:%s", uid, header), nil
}

func confirmRechargeOutsideTxn(db *store.DB, uid int64, amount float64, channel, key string) (float64, string, error) {
	txn, err := db.FindOne("ev_wallet_txn", bson.M{"idempotency_key": key})
	if err != nil {
		return 0, "", fmt.Errorf("充值失败")
	}
	if store.Int64(txn, "user_id") != uid {
		return 0, "", fmt.Errorf("充值失败")
	}
	if Fen(txn, "amount") != YuanToFen(amount) || store.Str(txn, "channel") != channel {
		return 0, "", fmt.Errorf("同一幂等键的金额或渠道不一致")
	}
	bal, err := WalletBalance(db, uid)
	if err != nil {
		return 0, "", err
	}
	return bal, store.Str(txn, "txn_no"), nil
}

// WalletRechargeTx 在调用方事务内增加余额并插入流水。不开启事务，也不获取 Redis 支付锁。
func WalletRechargeTx(ctx context.Context, db *store.DB, uid int64, amount float64, channel string) (balance float64, txnNo string, err error) {
	return WalletRechargeTxKeyed(ctx, db, uid, amount, channel, "")
}

// WalletRechargeTxKeyed 在调用方事务内充值。idemKey 非空时写入流水幂等键。
func WalletRechargeTxKeyed(ctx context.Context, db *store.DB, uid int64, amount float64, channel, idemKey string) (balance float64, txnNo string, err error) {
	amount = Round2(amount)
	fen := YuanToFen(amount)
	now := time.Now().In(time.Local)
	var updated bson.M
	err = db.C("sys_user").FindOneAndUpdate(ctx, bson.M{"user_id": uid},
		bson.M{
			"$inc": bson.M{"wallet.balance": fen},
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
	afterFen := SubFen(updated, "wallet", "balance")
	beforeFen := afterFen - fen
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
		"amount": fen, "balance_before": beforeFen, "balance_after": afterFen,
		"channel": channel, "ref_type": "", "remark": "余额充值", "create_time": now,
	}
	if idemKey != "" {
		txn["idempotency_key"] = idemKey
		txn["ref_type"] = "RECHARGE"
	}
	if err = db.InsertCtx(ctx, "ev_wallet_txn", txn); err != nil {
		return 0, "", err
	}
	if err = hitWalletFailpoint("after_txn"); err != nil {
		return 0, "", err
	}
	return FenToYuan(afterFen), txnNo, nil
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
	return WalletDeductFenTx(ctx, db, uid, YuanToFen(amount), refType, refID, remark, deductIdempotencyKey(refType, refID))
}

func deductIdempotencyKey(refType string, refID int64) string {
	switch refType {
	case "RIDE", "CHARGING", "SWAP", "PASS", "RENT", "MAINT":
		return fmt.Sprintf("%s:%d", refType, refID)
	default:
		return ""
	}
}

// WalletDeductFenTx 按整数分扣款。金额不再换回元。
func WalletDeductFenTx(ctx context.Context, db *store.DB, uid int64, fen int64, refType string, refID int64, remark, idemKey string) error {
	if fen < 0 {
		return fmt.Errorf("扣款金额无效")
	}
	if fen == 0 {
		return nil
	}
	if err := db.GuardUserRef(ctx, uid); err != nil {
		return err
	}
	now := time.Now().In(time.Local)
	var updated bson.M
	err := db.C("sys_user").FindOneAndUpdate(ctx,
		bson.M{"user_id": uid, "wallet.balance": bson.M{"$gte": fen}},
		bson.M{
			"$inc": bson.M{"wallet.balance": -fen},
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
	if err = hitTxnFailpoint("wallet_balance"); err != nil {
		return err
	}
	afterFen := SubFen(updated, "wallet", "balance")
	beforeFen := afterFen + fen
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
		"amount": -fen, "balance_before": beforeFen, "balance_after": afterFen,
		"channel": "SYSTEM", "ref_type": refType, "ref_id": refID, "remark": remark, "create_time": now,
	}
	if idemKey != "" {
		txn["idempotency_key"] = idemKey
	}
	if err = db.InsertCtx(ctx, "ev_wallet_txn", txn); err != nil {
		return err
	}
	if err = hitWalletFailpoint("after_txn"); err != nil {
		return err
	}
	return hitTxnFailpoint("wallet_txn")
}

func confirmDeductOutsideTxn(db *store.DB, uid int64, fen int64, idemKey string, paid bool) error {
	if !paid {
		return fmt.Errorf("支付失败")
	}
	txn, err := db.FindOne("ev_wallet_txn", bson.M{"idempotency_key": idemKey})
	if err != nil {
		return fmt.Errorf("支付失败")
	}
	if store.Int64(txn, "user_id") != uid {
		return fmt.Errorf("支付失败")
	}
	amt := Fen(txn, "amount")
	if amt < 0 {
		amt = -amt
	}
	if amt != fen {
		return fmt.Errorf("支付失败")
	}
	return nil
}

func WalletTotals(db *store.DB, uid int64) (totalRecharge, totalSpend float64, err error) {
	rows, err := db.Aggregate("ev_wallet_txn", mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"user_id": uid}}},
		{{Key: "$group", Value: bson.M{
			"_id": nil,
			"recharge": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$txn_type", 1}}, "$amount", 0,
			}}},
			"spend": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$txn_type", 2}},
				bson.M{"$cond": bson.A{bson.M{"$lt": bson.A{"$amount", 0}}, bson.M{"$multiply": bson.A{"$amount", -1}}, "$amount"}},
				0,
			}}},
		}}},
	})
	if err != nil {
		return 0, 0, err
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	return FenToYuan(AggFen(rows[0], "recharge")), FenToYuan(AggFen(rows[0], "spend")), nil
}

// WalletAdjustTx 管理员调账。amountYuan 为正充值、为负扣减。金额按整数分写入。
func WalletAdjustTx(ctx context.Context, db *store.DB, uid int64, amountYuan float64, remark string) error {
	amountYuan = Round2(amountYuan)
	fen := YuanToFen(amountYuan)
	if fen == 0 {
		return fmt.Errorf("调整金额无效")
	}
	now := time.Now().In(time.Local)
	if err := EnsureWalletCtx(ctx, db, uid); err != nil {
		return err
	}
	if err := hitWalletFailpoint("after_init"); err != nil {
		return err
	}
	filter := bson.M{"user_id": uid}
	if fen < 0 {
		filter["wallet.balance"] = bson.M{"$gte": -fen}
	}
	var afterDoc bson.M
	err := db.C("sys_user").FindOneAndUpdate(ctx, filter,
		bson.M{
			"$inc": bson.M{"wallet.balance": fen},
			"$set": bson.M{"wallet.updated_at": now},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&afterDoc)
	if err == mongo.ErrNoDocuments {
		if fen < 0 {
			return fmt.Errorf("余额不足，无法扣减")
		}
		return fmt.Errorf("用户不存在")
	}
	if err != nil {
		return err
	}
	if err = hitWalletFailpoint("after_balance"); err != nil {
		return err
	}
	afterFen := SubFen(afterDoc, "wallet", "balance")
	beforeFen := afterFen - fen
	id, err := db.NextID("ev_wallet_txn")
	if err != nil {
		return err
	}
	txn := bson.M{
		"_id": id, "id": id, "txn_no": fmt.Sprintf("WA%d", now.UnixNano()), "user_id": uid, "txn_type": 4,
		"amount": fen, "balance_before": beforeFen, "balance_after": afterFen, "channel": "ADMIN",
		"remark": remark, "create_time": now,
	}
	if err = db.InsertCtx(ctx, "ev_wallet_txn", txn); err != nil {
		return err
	}
	return hitWalletFailpoint("after_txn")
}
