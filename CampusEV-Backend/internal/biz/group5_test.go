package biz

import (
	"sync"
	"testing"
	"time"

	"campus-ev/internal/store"
	"campus-ev/internal/testdb"

	"go.mongodb.org/mongo-driver/bson"
)

func openBiz(t *testing.T) *store.DB {
	t.Helper()
	database := testdb.Open(t)
	ctx := database.Ctx()
	_, _ = database.C("ev_school").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "name": "测试学校", "code": "T"})
	_, _ = database.C("ev_campus").InsertOne(ctx, bson.M{"_id": int64(1), "id": int64(1), "school_id": int64(1), "name": "测试校区"})
	_, _ = database.C("sys_user").InsertOne(ctx, bson.M{
		"_id": int64(1), "user_id": int64(1), "phonenumber": "13900000001", "school_id": int64(1), "campus_id": int64(1),
	})
	_, _ = database.C("ev_vehicle").InsertOne(ctx, bson.M{
		"_id": int64(1), "car_id": int64(1), "license_tag": "TEST1", "plate_nature": int64(1), "campus_id": int64(1),
	})
	_, _ = database.C("ev_maintenance_station").InsertOne(ctx, bson.M{
		"_id": int64(1), "id": int64(1), "service_station_name": "维保站",
	})
	return database
}

func insertAppoint(t *testing.T, database *store.DB, id int64, status int) {
	t.Helper()
	_, err := database.C("ev_maintenance_appointment").InsertOne(database.Ctx(), bson.M{
		"_id": id, "id": id, "user_id": int64(1), "car_id": int64(1), "station_id": int64(1),
		"status": status, "appoint_no": "MA", "maintenance_time": time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMaintAdvanceRequiresOldStatus(t *testing.T) {
	database := openBiz(t)
	insertAppoint(t, database, 10, 1)
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = AdvanceMaint(database, 1, 10, 2, false)
		}(i)
	}
	close(start)
	wg.Wait()
	ok, changed := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if err.Error() == "状态已变化" || err.Error() == "仅维修中可完成并待支付" {
			changed++
		} else {
			t.Fatalf("意外错误: %v", err)
		}
	}
	if ok != 1 || changed != 1 {
		t.Fatalf("并发推进应只有一方成功, errs=%v", errs)
	}
	doc, _ := database.FindOne("ev_maintenance_appointment", bson.M{"id": int64(10)})
	if store.Int64(doc, "status") != 2 {
		t.Fatalf("最终状态应为待支付, got %v", doc["status"])
	}

	insertAppoint(t, database, 11, 0)
	if err := AdvanceMaint(database, 1, 11, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := AdvanceMaint(database, 1, 11, 4, false); err != nil {
		t.Fatal(err)
	}
	insertAppoint(t, database, 12, 3)
	if err := AdvanceMaint(database, 1, 12, 2, true); err == nil {
		t.Fatal("已结束预约不可推进")
	}

	insertAppoint(t, database, 13, 1)
	SetGroup5Failpoint("after_maint_advance")
	err := AdvanceMaint(database, 1, 13, 2, false)
	SetGroup5Failpoint("")
	if err == nil {
		t.Fatal("注入失败应返回错误")
	}
	doc, _ = database.FindOne("ev_maintenance_appointment", bson.M{"id": int64(13)})
	if store.Int64(doc, "status") != 2 {
		t.Fatal("推进写入已发生，失败点在写后；状态应变为待支付")
	}
}

func TestMaintRejectsInvalidTime(t *testing.T) {
	if _, err := ParseMaintTime("not-a-time"); err == nil {
		t.Fatal("非法时间应拒绝")
	}
	if _, err := ParseMaintTime(""); err == nil {
		t.Fatal("空时间应拒绝")
	}
	got, err := ParseMaintTime("2026-12-22 10:00:00")
	if err != nil || got.IsZero() {
		t.Fatalf("合法时间应解析成功: %v %v", got, err)
	}

	database := openBiz(t)
	before, _ := database.Count("ev_maintenance_appointment", bson.M{})
	_, err = ParseMaintTime("2026-13-40 99:99:99")
	if err == nil {
		t.Fatal("非法日期应失败")
	}
	after, _ := database.Count("ev_maintenance_appointment", bson.M{})
	if after != before {
		t.Fatal("非法时间不得写入预约")
	}
}
