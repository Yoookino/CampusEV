package store

import (
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
)

var smsFailpoint string

// SetSMSFailpoint 仅供测试在核销中途注入失败。空字符串表示关闭。
func SetSMSFailpoint(step string) {
	smsFailpoint = step
}

func hitSMSFailpoint(step string) error {
	if smsFailpoint == step {
		return fmt.Errorf("sms-fail:%s", step)
	}
	return nil
}

var smsCompareAndDelete = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0
`)

func (d *DB) consumeMongoSMS(phone, code string) bool {
	now := time.Now()
	res, err := d.C("ev_sms_code").UpdateOne(d.Ctx(), bson.M{
		"phone": phone, "code": code, "used": 0, "expire_time": bson.M{"$gt": now},
	}, bson.M{"$set": bson.M{"used": 1}})
	if err != nil {
		return false
	}
	return res.MatchedCount == 1
}

// CheckSMS 原子核销验证码。成功只以 Mongo 条件更新匹配数为准，Redis 命中不能单独算成功。
func (d *DB) CheckSMS(phone, code string) bool {
	if d == nil || phone == "" || code == "" {
		return false
	}
	if d.Redis != nil {
		key := d.RedisKey("sms:" + phone)
		got, err := d.Redis.Get(d.Ctx(), key).Result()
		if err == nil {
			if got != code {
				return false
			}
			_, _ = smsCompareAndDelete.Run(d.Ctx(), d.Redis, []string{key}, code).Result()
			if err := hitSMSFailpoint("after_redis"); err != nil {
				return false
			}
			return d.consumeMongoSMS(phone, code)
		}
		if err != redis.Nil {
			return d.consumeMongoSMS(phone, code)
		}
	}
	return d.consumeMongoSMS(phone, code)
}
