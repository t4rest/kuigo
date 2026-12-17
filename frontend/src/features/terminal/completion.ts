import type { Block } from "./useCommands";

const resources = ["pods", "deployments", "services", "nodes", "namespaces"];
const flags = ["--context", "--namespace", "--all-namespaces", "--selector", "--output", "-n", "-A", "-l", "-o"];

export function completions(input: string, blocks: Block[]) {
  if (!input.trim()) return [];
  const words = input.trimStart().split(/\s+/);
  const prefix = words.pop()!;
  let options: string[] = [];
  if (!words.length) options = ["kubectl", "k", "history", "clear", "cd", "pwd"];
  else if (words[0] === "k" || words[0] === "kubectl") {
    const previous = words[words.length - 1];
    if (words.length === 1) options = ["get", "logs"];
    else if (previous === "get") options = resources;
    else if (previous === "-o" || previous === "--output") options = ["json", "yaml"];
    else if (previous === "-n" || previous === "--namespace") {
      options = blocks.flatMap(block => block.result?.table?.rows?.map(row => row.namespace) ?? []);
    } else if (previous === "--context") {
      options = blocks.map(block => block.result?.table?.context ?? "");
    } else if (words[1] === "logs") {
      options = prefix.startsWith("-") ? ["--context", "--namespace", "-n", "-c", "--container", "-f", "--follow", "-p", "--previous", "--tail"] :
        blocks.flatMap(({ result }) => result?.table?.resource === "pods" ? result.table.rows?.map(row => row.name) ?? [] : []);
    } else if (prefix.startsWith("-")) options = ["pods", "pod", "po"].includes(words[2]) ? [...flags, "-w", "--watch"] : flags;
    else if (words.length === 3) {
      options = blocks.flatMap(({ result }) =>
        result?.table?.resource === words[2] ? result.table.rows?.map(row => row.name) ?? [] : []);
    }
  }
  const start = input.slice(0, input.length - prefix.length);
  return [...new Set(options)].filter(option => option && option.startsWith(prefix))
    .map(option => start + (option.includes(" ") ? '"' + option + '"' : option));
}
