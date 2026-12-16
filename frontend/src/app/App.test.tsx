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
  inspect: vi.fn(),
}));
vi.mock("../api/settings", () => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  errorMessage: (err: Error) => err.message,
}));

const scope = { context: "local-demo", namespace: "demo" };
const pod = {
  ...scope, name: "api-01", uid: "001", status: "Running",
  restarts: 0, ready: 1, total: 1, created: 1780482360,
};
const worker = { ...pod, name: "worker-02", uid: "002", restarts: 3 };
const table = { ...scope, rows: [pod, worker] };
let receive: (result: api.Result) => void;

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(settings.getSettings).mockResolvedValue({ theme: "dark", kubectlPath: "" });
  vi.mocked(settings.updateSettings).mockImplementation(async prefs => prefs);
  vi.mocked(api.onResult).mockImplementation(fn => {
    receive = fn;
    return () => {};
  });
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
  const runID = calls[calls.length - 1][0];
  act(() => receive({
    runID, paneID: "main", sequence: 1, state: "success", message: "", table, ...values,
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
  expect(api.start).toHaveBeenCalledWith(expect.any(String), "kubectl get pods -n demo");
  expect(screen.getByText("Running")).toBeInTheDocument();
  complete({ table: { ...scope, rows: [] } });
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
  expect(api.cancel).toHaveBeenCalledWith(runID);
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
