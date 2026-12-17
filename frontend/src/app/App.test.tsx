import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, expect, it, vi } from "vitest";
import * as api from "../api/commands";
import * as changes from "../api/changes";
import * as launches from "../api/launch";
import * as pty from "../api/terminal";
import * as settings from "../api/settings";
import App from "./App";

vi.mock("../api/launch", () => ({ listen: vi.fn() }));
vi.mock("../api/changes", () => ({ preview: vi.fn(), confirm: vi.fn(), cancel: vi.fn() }));
vi.mock("../api/terminal", () => ({
  open: vi.fn(), read: vi.fn(), stop: vi.fn(), resize: vi.fn(), write: vi.fn(),
}));
vi.mock("@xterm/addon-fit", () => ({ FitAddon: class { fit() {} } }));
vi.mock("@xterm/xterm", () => ({
  Terminal: class {
    cols = 80;
    rows = 24;
    options = {};
    element?: HTMLElement;
    input?: (data: string) => void;
    onData(callback: (data: string) => void) {
      this.input = callback;
      return { dispose() {} };
    }
    onResize() { return { dispose() {} }; }
    open(element: HTMLElement) { this.element = element; }
    paste(data: string) { this.input?.(data); }
    loadAddon() {}
    focus() {}
    dispose() {}
    write(data: Uint8Array, done: () => void) {
      this.element!.textContent = new TextDecoder().decode(data);
      done();
    }
  },
}));
vi.mock("../api/commands", () => ({
  start: vi.fn(),
  cancel: vi.fn(),
  onResult: vi.fn(),
  choices: vi.fn(),
  inspect: vi.fn(),
  startLogs: vi.fn(),
  listEvents: vi.fn(),
}));
vi.mock("../api/settings", () => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  errorMessage: (err: Error) => err.message,
}));

const scope = { context: "local-demo", namespace: "demo", directory: "", resource: "pods" };
const pod = {
  ...scope, ip: "", type: "", ports: "", updated: 0, available: 0, roles: "", version: "", name: "api-01", uid: "001", status: "Running",
  restarts: 0, ready: 1, total: 1, created: 1780482360,
};
const worker = { ...pod, name: "worker-02", uid: "002", restarts: 3 };
const table = { ...scope, format: "", output: "", rows: [pod, worker] };
const listeners = new Set<(result: api.Result) => void>();
function receive(result: api.Result) {
  listeners.forEach(listener => listener(result));
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(launches.listen).mockReturnValue(() => {});
  vi.mocked(changes.cancel).mockResolvedValue(undefined);
  vi.mocked(changes.confirm).mockResolvedValue(undefined);
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  vi.mocked(pty.open).mockResolvedValue(undefined);
  vi.mocked(pty.write).mockResolvedValue(undefined);
  vi.mocked(pty.stop).mockResolvedValue(undefined);
  vi.mocked(pty.read).mockImplementation(() => new Promise(() => {}));
  vi.mocked(settings.getSettings).mockResolvedValue({ theme: "dark", kubectlPath: "" });
  vi.mocked(settings.updateSettings).mockImplementation(async prefs => prefs);
  vi.mocked(api.onResult).mockImplementation(fn => {
    listeners.add(fn);
    return () => { listeners.delete(fn); };
  });
  vi.mocked(api.choices).mockImplementation(async (_, field) =>
    field === "context" ? ["local-demo", "minikube"] : ["demo", "staging"]);
  vi.mocked(api.start).mockResolvedValue(undefined);
  vi.mocked(api.cancel).mockResolvedValue(undefined);
  vi.mocked(api.startLogs).mockResolvedValue(undefined);
  vi.mocked(api.listEvents).mockResolvedValue([]);
  vi.mocked(api.inspect).mockResolvedValue({
    ...worker, node: "node-a", ip: "10.1.0.1", yaml: "kind: Pod\nmetadata:\n  name: worker-02",
    containers: [{ name: "main", image: "worker:1.0", ready: true, restarts: 3, state: "Running" }],
  });
});

function setup() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={queryClient}><App /></QueryClientProvider>);
  return { user: userEvent.setup(), prompt: screen.getByRole("textbox", { name: "Command" }) };
}

function complete(values: Partial<api.Result> = {}) {
  const calls = vi.mocked(api.start).mock.calls;
  const [paneID, runID] = calls[calls.length - 1];
  act(() => receive({
    runID, paneID, text: "", directory: "", sequence: 1, state: "success", message: "", table, ...values,
  }));
  return runID;
}

it("starts focused, offers editable examples and runs only after submission", async () => {
  const { user, prompt } = setup();
  expect(prompt).toHaveFocus();
  await user.click(screen.getByText("Current namespace"));
  expect(prompt).toHaveValue("kubectl get pods");
  expect(api.start).not.toHaveBeenCalled();
  await user.keyboard(" -n demo{Enter}");
  expect(api.start).toHaveBeenCalledWith("pane-1", expect.any(String), "kubectl get pods -n demo",
    { context: "", namespace: "", directory: "" });
  expect(screen.getByText("Running")).toBeInTheDocument();
  complete({ table: { ...table, rows: [] } });
  expect(screen.getByText("No pods found in demo.")).toBeInTheDocument();
});

it("inspects a sorted row with Enter and restores focus and sort order on Escape", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "kubectl get pods{Enter}");
  complete();
  await user.click(screen.getByRole("button", { name: "Name" }));
  const first = screen.getAllByRole("row")[1];
  const button = within(first).getByRole("button", { name: "worker-02" });
  button.focus();
  await user.keyboard("{Enter}");
  expect(await screen.findByText("node-a")).toBeInTheDocument();
  expect(api.inspect).toHaveBeenCalledWith(worker, expect.any(AbortSignal));
  await user.click(screen.getByRole("button", { name: "Containers" }));
  expect(screen.getByText("worker:1.0")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "YAML" }));
  expect(screen.getByLabelText("Pod YAML")).toHaveTextContent("kind: Pod");
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("complementary")).toBeNull();
  expect(prompt).toHaveFocus();
  expect(screen.getAllByRole("row")[1]).toHaveTextContent("worker-02");
});

it("recovers from a missing pod and clears the transcript", async () => {
  vi.mocked(api.inspect).mockRejectedValueOnce(new Error("resource not found"));
  const { user, prompt } = setup();
  await user.type(prompt, "kubectl get pods{Enter}");
  complete();
  await user.click(screen.getByText("api-01"));
  expect(await screen.findByRole("alert")).toHaveTextContent("resource not found");
  await user.click(screen.getByRole("button", { name: "Close details" }));
  await user.click(screen.getByRole("button", { name: "Clear history" }));
  expect(screen.queryByRole("table")).toBeNull();
  expect(prompt).toHaveFocus();
});

it("cancels with Ctrl+C and ignores late results when rerunning", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "kubectl get pods{Enter}");
  await user.keyboard("{Control>}c{/Control}");
  const runID = complete({ state: "cancelled", table: null });
  expect(api.cancel).toHaveBeenCalledWith("pane-1", runID);
  expect(screen.getByText("Cancelled")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Run again" }));
  complete({ runID });
  expect(screen.queryByRole("table")).toBeNull();
  complete();
  expect(screen.getByRole("table")).toBeVisible();
});

it("surfaces a rejected call without blocking subsequent commands", async () => {
  vi.mocked(api.start).mockRejectedValueOnce(new Error("unavailable"));
  const { user, prompt } = setup();
  await user.type(prompt, "kubectl get pods{Enter}");
  expect(await screen.findByRole("alert")).toHaveTextContent("unavailable");
  await user.keyboard("{ArrowUp}{Enter}");
  complete();
  expect(screen.getByRole("table")).toBeVisible();
});

it("saves the CLI path and applies the stored theme", async () => {
  const { user } = setup();
  const open = screen.getByRole("button", { name: "Settings" });
  await waitFor(() => expect(open).toBeEnabled());
  await user.click(open);
  await user.click(screen.getByRole("button", { name: /light/i }));
  await user.type(screen.getByLabelText("kubectl executable"), "/tmp/kubectl");
  await user.click(screen.getByRole("button", { name: "Save settings" }));
  expect(settings.updateSettings).toHaveBeenCalledWith({ theme: "light", kubectlPath: "/tmp/kubectl" });
  await waitFor(() => expect(document.documentElement).not.toHaveClass("dark"));
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("isolates matching pod names and keeps each tab's draft, selection and namespace", async () => {
  const { user, prompt } = setup();
  const staging = { ...pod, namespace: "staging", uid: "other" };
  vi.mocked(api.inspect).mockImplementation(async ref => ({
    ...pod, ...ref, node: "node-" + ref.namespace, ip: "", containers: [], yaml: "namespace: " + ref.namespace,
  }));
  expect(api.choices).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Namespace" }));
  await user.click(await screen.findByRole("button", { name: "demo" }));
  await user.type(prompt, "k get pods{Enter}");
  complete({ table: { ...table, rows: [pod] } });
  await user.click(screen.getByText("api-01"));
  expect(await screen.findByText("node-demo")).toBeVisible();
  await user.type(prompt, "draft");
  await user.click(screen.getByRole("button", { name: "New tab" }));
  const second = screen.getByRole("textbox", { name: "Command" });
  expect(second).toHaveValue("");
  await user.click(screen.getByRole("button", { name: "Namespace" }));
  await user.click(await screen.findByRole("button", { name: "staging" }));
  await user.type(second, "k get pods{Enter}");
  complete({ table: { ...table, namespace: "staging", rows: [staging] } });
  await user.click(within(screen.getByRole("table")).getByText("api-01"));
  expect(await screen.findByText("node-staging")).toBeVisible();
  expect(vi.mocked(api.start).mock.calls.map(([pane, , , defaults]) => [pane, defaults.namespace]))
    .toEqual([["pane-1", "demo"], ["pane-2", "staging"]]);
  await user.click(screen.getByRole("button", { name: "Tab 1" }));
  expect(prompt).toHaveValue("draft");
  expect(within(screen.getByRole("complementary")).getByText("node-demo")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Tab 2" }));
  expect(within(screen.getByRole("complementary")).getByText("node-staging")).toBeVisible();
});

it("copies a split's history and working directory, then lets them diverge", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "cd /tmp{Enter}");
  complete({ directory: "/tmp", text: "/tmp", table: null });
  await user.click(screen.getByRole("button", { name: "Split right" }));
  const right = screen.getAllByRole("textbox", { name: "Command" })[1];
  expect(right).toHaveFocus();
  await user.keyboard("{ArrowUp}");
  expect(right).toHaveValue("cd /tmp");
  await user.clear(right);
  await user.type(right, "cd /{Enter}");
  expect(api.start).toHaveBeenLastCalledWith("pane-2", expect.any(String), "cd /", expect.objectContaining({directory:"/tmp"}));
  complete({ directory: "/", text: "/", table: null });
  await user.type(right, "history{Enter}");
  expect(screen.getByText(/1  cd \/tmp\n2  cd \//, { normalizer: text => text })).toBeVisible();
  await user.type(prompt, "scratch{ArrowUp}");
  expect(prompt).toHaveValue("cd /tmp");
  await user.keyboard("{ArrowDown}");
  expect(prompt).toHaveValue("scratch");
  await user.clear(prompt);
  await user.type(prompt, "k get pods{Enter}");
  expect(api.start).toHaveBeenLastCalledWith("pane-1", expect.any(String), "k get pods", expect.objectContaining({directory:"/tmp"}));
  complete();
  await user.type(prompt, "clear{Enter}");
  expect(screen.queryByRole("table")).toBeNull();
  await user.click(screen.getByRole("button", { name: "Split below" }));
  expect(screen.getAllByRole("textbox", { name: "Command" })).toHaveLength(3);
});

it("routes background results to their own pane and cancels only a closing tab", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k get pods{Enter}");
  const [paneID, runID] = vi.mocked(api.start).mock.calls[0];
  await user.click(screen.getByRole("button", { name: "New tab" }));
  await user.keyboard("k get pods -n slow{Enter}");
  const [second, slow] = vi.mocked(api.start).mock.calls[1];
  complete({ paneID, runID });
  expect(screen.queryByRole("table")).toBeNull();
  expect(api.cancel).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Close tab 2" }));
  await waitFor(() => expect(api.cancel).toHaveBeenCalledWith(second, slow));
  expect(api.cancel).toHaveBeenCalledTimes(1);
  expect(screen.getByRole("table")).toBeVisible();
});

it("completes resource names and flags and displays explicit output as text", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k get dep{Tab}");
  expect(prompt).toHaveValue("k get deployments ");
  await user.keyboard("--out{Tab}ya{Tab}{Enter}");
  expect(api.start).toHaveBeenCalledWith("pane-1", expect.any(String), "k get deployments --output yaml", expect.any(Object));
  complete({ table: { ...table, resource: "deployments", format: "yaml", output: "kind: DeploymentList", rows: [] } });
  expect(screen.getByText("kind: DeploymentList")).toBeVisible();
  expect(screen.queryByRole("table")).toBeNull();
});

it("supports manual namespace entry and resets the namespace when context changes", async () => {
  const { user, prompt } = setup();
  vi.mocked(api.choices).mockRejectedValueOnce(new Error("denied"));
  await user.click(screen.getByRole("button", { name: "Namespace" }));
  await user.type(await screen.findByRole("textbox", { name: "Find namespace" }), "restricted{Enter}");
  await user.type(prompt, "k get pods{Enter}");
  expect(api.start).toHaveBeenLastCalledWith("pane-1", expect.any(String), "k get pods", expect.objectContaining({namespace:"restricted"}));
  complete();
  await user.click(screen.getByRole("button", { name: "Context" }));
  await user.click(await screen.findByRole("button", { name: "minikube" }));
  await user.type(prompt, "k get services{Enter}");
  expect(api.start).toHaveBeenLastCalledWith("pane-1", expect.any(String), "k get services", expect.objectContaining({context:"minikube",namespace:""}));
});

it("keeps in-flight work alive when splitting and cancels only a removed pane", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k get pods{Enter}");
  const [paneID, runID] = vi.mocked(api.start).mock.calls[0];
  await user.click(screen.getByRole("button", { name: "Split right" }));
  await user.keyboard("k get nodes{Enter}");
  const [second, secondRun] = vi.mocked(api.start).mock.calls[1];
  expect(api.cancel).not.toHaveBeenCalled();
  await user.click(screen.getAllByRole("button", { name: "Close pane" })[1]);
  await waitFor(() => expect(api.cancel).toHaveBeenCalledWith(second, secondRun));
  complete({ paneID, runID });
  expect(screen.getByRole("table")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Command" })).toBe(prompt);
});

it("opens the selected resource from an all-namespaces table", async () => {
  const { user, prompt } = setup();
  const service = { ...pod, name: "gateway", resource: "services", type: "ClusterIP", ip: "10.3.2.1", ports: "443/TCP", status: "" };
  const other = { ...service, uid: "second", namespace: "staging" };
  vi.mocked(api.inspect).mockResolvedValueOnce({ ...other, node: "", containers: null, yaml: "kind: Service" });
  await user.type(prompt, "k get services -A{Enter}");
  complete({ table: { ...table, namespace: "*", resource: "services", rows: [service, other] } });
  const services = within(screen.getByRole("table", { name: "Services" }));
  await user.click(services.getByText("staging"));
  expect(api.inspect).toHaveBeenCalledWith(other, expect.any(AbortSignal));
  const detail = within(screen.getByRole("complementary", { name: "Service details" }));
  expect(await detail.findByText("443/TCP")).toBeVisible();
  expect(detail.queryByRole("button", { name: "Containers" })).toBeNull();
});

it("updates only the watch, ignores old frames, and drops a replaced selection", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k get pods{Enter}");
  complete();
  await user.type(prompt, "k get pods -w{Enter}");
  const id = complete({ state: "watching" });
  const tables = screen.getAllByRole("table");
  await user.click(within(tables[1]).getByText("worker-02"));
  expect(await screen.findByText("node-a")).toBeVisible();
  complete({ state: "disconnected", sequence: 2, message: "Disconnected. Retrying in 1s…" });
  expect(screen.getByRole("alert")).toHaveTextContent("Retrying");
  complete({ state: "watching", sequence: 3, table: { ...table, rows: [{ ...worker, uid: "new", status: "Pending" }] } });
  complete({ state: "watching", sequence: 2 });
  expect(screen.queryByRole("complementary")).toBeNull();
  expect(within(tables[0]).getByText("api-01")).toBeVisible();
  expect(within(tables[1]).getByText("Pending")).toBeVisible();
  await user.keyboard("{Control>}c{/Control}");
  expect(api.cancel).toHaveBeenCalledWith("pane-1", id);
  complete({ state: "cancelled", sequence: 4 });
  expect(listeners.size).toBe(0);
});

it("loads events on demand, switches containers, and cancels follow separately from a watch", async () => {
  const { user, prompt } = setup();
  vi.mocked(api.listEvents).mockResolvedValue([{ reason: "Scheduled", count: 2, last: 1, type: "Normal", message: "Assigned to node-a" }]);
  const main = { name: "main", image: "demo", ready: true, restarts: 3, state: "Running" };
  vi.mocked(api.inspect).mockResolvedValueOnce({ ...worker, node: "node-a", yaml: "", containers: [main, { ...main, name: "metrics" }] });
  await user.type(prompt, "k get pods -w{Enter}");
  const watch = complete({ state: "watching" });
  await user.click(screen.getByText("worker-02"));
  await user.click(await screen.findByRole("button", { name: "Events" }));
  expect(await screen.findByText("Assigned to node-a")).toBeVisible();
  expect(api.listEvents).toHaveBeenCalledWith(worker, expect.any(AbortSignal));
  await user.click(screen.getByRole("button", { name: "Logs" }));
  await user.selectOptions(screen.getByLabelText("Log container"), "metrics");
  const previous = screen.getByRole("checkbox", { name: "Previous" });
  await user.click(previous);
  expect(api.startLogs).toHaveBeenLastCalledWith("pane-1", expect.any(String), worker,
    { container: "metrics", previous: true, follow: false, tail: 200 });
  expect(screen.getByRole("button", { name: "Follow" })).toBeDisabled();
  await user.click(previous);
  await user.click(screen.getByRole("button", { name: "Follow" }));
  const [, runID] = vi.mocked(api.startLogs).mock.lastCall!;
  complete({ state: "following", runID, table: null, text: "live message" });
  expect(screen.getByLabelText("Container logs")).toHaveTextContent("live message");
  await user.keyboard("{Control>}c{/Control}");
  expect(api.cancel).toHaveBeenLastCalledWith("pane-1", runID);
  expect(api.cancel).not.toHaveBeenCalledWith("pane-1", watch);
  complete({ runID, state: "cancelled", table: null, sequence: 2, text: "live message" });
  await user.click(screen.getByRole("button", { name: "Follow" }));
  const [, follow] = vi.mocked(api.startLogs).mock.lastCall!;
  await user.click(screen.getByRole("button", { name: "Close details" }));
  await waitFor(() => expect(api.cancel).toHaveBeenCalledWith("pane-1", follow));
  expect(listeners.size).toBe(1);
  complete({ state: "cancelled", sequence: 2 });
  expect(listeners.size).toBe(0);
});

it("preserves log output on failure and cleans up both subscriptions when closing a pane", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k logs worker-02 -f{Enter}");
  complete({ state: "following", table: null, text: "message" });
  complete({ sequence: 2, state: "failed", table: null, text: "message", message: "Log stream failed" });
  expect(screen.getByRole("alert")).toHaveTextContent("Log stream failed");
  expect(screen.getByText("message")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Split right" }));
  await user.keyboard("k get pods -w{Enter}");
  const watch = complete({ state: "watching" });
  await user.click(screen.getByText("worker-02"));
  await user.click(await screen.findByRole("button", { name: "Logs" }));
  await user.click(screen.getByRole("button", { name: "Follow" }));
  const [, follow] = vi.mocked(api.startLogs).mock.lastCall!;
  await user.click(screen.getAllByRole("button", { name: "Close pane" })[1]);
  await waitFor(() => expect(api.cancel).toHaveBeenCalledWith("pane-2", follow));
  expect(api.cancel).toHaveBeenCalledWith("pane-2", watch);
  expect(listeners.size).toBe(0);
});

it("offers an unsupported command for review without submitting it to the shell", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "echo hello | cat{Enter}");
  complete({ state: "failed", message: "unsupported", offerShell: true, table: null });
  expect(pty.open).not.toHaveBeenCalled();
  vi.mocked(pty.read).mockResolvedValueOnce({ directory: "/tmp/my project", data: btoa("ready"), exited: false, code: 0 });
  await user.click(screen.getByRole("button", { name: "Open in local shell" }));
  expect(await screen.findByText("/tmp/my project")).toBeVisible();
  expect(screen.getByText("ready")).toBeVisible();
  const { id } = vi.mocked(pty.open).mock.calls[0][0];
  expect(pty.write).toHaveBeenCalledWith(id, "echo hello | cat");
  expect(pty.write).toHaveBeenCalledTimes(1);
  await user.click(screen.getByRole("button", { name: /Interrupt/ }));
  await waitFor(() => expect(pty.write).toHaveBeenLastCalledWith(id, "\x03"));
  await user.click(screen.getByRole("button", { name: "Close shell" }));
  expect(pty.stop).toHaveBeenCalledWith(id);
  expect(screen.getByRole("textbox", { name: "Command" })).toHaveFocus();
  expect(screen.getByText("echo hello | cat")).toBeVisible();
});

it("keeps the active shell across tab switches and gives a split a separate process", async () => {
  const { user } = setup();
  await user.click(screen.getByRole("button", { name: "Open local shell" }));
  await screen.findByText("Shell active");
  await user.click(screen.getByRole("button", { name: "New tab" }));
  await user.click(screen.getByRole("button", { name: "Tab 1" }));
  await user.click(screen.getByRole("button", { name: "Split right" }));
  expect(pty.stop).not.toHaveBeenCalled();
  expect(pty.open).toHaveBeenCalledTimes(1);
  await user.click(screen.getByRole("button", { name: "Open local shell" }));
  await waitFor(() => expect(pty.open).toHaveBeenCalledTimes(2));
  const [left, right] = vi.mocked(pty.open).mock.calls.map(([req]) => req.id);
  expect(left).not.toBe(right);
  await user.click(screen.getAllByRole("button", { name: "Close pane" })[1]);
  expect(pty.stop).toHaveBeenCalledWith(right);
  expect(pty.stop).not.toHaveBeenCalledWith(left);
  await user.click(screen.getByRole("button", { name: "Close tab 1" }));
  expect(pty.stop).toHaveBeenCalledWith(left);
});

it("starts exec for the selected container and reports its exit status", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "k get pods -A{Enter}");
  complete({ table: { ...table, namespace: "*" } });
  await user.click(screen.getByText("worker-02"));
  await user.click(await screen.findByRole("button", { name: "Containers" }));
  expect(pty.open).not.toHaveBeenCalled();
  vi.mocked(pty.read).mockResolvedValueOnce({ directory: "", data: "", exited: true, code: 12 });
  await user.click(screen.getByRole("button", { name: "Open shell in main" }));
  expect(await screen.findByText("Exited · 12")).toBeVisible();
  expect(pty.open).toHaveBeenCalledWith(expect.objectContaining({ pod: worker, container: "main" }));
  expect(screen.getByText("local-demo / demo / worker-02 / main")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Back" }));
  expect(screen.getByRole("table")).toBeVisible();
});

it("keeps a diff read-only and cancels a reviewed apply without writing", async () => {
  const { user } = setup();
  const review = { operation: "apply", target: worker, diff: "-old\n+new\n", token: "" };
  vi.mocked(changes.preview).mockResolvedValueOnce(review).mockResolvedValueOnce({ ...review, token: "apply-1" });
  await user.click(screen.getByRole("button", { name: "Diff or apply manifest" }));
  await user.type(screen.getByRole("textbox", { name: /YAML or JSON/ }), "kind: Pod");
  await user.click(screen.getByRole("button", { name: "Diff only" }));
  expect(await screen.findByLabelText("Resource diff")).toHaveTextContent("+new");
  expect(screen.queryByText("Confirm apply")).toBeNull();
  await user.click(screen.getByRole("button", { name: "Back" }));
  await user.click(screen.getByRole("button", { name: "Review apply" }));
  expect(await screen.findByText("Confirm apply")).toBeEnabled();
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(changes.cancel).toHaveBeenCalledWith("apply-1");
  expect(changes.confirm).not.toHaveBeenCalled();
});

it("requires the name before deletion and refreshes only the reviewed scope", async () => {
  const { user, prompt } = setup();
  const target = { ...worker, namespace: "staging", context: "selected-cluster" };
  vi.mocked(api.inspect).mockResolvedValueOnce({ ...target, resourceVersion: "12", node: "", yaml: "", containers: [] });
  vi.mocked(changes.preview).mockResolvedValueOnce({ operation: "delete", target, diff: "-pod", token: "review-1" });
  await user.type(prompt, "k get pods -A{Enter}");
  complete({ table: { ...table, namespace: "*", rows: [target] } });
  await user.click(screen.getByText("worker-02"));
  await user.click(await screen.findByRole("button", { name: "Delete" }));
  await user.click(screen.getByRole("button", { name: "Review deletion" }));
  const button = await screen.findByRole("button", { name: "Confirm delete" });
  expect(button).toBeDisabled();
  expect(changes.preview).toHaveBeenCalledWith(expect.objectContaining({ version: "12", action: "delete" }), expect.any(AbortSignal));
  expect(changes.confirm).not.toHaveBeenCalled();
  await user.type(screen.getByLabelText("Confirm resource name"), target.name);
  await user.click(button);
  expect(changes.confirm).toHaveBeenCalledWith("review-1");
  await waitFor(() => expect(api.start).toHaveBeenLastCalledWith("pane-1", expect.any(String), "k get pods",
    { directory: "", context: "selected-cluster", namespace: "staging" }));
  complete({ table: { ...table, rows: [] } });
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("keeps the draft after a rejected edit and requires a new preview", async () => {
  const { user, prompt } = setup();
  vi.mocked(changes.preview).mockResolvedValueOnce({ operation: "edit", target: worker, diff: "+edited", token: "edit-1" });
  vi.mocked(changes.confirm).mockRejectedValueOnce(new Error("Resource changed"));
  await user.type(prompt, "k get pods{Enter}");
  complete();
  await user.click(screen.getByText("worker-02"));
  await user.click(await screen.findByRole("button", { name: "Edit YAML" }));
  await user.type(screen.getByRole("textbox", { name: /YAML or JSON/ }), "edited");
  await user.click(screen.getByText("Review edit"));
  await user.click(await screen.findByText("Confirm edit"));
  expect(await screen.findByRole("alert")).toHaveTextContent("Resource changed");
  expect((screen.getByRole("textbox", { name: /YAML or JSON/ }) as HTMLTextAreaElement).value).toContain("edited");
  expect(screen.queryByText("Confirm edit")).toBeNull();
  expect(api.start).toHaveBeenCalledTimes(1);
});

it("opens a plugin request once in a separate pane without changing the original draft", async () => {
  const { user, prompt } = setup();
  await user.type(prompt, "draft");
  const [receive] = vi.mocked(launches.listen).mock.calls[0];
  const input = "kubectl get pods -l 'app in (api, demo)'";
  act(() => receive({ input, directory: "/tmp/demo project" }));
  await waitFor(() => expect(api.start).toHaveBeenCalledWith("pane-2", expect.any(String), input,
    { context: "", namespace: "", directory: "/tmp/demo project" }));
  complete();
  await user.click(screen.getByRole("button", { name: "Tab 1" }));
  expect(prompt).toHaveValue("draft");
  expect(api.start).toHaveBeenCalledTimes(1);
});
