package changes

import (
	"context"
	"errors"
	"testing"
	"time"

	k "github.com/t4rest/kuigo/internal/modules/kubernetes"
)

const input = `{"apiVersion":"v1","kind":"Service","metadata":{"namespace":"demo","name":"api"},"spec":{"ports":[{"port":80}]}}`

type fake struct {
	dry, writes int
	live        []byte
}

func (f *fake) Resolve(ctx context.Context, q k.Query) (k.Query, error) {
	q.Context = "test"
	return q, nil
}
func (f *fake) Get(ctx context.Context, q k.Query) ([]byte, error) {
	if f.live == nil {
		return nil, ErrMissing
	}
	return f.live, nil
}
func (f *fake) Mutate(ctx context.Context, m Mutation, dry bool) ([]byte, error) {
	if dry {
		f.dry++
		return m.Body, nil
	}
	f.writes++
	return nil, errors.New("access denied")
}

func TestCreateRaceAndExpiredApproval(t *testing.T) {
	f := &fake{}
	s := New(func(context.Context) (Client, error) { return f, nil })
	defer s.Close()
	req := Request{Action: "apply", Manifest: input}
	review := func() Preview {
		p, err := s.Preview(t.Context(), req)
		if err != nil || p.Operation != "create" || p.Token == "" {
			t.Fatalf("%+v %v", p, err)
		}
		return p
	}
	first := review()
	f.live = []byte(`{"apiVersion":"v1","kind":"Service","metadata":{"namespace":"demo","name":"api","uid":"other","resourceVersion":"7"}}`)
	if !errors.Is(s.Confirm(t.Context(), first.Token), ErrConflict) {
		t.Fatal("overwrote a concurrent create")
	}
	f.live = nil
	second := review()
	item := s.pending[second.Token]
	item.expires = time.Now().Add(-time.Minute)
	s.pending[second.Token] = item
	if s.Confirm(t.Context(), second.Token) == nil || f.writes != 0 {
		t.Fatal("expired review wrote data")
	}
	third := review()
	if s.Confirm(t.Context(), third.Token) == nil || s.Confirm(t.Context(), third.Token) == nil || f.writes != 1 {
		t.Fatal("failed write replayed")
	}
	req.Scope.Namespace = "other"
	if _, err := s.Preview(t.Context(), req); err == nil || f.dry != 3 {
		t.Fatal("namespace mismatch reached server")
	}
}

func TestShutdownCancelsPreview(t *testing.T) {
	started := make(chan struct{})
	s := New(func(ctx context.Context) (Client, error) { close(started); <-ctx.Done(); return nil, ctx.Err() })
	result := make(chan error, 1)
	go func() { _, err := s.Preview(t.Context(), Request{Action: "diff", Manifest: input}); result <- err }()
	<-started
	s.Close()
	if !errors.Is(<-result, context.Canceled) {
		t.Fatal("pending review survived shutdown")
	}
}
