import { useState } from "react";
import { ArrowDown, ArrowUp, ChevronRight, ChevronsUpDown } from "lucide-react";
import type { Row, Table } from "../../api/commands";

const columns = {
  name: "Name",
  ready: "Ready",
  status: "Status",
  restarts: "Restarts",
  created: "Age",
};
type Column = keyof typeof columns;

function compare(a: Row, b: Row, column: Column) {
  switch (column) {
    case "name":
    case "status":
      return a[column].localeCompare(b[column], undefined, { numeric: true });
    case "ready":
      return a.ready * b.total - b.ready * a.total;
    case "restarts":
      return a.restarts - b.restarts;
    case "created":
      return b.created - a.created;
  }
}

export function age(created: number) {
  if (!created) return "—";
  const seconds = Math.max(0, Date.now() / 1000 - created);
  for (const [size, unit] of [[86400, "d"], [3600, "h"], [60, "m"], [1, "s"]] as const) {
    if (seconds >= size) return Math.floor(seconds / size) + unit;
  }
  return "0s";
}

export function PodStatus({ status }: { status: string }) {
  const color = status === "Running" || status === "Completed" ? "healthy" :
    /[Ee]rror|Failed|Crash|BackOff|OOMKilled|Evicted/.test(status) ? "danger" : "waiting";
  return <span className={"pod-status " + color}>{status}</span>;
}

interface Props {
  table: Table;
  selected?: string;
  onSelect: (row: Row) => void;
}

export function PodTable({ table, selected, onSelect }: Props) {
  const [sort, setSort] = useState<{ column: Column; asc: boolean }>({ column: "name", asc: true });
  const rows = [...(table.rows ?? [])].sort((a, b) => compare(a, b, sort.column) * (sort.asc ? 1 : -1));

  return (
    <div>
      <div className="scope">
        <span>{table.context}</span><span>/</span><span>{table.namespace}</span>
        <span className="ml-auto">{rows.length} {rows.length === 1 ? "pod" : "pods"}</span>
      </div>
      {!rows.length ? <p className="notice">No pods found in {table.namespace}.</p> :
        <div className="table-wrap">
          <table aria-label="Pods">
            <thead><tr>
              {(Object.keys(columns) as Column[]).map(column => {
                const active = column === sort.column;
                const Icon = active ? (sort.asc ? ArrowUp : ArrowDown) : ChevronsUpDown;
                return (
                  <th key={column} aria-sort={active ? (sort.asc ? "ascending" : "descending") : "none"}>
                    <button onClick={() => setSort({ column, asc: !active || !sort.asc })}>
                      {columns[column]} <Icon size={13} />
                    </button>
                  </th>
                );
              })}
            </tr></thead>
            <tbody>
              {rows.map(row => (
                <tr key={row.uid} data-selected={row.uid === selected} onClick={() => onSelect(row)}>
                  <td><button className="pod-name">{row.name}<ChevronRight size={14} /></button></td>
                  <td>{row.ready}/{row.total}</td>
                  <td><PodStatus status={row.status} /></td>
                  <td>{row.restarts}</td>
                  <td>{age(row.created)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      }
    </div>
  );
}
