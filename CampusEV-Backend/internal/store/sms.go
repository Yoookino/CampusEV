package store

import (
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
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
				// Redis 可能仍是重发前的旧码。核销以 Mongo 当前未用码为准。
				return d.consumeMongoSMS(phone, code)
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

func (d *DB) bumpSMSPhone(ctx mongo.SessionContext, phone, code string) error {
	_, err := d.C("ev_sms_phone").UpdateOne(ctx, bson.M{"_id": phone}, bson.M{
		"$setOnInsert": bson.M{"_id": phone, "gen": int64(0)},
	}, options.Update().SetUpsert(true))
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return err
	}
	for attempt := 0; attempt < 8; attempt++ {
		var st bson.M
		if err := d.C("ev_sms_phone").FindOne(ctx, bson.M{"_id": phone}).Decode(&st); err != nil {
			return err
		}
		gen := Int64(st, "gen")
		res, err := d.C("ev_sms_phone").UpdateOne(ctx, bson.M{"_id": phone, "gen": gen}, bson.M{
			"$inc": bson.M{"gen": 1},
			"$set": bson.M{"code": code, "update_time": time.Now()},
		})
		if err != nil {
			return err
		}
		if res.MatchedCount == 1 {
			return nil
		}
	}
	return fmt.Errorf("验证码重发冲突，请重试")
}

// SaveSMS 在同一事务里按手机号状态文档条件更新，作废旧码并写入新码。
func (d *DB) SaveSMS(phone, code string, ttl time.Duration) error {
	if d == nil || phone == "" || code == "" {
		return fmt.Errorf("验证码参数无效")
	}
	err := d.WithTxn(func(ctx mongo.SessionContext) error {
		if err := d.bumpSMSPhone(ctx, phone, code); err != nil {
			return err
		}
		if _, err := d.C("ev_sms_code").UpdateMany(ctx, bson.M{"phone": phone, "used": 0}, bson.M{"$set": bson.M{"used": 1}}); err != nil {
			return err
		}
		id, err := d.NextID("ev_sms_code")
		if err != nil {
			return err
		}
		_, err = d.C("ev_sms_code").InsertOne(ctx, bson.M{
			"_id": id, "id": id, "phone": phone, "code": code,
			"expire_time": time.Now().Add(ttl), "used": 0,
		})
		return err
	})
	if err != nil {
		return err
	}
	if d.Redis != nil {
		live, ferr := d.FindOne("ev_sms_code", bson.M{"phone": phone, "used": 0})
		if ferr == nil {
			if cur := Str(live, "code"); cur != "" {
				_ = d.Redis.Set(d.Ctx(), d.RedisKey("sms:"+phone), cur, ttl).Err()
			}
		}
	}
	return nil
}
