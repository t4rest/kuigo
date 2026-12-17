// Package kubectl constructs arguments for Kubernetes operations.
package kubectl

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/t4rest/kuigo/internal/modules/changes"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/sessions"
)

type Client struct{ path string }

func New(path string) (*Client, error) {
	if path != "" {
		if filepath.IsAbs(path) && executable(path) {
			return &Client{path}, nil
		}
		return nil, errors.New("the kubectl path in Settings is missing or not executable")
	}
	if found, err := exec.LookPath("kubectl"); err == nil && filepath.IsAbs(found) {
		return &Client{found}, nil
	}
	// Finder may provide only the macOS system paths.
	for _, candidate := range []string{"/opt/homebrew/bin/kubectl", "/usr/local/bin/kubectl"} {
		if executable(candidate) {
			return &Client{candidate}, nil
		}
	}
	return nil, errors.New("kubectl was not found. Install it or enter its full path in Settings.")
}

// PodShell verifies the exact selection again before starting the interactive
// command. The PTY manager owns the process lifetime after the lookup.
func (c *Client) PodShell(ctx context.Context, ref kubernetes.Ref, container string) (*exec.Cmd, error) {
	if ref.Resource != "pods" || !kubernetes.ValidNamespace(container) {
		return nil, errors.New("choose a pod and container")
	}
	details, err := kubernetes.Inspect(ctx, c, ref)
	if err != nil {
		return nil, err
	}
	for _, candidate := range details.Containers {
		if candidate.Name != container {
			continue
		}
		dir, err := sessions.Directory(ref.Directory, "")
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(c.path, "exec", "--context="+ref.Context, "-n", ref.Namespace, ref.Name, "-c", container, "-it", "--", "/bin/sh")
		cmd.Dir = dir
		return cmd, nil
	}
	return nil, errors.New("container no longer exists in this pod")
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func (c *Client) Resolve(ctx context.Context, scope kubernetes.Query) (kubernetes.Query, error) {
	if scope.Context == "" {
		data, err := c.run(ctx, scope.Directory, "config", "current-context")
		if err != nil {
			return scope, err
		}
		scope.Context = strings.TrimSpace(string(data))
		if !kubernetes.ValidContext(scope.Context) {
			return scope, errors.New("no current Kubernetes context. Specify --context or configure kubectl.")
		}
	}
	if scope.Namespace == "" && !kubernetes.ClusterScoped(scope.Resource) {
		data, err := c.run(ctx, scope.Directory, "config", "view", "--minify", "--context="+scope.Context, "-o", "jsonpath={.contexts[0].context.namespace}")
		if err != nil {
			return scope, err
		}
		scope.Namespace = strings.TrimSpace(string(data))
		if scope.Namespace == "" {
			scope.Namespace = "default"
		}
	}
	return scope, nil
}

func (c *Client) Contexts(ctx context.Context, dir string) ([]string, error) {
	data, err := c.run(ctx, dir, "config", "get-contexts", "-o", "name")
	if err != nil {
		return nil, err
	}
	var contexts []string
	for _, name := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if kubernetes.ValidContext(name) {
			contexts = append(contexts, name)
		}
	}
	return contexts, nil
}

func (c *Client) Get(ctx context.Context, q kubernetes.Query) ([]byte, error) {
	if os.Getenv("KUIGO_DEMO") == "1" {
		return demo.get(ctx, c, q)
	}
	return c.get(ctx, q)
}

func (c *Client) get(ctx context.Context, q kubernetes.Query) ([]byte, error) {
	if q.Watch {
		return c.run(ctx, q.Directory, "get", "--raw="+podURL(q, ""), "--context="+q.Context)
	}
	args := []string{"get", q.Resource}
	if q.Name != "" {
		args = append(args, q.Name)
	}
	args = append(args, "--context="+q.Context)
	if !kubernetes.ClusterScoped(q.Resource) {
		if q.Namespace == kubernetes.AllNamespaces {
			args = append(args, "-A")
		} else {
			args = append(args, "-n", q.Namespace)
		}
	}
	if q.Selector != "" {
		args = append(args, "--selector="+q.Selector)
	}
	return c.run(ctx, q.Directory, append(args, "-o", "json")...)
}

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if left := b.limit - b.buf.Len(); n > left {
		b.exceeded = true
		p = p[:left]
	}
	_, err := b.buf.Write(p)
	return n, err
}

func (c *Client) command(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	directory, err := sessions.Directory(dir, "")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, c.path, args...)
	cmd.Dir = directory
	// macOS process groups also cover credential helpers spawned by kubectl.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

func (c *Client) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return c.runInput(ctx, dir, nil, args...)
}

func (c *Client) runInput(ctx context.Context, dir string, input []byte, args ...string) ([]byte, error) {
	cmd, err := c.command(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	stdout, stderr := limitedBuffer{limit: 32 << 20}, limitedBuffer{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, commandError(stderr.buf.String())
	}
	if stdout.exceeded {
		return nil, errors.New("resource data exceeded 32 MiB. Narrow the query.")
	}
	return stdout.buf.Bytes(), nil
}

// Keep raw stderr, which may include credentials, out of both events and logs.
func commandError(stderr string) error {
	msg := strings.ToLower(stderr)
	switch {
	case strings.Contains(msg, "conflict"), strings.Contains(msg, "alreadyexists"), strings.Contains(msg, "precondition failed"):
		return changes.ErrConflict
	case strings.Contains(msg, "invalid"), strings.Contains(msg, "unprocessable entity"):
		return errors.New("Kubernetes rejected this request. Check the manifest and immutable fields.")
	case strings.Contains(msg, "forbidden"):
		return errors.New("access denied. Check permissions for this resource.")
	case strings.Contains(msg, "unauthorized"), strings.Contains(msg, "logged in"), strings.Contains(msg, "getting credentials"):
		return errors.New("authentication failed. Refresh your kubectl credentials and try again.")
	case strings.Contains(msg, "context") && (strings.Contains(msg, "not exist") || strings.Contains(msg, "not found") || strings.Contains(msg, "not set") || strings.Contains(msg, "no context") || strings.Contains(msg, "cannot locate")):
		return errors.New("Kubernetes context not found. Check --context and your kubeconfig.")
	case strings.Contains(msg, "notfound"), strings.Contains(msg, "not found"):
		return changes.ErrMissing
	case strings.Contains(msg, "previous terminated container"), strings.Contains(msg, "previous container"):
		return errors.New("previous container logs are unavailable")
	case strings.Contains(msg, "is waiting to start"):
		return errors.New("container is waiting to start")
	case strings.Contains(msg, "too old resource version"), strings.Contains(msg, "resourceexpired"), strings.Contains(msg, "serviceunavailable"):
		return kubernetes.ErrDisconnected
	case strings.Contains(msg, "unexpected eof"), strings.Contains(msg, "stream error"), strings.Contains(msg, "connection"), strings.Contains(msg, "timeout"), strings.Contains(msg, "no such host"), strings.Contains(msg, "unable to connect"):
		return kubernetes.ErrDisconnected
	default:
		return errors.New("kubectl failed. Check the executable, kubeconfig and credentials in your terminal.")
	}
}
