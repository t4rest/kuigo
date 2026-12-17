import * as service from "../../bindings/github.com/t4rest/kuigo/internal/app/terminalservice";
import type { Request } from "../../bindings/github.com/t4rest/kuigo/internal/modules/terminal/models";

export async function open(req: Request) {
  await service.Open(req);
}

export async function read(id: string) {
  return await service.Read(id);
}

export async function resize(id: string, cols: number, rows: number) {
  await service.Resize(id, cols, rows);
}

export async function write(id: string, text: string) {
  await service.Write(id, text);
}

export async function stop(id: string) {
  await service.Stop(id);
}
