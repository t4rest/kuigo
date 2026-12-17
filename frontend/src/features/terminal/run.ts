import { cancel, onResult, type Result } from "../../api/commands";
import { errorMessage } from "../../api/settings";

export function finished(state: string) {
  return state === "success" || state === "failed" || state === "cancelled";
}

export function newID() {
  return crypto.getRandomValues(new Uint32Array(4)).join("-");
}

// Subscribe before starting. Each event is a complete snapshot, so late
// packets can be dropped without losing earlier rows or log lines.
export function subscribe(paneID: string, runID: string, start: () => Promise<void>, update: (result: Result) => void) {
  let sequence = 0;
  let closed = false;
  let stopping = false;
  const off = onResult(result => {
    if (closed || result.runID !== runID || result.paneID !== paneID || result.sequence <= sequence) return;
    sequence = result.sequence;
    if (finished(result.state)) {
      closed = true;
      off();
    }
    update(result);
  });
  const started = start();
  started.catch(err => {
    if (closed) return;
    closed = true;
    off();
    update({ paneID, runID, sequence: sequence + 1, state: "failed", message: errorMessage(err),
      text: "", table: null, directory: "" });
  });

  async function stop() {
    if (stopping || closed) return;
    stopping = true;
    try {
      await started;
      await cancel(paneID, runID);
    } catch (err) {
      stopping = false;
      if (!closed) throw err;
    }
  }
  return {
    stop,
    dispose() {
      if (closed) return;
      void stop().catch(() => {});
      closed = true;
      off();
    },
  };
}
