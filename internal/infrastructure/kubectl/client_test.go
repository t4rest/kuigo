package kubectl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

func fixture(t *testing.T) *Client {
	t.Helper()
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	t.Setenv("KUIGO_TEST_RECORD", "")
	client, err := New("")
	if err != nil || client.path != filepath.Join(dir, "kubectl") {
		t.Fatalf("fixture resolution: %v %v", client, err)
	}
	return client
}

func TestListAndInspect(t *testing.T) {
	ctx := t.Context()
	client := fixture(t)
	record := filepath.Join(t.TempDir(), "args")
	t.Setenv("KUIGO_TEST_RECORD", record)
	table, err := kubernetes.List(ctx, client, kubernetes.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Context != "local-demo" || table.Namespace != "demo" || len(table.Rows) != 2 {
		t.Fatalf("%+v", table)
	}
	first, second := table.Rows[0], table.Rows[1]
	if first.Name != "api-01" || first.Ready != 1 || first.Total != 1 || first.Created <= 0 ||
		second.Status != "CrashLoopBackOff" || second.Restarts != 3 {
		t.Fatalf("%+v", table.Rows)
	}
	details, err := kubernetes.Inspect(ctx, client, second.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if details.Row != second || details.Containers[0].Image != "worker-02:1.0" || !strings.Contains(details.YAML, "kind: Pod") || details.Node != "demo-node" {
		t.Fatalf("%+v", details)
	}
	args, err := os.ReadFile(record)
	const expected = `config current-context
config view --minify --context=local-demo -o jsonpath={.contexts[0].context.namespace}
get pods --context=local-demo -n demo -o json
get pods worker-02 --context=local-demo -n demo -o json
`
	if err != nil || string(args) != expected {
		t.Fatalf("%s: %v", args, err)
	}
	ref := first.Ref
	ref.UID = "old-id"
	if _, err := kubernetes.Inspect(ctx, client, ref); err == nil || !strings.Contains(err.Error(), "replaced") {
		t.Fatalf("replacement: %v", err)
	}
	ref.Name = "gone"
	if _, err := kubernetes.Inspect(ctx, client, ref); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("vanished: %v", err)
	}
	ref.Name = "--help"
	if _, err := kubernetes.Inspect(ctx, client, ref); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("bad selection: %v", err)
	}
}

func TestErrorsAndEmptyList(t *testing.T) {
	client := fixture(t)
	if _, err := New(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing configured CLI unexpectedly fell back to PATH")
	}
	for _, tc := range []struct{ ctx, ns, want string }{
		{"test", "empty", ""}, {"unknown", "demo", "context not found"}, {"test", "denied", "access denied"}, {"test", "broken", "invalid pod data"},
	} {
		t.Run(tc.ns, func(t *testing.T) {
			table, err := kubernetes.List(t.Context(), client, kubernetes.Scope{Context: tc.ctx, Namespace: tc.ns})
			if tc.want == "" {
				if err != nil || table.Rows == nil || len(table.Rows) != 0 || table.Context != tc.ctx || table.Namespace != tc.ns {
					t.Fatalf("%v %v", table, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private info") {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestCancelChildProcess(t *testing.T) {
	client := fixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := client.Get(ctx, kubernetes.Scope{Context: "test", Namespace: "slow"}, "")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 3*time.Second {
		t.Fatalf("cancellation: %v after %s", err, time.Since(started))
	}
}

func TestLimitedBuffer(t *testing.T) {
	b := limitedBuffer{limit: 4}
	n, err := b.Write([]byte("12345678"))
	if err != nil || !b.exceeded || n != 8 || b.buf.String() != "1234" {
		t.Fatalf("%v %v", b, err)
	}
}
