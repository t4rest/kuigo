// Package kubernetes maps read-only kubectl results to desktop views.
package kubernetes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"sigs.k8s.io/yaml"
)

const AllNamespaces = "*"

type Scope struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Directory string `json:"directory"`
}

// Query is built from the supported grammar, never a raw command line.
type Query struct {
	Scope
	Resource, Name, Selector, Format string
	Watch                            bool
	Logs                             *LogOptions
}

type Ref struct {
	Scope
	Resource string `json:"resource"`
	Name     string `json:"name"`
	UID      string `json:"uid"`
}

type Row struct {
	Ref
	Ready     int    `json:"ready"`
	Total     int    `json:"total"`
	Status    string `json:"status"`
	Restarts  int    `json:"restarts"`
	Created   int64  `json:"created"`
	IP        string `json:"ip"`
	Type      string `json:"type"`
	Ports     string `json:"ports"`
	Updated   int    `json:"updated"`
	Available int    `json:"available"`
	Roles     string `json:"roles"`
	Version   string `json:"version"`
}

type Table struct {
	Scope
	Resource string `json:"resource"`
	Rows     []Row  `json:"rows"`
	Format   string `json:"format"`
	Output   string `json:"output"`
}

type Container struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	Ready    bool   `json:"ready"`
	Restarts int    `json:"restarts"`
	State    string `json:"state"`
}

type Details struct {
	Row
	ResourceVersion string      `json:"resourceVersion,omitempty"`
	Node            string      `json:"node"`
	Containers      []Container `json:"containers"`
	YAML            string      `json:"yaml"`
}

type Reader interface {
	LiveReader
	Resolve(context.Context, Query) (Query, error)
	Get(context.Context, Query) ([]byte, error)
	Contexts(context.Context, string) ([]string, error)
}

var (
	invalidOutput  = errors.New("kubectl returned invalid resource data. Check the configured executable and try again.")
	namePattern    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	contextPattern = regexp.MustCompile(`^[^[:cntrl:]]+$`)
	kinds          = map[string]string{
		"pods": "Pod", "services": "Service", "deployments": "Deployment", "namespaces": "Namespace", "nodes": "Node",
	}
)

func ClusterScoped(resource string) bool { return resource == "nodes" || resource == "namespaces" }
func ValidContext(s string) bool         { return len(s) <= 1024 && contextPattern.MatchString(s) }
func ValidNamespace(s string) bool       { return len(s) <= 63 && namePattern.MatchString(s) }
func ValidName(s string) bool {
	if len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !namePattern.MatchString(label) {
			return false
		}
	}
	return true
}

func (q Query) validScope() bool {
	if !ValidContext(q.Context) {
		return false
	}
	if ClusterScoped(q.Resource) {
		return q.Namespace == ""
	}
	return ValidNamespace(q.Namespace) || (q.Namespace == AllNamespaces && q.Name == "")
}

func resolve(ctx context.Context, client Reader, q Query) (Query, error) {
	kind := kinds[q.Resource]
	if kind == "" || (q.Name != "" && !ValidName(q.Name)) {
		return Query{}, errors.New("invalid resource or name")
	}
	if ClusterScoped(q.Resource) {
		q.Namespace = ""
	}
	q, err := client.Resolve(ctx, q)
	if err != nil {
		return Query{}, err
	}
	if !q.validScope() {
		return Query{}, errors.New("invalid Kubernetes context or namespace")
	}
	return q, nil
}

func List(ctx context.Context, client Reader, q Query) (Table, error) {
	q, err := resolve(ctx, client, q)
	if err != nil {
		return Table{}, err
	}
	kind := kinds[q.Resource]
	data, err := client.Get(ctx, q)
	if err != nil {
		return Table{}, err
	}
	var items []object
	if q.Name != "" {
		items = make([]object, 1)
		if json.Unmarshal(data, &items[0]) != nil {
			return Table{}, invalidOutput
		}
	} else {
		var list struct {
			Kind  string
			Items []object
		}
		if json.Unmarshal(data, &list) != nil || (list.Kind != kind+"List" && list.Kind != "List") || list.Items == nil {
			return Table{}, invalidOutput
		}
		items = list.Items
	}
	table := Table{Scope: q.Scope, Resource: q.Resource, Format: q.Format, Rows: make([]Row, 0, len(items))}
	for i := range items {
		if !items[i].valid(q) {
			return Table{}, invalidOutput
		}
		if q.Format == "" {
			table.Rows = append(table.Rows, items[i].row(q))
		}
	}
	switch q.Format {
	case "json":
		var out bytes.Buffer
		if json.Indent(&out, data, "", "  ") != nil {
			return Table{}, invalidOutput
		}
		table.Output = out.String()
	case "yaml":
		manifest, err := yaml.JSONToYAML(data)
		if err != nil {
			return Table{}, invalidOutput
		}
		table.Output = string(manifest)
	}
	return table, nil
}

func Inspect(ctx context.Context, client Reader, ref Ref) (Details, error) {
	q := Query{Scope: ref.Scope, Resource: ref.Resource, Name: ref.Name}
	if kinds[q.Resource] == "" || !q.validScope() || !ValidName(ref.Name) || ref.UID == "" {
		return Details{}, errors.New("invalid selection. Run the list command again.")
	}
	data, err := client.Get(ctx, q)
	if err != nil {
		return Details{}, err
	}
	var item object
	if json.Unmarshal(data, &item) != nil || !item.valid(q) {
		return Details{}, invalidOutput
	}
	if item.Metadata.UID != ref.UID {
		return Details{}, errors.New("this resource has been replaced. Refresh the list and select it again.")
	}
	manifest, err := yaml.JSONToYAML(data)
	if err != nil {
		return Details{}, invalidOutput
	}
	details := Details{Row: item.row(q), ResourceVersion: item.Metadata.ResourceVersion, Node: item.Spec.NodeName, YAML: string(manifest)}
	for _, spec := range item.Spec.Containers {
		c := Container{Name: spec.Name, Image: spec.Image, State: "Pending"}
		for _, status := range item.Status.ContainerStatuses {
			if spec.Name == status.Name {
				c.Ready, c.Restarts, c.State = status.Ready, status.RestartCount, status.state()
				break
			}
		}
		details.Containers = append(details.Containers, c)
	}
	return details, nil
}

// Only project fields needed for tables and summaries. Raw formats and the
// inspector retain the original JSON, including fields unknown to KuiGo.
type object struct {
	Kind     string
	Metadata struct {
		Name, Namespace, UID, ResourceVersion string
		CreationTimestamp                     time.Time
		DeletionTimestamp                     *time.Time
		Labels                                map[string]string
	}
	Spec struct {
		NodeName, Type, ClusterIP string
		Containers                []struct{ Name, Image string }
		Replicas                  int
		Ports                     []struct {
			Port     int
			Protocol string
		}
	}
	Status struct {
		Phase, Reason, PodIP                              string
		ContainerStatuses, InitContainerStatuses          []containerStatus
		ReadyReplicas, AvailableReplicas, UpdatedReplicas int
		NodeInfo                                          struct{ KubeletVersion string }
		Conditions                                        []struct{ Type, Status string }
	}
}

func (p *object) valid(q Query) bool {
	m := p.Metadata
	if p.Kind != kinds[q.Resource] || !ValidName(m.Name) || m.UID == "" || (q.Name != "" && m.Name != q.Name) {
		return false
	}
	if q.Namespace == AllNamespaces {
		if !ValidNamespace(m.Namespace) {
			return false
		}
	} else if m.Namespace != q.Namespace {
		return false
	}
	return p.Kind != "Pod" || len(p.Spec.Containers) > 0
}

func (p *object) row(q Query) Row {
	scope := q.Scope
	// An all-namespaces row must carry the object's actual namespace.
	scope.Namespace = p.Metadata.Namespace
	row := Row{Ref: Ref{Scope: scope, Resource: q.Resource, Name: p.Metadata.Name, UID: p.Metadata.UID}, Status: p.Status.Phase}
	if !p.Metadata.CreationTimestamp.IsZero() {
		row.Created = p.Metadata.CreationTimestamp.Unix()
	}
	switch p.Kind {
	case "Pod":
		row.Total = len(p.Spec.Containers)
		row.IP = p.Status.PodIP
		p.podStatus(&row)
	case "Deployment":
		row.Total, row.Ready = p.Spec.Replicas, p.Status.ReadyReplicas
		row.Updated, row.Available = p.Status.UpdatedReplicas, p.Status.AvailableReplicas
	case "Service":
		row.Type, row.IP = p.Spec.Type, p.Spec.ClusterIP
		var ports []string
		for _, port := range p.Spec.Ports {
			ports = append(ports, fmt.Sprintf("%d/%s", port.Port, port.Protocol))
		}
		row.Ports = strings.Join(ports, ", ")
	case "Node":
		row.Status = "Unknown"
		for _, c := range p.Status.Conditions {
			if c.Type == "Ready" {
				if c.Status == "True" {
					row.Status = "Ready"
				} else if c.Status == "False" {
					row.Status = "NotReady"
				}
			}
		}
		var roles []string
		for k := range p.Metadata.Labels {
			if role, ok := strings.CutPrefix(k, "node-role.kubernetes.io/"); ok {
				roles = append(roles, role)
			}
		}
		sort.Strings(roles)
		row.Roles = strings.Join(roles, ", ")
		row.Version = p.Status.NodeInfo.KubeletVersion
	}
	if p.Metadata.DeletionTimestamp != nil {
		row.Status = "Terminating"
	}
	return row
}
