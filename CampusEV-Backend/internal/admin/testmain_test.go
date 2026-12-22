package admin

import (
	"os"
	"testing"
	"time"

	"campus-ev/internal/testdb"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("TZ", "Asia/Shanghai")
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		time.Local = loc
	}
	testdb.RequireLocalForMain()
	os.Exit(m.Run())
}
