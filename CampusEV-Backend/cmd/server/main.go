package main

import (
	"campus-ev/internal/admin"
	"campus-ev/internal/api"
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/config"
	"campus-ev/internal/db"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"context"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	loc := os.Getenv("TZ")
	if loc == "" {
		_ = os.Setenv("TZ", "Asia/Shanghai")
	}
	cfg := config.Load()

	database, err := OpenForServe(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	biz.StartWeatherSync(database)

	mux, err := AssembleMux(database, cfg)
	if err != nil {
		log.Fatal(err)
	}

	addr := ":" + cfg.Port
	log.Printf("CampusEV 后端监听 %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

// AssembleMux 组装与进程启动相同的路由，供测试复用。
func AssembleMux(database *store.DB, cfg config.Config) (*http.ServeMux, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		response.OK(w, "ok", "up")
	})

	uploads := http.StripPrefix("/uploads/", http.FileServer(http.Dir("uploads")))
	mux.Handle("/uploads/", uploads)
	mux.Handle("/dev-api/uploads/", http.StripPrefix("/dev-api/uploads/", http.FileServer(http.Dir("uploads"))))

	api.Register(mux, &api.API{DB: database, JWTSecret: cfg.JWTSecret})

	sessions := auth.NewAdminStore()
	adm, err := admin.New(database, sessions)
	if err != nil {
		return nil, err
	}
	adm.Register(mux)
	return mux, nil
}

// OpenForServe 只连接数据库并检查模式版本，不迁移、不播种、不改业务数据。
func OpenForServe(cfg config.Config) (*store.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	database, err := store.Open(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	cancel()
	if err != nil {
		return nil, err
	}
	if err := db.VerifyConnectedLocal(context.Background(), database); err != nil {
		database.Close()
		return nil, err
	}
	if prefix := os.Getenv("EV_REDIS_KEY_PREFIX"); prefix != "" {
		database.KeyPrefix = prefix
	}
	if err := db.RequireSchemaVersion(database); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}
