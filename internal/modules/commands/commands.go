// Package commands dispatches supported input and owns command lifetimes.
package commands

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/sessions"
)

type Result struct {
	OfferShell bool              `json:"offerShell,omitempty"`
	Text       string            `json:"text"`
	Directory  string            `json:"directory"`
	PaneID     string            `json:"paneID"`
	RunID      string            `json:"runID"`
	Sequence   int               `json:"sequence"`
	State      string            `json:"state"`
	Message    string            `json:"message"`
	Table      *kubernetes.Table `json:"table"`
}

type OpenReader func(context.Context) (kubernetes.Reader, error)

type key struct{ pane, run string }

type Service struct {
	open    OpenReader
	emit    func(Result)
	mu      sync.Mutex
	closed  bool
	active  map[key]context.CancelFunc
	workers sync.WaitGroup
}

func New(open OpenReader, emit func(Result)) *Service {
	return &Service{open: open, emit: emit, active: make(map[key]context.CancelFunc)}
}

// Each accepted run sends one final event, including cancellation and errors.
// Register before returning to the webview so Cancel can find the worker.
func (s *Service) Start(paneID, runID, input string, scope kubernetes.Scope) error {
	return s.start(paneID, runID, func(ctx context.Context, result *Result) error {
		return s.execute(ctx, input, scope, result)
	})
}

func (s *Service) StartLogs(paneID, runID string, ref kubernetes.Ref, options kubernetes.LogOptions) error {
	if ref.Resource != "pods" || ref.UID == "" || !kubernetes.ValidNamespace(ref.Namespace) || !kubernetes.ValidContext(ref.Context) {
		return errors.New("invalid pod selection")
	}
	q := kubernetes.Query{Scope: ref.Scope, Resource: ref.Resource, Name: ref.Name, Logs: &options}
	return s.start(paneID, runID, func(ctx context.Context, result *Result) error {
		return s.query(ctx, q, ref.UID, result)
	})
}

func (s *Service) start(paneID, runID string, run func(context.Context, *Result) error) error {
	if paneID == "" || len(paneID) > 128 || runID == "" || len(runID) > 128 {
		return errors.New("invalid command ID")
	}
	ctx, finish, err := s.begin(context.Background(), key{paneID, runID})
	if err != nil {
		return err
	}
	go func() {
		defer finish()
		result := Result{PaneID: paneID, RunID: runID}
		err := run(ctx, &result)
		result.Sequence++
		result.State, result.Message = "success", ""
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			result.State = "cancelled"
		case errors.Is(err, context.DeadlineExceeded):
			result.State, result.Message = "failed", "kubectl timed out. Check the connection and try again."
		case err != nil:
			result.State, result.Message = "failed", err.Error()
		}
		s.emit(result)
	}()
	return nil
}

func (s *Service) execute(ctx context.Context, input string, scope kubernetes.Scope, result *Result) error {
	args, err := words(input)
	if err != nil {
		return err
	}
	if len(args) > 0 && (args[0] == "pwd" || args[0] == "cd") {
		var path string
		if args[0] == "cd" {
			if len(args) > 2 {
				return errors.New("use cd [DIRECTORY], quoting paths that contain spaces")
			}
			path = "~"
			if len(args) == 2 {
				path = args[1]
			}
		} else if len(args) != 1 {
			return errors.New("use pwd without arguments")
		}
		dir, err := sessions.Directory(scope.Directory, path)
		if err != nil {
			return err
		}
		result.Text, result.Directory = dir, dir
		return nil
	}
	query, err := parse(args, scope)
	if err != nil {
		result.OfferShell = true
		return err
	}
	return s.query(ctx, query, "", result)
}

func (s *Service) query(ctx context.Context, query kubernetes.Query, uid string, result *Result) error {
	setup, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	client, err := s.open(setup)
	if err != nil {
		return err
	}
	if query.Watch || query.Logs != nil {
		if query.Watch || query.Logs.Follow {
			cancel()
		} else {
			ctx = setup
		}
		return kubernetes.Live(ctx, client, query, uid, func(update kubernetes.Update) {
			result.Sequence++
			result.State, result.Message, result.Text, result.Table = update.State, update.Message, update.Text, update.Table
			s.emit(*result)
		})
	}
	table, err := kubernetes.List(setup, client, query)
	if err != nil {
		return err
	}
	result.Table = &table
	return nil
}

// Choices reads only when a picker is opened. Users may also enter a
// namespace manually if their role cannot list namespaces.
func (s *Service) Choices(parent context.Context, scope kubernetes.Scope, field string) ([]string, error) {
	ctx, finish, err := s.begin(parent, key{})
	if err != nil {
		return nil, err
	}
	defer finish()
	client, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	if field == "context" {
		return client.Contexts(ctx, scope.Directory)
	}
	if field != "namespace" {
		return nil, errors.New("unknown selector")
	}
	table, err := kubernetes.List(ctx, client, kubernetes.Query{Scope: scope, Resource: "namespaces"})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(table.Rows))
	for _, row := range table.Rows {
		names = append(names, row.Name)
	}
	return names, nil
}

func (s *Service) ListEvents(parent context.Context, ref kubernetes.Ref) ([]kubernetes.Event, error) {
	ctx, finish, err := s.begin(parent, key{})
	if err != nil {
		return nil, err
	}
	defer finish()
	client, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	return kubernetes.ListEvents(ctx, client, ref)
}

func (s *Service) Inspect(parent context.Context, ref kubernetes.Ref) (kubernetes.Details, error) {
	ctx, finish, err := s.begin(parent, key{})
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

func (s *Service) begin(parent context.Context, id key) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, errors.New("KuiGo is shutting down")
	}
	if id.pane == "" {
		// Detail requests are cancelled through the Wails call context.
		id.run = uuid.NewString()
	} else if s.active[id] != nil {
		return nil, nil, errors.New("duplicate command ID")
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if id.pane == "" {
		ctx, cancel = context.WithTimeout(parent, 45*time.Second)
	} else {
		ctx, cancel = context.WithCancel(parent)
	}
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

func (s *Service) Cancel(paneID, runID string) {
	id := key{paneID, runID}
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
