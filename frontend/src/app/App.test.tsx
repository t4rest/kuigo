import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, expect, it, vi } from "vitest";
import * as api from "../api/commands";
import * as settings from "../api/settings";
import App from "./App";

vi.mock("../api/commands", () => ({
  start: vi.fn(),
  cancel: vi.fn(),
  onResult: vi.fn(),
  choices: vi.fn(),
  inspect: vi.fn(),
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
