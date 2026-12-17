package kubectl

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/t4rest/kuigo/internal/modules/changes"
	k "github.com/t4rest/kuigo/internal/modules/kubernetes"
)

// Demo changes live only in this process. The write path never invokes kubectl.
type demoKey struct{ context, resource, namespace, name string }
type demoState struct {
	mu      sync.Mutex
	objects map[demoKey]json.RawMessage
}

var demo = demoState{objects: make(map[demoKey]json.RawMessage)}

func (s *demoState) get(ctx context.Context, c *Client, q k.Query) ([]byte, error) {
	base, err := c.get(ctx, q)
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Name != "" && !q.Watch {
		if body, ok := s.objects[demoKey{q.Context, q.Resource, q.Namespace, q.Name}]; ok {
			if body == nil {
				return nil, changes.ErrMissing
			}
			return body, nil
		}
		return base, err
	}
	if err != nil || len(s.objects) == 0 {
		return base, err
	}
	var list struct {
		Kind     string            `json:"kind"`
		Metadata json.RawMessage   `json:"metadata,omitempty"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(base, &list); err != nil {
		return nil, err
	}
	var obj struct {
		Metadata struct {
			Name, Namespace string
			Labels          map[string]string
		}
	}
	rows := make([]json.RawMessage, 0, len(list.Items))
	for _, raw := range list.Items {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
		if _, changed := s.objects[demoKey{q.Context, q.Resource, obj.Metadata.Namespace, obj.Metadata.Name}]; !changed {
			rows = append(rows, raw)
		}
	}
	for key, body := range s.objects {
		if body == nil || key.context != q.Context || key.resource != q.Resource || (q.Namespace != "*" && key.namespace != q.Namespace) || (q.Name != "" && key.name != q.Name) {
			continue
		}
		if q.Selector != "" {
			obj.Metadata.Labels = nil
			if err := json.Unmarshal(body, &obj); err != nil {
				return nil, err
			}
			key, want, ok := strings.Cut(q.Selector, "=")
			if !ok || obj.Metadata.Labels[key] != want {
				continue
			}
		}
		rows = append(rows, body)
	}
	list.Items = rows
	return json.Marshal(list)
}

func mergeDemo(dst, src map[string]any) {
	for key, value := range src {
		child, ok := value.(map[string]any)
		existing, exists := dst[key].(map[string]any)
		if ok && exists {
			mergeDemo(existing, child)
		} else {
			dst[key] = value
		}
	}
}

func (s *demoState) mutate(ctx context.Context, c *Client, change changes.Mutation, dry bool) ([]byte, error) {
	ref := change.Target
	key := demoKey{ref.Context, ref.Resource, ref.Namespace, ref.Name}
	base, err := c.get(ctx, k.Query{Scope: ref.Scope, Resource: ref.Resource, Name: ref.Name})
	s.mu.Lock()
	defer s.mu.Unlock()
	if data, ok := s.objects[key]; ok {
		base, err = data, nil
		if data == nil {
			err = changes.ErrMissing
		}
	}
	var doc, desired map[string]any
	if change.Operation == "create" {
		if !errors.Is(err, changes.ErrMissing) {
			return nil, changes.ErrConflict
		}
		doc = make(map[string]any)
	} else {
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(base, &doc) != nil {
			return nil, changes.ErrConflict
		}
		m, _ := doc["metadata"].(map[string]any)
		if m["uid"] != ref.UID || m["resourceVersion"] != change.Version {
			return nil, changes.ErrConflict
		}
	}
	if change.Operation == "delete" {
		if !dry {
			s.objects[key] = nil
		}
		return nil, nil
	}
	if json.Unmarshal(change.Body, &desired) != nil {
		return nil, errors.New("invalid demo manifest")
	}
	if change.Operation == "edit" {
		desired["status"] = doc["status"]
		doc = desired
	} else {
		mergeDemo(doc, desired)
	}
	m, _ := doc["metadata"].(map[string]any)
	if m == nil {
		return nil, changes.ErrConflict
	}
	if ref.UID == "" {
		m["uid"] = uuid.NewString()
	}
	ver, _ := strconv.Atoi(change.Version)
	m["resourceVersion"] = strconv.Itoa(ver + 1)
	body, err := json.Marshal(doc)
	if !dry && err == nil {
		s.objects[key] = body
	}
	return body, err
}
