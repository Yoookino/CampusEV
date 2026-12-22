package testdb

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"campus-ev/internal/localguard"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

const (
	DefaultMongoURI  = "mongodb://127.0.0.1:27017/?replicaSet=rs0"
	DefaultRedisAddr = "127.0.0.1:6379"
)

// Env 返回测试专用连接。不读取仓库 .env，避免误连真实库。
func Env() (mongoURI, redisAddr string, redisDB int) {
	mongoURI = strings.TrimSpace(os.Getenv("EV_TEST_MONGO_URI"))
	if mongoURI == "" {
		mongoURI = DefaultMongoURI
	}
	redisAddr = strings.TrimSpace(os.Getenv("EV_TEST_REDIS_ADDR"))
	if redisAddr == "" {
		redisAddr = DefaultRedisAddr
	}
	return mongoURI, redisAddr, 15
}

// RequireLocal 在测试启动时检查地址。非本机立即失败，不跳过。
func RequireLocal(t *testing.T) (mongoURI, redisAddr string, redisDB int) {
	t.Helper()
	mongoURI, redisAddr, redisDB = Env()
	if err := localguard.RequireLocalTargets(mongoURI, redisAddr); err != nil {
		t.Fatalf("集成测试只允许连接本机: %v", err)
	}
	return mongoURI, redisAddr, redisDB
}

// RequireLocalForMain 供 TestMain 使用。地址非本机或本地服务不可用时以非零退出，不跳过。
func RequireLocalForMain() {
	mongoURI, redisAddr, redisDB := Env()
	if err := localguard.RequireLocalTargets(mongoURI, redisAddr); err != nil {
		panic("集成测试只允许连接本机: " + err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := store.Open(ctx, mongoURI, "campus_ev_it_probe", redisAddr, "", redisDB)
	if err != nil {
		panic("本地副本集或 Redis 不可用，请先运行 database/testdata/start-local.sh: " + err.Error())
	}
	if err := RequireReplicaSetLocal(ctx, db); err != nil {
		db.Close()
		panic(err.Error())
	}
	db.Close()
}

// RequireReplicaSetLocal 要求当前部署是副本集，且成员都在本机。standalone 不能当成可事务环境。
func RequireReplicaSetLocal(ctx context.Context, db *store.DB) error {
	var hello bsonHello
	if err := db.Client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return err
	}
	if hello.SetName == "" {
		return fmt.Errorf("本地 MongoDB 不是副本集，拒绝降级为无事务模式")
	}
	hosts := append([]string{}, hello.Hosts...)
	hosts = append(hosts, hello.Passives...)
	hosts = append(hosts, hello.Arbiters...)
	if hello.Me != "" {
		hosts = append(hosts, hello.Me)
	}
	if hello.Primary != "" {
		hosts = append(hosts, hello.Primary)
	}
	return localguard.CheckDiscoveredHosts(hosts)
}

type bsonHello struct {
	SetName  string   `bson:"setName"`
	Hosts    []string `bson:"hosts"`
	Passives []string `bson:"passives"`
	Arbiters []string `bson:"arbiters"`
	Me       string   `bson:"me"`
	Primary  string   `bson:"primary"`
}

// Open 打开独立测试库。测试结束时丢弃该库并关闭连接。本地服务不可用时失败，不跳过。
func Open(t *testing.T) *store.DB {
	t.Helper()
	mongoURI, redisAddr, redisDB := RequireLocal(t)
	name := uniqueDBName(t.Name())
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	db, err := store.Open(ctx, mongoURI, name, redisAddr, "", redisDB)
	if err != nil {
		t.Fatalf("连接本地副本集或 Redis 失败（请先运行 database/testdata/start-local.sh）: %v", err)
	}
	if err := RequireReplicaSetLocal(ctx, db); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.KeyPrefix = name
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer dropCancel()
		_ = db.MDB.Drop(dropCtx)
		clearPrefixedRedis(dropCtx, db)
		db.Close()
	})
	return db
}

func clearPrefixedRedis(ctx context.Context, db *store.DB) {
	if db == nil || db.Redis == nil || db.KeyPrefix == "" {
		return
	}
	var cursor uint64
	pattern := db.KeyPrefix + ":*"
	for {
		keys, next, err := db.Redis.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = db.Redis.Del(ctx, keys...).Err()
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

func uniqueDBName(testName string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, testName)
	if len(safe) > 40 {
		safe = safe[:40]
	}
	return fmt.Sprintf("campus_ev_it_%s_%d", safe, time.Now().UnixNano()%1_000_000_000)
}
