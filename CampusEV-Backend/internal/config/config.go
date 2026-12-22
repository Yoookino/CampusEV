package config

import (
	"bufio"
	"log"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port           string
	MongoURI       string
	MongoDB        string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	JWTSecret      string
	PayLockMinutes string
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if key == "EV_MIGRATE_AUTHORIZE" {
			continue
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func Load() Config {
	loadDotEnv(".env")
	port := os.Getenv("EV_PORT")
	if port == "" {
		port = "8088"
	}
	uri := os.Getenv("EV_MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017/?replicaSet=rs0"
	}
	dbName := os.Getenv("EV_MONGO_DB")
	if dbName == "" {
		dbName = "campus_ev"
	}
	redisAddr := os.Getenv("EV_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	redisDB, _ := strconv.Atoi(os.Getenv("EV_REDIS_DB"))
	secret := os.Getenv("EV_JWT_SECRET")
	if secret == "" {
		log.Fatal("缺少必需环境变量 EV_JWT_SECRET：请在 .env 中设置 JWT 密钥")
	}
	lockMin := os.Getenv("EV_PAY_LOCK_MINUTES")
	if lockMin == "" {
		lockMin = "30"
	}
	return Config{
		Port: port, MongoURI: uri, MongoDB: dbName,
		RedisAddr: redisAddr, RedisPassword: os.Getenv("EV_REDIS_PASSWORD"), RedisDB: redisDB,
		JWTSecret: secret, PayLockMinutes: lockMin,
	}
}
