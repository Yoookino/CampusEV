package db

import (
	"campus-ev/internal/store"
	"fmt"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

func adminPasswordFromEnv() string {
	return strings.TrimSpace(os.Getenv("EV_ADMIN_PASSWORD"))
}

func seedAdminPassword() string {
	if pwd := adminPasswordFromEnv(); len([]rune(pwd)) >= 12 {
		return pwd
	}
	return "password"
}

func EnsureAdminPassword(database *store.DB) error {
	pwd := adminPasswordFromEnv()
	if pwd == "" {
		return nil
	}
	if len([]rune(pwd)) < 12 {
		return fmt.Errorf("EV_ADMIN_PASSWORD 至少 12 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	n, err := database.Set("ev_admin", bson.M{"username": "admin"}, bson.M{"password": string(hash)})
	if err != nil {
		return err
	}
	if n > 0 || database.Exists("ev_admin", bson.M{"username": "admin"}) {
		return nil
	}
	_, err = database.InsertAuto("ev_admin", "id", bson.M{
		"username": "admin", "password": string(hash), "nickname": "系统管理员", "create_time": time.Now(),
	})
	return err
}
