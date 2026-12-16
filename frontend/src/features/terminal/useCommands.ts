import { useCallback, useEffect, useRef, useState, type Dispatch } from "react";
import { cancel, onResult, start, type Result } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import type { Action, Pane } from "../../app/workspace";

export interface Block {
  id: string;
  input: string;
  result?: Pick<Result, "state" | "message" | "table" | "text">;
}

const maxBlocks = 50;

export function useCommands(pane: Pane, dispatch: Dispatch<Action>) {
  const [blocks, setBlocks] = useState<Block[]>([]);
  const active = useRef<{ id: string; started: Promise<void> } | null>(null);
  const [error, setError] = useState("");
  const paneID = pane.id;
  const latest = blocks[blocks.length - 1];
  const pending = !!latest && !latest.result;

  const finish = useCallback((id: string, result: Block["result"]) => {
    if (active.current?.id !== id) return;
    active.current = null;
    setBlocks(previous => previous.map(block => block.id === id ? { ...block, result } : block));
  }, []);

  useEffect(() => {
    const off = onResult(result => {
      if (result.paneID !== paneID || active.current?.id !== result.runID) return;
      if (result.directory && result.state === "success") {
        dispatch({ type: "scope", id: paneID, changes: { directory: result.directory } });
      }
      finish(result.runID, result);
    });
    return () => {
      off();
      const current = active.current;
      active.current = null;
      if (current) void current.started.then(() => cancel(paneID, current.id)).catch(() => {});
    };
  }, [paneID, finish, dispatch]);

  function run(input: string) {
    if (active.current || !input.trim()) return;
    setError("");
    dispatch({ type: "history", id: paneID, input });
    if (input === "clear") {
      setBlocks([]);
      return;
    }

    const id = crypto.getRandomValues(new Uint32Array(4)).join("-");
    const history = /^history(?:\s+(\d+))?$/.exec(input);
    if (history) {
      const lines = pane.history.map((command, index) => (index + 1) + "  " + command);
      const count = history[1] ? Number(history[1]) : lines.length;
      const text = lines.slice(Math.max(0, lines.length - count)).join("\n") || "No previous commands.";
      const result = { state: "success", message: "", table: null, text };
      setBlocks(previous => [...previous, { id, input, result }].slice(-maxBlocks));
      return;
    }

    const started = start(paneID, id, input, pane.scope);
    active.current = { id, started };
    setBlocks(previous => [...previous, { id, input }].slice(-maxBlocks));
    started.catch(err => finish(id, { state: "failed", message: errorMessage(err), table: null, text: "" }));
  }

  const stop = useCallback(async () => {
    const current = active.current;
    if (!current) return;
    try {
      await current.started;
      if (active.current === current) await cancel(paneID, current.id);
    } catch (err) {
      if (active.current === current) setError(errorMessage(err));
    }
  }, [paneID]);

  function clear() {
    if (!active.current) {
      setBlocks([]);
      setError("");
      dispatch({ type: "history", id: paneID });
    }
  }

  return { blocks, pending, run, stop, clear, error };
}
