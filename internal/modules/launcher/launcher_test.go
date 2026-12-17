package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQueue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with spaces")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	q := &Queue{}
	if q.Add([]string{"kuigo", "get", "pods"}, dir) || q.Add([]string{"kuigo", Flag, "delete", "pods"}, dir) {
		t.Fatal("invalid invocation accepted")
	}
	if !q.Add([]string{"kuigo", Flag, "get", "pods"}, dir) {
		t.Fatal("missing cold launch")
	}
	items := q.Take()
	if len(items) != 1 || items[0].Input != "kubectl get pods" || items[0].Directory != dir {
		t.Fatal(items)
	}
	q.Add([]string{"kuigo", Flag, "get", "pods", "-l", "app in (api, demo)"}, dir)
	q.Add([]string{"kuigo", Flag, "get", "nodes"}, dir)
	items = q.Take()
	if len(items) != 2 || items[0].Input != "kubectl get pods -l 'app in (api, demo)'" || items[1].Input != "kubectl get nodes" || len(q.Take()) != 0 {
		t.Fatal(items)
	}
}
