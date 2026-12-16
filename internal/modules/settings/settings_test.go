package settings

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/t4rest/kuigo/internal/infrastructure/database"
)

func newService(t *testing.T, path string) (*Service, func()) {
	t.Helper()
	db, err := database.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return NewService(db), func() { db.Close() }
}

func TestDefaultsWhenNothingStored(t *testing.T) {
	svc, closeDB := newService(t, ":memory:")
	defer closeDB()

	got, err := svc.Get(context.Background())
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != Default() {
		t.Fatalf("settings = %+v, want %+v", got, Default())
	}
}

func TestUpdateAndGet(t *testing.T) {
	ctx := context.Background()
	svc, closeDB := newService(t, ":memory:")
	defer closeDB()

	updated, err := svc.Update(ctx, Settings{Theme: ThemeLight})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Theme != ThemeLight {
		t.Fatalf("theme = %q", updated.Theme)
	}

	got, err := svc.Get(ctx)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Theme != ThemeLight {
		t.Fatalf("stored theme = %q", got.Theme)
	}
}

func TestSettingsSurviveReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kuigo.db")

	svc, closeDB := newService(t, path)
	if _, err := svc.Update(ctx, Settings{Theme: ThemeLight, KubectlPath: "/tmp/kubectl"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	closeDB()

	reopened, closeAgain := newService(t, path)
	defer closeAgain()
	got, err := reopened.Get(ctx)
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.Theme != ThemeLight || got.KubectlPath != "/tmp/kubectl" {
		t.Fatalf("theme after reopen = %q, want light", got.Theme)
	}
}

func TestUpdateRejectsInvalidTheme(t *testing.T) {
	svc, closeDB := newService(t, ":memory:")
	defer closeDB()

	if _, err := svc.Update(context.Background(), Settings{Theme: "blue"}); !errors.Is(err, ErrInvalidTheme) {
		t.Fatalf("err = %v, want ErrInvalidTheme", err)
	}
	if _, err := svc.Update(context.Background(), Settings{}); !errors.Is(err, ErrInvalidTheme) {
		t.Fatalf("empty theme err = %v, want ErrInvalidTheme", err)
	}
}

func TestInvalidStoredValueFallsBackToDefault(t *testing.T) {
	ctx := context.Background()
	svc, closeDB := newService(t, ":memory:")
	defer closeDB()

	if _, err := svc.db.ExecContext(ctx, "INSERT INTO settings VALUES (?, ?, 0)", themeKey, "blue"); err != nil {
		t.Fatalf("seed invalid value: %v", err)
	}
	got, err := svc.Get(ctx)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Theme != Default().Theme {
		t.Fatalf("theme = %q, want default %q", got.Theme, Default().Theme)
	}
}
