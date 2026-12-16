// Package commands dispatches supported input and owns command lifetimes.
package commands

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/google/uuid"
)

var usage = errors.New("use kubectl get pods [--context NAME] [-n NAMESPACE]. This version supports read-only pod lists.")

func parse(input string) (kubernetes.Scope, error) {
	var scope kubernetes.Scope
	args := strings.Fields(input)
	if len(args) < 3 || args[0] != "kubectl" || args[1] != "get" || args[2] != "pods" {
		return scope, usage
	}
	args = args[3:]
	for len(args) > 0 {
		flag, value, hasValue := strings.Cut(args[0], "=")
		args = args[1:]
		if !hasValue {
			if len(args) == 0 || strings.HasPrefix(args[0], "-") {
				return scope, usage
			}
			value, args = args[0], args[1:]
		}
		switch flag {
		case "--context":
			if scope.Context != "" || !kubernetes.ValidContext(value) || strings.ContainsAny(value, ";&|`$<>()") {
				return scope, usage
			}
			scope.Context = value
		case "-n", "--namespace":
			if scope.Namespace != "" || !kubernetes.ValidNamespace(value) {
				return scope, usage
			}
			scope.Namespace = value
		default:
			return scope, usage
		}
	}
	return scope, nil
}

type Result struct {
	PaneID   string            `json:"paneID"`
	RunID    string            `json:"runID"`
	Sequence int               `json:"sequence"`
	State    string            `json:"state"`
	Message  string            `json:"message"`
	Table    *kubernetes.Table `json:"table"`
}

type OpenReader func(context.Context) (kubernetes.Reader, error)

type Service struct {
	open    OpenReader
	emit    func(Result)
	mu      sync.Mutex
	closed  bool
	active  map[string]context.CancelFunc
	workers sync.WaitGroup
}

func New(open OpenReader, emit func(Result)) *Service {
	return &Service{open: open, emit: emit, active: make(map[string]context.CancelFunc)}
}

// Each accepted run sends one final event, including cancellation and errors.
// Register before returning to the webview so Cancel can find the worker.
func (s *Service) Start(paneID, runID, input string) error {
	if paneID != "main" || runID == "" || len(runID) > 128 {
		return errors.New("invalid command ID")
	}
	ctx, finish, err := s.begin(context.Background(), runID)
	if err != nil {
		return err
	}
	go func() {
		defer finish()
		result := Result{PaneID: paneID, RunID: runID, Sequence: 1, State: "success"}
		table, err := s.execute(ctx, input)
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			result.State = "cancelled"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			result.State, result.Message = "failed", "kubectl timed out. Check the connection and try again."
		case err != nil:
			result.State, result.Message = "failed", err.Error()
		default:
			result.Table = &table
		}
		s.emit(result)
	}()
	return nil
}

func (s *Service) execute(ctx context.Context, input string) (kubernetes.Table, error) {
	scope, err := parse(input)
	if err != nil {
		return kubernetes.Table{}, err
	}
	client, err := s.open(ctx)
	if err != nil {
		return kubernetes.Table{}, err
	}
	return kubernetes.List(ctx, client, scope)
}

func (s *Service) Inspect(parent context.Context, ref kubernetes.Ref) (kubernetes.Details, error) {
	ctx, finish, err := s.begin(parent, "")
	if err != nil {
		return kubernetes.Details{}, err
	}
	defer finish()
	client, err := s.open(ctx)
	if err != nil {
		return kubernetes.Details{}, err
	}
	return kubernetes.Inspect(ctx, client, ref)
}

func (s *Service) begin(parent context.Context, id string) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, errors.New("KuiGo is shutting down")
	}
	if id == "" {
		// Detail requests are cancelled through the Wails call context.
		id = "detail:" + uuid.NewString()
	} else if strings.HasPrefix(id, "detail:") || s.active[id] != nil {
		return nil, nil, errors.New("duplicate or reserved command ID")
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	s.active[id] = cancel
	s.workers.Add(1)
	return ctx, func() {
		cancel()
		s.mu.Lock()
		delete(s.active, id)
		s.mu.Unlock()
		s.workers.Done()
	}, nil
}

func (s *Service) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.active[id]; cancel != nil {
		cancel()
	}
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.active {
		cancel()
	}
	s.mu.Unlock()
	s.workers.Wait()
}
