package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestInsertAutoCtxRetryKeepsMatchingIDs(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900001001",
	}); err != nil {
		t.Fatal(err)
	}
	doc := bson.M{"user_id": int64(1), "change_amount": 1, "reason": "retry"}
	err := database.WithTxn(func(ctx mongo.SessionContext) error {
		if _, err := database.InsertAutoCtx(ctx, "ev_credit_log", "id", doc); err != nil {
			return err
		}
		return fmt.Errorf("rollback")
	})
	if err == nil {
		t.Fatal("应回滚")
	}
	id, err := database.InsertAutoCtx(context.Background(), "ev_credit_log", "id", doc)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := database.FindOne("ev_credit_log", bson.M{"reason": "retry"})
	if err != nil {
		t.Fatal(err)
	}
	if store.Int64(saved, "_id") != store.Int64(saved, "id") || store.Int64(saved, "id") != id {
		t.Fatalf("重试后编号不一致: _id=%d id=%d ret=%d", store.Int64(saved, "_id"), store.Int64(saved, "id"), id)
	}

	bad := bson.M{"_id": int64(9), "user_id": int64(1), "change_amount": 1, "reason": "mismatch"}
	if _, err := database.InsertAutoCtx(context.Background(), "ev_credit_log", "id", bad); err == nil {
		saved, _ := database.FindOne("ev_credit_log", bson.M{"reason": "mismatch"})
		if store.Int64(saved, "_id") != store.Int64(saved, "id") {
			t.Fatal("显式不一致的 _id 与 id 应被拒绝")
		}
	}
}

func TestProbeDoesNotDropDatabase(t *testing.T) {
	mongoURI, redisAddr, redisDB := testdb.Env()
	ctx := context.Background()
	probe, err := store.Open(ctx, mongoURI, "campus_ev_it_probe", redisAddr, "", redisDB)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = probe.C("keep_probe").DeleteMany(ctx, bson.M{})
	if _, err := probe.C("keep_probe").InsertOne(ctx, bson.M{"_id": 1, "keep": true}); err != nil {
		t.Fatal(err)
	}
	probe.Close()
	testdb.RequireLocalForMain()
	again, err := store.Open(ctx, mongoURI, "campus_ev_it_probe", redisAddr, "", redisDB)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	n, err := again.Count("keep_probe", bson.M{"keep": true})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("探测连接不应删除固定探测库")
	}
}

func TestPayLockIsolatedAcrossTestDBs(t *testing.T) {
	a := testdb.Open(t)
	b := testdb.Open(t)
	unlockA, okA := a.PayLock("pay:wallet:1", 5*time.Second)
	unlockB, okB := b.PayLock("pay:wallet:1", 5*time.Second)
	if !okA || !okB {
		t.Fatalf("不同测试库的相同业务键不应互相抢锁: %v %v", okA, okB)
	}
	unlockA()
	unlockB()
}

func TestWalletTxFailpoints(t *testing.T) {
	database := testdb.Open(t)
	ctx := context.Background()
	if _, err := database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1001), "user_id": int64(1001), "phonenumber": "13900001001",
		"wallet": bson.M{"balance": int64(1000)},
	}); err != nil {
		t.Fatal(err)
	}

	if err := database.WithTxn(func(ctx mongo.SessionContext) error {
		return biz.WalletDeductTx(ctx, database, 1001, 1, "RIDE", 1, "ok")
	}); err != nil {
		t.Fatal(err)
	}
	assertWallet(t, database, 1001, 9.0, 1)

	if _, err := database.C("sys_user").UpdateOne(ctx, bson.M{"user_id": int64(1001)}, bson.M{"$set": bson.M{"wallet.balance": int64(1000)}}); err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_wallet_txn").DeleteMany(ctx, bson.M{})

	for _, step := range []string{"after_balance", "after_round", "after_txn", "before_commit"} {
		biz.SetWalletFailpoint(step)
		reached := false
		err := database.WithTxn(func(ctx mongo.SessionContext) error {
			if err := biz.WalletDeductTx(ctx, database, 1001, 1, "RIDE", 2, "fp-"+step); err != nil {
				return err
			}
			reached = true
			if step == "before_commit" {
				return fmt.Errorf("wallet-fail:before_commit")
			}
			return nil
		})
		biz.SetWalletFailpoint("")
		if err == nil {
			t.Fatalf("%s 应失败", step)
		}
		if step != "before_commit" && err.Error() != "wallet-fail:"+step {
			t.Fatalf("%s 未到达注错点: %v", step, err)
		}
		if step == "before_commit" && !reached {
			t.Fatal("before_commit 未执行到扣款完成")
		}
		assertWallet(t, database, 1001, 10, 0)
	}

	for _, step := range []string{"after_balance", "after_round", "after_txn", "before_commit"} {
		biz.SetWalletFailpoint(step)
		reached := false
		err := database.WithTxn(func(ctx mongo.SessionContext) error {
			if _, _, err := biz.WalletRechargeTx(ctx, database, 1001, 1, "WECHAT"); err != nil {
				return err
			}
			reached = true
			if step == "before_commit" {
				return fmt.Errorf("wallet-fail:before_commit")
			}
			return nil
		})
		biz.SetWalletFailpoint("")
		if err == nil {
			t.Fatalf("充值 %s 应失败", step)
		}
		if step != "before_commit" && err.Error() != "wallet-fail:"+step {
			t.Fatalf("充值 %s 未到达注错点: %v", step, err)
		}
		if step == "before_commit" && !reached {
			t.Fatal("充值 before_commit 未执行完")
		}
		assertWallet(t, database, 1001, 10, 0)
	}
}

func TestCtxHelpersReportCancelAndZeroMatch(t *testing.T) {
	database := testdb.Open(t)
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := database.ExistsCtxErr(cancelCtx, "sys_user", bson.M{"user_id": int64(1)}); err == nil {
		t.Fatal("取消的 ctx 不应被 Exists 当成不存在")
	}
	if _, err := database.SumCtxErr(cancelCtx, "sys_user", "wallet.balance", bson.M{}); err == nil {
		t.Fatal("取消的 ctx 不应被 Sum 当成 0")
	}
	n, err := database.IncCtxN(context.Background(), "sys_user", bson.M{"user_id": int64(404)}, "wallet.balance", 1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("未命中 Inc 匹配数=%d", n)
	}
	n, err = database.PushArrayCtxN(context.Background(), "ev_user_pass", bson.M{"id": int64(404)}, "usages", bson.M{"ride_id": 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("未命中 PushArray 匹配数=%d", n)
	}
}
