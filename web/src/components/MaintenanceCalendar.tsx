import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { CalendarClock } from "lucide-react";
import { api, type CalendarPolicy } from "../lib/api";
import { useProject } from "../lib/project";

export function MaintenanceCalendar() {
  const { currentId } = useProject();
  return currentId ? <Agenda key={currentId} id={currentId}/> :
    <p className="card mb-4 p-4 text-ink-muted">Select a project to see its maintenance calendar.</p>;
}

function Agenda({id}: {id:string}) {
  const calendar = useQuery({queryKey:["calendar",id],queryFn:()=>api.calendar(id),refetchInterval:30000});
  const [editing,setEditing] = useState(false);
  const save = useMutation({
    mutationFn:(p:CalendarPolicy)=>api.saveCalendar(id,p),
    onSuccess:async()=>{await calendar.refetch();setEditing(false)},
  });
  const data = calendar.data;
  if (calendar.error) return <p role="alert">{calendar.error.message}</p>;
  if (!data) return <p>Loading maintenance calendar…</p>;
  const {policy,items,manage} = data;
  const format = new Intl.DateTimeFormat("en-GB",{timeZone:policy.zone,day:"numeric",month:"short",year:"numeric",hour:"2-digit",minute:"2-digit",timeZoneName:"shortOffset"});
  const stamp = (s:string)=>format.format(new Date(s));
  return <section className="card mb-5 p-4 space-y-3">
    <div className="flex items-center flex-wrap gap-3">
      <CalendarClock size={18}/><h2 className="font-semibold">Maintenance calendar</h2>
      <span className="text-sm text-ink-muted">{policy.zone} · {policy.enforce?"Restricted starts":"Advisory"}</span>
      {manage && !editing && <button className="btn ml-auto" onClick={()=>{save.reset();setEditing(true)}}>Manage windows</button>}
    </div>
    {!!policy.excluded?.length && <p>Excluded dates · {policy.excluded.join(", ")}</p>}
    {editing && <Editor policy={policy} pending={save.isPending} submit={save.mutate} cancel={()=>setEditing(false)}/>}
    {editing && save.error && <p role="alert">{save.error.message}</p>}
    {!items.length && <p className="text-sm text-ink-muted">No upcoming changes or paused batches.</p>}
    {items.map((item,i)=><div key={i} className="border-t border-border pt-3 text-sm break-words">
      <div className="flex flex-wrap gap-2"><strong>{item.name}</strong> · {item.kind}
        {item.conflict && <strong className="text-red-500">Host conflict</strong>}
      </div>
      <p>{item.kind==="Paused"?"Resume before "+stamp(item.end):stamp(item.start)+(item.start===item.end?"":" – "+stamp(item.end))}</p>
      {item.blocked && <p className="text-red-500">Blocked · {item.blocked}</p>}
      <p className="text-ink-muted">Hosts · {item.unknown?"Unknown":item.hosts?.join(", ")}</p>
    </div>)}
    <p className="text-xs text-ink-muted">Conflicts compare exact host aliases. Scheduled runs show their next start only. Unknown targets cannot be compared.</p>
  </section>;
}

function Editor({policy,pending,submit,cancel}:{policy:CalendarPolicy;pending:boolean;submit:(p:CalendarPolicy)=>void;cancel:()=>void}) {
  const [windows,setWindows] = useState(policy.windows ?? []);
  return <form className="space-y-3 text-sm" onSubmit={event=>{
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const value=(key:string)=>String(form.get(key)??"").trim();
    const list=(key:string)=>value(key).split(/[,\s]+/).filter(Boolean);
    submit({zone:value("zone"),enforce:form.has("enforce"),excluded:list("excluded"),
      windows:windows.map((w,i)=>({...w,hosts:list("hosts"+i)}))});
  }}>
    <label className="block">Project time zone<input required className="input" name="zone" defaultValue={policy.zone} placeholder="Europe/Amsterdam"/></label>
    <label className="block">Excluded local dates<input className="input" name="excluded" defaultValue={policy.excluded?.join(", ")} placeholder="2026-12-25, 2026-12-26"/></label>
    <label className="block"><input type="checkbox" name="enforce" defaultChecked={policy.enforce}/> Restrict all project run starts to these windows. With no windows, all starts are blocked.</label>
    <p className="text-ink-muted">Enter times in UTC. The calendar displays them in the project zone. Hosts are planning notes only. Saving a window never starts a run.</p>
    {windows.map((w,i)=>{
      const update=(patch:Partial<typeof w>)=>setWindows(windows.map((row,j)=>i===j?{...row,...patch}:row));
      return <fieldset key={i} className="grid gap-3 sm:grid-cols-2 border border-border rounded-lg p-3">
        <label>Name<input className="input" required value={w.name} onChange={e=>update({name:e.target.value})}/></label>
        <label>Host aliases<input className="input" name={"hosts"+i} value={w.hosts?.join(",")??""} onChange={e=>update({hosts:e.target.value.split(",")})} placeholder="web01, web02"/></label>
        {(["start","end"] as const).map(key=><label key={key}>{key==="start"?"Start":"End"} (UTC)
          <input required type="datetime-local" className="input" value={w[key]?new Date(w[key]).toISOString().slice(0,16):""} onChange={e=>update({[key]:e.target.value?e.target.value+":00Z":""})}/>
        </label>)}
        <button type="button" className="btn" onClick={()=>setWindows(windows.filter((_,j)=>i!==j))}>Remove window</button>
      </fieldset>
    })}
    <div className="flex flex-wrap gap-2">
      <button type="button" className="btn" onClick={()=>setWindows([...windows,{name:"",hosts:[],start:"",end:""}])}>Add window</button>
      <button className="btn-primary" disabled={pending}>Save calendar</button>
      <button type="button" className="btn" disabled={pending} onClick={cancel}>Cancel</button>
    </div>
  </form>;
}
