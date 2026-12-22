package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAuthorizedIgnoresDotEnvAndLooseValues(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("EV_MIGRATE_AUTHORIZE=1\nEV_MONGO_DB=campus_ev\n"), 0644); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EV_MIGRATE_AUTHORIZE", "")
	_ = os.Unsetenv("EV_MIGRATE_AUTHORIZE")
	cfg := LoadDB()
	if cfg.MongoDB != "campus_ev" {
		t.Fatalf("测试需要读到 .env 中的库名，得到 %s", cfg.MongoDB)
	}
	if WriteAuthorized() {
		t.Fatal("授权不能从 .env 继承")
	}
	t.Setenv("EV_MIGRATE_AUTHORIZE", "true")
	if WriteAuthorized() {
		t.Fatal("true 不能当作授权")
	}
	t.Setenv("EV_MIGRATE_AUTHORIZE", "1")
	if !WriteAuthorized() {
		t.Fatal("进程环境中的 1 应授权")
	}
}
