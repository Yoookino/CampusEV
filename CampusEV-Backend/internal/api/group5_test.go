package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"campus-ev/internal/biz"
	"campus-ev/internal/db"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func TestRealnameConcurrentUnique(t *testing.T) {
	api, database := openAPI(t)
	applyRealnameIndexes(t, database)
	insertUser(t, database, 11, "13900000011")
	insertUser(t, database, 12, "13900000012")

	var wg sync.WaitGroup
	start := make(chan struct{})
	codes := make([]int, 2)
	bodies := []map[string]any{
		realnameBody("ID concurrent 1", "SN-A"),
		realnameBody("ID concurrent 1", "SN-B"),
	}
	uids := []int64{11, 12}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			api.RealnameSubmit(rec, authReq(t, http.MethodPost, "/dev-api/realname/submit", uids[i], bodies[i]))
			out := decodeAPI(t, rec)
			codes[i] = int(out["code"].(float64))
		}(i)
	}
	close(start)
	wg.Wait()
	ok, fail := 0, 0
	for _, c := range codes {
		if c == 200 {
			ok++
		} else {
			fail++
		}
	}
	if ok != 1 || fail != 1 {
		t.Fatalf("并发抢同一证件号应一成一败, codes=%v", codes)
	}
	n, err := database.Count("sys_user", bson.M{"realname.id_number": "ID concurrent 1", "realname.status": bson.M{"$in": []int{0, 1}}})
	if err != nil || n != 1 {
		t.Fatalf("有效证件号应只留一条, n=%d err=%v", n, err)
	}

	insertUser(t, database, 13, "13900000013")
	insertUser(t, database, 14, "13900000014")
	start = make(chan struct{})
	codes = make([]int, 2)
	uids = []int64{13, 14}
	bodies = []map[string]any{
		realnameBody("ID-C", "SN concurrent"),
		realnameBody("ID-D", "SN concurrent"),
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			api.RealnameSubmit(rec, authReq(t, http.MethodPost, "/dev-api/realname/submit", uids[i], bodies[i]))
			out := decodeAPI(t, rec)
			codes[i] = int(out["code"].(float64))
		}(i)
	}
	close(start)
	wg.Wait()
	ok, fail = 0, 0
	for _, c := range codes {
		if c == 200 {
			ok++
		} else {
			fail++
		}
	}
	if ok != 1 || fail != 1 {
		t.Fatalf("并发抢同一学号应一成一败, codes=%v", codes)
	}

	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(11)}, bson.M{"$set": bson.M{
		"realname": bson.M{"id": int64(1), "id_number": "REUSE-ID", "student_no": "REUSE-SN", "status": 2, "id_type": 1},
	}})
	insertUser(t, database, 15, "13900000015")
	rec := httptest.NewRecorder()
	api.RealnameSubmit(rec, authReq(t, http.MethodPost, "/dev-api/realname/submit", 15, realnameBody("REUSE-ID", "REUSE-SN")))
	out := decodeAPI(t, rec)
	if int(out["code"].(float64)) != 200 {
		t.Fatalf("驳回记录应允许复用证件号和学号: %v", out)
	}
}

func TestRealnameQueryUsesPartialIndex(t *testing.T) {
	_, database := openAPI(t)
	applyRealnameIndexes(t, database)
	insertUser(t, database, 21, "13900000021")
	_, err := database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(21)}, bson.M{"$set": bson.M{
		"realname": bson.M{"id": int64(9), "id_type": 1, "id_number": "IDX-ID", "student_no": "IDX-SN", "status": 1},
	}})
	if err != nil {
		t.Fatal(err)
	}

	assertIndex := func(filter bson.M, want string) {
		t.Helper()
		var explained bson.M
		cmd := bson.D{
			{Key: "explain", Value: bson.D{
				{Key: "find", Value: "sys_user"},
				{Key: "filter", Value: filter},
			}},
			{Key: "verbosity", Value: "executionStats"},
		}
		if err := database.MDB.RunCommand(context.Background(), cmd).Decode(&explained); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(explained)
		if !containsIndex(explained, want) {
			t.Fatalf("查询未命中 %s: %s", want, raw)
		}
	}
	assertIndex(biz.RealnameIDOccupiedFilter(99, "IDX-ID"), "uk_realname_id_number")
	assertIndex(biz.RealnameStudentOccupiedFilter(99, "IDX-SN"), "uk_realname_student_no")

	_, database2 := openAPI(t)
	insertUser(t, database2, 31, "13900000031")
	insertUser(t, database2, 32, "13900000032")
	for _, uid := range []int64{31, 32} {
		_, _ = database2.C("sys_user").UpdateOne(database2.Ctx(), bson.M{"user_id": uid}, bson.M{"$set": bson.M{
			"realname": bson.M{"id": uid, "id_type": 1, "id_number": "DUP-ID", "student_no": fmt.Sprintf("SN-%d", uid), "status": 1},
		}})
	}
	run := &db.Run{DB: database2, Version: db.RealnameUniqueVersionID}
	if err := db.RealnameUniqueVersion().Apply(database2.Ctx(), database2, run); err == nil {
		t.Fatal("有效域重复时应拒绝建索引")
	}
	cur, err := database2.C("sys_user").Indexes().List(database2.Ctx())
	if err != nil {
		t.Fatal(err)
	}
	var idxs []bson.M
	_ = cur.All(database2.Ctx(), &idxs)
	for _, idx := range idxs {
		if store.Str(idx, "name") == "uk_realname_id_number" {
			t.Fatal("查重失败后不应留下证件号唯一索引")
		}
	}
}

func containsIndex(v any, name string) bool {
	switch x := v.(type) {
	case bson.M:
		if s, ok := x["indexName"].(string); ok && s == name {
			return true
		}
		for _, child := range x {
			if containsIndex(child, name) {
				return true
			}
		}
	case bson.A:
		for _, child := range x {
			if containsIndex(child, name) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if containsIndex(child, name) {
				return true
			}
		}
	case bson.D:
		for _, e := range x {
			if e.Key == "indexName" {
				if s, ok := e.Value.(string); ok && s == name {
					return true
				}
			}
			if containsIndex(e.Value, name) {
				return true
			}
		}
	}
	return false
}

func TestLicenseResubmitKeepsHistory(t *testing.T) {
	api, database := openAPI(t)
	insertUser(t, database, 41, "13900000041")
	rec := httptest.NewRecorder()
	api.LicenseSubmit(rec, authReq(t, http.MethodPost, "/dev-api/license/submit", 41, licenseBody("L-1")))
	if int(decodeAPI(t, rec)["code"].(float64)) != 200 {
		t.Fatalf("首次提交失败: %s", rec.Body.String())
	}
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	oldID := store.SubInt(user, "driver_license", "id")
	if _, err := biz.ReviewLicense(database, oldID, false); err != nil {
		t.Fatal(err)
	}

	biz.SetGroup5Failpoint("after_license_history")
	rec = httptest.NewRecorder()
	api.LicenseSubmit(rec, authReq(t, http.MethodPost, "/dev-api/license/submit", 41, licenseBody("L-2")))
	biz.SetGroup5Failpoint("")
	if int(decodeAPI(t, rec)["code"].(float64)) == 200 {
		t.Fatal("历史写入后注入失败应导致提交失败")
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	if store.SubStr(user, "driver_license", "license_no") != "L-1" {
		t.Fatalf("失败后当前驾照被改写: %v", user["driver_license"])
	}
	if n := len(store.SubList(user, "driver_license_history")); n != 0 {
		t.Fatalf("失败后留下历史半成品: %d", n)
	}

	rec = httptest.NewRecorder()
	api.LicenseSubmit(rec, authReq(t, http.MethodPost, "/dev-api/license/submit", 41, licenseBody("L-2")))
	if int(decodeAPI(t, rec)["code"].(float64)) != 200 {
		t.Fatalf("重提失败: %s", rec.Body.String())
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	hist := store.SubList(user, "driver_license_history")
	if len(hist) != 1 || store.Str(hist[0], "license_no") != "L-1" {
		t.Fatalf("重提后历史不正确: %+v", hist)
	}
	if store.SubStr(user, "driver_license", "license_no") != "L-2" {
		t.Fatal("当前驾照未更新")
	}

	rec = httptest.NewRecorder()
	api.LicenseMe(rec, authReq(t, http.MethodGet, "/dev-api/license/me", 41, nil))
	out := decodeAPI(t, rec)
	data, _ := out["data"].(map[string]any)
	if _, ok := data["driverLicenseHistory"]; ok {
		t.Fatal("接口不应返回历史数组")
	}
	if data["licenseNo"] != "L-2" {
		t.Fatalf("接口应只返回当前驾照: %v", data)
	}

	for i := 0; i < 21; i++ {
		user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
		id := store.SubInt(user, "driver_license", "id")
		_, _ = biz.ReviewLicense(database, id, false)
		rec = httptest.NewRecorder()
		api.LicenseSubmit(rec, authReq(t, http.MethodPost, "/dev-api/license/submit", 41, licenseBody(fmt.Sprintf("L-R%d", i))))
		if int(decodeAPI(t, rec)["code"].(float64)) != 200 {
			t.Fatalf("截断重提失败 i=%d %s", i, rec.Body.String())
		}
	}
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	if n := len(store.SubList(user, "driver_license_history")); n != 20 {
		t.Fatalf("历史应最多 20 条, got %d", n)
	}

	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	curID := store.SubInt(user, "driver_license", "id")
	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(41)}, bson.M{"$set": bson.M{
		"driver_license.create_time": time.Now().Add(-11 * time.Second),
		"driver_license.status":      0,
	}})
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		biz.ProcessPendingAutoReviews(database, 41)
	}()
	go func() {
		defer wg.Done()
		<-start
		_, _ = biz.ReviewLicense(database, curID, true)
	}()
	close(start)
	wg.Wait()
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(41)})
	st := store.SubInt(user, "driver_license", "status")
	if st != 1 {
		t.Fatalf("并发审核后状态应为已通过, got %d", st)
	}
}

func TestLearningConcurrentCaps(t *testing.T) {
	api, database := openAPI(t)
	insertUser(t, database, 51, "13900000051")
	_, err := database.C("ev_learning_video").InsertOne(database.Ctx(), bson.M{
		"_id": int64(1), "id": int64(1), "title": "安全", "points": int64(3), "enabled": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = database.C("ev_learning_video").InsertOne(database.Ctx(), bson.M{
		"_id": int64(2), "id": int64(2), "title": "法规", "points": int64(3), "enabled": 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	for round := 0; round < 8; round++ {
		_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{"credit.score": int64(90)}})
		_, _ = database.C("ev_learning_record").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51)})
		_, _ = database.C("ev_credit_log").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51)})
		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make([]map[string]any, 2)
		videos := []int64{1, 2}
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				rec := httptest.NewRecorder()
				api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/dev-api/credit/learning/complete", 51, map[string]any{"videoId": videos[i]}))
				results[i] = decodeAPI(t, rec)
			}(i)
		}
		close(start)
		wg.Wait()
		user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(51)})
		score := store.SubInt(user, "credit", "score")
		today, month, _ := biz.LearnPointsTodayMonth(database, 51, time.Now().In(time.Local))
		if today > 5 || month > 20 || score > 100 {
			t.Fatalf("round %d 超过上限 score=%d today=%d month=%d results=%v", round, score, today, month, results)
		}
		if score != 90+int64(today) {
			t.Fatalf("round %d 分数与当日得分不一致 score=%d today=%d", round, score, today)
		}
	}

	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{"credit.score": int64(100)}})
	_, _ = database.C("ev_learning_record").DeleteMany(database.Ctx(), bson.M{})
	rec := httptest.NewRecorder()
	api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 51, map[string]any{"videoId": int64(1)}))
	if int(decodeAPI(t, rec)["code"].(float64)) == 200 {
		t.Fatal("总分已满时不应再加分")
	}

	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{
		"credit.score": int64(80), "credit.academic_year": "2025-2026",
	}})
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; _, _ = biz.EnsureCreditAccount(database, 51) }()
	go func() { defer wg.Done(); <-start; _, _ = biz.EnsureCreditAccount(database, 51) }()
	close(start)
	wg.Wait()
	n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(51), "type": 3})
	if n != 1 {
		t.Fatalf("并发学年重置应只写一条日志, got %d", n)
	}

	biz.SetGroup5Failpoint("after_learn_score")
	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{"credit.score": int64(80), "credit.academic_year": biz.CurrentAcademicYear(time.Now())}})
	_, _ = database.C("ev_learning_record").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51)})
	_, _ = database.C("ev_credit_log").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51), "type": 2})
	rec = httptest.NewRecorder()
	api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 51, map[string]any{"videoId": int64(1)}))
	biz.SetGroup5Failpoint("")
	user, _ := database.FindOne("sys_user", bson.M{"user_id": int64(51)})
	if store.SubInt(user, "credit", "score") != 80 {
		t.Fatal("加分后失败应回滚分数")
	}
	if n, _ := database.Count("ev_learning_record", bson.M{"user_id": int64(51)}); n != 0 {
		t.Fatal("加分后失败不应留下学习记录")
	}

	for _, step := range []string{"after_learn_log", "after_learn_record"} {
		_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{"credit.score": int64(80)}})
		_, _ = database.C("ev_learning_record").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51)})
		_, _ = database.C("ev_credit_log").DeleteMany(database.Ctx(), bson.M{"user_id": int64(51), "type": 2})
		biz.SetGroup5Failpoint(step)
		rec = httptest.NewRecorder()
		api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 51, map[string]any{"videoId": int64(1)}))
		biz.SetGroup5Failpoint("")
		user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(51)})
		if store.SubInt(user, "credit", "score") != 80 {
			t.Fatalf("%s 失败后分数未回滚", step)
		}
		if n, _ := database.Count("ev_learning_record", bson.M{"user_id": int64(51)}); n != 0 {
			t.Fatalf("%s 失败后留下学习记录", step)
		}
		if n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(51), "type": 2}); n != 0 {
			t.Fatalf("%s 失败后留下信用日志", step)
		}
	}

	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(51)}, bson.M{"$set": bson.M{"credit.score": int64(90)}})
	wg = sync.WaitGroup{}
	start = make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		rec := httptest.NewRecorder()
		api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 51, map[string]any{"videoId": int64(1)}))
	}()
	go func() {
		defer wg.Done()
		<-start
		_ = biz.DeductCredit(database, 51, 10, "并发扣分", "管理员")
	}()
	close(start)
	wg.Wait()
	user, _ = database.FindOne("sys_user", bson.M{"user_id": int64(51)})
	score := store.SubInt(user, "credit", "score")
	if score < 0 || score > 100 {
		t.Fatalf("学习与扣分并发后分数越界: %d", score)
	}
}

func TestLearningSameVideoSameDayStillScores(t *testing.T) {
	api, database := openAPI(t)
	insertUser(t, database, 61, "13900000061")
	_, _ = database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(61)}, bson.M{"$set": bson.M{"credit.score": int64(80)}})
	_, err := database.C("ev_learning_video").InsertOne(database.Ctx(), bson.M{
		"_id": int64(7), "id": int64(7), "title": "重复学习", "points": int64(2), "enabled": 1, "sort": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 61, map[string]any{"videoId": int64(7)}))
	if int(decodeAPI(t, rec)["code"].(float64)) != 200 {
		t.Fatalf("第一次完成失败: %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 61, map[string]any{"videoId": int64(7)}))
	out := decodeAPI(t, rec)
	if int(out["code"].(float64)) != 200 {
		t.Fatalf("同一视频当天再次完成应仍得分: %s", rec.Body.String())
	}
	n, _ := database.Count("ev_learning_record", bson.M{"user_id": int64(61), "video_id": int64(7)})
	if n != 2 {
		t.Fatalf("应有两条学习记录, got %d", n)
	}
	rec = httptest.NewRecorder()
	api.CreditLearningVideos(rec, authReq(t, http.MethodGet, "/dev-api/credit/learning/videos", 61, nil))
	out = decodeAPI(t, rec)
	list, _ := out["data"].([]any)
	if len(list) == 0 {
		t.Fatal("视频列表为空")
	}
	item := list[0].(map[string]any)
	if item["learnedToday"] != true {
		t.Fatalf("列表应继续标记今日已学: %v", item)
	}

	_, _ = database.C("ev_learning_record").InsertOne(database.Ctx(), bson.M{
		"_id": int64(99), "id": int64(99), "user_id": int64(61), "video_id": int64(7), "points": 1, "create_time": time.Now(),
	})
	rec = httptest.NewRecorder()
	api.CreditLearningComplete(rec, authReq(t, http.MethodPost, "/x", 61, map[string]any{"videoId": int64(7)}))
	if int(decodeAPI(t, rec)["code"].(float64)) == 200 {
		t.Fatal("当日已满 5 分后应拒绝")
	}
}

func TestSMSCodeConsumedOnce(t *testing.T) {
	api, database := openAPI(t)
	insertUser(t, database, 71, "13900000071")
	phone := "13900000071"
	if err := database.SaveSMS(phone, "123456", 5*time.Minute); err != nil {
		t.Fatal(err)
	}

	for round := 0; round < 8; round++ {
		if round > 0 {
			if err := database.SaveSMS(phone, "123456", 5*time.Minute); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		ok := make([]bool, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				ok[i] = database.CheckSMS(phone, "123456")
			}(i)
		}
		close(start)
		wg.Wait()
		if ok[0] == ok[1] {
			t.Fatalf("round %d 同一验证码应只有一次成功: %v", round, ok)
		}
	}

	if err := database.SaveSMS(phone, "222222", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	_ = database.Redis.Del(database.Ctx(), database.RedisKey("sms:"+phone)).Err()
	if !database.CheckSMS(phone, "222222") {
		t.Fatal("缓存缺失时应回退 Mongo 并成功一次")
	}
	if database.CheckSMS(phone, "222222") {
		t.Fatal("Mongo 回退也不能第二次成功")
	}

	if err := database.SaveSMS(phone, "333333", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	store.SetSMSFailpoint("after_redis")
	if database.CheckSMS(phone, "333333") {
		t.Fatal("Redis 命中后、Mongo 核销前失败不得报成功")
	}
	store.SetSMSFailpoint("")
	if !database.CheckSMS(phone, "333333") {
		t.Fatal("Mongo 尚未核销时，失败后的重试应能成功一次")
	}
	if database.CheckSMS(phone, "333333") {
		t.Fatal("核销成功后同一验证码不能再次成功")
	}

	if err := database.SaveSMS(phone, "444444", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := database.SaveSMS(phone, "555555", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if database.CheckSMS(phone, "444444") {
		t.Fatal("重发后旧码不能使用")
	}
	if !database.CheckSMS(phone, "555555") {
		t.Fatal("重发后新码应能使用一次")
	}

	if err := database.SaveSMS(phone, "666666", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if database.CheckSMS(phone, "000000") {
		t.Fatal("错误码应失败")
	}

	if err := database.SaveSMS(phone, "777777", time.Second); err != nil {
		t.Fatal(err)
	}
	_, _ = database.C("ev_sms_code").UpdateMany(database.Ctx(), bson.M{"phone": phone, "code": "777777"}, bson.M{"$set": bson.M{"expire_time": time.Now().Add(-time.Second)}})
	_ = database.Redis.Del(database.Ctx(), database.RedisKey("sms:"+phone)).Err()
	if database.CheckSMS(phone, "777777") {
		t.Fatal("刚过期的验证码应失败")
	}

	if err := database.SaveSMS(phone, "888888", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	loginOK, regOK := false, false
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/dev-api/sms/login", jsonBody(map[string]any{"mobile": phone, "smsCode": "888888"}))
		req.Header.Set("Content-Type", "application/json")
		api.SMSLogin(rec, req)
		loginOK = int(decodeAPI(t, rec)["code"].(float64)) == 200
	}()
	go func() {
		defer wg.Done()
		<-start
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/dev-api/register", jsonBody(map[string]any{
			"phone": phone, "password": "abcdef", "captcha": "888888", "schoolId": 1, "campusId": 1,
		}))
		req.Header.Set("Content-Type", "application/json")
		api.Register(rec, req)
		regOK = int(decodeAPI(t, rec)["code"].(float64)) == 200
	}()
	close(start)
	wg.Wait()
	used, _ := database.Count("ev_sms_code", bson.M{"phone": phone, "code": "888888", "used": 1})
	if used != 1 {
		t.Fatalf("登录与注册并发只能核销一次, used=%d login=%v register=%v", used, loginOK, regOK)
	}
}

func jsonBody(v any) *bytes.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}
