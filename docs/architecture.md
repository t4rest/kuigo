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
| [UI components](../frontend/src/components/) and [theme](../frontend/src/styles.css) | React, TypeScript, Vite, Tailwind, light and dark tokens, and shared controls. TanStack Query handles preferences and pod reads. |
| [Database](../internal/infrastructure/database/) and [migrations](../migrations/) | Use SQLite with embedded Goose migrations for preferences. Keep command history in memory. |

## Kui source map

V0.1 implements a single pane and a read-only pod workflow. Sessions,
interactive terminals, and watches are future milestones.

| Kui source | Proposed destination in `kuigo/` |
| --- | --- |
| [REPL](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/repl/exec.ts), [command resolution](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/commands/resolution.ts), [plugins](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/packages/core/src/plugins) | `internal/modules/commands` dispatches to built-in Go handlers and returns typed results. |
| [Tabs and history](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-core-support/src), [tab state](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/tab-state.ts) | `internal/modules/sessions` owns panes, working directories, history, and Kubernetes selections. |
| [Default client](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-client-default/src/index.tsx), [shared views](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-client-common/src/components) | `frontend/src/features/terminal`, `resources`, and `settings` render blocks, sortable rows, the sidecar detail panel, and preferences. |
| [Kubernetes commands](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/controller/kubectl), [resource models](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl-core/src), [detail modes](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/lib/view/modes) | `internal/modules/kubernetes` maps resources to summaries and actions. `internal/infrastructure/kubectl` runs the local CLI. |
| [Shell dispatch](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-bash-like/src/lib/cmds/catchall.ts) and [PTY sessions](https://github.com/kubernetes-retired/kui/tree/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-bash-like/src/pty) | `internal/infrastructure/process` handles child processes. Add `pty` for interactive sessions and a terminal renderer such as xterm.js in the webview. |

## One command from prompt to detail panel

1. React creates a block in the active pane, subscribes to events, and calls
   `CommandService.Start` with the pane ID, a unique run ID, and the input.
2. Go resolves the command and captures the effective context and namespace.
   Explicit flags override pane defaults for that run. Switching tabs leaves
   the user's kubeconfig unchanged, a deliberate change from Kui's tab restore.
3. For `kubectl get pods -n demo` on context `local`, the adapter runs the local `kubectl` with
   arguments `["get", "pods", "--context=local", "-n", "demo", "-o", "json"]`.
   Parse the JSON into rows. Reject unsupported flags.
   Never infer resource identity from aligned terminal text.
4. Go emits a table result. Each row carries the originating context,
   namespace, pod name, and UID. Selecting a row requests details
   for that reference. If the name now points to a different UID, explain the change
   and require a new selection.
5. React keeps the table in the transcript and opens the details beside it.
   Closing the panel restores keyboard focus to the prompt.

Start with the installed `kubectl` so existing kubeconfig and authentication
workflows can be tested early. Keep command execution behind an adapter.
Consider a direct Go Kubernetes client if watch reliability or measured
latency warrants it.

## Execution and storage boundaries

- **Lifecycle.** Each pod request has a 45-second deadline. Settings calls
  have a ten-second deadline. Ctrl+C cancels the active command. Closing
  details cancels its query. App shutdown cancels and waits for all workers.
- **Events.** Subscribe before starting a command. Each accepted run emits one
  `command:result` event with pane ID, run ID, sequence, final state, and
  either a table or an error message. Ignore stale run IDs. Keep at most
  50 blocks and reject CLI output larger than 32 MiB.
- **Execution.** Construct arguments from the supported command grammar.
  Invoke the executable directly and never retry a failed command through a
  shell. Parse pod data as JSON and convert the selected resource to YAML
  only after verifying its UID.
- **Local data.** Store preferences in `~/Library/Application Support/KuiGo/kuigo.db`
  and lifecycle logs in `~/Library/Logs/KuiGo/app.log`. Set `KUIGO_DATA_DIR`,
  `KUIGO_DB_PATH`, and `KUIGO_LOG_DIR` to override paths. Keep transcripts,
  manifests, credentials, and raw Kubernetes errors out of application logs.
