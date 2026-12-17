// Package terminal owns the interactive processes opened by the webview.
package terminal

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/sessions"
)

type Request struct {
	ID        string          `json:"id"`
	Directory string          `json:"directory"`
	Pod       *kubernetes.Ref `json:"pod"`
	Container string          `json:"container"`
	Columns   uint16          `json:"columns"`
	Rows      uint16          `json:"rows"`
}

type Frame struct {
	Data      string `json:"data"`
	Directory string `json:"directory"`
	Exited    bool   `json:"exited"`
	Code      int    `json:"code"`
}

type PodCommand func(context.Context, kubernetes.Ref, string) (*exec.Cmd, error)

type Manager struct {
	podCommand PodCommand
	mu         sync.Mutex
	live       map[string]*session
	closed     bool
	workers    sync.WaitGroup
}

type session struct {
	cancel  context.CancelFunc
	cmd     *exec.Cmd
	file    *os.File
	done    chan struct{}
	local   bool
	readMu  sync.Mutex
	writeMu sync.Mutex
	checked time.Time
}

func New(podCommand PodCommand) *Manager {
	return &Manager{podCommand: podCommand, live: make(map[string]*session)}
}

var errClosed = errors.New("terminal session is closed")

func size(cols, rows uint16) (*pty.Winsize, error) {
	if cols < 2 || rows < 1 || cols > 2000 || rows > 1000 {
		return nil, errors.New("invalid terminal size")
	}
	return &pty.Winsize{Cols: cols, Rows: rows}, nil
}

func shell(dir string) (*exec.Cmd, error) {
	cwd, err := sessions.Directory(dir, "")
	if err != nil {
		return nil, err
	}
	path := os.Getenv("SHELL")
	if !filepath.IsAbs(path) {
		path = "/bin/zsh"
	}
	cmd := exec.Command(path, "-i")
	if os.Getenv("KUIGO_DEMO") == "1" {
		// Preserve the demo PATH and kubeconfig instead of loading the user's rc files.
		cmd = exec.Command("/bin/zsh", "-f", "-i")
	}
	cmd.Dir = cwd
	return cmd, nil
}

func (m *Manager) Open(parent context.Context, req Request) error {
	ws, err := size(req.Columns, req.Rows)
	if err != nil {
		return err
	}
	if req.ID == "" || len(req.ID) > 128 {
		return errors.New("invalid terminal session ID")
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	s := &session{cancel: cancel, local: req.Pod == nil, done: make(chan struct{})}
	m.mu.Lock()
	if m.closed || m.live[req.ID] != nil {
		m.mu.Unlock()
		return errors.New("terminal session unavailable")
	}
	m.live[req.ID] = s
	m.workers.Add(1)
	m.mu.Unlock()
	defer m.workers.Done()

	var cmd *exec.Cmd
	if req.Pod != nil && m.podCommand == nil {
		err = errors.New("pod shell unavailable")
	} else if req.Pod != nil {
		cmd, err = m.podCommand(ctx, *req.Pod, req.Container)
	} else {
		cmd, err = shell(req.Directory)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.live[req.ID] != s {
		return errClosed
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		delete(m.live, req.ID)
		return err
	}
	cmd.Env = append(cmd.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=KuiGo")
	file, err := pty.StartWithSize(cmd, ws)
	if err != nil {
		delete(m.live, req.ID)
		return errors.New("cannot start terminal. Check the shell or kubectl executable.")
	}
	if err := unix.SetNonblock(int(file.Fd()), true); err != nil {
		file.Close()
		cmd.Process.Kill()
		cmd.Wait()
		delete(m.live, req.ID)
		return err
	}
	s.cmd, s.file = cmd, file
	go func() { _ = cmd.Wait(); close(s.done) }()
	return nil
}

func (m *Manager) lookup(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.live[id]
	if s == nil || s.file == nil {
		return nil, errClosed
	}
	return s, nil
}

// Control keeps the descriptor alive during poll, including a concurrent Stop.
func (s *session) control(fn func(int) error) error {
	raw, err := s.file.SyscallConn()
	if err != nil {
		return errClosed
	}
	var opErr error
	if err = raw.Control(func(fd uintptr) { opErr = fn(int(fd)) }); err != nil {
		return errClosed
	}
	return opErr
}

// Read is pull-based. Each call consumes at most one chunk after xterm has
// rendered the last. Base64 preserves escape sequences and split UTF-8 bytes.
func (m *Manager) Read(id string) (Frame, error) {
	s, err := m.lookup(id)
	if err != nil {
		return Frame{}, err
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	var frame Frame
	err = s.control(func(fd int) error {
		ready, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 350)
		if err == unix.EINTR || ready == 0 && err == nil {
			return nil
		}
		if err != nil {
			return err
		}
		buf := make([]byte, 32<<10)
		n, err := unix.Read(fd, buf)
		if n > 0 {
			frame.Data = base64.StdEncoding.EncodeToString(buf[:n])
		}
		if err == unix.EAGAIN || err == unix.EIO || err == unix.EINTR {
			return nil
		}
		return err
	})
	if err != nil {
		return Frame{}, err
	}
	if frame.Data == "" {
		select {
		case <-s.done:
			frame.Exited = true
			frame.Code = s.cmd.ProcessState.ExitCode()
			m.Stop(id)
			return frame, nil
		default:
		}
	}
	if s.local && time.Since(s.checked) > 250*time.Millisecond {
		frame.Directory = currentDirectory(s.cmd.Process.Pid)
		s.checked = time.Now()
	}
	return frame, nil
}

func (m *Manager) Write(id, data string) error {
	if len(data) > 1<<20 {
		return errors.New("paste is too large")
	}
	s, err := m.lookup(id)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	remaining := []byte(data)
	for len(remaining) > 0 {
		err = s.control(func(fd int) error {
			n, err := unix.Write(fd, remaining)
			if n > 0 {
				remaining = remaining[n:]
			}
			return err
		})
		if err == unix.EAGAIN || err == unix.EINTR {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) Resize(id string, cols, rows uint16) error {
	ws, err := size(cols, rows)
	if err != nil {
		return err
	}
	s, err := m.lookup(id)
	if err != nil {
		return err
	}
	return s.control(func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Col: ws.Cols, Row: ws.Rows})
	})
}

func (m *Manager) Stop(id string) {
	m.mu.Lock()
	s := m.live[id]
	if s == nil {
		m.mu.Unlock()
		return
	}
	m.workers.Add(1)
	defer m.workers.Done()
	delete(m.live, id)
	m.mu.Unlock()
	s.cancel()
	if s.file == nil {
		return
	}
	// The foreground job can be in a different process group from its shell.
	_ = s.control(func(fd int) error {
		if pgid, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err == nil && pgid > 1 && pgid != unix.Getpgrp() {
			_ = unix.Kill(-pgid, unix.SIGHUP)
		}
		return nil
	})
	_ = s.cmd.Process.Kill()
	_ = s.file.Close()
	<-s.done
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	ids := make([]string, 0, len(m.live))
	for id := range m.live {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
	m.workers.Wait()
}
