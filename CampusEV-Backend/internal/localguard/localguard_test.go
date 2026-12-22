package localguard

import (
	"context"
	"testing"
)

func TestDialLoopbackRejectsRemote(t *testing.T) {
	if _, err := DialLoopback(context.Background(), "tcp", "203.0.113.8:27017"); err == nil {
		t.Fatal("非本机拨号应拒绝")
	}
}

func TestRequireLocalRejectsRemoteAndMixedHosts(t *testing.T) {
	if err := RequireLocalMongo("mongodb://203.0.113.8:27017"); err == nil {
		t.Fatal("非本机 Mongo 应失败")
	}
	if err := RequireLocalMongo("mongodb://127.0.0.1:27017,10.0.0.8:27017/?replicaSet=rs0"); err == nil {
		t.Fatal("混合主机应失败")
	}
	if err := RequireLocalRedis("10.0.0.8:6379"); err == nil {
		t.Fatal("非本机 Redis 应失败")
	}
	if err := RequireLocalTargets("mongodb://127.0.0.1:27017/?replicaSet=rs0", "127.0.0.1:6379"); err != nil {
		t.Fatal(err)
	}
}
