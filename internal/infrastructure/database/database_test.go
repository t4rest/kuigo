package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrateIsRepeatable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "kuigo.db")

	for run := 1; run <= 2; run++ {
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("open %d: %v", run, err)
		}
		version, err := CurrentVersion(ctx, db)
		if err != nil {
			t.Fatalf("version %d: %v", run, err)
		}
		if version != 1 {
			t.Fatalf("run %d: schema version = %d, want 1", run, version)
		}
		var table string
		if err := db.QueryRowContext(ctx,
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'settings'`).Scan(&table); err != nil {
			t.Fatalf("settings table missing on run %d: %v", run, err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("close %d: %v", run, err)
		}
	}
}

func TestConnectionPragmas(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	for name, want := range map[string]string{
		"busy_timeout": "5000",
		"foreign_keys": "1",
	} {
		var got string
		if err := db.QueryRowContext(ctx, "PRAGMA "+name).Scan(&got); err != nil {
			t.Fatalf("pragma %s: %v", name, err)
		}
		if got != want {
			t.Fatalf("pragma %s = %s, want %s", name, got, want)
		}
	}
}
