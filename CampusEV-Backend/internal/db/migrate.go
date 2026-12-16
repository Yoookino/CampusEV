package db

import (
	"campus-ev/migrations"
	"database/sql"
	"strings"
)

// 需要 DSN 含 multiStatements=true 时一次性执行；否则自动逐条回退。

func Migrate(db *sql.DB) error {
	schemaSQL := strings.TrimSpace(migrations.SchemaSQL)
	if _, err := db.Exec(schemaSQL); err != nil {
		// 兼容未开启 multiStatements 的 DSN：逐条执行
		parts := strings.Split(schemaSQL, ";")
		for _, p := range parts {
			stmt := strings.TrimSpace(p)
			if stmt == "" || strings.HasPrefix(stmt, "--") {
				continue
			}
			if _, err2 := db.Exec(stmt); err2 != nil {
				return err2
			}
		}
	}
	return EnsureV5(db)
}