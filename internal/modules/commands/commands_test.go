package commands

import (
	"context"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

func TestParse(t *testing.T) {
	for _, input := range []string{"kubectl get pods --context test -n demo", "kubectl get pods --namespace=demo --context=test"} {
		scope, err := parse(input)
		if err != nil || scope.Context != "test" || scope.Namespace != "demo" {
			t.Fatalf("%s: %v %v", input, scope, err)
		}
	}
	for _, input := range []string{"", "kubectl delete pods", "kubectl get pods -n", "kubectl get pods -n test -n b", "kubectl get pods -n --help", "kubectl get pods -o yaml", "kubectl get pods | cat", "kubectl get pods --context=$(echo)", "kubectl get pods -n test;echo", "kubectl get pods -A"} {
		if _, err := parse(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

type fakeReader struct{}

func (fakeReader) Resolve(_ context.Context, scope kubernetes.Scope) (kubernetes.Scope, error) {
	return scope, nil
}
func (fakeReader) Get(ctx context.Context, scope kubernetes.Scope, name string) ([]byte, error) {
	if scope.Namespace == "slow" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []byte(`{"kind":"List","items":[]}`), nil
}

func TestLifecycle(t *testing.T) {
	results := make(chan Result, 8)
	svc := New(func(context.Context) (kubernetes.Reader, error) { return fakeReader{}, nil }, func(result Result) { results <- result })
	defer svc.Close()
	check := func(id, state string) {
		t.Helper()
		select {
		case event := <-results:
			if event.RunID != id || event.State != state || event.PaneID != "main" || event.Sequence != 1 || (event.Table != nil) != (state == "success") {
				t.Fatalf("event: %+v", event)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("missing event %s", id)
		}
	}
	const slow = "kubectl get pods --context test -n slow"
	if err := svc.Start("main", "a", slow); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start("main", "a", slow); err == nil {
		t.Fatal("duplicate ID accepted")
	}
	svc.Cancel("a")
	check("a", "cancelled")
	if err := svc.Start("main", "b", "kubectl get pods -n demo --context test"); err != nil {
		t.Fatal(err)
	}
	check("b", "success")
	if err := svc.Start("main", "c", "unsupported"); err != nil {
		t.Fatal(err)
	}
	check("c", "failed")
	if err := svc.Start("main", "d", slow); err != nil {
		t.Fatal(err)
	}
	svc.Close()
	check("d", "cancelled")
	if len(results) != 0 || len(svc.active) != 0 {
		t.Fatal("extra result or leaked worker")
	}
	if err := svc.Start("main", "e", slow); err == nil {
		t.Fatal("accepted command after shutdown")
	}
}
