import { Events } from "@wailsio/runtime";
import { CommandResult } from "../../bindings/events";
import { CommandService, ResourceService } from "../../bindings/github.com/t4rest/kuigo/internal/app";
import type { Result } from "../../bindings/github.com/t4rest/kuigo/internal/modules/commands/models";
import type { Ref, Row, Details, Table } from "../../bindings/github.com/t4rest/kuigo/internal/modules/kubernetes/models";

export type { Ref, Row, Details, Table, Result };

const pane = "main";

export function onResult(receive: (result: Result) => void) {
  return Events.On(CommandResult, ({ data }) => {
    if (data.paneID === pane) receive(data);
  });
}

export async function start(runID: string, input: string) {
  await CommandService.Start(pane, runID, input);
}

export async function cancel(runID: string) {
  await CommandService.Cancel(runID);
}

export async function inspect({ context, namespace, name, uid }: Ref, signal: AbortSignal) {
  return await ResourceService.Inspect({ context, namespace, name, uid }).cancelOn(signal);
}
