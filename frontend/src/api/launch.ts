import { Events } from "@wailsio/runtime";
import { LaunchReady } from "../../bindings/events";
import { LaunchService } from "../../bindings/github.com/t4rest/kuigo/internal/app";
import type { Request } from "../../bindings/github.com/t4rest/kuigo/internal/modules/launcher/models";

export function listen(open: (request: Request) => void, fail: (err: unknown) => void) {
  let active = true;
  let chain = Promise.resolve();
  const drain = () => {
    chain = chain.then(async () => {
      if (!active) return;
      for (const request of await LaunchService.Take() ?? []) open(request);
    }).catch(fail);
  };
  const off = Events.On(LaunchReady, drain);
  drain();
  return () => { active = false; off(); };
}
