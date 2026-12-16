import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Box, X } from "lucide-react";
import { inspect, type Ref } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import { Button } from "../../components/ui/button";
import { age, PodStatus } from "./PodTable";

export function Sidecar({ pod, close }: { pod: Ref; close: () => void }) {
  const [view, setView] = useState("Summary");
  const { data, error, isPending } = useQuery({
    queryKey: ["pod", pod.context, pod.namespace, pod.name, pod.uid],
    queryFn: ({ signal }) => inspect(pod, signal),
    gcTime: 0,
    retry: false,
  });

  return <aside aria-label="Pod details">
    <div className="sidecar-heading">
      <Box className="text-primary" size={20} />
      <h2>{pod.name}</h2>
      <Button aria-label="Close details" variant="ghost" size="icon" onClick={close}><X size={18} /></Button>
    </div>
    <div className="scope"><span>{pod.context}</span> / <span>{pod.namespace}</span></div>
    {isPending && <p className="notice" role="status">Loading pod…</p>}
    {error && <p className="notice danger" role="alert">{errorMessage(error)}</p>}
    {data && <>
      <nav className="views" aria-label="Detail views">
        {["Summary", "Containers", "YAML"].map(name =>
          <button key={name} aria-pressed={view === name} onClick={() => setView(name)}>{name}</button>
        )}
      </nav>
      <div className="detail-body">
        {view === "Summary" && <dl>
          <dt>Status</dt><dd><PodStatus status={data.status} /></dd>
          <dt>Ready</dt><dd>{data.ready}/{data.total}</dd>
          <dt>Restarts</dt><dd>{data.restarts}</dd>
          <dt>Age</dt><dd>{age(data.created)}</dd>
          <dt>Namespace</dt><dd>{data.namespace}</dd>
          <dt>Node</dt><dd>{data.node || "—"}</dd>
          <dt>Pod IP</dt><dd>{data.ip || "—"}</dd>
          <dt>UID</dt><dd>{data.uid}</dd>
        </dl>}
        {view === "Containers" && data.containers?.map(container =>
          <section key={container.name} className="container-info">
            <h3>{container.name}</h3>
            <dl>
              <dt>Image</dt><dd>{container.image}</dd>
              <dt>State</dt><dd><PodStatus status={container.state} /></dd>
              <dt>Ready</dt><dd>{container.ready ? "Yes" : "No"}</dd>
              <dt>Restarts</dt><dd>{container.restarts}</dd>
            </dl>
          </section>
        )}
        {view === "YAML" && <pre aria-label="Pod YAML">{data.yaml}</pre>}
      </div>
    </>}
  </aside>;
}
