package biz_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestWalletTotalsMatchUserIsolation(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	insertWalletUser(t, database, 1, 0)
	insertWalletUser(t, database, 2, 500)
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "user_id": int64(2), "txn_type": 1, "amount": int64(800),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.C("ev_wallet_txn").InsertOne(ctx, bson.M{
		"_id": int64(2), "id": int64(2), "user_id": int64(2), "txn_type": 2, "amount": int64(-300),
	}); err != nil {
		t.Fatal(err)
	}
	r1, s1, err := biz.WalletTotals(database, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r1 != 0 || s1 != 0 {
		t.Fatalf("空流水用户汇总应为 0，得到 %v/%v", r1, s1)
	}
	r2, s2, err := biz.WalletTotals(database, 2)
	if err != nil {
		t.Fatal(err)
	}
	if r2 != 8 || s2 != 3 {
		t.Fatalf("用户 2 汇总=%v/%v 期望 8/3", r2, s2)
	}
}

func TestWalletDeductInsufficientFailsEarly(t *testing.T) {
	database := testdb.Open(t)
	insertWalletUser(t, database, 7, 100)
	err := database.WithTxn(func(ctx mongo.SessionContext) error {
		return biz.WalletDeductTx(ctx, database, 7, 1.01, "RIDE", 1, "short")
	})
	if err == nil || err.Error() != "余额不足" {
		t.Fatalf("余额不足应提前失败，得到 %v", err)
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(7)})
	if biz.SubFen(user, "wallet", "balance") != 100 {
		t.Fatal("余额不足失败后余额被改动")
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(7)})
	if n != 0 {
		t.Fatal("余额不足失败后写入了流水")
	}

	// 反证：去掉 $gte 条件后，余额不足仍会扣成负数。
	_, err = database.C("sys_user").UpdateOne(context.Background(), bson.M{"user_id": int64(7)}, bson.M{"$inc": bson.M{"wallet.balance": int64(-101)}})
	if err != nil {
		t.Fatal(err)
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(7)})
	if biz.SubFen(user, "wallet", "balance") >= 0 {
		t.Fatal("反证失败：无条件扣减没有把余额扣成负数")
	}
}

func TestConcurrentRechargeAndDeduct(t *testing.T) {
	database := testdb.Open(t)
	insertWalletUser(t, database, 9, 10000)
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for n := 0; n < 8; n++ {
			var err error
			for i := 0; i < 50; i++ {
				_, _, err = biz.WalletRecharge(database, 9, 5, "WECHAT")
				if err == nil || err.Error() != "支付处理中，请勿重复提交" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				errCh <- err
				return
			}
		}
		errCh <- nil
	}()
	go func() {
		defer wg.Done()
		for n := 0; n < 8; n++ {
			var err error
			for i := 0; i < 50; i++ {
				err = biz.WalletDeduct(database, 9, 3, "RIDE", int64(30+n), "concurrent")
				if err == nil || err.Error() != "支付处理中，请勿重复提交" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				errCh <- err
				return
			}
		}
		errCh <- nil
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(9)})
	if biz.SubFen(user, "wallet", "balance") != 11600 {
		t.Fatalf("并发充扣后余额=%d 期望 11600", biz.SubFen(user, "wallet", "balance"))
	}
	n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(9)})
	if n != 16 {
		t.Fatalf("并发充扣后流水=%d 期望 16", n)
	}
}

func TestWalletAdjustFailpoints(t *testing.T) {
	database := testdb.Open(t)
	insertWalletUser(t, database, 11, 500)
	for _, step := range []string{"after_init", "after_balance", "after_txn"} {
		biz.SetWalletFailpoint(step)
		err := database.WithTxn(func(ctx mongo.SessionContext) error {
			return biz.WalletAdjustTx(ctx, database, 11, 1.5, "adj")
		})
		biz.SetWalletFailpoint("")
		if err == nil {
			t.Fatalf("调账 %s 应失败", step)
		}
		user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(11)})
		if biz.SubFen(user, "wallet", "balance") != 500 {
			t.Fatalf("调账 %s 失败后余额未回滚", step)
		}
		n, _ := database.Count("ev_wallet_txn", bson.M{"user_id": int64(11)})
		if n != 0 {
			t.Fatalf("调账 %s 失败后留下流水", step)
		}
	}
}

func insertWalletUser(t *testing.T, database *store.DB, uid, fen int64) {
	t.Helper()
	if _, err := database.C("sys_user").InsertOne(context.Background(), bson.M{
		"_id": uid, "user_id": uid, "phonenumber": fmt.Sprintf("1390000%04d", uid),
		"wallet": bson.M{"balance": fen},
	}); err != nil {
		t.Fatal(err)
	}
}
