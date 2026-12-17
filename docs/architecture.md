# KuiGo architecture

KuiGo is a standalone Go module with a React webview. The project takes its
interaction model from [Kui](https://github.com/kubernetes-retired/kui).
The source map below points to the reference revision used for the rewrite.

## Desktop application

| Code | Responsibility |
| --- | --- |
| [Go module](../go.mod), [frontend dependencies](../frontend/package.json), [Makefile](../Makefile) | Keep the Wails Go module, CLI, and JS runtime on 3.1.0. Build with Go 1.26+ and Node.js. |
| [Desktop entry point](../main.go) and [build tasks](../Taskfile.yml) | Embed the Vite build in one macOS app. Register services at startup. Cancel commands and close resources once on shutdown. |
| [Go services](../internal/app/services.go) and [frontend API](../frontend/src/api/) | Keep Wails imports in `main.go` and `internal/app`. Regenerate bindings with `make bindings`. Wrap calls and event subscriptions in `frontend/src/api/`. |
| [UI components](../frontend/src/components/) and [theme](../frontend/src/styles.css) | React, TypeScript, Vite, Tailwind, light and dark tokens, and shared controls. TanStack Query handles preferences, context and namespace lists, and resource details. |
| [Database](../internal/infrastructure/database/) and [migrations](../migrations/) | Use SQLite with embedded Goose migrations for preferences. Keep command history in memory. |

## Kui source map

V0.5 includes multiple panes, resource inspection, live pod watches, events,
logs, local and container shells, resource changes, and a kubectl plugin.

| Kui source | Proposed destination in `kuigo/` |
| --- | --- |
| [REPL](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/repl/exec.ts), [command resolution](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/commands/resolution.ts), [plugins](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/plugins) | `internal/modules/commands` dispatches to built-in Go handlers and returns typed results. |
| [Tabs and history](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-core-support/src), [tab state](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/tab-state.ts) | [Workspace state](../frontend/src/app/workspace.ts) owns tabs, panes, history and selections. `internal/modules/sessions` resolves working directories. |
| [Default client](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-client-default/src/index.tsx), [shared views](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-client-common/src/components) | `frontend/src/features/terminal`, `resources`, and `settings` render blocks, sortable rows, the sidecar detail panel, and preferences. |
| [Kubernetes commands](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/controller/kubectl), [resource models](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl-core/src), [detail modes](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/lib/view/modes) | `internal/modules/kubernetes` maps resources to summaries and actions. `internal/infrastructure/kubectl` runs the local CLI. |
| [Shell dispatch](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-bash-like/src/lib/cmds/catchall.ts) and [PTY sessions](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-bash-like/src/pty) | [Terminal manager](../internal/modules/terminal/terminal.go) owns the PTYs. [Shell](../frontend/src/features/terminal/Shell.tsx) renders output with xterm.js. |

## Tabs and panes

Each tab owns a split tree. The UI lays out its leaf panes as stable React
siblings. Inserting a split preserves the original pane's component, input,
results, and running request. Inactive tabs remain mounted. Closing a pane
unsubscribes it and cancels its pending command, even if registration is
still in progress. Go keys running commands by both pane and run ID.

A pane holds its context, namespace and working directory in memory. Opening
a picker reads the available values on demand. The context picker runs
`kubectl config get-contexts -o name`. The namespace picker queries
namespaces for the selected context. The special namespace `*` selects
all namespaces. Cluster-scoped requests omit namespace flags. `cd` changes
the directory passed to child processes without calling `os.Chdir`.

## One command from prompt to detail panel

1. React creates a block in the active pane, subscribes to events, and calls
   `CommandService.Start` with the pane ID, a unique run ID, the input, and a snapshot of the pane scope.
2. Go resolves the command and captures the effective context and namespace.
   Explicit flags override pane defaults for that run. Switching tabs leaves
   the user's kubeconfig unchanged, a deliberate change from Kui's tab restore.
3. For `kubectl get pods -n demo` on context `local`, the adapter runs the local `kubectl` with
   arguments `["get", "pods", "--context=local", "-n", "demo", "-o", "json"]`.
   Parse the JSON into rows. Reject unsupported flags.
   Never infer resource identity from aligned terminal text.
4. Go emits a table result. Each row carries the originating context,
   namespace, directory, resource type, name, and UID. Selecting a row requests details
   for that reference. If the name now points to a different UID, explain the change
   and require a new selection.
5. React keeps the table in the transcript and opens the details beside it.
   Closing the panel restores keyboard focus to the prompt.

Start with the installed `kubectl` so existing kubeconfig and authentication
workflows can be tested early. Keep command execution behind an adapter.
Consider a direct Go Kubernetes client if watch reliability or measured
latency warrants it.

## Streaming and resource identity

A pod watch uses `kubectl get --raw` with a fixed core API path. KuiGo
constructs the path and encodes the selectors. First it reads a PodList,
then watches from the list's resource version. On a dropped connection or
expired version, KuiGo keeps the last table visible, backs off from one to
16 seconds, and relists the original scope. UID checks keep a delayed
deletion from removing a new pod with the same name.

The Events view filters on `involvedObject.uid`. The Logs view and `k logs`
check the pod UID and container before reading. Follow requests resume
using the last timestamp and skip previously seen records at that timestamp.
The client keeps 64 KiB of recent output per run. Snapshot updates are
batched at 100 ms intervals. Each stream record is limited to 4 MiB.

## Interactive sessions

Each shell has a unique session ID. A split copies the graphical defaults
and starts with a fresh prompt. Switching tabs keeps the mounted session.
Unsupported input can be transferred to the local shell as a single line
for review. The graphical dispatcher never invokes a shell on its own.

`TerminalService` exposes Open, Read, Write, Resize, and Stop. The webview
waits for xterm.js to consume a chunk before requesting the next 32 KiB.
Base64 preserves bytes across the Wails JSON boundary. Input and resize calls
run in order. On macOS the manager reads the shell directory from the process
using `proc_pidinfo`. The directory label has no effect on the graphical pane.

The pod shell reuses the inspected reference, verifies the UID and container,
then starts `kubectl exec -it` with explicit target arguments. Kubernetes
addresses exec by pod name, so replacement between the check and the exec
request is still possible. Closing a session signals the foreground process
group, terminates the local child, closes the PTY, and waits for exit.

## Reviewing and submitting changes

The [change service](../internal/modules/changes/changes.go) validates one
manifest and resolves the context and namespace. Diff, apply and edit use
a server dry run. The UI renders a unified diff after excluding status and
server bookkeeping. Deletion previews the current resource locally.
Diff-only requests and empty diffs produce no confirmation token.

A five-minute, single-use token refers to a fixed operation, client, target
and request body. The backend consumes the token before checking the live
object again. Existing resources carry UID and resourceVersion guards in
apply, replacement, and delete requests. New resources use create so a
concurrent creation produces a conflict. The adapter passes manifests on
stdin. The demo stores changes in memory, separate from the live write path.

## CLI handoff

The [plugin](../cmd/kubectl-kuigo/main.go) passes the caller's argument
array to the app without a shell. Wails single-instance notifications carry
subsequent launches and their working directories. Both paths validate the
read-only grammar. A Go queue holds requests until React subscribes and
drains them. Each request starts once in a fresh tab. The instance ID
depends on the data directory so isolated demos stay separate.

## Execution and storage boundaries

- **Lifecycle.** One-shot requests have a 45-second deadline. Watches and follows run until stopped or a terminal error occurs. Settings calls
  have a ten-second deadline. Ctrl+C cancels the active command. Closing
  details cancels its query. App shutdown cancels and waits for all workers.
- **Events.** Subscribe before starting a command. Each run sends zero or more
  `command:result` updates followed by a final result. The UI routes each
  snapshot by pane and run ID and drops stale sequence numbers. Closing a
  pane cancels its requests and removes its subscriptions. Keep at most 50
  blocks per pane and reject one-shot CLI output larger than 32 MiB.
- **Execution.** Construct arguments from the supported command grammar.
  Invoke the executable directly and never retry a failed command through a
  shell. Parse resource data as JSON. Validate the kind, name and namespace
  and check the UID when opening an existing row. Explicit JSON and YAML
  output preserve fields outside the summary model.
- **Local data.** Store preferences in `~/Library/Application Support/KuiGo/kuigo.db`
  and lifecycle logs in `~/Library/Logs/KuiGo/app.log`. Set `KUIGO_DATA_DIR`,
  `KUIGO_DB_PATH`, and `KUIGO_LOG_DIR` to override paths. Keep transcripts,
  manifests, credentials, and raw Kubernetes errors out of application logs.
