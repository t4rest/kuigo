package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const demoPod = `{"kind":"Pod","metadata":{"name":"web","uid":"old","namespace":"demo"},"spec":{"containers":[{"name":"api"}]}}`

type liveFake struct {
	Reader
	lists, watches, streams int
}

func (f *liveFake) Resolve(_ context.Context, q Query) (Query, error) {
	q.Context = "fixture"
	q.Namespace = "demo"
	return q, nil
}
func (f *liveFake) Get(_ context.Context, q Query) ([]byte, error) {
	if q.Watch {
		f.lists++
		pod := demoPod
		if f.lists > 1 {
			pod = strings.ReplaceAll(pod, "old", "relisted")
		}
		return []byte(fmt.Sprintf(`{"kind":"PodList","metadata":{"resourceVersion":"%d"},"items":[%s]}`, f.lists, pod)), nil
	}
	return []byte(demoPod), nil
}
func (f *liveFake) WatchPods(ctx context.Context, q Query, v string, yield func([]byte) error) error {
	f.watches++
	if v != fmt.Sprint(f.watches) || q.Context != "fixture" {
		return errors.New("incorrect watch scope")
	}
	if f.watches == 1 {
		for _, change := range []struct{ kind, uid string }{{"DELETED", "old"}, {"ADDED", "new"}, {"DELETED", "old"}} {
			if err := yield([]byte(fmt.Sprintf(`{"type":"%s","object":%s}`, change.kind, strings.ReplaceAll(demoPod, "old", change.uid)))); err != nil {
				return err
			}
		}
		return yield([]byte(`{"type":"ERROR","object":{"kind":"Status","status":"Failure","code":410}}`))
	}
	<-ctx.Done()
	return ctx.Err()
}
func (f *liveFake) Logs(ctx context.Context, ref Ref, opts LogOptions, since string, yield func([]byte) error) error {
	f.streams++
	if opts.Container != "api" || ref.UID != "old" {
		return errors.New("wrong container")
	}
	if !opts.Follow {
		for i := 0; i < 10000; i++ {
			if err := yield([]byte(fmt.Sprintf("log record %05d", i))); err != nil {
				return err
			}
		}
		return nil
	}
	if f.streams > 1 && since != "2026-12-16T08:00:01Z" {
		return errors.New("missing cursor")
	}
	if err := yield([]byte("2026-12-16T08:00:01Z one")); err != nil {
		return err
	}
	if f.streams == 1 {
		return ErrDisconnected
	}
	if err := yield([]byte("2026-12-16T08:00:02Z two")); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestRelistAndReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &liveFake{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		var updates []Update
		err := Live(ctx, fake, Query{Resource: "pods", Watch: true}, "", func(update Update) {
			updates = append(updates, update)
			if len(updates) == 4 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) || fake.lists != 2 || len(updates) != 4 || updates[2].State != "disconnected" {
			t.Fatalf("%v %+v", err, updates)
		}
		for i, uid := range []string{"old", "new", "new", "relisted"} {
			rows := updates[i].Table.Rows
			if len(rows) != 1 || rows[0].UID != uid {
				t.Fatalf("snapshot %d: %v", i, rows)
			}
		}
	})
}
func TestResumeLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &liveFake{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		q := Query{Resource: "pods", Name: "web", Logs: &LogOptions{Follow: true}}
		var text string
		err := Live(ctx, fake, q, "old", func(update Update) {
			text = update.Text
			if strings.Contains(text, "two") {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) || fake.streams != 2 || strings.Count(text, "one") != 1 || !strings.Contains(text, "two") {
			t.Fatalf("%v %q", err, text)
		}
	})
}
func TestBoundedLogsAndUID(t *testing.T) {
	fake := &liveFake{}
	q := Query{Resource: "pods", Name: "web", Logs: &LogOptions{}}
	var text string
	send := func(u Update) { text = u.Text }
	if err := Live(t.Context(), fake, q, "other", send); err == nil || fake.streams != 0 {
		t.Fatal("read replaced pod")
	}
	if err := Live(t.Context(), fake, q, "old", send); err != nil || len(text) > logLimit+64 || !strings.Contains(text, "trimmed") || strings.Contains(text, "00001") || !strings.Contains(text, "09999") {
		t.Fatalf("length=%d err=%v", len(text), err)
	}
}
