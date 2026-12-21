import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Inbox } from "lucide-react";
import { api, type Incident } from "../lib/api";
import { useAuth } from "../lib/auth";
import { useProject } from "../lib/project";

const date = (value:string) => new Date(value).toLocaleString();
const runLink = (id:string,label:string) =>
  id && <Link className="text-accent hover:underline" to={"/runs/"+id}>{label}</Link>;

export function IncidentInbox() {
  const { currentId } = useProject();
  const { user } = useAuth();
  const incident=new URLSearchParams(location.search).get("incident")||"";
  const [closed,setClosed] = useState(false);
  const [offset,setOffset] = useState(0);
  const query = useQuery({
    queryKey:["incidents",user?.id,currentId,closed,offset,incident],
    queryFn:()=>api.incidents(closed,offset,incident),
    refetchInterval:10000, gcTime:0,
  });
  const items = query.data?.items ?? [];
  return <section id="inbox" className="card col-span-full min-w-0">
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
      <h2 className="flex items-center gap-2 text-sm font-semibold"><Inbox size={16} className="text-accent"/>Incident inbox</h2>
      <div className="flex gap-2">
        {incident && <Link className="btn-outline" to="/">All incidents</Link>}
        {[false,true].map(value=><button key={String(value)} className={value===closed?"btn-outline text-accent":"btn-ghost"}
          aria-pressed={value===closed} onClick={()=>{setClosed(value);setOffset(0);}}>{value?"Closed":"Active"}</button>)}
      </div>
    </div>
    {query.isError || !items.length ?
      <p className="p-4 text-sm text-ink-dim">{query.isError?"Could not load incidents":query.isLoading?"Loading…":closed?"No closed incidents":"No active incidents"}</p> :
      <div className="max-h-96 divide-y divide-border overflow-auto">
        {items.map(i=><IncidentRow key={i.id} item={i}/>)}
      </div>}
    {(offset>0||query.data?.more)&&<div className="flex justify-end gap-2 p-2">
      <button className="btn-ghost" disabled={!offset} onClick={()=>setOffset(offset-20)}>Previous</button>
      <button className="btn-ghost" disabled={!query.data?.more} onClick={()=>setOffset(offset+20)}>Next</button>
    </div>}
  </section>;
}

function IncidentRow({item:i}:{item:Incident}){
  const [draft,setDraft] = useState<{action:"acknowledge"|"resolve";owner:string;note:string;revision:number}>();
  const qc = useQueryClient();
  const mutation = useMutation({
    mutationFn:()=>api.changeIncident(i.id,{projectId:i.projectId,...draft!}),
    onSuccess:()=>{setDraft(undefined);qc.invalidateQueries({queryKey:["incidents"]});},
    onError:()=>qc.invalidateQueries({queryKey:["incidents"]}),
  });
  const open = (action:"acknowledge"|"resolve")=>{
    mutation.reset();
    setDraft({action,owner:i.owner,note:action==="resolve"?"":i.note,revision:i.revision});
  };
  return <details className="px-4 py-3 text-sm">
    <summary className="cursor-pointer break-words">
      <span className={i.closed?"text-success":i.state==="open"?"text-danger":"text-accent"}>{i.state}</span>
      <strong className="mx-2">{i.name}</strong>
      <span className="text-xs text-ink-dim">{i.project} · {i.origin} · {i.count} {i.count===1?"failure":"failures"} · {i.owner||"Unassigned"} · {date(i.last)}</span>
    </summary>
    <div className="mt-3 space-y-2 break-words">
      <p className="text-xs text-ink-dim">First failure {date(i.first)} · Latest {date(i.last)}{i.closed&&" · Closed "+date(i.closed)}</p>
      <div className="flex flex-wrap gap-3">
        {runLink(i.latest,"Latest failure")}{runLink(i.previous,"Previous success")}{runLink(i.recovery,"Recovery run")}
      </div>
      {i.runs.length>1&&<details><summary className="cursor-pointer">Retained failures ({i.runs.length})</summary>
        <div className="flex flex-wrap gap-3">{i.runs.map(id=><span key={id}>{runLink(id,id)}</span>)}</div></details>}
      {!i.verified&&!i.closed&&<p>Host coverage is uncertain. Verify recovery and resolve manually.</p>}
      {i.note&&<p>Note · {i.note}</p>}{i.reason&&<p>Resolution · {i.reason}</p>}
      {i.canManage&&!i.closed&&(!draft?<div className="flex gap-2">
        <button className="btn-outline" onClick={()=>open("acknowledge")}>{i.state==="open"?"Acknowledge":"Edit assignment"}</button>
        <button className="btn-outline" onClick={()=>open("resolve")}>Resolve</button>
      </div>:<form className="max-w-xl space-y-2" onSubmit={e=>{e.preventDefault();mutation.mutate();}}>
        {draft.action==="acknowledge"&&<label className="block">Operator username (optional)
          <input className="input w-full" value={draft.owner} maxLength={255} onChange={e=>setDraft({...draft,owner:e.target.value})}/></label>}
        <label className="block">{draft.action==="resolve"?"Resolution reason":"Operator note"}
          <textarea className="input w-full" maxLength={500} required={draft.action==="resolve"} value={draft.note} onChange={e=>setDraft({...draft,note:e.target.value})}/></label>
        <p className="text-xs text-ink-dim">Visible to project members. Keep secrets out of notes.</p>
        {mutation.error&&<p role="alert">{mutation.error.message}</p>}
        {draft.revision!==i.revision&&<p role="alert">This incident changed. Cancel and review the latest failure.</p>}
        <button className="btn-primary" disabled={mutation.isPending||draft.revision!==i.revision||(draft.action==="resolve"&&!draft.note.trim())}>Save</button>
        <button type="button" className="btn-ghost" disabled={mutation.isPending} onClick={()=>setDraft(undefined)}>Cancel</button>
      </form>)}
    </div>
  </details>;
}
