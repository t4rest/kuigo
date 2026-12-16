import { useEffect, useRef, useState } from "react";
import { Moon, Sun, X } from "lucide-react";
import { errorMessage, type Settings } from "../../api/settings";
import { useUpdateSettings } from "../../hooks/useSettings";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Label } from "../../components/ui/label";

export function Preferences({ initial, close }: { initial: Settings; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [prefs, setPrefs] = useState(initial);
  const update = useUpdateSettings();

  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);

  return (
    <dialog ref={dialog} aria-label="Settings" onCancel={close}>
      <form onSubmit={event => {
        event.preventDefault();
        update.mutate(prefs, { onSuccess: close });
      }}>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Settings</h2>
          <Button type="button" variant="ghost" size="icon" aria-label="Close settings" onClick={close}><X size={18} /></Button>
        </div>
        <fieldset>
          <legend>Appearance</legend>
          <div className="flex gap-2">
            {(["light", "dark"] as const).map(theme =>
              <Button type="button" variant="secondary" className="flex-1 capitalize" key={theme}
                aria-pressed={prefs.theme === theme} onClick={() => setPrefs({ ...prefs, theme })}>
                {theme === "dark" ? <Moon size={15} /> : <Sun size={15} />}{theme}
              </Button>
            )}
          </div>
        </fieldset>
        <div>
          <Label htmlFor="path">kubectl executable</Label>
          <Input id="path" className="mt-2 font-mono" placeholder="/opt/homebrew/bin/kubectl"
            value={prefs.kubectlPath} spellCheck={false} autoComplete="off"
            onChange={event => setPrefs({ ...prefs, kubectlPath: event.target.value })} />
          <p className="mt-2 text-xs text-muted-foreground">Leave blank to search PATH and Homebrew locations.</p>
        </div>
        {update.error && <p role="alert" className="danger">{errorMessage(update.error)}</p>}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>Cancel</Button>
          <Button disabled={update.isPending}>Save settings</Button>
        </div>
      </form>
    </dialog>
  );
}
