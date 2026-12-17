import { useEffect, useRef, useState, type MutableRefObject } from "react";
import { useQuery } from "@tanstack/react-query";
import { Play, RefreshCw, Square } from "lucide-react";
import { listEvents, startLogs, type Ref, type Result } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import { Button } from "../../components/ui/button";
import { finished, newID, subscribe } from "../terminal/run";
import { age } from "./ResourceTable";

export function ResourceEvents({ row }: { row: Ref }) {
  const { data, error, isFetching, refetch } = useQuery({
    queryKey: ["events", row.context, row.namespace, row.uid, row.directory],
    queryFn: ({ signal }) => listEvents(row, signal),
    gcTime: 0, retry: false,
  });
  return <>
    <div className="activity-tools">
      <span>{isFetching ? "Loading events…" : "Most recent first"}</span>
      <Button size="icon" variant="ghost" aria-label="Refresh events" disabled={isFetching}
        onClick={() => void refetch()}><RefreshCw size={14} /></Button>
    </div>
    {error && <p className="notice danger" role="alert">{errorMessage(error)}</p>}
    {!data?.length && !isFetching && !error && <p className="notice">No events for this resource.</p>}
    <ol className="event-list">
      {data?.map((item, i) => <li key={i}>
        <div><strong className={item.type === "Warning" ? "waiting" : "healthy"}>{item.reason || item.type}</strong>
          <span>{item.count > 1 && "×" + item.count + " · "}{age(item.last)}</span></div>
        <p>{item.message}</p>
      </li>)}
    </ol>
  </>;
}

export type LogControl = { paneID: string; stopLogs: MutableRefObject<(() => void) | null> };

export function PodLogs({ row, containers, paneID, stopLogs }: LogControl & { row: Ref; containers: string[] }) {
  const [options, setOptions] = useState({ container: containers[0], previous: false, follow: false, tail: 200 });
  const [result, setResult] = useState<Result>();
  const [problem, setProblem] = useState("");
  const running = !result || !finished(result.state);
  const following = running && options.follow;
  useEffect(() => {
    setResult(undefined);
    setProblem("");
    const id = newID();
    const run = subscribe(paneID, id, () => startLogs(paneID, id, row, options), update => {
      if (finished(update.state)) stopLogs.current = null;
      setResult(update);
    });
    stopLogs.current = () => void run.stop().catch(err => setProblem(errorMessage(err)));
    return () => {
      stopLogs.current = null;
      run.dispose();
    };
  }, [paneID, row, options, stopLogs]);

  return <>
    <div className="activity-tools">
      <select aria-label="Log container" value={options.container} onChange={e =>
        setOptions({ ...options, container: e.target.value, follow: following })}>
        {containers.map(name => <option key={name}>{name}</option>)}
      </select>
      <Button size="icon" variant="ghost" aria-label="Refresh logs" disabled={following}
        onClick={() => setOptions({ ...options, follow: false })}><RefreshCw size={14} /></Button>
    </div>
    <div className="activity-tools">
      <label><input type="checkbox" checked={options.previous} onChange={e =>
        setOptions({ ...options, previous: e.target.checked, follow: false })} /> Previous</label>
      <Button size="sm" variant="secondary" disabled={options.previous} onClick={() =>
        following ? stopLogs.current?.() : setOptions({ ...options, follow: true })}>
        {following ? <><Square size={12} /> Stop following</> : <><Play size={12} /> Follow</>}
      </Button>
    </div>
    {(problem || result?.message) && <p className={result?.state === "disconnected" ? "waiting" : "danger"}
      role="alert">{problem || result?.message}</p>}
    <p className="log-state" role="status">{!result || result.state === "reading" ? "Loading logs…" :
      result.state === "following" ? "Following live logs" : result.state === "cancelled" ? "Stopped" :
      result.state === "success" ? (result.text ? "Latest 200 lines" : "No log output.") : ""}</p>
    {result?.text && <Output text={result.text} label="Container logs" />}
  </>;
}

export function Output({ text, label }: { text: string; label?: string }) {
  const output = useRef<HTMLPreElement>(null);
  const pinned = useRef(true);
  useEffect(() => {
    if (output.current && pinned.current) output.current.scrollTop = output.current.scrollHeight;
  }, [text]);
  return <pre className="command-output" ref={output} aria-label={label} onScroll={({ currentTarget: el }) => {
    pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 12;
  }}>{text}</pre>;
}
