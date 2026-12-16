import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, ChevronDown, Layers, Network } from "lucide-react";
import { choices, type Scope } from "../../api/commands";
import { errorMessage } from "../../api/settings";

interface Props {
  scope: Scope;
  field: "context" | "namespace";
  choose: (value: string) => void;
}

export function ScopePicker({ scope, field, choose }: Props) {
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState("");
  const root = useRef<HTMLDivElement>(null);
  const context = field === "context";
  const label = context ? "Context" : "Namespace";
  const fallback = context ? "Current context" : "Context default";
  const current = scope[field];
  const { data, error, isFetching } = useQuery({
    queryKey: ["choices", field, scope.context, scope.directory],
    queryFn: ({ signal }) => choices(scope, field, signal),
    enabled: open,
    retry: false,
    gcTime: 0,
  });

  useEffect(() => {
    if (!open) return;
    function outside(event: PointerEvent) {
      if (!root.current?.contains(event.target as Node)) setOpen(false);
    }
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);

  function pick(value: string) {
    setOpen(false);
    choose(value);
  }

  const matches = (data ?? []).filter(name => name.toLowerCase().includes(filter.trim().toLowerCase()));
  const display = (name: string) => name === "*" ? "All namespaces" : name || fallback;
  return <div ref={root} className="picker" onKeyDown={event => {
    if (event.key === "Escape" && open) {
      event.stopPropagation();
      setOpen(false);
      root.current?.querySelector("button")?.focus();
    }
  }} onBlur={event => {
    if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
  }}>
    <button className="picker-trigger" aria-label={label} title={label + " · " + display(current)}
      aria-expanded={open} onMouseDown={event => event.preventDefault()} onClick={() => { setFilter(""); setOpen(!open); }}>
      {context ? <Network size={14} /> : <Layers size={14} />}
      <span>{display(current)}</span><ChevronDown size={12} />
    </button>
    {open && <div className="picker-menu">
      <input autoFocus aria-label={"Find " + field} placeholder={"Find or enter " + field}
        value={filter} onChange={event => setFilter(event.target.value)}
        onKeyDown={event => {
          if (event.key === "Enter" && filter.trim()) pick(filter.trim());
        }} />
      <div className="picker-options">
        {["", ...(!context ? ["*"] : []), ...matches].map(name =>
          <button key={name} onMouseDown={event => event.preventDefault()} onClick={() => pick(name)}>
            {display(name)}{current === name && <Check size={14} />}
          </button>
        )}
        {filter.trim() && !matches.includes(filter.trim()) &&
          <button onMouseDown={event => event.preventDefault()} onClick={() => pick(filter.trim())}>Use “{filter.trim()}”</button>}
        {isFetching && <p>Loading…</p>}
        {error && <p>{errorMessage(error)} Enter a name above.</p>}
      </div>
    </div>}
  </div>;
}
