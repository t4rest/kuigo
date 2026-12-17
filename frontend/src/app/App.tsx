import { useEffect, useReducer, useState } from "react";
import { Columns2, Plus, Rows2, Settings2, ShieldCheck, SquareTerminal, X } from "lucide-react";
import { listen } from "../api/launch";
import { errorMessage } from "../api/settings";
import { dragStyle } from "../components/DragRegion";
import { Button } from "../components/ui/button";
import { Preferences } from "../features/settings/Preferences";
import { Terminal } from "../features/terminal/Terminal";
import { useApplyTheme, useSettings } from "../hooks/useSettings";
import { initial, positions, workspace } from "./workspace";

export default function App() {
  useApplyTheme();
  const settings = useSettings();
  const [state, dispatch] = useReducer(workspace, initial);
  const [showSettings, setShowSettings] = useState(false);
  const [launchError, setLaunchError] = useState("");
  useEffect(() => listen(({ input, directory }) => {
    dispatch({ type: "new", input, scope: { context: "", namespace: "", directory } });
  }, err => setLaunchError(errorMessage(err))), []);
  const { tabs, selected } = state;
  const layouts = tabs.map(tab => ({ ...tab, panes: positions(tab.layout) }));

  const current = layouts.find(tab => tab.id === selected)!;
  const shell = current.panes.find(item => item.pane.id === current.active)?.pane.shell;

  useEffect(() => {
    if (showSettings) return;
    function keydown(event: KeyboardEvent) {
      if (!event.metaKey) return;
      switch (event.key.toLowerCase()) {
        case "t": dispatch({ type: "new" }); break;
        case "d": dispatch({ type: "split", direction: event.shiftKey ? "below" : "right" }); break;
        case "]":
        case "[": {
          const index = tabs.findIndex(tab => tab.id === selected);
          const next = (index + (event.key === "]" ? 1 : -1) + tabs.length) % tabs.length;
          dispatch({ type: "select", id: tabs[next].id });
          break;
        }
        default: return;
      }
      event.preventDefault();
    }
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  }, [selected, tabs, showSettings]);

  return (
    <div className="desktop">
      <header>
        <div className="titlebar" style={dragStyle}>
          <SquareTerminal size={17} className="text-primary" /> KuiGo
        </div>
        <Button size="icon" variant="ghost" aria-label="Split right" title="Split right (⌘D)"
          onClick={() => dispatch({ type: "split", direction: "right" })}><Columns2 size={17} /></Button>
        <Button size="icon" variant="ghost" aria-label="Split below" title="Split below (⌘⇧D)"
          onClick={() => dispatch({ type: "split", direction: "below" })}><Rows2 size={17} /></Button>
        <Button size="icon" variant="ghost" aria-label="Settings" title="Settings" disabled={!settings.data}
          onClick={() => setShowSettings(true)}><Settings2 size={18} /></Button>
      </header>
      <nav className="tab-strip" aria-label="Terminal tabs">
        {layouts.map(tab => {
          const { panes } = tab;
          const active = panes.find(({ pane }) => pane.id === tab.active)!.pane;
          const { context, namespace } = active.scope;
          const label = active.shell ? (active.shell.pod?.name ?? "Local shell") :
            (context || "Terminal " + tab.id) + (namespace ? " / " + namespace : "");
          return <div key={tab.id} className="tab" data-current={selected === tab.id}>
            <button aria-pressed={selected === tab.id} title={label} aria-label={"Tab " + tab.id}
              ref={el => { if (selected === tab.id) el?.scrollIntoView?.({ block: "nearest", inline: "nearest" }); }}
              onClick={() => dispatch({ type: "select", id: tab.id })}>
              <SquareTerminal size={15} /><span>{label}</span>{panes.length > 1 && <small>{panes.length}</small>}
            </button>
            {tabs.length > 1 && <button aria-label={"Close tab " + tab.id}
              onClick={() => dispatch({ type: "closeTab", id: tab.id })}><X size={14} /></button>}
          </div>;
        })}
        <Button size="icon" variant="ghost" aria-label="New tab" title="New tab (⌘T)"
          onClick={() => dispatch({ type: "new" })}><Plus size={16} /></Button>
      </nav>
      {launchError && <div role="alert" className="notice danger">{launchError}</div>}
      {settings.error && <div role="alert" className="notice danger">{errorMessage(settings.error)}</div>}
      <main>
        {layouts.map(tab => {
          const { panes } = tab;
          return <div key={tab.id} className="workspace" hidden={selected !== tab.id}>
            <div className="pane-layout" style={{
              minWidth: Math.max(...panes.map(p => 348 / (p.width / 100))),
              minHeight: Math.max(...panes.map(p => 210 / (p.height / 100))),
            }}>
              {panes.map(({ pane, left, top, width, height }) =>
                <Terminal key={pane.id} pane={pane} dispatch={dispatch} split={panes.length > 1}
                  active={!showSettings && selected === tab.id && tab.active === pane.id}
                  style={{ left: left + "%", top: top + "%", width: width + "%", height: height + "%" }} />
              )}
            </div>
          </div>;
        })}
      </main>
      <footer>
        {shell ? <>
          <SquareTerminal size={14} /> {shell.pod ? "Pod exec" : "Local shell"}
          <span className="ml-auto"><kbd>⌘ V</kbd> Paste</span>
          <span><kbd>⌃ C</kbd> Interrupt</span>
          <span><kbd>⌃ D</kbd> EOF</span>
        </> : <>
          <ShieldCheck size={14} /> Review before write
          <span className="ml-auto"><kbd>⌘ L</kbd> Focus prompt</span>
          <span><kbd>Tab</kbd> Complete</span>
          <span><kbd>↑ ↓</kbd> History</span>
          <span><kbd>⌃ C</kbd> Cancel</span>
        </>}
      </footer>
      {showSettings && settings.data && <Preferences initial={settings.data} close={() => setShowSettings(false)} />}
    </div>
  );
}
