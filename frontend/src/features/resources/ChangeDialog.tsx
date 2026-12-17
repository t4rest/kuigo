import { useEffect, useRef, useState } from "react";
import { FileUp, X } from "lucide-react";
import { cancel, confirm, preview, type Preview } from "../../api/changes";
import { errorMessage } from "../../api/settings";
import type { Details, Scope } from "../../api/commands";
import { Button } from "../../components/ui/button";

export type Change = { mode: "manifest" } | { mode: "edit" | "delete"; details: Details };
interface Props {
  change: Change;
  scope: Scope;
  close: () => void;
  saved: (review: Preview) => void;
}

const labels: Record<string, string> = { edit: "Edit", apply: "Apply", delete: "Delete", create: "Create" };

export function ChangeDialog({ change, scope, close, saved }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  const token = useRef("");
  const pending = useRef<AbortController>();
  const details = change.mode === "manifest" ? undefined : change.details;
  const [manifest, setManifest] = useState(details?.yaml ?? "");
  const [review, setReview] = useState<Preview>();
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [name, setName] = useState("");
  const deleting = change.mode === "delete";
  const target = review?.target ?? details;
  const title = change.mode === "manifest" ? "Compare or apply a manifest" : labels[change.mode] + " resource";

  function discard() {
    pending.current?.abort();
    if (token.current) void cancel(token.current).catch(() => {});
    token.current = "";
  }
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => { discard(); dialog.close(); };
  }, []);

  async function prepare(action: string) {
    discard();
    const controller = new AbortController();
    pending.current = controller;
    setBusy("Checking resource…");
    setProblem("");
    setName("");
    try {
      const result = await preview({
        action, scope, selected: details ?? null, version: details?.resourceVersion ?? "",
        manifest: deleting ? "" : manifest,
      }, controller.signal);
      if (controller.signal.aborted) {
        if (result.token) void cancel(result.token).catch(() => {});
        return;
      }
      token.current = result.token;
      setReview(result);
    } catch (err) {
      if (!controller.signal.aborted) setProblem(errorMessage(err));
    } finally {
      if (!controller.signal.aborted) setBusy("");
    }
  }

  async function commit() {
    if (!review || !token.current || (deleting && name !== review.target.name)) return;
    const id = token.current;
    token.current = "";
    setBusy("Submitting change…");
    try {
      await confirm(id);
      saved(review);
    } catch (err) {
      setProblem(errorMessage(err));
      setReview(undefined);
      setBusy("");
    }
  }

  const writing = busy === "Submitting change…";
  return <dialog className="change-dialog" ref={ref} aria-label={title}
    onKeyDown={e => e.stopPropagation()} onCancel={e => { e.preventDefault(); if (!writing) close(); }}>
    <div className="change-heading">
      <h2>{title}</h2>
      <Button variant="ghost" size="icon" aria-label="Close review" disabled={writing} onClick={close}><X size={18} /></Button>
    </div>
    <div className="change-target">
      <strong>{target?.context || scope.context || "Current context"}</strong>
      <span>{target ? target.namespace || "Cluster-wide" : scope.namespace || "Manifest or default namespace"}</span>
      {target && <code>{target.resource}/{target.name}</code>}
    </div>
    {review ? <>
      <div className="change-heading">
        <h3>{labels[review.operation]} preview</h3>
        <span>Live → Proposed</span>
      </div>
      {review.diff ? <pre className="change-diff" aria-label="Resource diff">
        {review.diff.trimEnd().split("\n").map((line, i) =>
          <span key={i} className={line.startsWith("+") ? "addition" : line.startsWith("-") ? "removal" : ""}>{line}{"\n"}</span>)}
      </pre> : <p>No changes found.</p>}
      {deleting && <label>Type <strong>{review.target.name}</strong> to confirm deletion
        <input aria-label="Confirm resource name" value={name} onChange={e => setName(e.target.value)} autoComplete="off" />
      </label>}
    </> : deleting ? <p>Review the live object before deleting it. Kubernetes may also remove dependent resources.</p> : <>
      <div className="change-heading">
        <label htmlFor="manifest-input">YAML or JSON · one resource</label>
        <label className="file-label"><FileUp size={14} /> Load file
          <input type="file" accept=".yaml,.yml,.json" className="sr-only" disabled={!!busy}
            onChange={async e => {
              const file = e.target.files?.[0];
              if (!file) return;
              if (file.size > 1048576) { setProblem("Manifest exceeds 1 MiB."); return; }
              try { setManifest(await file.text()); setProblem(""); } catch { setProblem("Could not read file."); }
            }} />
        </label>
      </div>
      <textarea id="manifest-input" value={manifest} disabled={!!busy} wrap="off" spellCheck={false}
        onChange={e => { setManifest(e.target.value); setProblem(""); }}
        placeholder="Paste a Kubernetes manifest here or load a file" />
    </>}
    {problem && <p className="danger" role="alert">{problem}</p>}
    <div className="change-actions">
      {busy && <span role="status">{busy}</span>}
      <Button variant="ghost" disabled={writing} onClick={close}>Cancel</Button>
      {review ? <>
        <Button variant="secondary" disabled={!!busy} onClick={() => { discard(); setReview(undefined); }}>Back</Button>
        {review.token && <Button disabled={!!busy || (deleting && name !== review.target.name)}
          className={deleting ? "delete-button" : ""} onClick={() => void commit()}>
          Confirm {review.operation}
        </Button>}
      </> : <>
        {change.mode === "manifest" && <Button variant="secondary" disabled={!!busy || !manifest.trim()}
          onClick={() => void prepare("diff")}>Diff only</Button>}
        <Button disabled={!!busy || (!deleting && !manifest.trim())}
          onClick={() => void prepare(change.mode === "manifest" ? "apply" : change.mode)}>
          {deleting ? "Review deletion" : change.mode === "edit" ? "Review edit" : "Review apply"}
        </Button>
      </>}
    </div>
  </dialog>;
}
