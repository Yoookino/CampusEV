package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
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

func randomLockToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

var unlockIfToken = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0
`)

// VehicleLock 用随机 token 做短互斥。释放时只删除 token 相同的键。
func (d *DB) VehicleLock(vehicleID int64, ttl time.Duration) (func(), bool) {
	if d == nil || d.Redis == nil {
		return func() {}, true
	}
	token := randomLockToken()
	key := d.RedisKey(fmt.Sprintf("lock:vehicle:%d", vehicleID))
	ok, err := d.Redis.SetNX(d.Ctx(), key, token, ttl).Result()
	if err != nil || !ok {
		return func() {}, false
	}
	return func() {
		_ = unlockIfToken.Run(d.Ctx(), d.Redis, []string{key}, token).Err()
	}, true
}

func (d *DB) ReleaseVehicleLock(vehicleID int64) {
	if d == nil || d.Redis == nil {
		return
	}
	_ = d.Redis.Del(d.Ctx(), d.RedisKey(fmt.Sprintf("lock:vehicle:%d", vehicleID))).Err()
}

func (d *DB) SaveSMS(phone, code string, ttl time.Duration) error {
	if d.Redis != nil {
		_ = d.Redis.Set(d.Ctx(), d.RedisKey("sms:"+phone), code, ttl).Err()
	}
	_, err := d.InsertAuto("ev_sms_code", "id", bson.M{
		"phone": phone, "code": code, "expire_time": time.Now().Add(ttl), "used": 0,
	})
	return err
}

func (d *DB) CheckSMS(phone, code string) bool {
	if d.Redis != nil {
		got, err := d.Redis.Get(d.Ctx(), d.RedisKey("sms:"+phone)).Result()
		if err == nil && got == code {
			_ = d.Redis.Del(d.Ctx(), d.RedisKey("sms:"+phone)).Err()
			_, _ = d.SetMany("ev_sms_code", bson.M{"phone": phone, "code": code, "used": 0}, bson.M{"used": 1})
			return true
		}
	}
	docs, err := d.Find("ev_sms_code", bson.M{"phone": phone, "code": code}, nil, 0, 20)
	if err != nil || len(docs) == 0 {
		return false
	}
	var doc map[string]any
	for i := len(docs) - 1; i >= 0; i-- {
		if Int64(docs[i], "used") == 0 {
			doc = docs[i]
			break
		}
	}
	if doc == nil {
		return false
	}
	exp, ok := TimeVal(doc, "expire_time")
	if !ok || time.Now().After(exp) {
		return false
	}
	_, _ = d.Set("ev_sms_code", bson.M{"id": Int64(doc, "id")}, bson.M{"used": 1})
	return true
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
