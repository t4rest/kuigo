// Package changes separates a graphical review from the single write it permits.
package changes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pmezard/go-difflib/difflib"
	yamlv2 "go.yaml.in/yaml/v2"
	"sigs.k8s.io/yaml"

	k "github.com/t4rest/kuigo/internal/modules/kubernetes"
)

type Request struct {
	Action   string  `json:"action"`
	Scope    k.Scope `json:"scope"`
	Selected *k.Ref  `json:"selected"`
	Version  string  `json:"version"`
	Manifest string  `json:"manifest"`
}

type Preview struct {
	Token     string `json:"token"`
	Target    k.Ref  `json:"target"`
	Operation string `json:"operation"`
	Diff      string `json:"diff"`
}

type Mutation struct {
	Target             k.Ref
	Operation, Version string
	Body               []byte
}

type Client interface {
	Resolve(context.Context, k.Query) (k.Query, error)
	Get(context.Context, k.Query) ([]byte, error)
	Mutate(context.Context, Mutation, bool) ([]byte, error)
}

type review struct {
	client  Client
	change  Mutation
	expires time.Time
}
type Service struct {
	open     func(context.Context) (Client, error)
	mu       sync.Mutex
	pending  map[string]review
	lifetime context.Context
	stop     context.CancelFunc
	workers  sync.WaitGroup
}

func New(open func(context.Context) (Client, error)) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{open: open, pending: make(map[string]review), lifetime: ctx, stop: cancel}
}

func (s *Service) begin(parent context.Context) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.lifetime.Err(); err != nil {
		return nil, nil, err
	}
	s.workers.Add(1)
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	detach := context.AfterFunc(s.lifetime, cancel)
	return ctx, func() { detach(); cancel(); s.workers.Done() }, nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.stop()
	clear(s.pending)
	s.mu.Unlock()
	s.workers.Wait()
}

var (
	ErrMissing  = errors.New("resource not found. Refresh the list and try again.")
	ErrConflict = errors.New("resource changed since selection or preview. Refresh and review again.")
	errInvalid  = errors.New("provide one valid YAML or JSON resource with apiVersion, kind and metadata.name")
	kinds       = map[string]string{"Pod": "pods", "Service": "services", "Deployment": "deployments", "Namespace": "namespaces", "Node": "nodes"}
)

type document map[string]any

func (d document) metadata() document {
	m, _ := d["metadata"].(map[string]any)
	return m
}
func (d document) str(key string) string {
	value, _ := d[key].(string)
	return value
}
func decode(data []byte) (document, error) {
	var d document
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&d) != nil || d.metadata() == nil {
		return nil, errInvalid
	}
	return d, nil
}

func parseManifest(text string) (document, error) {
	if len(text) > 1<<20 {
		return nil, errors.New("manifest exceeds 1 MiB")
	}
	decoder := yamlv2.NewDecoder(strings.NewReader(text))
	decoder.SetStrict(true)
	var doc any
	if decoder.Decode(&doc) != nil || decoder.Decode(&doc) != io.EOF {
		return nil, errInvalid
	}
	data, err := yaml.YAMLToJSONStrict([]byte(text))
	if err != nil {
		return nil, errInvalid
	}
	d, err := decode(data)
	if err != nil {
		return nil, err
	}
	if value, ok := d.metadata()["namespace"]; ok && value != d.metadata().str("namespace") {
		return nil, errInvalid
	}
	return d, nil
}

func (d document) resource() string {
	resource := kinds[d.str("kind")]
	version := "v1"
	if resource == "deployments" {
		version = "apps/v1"
	}
	if d.str("apiVersion") != version {
		return ""
	}
	return resource
}

func target(ctx context.Context, c Client, r Request, d document) (k.Ref, error) {
	if r.Action == "edit" || r.Action == "delete" {
		if r.Selected == nil || r.Selected.UID == "" || r.Version == "" {
			return k.Ref{}, ErrConflict
		}
		ref := *r.Selected
		if r.Action == "edit" && (ref.Resource != d.resource() || ref.Name != d.metadata().str("name") || ref.Namespace != d.metadata().str("namespace")) {
			return k.Ref{}, errors.New("edit cannot change the resource type, name or namespace")
		}
		return ref, nil
	}
	if r.Action != "apply" && r.Action != "diff" {
		return k.Ref{}, errors.New("unknown action")
	}
	q := k.Query{Scope: r.Scope, Resource: d.resource(), Name: d.metadata().str("name")}
	if q.Resource == "" || !k.ValidName(q.Name) {
		return k.Ref{}, errInvalid
	}
	ns := d.metadata().str("namespace")
	if k.ClusterScoped(q.Resource) {
		if ns != "" {
			return k.Ref{}, errors.New("cluster resources cannot specify a namespace")
		}
		q.Namespace = ""
	} else if ns != "" {
		if !k.ValidNamespace(ns) {
			return k.Ref{}, errInvalid
		}
		if q.Namespace != "" && q.Namespace != "*" && q.Namespace != ns {
			return k.Ref{}, errors.New("manifest namespace differs from the selected namespace")
		}
		q.Namespace = ns
	}
	resolved, err := c.Resolve(ctx, q)
	if err != nil {
		return k.Ref{}, err
	}
	return k.Ref{Scope: resolved.Scope, Name: q.Name, Resource: q.Resource}, nil
}

func validate(ref k.Ref) bool {
	supported := false
	for _, r := range kinds {
		if ref.Resource == r {
			supported = true
		}
	}
	if !supported || !k.ValidContext(ref.Context) || !k.ValidName(ref.Name) {
		return false
	}
	if k.ClusterScoped(ref.Resource) {
		return ref.Namespace == ""
	}
	return k.ValidNamespace(ref.Namespace)
}

func current(ctx context.Context, c Client, ref k.Ref) (document, error) {
	raw, err := c.Get(ctx, k.Query{Scope: ref.Scope, Resource: ref.Resource, Name: ref.Name})
	if err != nil {
		return nil, err
	}
	d, err := decode(raw)
	if err != nil {
		return nil, err
	}
	m := d.metadata()
	if d.resource() != ref.Resource || m.str("name") != ref.Name || m.str("namespace") != ref.Namespace || m.str("uid") == "" || m.str("resourceVersion") == "" {
		return nil, ErrConflict
	}
	return d, nil
}

// Omit server bookkeeping from the review. Keep the version preconditions
// in the actual request body.
func normalized(doc document) (string, error) {
	if doc == nil {
		return "", nil
	}
	delete(doc, "status")
	for _, key := range []string{"managedFields", "creationTimestamp", "resourceVersion", "uid", "generation"} {
		delete(doc.metadata(), key)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", errInvalid
	}
	text, err := yaml.JSONToYAML(raw)
	if err != nil {
		return "", errInvalid
	}
	return string(text), nil
}

func (s *Service) Preview(parent context.Context, r Request) (Preview, error) {
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return Preview{}, err
	}
	defer finish()
	var desired document
	if r.Action != "delete" {
		desired, err = parseManifest(r.Manifest)
		if err != nil {
			return Preview{}, err
		}
	}
	c, err := s.open(ctx)
	if err != nil {
		return Preview{}, err
	}
	ref, err := target(ctx, c, r, desired)
	if err != nil {
		return Preview{}, err
	}
	if !validate(ref) {
		return Preview{}, errors.New("choose one valid context, namespace and supported resource")
	}
	change := Mutation{Operation: r.Action, Target: ref}
	if change.Operation == "diff" {
		change.Operation = "apply"
	}
	live, err := current(ctx, c, ref)
	if errors.Is(err, ErrMissing) && change.Operation == "apply" {
		change.Operation = "create"
	} else if err != nil {
		return Preview{}, err
	} else {
		change.Target.UID = live.metadata().str("uid")
		change.Version = live.metadata().str("resourceVersion")
		if ref.UID != "" && (ref.UID != change.Target.UID || r.Version != change.Version) {
			return Preview{}, ErrConflict
		}
	}
	var result document
	if desired != nil {
		metadata := desired.metadata()
		if ref.Namespace != "" {
			metadata["namespace"] = ref.Namespace
		}
		for key, value := range map[string]string{"uid": change.Target.UID, "resourceVersion": change.Version} {
			if supplied, ok := metadata[key]; ok && supplied != value {
				return Preview{}, ErrConflict
			}
			if value != "" {
				metadata[key] = value
			}
		}
		delete(metadata, "managedFields")
		delete(desired, "status")
		change.Body, err = json.Marshal(desired)
		if err != nil {
			return Preview{}, errInvalid
		}
		raw, err := c.Mutate(ctx, change, true)
		if err != nil {
			return Preview{}, err
		}
		result, err = decode(raw)
		if err != nil {
			return Preview{}, err
		}
		if result.resource() != ref.Resource || result.metadata().str("name") != ref.Name || result.metadata().str("namespace") != ref.Namespace {
			return Preview{}, ErrConflict
		}
	}
	before, err := normalized(live)
	if err != nil {
		return Preview{}, err
	}
	after, err := normalized(result)
	if err != nil {
		return Preview{}, err
	}
	patch, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{A: lines(before), B: lines(after), FromFile: "live", ToFile: "proposed", Context: 3})
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Target: change.Target, Operation: change.Operation, Diff: patch}
	if r.Action == "diff" || patch == "" {
		return p, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}
	if err := s.lifetime.Err(); err != nil {
		return Preview{}, err
	}
	for id, item := range s.pending {
		if time.Now().After(item.expires) {
			delete(s.pending, id)
		}
	}
	if len(s.pending) >= 32 {
		return Preview{}, errors.New("too many pending previews. Close a review and try again.")
	}
	p.Token = uuid.NewString()
	s.pending[p.Token] = review{client: c, change: change, expires: time.Now().Add(5 * time.Minute)}
	return p, nil
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.SplitAfter(s, "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func (s *Service) Cancel(token string) {
	s.mu.Lock()
	delete(s.pending, token)
	s.mu.Unlock()
}

func (s *Service) Confirm(parent context.Context, token string) error {
	s.mu.Lock()
	review, ok := s.pending[token]
	delete(s.pending, token)
	s.mu.Unlock()
	if !ok || time.Now().After(review.expires) {
		return errors.New("preview expired. Review the change again.")
	}
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return err
	}
	defer finish()
	change := review.change
	live, err := current(ctx, review.client, change.Target)
	if change.Operation == "create" {
		if err == nil {
			return ErrConflict
		}
		if !errors.Is(err, ErrMissing) {
			return err
		}
	} else {
		if err != nil {
			return err
		}
		if live.metadata().str("uid") != change.Target.UID || live.metadata().str("resourceVersion") != change.Version {
			return ErrConflict
		}
	}
	_, err = review.client.Mutate(ctx, change, false)
	return err
}
