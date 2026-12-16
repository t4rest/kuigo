// Package sessions resolves pane-local paths without changing process state.
package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func Directory(current, path string) (string, error) {
	if current == "" || path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("cannot resolve home directory")
		}
		if current == "" {
			current = home
		}
		if path == "~" || strings.HasPrefix(path, "~/") {
			path = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(path, "~"), "/"))
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(current, path)
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() || !filepath.IsAbs(path) {
		return "", errors.New("directory is missing or inaccessible")
	}
	return path, nil
}
