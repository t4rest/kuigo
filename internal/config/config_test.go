package config

import (
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("KUIGO_DATA_DIR", "")
	t.Setenv("KUIGO_LOG_DIR", "")
	t.Setenv("KUIGO_DB_PATH", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if filepath.Base(cfg.DataDir) != "KuiGo" {
		t.Fatalf("data dir = %q", cfg.DataDir)
	}
	if cfg.DBPath != filepath.Join(cfg.DataDir, "kuigo.db") {
		t.Fatalf("db path = %q", cfg.DBPath)
	}
	if filepath.Base(cfg.LogDir) != "KuiGo" {
		t.Fatalf("log dir = %q", cfg.LogDir)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("KUIGO_DATA_DIR", "/tmp/kuigo-data")
	t.Setenv("KUIGO_LOG_DIR", "/tmp/kuigo-logs")
	t.Setenv("KUIGO_DB_PATH", "/tmp/elsewhere/db.sqlite")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DataDir != "/tmp/kuigo-data" || cfg.LogDir != "/tmp/kuigo-logs" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.DBPath != "/tmp/elsewhere/db.sqlite" {
		t.Fatalf("db path = %q", cfg.DBPath)
	}
}
