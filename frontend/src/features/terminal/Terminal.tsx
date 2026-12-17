import { lazy, Suspense, useEffect, useRef, useState, type CSSProperties, type Dispatch, type KeyboardEvent } from "react";
import { ArrowUpLeft, Box, ChevronRight, CornerDownLeft, Eraser, Layers, Network, Square, SquareTerminal, X } from "lucide-react";
import type { Action, Pane } from "../../app/workspace";
import cluster from "../../app/cluster.svg";
import { Button } from "../../components/ui/button";
import { Sidecar } from "../resources/Sidecar";
import { ScopePicker } from "./ScopePicker";
import { Transcript, type Selection } from "./Transcript";
import { completions } from "./completion";
import { useCommands } from "./useCommands";

const Shell = lazy(() => import("./Shell"));

const examples = [
  { icon: Box, label: "Current namespace", command: "kubectl get pods" },
  { icon: Layers, label: "All namespaces", command: "k get deployments -A" },
  { icon: Network, label: "Cluster nodes", command: "k get nodes" },
];

interface Props {
  pane: Pane;
  active: boolean;
  split: boolean;
  style: CSSProperties;
  dispatch: Dispatch<Action>;
}

export function Terminal({ pane, active, split, style, dispatch }: Props) {
  const { id, scope, history, shell } = pane;
  function openShell(draft?: string) {
    select(undefined);
    dispatch({ type: "shell", id, target: { directory: scope.directory, draft } });
  }
  const { blocks, pending, run, stop, clear, error } = useCommands(pane, dispatch);
  const [selection, select] = useState<Selection>();
  const stopLogs = useRef<(() => void) | null>(null);
  const [input, setInput] = useState("");
  const [suggestions, suggest] = useState<string[]>([]);
  const cursor = useRef({ offset: 0, draft: "" });
  const prompt = useRef<HTMLInputElement>(null);
  const empty = !blocks.length;

  function focus() {
    prompt.current?.focus();
  }

  function dismiss() {
    select(undefined);
    focus();
  }

  function change(value: string) {
    setInput(value);
    cursor.current.offset = 0;
    suggest([]);
  }

  useEffect(() => {
    if (!active || shell) return;
    const pane = prompt.current?.closest(".pane");
    if (!pane?.contains(document.activeElement)) focus();
    pane?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
  }, [active, shell]);

  useEffect(() => {
    if (!active || shell) return;
    function keydown(event: globalThis.KeyboardEvent) {
      if (event.key === "Escape") dismiss();
      if (event.ctrlKey && event.key.toLowerCase() === "c") {
        event.preventDefault();
        if (stopLogs.current) stopLogs.current();
        else if (pending) void stop();
        else change("");
      }
      if (event.metaKey && event.key.toLowerCase() === "l") {
        event.preventDefault();
        focus();
      }
    }
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  }, [active, pending, stop, shell]);

  useEffect(() => {
    if (!selection) return;
    const rows = blocks.find(block => block.id === selection.block)?.result?.table?.rows;
    if (!rows?.some(row => row.uid === selection.row.uid)) select(undefined);
  }, [blocks, selection]);

  function promptKey(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Escape" && suggestions.length) {
      event.stopPropagation();
      suggest([]);
    } else if (event.key === "Tab" && !event.shiftKey) {
      const matches = completions(input, blocks);
      if (!matches.length) return;
      event.preventDefault();
      if (matches.length === 1) change(matches[0] + " ");
      else if (suggestions.length) {
        const options = prompt.current?.form?.querySelector<HTMLButtonElement>(".completions button");
        options?.focus();
      } else suggest(matches.slice(0, 12));
    } else if ((event.key === "ArrowUp" || event.key === "ArrowDown") && history.length) {
      event.preventDefault();
      const state = cursor.current;
      if (!state.offset) state.draft = input;
      state.offset = Math.min(history.length, Math.max(0, state.offset + (event.key === "ArrowUp" ? 1 : -1)));
      setInput(state.offset ? history[history.length - state.offset] : state.draft);
      suggest([]);
    }
  }

  function submit(command: string) {
    if (pending || !command.trim()) return;
    run(command.trim());
    change("");
    dismiss();
  }

  return <section className="pane" style={style} data-active={active} aria-label={"Terminal " + id}
    onFocusCapture={() => { if (!active) dispatch({ type: "focus", id }); }}
    onPointerDown={() => { if (!active) dispatch({ type: "focus", id }); }}>
    {shell ? <Suspense fallback={<p className="notice">Opening terminal…</p>}>
      <Shell target={shell} active={active} close={() => dispatch({ type: "shell", id })}
        closePane={split ? () => dispatch({ type: "close", id }) : undefined} />
    </Suspense> : <>
      <div className="pane-tools">
        <ScopePicker field="context" scope={scope} choose={context => {
          dispatch({ type: "scope", id, changes: { context, namespace: "" } });
          focus();
        }} />
        <ScopePicker field="namespace" scope={scope} choose={namespace => {
          dispatch({ type: "scope", id, changes: { namespace } });
          focus();
        }} />
        <span className="cwd" title={scope.directory || "Home directory"}>{scope.directory || "~"}</span>
        <Button size="icon" variant="ghost" aria-label="Open local shell" title="Open local shell"
          onClick={() => openShell()}><SquareTerminal size={16} /></Button>
        {!!history.length && <Button size="icon" variant="ghost" aria-label="Clear history" title="Clear history"
          disabled={pending} onClick={() => { clear(); change(""); dismiss(); }}><Eraser size={15} /></Button>}
        {split && <Button size="icon" variant="ghost" aria-label="Close pane" title="Close pane"
          onClick={() => dispatch({ type: "close", id })}><X size={15} /></Button>}
      </div>
      {error && <div role="alert" className="notice danger">{error}</div>}
      <div className="pane-content">
        <div className={empty ? "terminal welcome" : "terminal"}>
          {empty ? <div className="welcome-heading">
            <img alt="" src={cluster} />
            <h1>Kubernetes terminal</h1>
            <p>List resources and select a row to inspect its details.</p>
          </div> : <Transcript blocks={blocks} pending={pending} selection={selection} select={select} rerun={submit} openShell={openShell} />}
          <form className="prompt" onSubmit={event => { event.preventDefault(); submit(input); }}
            onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) suggest([]); }}>
            <ChevronRight size={22} strokeWidth={2.6} className="text-primary" />
            <input ref={prompt} aria-label="Command" value={input}
              placeholder="kubectl get pods" spellCheck={false} autoComplete="off" autoCapitalize="off"
              onChange={event => change(event.target.value)} onKeyDown={promptKey} />
            {pending ?
              <Button type="button" variant="secondary" size="sm" onClick={() => void stop()}>
                <Square size={12} fill="currentColor" /> Stop
              </Button> :
              <Button type="submit" size="sm" disabled={!input.trim()}>
                Run <CornerDownLeft size={14} />
              </Button>}
            {!!suggestions.length && <div className="completions">
              {suggestions.map(item => <button key={item} type="button"
                onMouseDown={event => event.preventDefault()}
                onClick={() => { change(item + " "); focus(); }}>{item}</button>)}
            </div>}
          </form>
          {empty && <div className="examples">
            <h2>Command examples</h2>
            {examples.map(({ icon: Icon, label, command }) =>
              <button key={command} onClick={() => { change(command); focus(); }}>
                <Icon size={16} /><span>{label}</span><code>{command}</code><ArrowUpLeft size={15} />
              </button>
            )}
          </div>}
        </div>
        {selection && <Sidecar paneID={id} stopLogs={stopLogs} key={selection.block + selection.row.uid} row={selection.row} close={dismiss}
          exec={container => {
            dispatch({ type: "shell", id, target: { directory: selection.row.directory, pod: selection.row, container } });
          }} />}
      </div>
    </>}
  </section>;
}
