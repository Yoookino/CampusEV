package main

import (
	"campus-ev/internal/admin"
	"campus-ev/internal/api"
	"campus-ev/internal/auth"
	"campus-ev/internal/biz"
	"campus-ev/internal/config"
	"campus-ev/internal/db"
	"campus-ev/internal/media"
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

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	database, err := store.Open(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	cancel()
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		log.Fatal("migrate:", err)
	}
	if err := media.EnsureSeedFiles(); err != nil {
		log.Fatal("media:", err)
	}
	if err := db.Seed(database); err != nil {
		log.Fatal("seed:", err)
	}
	if err := db.EnsureAdminPassword(database); err != nil {
		log.Fatal("admin password:", err)
	}
	biz.StartWeatherSync(database)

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
		log.Fatal(err)
	}
	adm.Register(mux)

	addr := ":" + cfg.Port
	log.Printf("CampusEV 后端监听 %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
