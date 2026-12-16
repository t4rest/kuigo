# KuiGo

KuiGo turns `kubectl get pods` into a sortable table in a native macOS
window. Select a pod to inspect its status, containers, and YAML alongside
the original command. Press **Esc** to return to the prompt without losing
your place.

KuiGo was inspired by [Kui](https://github.com/kubernetes-retired/kui)
and its approach to combining a command line with interactive results.
This implementation uses Go, Wails v3, React, and TypeScript.

## What works in V0.1

- List pods in the current context or specify a context and namespace.
- Sort by name, readiness, status, restart count, or age.
- Inspect a pod with a click or **Enter**. If the pod has been replaced,
  KuiGo asks you to refresh the list.
- Cancel a running command with **Ctrl+C**, recall the last command with
  **↑** at an empty prompt, or rerun a previous result.
- Choose a light or dark theme and configure the path to `kubectl`.

V0.1 is read-only. The prompt accepts the pod-list commands below. Shell
commands, watches, logs, and resource changes are planned for later releases.

## Build and run

Use macOS 13 or later with Xcode Command Line Tools, Go 1.26+, Node.js 22.12+
or a compatible newer release, and npm. For live data, install `kubectl` and
configure access to a cluster where you can list and get pods.

```sh
git clone https://github.com/t4rest/kuigo.git
cd kuigo
make setup
make run
```

`make setup` installs the pinned Wails CLI and frontend dependencies.
`make run` builds and opens the locally signed `bin/kuigo.app`.
If macOS cannot find `kubectl`, open **Settings** and enter the absolute
path printed by `command -v kubectl`.

## Try it

Type one of these commands in KuiGo. Replace `demo` and `minikube` with
your own namespace and context.

```sh
kubectl get pods
kubectl get pods -n demo
kubectl get pods --context minikube -n demo
```

**Without a cluster**, run `make demo` from the repository. This launches
a separate session with a local fixture and temporary preferences. Try
`kubectl get pods` to see two sample pods, `kubectl get pods -n empty` for
an empty result, or `kubectl get pods -n slow` to test cancellation.

## Local data

KuiGo uses your local `kubectl` and reads its current context and namespace.
Command flags apply to one run and leave kubeconfig unchanged. The app keeps
up to 50 command blocks in memory. It stores the theme and executable path
in `~/Library/Application Support/KuiGo/kuigo.db` and writes lifecycle logs
to `~/Library/Logs/KuiGo/app.log`. Pod manifests may contain sensitive values.
Review them before sharing.

## Development

| Command | Purpose |
| --- | --- |
| `make dev` | Start Wails and Vite with hot reload |
| `make bindings` | Regenerate the TypeScript client after Go service changes |
| `make test` | Run Go and React tests offline |
| `go test -race ./...` | Check Go concurrency |
| `make build` | Compile the desktop binary |
| `make package` | Create and verify the macOS app bundle |

To test the installed CLI against a temporary local API server with its
own kubeconfig, run the optional integration test.

```sh
KUIGO_TEST_KUBECTL="$(command -v kubectl)" go test ./internal/infrastructure/kubectl -run TestLocalCLI -v
```

Read the [architecture](docs/architecture.md) and
[development plan](docs/development-plan.md) for implementation details
and future milestones.
