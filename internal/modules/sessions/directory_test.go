package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoryIsPaneLocal(t *testing.T) {
	before, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	sub := filepath.Join(home, "two words")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ from, path, want string }{
		{"", "", home}, {home, "two words", sub}, {sub, "..", home}, {home, "~/two words", sub}, {sub, "~", home},
	} {
		got, err := Directory(item.from, item.path)
		if err != nil || got != item.want {
			t.Fatalf("%+v: %q %v", item, got, err)
		}
	}
	if _, err := Directory(home, "missing"); err == nil {
		t.Fatal("accepted missing path")
	}
	after, err := os.Getwd()
	if err != nil || after != before {
		t.Fatal("changed process directory")
	}
}
