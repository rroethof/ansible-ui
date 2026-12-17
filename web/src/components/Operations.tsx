import { useQuery } from "@tanstack/react-query";
import { AlertCircle, CalendarClock, Clock, ListOrdered, Server, Star, type LucideIcon } from "lucide-react";
import { Link } from "react-router-dom";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { useProject } from "../lib/project";
import { IncidentInbox } from "./IncidentInbox";
import { isDemo } from "../lib/demo";

type Item = { name: string; detail: string; to: string; alert?: boolean };
function Panel({ title, icon: Icon, href, items, error, empty }: {
  title: string; icon: LucideIcon; href: string; items?: Item[]; error: boolean; empty: string;
}) {
  return <section className="card min-w-0">
    <Link to={href} className="flex items-center gap-2 border-b border-border px-4 py-3 text-sm font-semibold hover:text-accent">
      <Icon size={16} className="text-accent"/>{title}<span className="ml-auto text-ink-faint">→</span>
    </Link>
    {error || !items?.length ? <p className="px-4 py-5 text-sm text-ink-dim">{error ? "Unavailable" : items ? empty : "Loading…"}</p> :
      items.slice(0,4).map((item,i) => <Link key={item.to+i} to={item.to} className="block border-b border-border px-4 py-2 last:border-0 hover:bg-accent/5">
        <div className="truncate text-sm font-medium">{item.name}</div>
        <div className={item.alert ? "text-xs text-danger" : "truncate text-xs text-ink-dim"}>{item.detail}</div>
      </Link>)}
  </section>;
}

export function Operations() {
  const { user } = useAuth();
  const { currentId } = useProject();
  const scope = ["operations",user?.id,currentId];
  const options = { refetchInterval: 15000, gcTime: 0 };
  const pins = useQuery({ ...options, queryKey:["shortcuts",user?.id], queryFn:api.shortcuts, enabled:!isDemo() });
  const tasks = useQuery({ ...options, queryKey:[...scope,"tasks"], queryFn:api.shortcutTemplates, enabled:!isDemo() });
  const runners = useQuery({ ...options, queryKey:["runners"], queryFn:api.listRunners });
  const next = useQuery({ ...options, queryKey:[...scope,"next"], queryFn:()=>api.listSchedules() });
  const failed = useQuery({ ...options, queryKey:[...scope,"failed"], queryFn:()=>api.listRuns({status:"failed",limit:4}) });
  const queue = useQuery({ ...options, refetchInterval:5000, queryKey:[...scope,"queue"], queryFn:()=>api.listRuns({status:"queued",limit:4}) });
  const date = (s:string) => new Date(s).toLocaleString(undefined,{dateStyle:"short",timeStyle:"short"});
  const names = new Map(tasks.data?.map(t=>[t.id,t.name]));
  const shortcuts = (mode:"pinned"|"recent") => tasks.data && pins.data?.filter(p=>p[mode] && names.has(p.id))
    .sort((a,b)=>mode==="recent" ? Date.parse(b.recent!)-Date.parse(a.recent!) : 0)
    .map(p=>({name:names.get(p.id)!,detail:p.project,to:"/templates?view="+mode+"&search="+encodeURIComponent(names.get(p.id)!)}));
  return <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
    {!isDemo() && <IncidentInbox key={String(user?.id)+":"+currentId}/> }
    {!isDemo() && <>
      <Panel title="Pinned tasks" icon={Star} href="/templates?view=pinned" error={pins.isError||tasks.isError} items={shortcuts("pinned")} empty="Star a task in Templates to pin it here."/>
      <Panel title="Recent tasks" icon={Clock} href="/templates?view=recent" error={pins.isError||tasks.isError} items={shortcuts("recent")} empty="No recent tasks"/>
    </>}
    <Panel title="Runner health" icon={Server} href="/runners" error={runners.isError} empty="No runners" items={runners.data?.map(r=>({
      name:r.name, detail:[r.status,r.draining?"draining":"",String(r.active??0)+" active",r.health?.ansible && "Ansible "+r.health.ansible].filter(Boolean).join(" · "),
      alert:r.status!=="online"||r.draining,to:"/runners"})).sort((a,b)=>Number(b.alert)-Number(a.alert))}/>
    <Panel title="Failed runs" icon={AlertCircle} href="/runs" error={failed.isError} empty="No failed runs" items={failed.data?.map(r=>({name:r.name||r.playbook,detail:date(r.createdAt),to:"/runs/"+r.id}))}/>
    <Panel title="Upcoming schedules" icon={CalendarClock} href="/schedules" error={next.isError} empty="No upcoming schedules" items={next.data?.filter(s=>s.active&&s.nextRunAt).sort((a,b)=>Date.parse(a.nextRunAt!)-Date.parse(b.nextRunAt!)).map(s=>({name:s.name||s.templateName||s.cron,detail:date(s.nextRunAt!),to:"/schedules"}))}/>
    <Panel title="Waiting for dispatch" icon={ListOrdered} href="/runs" error={queue.isError} empty="Queue clear" items={queue.data?.map(r=>({name:r.name||r.playbook,detail:Math.max(0,Math.floor((Date.now()-Date.parse(r.createdAt))/1000))+" s · View reason",to:"/runs/"+r.id}))}/>
  </div>;
}
