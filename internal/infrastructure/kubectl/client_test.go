package kubectl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/commands"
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
	table, err := kubernetes.List(ctx, client, kubernetes.Query{Resource: "pods"})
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
		{"test", "empty", ""}, {"unknown", "demo", "context not found"}, {"test", "denied", "access denied"}, {"test", "broken", "invalid resource data"},
	} {
		t.Run(tc.ns, func(t *testing.T) {
			table, err := kubernetes.List(t.Context(), client, kubernetes.Query{Resource: "pods", Scope: kubernetes.Scope{Context: tc.ctx, Namespace: tc.ns}})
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
	_, err := client.Get(ctx, kubernetes.Query{Resource: "pods", Scope: kubernetes.Scope{Context: "test", Namespace: "slow"}})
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

func TestResourcesAndScopes(t *testing.T) {
	client := fixture(t)
	record := filepath.Join(t.TempDir(), "args")
	t.Setenv("KUIGO_TEST_RECORD", record)
	ctx := t.Context()
	contexts, err := client.Contexts(ctx, "")
	if err != nil || strings.Join(contexts, ",") != "local-demo,minikube" {
		t.Fatalf("%v, %v", contexts, err)
	}
	for _, tc := range []struct {
		resource string
		check    func(kubernetes.Row) bool
	}{
		{"nodes", func(r kubernetes.Row) bool { return r.Status == "Ready" && r.Version == "v1.36.1" && r.Namespace == "" }},
		{"namespaces", func(r kubernetes.Row) bool { return r.Status == "Active" && r.Namespace == "" }},
		{"deployments", func(r kubernetes.Row) bool { return r.Ready == 2 && r.Total == 3 && r.Available == 2 && r.Updated == 3 }},
		{"services", func(r kubernetes.Row) bool {
			return r.IP == "10.96.0.24" && r.Type == "ClusterIP" && r.Ports == "443/TCP"
		}},
	} {
		t.Run(tc.resource, func(t *testing.T) {
			query := kubernetes.Query{Resource: tc.resource, Scope: kubernetes.Scope{Context: "minikube", Namespace: "demo"}}
			table, err := kubernetes.List(ctx, client, query)
			if err != nil || len(table.Rows) == 0 || !tc.check(table.Rows[0]) {
				t.Fatalf("list %+v %v", table, err)
			}
			details, err := kubernetes.Inspect(ctx, client, table.Rows[0].Ref)
			if err != nil || details.Row != table.Rows[0] || !strings.Contains(details.YAML, "kind: ") {
				t.Fatalf("details %+v %v", details, err)
			}
		})
	}
	query := kubernetes.Query{Resource: "pods", Selector: "app=api", Scope: kubernetes.Scope{Context: "local-demo", Namespace: "*"}}
	table, err := kubernetes.List(ctx, client, query)
	if err != nil || len(table.Rows) != 2 {
		t.Fatalf("list: %+v %v", table, err)
	}
	a, b := table.Rows[0], table.Rows[1]
	if a.Name != b.Name || a.Namespace != "demo" || b.Namespace != "staging" || a.UID == b.UID {
		t.Fatalf("bad identity: %+v", table)
	}
	details, err := kubernetes.Inspect(ctx, client, b.Ref)
	if err != nil || details.Row != b || !strings.Contains(details.YAML, "namespace: staging") {
		t.Fatalf("%+v %v", details, err)
	}
	args, err := os.ReadFile(record)
	if err != nil || !strings.Contains(string(args), "get pods --context=local-demo -A --selector=app=api -o json") || !strings.Contains(string(args), "get pods api-01 --context=local-demo -n staging -o json") {
		t.Fatalf("arguments: %s %v", args, err)
	}
	for _, line := range strings.Split(string(args), "\n") {
		if (strings.HasPrefix(line, "get namespaces") || strings.HasPrefix(line, "get nodes")) && strings.Contains(line, " -n ") {
			t.Errorf("cluster query used namespace: %s", line)
		}
		if strings.HasPrefix(line, "config ") && line != "config get-contexts -o name" {
			t.Errorf("unexpected config command %s", line)
		}
	}
}

func TestFormattedNamedLookup(t *testing.T) {
	client := fixture(t)
	for format, fragment := range map[string]string{"json": "\"kind\": \"Service\"", "yaml": "kind: Service"} {
		q := kubernetes.Query{Scope: kubernetes.Scope{Context: "test", Namespace: "demo"}, Resource: "services", Name: "api", Format: format}
		table, err := kubernetes.List(t.Context(), client, q)
		if err != nil || len(table.Rows) != 0 || table.Format != format || !strings.Contains(table.Output, fragment) {
			t.Fatalf("%+v %v", table, err)
		}
	}
}

func TestFixtureStreamsAndShutdown(t *testing.T) {
	client := fixture(t)
	results := make(chan commands.Result, 32)
	service := commands.New(func(context.Context) (kubernetes.Reader, error) { return client, nil }, func(r commands.Result) { results <- r })
	defer service.Close()
	next := func() commands.Result {
		t.Helper()
		select {
		case r := <-results:
			if r.State == "failed" {
				t.Fatalf("stream failed: %+v", r)
			}
			return r
		case <-time.After(6 * time.Second):
			t.Fatal("missing result")
		}
		return commands.Result{}
	}
	if err := service.Start("pane", "watch", "k get pods -w -l app=api", kubernetes.Scope{}); err != nil {
		t.Fatal(err)
	}
	initial := next()
	if initial.State != "watching" || len(initial.Table.Rows) != 1 {
		t.Fatalf("initial %+v", initial)
	}
	update := next()
	if update.Sequence != 2 || update.Table.Rows[0].Restarts != 1 || initial.Table.Rows[0].Restarts != 0 {
		t.Fatalf("watch %+v", update)
	}
	service.Cancel("pane", "watch")
	if next().State != "cancelled" {
		t.Fatal("watch did not cancel")
	}
	ref := initial.Table.Rows[0].Ref
	events, err := service.ListEvents(t.Context(), ref)
	if err != nil || len(events) != 1 {
		t.Fatalf("events %v %v", events, err)
	}
	if err := service.StartLogs("pane", "logs", ref, kubernetes.LogOptions{Follow: true, Container: "main"}); err != nil {
		t.Fatal(err)
	}
	for !strings.Contains(next().Text, "api-01/main started") {
	}
	done := make(chan struct{})
	go func() { service.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown is blocked by a log worker")
	}
	var last commands.Result
	for len(results) > 0 {
		last = next()
	}
	if last.State != "cancelled" || last.RunID != "logs" || last.Text == "" {
		t.Fatalf("last %+v", last)
	}
}
