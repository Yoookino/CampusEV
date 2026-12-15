package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port      string
	DSN       string
	JWTSecret string
}

func Load() Config {
	port := os.Getenv("EV_PORT")
	if port == "" {
		port = "8088"
	}
	dsn := os.Getenv("EV_DSN")
	if dsn == "" {
		dsn = "ev_app:EvApp@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local&multiStatements=true"
	}
	secret := os.Getenv("EV_JWT_SECRET")
	if secret == "" {
		secret = "campus-ev-dev-jwt-secret-2026"
	}
	_ = strconv.Itoa(0) // keep strconv if extended
	return Config{Port: port, DSN: dsn, JWTSecret: secret}
}