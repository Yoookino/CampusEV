package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"campus-ev/internal/config"
	"campus-ev/internal/db"
	"campus-ev/internal/localguard"
	"campus-ev/internal/store"
)

func main() {
	cfg := config.LoadDB()
	if cfg.MongoDB == "" {
		fmt.Fprintln(os.Stderr, "缺少 EV_MONGO_DB")
		os.Exit(1)
	}
	if err := localguard.RequireLocalTargets(cfg.MongoURI, cfg.RedisAddr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := localguard.AllowWrite(cfg.MongoURI, cfg.MongoDB, config.WriteAuthorized()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	database, err := store.Open(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer database.Close()
	if err := db.VerifyConnectedLocal(context.Background(), database); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := db.EnsureAdminPassword(database); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("管理员密码命令已执行")
}
