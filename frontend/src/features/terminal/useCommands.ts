import { finished, newID, subscribe } from "./run";
import { useCallback, useEffect, useRef, useState, type Dispatch } from "react";
import { start, type Result } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import type { Action, Pane } from "../../app/workspace";

export interface Block {
  id: string;
  input: string;
  result?: Pick<Result, "offerShell" | "state" | "message" | "table" | "text">;
}

const maxBlocks = 50;

export function useCommands(pane: Pane, dispatch: Dispatch<Action>) {
  const [blocks, setBlocks] = useState<Block[]>([]);
  const active = useRef<ReturnType<typeof subscribe> | null>(null);
  const [error, setError] = useState("");
  const paneID = pane.id;
  const latest = blocks[blocks.length - 1];
  const pending = !!latest && !finished(latest.result?.state ?? "");

  useEffect(() => () => active.current?.dispose(), []);

  useEffect(() => {
    // Start only on the committed mount, after React's strict mode cleanup.
    let mounted = true;
    queueMicrotask(() => { if (mounted && pane.initialCommand) run(pane.initialCommand); });
    return () => { mounted = false; };
  }, []);

  function run(input: string, scope = pane.scope) {
    if (active.current || !input.trim()) return;
    setError("");
    dispatch({ type: "history", id: paneID, input });
    if (input === "clear") {
      setBlocks([]);
      return;
    }

    const id = newID();
    const history = /^history(?:\s+(\d+))?$/.exec(input);
    if (history) {
      const lines = pane.history.map((command, index) => (index + 1) + "  " + command);
      const count = history[1] ? Number(history[1]) : lines.length;
      const text = lines.slice(Math.max(0, lines.length - count)).join("\n") || "No previous commands.";
      const result = { state: "success", message: "", table: null, text };
      setBlocks(previous => [...previous, { id, input, result }].slice(-maxBlocks));
      return;
    }

    setBlocks(previous => [...previous, { id, input }].slice(-maxBlocks));
    active.current = subscribe(paneID, id, () => start(paneID, id, input, scope), result => {
      if (finished(result.state)) active.current = null;
      if (result.directory && result.state === "success") {
        dispatch({ type: "scope", id: paneID, changes: { directory: result.directory } });
      }
      setBlocks(previous => previous.map(block => block.id === id ? { ...block, result } : block));
    });
  }

  const stop = useCallback(async () => {
    try {
      await active.current?.stop();
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  function clear() {
    if (!active.current) {
      setBlocks([]);
      setError("");
      dispatch({ type: "history", id: paneID });
    }
  }

  return { blocks, pending, run, stop, clear, error };
}
