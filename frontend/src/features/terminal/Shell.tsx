import { useEffect, useRef, useState } from "react";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import { ArrowLeft, SquareTerminal, X } from "lucide-react";
import "@xterm/xterm/css/xterm.css";
import type { Ref } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import * as pty from "../../api/terminal";
import { Button } from "../../components/ui/button";
import { newID } from "./run";

export type ShellTarget = {
  directory: string;
  pod?: Ref;
  container?: string;
  draft?: string;
};

interface Props {
  target: ShellTarget;
  active: boolean;
  close: () => void;
  closePane?: () => void;
}

export default function Shell({ target, active, close, closePane }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const terminal = useRef<Terminal | null>(null);
  const [directory, setDirectory] = useState(target.directory);
  const [status, setStatus] = useState("Opening…");
  const [problem, setProblem] = useState("");
  const { pod, container } = target;
  const location = pod ? [pod.context, pod.namespace, pod.name, container].join(" / ") : directory || "~";

  useEffect(() => {
    const element = host.current!;
    const term = new Terminal({
      fontFamily: "Menlo, Monaco, monospace", fontSize: 13, lineHeight: 1.2,
      cursorBlink: true, scrollback: 5000, allowProposedApi: false,
      theme: { background: "#10131a", foreground: "#eef2f5", cursor: "#54d8b1", selectionBackground: "#36566f" },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(element);
    terminal.current = term;
    const id = newID();
    let disposed = false;
    let started = false;
    let running = false;
    let operations = Promise.resolve();

    function fail(err: unknown) {
      if (disposed) return;
      running = false;
      setProblem(errorMessage(err));
      setStatus("Disconnected");
      void pty.stop(id).catch(() => {});
    }
    // Serialize input and resize calls so a slow binding cannot reorder keys.
    function enqueue(operation: () => Promise<void>) {
      if (!running) return;
      operations = operations.then(async () => {
        if (!disposed && running) await operation();
      }).catch(fail);
    }

    const input = term.onData(text => enqueue(() => pty.write(id, text)));
    const resized = term.onResize(({ cols, rows }) => enqueue(() => pty.resize(id, cols, rows)));
    const observer = new ResizeObserver(() => {
      if (!disposed && element.clientWidth && element.clientHeight) fit.fit();
    });
    observer.observe(element);

    async function connect() {
      // Let React's development-only mount check finish before spawning a process.
      await Promise.resolve();
      if (disposed) return;
      fit.fit();
      const columns = term.cols, rows = term.rows;
      started = true;
      await pty.open({ id, directory: target.directory, columns, rows,
        pod: target.pod ?? null, container: target.container ?? "" });
      if (disposed) {
        await pty.stop(id);
        return;
      }
      running = true;
      setStatus("");
      if (columns !== term.cols || rows !== term.rows) enqueue(() => pty.resize(id, term.cols, term.rows));
      let draft = target.draft;
      while (!disposed && running) {
        const frame = await pty.read(id);
        if (disposed) return;
        if (frame.directory) setDirectory(frame.directory);
        if (frame.data) {
          const bytes = Uint8Array.from(atob(frame.data), c => c.charCodeAt(0));
          await new Promise<void>(resolve => term.write(bytes, resolve));
          if (!disposed && draft) {
            // Stage only a single line. Enter remains the user's decision.
            term.paste(draft.replace(/[\x00-\x1f\x7f-\x9f\u2028\u2029]/g, " "));
            draft = undefined;
          }
        }
        if (frame.exited) {
          running = false;
          term.options.disableStdin = true;
          setStatus("Exited · " + frame.code);
        }
      }
    }
    void connect().catch(fail);
    return () => {
      disposed = true;
      running = false;
      if (started) void pty.stop(id).catch(() => {});
      observer.disconnect();
      input.dispose();
      resized.dispose();
      term.dispose();
      terminal.current = null;
    };
  }, [target]);

  useEffect(() => {
    if (active && !problem) terminal.current?.focus();
  }, [active, problem, status]);

  return <div className="shell-session">
    <div className="shell-heading">
      <SquareTerminal size={16} />
      <strong>{pod ? "Pod exec" : "Local shell"}</strong>
      <span className="cwd" title={location}>{location}</span>
      <Button size="sm" variant="secondary" onClick={close}>
        <ArrowLeft size={14} />{status && status !== "Opening…" ? "Back" : "Close shell"}
      </Button>
      {closePane && <Button size="icon" variant="ghost" aria-label="Close pane" title="Close pane"
        onClick={closePane}><X size={15} /></Button>}
    </div>
    <div className="shell-note">{pod ? "Interactive /bin/sh in the selected container. Commands can change the pod."
      : "Local commands can change files. Shell Kubernetes defaults may differ from this pane."}</div>
    {problem && <p className="notice danger" role="alert">{problem}</p>}
    <div className="shell-viewport"><div ref={host} className="shell-host" /></div>
    <div className="shell-status">
      <span role="status">{status || (pod ? "Connected to container" : "Shell active")}</span>
      <Button size="sm" variant="ghost" disabled={!!status} onClick={() => {
        terminal.current?.input("\x03");
        terminal.current?.focus();
      }}>Interrupt ⌃C</Button>
    </div>
  </div>;
}
