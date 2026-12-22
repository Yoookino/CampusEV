package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"campus-ev/internal/config"
	"campus-ev/internal/db"
	"campus-ev/internal/localguard"
	"campus-ev/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: go run ./cmd/migrate <up|precheck|stamp|backup|restore|down> [backup-id|--confirm]")
		os.Exit(2)
	}
	cfg := config.LoadDB()
	if cfg.MongoDB == "" {
		fail(fmt.Errorf("缺少 EV_MONGO_DB"))
	}
	if err := localguard.RequireLocalTargets(cfg.MongoURI, cfg.RedisAddr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	database, err := store.Open(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer database.Close()
	if err := db.VerifyConnectedLocal(context.Background(), database); err != nil {
		fail(err)
	}

	opts := db.Options{
		MongoURI:   cfg.MongoURI,
		DBName:     cfg.MongoDB,
		Authorize:  config.WriteAuthorized(),
		BackupRoot: db.DefaultBackupRoot(),
	}
	cmd := os.Args[1]
	switch cmd {
	case "precheck":
		rep, err := db.Precheck(context.Background(), database)
		if err != nil {
			fail(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	case "up":
		if err := db.Up(context.Background(), database, opts); err != nil {
			fail(err)
		}
		fmt.Println("迁移完成，模式版本", db.RequiredSchemaVersion)
	case "stamp":
		if err := db.Stamp(database, opts); err != nil {
			fail(err)
		}
		fmt.Println("已登记模式版本 v6_schema，未改业务数据。后续版本请运行: go run ./cmd/migrate up")
	case "backup":
		if err := localguard.AllowWrite(cfg.MongoURI, cfg.MongoDB, config.WriteAuthorized()); err != nil {
			fail(err)
		}
		id, err := db.BackupCollections(context.Background(), database, nil, opts.BackupRoot, "manual")
		if err != nil {
			fail(err)
		}
		fmt.Println(id)
	case "restore":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("用法: go run ./cmd/migrate restore <backup-id>"))
		}
		if err := db.RestoreBackup(context.Background(), database, opts.BackupRoot, os.Args[2], opts); err != nil {
			fail(err)
		}
		fmt.Println("已从备份恢复", os.Args[2])
	case "down":
		if len(os.Args) >= 3 && os.Args[2] == "--confirm" {
			opts.ConfirmDown = true
		}
		if !opts.ConfirmDown {
			_, preview, err := db.DownPreview(context.Background(), database, opts)
			if err != nil {
				fail(err)
			}
			fmt.Print(preview)
			fail(fmt.Errorf("down 只能在停写期间使用。确认后执行: go run ./cmd/migrate down --confirm"))
		}
		if err := db.Down(context.Background(), database, opts); err != nil {
			fail(err)
		}
		fmt.Println("已回退到最近一次 up 的备份")
	default:
		fail(fmt.Errorf("未知命令 %s", cmd))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
