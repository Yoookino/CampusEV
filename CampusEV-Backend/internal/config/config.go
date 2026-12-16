package config

import (
	"bufio"
	"log"
	"os"
	"strings"
)

type Config struct {
	Port           string
	DSN            string
	MigrateDSN     string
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
	dsn := os.Getenv("EV_DSN")
	if dsn == "" {
		log.Fatal("缺少必需环境变量 EV_DSN：请在项目根目录配置 .env（可参考 .env.example）")
	}
	secret := os.Getenv("EV_JWT_SECRET")
	if secret == "" {
		log.Fatal("缺少必需环境变量 EV_JWT_SECRET：请在 .env 中设置 JWT 密钥")
	}
	migrate := os.Getenv("EV_MIGRATE_DSN")
	if migrate == "" {
		migrate = dsn
	}
	lockMin := os.Getenv("EV_PAY_LOCK_MINUTES")
	if lockMin == "" {
		lockMin = "30"
	}
	return Config{Port: port, DSN: dsn, MigrateDSN: migrate, JWTSecret: secret, PayLockMinutes: lockMin}
}