package config

import (
	"os"
	"strconv"
)

// DBConfig 只包含数据库命令需要的连接信息，不要求 JWT。
type DBConfig struct {
	MongoURI      string
	MongoDB       string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
}

// LoadDB 读取数据库连接。命令行工具使用，不加载业务 JWT。
func LoadDB() DBConfig {
	loadDotEnv(".env")
	uri := os.Getenv("EV_MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017/?replicaSet=rs0"
	}
	dbName := os.Getenv("EV_MONGO_DB")
	if dbName == "" {
		dbName = ""
	}
	redisAddr := os.Getenv("EV_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	redisDB, _ := strconv.Atoi(os.Getenv("EV_REDIS_DB"))
	return DBConfig{
		MongoURI: uri, MongoDB: dbName,
		RedisAddr: redisAddr, RedisPassword: os.Getenv("EV_REDIS_PASSWORD"), RedisDB: redisDB,
	}
}

// WriteAuthorized 表示操作者在进程环境中显式授权。不接受 .env 继承，也不接受 true/yes。
func WriteAuthorized() bool {
	return os.Getenv("EV_MIGRATE_AUTHORIZE") == "1"
}
