package kubernetes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

type LogOptions struct {
	Container string `json:"container"`
	Tail      int    `json:"tail"`
	Follow    bool   `json:"follow"`
	Previous  bool   `json:"previous"`
}

type LiveReader interface {
	WatchPods(context.Context, Query, string, func([]byte) error) error
	Logs(context.Context, Ref, LogOptions, string, func([]byte) error) error
	Events(context.Context, Ref) ([]byte, error)
}

type Update struct {
	State, Text, Message string
	Table                *Table
}

var ErrDisconnected = errors.New("cannot reach the Kubernetes API. Check the connection and context.")

// Resolve the target once. Reconnects must never follow changes to current-context.
func Live(ctx context.Context, client Reader, q Query, uid string, send func(Update)) error {
	setup, cancel := context.WithTimeout(ctx, 45*time.Second)
	q, err := resolve(setup, client, q)
	cancel()
	if err != nil {
		return err
	}
	if q.Resource != "pods" || q.Format != "" || (!q.Watch && q.Logs == nil) {
		return errors.New("select a pod")
	}
	var logs logTail
	var current Update
	delay := time.Second
	publish := func(update Update) { current = update; send(update) }
	for {
		started := time.Now()
		if q.Watch {
			err = watch(ctx, client, q, publish)
		} else {
			err = logs.read(ctx, client, q, &uid, publish)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if (!q.Watch && !q.Logs.Follow) || (!errors.Is(err, ErrDisconnected) && !errors.Is(err, context.DeadlineExceeded)) {
			return err
		}
		if time.Since(started) > 30*time.Second {
			delay = time.Second
		}
		current.State = "disconnected"
		current.Message = fmt.Sprintf("Disconnected. Retrying in %s…", delay)
		send(current)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(16*time.Second, delay*2)
	}
}

// Drain kubectl continuously but send at most ten updated snapshots per second.
// A bounded channel applies backpressure. Always join the reader before returning.
func consume(parent context.Context, read func(context.Context, func([]byte) error) error, apply func([]byte) error, flush func()) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	lines := make(chan []byte, 32)
	done := make(chan error, 1)
	go func() {
		done <- read(ctx, func(line []byte) error {
			select {
			case lines <- bytes.Clone(line):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		close(lines)
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	dirty := false
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				if dirty {
					flush()
				}
				return <-done
			}
			if err := apply(line); err != nil {
				if dirty {
					flush()
				}
				cancel()
				<-done
				return err
			}
			dirty = true
		case <-tick.C:
			if dirty {
				flush()
				dirty = false
			}
		}
	}
}

func watch(ctx context.Context, client Reader, q Query, publish func(Update)) error {
	setup, cancel := context.WithTimeout(ctx, 45*time.Second)
	data, err := client.Get(setup, q)
	cancel()
	if err != nil {
		return err
	}
	var list struct {
		Kind     string
		Metadata struct{ ResourceVersion string }
		Items    []object
	}
	if json.Unmarshal(data, &list) != nil || list.Kind != "PodList" || list.Items == nil || list.Metadata.ResourceVersion == "" {
		return invalidOutput
	}
	table := Table{Scope: q.Scope, Resource: q.Resource, Rows: make([]Row, 0, len(list.Items))}
	for i := range list.Items {
		item := &list.Items[i]
		if !item.valid(q) {
			return invalidOutput
		}
		table.Rows = append(table.Rows, item.row(q))
	}
	flush := func() {
		snapshot := table
		snapshot.Rows = slices.Clone(table.Rows)
		publish(Update{State: "watching", Table: &snapshot})
	}
	version := list.Metadata.ResourceVersion
	flush()
	err = consume(ctx, func(ctx context.Context, yield func([]byte) error) error {
		return client.WatchPods(ctx, q, version, yield)
	}, func(line []byte) error {
		var event struct {
			Type   string
			Object json.RawMessage
		}
		if json.Unmarshal(line, &event) != nil {
			return invalidOutput
		}
		switch event.Type {
		case "BOOKMARK":
			return nil
		case "ERROR":
			var status struct{ Code int }
			if json.Unmarshal(event.Object, &status) != nil {
				return invalidOutput
			}
			switch status.Code {
			case 401, 403:
				return errors.New("watch access denied. Check your credentials and permissions.")
			case 410, 429, 500, 502, 503, 504:
				return ErrDisconnected
			default:
				return errors.New("Kubernetes rejected the pod watch")
			}
		case "ADDED", "MODIFIED", "DELETED":
		default:
			return invalidOutput
		}
		var item object
		if json.Unmarshal(event.Object, &item) != nil || !item.valid(q) {
			return invalidOutput
		}
		row := item.row(q)
		for i, old := range table.Rows {
			if old.UID == row.UID {
				if event.Type == "DELETED" {
					table.Rows = slices.Delete(table.Rows, i, i+1)
				} else {
					table.Rows[i] = row
				}
				return nil
			}
			if old.Name == row.Name && old.Namespace == row.Namespace {
				// A late delete or modification of a replaced pod cannot affect its successor.
				if event.Type == "ADDED" {
					table.Rows[i] = row
				}
				return nil
			}
		}
		if event.Type != "DELETED" {
			table.Rows = append(table.Rows, row)
		}
		return nil
	}, flush)
	if err == nil {
		return ErrDisconnected
	}
	return err
}

const logLimit = 64 << 10

type logTail struct {
	buf       bytes.Buffer
	truncated bool
	last      string
	count     int
}

func (t *logTail) read(ctx context.Context, client Reader, q Query, uid *string, publish func(Update)) error {
	if q.Logs == nil || q.Name == "" {
		return errors.New("select a pod for logs")
	}
	opts := *q.Logs
	if opts.Tail == 0 {
		opts.Tail = 200
	}
	if opts.Tail < 1 || opts.Tail > 10000 || opts.Follow && opts.Previous {
		return errors.New("invalid log options")
	}
	setup, cancel := context.WithTimeout(ctx, 45*time.Second)
	data, err := client.Get(setup, q)
	cancel()
	if err != nil {
		return err
	}
	var pod object
	if json.Unmarshal(data, &pod) != nil || !pod.valid(q) {
		return invalidOutput
	}
	ref := pod.row(q).Ref
	if *uid != "" && ref.UID != *uid {
		return errors.New("pod replaced. Select the new pod to read its logs.")
	}
	*uid = ref.UID
	if opts.Container == "" {
		opts.Container = pod.Spec.Containers[0].Name
	}
	if !ValidNamespace(opts.Container) || !slices.ContainsFunc(pod.Spec.Containers, func(c struct{ Name, Image string }) bool { return c.Name == opts.Container }) {
		return errors.New("container not found in this pod")
	}
	state := "reading"
	if opts.Follow {
		state = "following"
	}
	flush := func() {
		text := t.buf.String()
		if t.truncated {
			text = "… earlier output trimmed …\n" + text
		}
		publish(Update{State: state, Text: text})
	}
	if opts.Follow {
		flush()
	}
	// --since-time is inclusive. Skip the records already seen at that instant.
	since, skip := t.last, t.count
	err = consume(ctx, func(ctx context.Context, yield func([]byte) error) error {
		return client.Logs(ctx, ref, opts, since, yield)
	}, func(line []byte) error {
		if prefix, _, ok := bytes.Cut(line, []byte(" ")); ok {
			stamp := string(prefix)
			if _, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				if stamp == since && skip > 0 {
					skip--
					return nil
				}
				if t.last != stamp {
					t.last = stamp
					t.count = 0
				}
				t.count++
			}
		}
		t.buf.Write(line)
		t.buf.WriteByte('\n')
		if extra := t.buf.Len() - logLimit; extra > 0 {
			t.buf.Next(extra)
			t.truncated = true
		}
		return nil
	}, flush)
	if err == nil && opts.Follow && pod.Status.Phase != "Succeeded" && pod.Status.Phase != "Failed" {
		return ErrDisconnected
	}
	return err
}
