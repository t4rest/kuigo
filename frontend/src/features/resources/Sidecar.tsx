import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Box, SquareTerminal, X } from "lucide-react";
import { inspect, type Details, type Ref } from "../../api/commands";
import { errorMessage } from "../../api/settings";
import { Button } from "../../components/ui/button";
import { PodLogs, ResourceEvents, type LogControl } from "./Activity";
import { age, ResourceStatus } from "./ResourceTable";

export function Sidecar({ row, close, paneID, stopLogs, exec, change }: LogControl & { change: (mode: "edit" | "delete", details: Details) => void; row: Ref; close: () => void; exec: (container: string) => void }) {
  const [view, setView] = useState("Summary");
  const { data, error, isPending } = useQuery({
    queryKey: ["inspect", row.context, row.namespace, row.resource, row.name, row.uid, row.directory],
    queryFn: ({ signal }) => inspect(row, signal),
    gcTime: 0,
    retry: false,
  });
  const pod = row.resource === "pods";
  const kind = row.resource[0].toUpperCase() + row.resource.slice(1, -1);

  return <aside aria-label={kind + " details"}>
    <div className="sidecar-heading">
      <Box className="text-primary" size={20} />
      <h2>{row.name}</h2>
      <Button aria-label="Close details" variant="ghost" size="icon" onClick={close}><X size={18} /></Button>
    </div>
    <div className="scope">
      <span>{kind}</span> / <span>{row.context}</span>
      {row.namespace && <> / <span>{row.namespace}</span></>}
    </div>
    {isPending && <p className="notice" role="status">Loading {kind.toLowerCase()}…</p>}
    {error && <p className="notice danger" role="alert">{errorMessage(error)}</p>}
    {data && <>
      <nav className="views" aria-label="Detail views">
        {(pod ? ["Summary", "Containers", "Events", "Logs", "YAML"] : ["Summary", "Events", "YAML"]).map(name =>
          <button key={name} aria-pressed={view === name} onClick={() => setView(name)}>{name}</button>
        )}
      </nav>
      <div className="detail-body" key={view}>
        {view === "Events" && <ResourceEvents row={row} />}
        {view === "Logs" && <PodLogs row={row} paneID={paneID} stopLogs={stopLogs}
          containers={data.containers?.map(container => container.name) ?? []} />}
        {view === "Summary" && <dl>
          {data.status && <><dt>Status</dt><dd><ResourceStatus status={data.status} /></dd></>}
          {(pod || row.resource === "deployments") && <><dt>Ready</dt><dd>{data.ready}/{data.total}</dd></>}
          {pod && <>
            <dt>Restarts</dt><dd>{data.restarts}</dd>
            <dt>Node</dt><dd>{data.node || "—"}</dd>
            <dt>Pod IP</dt><dd>{data.ip || "—"}</dd>
          </>}
          {row.resource === "nodes" && <>
            <dt>Roles</dt><dd>{data.roles || "—"}</dd>
            <dt>Version</dt><dd>{data.version || "—"}</dd>
          </>}
          {row.resource === "services" && <>
            <dt>Type</dt><dd>{data.type}</dd>
            <dt>Cluster IP</dt><dd>{data.ip || "—"}</dd>
            <dt>Ports</dt><dd>{data.ports || "—"}</dd>
          </>}
          {row.resource === "deployments" && <>
            <dt>Available</dt><dd>{data.available}</dd>
            <dt>Up to date</dt><dd>{data.updated}</dd>
          </>}
          <dt>Age</dt><dd>{age(data.created)}</dd>
          {data.namespace && <><dt>Namespace</dt><dd>{data.namespace}</dd></>}
          <dt>UID</dt><dd>{data.uid}</dd>
        </dl>}
        {(view === "Summary" || view === "YAML") && <div className="resource-actions">
          <Button size="sm" variant="secondary" onClick={() => change("edit", data)}>Edit YAML</Button>
          <Button size="sm" variant="ghost" className="danger" onClick={() => change("delete", data)}>Delete</Button>
        </div>}
        {view === "Containers" && data.containers?.map(container =>
          <section key={container.name} className="container-info">
            <h3>{container.name}</h3>
            <dl>
              <dt>Image</dt><dd>{container.image}</dd>
              <dt>State</dt><dd><ResourceStatus status={container.state} /></dd>
              <dt>Ready</dt><dd>{container.ready ? "Yes" : "No"}</dd>
              <dt>Restarts</dt><dd>{container.restarts}</dd>
            </dl>
            <Button size="sm" variant="secondary" className="mt-4" aria-label={"Open shell in " + container.name}
              onClick={() => exec(container.name)}><SquareTerminal size={14} /> Open /bin/sh</Button>
          </section>
        )}
        {view === "YAML" && <pre aria-label={kind + " YAML"}>{data.yaml}</pre>}
      </div>
    </>}
  </aside>;
}
