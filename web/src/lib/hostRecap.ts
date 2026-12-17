type HostResult = { host: string; status: string; task: number; line: number; rank: number };

// Use the saved log for historical runs, including logs from before v0.9.
export function hostRecap(lines: string[]): HostResult[] {
  const hosts = new Map<string, HostResult>();
  let task = -1;
  for (const [line, raw] of lines.entries()) {
    const text = raw.replace(/\x1b\[[0-9;]*m/g, "").trim();
    if (/^(TASK|RUNNING HANDLER) \[/.test(text)) task = line;
    if (/^PLAY RECAP\b/.test(text)) break;
    const match = /^(fatal|failed|skipping|ok|changed): \[([^\]]+)\](.*)$/.exec(text);
    if (!match) continue;
    const host = match[2].split(" -> ")[0];
    const status = match[1] === "fatal" ? (match[3].includes("UNREACHABLE!") ? "unreachable" : "failed")
      : match[1] === "skipping" ? "skipped" : match[1];
    const rank = ["ok", "changed", "skipped", "failed", "unreachable"].indexOf(status);
    if (rank >= (hosts.get(host)?.rank ?? -1)) {
      hosts.set(host, { host, status, task: task < 0 ? line : task, line, rank });
    }
  }
  return [...hosts.values()].sort((a,b) => b.rank - a.rank);
}
