import { Events } from "@wailsio/runtime";
import { CommandResult } from "../../bindings/events";
import { CommandService, ResourceService } from "../../bindings/github.com/t4rest/kuigo/internal/app";
import type { Result } from "../../bindings/github.com/t4rest/kuigo/internal/modules/commands/models";
import type { Ref, Row, Details, Table, Scope } from "../../bindings/github.com/t4rest/kuigo/internal/modules/kubernetes/models";

export type { Ref, Row, Details, Table, Scope, Result };

export function onResult(receive: (result: Result) => void) {
  return Events.On(CommandResult, ({ data }) => receive(data));
}

export async function start(paneID: string, runID: string, input: string, scope: Scope) {
  await CommandService.Start(paneID, runID, input, scope);
}

export async function cancel(paneID: string, runID: string) {
  await CommandService.Cancel(paneID, runID);
}

export async function choices(scope: Scope, field: "context" | "namespace", signal: AbortSignal) {
  return (await ResourceService.Choices(scope, field).cancelOn(signal)) ?? [];
}

export async function inspect(row: Ref, signal: AbortSignal) {
  const { context, namespace, directory, resource, name, uid } = row;
  return await ResourceService.Inspect({ context, namespace, directory, resource, name, uid }).cancelOn(signal);
}
