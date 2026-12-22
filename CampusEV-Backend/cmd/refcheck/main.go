package main

import (
	"campus-ev/internal/config"
	"campus-ev/internal/store"
	"context"
	"fmt"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func main() {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	database, err := store.Open(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	cancel()
	if err != nil {
		fail(err)
	}
	defer database.Close()

	if err := database.AuditRefs(); err != nil {
		fail(err)
	}
	fmt.Println("PASS 现有数据的逻辑外键都能连上")

	before, _ := database.Count("ev_ride_order", bson.M{})
	err = database.Insert("ev_ride_order", bson.M{
		"_id": int64(-92001), "ride_id": int64(-92001), "ride_no": "REF-BAD",
		"user_id": int64(999999), "car_id": int64(1), "campus_id": int64(1), "status": 1,
	})
	after, _ := database.Count("ev_ride_order", bson.M{"ride_id": int64(-92001)})
	if err == nil || after != 0 {
		fail(fmt.Errorf("孤儿骑行订单应被拒绝，err=%v count=%d before=%d", err, after, before))
	}
	fmt.Println("PASS 不存在的 user_id 不能写入骑行订单:", err)

	_, err = database.DeleteOne("sys_user", bson.M{"user_id": int64(1)})
	left, _ := database.Count("sys_user", bson.M{"user_id": int64(1)})
	if err == nil || left != 1 {
		fail(fmt.Errorf("仍被引用的用户应禁止删除，err=%v left=%d", err, left))
	}
	fmt.Println("PASS 仍被引用的用户不能删除:", err)

	// 嵌入关系：充电桩在站点文档 piles 数组里，引用不存在的桩应被拒绝。
	st, e := database.FindOne("ev_station", bson.M{})
	if e == nil {
		stID := store.Int64(st, "station_id")
		beforeCo, _ := database.Count("ev_charging_order", bson.M{"order_id": int64(-92002)})
		err = database.Insert("ev_charging_order", bson.M{
			"_id": int64(-92002), "order_id": int64(-92002), "order_no": "PILE-BAD",
			"user_id": int64(1), "car_id": int64(1), "station_id": stID, "pile_id": int64(999999), "order_type": 1,
		})
		afterCo, _ := database.Count("ev_charging_order", bson.M{"order_id": int64(-92002)})
		if err == nil || afterCo != beforeCo {
			fail(fmt.Errorf("站点下不存在的嵌入充电桩应被拒绝，err=%v count=%d", err, afterCo))
		}
		fmt.Println("PASS 跨文档引用嵌入充电桩校验:", err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "FAIL", err)
	os.Exit(1)
}
