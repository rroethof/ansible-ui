import { useSearchParams } from "react-router-dom";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import clsx from "clsx";
import { History, Search, User as UserIcon } from "lucide-react";
import { Page, PageHeader } from "../components/PageHeader";
import { EmptyState, Spinner } from "../components/ui";
import { Select } from "../components/Select";
import { api, type Activity } from "../lib/api";
import { actionLabel, fmtRelative, fmtTime } from "../lib/format";
import { usePrefs } from "../lib/prefs";

function tone(action: string): string {
  if (action.includes("success")) return "bg-success";
  if (action.includes("failed")) return "bg-danger";
  if (action.includes("canceled")) return "bg-warn";
  if (action.includes("deleted")) return "bg-danger";
  if (action.includes("launched") || action.includes("created")) return "bg-info";
  return "bg-ink-faint";
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function Audit() {
  const { t, lang } = usePrefs();
  const { user } = useAuth();
  const [params] = useSearchParams();
  const [group, setGroup] = useState("");
  const [search, setSearch] = useState("");
  const [filters, setFilters] = useState({actor:"", projectId:"", action:"", result:params.get("result") || "",from:"",until:""});
  const query = new URLSearchParams();
  for (const [k,v] of Object.entries({...filters, category:group,search})) {
    if (!v) continue;
    if (k === "from" || k === "until") {
      const d = new Date(v);
      if (!Number.isNaN(d.getTime())) query.set(k,d.toISOString());
    } else query.set(k,v);
  }
  const projects = useQuery({queryKey:["projects"],queryFn:api.listProjects});
  const acts = useQuery({
    queryKey: ["activity",user?.id,query.toString()],
    queryFn: () => api.listActivity(500,query.toString()),
    refetchInterval: 10000,
  });

  const groups = useMemo(() => {
    const s = new Set<string>(["auth","user","token","member","role","settings","project","run",group].filter(Boolean));
    for (const a of acts.data ?? []) s.add(a.action.split(".")[0]);
    return Array.from(s).sort();
  }, [acts.data]);

  const rows = (acts.data ?? []).filter((a) => {
    if (!isDemo()) return true;
    if (group && !a.action.startsWith(group + ".")) return false;
    if (search) {
      const q = search.toLowerCase();
      if (!a.actor.toLowerCase().includes(q) && !a.target.toLowerCase().includes(q) && !a.action.toLowerCase().includes(q)) {
        return false;
      }
    }
    return true;
  });

  return (
    <>
      <PageHeader title={t("audit.title")} subtitle={t("audit.subtitle")} />
      <Page>
        {!isDemo() && <div className="mb-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
          {(["actor","action","from","until"] as const).map(k =>
            <label key={k} className="text-xs text-ink-dim">{{actor:"Username",action:"Event type",from:"From (local)",until:"Before (local)"}[k]}
              <input className="input mt-1" type={k==="from" || k==="until" ? "datetime-local" : "text"}
                disabled={k==="actor" && user?.role!=="admin"} value={k==="actor" && user?.role!=="admin" ? user?.username : filters[k]}
                placeholder={k==="action" ? "e.g. auth.login" : ""} onChange={e => setFilters({...filters,[k]:e.target.value})}/>
            </label>)}
          <label className="text-xs text-ink-dim">Project
            <select className="input mt-1" value={filters.projectId} onChange={e => setFilters({...filters,projectId:e.target.value})}>
              <option value="">All projects</option>
              {projects.data?.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </label>
          <label className="text-xs text-ink-dim">Result
            <select className="input mt-1" value={filters.result} onChange={e => setFilters({...filters,result:e.target.value})}>
              <option value="">All results</option>
              {["success","failure","failed","canceled","throttled","verification_required","unknown"].map(v=><option key={v}>{v}</option>)}
            </select>
          </label>
        </div>}
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search size={14} className="pointer-events-none absolute left-2.5 top-2.5 text-ink-faint" />
            <input className="input w-56 pl-8" placeholder={t("audit.search")} value={search} onChange={(e) => setSearch(e.target.value)} />
          </div>
          <Select
            className="w-44"
            value={group}
            onChange={setGroup}
            options={[{ label: t("audit.allCategories"), value: "" }, ...groups.map((g) => ({ label: cap(g), value: g }))]}
          />
          {!isDemo() && <>
            <button className="btn-ghost" onClick={()=>{setFilters({actor:"",projectId:"",action:"",from:"",until:"",result:""}); setSearch(""); setGroup("");}}>Clear filters</button>
            {user?.role==="admin" && <a className="btn-outline" href={"/api/audit/export?"+query.toString()}>Export matches (CSV)</a>}
          </>}
          <span className="ml-auto text-xs text-ink-faint">{rows.length} {t("audit.events")}</span>
        </div>

        {acts.isError ? <p role="alert">Could not load audit events.</p> : acts.isLoading ? (
          <div className="flex justify-center py-20 text-ink-faint"><Spinner /></div>
        ) : rows.length ? (
          <div className="card divide-y divide-border">
            {rows.map((a: Activity) => (
              <div key={a.id} className="flex flex-wrap items-center gap-3 px-4 py-2.5 text-sm">
                <span className={clsx("h-2 w-2 shrink-0 rounded-full", tone(a.action))} />
                <span className="inline-flex w-40 shrink-0 items-center gap-1.5 text-ink-dim">
                  <UserIcon size={13} className="text-ink-faint" />
                  <span className="truncate">{a.actor || t("audit.system")}</span>
                </span>
                <span className="w-44 shrink-0 truncate text-xs font-medium text-ink-dim" title={a.action}>{actionLabel(a.action, t)}</span>
                <span className="min-w-0 flex-1 basis-36 truncate text-ink">
                  {a.target}
                  {a.detail ? <span className="text-ink-faint"> · {a.detail}</span> : null}
                </span>
                <span className="shrink-0 text-xs text-ink-faint" title={fmtTime(a.createdAt)}>{fmtRelative(a.createdAt, lang)}</span>
                {a.result && <div className="flex w-full flex-wrap gap-3 text-xs text-ink-faint">
                  <span className={["failure","failed","throttled"].includes(a.result) ? "text-danger" : "text-ink-dim"}>{a.result}</span>
                  <span>{a.action}</span><span>{fmtTime(a.createdAt)}</span>
                  {a.projectId && <span>{projects.data?.find(p=>p.id===a.projectId)?.name || a.projectId}</span>}
                  <code className="select-all">{a.correlationId}</code>
                </div>}
              </div>
            ))}
          </div>
        ) : (
          <EmptyState icon={<History size={28} />} title={t("audit.none")} description={t("audit.noneHint")} />
        )}
      </Page>
    </>
  );
}
