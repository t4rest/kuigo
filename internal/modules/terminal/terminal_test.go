package terminal

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/t4rest/kuigo/internal/infrastructure/kubectl"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

func testShell(t *testing.T) (*Manager, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ENV", "/dev/null")
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("PS1", "ready> ")
	t.Setenv("KUIGO_DEMO", "")
	t.Setenv("PATH", "/bin:/usr/bin")
	m := New(nil)
	t.Cleanup(m.Close)
	return m, home
}

func openShell(t *testing.T, m *Manager, id, dir string) {
	t.Helper()
	if err := m.Open(t.Context(), Request{ID: id, Directory: dir, Columns: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	until(t, m, id, "ready> ")
}
func write(t *testing.T, m *Manager, id, text string) {
	t.Helper()
	if err := m.Write(id, text); err != nil {
		t.Fatal(err)
	}
}
func until(t *testing.T, m *Manager, id, marker string) string {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	var output strings.Builder
	for time.Now().Before(deadline) {
		frame, err := m.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		data, err := base64.StdEncoding.DecodeString(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		output.Write(data)
		if strings.Contains(output.String(), marker) {
			return output.String()
		}
		if frame.Exited {
			break
		}
	}
	t.Fatalf("missing %q in %q", marker, output.String())
	return ""
}

func TestShellIsolationAndResize(t *testing.T) {
	m, home := testShell(t)
	sub := filepath.Join(home, "with spaces")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	openShell(t, m, "a", home)
	openShell(t, m, "b", home)
	if err := m.Resize("a", 113, 38); err != nil {
		t.Fatal(err)
	}
	write(t, m, "a", "cd 'with spaces' && export KUIGO_LOCAL_TEST=blue && echo $KUIGO_LOCAL_TEST | tr a-z A-Z > result && stty size\r")
	until(t, m, "a", "38 113")
	data, err := os.ReadFile(filepath.Join(sub, "result"))
	if err != nil || string(data) != "BLUE\n" {
		t.Fatalf("redirect %q %v", data, err)
	}
	matched := false
	for i := 0; i < 5; i++ {
		f, err := m.Read("a")
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Directory, "/with spaces") {
			matched = true
			break
		}
	}
	if !matched {
		t.Error("shell directory was not updated")
	}
	write(t, m, "b", "echo other=$KUIGO_LOCAL_TEST; pwd; stty size\r")
	out := until(t, m, "b", "24 80")
	if !strings.Contains(out, "other=\r\n") || !strings.Contains(out, home) {
		t.Fatalf("leaked pane state %q", out)
	}
	write(t, m, "a", "exit 7\r")
	for {
		f, err := m.Read("a")
		if err != nil {
			t.Fatal(err)
		}
		if f.Exited {
			if f.Code != 7 {
				t.Fatalf("exit code %d", f.Code)
			}
			break
		}
	}
	if err := m.Write("a", "hi"); err == nil {
		t.Error("write accepted after exit")
	}
	write(t, m, "b", "echo still-live\r")
	until(t, m, "b", "still-live\r\nready> ")
}

func TestInterruptAndEditor(t *testing.T) {
	m, home := testShell(t)
	openShell(t, m, "one", home)
	write(t, m, "one", "sleep 30\r")
	until(t, m, "one", "sleep 30\r\n")
	time.Sleep(80 * time.Millisecond)
	write(t, m, "one", "\x03")
	until(t, m, "one", "ready> ")
	if _, err := exec.LookPath("vim"); err != nil {
		t.Skip("vim not installed")
	}
	write(t, m, "one", "vim -Nu NONE -n -i NONE -X sample.txt\r")
	until(t, m, "one", "\x1b[?1049h")
	write(t, m, "one", "iHello from PTY\x1b:wq\r")
	until(t, m, "one", "ready> ")
	data, err := os.ReadFile(filepath.Join(home, "sample.txt"))
	if err != nil || string(data) != "Hello from PTY\n" {
		t.Fatalf("editor %q %v", data, err)
	}
}

func TestPodShell(t *testing.T) {
	path, err := filepath.Abs("../../infrastructure/kubectl/testdata/kubectl")
	if err != nil {
		t.Fatal(err)
	}
	client, err := kubectl.New(path)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "args")
	t.Setenv("KUIGO_TEST_RECORD", record)
	m := New(client.PodShell)
	defer m.Close()
	pod := kubernetes.Ref{Scope: kubernetes.Scope{Context: "demo-cluster", Namespace: "demo"}, Name: "worker-02", UID: "obsolete", Resource: "pods"}
	req := Request{ID: "exec", Pod: &pod, Container: "metrics", Columns: 80, Rows: 24}
	if err := m.Open(t.Context(), req); err == nil || !strings.Contains(err.Error(), "replaced") {
		t.Fatalf("stale pod: %v", err)
	}
	pod.UID = "Pod-worker-02-demo"
	if err := m.Open(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	until(t, m, "exec", "Offline simulation")
	write(t, m, "exec", "pwd\r")
	until(t, m, "exec", "/app")
	data, err := os.ReadFile(record)
	if err != nil || !strings.Contains(string(data), "exec --context=demo-cluster -n demo worker-02 -c metrics -it -- /bin/sh") {
		t.Fatalf("wrong target %s %v", data, err)
	}
	s, _ := m.lookup("exec")
	m.Stop("exec")
	if s.cmd.ProcessState == nil || m.live["exec"] != nil {
		t.Fatal("kubectl still running")
	}
}

func TestCloseDuringOpen(t *testing.T) {
	started := make(chan struct{})
	m := New(func(ctx context.Context, _ kubernetes.Ref, _ string) (*exec.Cmd, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	done := make(chan error, 1)
	go func() {
		done <- m.Open(t.Context(), Request{ID: "starting", Pod: &kubernetes.Ref{}, Columns: 80, Rows: 24})
	}()
	<-started
	m.Close()
	if err := <-done; !errors.Is(err, errClosed) {
		t.Fatal(err)
	}
}

func TestShutdownWithBlockedIO(t *testing.T) {
	m, home := testShell(t)
	openShell(t, m, "blocked", home)
	s, _ := m.lookup("blocked")
	write(t, m, "blocked", "sleep 30\r")
	until(t, m, "blocked", "sleep 30\r\n")
	read := make(chan struct{})
	go func() { _, _ = m.Read("blocked"); close(read) }()
	time.Sleep(60 * time.Millisecond)
	m.Close()
	select {
	case <-read:
	case <-time.After(2 * time.Second):
		t.Fatal("read stuck after close")
	}
	if s.cmd.ProcessState == nil {
		t.Fatal("shell not reaped")
	}
	if err := m.Resize("blocked", 80, 24); err == nil {
		t.Fatal("resize accepted after shutdown")
	}
}
