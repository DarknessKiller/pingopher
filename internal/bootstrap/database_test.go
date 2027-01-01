package bootstrap_test

import (
	"bytes"
	"log"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DarknessKiller/pingopher/internal/bootstrap"
	"github.com/DarknessKiller/pingopher/internal/config"
)

func TestSQLiteDebugLogOmitsParameterValues(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })

	db := bootstrap.InitiateSQLiteDatabase(&config.Config{SQLitePath: filepath.Join(t.TempDir(), "test.db")})
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	})

	const marker = "synthetic-webhook-token"
	if err := db.Debug().WithContext(t.Context()).Exec("SELECT ?", marker).Error; err != nil {
		t.Fatal(err)
	}
	got := output.String()
	if !strings.Contains(got, "SELECT ?") || strings.Contains(got, marker) {
		t.Errorf("got %q, want SQL with a placeholder and no parameter value", got)
	}
}

func TestSQLiteDSNPragmas(t *testing.T) {
	got := bootstrap.SQLiteDSN("pingopher.db")
	want := "pingopher.db?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if bootstrap.SQLiteDSN("file:x?y") != "file:x?y&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)" {
		t.Error("existing query separator must survive")
	}
}
