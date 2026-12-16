import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, ChevronRight, ChevronsUpDown } from "lucide-react";
import type { Row, Table } from "../../api/commands";

const labels = {
  name: "Name", namespace: "Namespace", ready: "Ready", status: "Status", restarts: "Restarts",
  ip: "Cluster IP", type: "Type", ports: "Ports", available: "Available", updated: "Up to date",
  roles: "Roles", version: "Version", created: "Age",
};
type Column = keyof typeof labels;

const fields: Record<string, Column[]> = {
  pods: ["ready", "status", "restarts"],
  deployments: ["ready", "updated", "available"],
  services: ["type", "ip", "ports"],
  nodes: ["status", "roles", "version"],
  namespaces: ["status"],
};

const byName = new Intl.Collator(undefined, { numeric: true });

function compare(a: Row, b: Row, column: Column) {
  if (column === "ready") return a.ready / (a.total || 1) - b.ready / (b.total || 1);
  if (column === "created") return b.created - a.created;
  return byName.compare(String(a[column]), String(b[column]));
}

export function age(created: number) {
  if (!created) return "—";
  const seconds = Math.max(0, Date.now() / 1000 - created);
  for (const [size, unit] of [[86400, "d"], [3600, "h"], [60, "m"], [1, "s"]] as const) {
    if (seconds >= size) return Math.floor(seconds / size) + unit;
  }
  return "0s";
}

export function ResourceStatus({ status }: { status: string }) {
  const color = ["Running", "Completed", "Active", "Ready"].includes(status) ? "healthy" :
    /[Ee]rror|Failed|Crash|BackOff|OOMKilled|Evicted|NotReady/.test(status) ? "danger" : "waiting";
  return <span className={"pod-status " + color}>{status}</span>;
}

function cell(row: Row, column: Column) {
  switch (column) {
    case "name": return <button className="pod-name">{row.name}<ChevronRight size={14} /></button>;
    case "ready": return row.ready + "/" + row.total;
    case "created": return age(row.created);
    case "status": return <ResourceStatus status={row.status} />;
    default: return row[column] === "" ? "—" : row[column];
  }
}

interface Props {
  table: Table;
  selected?: string;
  onSelect: (row: Row) => void;
}

export function ResourceTable({ table, selected, onSelect }: Props) {
  const [sort, setSort] = useState<{ column: Column; asc: boolean }>({ column: "name", asc: true });
  const rows = useMemo(() => [...(table.rows ?? [])].sort((a, b) =>
    compare(a, b, sort.column) * (sort.asc ? 1 : -1)), [table.rows, sort]);
  const columns: Column[] = ["name"];
  if (table.namespace === "*") columns.push("namespace");
  columns.push(...fields[table.resource], "created");
  const namespace = table.namespace === "*" ? "all namespaces" : table.namespace;
  const title = table.resource[0].toUpperCase() + table.resource.slice(1);

  return (
    <div>
      <div className="scope">
        <span>{table.context}</span>{namespace && <> / <span>{namespace}</span></>}
        <span className="ml-auto">{table.format || (rows.length + " " +
          (rows.length === 1 ? table.resource.slice(0, -1) : table.resource))}</span>
      </div>
      {table.output ? <pre className="command-output">{table.output}</pre> :
        !rows.length ? <p className="notice">No {table.resource} found in {namespace || table.context}.</p> :
        <div className="table-wrap">
          <table aria-label={title}>
            <thead><tr>
              {columns.map(column => {
                const active = column === sort.column;
                const Icon = active ? (sort.asc ? ArrowUp : ArrowDown) : ChevronsUpDown;
                return (
                  <th key={column} aria-sort={active ? (sort.asc ? "ascending" : "descending") : "none"}>
                    <button onClick={() => setSort({ column, asc: !active || !sort.asc })}>
                      {labels[column]} <Icon size={13} />
                    </button>
                  </th>
                );
              })}
            </tr></thead>
            <tbody>
              {rows.map(row => (
                <tr key={row.uid} data-selected={row.uid === selected} onClick={() => onSelect(row)}>
                  {columns.map(column => <td key={column}>{cell(row, column)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>}
    </div>
  );
}
