package admin_test

import (
	"os"
	"testing"

	"campus-ev/internal/testdb"
)

func TestMain(m *testing.M) {
	testdb.RequireLocalForMain()
	os.Exit(m.Run())
}
