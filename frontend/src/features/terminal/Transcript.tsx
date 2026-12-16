import { useEffect, useRef } from "react";
import { Check, ChevronRight, CircleAlert, CircleSlash, LoaderCircle, RotateCw } from "lucide-react";
import type { Row } from "../../api/commands";
import { Button } from "../../components/ui/button";
import { ResourceTable } from "../resources/ResourceTable";
import type { Block } from "./useCommands";

export interface Selection {
  block: string;
  row: Row;
}

interface Props {
  blocks: Block[];
  selection?: Selection;
  select: (selection: Selection) => void;
  rerun: (input: string) => void;
  pending: boolean;
}

export function Transcript({ blocks, selection, select, rerun, pending }: Props) {
  const transcript = useRef<HTMLDivElement>(null);
  const last = blocks[blocks.length - 1];
  useEffect(() => {
    const el = transcript.current!;
    const latest = el.lastElementChild as HTMLElement;
    el.scrollTop = latest.offsetTop;
  }, [last]);

  return <div className="transcript" ref={transcript} aria-label="Command history">
    {blocks.map(({ id, input, result }) => (
      <article key={id}>
        <div className="command-line">
          <ChevronRight size={18} className="text-primary" />
          <code>{input}</code>
          <span role="status">
            {!result && <><LoaderCircle className="animate-spin" size={15} />Running</>}
            {result?.state === "success" && <><Check className="healthy" size={15} />Done</>}
            {result?.state === "failed" && <><CircleAlert className="danger" size={15} />Failed</>}
            {result?.state === "cancelled" && <><CircleSlash size={15} />Cancelled</>}
          </span>
          <Button size="icon" variant="ghost" aria-label="Run again" title="Run again" disabled={pending}
            onClick={() => rerun(input)}><RotateCw size={15} /></Button>
        </div>
        {result?.message && <p className="notice danger" role="alert">{result.message}</p>}
        {result?.text && <pre className="command-output">{result.text}</pre>}
        {result?.table && <ResourceTable table={result.table}
          selected={selection?.block === id ? selection.row.uid : undefined}
          onSelect={row => select({ block: id, row })} />}
      </article>
    ))}
  </div>;
}
