# KuiGo

KuiGo is a graphical Kubernetes terminal for macOS. Type a familiar
`kubectl get` command, sort the result, and select a row to inspect the
resource and its YAML. Open another pane to compare two namespaces or
clusters without losing the first result.

KuiGo was inspired by [Kui](https://github.com/kubernetes-retired/kui)
and its approach to combining a command line with interactive results.
This implementation uses Go, Wails v3, React, and TypeScript.

## What works in V0.5

- Compare a manifest with the live resource. Review and confirm an apply,
  an edit, or a deletion before KuiGo submits the change.
- Run `kubectl kuigo get pods` to open a query in a new KuiGo tab.
- Open a local shell in any pane, run pipelines and editors, paste with
  ⌘V, and interrupt the foreground process with Ctrl+C.
- Select a pod and open **Containers** to start an interactive `/bin/sh`
  in a specific container.
- Watch pods with `k get pods -w`. Updates stay in the live table. KuiGo
  shows disconnections and reloads the list when the watch reconnects.
- Open **Events** for the selected resource. Open **Logs** on a pod to
  select a container, view previous logs, or follow live output.
- Open tabs and split a terminal to the right or below. Each pane has an
  independent prompt, command history, working directory, and selection.
- Pick a context and namespace per pane. Open a picker to load available
  names, or type a name directly and press Enter. Switching contexts resets
  the namespace to the new context's default.
- List and inspect pods, services, deployments, namespaces, and nodes.
  View container status for pods. Every row retains its original context,
  namespace, resource type, name, and UID.
- Use `k` as shorthand for `kubectl`. Get a named resource, filter with
  `-l`, list across namespaces with `-A`, or request `-o json` or `-o yaml`.
- Change the theme and executable path in Settings.

The graphical prompt supports read-only Kubernetes queries and the local
commands `pwd`, `cd`, `history [count]`, and `clear`. **Shell commands can
modify files and cluster resources** with your existing permissions.

## Install on a Mac

KuiGo runs on macOS 13 and later. Choose the installer for your Mac
(`arm64` for Apple silicon or `x86_64` for Intel). Quit an existing copy of
KuiGo before replacing it.

- **DMG** — Open the disk image, drag **KuiGo** to **Applications**, then
  eject the disk image and open KuiGo from Applications.
- **PKG** — Open the package and follow Installer. This installs
  `/Applications/KuiGo.app` and, by default, `/usr/local/bin/kubectl-kuigo`.
  Choose **Customize** to deselect the plugin. The package requires
  administrator access.

Install `kubectl` separately and configure your kubeconfig for live data.
The packaged app includes its frontend and Go backend. You only need the
build tools below when compiling from source.

## Build and run

Use macOS 13 or later with Xcode Command Line Tools, Go 1.26+, Node.js 22.12+
or a compatible newer release, and npm. For live data, install `kubectl` and
configure access to a cluster where you can read the resources you need.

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

## Build installers

After `make setup`, run `make installers` to create both files in `bin/`.
For just one format, run `make dmg` or `make pkg`. Filenames include the
app version and architecture, for example `KuiGo-0.5.0-macOS-arm64.dmg`.
Installers are local build outputs and are excluded from Git.

The default build uses ad hoc signatures on the executables. For public
distribution, set `DEVELOPER_ID_APPLICATION` to the full name of your
Developer ID Application identity. For the PKG also set
`DEVELOPER_ID_INSTALLER` to the Developer ID Installer identity. Run the
build again, then [notarize each distribution file and staple its ticket](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution/).
The build does not upload artifacts to Apple.

## Try it

For an offline session, run `make demo` from the repository. It opens the
app with a local fixture and temporary preferences. In the demo, try these
commands in KuiGo.

```sh
kubectl get pods
k get pods -A -l app=api
k get pod api-01 -n staging -o yaml
k get deployments --context minikube -n demo
k get service/api -n demo -o json
k get namespaces
k get nodes
```

To try a watch, run `k get pods -w`. In the demo, the restart count for
**api-01** changes every two seconds. Select **worker-02**, open **Events**,
then **Logs**. Switch between the main and metrics containers. Select
**Follow** to stream output. Ctrl+C stops the log request first. Press it
again to stop the watch. Closing the detail panel also stops its log request.

You can run logs directly in the prompt.

```sh
k get pods -A -l app=api --watch
k logs api-01 -f
k logs worker-02 -c main --previous
k logs worker-02 -c metrics --tail=50
```

The log view requests the latest 200 lines by default and retains up to
64 KiB of recent output per run. Use `--tail` with 1 to 10,000 lines.
Previous logs and follow mode are separate options. Events are loaded on
demand and can be refreshed. Live operations require the corresponding
Kubernetes permissions for pod watches, logs, and events.

To compare pods, run `k get pods -n demo`, select **api-01**, split right,
and run `k get pods -n staging`. Open **api-01** in the new pane. The names
match, but each inspector shows its own namespace and UID. Use
`k get pods -n empty` for an empty result or `k get pods -n slow` to try
cancellation.

A split inherits history, directory, and scope once. New commands and changes
stay in that pane. `clear` clears the display. The eraser button clears both
the display and the pane's recall history. The rerun button submits the
original command text with the pane's current defaults.

| Shortcut | Action |
| --- | --- |
| ⌘T | New tab |
| ⌘[ / ⌘] | Previous or next tab |
| ⌘D / ⌘⇧D | Split right or below |
| ⌘L | Focus the active prompt |
| ↑ / ↓ | Browse history and return to your draft |
| Tab | Complete a command, resource, flag, format, or previously listed name |
| Ctrl+C | Cancel the active command or clear the input |
| Esc | Close details and return to the prompt |

## Review a change

Start with `make demo`. Run `k get deployments -n demo`, select **api**, and
choose **Edit YAML**. Change `spec.replicas` from 3 to 5 and click **Review edit**.
Check the context, namespace, and diff. Choose **Cancel** to discard the
review or **Confirm edit** to submit it and load a new table. Demo changes
are kept in memory until the app closes.

The **Diff or apply manifest** button beside the pane directory accepts one
YAML or JSON resource up to 1 MiB. Paste it or use **Load file**. Supported
kinds are Pod, Service, Deployment, Namespace, and Node. Try this in the demo.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  namespace: demo
spec:
  replicas: 5
```

**Diff only** displays the proposed changes. **Review apply** prepares a
server-side apply for an existing resource or a create for a missing one.
Outside demo mode, previewing a manifest or edit uses a Kubernetes server
dry run and requires the corresponding permissions. Editing replaces the
selected object. To **Delete**, review the object and type its name to enable
confirmation. A deletion can also remove dependent resources.

A confirmation expires after five minutes and can be used once. If the
object changed, refresh the list and start a new review. Earlier tables
remain snapshots. A successful submission opens a fresh result in the
reviewed scope. If the pane is busy, that result opens in a new tab.

## Launch from kubectl

From the repository, build the app and add the plugin to the current shell.

```sh
make package
export PATH="$PWD/bin:$PATH"
kubectl kuigo get pods
kubectl kuigo get deployments -n demo -l 'app in (api, worker)'
```

The launcher opens the packaged app or sends a query to the running instance.
It preserves argument boundaries and the caller's working directory. It
accepts the graphical prompt's supported Kubernetes reads. A running app
uses its own kubeconfig and preferences. This plugin leaves `kubectl kui`
in place. Set `KUIGO_APP` to a different `.app` bundle path if needed.

## Interactive shells

Choose the terminal icon **Open local shell** next to the pane directory.
The shell starts in that directory and uses your local `$SHELL`, falling
back to zsh. If you type an unsupported command in the graphical prompt,
choose **Open in local shell** to review it before pressing Enter.

Try `printf 'hello\n' | tr a-z A-Z`. Split the pane and open a second shell
to work independently. Switching tabs keeps shells alive. Use `exit` to
see the exit code or **Close shell** to return to the graphical prompt.
Shell changes to the working directory and environment stay in that process.
The shell uses its own Kubernetes defaults. Check the context and namespace
before running commands that can change a cluster.

For a container, select a pod, open **Containers**, and choose **Open /bin/sh**
under the container you want. KuiGo rechecks the UID and container and starts
`kubectl exec` with the original context, namespace, pod and container.
This requires permission to exec and a container image that includes `/bin/sh`.

In `make demo` the container session is simulated. Try `pwd`, `whoami` and
`exit`. **The local shell is real even in demo mode.** It starts zsh with
user startup files disabled and inherits the demo kubectl and kubeconfig.

## Local data

KuiGo uses your local `kubectl` and reads its current context and namespace.
Command flags apply to one run and leave kubeconfig unchanged. The app keeps
up to 50 command blocks and 100 history entries per pane in memory. It stores
the theme and executable path in `~/Library/Application Support/KuiGo/kuigo.db`
and writes lifecycle logs to `~/Library/Logs/KuiGo/app.log`.
Resource manifests, events, and logs may contain sensitive values.
Review them before sharing.

## Development

| Command | Purpose |
| --- | --- |
| `make dev` | Start Wails and Vite with hot reload |
| `make bindings` | Regenerate the TypeScript client after Go service changes |
| `make test` | Run Go and React tests offline |
| `go test -race ./...` | Check Go concurrency |
| `make build` | Compile the desktop binary |
| `make plugin` | Build `bin/kubectl-kuigo` |
| `make package` | Build the plugin and verify the macOS app bundle |
| `make installers` | Create a drag-and-drop DMG and an installer PKG with the optional plugin |

To test the installed CLI against a temporary local API server with its
own kubeconfig, run the optional integration test.

```sh
KUIGO_TEST_KUBECTL="$(command -v kubectl)" go test ./internal/infrastructure/kubectl -run TestLocalCLI -v
```

Read the [architecture](docs/architecture.md) and
[development plan](docs/development-plan.md) for implementation details
and future milestones.
