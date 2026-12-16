// Package settings persists the two local preferences as one atomic update.
package settings

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"time"
)

type Theme string

const (
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
	themeKey         = "theme"
	pathKey          = "kubectl_path"
)

type Settings struct {
	Theme       Theme  `json:"theme"`
	KubectlPath string `json:"kubectlPath"`
}

var ErrInvalidTheme = errors.New("theme must be light or dark")

func Default() Settings { return Settings{Theme: ThemeDark} }

type Service struct{ db *sql.DB }

func NewService(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) Get(ctx context.Context) (Settings, error) {
	result := Default()
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return Settings{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return Settings{}, err
		}
		switch key {
		case themeKey:
			if Theme(value) == ThemeLight || Theme(value) == ThemeDark {
				result.Theme = Theme(value)
			}
		case pathKey:
			result.KubectlPath = value
		}
	}
	return result, rows.Err()
}

func (s *Service) Update(ctx context.Context, in Settings) (Settings, error) {
	if in.Theme != ThemeLight && in.Theme != ThemeDark {
		return Settings{}, ErrInvalidTheme
	}
	in.KubectlPath = strings.TrimSpace(in.KubectlPath)
	if in.KubectlPath != "" && (!filepath.IsAbs(in.KubectlPath) || strings.ContainsAny(in.KubectlPath, "\x00\n\r")) {
		return Settings{}, errors.New("enter an absolute path to kubectl or leave it blank for automatic discovery")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key,value,updated_at) VALUES (?,?,?),(?,?,?)
 ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		themeKey, in.Theme, time.Now().Unix(), pathKey, in.KubectlPath, time.Now().Unix())
	if err != nil {
		return Settings{}, err
	}
	return in, nil
}
