package store

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// DB 是运行时数据入口。业务文档在 MongoDB，付款锁和短时状态在 Redis。
type DB struct {
	Client    *mongo.Client
	MDB       *mongo.Database
	Redis     *redis.Client
	KeyPrefix string
}

func (d *DB) RedisKey(key string) string {
	if d == nil || d.KeyPrefix == "" {
		return key
	}
	return d.KeyPrefix + ":" + key
}

// CheckOpenConfig 只检查服务连接配置是否齐全，不拨号。正式服务允许非本机地址。
func CheckOpenConfig(mongoURI, mongoDB, redisAddr string) error {
	if mongoURI == "" {
		return fmt.Errorf("缺少 EV_MONGO_URI")
	}
	if mongoDB == "" {
		return fmt.Errorf("缺少数据库名")
	}
	if redisAddr == "" {
		return fmt.Errorf("缺少 Redis 地址")
	}
	return nil
}

func Open(ctx context.Context, mongoURI, mongoDB, redisAddr, redisPassword string, redisDB int) (*DB, error) {
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	if err := CheckOpenConfig(mongoURI, mongoDB, redisAddr); err != nil {
		return nil, err
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr, Password: redisPassword, DB: redisDB,
	})
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = client.Disconnect(context.Background())
		_ = rdb.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &DB{Client: client, MDB: client.Database(mongoDB), Redis: rdb}, nil
}

func (d *DB) Close() {
	if d == nil {
		return
	}
	if d.Redis != nil {
		_ = d.Redis.Close()
	}
	if d.Client != nil {
		_ = d.Client.Disconnect(context.Background())
	}
}

func (d *DB) C(name string) *mongo.Collection {
	return d.MDB.Collection(name)
}

func (d *DB) Ctx() context.Context {
	return context.Background()
}

func (d *DB) NextID(coll string) (int64, error) {
	return d.NextIDCtx(d.Ctx(), coll)
}

// NextIDCtx 递增计数器。业务事务内取号仍走事务外的 NextID，失败时只留下编号空洞。
func (d *DB) NextIDCtx(ctx context.Context, coll string) (int64, error) {
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var out struct {
		Seq int64 `bson:"seq"`
	}
	err := d.C("counters").FindOneAndUpdate(ctx, bson.M{"_id": coll}, bson.M{"$inc": bson.M{"seq": int64(1)}}, opts).Decode(&out)
	return out.Seq, err
}

func (d *DB) EnsureSeq(coll string, min int64) error {
	return d.EnsureSeqCtx(d.Ctx(), coll, min)
}

func (d *DB) EnsureSeqCtx(ctx context.Context, coll string, min int64) error {
	_, err := d.C("counters").UpdateOne(ctx, bson.M{"_id": coll}, bson.M{"$max": bson.M{"seq": min}}, options.Update().SetUpsert(true))
	return err
}

func (d *DB) WithTxn(fn func(ctx mongo.SessionContext) error) error {
	return d.WithTxnCtx(context.Background(), fn)
}

func (d *DB) WithTxnCtx(ctx context.Context, fn func(ctx mongo.SessionContext) error) error {
	sess, err := d.Client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(context.Background())
	_, err = sess.WithTransaction(ctx, func(ctx mongo.SessionContext) (any, error) {
		return nil, fn(ctx)
	})
	return err
}
