package store

import (
	"fmt"
	"time"
)

// PayLock 用 Redis SET NX 防止同一笔付款被重复提交。
func (d *DB) PayLock(key string, ttl time.Duration) (func(), bool) {
	if d == nil || d.Redis == nil {
		return func() {}, true
	}
	ok, err := d.Redis.SetNX(d.Ctx(), d.RedisKey(key), "1", ttl).Result()
	if err != nil || !ok {
		return func() {}, false
	}
	return func() { _ = d.Redis.Del(d.Ctx(), d.RedisKey(key)).Err() }, true
}

func (d *DB) SavePaySession(kind string, orderID, uid int64, amount float64, ttl time.Duration) error {
	if d == nil || d.Redis == nil {
		return nil
	}
	key := d.RedisKey(fmt.Sprintf("pay:%s:%d", kind, orderID))
	pipe := d.Redis.TxPipeline()
	pipe.HSet(d.Ctx(), key, map[string]any{
		"user_id": uid,
		"amount":  amount,
		"status":  "pending",
	})
	pipe.Expire(d.Ctx(), key, ttl)
	_, err := pipe.Exec(d.Ctx())
	return err
}

func (d *DB) ClearPaySession(kind string, orderID int64) {
	if d == nil || d.Redis == nil {
		return
	}
	_ = d.Redis.Del(d.Ctx(), d.RedisKey(fmt.Sprintf("pay:%s:%d", kind, orderID))).Err()
}

func (d *DB) VehicleLock(vehicleID int64, ttl time.Duration) (func(), bool) {
	return d.PayLock(fmt.Sprintf("lock:vehicle:%d", vehicleID), ttl)
}

func (d *DB) ReleaseVehicleLock(vehicleID int64) {
	if d == nil || d.Redis == nil {
		return
	}
	_ = d.Redis.Del(d.Ctx(), d.RedisKey(fmt.Sprintf("lock:vehicle:%d", vehicleID))).Err()
}

func (d *DB) DropCache(keys ...string) {
	if d.Redis == nil || len(keys) == 0 {
		return
	}
	prefixed := make([]string, len(keys))
	for i, key := range keys {
		prefixed[i] = d.RedisKey(key)
	}
	_ = d.Redis.Del(d.Ctx(), prefixed...).Err()
}
