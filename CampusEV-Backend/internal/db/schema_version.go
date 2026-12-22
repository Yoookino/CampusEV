package db

import (
	"fmt"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

// RequiredSchemaVersion 是当前程序启动所需的模式版本。后续迁移版本完成后应更新此常量。
const RequiredSchemaVersion = RealnameUniqueVersionID

const (
	schemaVersionKey = "schema_version"
	migrationColl    = "ev_schema_migration"
	anomalyColl      = "ev_migrate_anomaly"
	legacyPrefix     = "legacy_ev_"
)

// CurrentSchemaVersion 读取已登记的模式版本。集合或标记不存在时返回空字符串。
func CurrentSchemaVersion(database *store.DB) (string, error) {
	doc, err := database.FindOne("ev_schema_flag", bson.M{"k": schemaVersionKey})
	if err == store.ErrNoDocuments {
		return "", nil
	}
	if err != nil {
		// 空库可能还没有该集合。
		names, listErr := database.MDB.ListCollectionNames(database.Ctx(), bson.M{"name": "ev_schema_flag"})
		if listErr != nil {
			return "", err
		}
		if len(names) == 0 {
			return "", nil
		}
		return "", err
	}
	return store.Str(doc, "v"), nil
}

// RequireSchemaVersion 在版本不足时返回应执行的命令说明。
func RequireSchemaVersion(database *store.DB) error {
	st, err := loadControlState(database)
	if err != nil {
		return err
	}
	if !controlIdle(st) {
		return fmt.Errorf("当前状态为 %s，拒绝启动。迁移未完成请重试 up 或 down，恢复未完成请用同一备份重试 restore", st.Status)
	}
	n, err := persistedAnomalyCount(database, "")
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("仍有 %d 条未决迁移异常，拒绝启动", n)
	}
	got, err := CurrentSchemaVersion(database)
	if err != nil {
		return err
	}
	if got == RequiredSchemaVersion {
		if err := RequireSettledMoneyTypes(database); err != nil {
			return err
		}
		return nil
	}
	if got == "" {
		return fmt.Errorf("模式版本不足（当前未登记，需要 %s）。空库请运行: go run ./cmd/migrate up && go run ./cmd/seed 。已完成 V6 的现有库请先 stamp，再运行: go run ./cmd/migrate up", RequiredSchemaVersion)
	}
	return fmt.Errorf("模式版本不足（当前 %s，需要 %s）。请运行: go run ./cmd/migrate up", got, RequiredSchemaVersion)
}

func writeSchemaVersion(database *store.DB, version string) error {
	return writeFlag(database, schemaVersionKey, version)
}
