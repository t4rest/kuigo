# KuiGo rewrite plan

**Status** — V0.5 is implemented. The remaining release check is a hands-on
run of the packaged app against a disposable cluster.

Build alongside Kui so both apps can run against the same test cluster.
The next step is hands-on validation of the five milestones and a review of the remaining compatibility work.
See the [architecture](architecture.md) for the source map and Go/Wails
boundaries.

## V0.1 — From a prompt to a pod

Deliver one complete read-only workflow before expanding the command set.
Each step should be a small, independently testable change.

| Step | Work in `kuigo/` | Done when |
| --- | --- | --- |
| 1. Desktop | Set up the desktop `main.go`, `go.mod`, Makefile, Taskfiles, `build/`, and Vite setup. Rename imports, bundle metadata, storage paths, and dev port. Generate fresh bindings. | A clean checkout can build `bin/kuigo.app`. It opens to a focused prompt without a cluster or a running dev server. |
| 2. Preferences | Add `internal/config`, logging, database, `migrations/00001_settings.sql`, and the settings service. Adapt the theme controls. | Theme survives restart. Reopening the database is safe. Migration errors are visible. Storage is isolated from other apps. |
| 3. Command blocks | Add one pane, `CommandService.Start` and `Cancel`, a Go dispatcher, and a fake runner. Wire the API wrappers and transcript. | A test command shows pending, output, and exit state in one block. Ctrl+C cancels it and the next command works. |
| 4. Pod list | Support `kubectl get pods` with optional `--context` and `-n`. Resolve the CLI from a configured path or PATH. Decode a synthetic PodList first, then wire the real process. Reject unsupported syntax with a helpful message. | Rows show name, readiness, status, restarts, and age. Sorting keeps row identity. Empty results, missing CLI, invalid context, access denied, and malformed output are distinct states. |
| 5. Details | Add a resource service and sidecar with summary, containers, and read-only YAML. Support click, Enter, and Escape. | Selecting a sorted row opens the right pod. A vanished pod shows a recoverable error. Closing the sidecar preserves the table and restores focus. |
| 6. Package | Run the checks below from a clean checkout. Open the packaged app from Finder as well as from the terminal. | CLI discovery works in both launch environments or offers a path setting. Quitting during a command leaves no child process. |

**Demo** — In a disposable namespace called `demo` with two pods, run
`kubectl get pods -n demo`. Compare names and readiness with the CLI, reverse
the sort, open the first row with Enter, check its namespace and YAML, then
press Escape and rerun. Repeat with an empty namespace. Use synthetic
fixtures for the same scenarios in automated tests.

## V0.2 — Multiple sessions and more resources

- [x] Add tabs and splits with per-pane prompt, history, working directory,
      context, and namespace. Copy history when splitting, then let it diverge.
      Add `clear`, `history`, rerun, completion, and the `k` alias.
- [x] Add context and namespace selectors, `-A`, label filters, named lookups,
      and explicit JSON/YAML output. Cover namespaces, services, deployments,
      and nodes. Handle cluster-scoped resources without a namespace.
- [x] Verify two pods with the same name in different namespaces open the
      correct details after a tab switch. Check kubeconfig is unchanged.

## V0.3 — Watches, events, and logs

- [x] Implement `kubectl get pods -w`, live table updates, and a visible
      disconnected state. Relist on reconnect and reconcile by UID. A previous
      one-shot result must remain unchanged.
- [x] Add Events and Logs to the sidecar. Support container selection, previous
      logs, and follow mode. Show stream errors in the owning block.
- [x] Test delete/recreate with the same name, interrupted streams, high output,
      Ctrl+C, closing a pane, and quitting while following logs. Verify that
      inactive streams release their workers and subscriptions.

## V0.4 — Interactive terminal

- [x] Connect a Go pseudo-terminal to the webview. Add input, resize, paste,
      signals, exit status, and per-pane shell sessions. Offer to open an
      unrecognized command in shell mode. Show the shell's active directory
      and make clear that its Kubernetes defaults can differ from the pane's.
- [x] Test `cd` with spaces, environment changes, pipes, redirects, and a
      full-screen editor. Verify one pane cannot change another pane's shell.
- [x] Add interactive `kubectl exec` with explicit context, namespace, pod,
      and container. Confirm that closing the session ends the local process.

## V0.5 — Resource changes and CLI launch

- [x] Add diff, apply, edit, and delete as separate workflows. Preview the
      target and change, confirm before a graphical write, and reject stale
      selections. Test cancellation, conflicts, denied writes, and refresh.
- [x] Add a `kubectl-kuigo` launcher for `kubectl kuigo get pods`. Preserve
      argument boundaries and the caller's working directory. Test launches
      with the app closed and already running. Leave `kubectl kui` available
      for side-by-side comparison.

## Remaining compatibility work

Track each item against a concrete user workflow before declaring parity.

| Area | Next decision or test |
| --- | --- |
| Kubernetes extensions | Compare custom resources, custom columns, `describe`, `explain`, `top`, Helm, Krew, and OpenShift against the corresponding Kui plugins. Prioritize by use. |
| Guidebooks and plugins | Start with a read-only Markdown notebook. Inventory executable cells, Git, S3, Iter8, and MadWizard separately. Existing TypeScript plugins need a port or a compatibility design. |
| Other delivery modes | Evaluate Windows, Linux, headless CLI, and browser/proxy support independently after macOS. Each needs its own packaging and integration checks. |

## Verification and rollout

Use Kui's tests as behavior references. Recreate assertions in Go and Vitest
without depending on the Electron test harness.

| Reference in Kui | Regression to cover |
| --- | --- |
| [Ctrl+C](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-bash-like/src/test/bash-like/ctrl-c.ts) and [pod lookup](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/test/k8s2/get-pod.ts) | A cancelled command or missing pod leaves the prompt usable. |
| [Split history](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-core-support/src/test/core-support2/history-splits.ts) and [multiple tabs](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/test/k8s2/get-pod-multi-tab.ts) | Splits inherit prior history and each tab retains its own selection. |
| [Watches](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/test/k8s2/get-pods-with-watch.ts) and [log follow](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/logs/src/test/logs/logs-dash-f-via-table.ts) | Updates reach only the live block. Follow mode continues until stopped. |
| [Delete via click](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/plugins/plugin-kubectl/src/test/k8s4/delete-pod-via-click.ts) | The confirmation identifies the target. Extend coverage to prove cancel performs no write. |

Run these checks from the repository root for each release.

1. Run `make setup`, `make bindings`, and `make build` to generate the client
   and embedded frontend. Check for unexpected changes to generated files.
2. Run `make test` and `go test -race ./...`. Use a fake CLI that records
   arguments, temporary SQLite files, and mocked `src/api` calls in UI tests.
   Default tests must work offline and leave the user's cluster alone.
3. Run `make package`, launch the bundle, and repeat the milestone demo
   against a disposable cluster. Record the commands, outcomes, and remaining
   differences here before marking the milestone complete.

Keep Kui installed until the required workflows pass side by side. Use
separate app data throughout, so switching back requires no database rollback.
Review Kui's [LICENSE](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/LICENSE) and [NOTICE](https://github.com/kubernetes-retired/kui/blob/7ff787d6193a9d47adf82c32304301157a072902/NOTICE)
before redistributing any reused code or assets.

## V0.1 verification log

- A clean source export passed `make setup`, `make bindings`, `make test`,
  `go test -race ./...`, `go vet ./...`, and `make package` on Apple Silicon.
  The six React tests cover the prompt, keyboard navigation, selection,
  cancellation, reruns, error recovery, and settings.
- `TestLocalCLI` passed with a real `kubectl` executable, an isolated
  kubeconfig, and a local test API serving a pod, details, and an empty list.
- The app bundle passed ad hoc signature verification. A launch with isolated
  settings created the SQLite database and logged a clean shutdown.
- A manual check of the desktop layout and the complete workflow against a
  disposable Kubernetes cluster remains open.

## V0.2 verification log

- A clean source export passed `make setup`, `make bindings`, `make build`,
  `make test`, `go test -race ./...`, `go vet ./...`, and `make package` on
  Apple Silicon. The regenerated Wails bindings matched the committed files.
- The 13 React tests include switching between same-named pods in different
  namespaces, splitting in both directions, recalling commands, and closing
  a pane while a command is pending.
- `TestLocalCLI` used the installed `kubectl` with a local test API. It listed
  contexts, applied a label filter across namespaces, and opened same-named
  pods in alternating order. Each UID matched and the temporary kubeconfig
  stayed byte-for-byte unchanged.
- The 0.2.0 app passed ad hoc signature verification, created its settings
  database in an isolated directory, and logged a clean shutdown.
- The remaining hands-on check is to compare the two panes described in the
  [README](../README.md#try-it) on a disposable cluster. Verify layout and
  keyboard focus when switching tabs, selecting rows, and closing a split.

## V0.3 verification log

- Go tests with the race detector and `go vet ./...` passed. Coverage includes
  relisting after a 410 response, same-name replacements, reconnecting logs,
  trimming 10,000 lines of output, and shutting down a running follower.
- All 16 React tests passed, including a watch and log follow in the same
  pane, Ctrl+C, stale updates, container switching, and subscription cleanup.
- `TestLocalCLI` passed using the installed kubectl with an isolated local API.
  It verified watch selectors and resource versions, a live deletion, previous
  logs, event filtering, and unchanged kubeconfig contents.
- `make package` built the 0.3.0 macOS app. Signature verification passed.
  The app launched with isolated settings and logged a clean shutdown.
- Manual desktop testing against a disposable cluster remains open. Run a
  watch and follow logs, interrupt the connection, then verify recovery,
  stop controls, and focus after closing a split.

## V0.4 verification log

- `make test`, `go test -race ./...`, and `go vet ./...` passed. Tests with
  real local PTYs exercised shell isolation, paths containing spaces, pipes,
  redirection, environment variables, resize, Ctrl+C, exit codes, and
  shutdown during a read. Vim entered full-screen mode and saved a test file.
- The offline kubectl fixture verified the container target, stale UID
  rejection, interactive input and output, and local process shutdown.
- All 19 React tests passed. The shell tests use a simulated renderer and
  bindings to verify command review, split and tab lifecycles, and pod exec.
- `make package` built 0.4.0. Signature verification passed. The app launched
  with temporary preferences and demo data and logged a clean shutdown.
- Manual checks remain for native WebKit keyboard and paste behavior,
  resizing a full-screen editor in the app, and exec on a disposable cluster.

## V0.5 verification log

- `make test` passed with 23 React tests. The Go race detector, `go vet`,
  packaging, and ad hoc signature checks passed. The demo tests cover
  creation, apply, edit, delete, refresh, stale selections, replay,
  cancellation, and concurrent changes.
- The installed kubectl used a temporary kubeconfig and local TLS API.
  The tests checked server dry runs, UID and resource version preconditions
  on PATCH, PUT and DELETE, and a denied write. No live cluster was used.
- Two `kubectl kuigo` invocations reached the same packaged demo process.
  The first opened the app. The second passed a selector containing spaces.
  The fixture recorded each caller's distinct directory, including spaces.
  The app logged a clean shutdown.
- Native visual review and a complete workflow on a disposable cluster
  remain open. Check permission failures, admission defaults, conflicts,
  cascading deletion warnings, and refresh behavior before a public release.
