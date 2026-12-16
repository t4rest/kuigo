// Package kubernetes maps kubectl JSON to the data displayed by the desktop.
package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"sigs.k8s.io/yaml"
)

type Scope struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
}

type Ref struct {
	Scope
	Name string `json:"name"`
	UID  string `json:"uid"`
}

type Row struct {
	Ref
	Ready    int    `json:"ready"`
	Total    int    `json:"total"`
	Status   string `json:"status"`
	Restarts int    `json:"restarts"`
	Created  int64  `json:"created"`
}

type Table struct {
	Scope
	Rows []Row `json:"rows"`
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
	Node       string      `json:"node"`
	IP         string      `json:"ip"`
	Containers []Container `json:"containers"`
	YAML       string      `json:"yaml"`
}

// Reader is scoped to a single command so path and context remain stable.
type Reader interface {
	Resolve(context.Context, Scope) (Scope, error)
	Get(context.Context, Scope, string) ([]byte, error)
}

var (
	invalidOutput  = errors.New("kubectl returned invalid pod data. Check the configured executable and try again.")
	namePattern    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	contextPattern = regexp.MustCompile(`^[^[:cntrl:]]+$`)
)

func ValidContext(value string) bool {
	return len(value) <= 1024 && contextPattern.MatchString(value)
}

func ValidNamespace(value string) bool {
	return len(value) <= 63 && namePattern.MatchString(value)
}

func List(ctx context.Context, client Reader, scope Scope) (Table, error) {
	scope, err := client.Resolve(ctx, scope)
	if err != nil {
		return Table{}, err
	}
	if !ValidContext(scope.Context) || !ValidNamespace(scope.Namespace) {
		return Table{}, errors.New("the selected Kubernetes context or namespace is invalid")
	}
	data, err := client.Get(ctx, scope, "")
	if err != nil {
		return Table{}, err
	}
	var list struct {
		Kind  string
		Items []pod
	}
	if json.Unmarshal(data, &list) != nil || (list.Kind != "PodList" && list.Kind != "List") || list.Items == nil {
		return Table{}, invalidOutput
	}
	table := Table{Scope: scope, Rows: make([]Row, 0, len(list.Items))}
	for i := range list.Items {
		item := &list.Items[i]
		if !item.valid(scope) {
			return Table{}, invalidOutput
		}
		table.Rows = append(table.Rows, item.row(scope))
	}
	return table, nil
}

func Inspect(ctx context.Context, client Reader, ref Ref) (Details, error) {
	if !ValidContext(ref.Context) || !ValidNamespace(ref.Namespace) || !validName(ref.Name) || ref.UID == "" {
		return Details{}, errors.New("invalid pod selection. Run the list command again.")
	}
	data, err := client.Get(ctx, ref.Scope, ref.Name)
	if err != nil {
		return Details{}, err
	}
	var item pod
	if json.Unmarshal(data, &item) != nil || !item.valid(ref.Scope) || item.Metadata.Name != ref.Name {
		return Details{}, invalidOutput
	}
	if item.Metadata.UID != ref.UID {
		return Details{}, errors.New("this pod has been replaced. Run the list command again to select the new pod.")
	}
	manifest, err := yaml.JSONToYAML(data)
	if err != nil {
		return Details{}, invalidOutput
	}
	details := Details{Row: item.row(ref.Scope), Node: item.Spec.NodeName, IP: item.Status.PodIP, YAML: string(manifest)}
	for _, spec := range item.Spec.Containers {
		container := Container{Name: spec.Name, Image: spec.Image, State: "Pending"}
		for _, status := range item.Status.ContainerStatuses {
			if spec.Name == status.Name {
				container.Ready = status.Ready
				container.Restarts = status.RestartCount
				container.State = status.state()
				break
			}
		}
		details.Containers = append(details.Containers, container)
	}
	return details, nil
}

func validName(name string) bool {
	if len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !namePattern.MatchString(label) {
			return false
		}
	}
	return true
}

type containerStatus struct {
	Name         string
	Ready        bool
	RestartCount int
	State        struct {
		Running    *struct{}
		Waiting    *struct{ Reason string }
		Terminated *struct {
			Reason   string
			ExitCode int
		}
	}
}

func (s containerStatus) state() string {
	switch {
	case s.State.Running != nil:
		return "Running"
	case s.State.Waiting != nil:
		if s.State.Waiting.Reason != "" {
			return s.State.Waiting.Reason
		}
		return "Waiting"
	case s.State.Terminated != nil:
		if s.State.Terminated.Reason != "" {
			return s.State.Terminated.Reason
		}
		if s.State.Terminated.ExitCode == 0 {
			return "Completed"
		}
		return "Error"
	default:
		return "Pending"
	}
}

type pod struct {
	Kind     string
	Metadata struct {
		Name, Namespace, UID string
		CreationTimestamp    time.Time
		DeletionTimestamp    *time.Time
	}
	Spec struct {
		NodeName   string
		Containers []struct{ Name, Image string }
	}
	Status struct {
		Phase, Reason, PodIP                     string
		ContainerStatuses, InitContainerStatuses []containerStatus
	}
}

func (p *pod) valid(scope Scope) bool {
	return p.Kind == "Pod" && p.Metadata.Namespace == scope.Namespace && validName(p.Metadata.Name) &&
		p.Metadata.UID != "" && len(p.Spec.Containers) > 0
}

func (p *pod) row(scope Scope) Row {
	row := Row{Ref: Ref{Scope: scope, Name: p.Metadata.Name, UID: p.Metadata.UID}, Total: len(p.Spec.Containers), Status: p.Status.Phase}
	if !p.Metadata.CreationTimestamp.IsZero() {
		row.Created = p.Metadata.CreationTimestamp.Unix()
	}
	if row.Status == "" {
		row.Status = "Pending"
	}
	for _, c := range p.Status.ContainerStatuses {
		if c.Ready {
			row.Ready++
		}
		row.Restarts += c.RestartCount
		if c.State.Waiting != nil || c.State.Terminated != nil {
			row.Status = c.state()
		}
	}
	for _, c := range p.Status.InitContainerStatuses {
		row.Restarts += c.RestartCount
		if c.State.Waiting != nil || (c.State.Terminated != nil && c.State.Terminated.ExitCode != 0) {
			row.Status = "Init:" + c.state()
		}
	}
	if p.Status.Reason != "" {
		row.Status = p.Status.Reason
	}
	if p.Metadata.DeletionTimestamp != nil {
		row.Status = "Terminating"
	}
	return row
}
