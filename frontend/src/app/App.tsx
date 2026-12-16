import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowUpLeft, Box, ChevronRight, CornerDownLeft, Eraser, Layers, Network,
  Settings2, ShieldCheck, Square, SquareTerminal,
} from "lucide-react";
import { errorMessage } from "../api/settings";
import { dragStyle } from "../components/DragRegion";
import { Button } from "../components/ui/button";
import { Sidecar } from "../features/resources/Sidecar";
import { Preferences } from "../features/settings/Preferences";
import { Transcript, type Selection } from "../features/terminal/Transcript";
import { useCommands } from "../features/terminal/useCommands";
import { useApplyTheme, useSettings } from "../hooks/useSettings";
import cluster from "./cluster.svg";

const examples = [
  { icon: Box, label: "Current namespace", command: "kubectl get pods" },
  { icon: Layers, label: "Specific namespace", command: "kubectl get pods -n kube-system" },
  { icon: Network, label: "Specific context", command: "kubectl get pods --context minikube" },
];

export default function App() {
  useApplyTheme();
  const settings = useSettings();
  const { blocks, pending, run, stop, clear, error } = useCommands();
  const [showSettings, setShowSettings] = useState(false);
  const [selection, setSelection] = useState<Selection>();
  const [input, setInput] = useState("");
  const prompt = useRef<HTMLInputElement>(null);
  const empty = blocks.length === 0;

  const dismiss = useCallback(() => {
    setShowSettings(false);
    setSelection(undefined);
    prompt.current?.focus();
  }, []);

  useEffect(() => {
    function keydown(event: KeyboardEvent) {
      if (showSettings) return;
      if (event.key === "Escape") dismiss();
      if (event.ctrlKey && event.key.toLowerCase() === "c") {
        event.preventDefault();
        if (pending) void stop();
        else setInput("");
      }
      if (event.metaKey && event.key === "l") {
        event.preventDefault();
        prompt.current?.focus();
      }
    }
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  }, [dismiss, pending, stop, showSettings]);

  function submit(command: string) {
    if (pending || !command.trim()) return;
    run(command.trim());
    setInput("");
    dismiss();
  }

  return (
    <div className="desktop">
      <header>
        <div className="titlebar" style={dragStyle}>
          <SquareTerminal size={17} className="text-primary" /> Terminal
          <span className="brand">KuiGo</span>
        </div>
        {!empty && <Button size="icon" variant="ghost" aria-label="Clear history" title="Clear history"
          disabled={pending} onClick={() => { clear(); dismiss(); }}><Eraser size={17} /></Button>}
        <Button size="icon" variant="ghost" aria-label="Settings" title="Settings" disabled={!settings.data}
          onClick={() => setShowSettings(true)}><Settings2 size={18} /></Button>
      </header>
      {(settings.error || error) && <div role="alert" className="notice danger">{error || errorMessage(settings.error)}</div>}
      <main>
        <section className={empty ? "terminal welcome" : "terminal"} aria-label="Terminal">
          {empty ? <div className="welcome-heading">
            <img alt="" src={cluster} />
            <h1>Kubernetes terminal</h1>
            <p>List pods and select a row to inspect its details.</p>
          </div> : <Transcript blocks={blocks} pending={pending} selection={selection}
            select={setSelection} rerun={submit} />}
          <form className="prompt" onSubmit={event => { event.preventDefault(); submit(input); }}>
            <ChevronRight size={22} strokeWidth={2.6} className="text-primary" />
            <input ref={prompt} autoFocus aria-label="Command" value={input}
              placeholder="kubectl get pods" spellCheck={false} autoComplete="off" autoCapitalize="off"
              onChange={event => setInput(event.target.value)}
              onKeyDown={event => {
                if (event.key === "ArrowUp" && !input && blocks.length) {
                  event.preventDefault();
                  setInput(blocks[blocks.length - 1].input);
                }
              }} />
            {pending ?
              <Button type="button" variant="secondary" size="sm" onClick={() => void stop()}>
                <Square size={12} fill="currentColor" /> Stop
              </Button> :
              <Button type="submit" size="sm" disabled={!input.trim()}>
                Run <CornerDownLeft size={14} />
              </Button>}
          </form>
          {empty && <div className="examples">
            <h2>Command examples</h2>
            {examples.map(({ icon: Icon, label, command }) =>
              <button key={command} onClick={() => {
                setInput(command);
                prompt.current?.focus();
              }}>
                <Icon size={16} /><span>{label}</span><code>{command}</code><ArrowUpLeft size={15} />
              </button>
            )}
          </div>}
        </section>
        {selection && <Sidecar key={selection.pod.uid} pod={selection.pod} close={dismiss} />}
      </main>
      <footer>
        <ShieldCheck size={14} /> Read-only
        <span className="ml-auto"><kbd>⌘ L</kbd> Focus prompt</span>
        {selection ? <span><kbd>Esc</kbd> Close details</span> :
          <span><kbd>⌃ C</kbd> {pending ? "Stop" : "Clear input"}</span>}
      </footer>
      {showSettings && settings.data && <Preferences initial={settings.data} close={() => {
        setShowSettings(false);
        prompt.current?.focus();
      }} />}
    </div>
  );
}
