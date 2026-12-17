import { ChangeService } from "../../bindings/github.com/t4rest/kuigo/internal/app";
import type { Request, Preview } from "../../bindings/github.com/t4rest/kuigo/internal/modules/changes/models";

export type { Preview };

export async function preview(request: Request, signal: AbortSignal) {
  return await ChangeService.Preview(request).cancelOn(signal);
}

export async function confirm(token: string) {
  await ChangeService.Confirm(token);
}

export async function cancel(token: string) {
  await ChangeService.Cancel(token);
}
