// Package launcher queues cold and second-instance requests until React is ready.
package launcher

import (
	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/sessions"
	"sync"
)

const Flag = "--kuigo-launch"

type Request struct {
	Input     string `json:"input"`
	Directory string `json:"directory"`
}

type Queue struct {
	mu      sync.Mutex
	pending []Request
}

func (q *Queue) Add(argv []string, cwd string) bool {
	if len(argv) < 2 || argv[1] != Flag {
		return false
	}
	input, err := commands.LaunchInput(argv[2:])
	if err != nil {
		return false
	}
	dir, err := sessions.Directory(cwd, "")
	if err != nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = append(q.pending, Request{Input: input, Directory: dir})
	return true
}

func (q *Queue) Take() []Request {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.pending
	q.pending = nil
	return items
}
