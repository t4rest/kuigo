// Package kubectl invokes a local executable with fixed read-only operations.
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

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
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

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func (c *Client) Resolve(ctx context.Context, scope kubernetes.Scope) (kubernetes.Scope, error) {
	if scope.Context == "" {
		data, err := c.run(ctx, "config", "current-context")
		if err != nil {
			return scope, err
		}
		scope.Context = strings.TrimSpace(string(data))
		if !kubernetes.ValidContext(scope.Context) {
			return scope, errors.New("no current Kubernetes context. Specify --context or configure kubectl.")
		}
	}
	if scope.Namespace == "" {
		data, err := c.run(ctx, "config", "view", "--minify", "--context="+scope.Context, "-o", "jsonpath={.contexts[0].context.namespace}")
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

func (c *Client) Get(ctx context.Context, scope kubernetes.Scope, name string) ([]byte, error) {
	args := []string{"get", "pods"}
	if name != "" {
		args = append(args, name)
	}
	return c.run(ctx, append(args, "--context="+scope.Context, "-n", scope.Namespace, "-o", "json")...)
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

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.path, args...)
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
	stdout, stderr := limitedBuffer{limit: 32 << 20}, limitedBuffer{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, commandError(stderr.buf.String())
	}
	if stdout.exceeded {
		return nil, errors.New("pod data exceeded 32 MiB. Try a smaller namespace.")
	}
	return stdout.buf.Bytes(), nil
}

// Keep raw stderr, which may include credentials, out of both events and logs.
func commandError(stderr string) error {
	msg := strings.ToLower(stderr)
	switch {
	case strings.Contains(msg, "forbidden"):
		return errors.New("access denied. Check permission to read pods in this namespace.")
	case strings.Contains(msg, "unauthorized"), strings.Contains(msg, "logged in"), strings.Contains(msg, "getting credentials"):
		return errors.New("authentication failed. Refresh your kubectl credentials and try again.")
	case strings.Contains(msg, "context") && (strings.Contains(msg, "not exist") || strings.Contains(msg, "not found") || strings.Contains(msg, "not set") || strings.Contains(msg, "no context") || strings.Contains(msg, "cannot locate")):
		return errors.New("Kubernetes context not found. Check --context and your kubeconfig.")
	case strings.Contains(msg, "notfound"), strings.Contains(msg, "not found"):
		return errors.New("resource not found. Refresh the pod list and try again.")
	case strings.Contains(msg, "connection"), strings.Contains(msg, "timeout"), strings.Contains(msg, "no such host"), strings.Contains(msg, "unable to connect"):
		return errors.New("cannot reach the Kubernetes API. Check your connection and context.")
	default:
		return errors.New("kubectl failed. Check the executable, kubeconfig and credentials in your terminal.")
	}
}
