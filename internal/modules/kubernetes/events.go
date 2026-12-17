package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"time"
)

type Event struct {
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Count   int    `json:"count"`
	Last    int64  `json:"last"`
}

var eventUID = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,253}$`)

func ListEvents(ctx context.Context, client Reader, ref Ref) ([]Event, error) {
	q := Query{Resource: ref.Resource, Scope: ref.Scope, Name: ref.Name}
	if kinds[q.Resource] == "" || !q.validScope() || !ValidName(ref.Name) || !eventUID.MatchString(ref.UID) {
		return nil, errors.New("invalid event selection")
	}
	data, err := client.Events(ctx, ref)
	if err != nil {
		return nil, err
	}
	var list struct {
		Kind  string
		Items []struct {
			Type, Reason, Message    string
			InvolvedObject           struct{ UID string }
			Count                    int
			LastTimestamp, EventTime time.Time
			Metadata                 struct{ CreationTimestamp time.Time }
			Series                   struct {
				Count            int
				LastObservedTime time.Time
			}
		}
	}
	if json.Unmarshal(data, &list) != nil || list.Kind != "EventList" || list.Items == nil {
		return nil, invalidOutput
	}
	events := make([]Event, 0, len(list.Items))
	for _, item := range list.Items {
		if item.InvolvedObject.UID != ref.UID {
			continue
		}
		last := item.Series.LastObservedTime
		if last.IsZero() {
			last = item.LastTimestamp
		}
		if last.IsZero() {
			last = item.EventTime
		}
		if last.IsZero() {
			last = item.Metadata.CreationTimestamp
		}
		events = append(events, Event{Type: item.Type, Reason: item.Reason, Message: item.Message, Count: max(1, item.Count, item.Series.Count), Last: max(0, last.Unix())})
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Last > events[j].Last })
	return events, nil
}
