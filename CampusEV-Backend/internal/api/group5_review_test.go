package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestSMSConcurrentResendLeavesOneUnused(t *testing.T) {
	_, database := openAPI(t)
	phone := "13900000081"
	if err := database.SaveSMS(phone, "111111", 5*time.Minute); err != nil {
		t.Fatal(err)
	}

	for round := 0; round < 8; round++ {
		var wg sync.WaitGroup
		start := make(chan struct{})
		codes := []string{"222222", "333333"}
		errs := make([]error, 2)
		wg.Add(2)
		for i := 0; i < 2; i++ {
			go func(i int) {
				defer wg.Done()
				<-start
				errs[i] = database.SaveSMS(phone, codes[i], 5*time.Minute)
			}(i)
		}
		close(start)
		wg.Wait()
		if errs[0] != nil && errs[1] != nil {
			t.Fatalf("round %d 两路重发都失败: %v %v", round, errs[0], errs[1])
		}
		unused, err := database.Count("ev_sms_code", bson.M{"phone": phone, "used": 0})
		if err != nil {
			t.Fatal(err)
		}
		if unused != 1 {
			t.Fatalf("round %d 并发重发后未用验证码应为 1, got %d", round, unused)
		}

		okRedis := 0
		if database.CheckSMS(phone, "222222") {
			okRedis++
		}
		if database.CheckSMS(phone, "333333") {
			okRedis++
		}
		if okRedis > 1 {
			t.Fatalf("round %d Redis 路径两份码都能核销", round)
		}

		if err := database.SaveSMS(phone, "444444", 5*time.Minute); err != nil {
			t.Fatal(err)
		}
		start = make(chan struct{})
		errs = make([]error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			errs[0] = database.SaveSMS(phone, "555555", 5*time.Minute)
		}()
		go func() {
			defer wg.Done()
			<-start
			errs[1] = database.SaveSMS(phone, "666666", 5*time.Minute)
		}()
		close(start)
		wg.Wait()
		unused, _ = database.Count("ev_sms_code", bson.M{"phone": phone, "used": 0})
		if unused != 1 {
			t.Fatalf("round %d 再次并发重发后未用验证码应为 1, got %d", round, unused)
		}
		_ = database.Redis.Del(database.Ctx(), database.RedisKey("sms:"+phone)).Err()
		okMongo := 0
		if database.CheckSMS(phone, "555555") {
			okMongo++
		}
		if database.CheckSMS(phone, "666666") {
			okMongo++
		}
		if okMongo != 1 {
			t.Fatalf("round %d Mongo 回退核销应恰好成功一次, got %d", round, okMongo)
		}
	}
}

func TestSMSStaleRedisFallsBackToMongo(t *testing.T) {
	_, database := openAPI(t)
	phone := "13900000082"
	if err := database.SaveSMS(phone, "111111", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := database.SaveSMS(phone, "222222", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := database.Redis.Set(database.Ctx(), database.RedisKey("sms:"+phone), "111111", 5*time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if database.CheckSMS(phone, "111111") {
		t.Fatal("Redis 留着旧码时，旧码不能核销")
	}
	if !database.CheckSMS(phone, "222222") {
		t.Fatal("Redis 留着旧码时，Mongo 里的新码应能核销一次")
	}
	if database.CheckSMS(phone, "222222") {
		t.Fatal("新码不能第二次核销")
	}
	if database.CheckSMS(phone, "111111") {
		t.Fatal("新码核销后旧码仍不能使用")
	}
}

func TestRentMonthlyConcurrentDeleteLeavesNoOrphan(t *testing.T) {
	for round := 0; round < 8; round++ {
		api, database := openAPI(t)
		uid := int64(810 + round)
		insertUser(t, database, uid, "13900000810")
		_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": uid}, bson.M{"$set": bson.M{"wallet.balance": 2000.0}})
		_, err := database.C("ev_vehicle").InsertOne(database.Ctx(), bson.M{
			"_id": int64(81), "car_id": int64(81), "car_name": "月租车", "license_tag": "RENT81",
			"plate_nature": int64(1), "campus_id": int64(1), "status": 1, "monthly_rent_price": 600.0,
		})
		if err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_ = database.WithTxn(func(ctx mongo.SessionContext) error {
				if err := database.GuardUserRef(ctx, uid); err != nil {
					return err
				}
				n, err := database.CountCtx(ctx, "ev_vehicle", bson.M{"$or": []bson.M{{"rent_user_id": uid}, {"owner_user_id": uid}}})
				if err != nil {
					return err
				}
				if n > 0 {
					return fmt.Errorf("该用户仍有关联记录，无法删除")
				}
				n, err = database.CountCtx(ctx, "ev_user_pass", bson.M{"user_id": uid})
				if err != nil {
					return err
				}
				if n > 0 {
					return fmt.Errorf("该用户仍有关联记录，无法删除")
				}
				n, err = database.CountCtx(ctx, "ev_wallet_txn", bson.M{"user_id": uid})
				if err != nil {
					return err
				}
				if n > 0 {
					return fmt.Errorf("该用户仍有关联记录，无法删除")
				}
				_, err = database.DeleteOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
				return err
			})
		}()
		go func() {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			api.RentMonthly(rec, authReq(t, http.MethodPost, "/dev-api/rent/monthly", uid, map[string]any{"vehicleId": int64(81), "months": 1}))
		}()
		close(start)
		wg.Wait()

		user, err := database.FindOne("sys_user", bson.M{"user_id": uid})
		userGone := err != nil || user == nil
		rentN, _ := database.Count("ev_vehicle", bson.M{"rent_user_id": uid})
		passN, _ := database.Count("ev_user_pass", bson.M{"user_id": uid})
		txnN, _ := database.Count("ev_wallet_txn", bson.M{"user_id": uid})
		if userGone && rentN+passN+txnN > 0 {
			t.Fatalf("round %d 月租与删除并发后留下孤儿 rent=%d pass=%d txn=%d", round, rentN, passN, txnN)
		}
	}
}

func TestRealnameResubmitKeepsAutoReviewWait(t *testing.T) {
	api, database := openAPI(t)
	insertUser(t, database, 91, "13900000091")
	old := time.Now().Add(-30 * time.Second)
	_, err := database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(91)}, bson.M{"$set": bson.M{
		"realname": bson.M{
			"id": int64(91), "id_type": 1, "real_name": "旧", "id_number": "OLD-ID", "student_no": "OLD-SN",
			"status": 2, "create_time": old, "update_time": old,
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	api.RealnameSubmit(rec, authReq(t, http.MethodPost, "/dev-api/realname/submit", 91, realnameBody("NEW-ID", "NEW-SN")))
	out := decodeAPI(t, rec)
	if int(out["code"].(float64)) != 200 {
		t.Fatalf("驳回后重提应成功: %v", out)
	}
	rec = httptest.NewRecorder()
	api.RealnameMe(rec, authReq(t, http.MethodGet, "/dev-api/realname/me", 91, nil))
	me := decodeAPI(t, rec)
	data, _ := me["data"].(map[string]any)
	if data == nil {
		t.Fatalf("重提后应能读到实名: %v", me)
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(91)})
	if store.SubInt(user, "realname", "status") != 0 {
		t.Fatalf("重提后约 10 秒内库内应仍为待审, got %v", store.Sub(user, "realname"))
	}
	if int(data["status"].(float64)) != 1 {
		t.Fatalf("接口待审状态应为 1, got %v", data["status"])
	}
	ct, ok := store.TimeVal(store.Sub(user, "realname"), "create_time")
	if !ok || time.Since(ct) > 5*time.Second {
		t.Fatalf("重提应更新 create_time, got %v ok=%v", ct, ok)
	}
}
