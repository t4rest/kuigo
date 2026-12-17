package kubectl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/modules/changes"
	k "github.com/t4rest/kuigo/internal/modules/kubernetes"
)

func TestDemoReview(t *testing.T) {
	client := fixture(t)
	t.Setenv("KUIGO_DEMO", "1")
	demo.objects = make(map[demoKey]json.RawMessage)
	defer func() { demo.objects = nil }()
	ctx := t.Context()
	s := changes.New(func(context.Context) (changes.Client, error) { return client, nil })
	defer s.Close()
	req := changes.Request{Action: "diff", Manifest: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
spec:
  replicas: 5`}
	p, err := s.Preview(ctx, req)
	if err != nil || !strings.Contains(p.Diff, "+  replicas: 5") || p.Token != "" {
		t.Fatalf("diff %+v %v", p, err)
	}
	req.Action = "apply"
	p, err = s.Preview(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	s.Cancel(p.Token)
	if s.Confirm(ctx, p.Token) == nil || len(demo.objects) != 0 {
		t.Fatal("cancel wrote a change")
	}
	a, _ := s.Preview(ctx, req)
	b, _ := s.Preview(ctx, req)
	if err := s.Confirm(ctx, a.Token); err != nil {
		t.Fatal(err)
	}
	if s.Confirm(ctx, a.Token) == nil || !errors.Is(s.Confirm(ctx, b.Token), changes.ErrConflict) {
		t.Fatal("replayed or stale preview accepted")
	}
	q := k.Query{Scope: a.Target.Scope, Resource: "deployments"}
	table, err := k.List(ctx, client, q)
	if err != nil || len(table.Rows) != 1 || table.Rows[0].Total != 5 {
		t.Fatalf("refresh after apply: %+v %v", table, err)
	}
	detail, err := k.Inspect(ctx, client, table.Rows[0].Ref)
	if err != nil {
		t.Fatal(err)
	}
	edit := changes.Request{Action: "edit", Selected: &detail.Ref, Version: detail.ResourceVersion, Manifest: strings.Replace(detail.YAML, "replicas: 5", "replicas: 4", 1)}
	p, err = s.Preview(ctx, edit)
	if err != nil || p.Operation != "edit" {
		t.Fatalf("edit: %v %+v", err, p)
	}
	if err = s.Confirm(ctx, p.Token); err != nil {
		t.Fatal(err)
	}
	edit.Action = "delete"
	if _, err = s.Preview(ctx, edit); !errors.Is(err, changes.ErrConflict) {
		t.Fatalf("accepted stale selection: %v", err)
	}
	detail, _ = k.Inspect(ctx, client, table.Rows[0].Ref)
	edit.Version = detail.ResourceVersion
	p, err = s.Preview(ctx, edit)
	if err != nil || p.Operation != "delete" {
		t.Fatalf("delete: %v %+v", err, p)
	}
	if err = s.Confirm(ctx, p.Token); err != nil {
		t.Fatal(err)
	}
	table, err = k.List(ctx, client, q)
	if err != nil || len(table.Rows) != 0 {
		t.Fatalf("refresh after delete: %+v %v", table, err)
	}
	p, err = s.Preview(ctx, req)
	if err != nil || p.Operation != "create" {
		t.Fatalf("create: %+v %v", p, err)
	}
	if err = s.Confirm(ctx, p.Token); err != nil {
		t.Fatal(err)
	}
	table, err = k.List(ctx, client, q)
	if err != nil || len(table.Rows) != 1 || table.Rows[0].UID == detail.UID {
		t.Fatalf("refresh after create: %+v %v", table, err)
	}
	for _, bad := range []string{req.Manifest + "\n---\n" + req.Manifest, strings.Replace(req.Manifest, "api", "../x", -1), req.Manifest + "\nkind: Pod", strings.Replace(req.Manifest, "Deployment", "Secret", 1)} {
		if _, err = s.Preview(ctx, changes.Request{Action: "apply", Manifest: bad}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestLocalCLIChanges(t *testing.T) {
	path := os.Getenv("KUIGO_TEST_KUBECTL")
	if path == "" {
		t.Skip("optional kubectl integration test")
	}
	c, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"kind":"Service","apiVersion":"v1","metadata":{"namespace":"demo","name":"web","uid":"abc","resourceVersion":"42"},"spec":{"ports":[{"port":80}]}}`
	seen := make(chan string, 16)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api":
			fmt.Fprint(w, `{"kind":"APIVersions","versions":["v1"]}`)
		case "/apis":
			fmt.Fprint(w, `{"kind":"APIGroupList","groups":[]}`)
		case "/api/v1":
			fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"v1","resources":[{"name":"services","singularName":"service","namespaced":true,"kind":"Service","verbs":["get","create","delete","patch","update"]}]}`)
		case "/openapi/v3":
			fmt.Fprint(w, `{"paths":{"api/v1":{"serverRelativeURL":"/openapi/v3/api/v1"}}}`)
		case "/openapi/v3/api/v1":
			fmt.Fprint(w, `{"openapi":"3.0.0","paths":{"/api/v1/namespaces/{namespace}/services/{name}":{"patch":{"x-kubernetes-group-version-kind":{"group":"","version":"v1","kind":"Service"},"parameters":[{"name":"fieldValidation","in":"query","schema":{"type":"string"}}]}}}}`)
		case "/apis/apiextensions.k8s.io/v1/customresourcedefinitions":
			fmt.Fprint(w, `{"kind":"CustomResourceDefinitionList","items":[]}`)
		case "/openapi/v2":
			w.WriteHeader(404)
		case "/api/v1/namespaces/demo/services/web", "/api/v1/namespaces/demo/services":
			if r.Method == "GET" {
				fmt.Fprint(w, body)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			if r.Method == "PUT" || r.Method == "PATCH" {
				var input struct {
					Metadata struct{ UID, ResourceVersion string }
				}
				if json.Unmarshal(raw, &input) != nil || input.Metadata.UID != "abc" || input.Metadata.ResourceVersion != "42" {
					t.Errorf("lost preconditions on %s: %s", r.Method, raw)
				}
			}
			if r.Method == "DELETE" {
				var opts struct {
					Preconditions struct{ UID, ResourceVersion string }
				}
				if json.Unmarshal(raw, &opts) != nil || opts.Preconditions.UID != "abc" || opts.Preconditions.ResourceVersion != "42" {
					t.Errorf("missing delete preconditions %s", raw)
				}
			}
			seen <- r.Method + ":" + r.URL.Query().Get("dryRun")
			if r.Method == "PUT" && r.URL.Query().Get("dryRun") == "" {
				w.WriteHeader(403)
				fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","reason":"Forbidden","message":"Forbidden private message","status":"Failure","code":403}`)
				return
			}
			fmt.Fprint(w, body)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	isolate(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ref := k.Ref{Scope: k.Scope{Namespace: "demo", Context: "local-demo"}, Resource: "services", Name: "web", UID: "abc"}
	for _, tc := range []struct {
		op, want string
		dry      bool
	}{{"delete", "DELETE:", false}, {"apply", "PATCH:All", true}, {"edit", "PUT:All", true}, {"edit", "PUT:", false}, {"create", "POST:All", true}} {
		t.Run(tc.op, func(t *testing.T) {
			_, err := c.Mutate(ctx, changes.Mutation{Target: ref, Operation: tc.op, Version: "42", Body: []byte(body)}, tc.dry)
			if tc.want == "PUT:" {
				if err == nil || !strings.Contains(err.Error(), "access denied") || strings.Contains(err.Error(), "private") {
					t.Fatalf("expected safe permissions error, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-seen:
				if got != tc.want {
					t.Fatalf("got %s want %s", got, tc.want)
				}
			default:
				t.Fatal("missing mutation")
			}
		})
	}
}
