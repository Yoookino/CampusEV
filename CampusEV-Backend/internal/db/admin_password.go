package db

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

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

// EnsureAdminPassword writes EV_ADMIN_PASSWORD into ev_admin when the variable is set.
// An empty variable leaves the stored hash unchanged, so local demo installs keep working.
func EnsureAdminPassword(database *sql.DB) error {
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
	res, err := database.Exec(`UPDATE ev_admin SET password=? WHERE username=?`, string(hash), "admin")
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var exists int
	if err := database.QueryRow(`SELECT COUNT(*) FROM ev_admin WHERE username=?`, "admin").Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	_, err = database.Exec(`INSERT INTO ev_admin (username,password,nickname,create_time) VALUES (?,?,?,?)`,
		"admin", string(hash), "系统管理员", time.Now())
	return err
}
