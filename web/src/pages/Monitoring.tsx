import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Download, ShieldCheck, Radio } from "lucide-react";
import { api, type MonitorConfig } from "../lib/api";
import { isDemo } from "../lib/demo";
import { Spinner, Toggle } from "../components/ui";
import { useToast } from "../components/feedback";

const stamp = (n: number) => n ? new Date(n * 1000).toLocaleString() : "Never";
const groups = ["authentication", "permissions", "secrets", "runs", "settings"];
const key = ["monitoring"];

function DownloadLink({ file, label }: { file: string; label: string }) {
  return <a className="inline-flex items-center gap-1 text-xs text-accent hover:underline" download href={"/monitoring/" + file}>
    <Download size={14} />{label}
  </a>;
}

export function Monitoring() {
  const toast = useToast();
  const client = useQueryClient();
  const [draft, setDraft] = useState<MonitorConfig>();
  const { data, isError } = useQuery({ queryKey: key, queryFn: api.monitoring, enabled: !isDemo(), refetchInterval: 30000, gcTime: 0 });
  const action = useMutation({
    mutationFn: (kind: string) => kind === "save" && draft ? api.saveMonitoring(draft) : api.testMonitoring(kind),
    onSuccess: (value, kind) => {
      client.setQueryData(key, value);
      if (kind === "save") setDraft(undefined);
      toast.success(kind === "save" ? "Monitoring settings saved" : kind === "snapshot" ? "Collection succeeded" : "Test written locally. Check your receiver for monitor.test.");
    },
    onError: (e: Error) => { toast.error(e.message); client.invalidateQueries({ queryKey: key }); },
  });
  if (isDemo()) return <p className="mb-4">Monitoring is available on self-hosted installations.</p>;
  if (isError) return <p role="alert">Could not load monitoring data.</p>;
  if (!data) return <Spinner />;
  const c = draft ?? data.config;
  const h = data.snapshot;
  const issues: string[] = [];
  const now = Math.floor(Date.now() / 1000);
  if (!data.tokenSet) issues.push("Set METRICS_TOKEN on the API. Both metrics endpoints reject requests until it is configured.");
  if (data.denied > Math.max(data.prometheus, data.zabbix)) issues.push("A scrape was rejected. Verify the bearer token and that your proxy forwards Authorization.");
  if (data.tokenSet && !data.config.disablePrometheus && now - data.prometheus > 300)
    issues.push(data.prometheus ? "No Prometheus scrape in five minutes. Check the target and scrape interval." : "No Prometheus scrape since startup. Check the ansible-ui job under Prometheus Targets.");
  if (data.config.zabbix && now - data.zabbix > 300) issues.push("No recent Zabbix poll. Check the host URL and secret token macro.");
  if (data.failed > Math.max(data.written, data.syslog)) issues.push("A delivery failed. Check destination allowlists, collector availability and protocol. Send a test after fixing the configuration.");
  if (!h.database) issues.push("Database unavailable. Check /readyz before interpreting runner counts.");
  else if (!h.runners.length) issues.push("No runners registered. Check runner registration and API connectivity.");
  else if (h.online < h.runners.length) issues.push("Offline runners · " + h.runners.filter(r => !r.online).map(r => r.name || r.id).join(", "));
  const change = (patch: Partial<MonitorConfig>) => setDraft({ ...c, ...patch });
  const test = (kind: string, label: string) => <button className="btn-outline" disabled={action.isPending || !!draft} onClick={() => action.mutate(kind)}>{label}</button>;
  return <section className="card mb-4 space-y-5 p-4 text-sm">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="flex items-center gap-2 font-semibold"><Activity size={16}/>Control plane</h2>
      <div className="flex flex-wrap items-center gap-3">
        <a className="text-accent hover:underline" href="https://github.com/rroethof/ansible-ui/blob/master/docs/MONITORING.md" target="_blank" rel="noreferrer">Setup guide ↗</a>
        {test("snapshot", "Test collection")}
      </div>
    </div>
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {[["Database", h.database ? "Ready" : "Unavailable"], ["Online runners", h.online + " / " + h.runners.length],
        ["Queued · oldest", h.queue + " · " + Math.floor(h.queueAge) + "s"], ["Failed · last hour", h.failedHour],
        ["Overdue schedules", h.overdue], ["Delivery errors", h.deliveryFailures],
        ["Last error", stamp(data.failed)], ["Last run syslog write", stamp(data.syslog)]].map(([label, value]) =>
        <div key={label} className="rounded-lg border border-border p-3">
          <div className="text-xs text-ink-dim">{label}</div><div className="mt-1 font-semibold tabular-nums">{value}</div>
        </div>)}
    </div>
    <div className="rounded-lg border border-border p-4">
      <h3 className="mb-2 font-semibold">Diagnostics</h3>
      {issues.length ? <ul className="list-disc space-y-1 pl-5 text-xs">{issues.map(issue => <li key={issue}>{issue}</li>)}</ul> : <p className="text-xs text-ink-dim">No local warnings.</p>}
      <p className="mt-2 text-xs text-ink-dim">Last rejected scrape · {stamp(data.denied)} · Last delivery error · {stamp(data.failed)}</p>
    </div>
    <div className="grid gap-4 md:grid-cols-2">
      <div className="space-y-3 rounded-lg border border-border p-4">
        <Toggle checked={!c.disablePrometheus} onChange={v => change({ disablePrometheus: !v })} label="Prometheus"/>
        <code>/metrics</code>
        <p className="text-xs text-ink-dim">Last scrape · {stamp(data.prometheus)}</p>
        <DownloadLink file="prometheus.yml" label="Scrape configuration"/>{" · "}
        <DownloadLink file="alerts.yml" label="Alerts"/>
      </div>
      <div className="space-y-3 rounded-lg border border-border p-4">
        <Toggle checked={c.zabbix} onChange={v => change({ zabbix: v })} label="Zabbix by HTTP"/>
        <code>/metrics/zabbix</code>
        <p className="text-xs text-ink-dim">Last poll · {stamp(data.zabbix)}</p>
        <DownloadLink file="zabbix.yaml" label="Zabbix 7.0 template"/>
      </div>
    </div>
    <p className={data.tokenSet ? "text-xs text-ink-dim" : "text-xs text-amber-500"}>{data.tokenSet ? "Bearer token configured for both endpoints." : "Both metrics endpoints are locked."}</p>
    <div className="space-y-3 border-t border-border pt-4">
      <h3 className="font-semibold">Grafana dashboards</h3>
      <p className="text-xs text-ink-dim">Import a dashboard in Grafana and select the Prometheus source that scrapes the ansible-ui job.</p>
      <div className="flex flex-wrap gap-4">
        <DownloadLink file="grafana-runs.json" label="Runs and queues"/>
        <DownloadLink file="grafana-runners.json" label="Runners and delivery"/>
      </div>
    </div>
    <div className="space-y-3 border-t border-border pt-4">
      <h3 className="flex items-center gap-2 font-semibold"><ShieldCheck size={16}/>Wazuh</h3>
      <div className="flex flex-wrap gap-2">
        {(["off","stdout","syslog"] as const).map(mode => <button key={mode} aria-pressed={mode === c.mode} className={mode === c.mode ? "btn-primary" : "btn-outline"} onClick={() => change({ mode })}>
          {{ off: "Off", stdout: "Container output", syslog: "Syslog" }[mode]}
        </button>)}
      </div>
      <div className="flex flex-wrap gap-4">{groups.map(g => <label key={g} className="flex items-center gap-2 capitalize">
        <input type="checkbox" checked={c.groups.includes(g)} onChange={e => change({groups: e.target.checked ? [...c.groups,g] : c.groups.filter(x => x !== g)})}/>{g}
      </label>)}</div>
      <p className="text-xs text-ink-dim">Syslog uses the saved destination below. Activity times and errors cover this API instance since startup. A local write does not confirm receipt.</p>
      <p className="text-xs">Last attempt · {stamp(data.attempt)} &nbsp; Last write · {stamp(data.written)}</p>
      <div className="flex flex-wrap items-center gap-4">
        <DownloadLink file="decoder.xml" label="Syslog decoder"/>
        <DownloadLink file="wazuh.xml" label="Wazuh rules"/>
        <DownloadLink file="samples.jsonl" label="Sample events"/>
      </div>
    </div>
    <div className="flex flex-wrap items-center gap-2 border-t border-border pt-4">
      <button className="btn-primary" disabled={!draft || action.isPending || (c.zabbix && !data.tokenSet)} onClick={() => action.mutate("save")}>Save monitoring</button>
      {draft && <button className="btn-outline" onClick={() => setDraft(undefined)}>Discard</button>}
      <Radio size={16} className="ml-auto text-ink-dim"/>
      {c.mode !== "off" && test("wazuh","Test Wazuh")}
      {test("syslog","Test saved syslog")}
    </div>
  </section>;
}
