import { useCallback, useEffect, useRef, useState } from "react";
import { cancel, onResult, start, type Result } from "../../api/commands";
import { errorMessage } from "../../api/settings";

export interface Block {
  id: string;
  input: string;
  result?: Pick<Result, "state" | "message" | "table">;
}

const maxBlocks = 50;

export function useCommands() {
  const [blocks, setBlocks] = useState<Block[]>([]);
  const active = useRef<{ id: string; started: Promise<void> } | null>(null);
  const [error, setError] = useState("");
  const latest = blocks[blocks.length - 1];
  const pending = !!latest && !latest.result;

  const finish = useCallback((id: string, result: Block["result"]) => {
    if (active.current?.id !== id) return;
    active.current = null;
    setBlocks(previous => previous.map(block => block.id === id ? { ...block, result } : block));
  }, []);

  useEffect(() => onResult(result => finish(result.runID, result)), [finish]);

  function run(input: string) {
    if (active.current || !input.trim()) return;
    setError("");
    // Wails webviews can use a custom scheme without secure-context UUIDs.
    const id = crypto.getRandomValues(new Uint32Array(4)).join("-");
    const started = start(id, input);
    active.current = { id, started };
    setBlocks(previous => [...previous, { id, input }].slice(-maxBlocks));
    started.catch(err => finish(id, { state: "failed", message: errorMessage(err), table: null }));
  }

  const stop = useCallback(async () => {
    const current = active.current;
    if (!current) return;
    try {
      // Wait for registration to avoid racing a very early Ctrl+C.
      await current.started;
      if (active.current === current) await cancel(current.id);
    } catch (err) {
      if (active.current === current) setError(errorMessage(err));
    }
  }, []);

  function clear() {
    if (!active.current) {
      setBlocks([]);
      setError("");
    }
  }

  return { blocks, pending, run, stop, clear, error };
}
