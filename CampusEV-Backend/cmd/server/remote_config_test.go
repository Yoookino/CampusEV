package main

import (
	"os"
	"strings"
	"testing"

	"campus-ev/internal/store"
)

func TestServeConfigAcceptsRemoteAddress(t *testing.T) {
	mongoURI := "mongodb://203.0.113.10:27017/?replicaSet=rs0"
	redisAddr := "203.0.113.11:6379"
	if err := store.CheckOpenConfig(mongoURI, "campus_ev", redisAddr); err != nil {
		t.Fatalf("服务应接受非本机连接配置: %v", err)
	}
	cfg := serveCfg("campus_ev", mongoURI, redisAddr, 0)
	if cfg.MongoURI != mongoURI || cfg.RedisAddr != redisAddr {
		t.Fatal("服务配置应保留非本机地址")
	}
	for _, path := range []string{"main.go", "../../internal/store/db.go"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if strings.Contains(text, "localguard") || strings.Contains(text, "VerifyConnectedLocal") || strings.Contains(text, "LoopbackDialer") {
			t.Fatalf("%s 仍把正式服务限制在本机", path)
		}
	}
}
