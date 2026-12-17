package commands

import (
	"context"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

func parseInput(input string) (kubernetes.Query, error) {
	args, err := words(input)
	if err != nil {
		return kubernetes.Query{}, err
	}
	return parse(args, kubernetes.Scope{})
}

func TestParse(t *testing.T) {
	for _, input := range []string{"kubectl get pods --context test -n demo", "kubectl get pods --namespace=demo --context=test"} {
		scope, err := parseInput(input)
		if err != nil || scope.Context != "test" || scope.Namespace != "demo" {
			t.Fatalf("%s: %v %v", input, scope, err)
		}
	}
	for _, input := range []string{"", "kubectl delete pods", "kubectl get pods -n", "kubectl get pods -n test -n b", "kubectl get pods -n --help", "kubectl get pods -o name", "kubectl get pods | cat", "kubectl get pods --context=$(echo)", "kubectl get pods -n test;echo", "kubectl get pods -A -n demo"} {
		if _, err := parseInput(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

type fakeReader struct{ kubernetes.LiveReader }

func (fakeReader) Contexts(context.Context, string) ([]string, error) { return nil, nil }
func (fakeReader) Resolve(_ context.Context, scope kubernetes.Query) (kubernetes.Query, error) {
	return scope, nil
}
func (fakeReader) Get(ctx context.Context, scope kubernetes.Query) ([]byte, error) {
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
	if err := svc.Start("main", "a", slow, kubernetes.Scope{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start("main", "a", slow, kubernetes.Scope{}); err == nil {
		t.Fatal("duplicate ID accepted")
	}
	svc.Cancel("main", "a")
	check("a", "cancelled")
	if err := svc.Start("main", "b", "kubectl get pods -n demo --context test", kubernetes.Scope{}); err != nil {
		t.Fatal(err)
	}
	check("b", "success")
	if err := svc.Start("main", "c", "unsupported", kubernetes.Scope{}); err != nil {
		t.Fatal(err)
	}
	check("c", "failed")
	if err := svc.Start("main", "d", slow, kubernetes.Scope{}); err != nil {
		t.Fatal(err)
	}
	svc.Close()
	check("d", "cancelled")
	if len(results) != 0 || len(svc.active) != 0 {
		t.Fatal("extra result or leaked worker")
	}
	if err := svc.Start("main", "e", slow, kubernetes.Scope{}); err == nil {
		t.Fatal("accepted command after shutdown")
	}
}

func TestReadOnlyGrammar(t *testing.T) {
	defaults := kubernetes.Scope{Context: "lab", Namespace: "demo", Directory: "/tmp"}
	cases := []struct{ input, resource, name, context, namespace, selector, format string }{
		{"k get deploy", "deployments", "", "lab", "demo", "", ""},
		{"kubectl get service/api --namespace=prod -o yaml", "services", "api", "lab", "prod", "", "yaml"},
		{"k --context second get po api-01 -o=json", "pods", "api-01", "second", "", "", "json"},
		{"k get pods -A -l 'app in (api, web)'", "pods", "", "lab", "*", "app in (api, web)", ""},
		{"k get pods --all-namespaces --selector=app=api", "pods", "", "lab", "*", "app=api", ""},
		{"k get ns", "namespaces", "", "lab", "", "", ""},
		{"k get node demo-node", "nodes", "demo-node", "lab", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			args, err := words(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parse(args, defaults)
			want := kubernetes.Query{Scope: kubernetes.Scope{Context: tc.context, Namespace: tc.namespace, Directory: "/tmp"}, Resource: tc.resource, Name: tc.name, Selector: tc.selector, Format: tc.format}
			if err != nil || got != want {
				t.Fatalf("got %+v, %v, want %+v", got, err, want)
			}
		})
	}
	for _, bad := range []string{"k get secrets", "k get pods -A api", "k get pods -l app=a api", "k get pods -o json -o yaml", "k get pods/", "k get po --raw=/", "k get pods -l 'oops", "k get ns -l a;b", "k get nodes --kubeconfig=foo", "k get pods --watch -o yaml", "k get pods\nget pods", "k get pods/a b"} {
		if _, err := parseInput(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCancelOnlyOwningPane(t *testing.T) {
	results := make(chan Result, 2)
	svc := New(func(context.Context) (kubernetes.Reader, error) { return fakeReader{}, nil }, func(result Result) { results <- result })
	defer svc.Close()
	for _, id := range []string{"left", "right"} {
		err := svc.Start(id, "same", "k get pods", kubernetes.Scope{Context: "lab", Namespace: "slow"})
		if err != nil {
			t.Fatal(err)
		}
	}
	svc.Cancel("left", "same")
	select {
	case result := <-results:
		if result.PaneID != "left" || result.State != "cancelled" {
			t.Fatalf("%+v", result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing cancellation")
	}
	svc.mu.Lock()
	active := svc.active[key{"right", "same"}] != nil
	svc.mu.Unlock()
	if !active {
		t.Fatal("other pane was cancelled")
	}
	svc.Close()
	if result := <-results; result.PaneID != "right" || result.State != "cancelled" {
		t.Fatalf("%+v", result)
	}
}

func TestStreamGrammar(t *testing.T) {
	for _, input := range []string{"k get po -w -A -l app=api", "kubectl get pod/web --watch -n demo", "k logs -f web -c api --tail=10", "kubectl logs pod/web --previous --container=api"} {
		q, err := parseInput(input)
		if err != nil || (!q.Watch && q.Logs == nil) {
			t.Errorf("%s: %+v %v", input, q, err)
		}
	}
	for _, input := range []string{"k logs web -p -f", "k logs web -A", "k logs web -c --help", "k logs web --tail=0", "k get pods -p", "k get pods -w -w", "k get nodes -w", "k get pods -w --raw=/", "k logs ../other", "k logs web -w"} {
		if _, err := parseInput(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestLaunchRoundTrip(t *testing.T) {
	for _, args := range [][]string{{"get", "pods", "-l", "app in (api, demo)"}, {"get", "pods", "--context", "developer's \"test\" cluster"}} {
		input, err := LaunchInput(args)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := words(input)
		if err != nil || len(parsed) != len(args)+1 {
			t.Fatalf("%q %v", input, err)
		}
		for i, want := range args {
			if parsed[i+1] != want {
				t.Fatalf("lost argv boundary %q %q", parsed, args)
			}
		}
	}
}
