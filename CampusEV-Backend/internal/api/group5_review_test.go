package api

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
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
