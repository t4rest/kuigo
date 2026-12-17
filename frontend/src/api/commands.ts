import { Events } from "@wailsio/runtime";
import { CommandResult } from "../../bindings/events";
import { CommandService, ResourceService } from "../../bindings/github.com/t4rest/kuigo/internal/app";
import type { Result } from "../../bindings/github.com/t4rest/kuigo/internal/modules/commands/models";
import type { Ref, Row, Details, Table, Scope, LogOptions } from "../../bindings/github.com/t4rest/kuigo/internal/modules/kubernetes/models";

export type { LogOptions, Ref, Row, Details, Table, Scope, Result };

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

function reference(row: Ref) {
  const { context, namespace, directory, resource, name, uid } = row;
  return { context, namespace, directory, resource, name, uid };
}

export async function inspect(row: Ref, signal: AbortSignal) {
  return await ResourceService.Inspect(reference(row)).cancelOn(signal);
}

export async function listEvents(row: Ref, signal: AbortSignal) {
  return (await ResourceService.ListEvents(reference(row)).cancelOn(signal)) ?? [];
}

export async function startLogs(paneID: string, runID: string, row: Ref, options: LogOptions) {
  await ResourceService.StartLogs(paneID, runID, reference(row), options);
}
