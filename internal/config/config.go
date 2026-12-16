// Package config resolves application metadata and macOS storage paths.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// AppName is the product name shown in the window and menu bar.
	AppName = "KuiGo"
	// Version is the application version.
	Version = "0.1.0"
)

// Config holds the local storage locations.
type Config struct {
	// DataDir contains the SQLite database (and later backups/artifacts).
	DataDir string
	// LogDir contains app.log.
	LogDir string
	// DBPath is the SQLite database file.
	DBPath string
}

// Load builds the configuration from environment variables and macOS defaults.
//
//	KUIGO_DATA_DIR  overrides ~/Library/Application Support/KuiGo
//	KUIGO_LOG_DIR   overrides ~/Library/Logs/KuiGo
//	KUIGO_DB_PATH   overrides <data dir>/kuigo.db
func Load() (Config, error) {
	dataDir := os.Getenv("KUIGO_DATA_DIR")
	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return Config{}, fmt.Errorf("locate config directory: %w", err)
		}
		dataDir = filepath.Join(base, "KuiGo")
	}

	logDir := os.Getenv("KUIGO_LOG_DIR")
	if logDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Config{}, fmt.Errorf("locate home directory: %w", err)
		}
		logDir = filepath.Join(home, "Library", "Logs", "KuiGo")
	}

	cfg := Config{
		DataDir: dataDir,
		LogDir:  logDir,
		DBPath:  filepath.Join(dataDir, "kuigo.db"),
	}
	if dbPath := os.Getenv("KUIGO_DB_PATH"); dbPath != "" {
		cfg.DBPath = dbPath
	}
	return cfg, nil
}
