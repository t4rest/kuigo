package kubectl

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

// TestLocalCLI exercises real kubectl discovery, config resolution and JSON
// printing using only an in-process API server and a disposable kubeconfig.
func TestLocalCLI(t *testing.T) {
	path := os.Getenv("KUIGO_TEST_KUBECTL")
	if path == "" {
		t.Skip("set KUIGO_TEST_KUBECTL to a local kubectl executable")
	}
	client, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	const pod = `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"web","namespace":"demo","uid":"123"},"spec":{"containers":[{"name":"ui","image":"web:1"}]},"status":{"phase":"Running"}}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api":
			fmt.Fprint(w, `{"kind":"APIVersions","versions":["v1"]}`)
		case "/apis":
			fmt.Fprint(w, `{"kind":"APIGroupList","groups":[]}`)
		case "/api/v1":
			fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"v1","resources":[{"name":"pods","singularName":"pod","namespaced":true,"kind":"Pod","verbs":["list","get"]}]}`)
		case "/api/v1/pods":
			if r.URL.Query().Get("labelSelector") != "app=api" {
				t.Errorf("selector missing: %s", r.URL)
			}
			staging := strings.NewReplacer("demo", "staging", "123", "456").Replace(pod)
			fmt.Fprint(w, `{"kind":"PodList","apiVersion":"v1","items":[`+pod+","+staging+`]}`)
		case "/api/v1/namespaces/staging/pods/web":
			fmt.Fprint(w, strings.NewReplacer("demo", "staging", "123", "456").Replace(pod))
		case "/api/v1/namespaces/demo/pods":
			if r.URL.Query().Get("watch") == "true" {
				if r.URL.Query().Get("resourceVersion") != "42" || r.URL.Query().Get("labelSelector") != "app=api" {
					t.Errorf("wrong watch query: %s", r.URL)
				}
				fmt.Fprintln(w, `{"type":"DELETED","object":`+pod+`}`)
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			fmt.Fprint(w, `{"kind":"PodList","apiVersion":"v1","metadata":{"resourceVersion":"42"},"items":[`+pod+`]}`)
		case "/api/v1/namespaces/demo/events":
			if r.URL.Query().Get("fieldSelector") != "involvedObject.uid=123" {
				t.Errorf("unexpected event query %s", r.URL)
			}
			fmt.Fprint(w, `{"kind":"EventList","items":[{"involvedObject":{"uid":"123"},"reason":"Started"},{"involvedObject":{"uid":"456"},"reason":"Unrelated"}]}`)
		case "/api/v1/namespaces/demo/pods/web/log":
			if r.URL.Query().Get("container") != "ui" || r.URL.Query().Get("previous") != "true" || r.URL.Query().Get("tailLines") != "200" {
				t.Errorf("unexpected log query %s", r.URL)
			}
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprintln(w, "2026-12-16T12:00:00Z hello")
		case "/api/v1/namespaces/demo/pods/web":
			fmt.Fprint(w, pod)
		case "/api/v1/namespaces/empty/pods":
			fmt.Fprint(w, `{"kind":"PodList","apiVersion":"v1","items":[]}`)
		default:
			t.Errorf("unexpected API request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	home, config, contents := isolate(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	table, err := kubernetes.List(ctx, client, kubernetes.Query{Resource: "pods"})
	if err != nil || len(table.Rows) != 1 || table.Namespace != "demo" || table.Context != "local-demo" {
		t.Fatalf("list: %+v %v", table, err)
	}
	details, err := kubernetes.Inspect(ctx, client, table.Rows[0].Ref)
	if err != nil || details.Name != "web" {
		t.Fatalf("details: %+v %v", details, err)
	}
	empty, err := kubernetes.List(ctx, client, kubernetes.Query{Resource: "pods", Scope: kubernetes.Scope{Context: "local-demo", Namespace: "empty"}})
	if err != nil || len(empty.Rows) != 0 {
		t.Fatalf("empty: %+v %v", empty, err)
	}
	names, err := client.Contexts(ctx, home)
	if err != nil || len(names) != 1 || names[0] != "local-demo" {
		t.Fatalf("contexts: %q %v", names, err)
	}
	all, err := kubernetes.List(ctx, client, kubernetes.Query{Resource: "pods", Scope: kubernetes.Scope{Context: "local-demo", Namespace: "*"}, Selector: "app=api"})
	if err != nil || len(all.Rows) != 2 || all.Rows[0].Name != all.Rows[1].Name {
		t.Fatalf("all: %+v %v", all, err)
	}
	for _, index := range []int{1, 0, 1} {
		row := all.Rows[index]
		got, err := kubernetes.Inspect(ctx, client, row.Ref)
		if err != nil || got.Ref != row.Ref {
			t.Fatalf("inspection %+v %v", got, err)
		}
	}
	events, err := kubernetes.ListEvents(ctx, client, details.Ref)
	if err != nil || len(events) != 1 || events[0].Reason != "Started" {
		t.Fatalf("events %v %v", events, err)
	}
	query := kubernetes.Query{Scope: details.Scope, Resource: "pods", Name: "web", Logs: &kubernetes.LogOptions{Previous: true}}
	var logs string
	err = kubernetes.Live(ctx, client, query, details.UID, func(u kubernetes.Update) { logs = u.Text })
	if err != nil || !strings.Contains(logs, "hello") {
		t.Fatalf("logs %s %v", logs, err)
	}
	watching, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	var sizes []int
	err = kubernetes.Live(watching, client, kubernetes.Query{Scope: details.Scope, Resource: "pods", Selector: "app=api", Watch: true}, "", func(u kubernetes.Update) {
		if u.Table != nil {
			sizes = append(sizes, len(u.Table.Rows))
			if len(u.Table.Rows) == 0 {
				stop()
			}
		}
	})
	if err != context.Canceled || fmt.Sprint(sizes) != "[1 0]" {
		t.Fatalf("watch %v %v", sizes, err)
	}
	unchanged, err := os.ReadFile(config)
	if err != nil || !bytes.Equal(unchanged, []byte(contents)) {
		t.Fatal("kubeconfig was modified")
	}
}

func isolate(t *testing.T, server *httptest.Server) (string, string, string) {
	home := t.TempDir()
	config := filepath.Join(home, "config")
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	contents := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: local-demo
clusters:
- name: fixture
  cluster:
    server: %s
    certificate-authority-data: %s
contexts:
- name: local-demo
  context:
    cluster: fixture
    namespace: demo
    user: sample
users:
- name: sample
  user:
    token: test
`, server.URL, base64.StdEncoding.EncodeToString(ca))
	if err := os.WriteFile(config, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", config)
	t.Setenv("HOME", home)
	t.Setenv("KUBECTL_KUBERC", "false")
	return home, config, contents
}
