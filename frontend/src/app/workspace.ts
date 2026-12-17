import type { ShellTarget } from "../features/terminal/Shell";
import type { Scope } from "../api/commands";

export type Pane = { id: string; scope: Scope; history: string[]; initialCommand?: string; shell?: ShellTarget };
type Direction = "right" | "below";
type Layout = Pane | { direction: Direction; first: Layout; second: Layout };
type Tab = { id: number; active: string; layout: Layout };
type Workspace = { tabs: Tab[]; selected: number; next: number };
export type Action =
  | { type: "new"; input?: string; scope?: Scope }
  | { type: "select"; id: number }
  | { type: "closeTab"; id: number }
  | { type: "focus"; id: string }
  | { type: "close"; id: string }
  | { type: "split"; direction: Direction }
  | { type: "scope"; id: string; changes: Partial<Scope> }
  | { type: "shell"; id: string; target?: ShellTarget }
  | { type: "history"; id: string; input?: string };

function newTab(id: number, initialCommand?: string, defaults?: Scope): Tab {
  const active = "pane-" + id;
  const scope = defaults ?? { context: "", namespace: "", directory: "" };
  return { id, active, layout: { id: active, scope, history: [], initialCommand } };
}

export const initial: Workspace = { tabs: [newTab(1)], selected: 1, next: 2 };

function edit(layout: Layout, id: string, apply: (pane: Pane) => Layout | null): Layout | null {
  if ("id" in layout) return layout.id === id ? apply(layout) : layout;
  const first = edit(layout.first, id, apply);
  const second = edit(layout.second, id, apply);
  if (!first || !second) return first ?? second;
  return { ...layout, first, second };
}

export function workspace(state: Workspace, action: Action): Workspace {
  const { next, selected, tabs } = state;
  if (action.type === "new") {
    return { tabs: [...tabs, newTab(next, action.input, action.scope)], selected: next, next: next + 1 };
  }
  if (action.type === "select") return { ...state, selected: action.id };
  if (action.type === "closeTab") {
    if (tabs.length === 1) return state;
    const remaining = tabs.filter(tab => tab.id !== action.id);
    const neighbor = Math.max(0, tabs.findIndex(tab => tab.id === action.id) - 1);
    return { ...state, tabs: remaining, selected: action.id === selected ? remaining[neighbor].id : selected };
  }

  const updated = tabs.map(tab => {
    // Background commands can complete after the user has switched tabs.
    if (action.type === "shell" || action.type === "scope" || action.type === "history") {
      const layout = edit(tab.layout, action.id, pane => {
        if (action.type === "shell") return { ...pane, shell: action.target };
        if (action.type === "scope") return { ...pane, scope: { ...pane.scope, ...action.changes } };
        return { ...pane, history: action.input ? [...pane.history, action.input].slice(-100) : [] };
      })!;
      return { ...tab, layout };
    }
    if (tab.id !== selected) return tab;
    switch (action.type) {
      case "focus":
        return { ...tab, active: action.id };
      case "split": {
        const id = "pane-" + next;
        const layout = edit(tab.layout, tab.active, pane => ({
          direction: action.direction,
          first: pane,
          second: { id, scope: { ...pane.scope }, history: [...pane.history] },
        }))!;
        return { ...tab, active: id, layout };
      }
      case "close": {
        const layout = edit(tab.layout, action.id, () => null);
        if (!layout) return tab;
        const active = tab.active === action.id ? positions(layout)[0].pane.id : tab.active;
        return { ...tab, layout, active };
      }
    }
  });
  return { tabs: updated, selected, next: action.type === "split" ? next + 1 : next };
}

// Keep the mounted panes as siblings, even when their split tree changes.
// Moving a prompt under a new React parent would destroy its running command.
interface Position { pane: Pane; left: number; top: number; width: number; height: number }

// Weight splits by the number of rows/columns they need. Splitting the
// rightmost pane repeatedly should grow the canvas linearly.
function measure(layout: Layout): { columns: number; rows: number; ratio: number } {
  if ("id" in layout) return { columns: 1, rows: 1, ratio: 1 };
  const a = measure(layout.first);
  const b = measure(layout.second);
  if (layout.direction === "right") {
    const columns = a.columns + b.columns;
    return { columns, rows: Math.max(a.rows, b.rows), ratio: a.columns / columns };
  }
  const rows = a.rows + b.rows;
  return { rows, columns: Math.max(a.columns, b.columns), ratio: a.rows / rows };
}

export function positions(layout: Layout, left = 0, top = 0, width = 100, height = 100): Position[] {
  if ("id" in layout) return [{ pane: layout, left, top, width, height }];
  const { ratio } = measure(layout);
  if (layout.direction === "right") {
    const w = width * ratio;
    return [...positions(layout.first, left, top, w, height), ...positions(layout.second, left + w, top, width - w, height)];
  }
  const h = height * ratio;
  return [...positions(layout.first, left, top, width, h), ...positions(layout.second, left, top + h, width, height - h)];
}
