package kubectl

import (
	"bufio"
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

// Use the core API through kubectl to preserve list metadata.resourceVersion.
// Only these fixed paths are supported. The prompt cannot pass a raw URL.
func corePath(namespace, resource string) string {
	if namespace == "" || namespace == kubernetes.AllNamespaces {
		return "/api/v1/" + resource
	}
	return "/api/v1/namespaces/" + url.PathEscape(namespace) + "/" + resource
}

func podURL(q kubernetes.Query, version string) string {
	params := url.Values{}
	if q.Selector != "" {
		params.Set("labelSelector", q.Selector)
	}
	if q.Name != "" {
		params.Set("fieldSelector", "metadata.name="+q.Name)
	}
	if version != "" {
		params.Set("watch", "true")
		params.Set("resourceVersion", version)
	}
	path := corePath(q.Namespace, "pods")
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	return path
}

func (c *Client) WatchPods(ctx context.Context, q kubernetes.Query, version string, yield func([]byte) error) error {
	return c.stream(ctx, q.Directory, yield, "get", "--raw="+podURL(q, version), "--context="+q.Context)
}

func (c *Client) Events(ctx context.Context, ref kubernetes.Ref) ([]byte, error) {
	path := corePath(ref.Namespace, "events") + "?fieldSelector=" + url.QueryEscape("involvedObject.uid="+ref.UID)
	return c.run(ctx, ref.Directory, "get", "--raw="+path, "--context="+ref.Context)
}

func (c *Client) Logs(ctx context.Context, ref kubernetes.Ref, opts kubernetes.LogOptions, since string, yield func([]byte) error) error {
	args := []string{"logs", ref.Name, "--context=" + ref.Context, "-n", ref.Namespace, "-c", opts.Container, "--timestamps=true"}
	if since == "" {
		args = append(args, "--tail="+strconv.Itoa(opts.Tail))
	} else {
		args = append(args, "--since-time="+since)
	}
	if opts.Previous {
		args = append(args, "--previous")
	}
	if opts.Follow {
		args = append(args, "--follow")
	}
	return c.stream(ctx, ref.Directory, yield, args...)
}

func (c *Client) stream(parent context.Context, dir string, yield func([]byte) error, args ...string) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	cmd, err := c.command(ctx, dir, args...)
	if err != nil {
		return err
	}
	stderr := limitedBuffer{limit: 64 << 10}
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("cannot open kubectl stream")
	}
	if err = cmd.Start(); err != nil {
		return errors.New("cannot start kubectl stream")
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	for scanner.Scan() {
		if err = yield(scanner.Bytes()); err != nil {
			break
		}
	}
	if scanner.Err() != nil && err == nil {
		err = errors.New("could not read stream. Maximum record size is 4 MiB.")
	}
	if err != nil {
		cancel()
	}
	wait := cmd.Wait()
	if parent.Err() != nil {
		return parent.Err()
	}
	if err != nil {
		return err
	}
	if wait != nil {
		return commandError(stderr.buf.String())
	}
	return nil
}
