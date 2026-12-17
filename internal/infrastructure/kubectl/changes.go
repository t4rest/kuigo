package kubectl

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/t4rest/kuigo/internal/modules/changes"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

// Use stdin for manifests. Never pass credentials or manifest text through argv.
func (c *Client) Mutate(ctx context.Context, change changes.Mutation, dry bool) ([]byte, error) {
	if os.Getenv("KUIGO_DEMO") == "1" {
		return demo.mutate(ctx, c, change, dry)
	}
	ref := change.Target
	args := []string{change.Operation, "--context=" + ref.Context}
	if change.Operation == "delete" {
		if dry || ref.UID == "" || change.Version == "" {
			return nil, changes.ErrConflict
		}
		path := corePath(ref.Namespace, ref.Resource)
		if ref.Resource == "deployments" {
			path = "/apis/apps/v1/namespaces/" + ref.Namespace + "/deployments"
		}
		options, err := json.Marshal(map[string]any{
			"apiVersion": "v1", "kind": "DeleteOptions",
			"preconditions": map[string]string{"uid": ref.UID, "resourceVersion": change.Version},
		})
		if err != nil {
			return nil, err
		}
		return c.runInput(ctx, ref.Directory, options, append(args, "--raw="+path+"/"+ref.Name, "-f", "-")...)
	}
	switch change.Operation {
	case "create":
	case "apply":
		args = append(args, "--server-side", "--field-manager=kuigo")
	case "edit":
		args[0] = "replace"
	default:
		return nil, errors.New("unsupported resource operation")
	}
	if !kubernetes.ClusterScoped(ref.Resource) {
		args = append(args, "-n", ref.Namespace)
	}
	if dry {
		args = append(args, "--dry-run=server")
	}
	args = append(args, "-f", "-", "-o", "json")
	return c.runInput(ctx, ref.Directory, change.Body, args...)
}
