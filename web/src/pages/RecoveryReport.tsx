import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type RecoveryResult } from "../lib/api";
import { ErrorText, Spinner } from "../components/ui";

const kinds = {backup:"Backup", checksum:"File checksum", restore:"Isolated restore rehearsal"};
const date = (v:string|null) => v ? new Date(v).toLocaleString() : "Unknown";
const space = (v:number|null) => v == null ? "Unknown" : (v/2**30).toFixed(2)+" GiB";

export function RecoveryReport(){
  const report=useQuery({queryKey:["preflight"],queryFn:api.preflight,refetchOnMount:"always"});
  const data=report.data;
  if(report.error) return <ErrorText>Preflight unavailable. {report.error.message}</ErrorText>;
  if(!data) return <Spinner/>;
  const w=data.work;
  return <div className="space-y-4 text-sm">
    <section className="card space-y-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div><h2 className="font-semibold">Upgrade preflight</h2>
          <p className="text-xs text-ink-dim">Read-only · {date(data.asOf)}</p></div>
        <button className="btn-outline" disabled={report.isFetching} onClick={()=>report.refetch()}>Refresh</button>
      </div>
      <div className="grid gap-3 md:grid-cols-2">
        <div><h3 className="label">Installation</h3>
          <p>API {data.apiVersion} · Data volume free {space(data.dataFreeBytes)}</p>
          <p>Dispatch · {w?.paused==null?"Unknown":w.paused?"Paused":"Enabled"}</p>

        </div>
        <div><h3 className="label">Work in progress</h3>
          {w ? <>
            <p className={w.active||w.workflows?"text-warn":""}>{w.active} active runs · {w.queued} queued · {w.awaiting} awaiting approval</p>
            <p>{w.workflows} running workflows · {w.pausedPlans} paused plans</p>
          </>:"Unknown"}
        </div>
      </div>
      <div className="space-y-2">
        <h3 className="label">Host storage</h3>
        {data.storage?.fresh ? <>
          <p className="text-xs text-ink-dim">Observed {new Date(data.storage.observedAt*1000).toLocaleString()} · Shared filesystems appear once. Warnings start at 15% free space or inodes.</p>
          {data.storage.filesystems.map(f=><div key={f.id} className="flex flex-wrap justify-between gap-2 border-b border-border py-2">
            <strong className="capitalize">{f.roles.join(" · ")}</strong>
            <span className={f.low?"text-warn":""}>{f.low?"Low capacity · ":""}{space(f.freeBytes)} free of {space(f.totalBytes)} · {f.totalInodes?f.freeInodes.toLocaleString()+" of "+f.totalInodes.toLocaleString()+" inodes free":"Inodes unknown"}</span>
          </div>)}
          {!!data.storage.unknown.length && <p className="text-warn">Unknown locations · {data.storage.unknown.join(", ")}</p>}
          <p>Latest backup age · {data.storage.backupAgeSeconds==null?"Unknown":Math.floor(data.storage.backupAgeSeconds/3600)+" h "+Math.floor(data.storage.backupAgeSeconds%3600/60)+" min"}</p>
          <p className="text-xs text-ink-dim">Based on the dump timestamp. Confirm integrity and restore evidence separately.</p>
        </> : <p className="text-warn">Host storage unknown · Run deploy/storage.py scan on the host. Samples expire after 15 minutes.</p>}
      </div>
      <div><h3 className="label">Runner compatibility</h3>
        <p className="text-xs text-ink-dim">Compares live versions with this API. Check the target release notes before upgrading.</p>
        {data.runners==null?"Unknown":!data.runners.length?"No registered runners":data.runners.map(r=>
          <p key={r.name} className="break-all border-b border-border py-2">{r.name} · {r.online?"Online":"Offline"} · {r.version||"Unknown"} · <span className={r.compatibility==="match"?"text-success":"text-warn"}>{r.compatibility}</span> · Temp free {space(r.freeBytes)}</p>)}
      </div>
      <div><h3 className="label">Upcoming schedules · up to 10 active entries</h3>
        {data.schedules==null?"Unknown":!data.schedules.length?"None":data.schedules.map((s,i)=>
          <p className="break-words" key={i}>{s.name} · {date(s.next)}</p>)}
      </div>
    </section>
    <section className="card space-y-3 p-4">
      <h2 className="font-semibold">Recovery records</h2>
      <p className="text-ink-dim">Administrator reports only. A matching checksum does not prove a backup can be restored.</p>
      {Object.entries(kinds).map(([kind,title])=>{
        const rows=data.checks?.filter(c=>c.kind===kind);
        return <div key={kind}><h3 className="label">{title}</h3>
          {rows==null?"Unknown":!rows.length?"No result recorded":rows.map((c,i)=>
            <p key={c.recordedAt} className="break-words">{i?"Last success":"Latest"} · <span className={c.outcome==="passed"?"text-success":"text-danger"}>{c.outcome}</span> · {c.version} · {date(c.observedAt)} · {c.actor}</p>)}
        </div>;
      })}
      <RecordForm current={data.apiVersion}/>
    </section>
  </div>;
}

function RecordForm({current}:{current:string}){
  const qc=useQueryClient();
  const [kind,setKind]=useState<RecoveryResult["kind"]>("backup");
  const [version,setVersion]=useState(current);
  const [when,setWhen]=useState("");
  const [outcome,setOutcome]=useState("");
  const save=useMutation({
    mutationFn:api.recordRecovery,
    onSuccess:()=>{setWhen("");setOutcome("");return qc.invalidateQueries({queryKey:["preflight"]});}
  });
  return <details className="border-t border-border pt-3">
    <summary className="cursor-pointer font-semibold">Record a completed check</summary>
    <form className="mt-3 grid gap-3 md:grid-cols-2" onSubmit={e=>{
      e.preventDefault();
      if(outcome==="passed"||outcome==="failed") save.mutate({kind,version,outcome,observedAt:new Date(when).toISOString()});
    }}>
      <label>Check<select className="input" value={kind} onChange={e=>setKind(e.target.value as RecoveryResult["kind"])}>
        {Object.entries(kinds).map(([k,title])=><option key={k} value={k}>{title}</option>)}
      </select></label>
      <label>Version<input required className="input" value={version} onChange={e=>setVersion(e.target.value)}/></label>
      <label>Completed at (local)<input required type="datetime-local" className="input" value={when} onChange={e=>setWhen(e.target.value)}/></label>
      <label>Outcome<select required className="input" value={outcome} onChange={e=>setOutcome(e.target.value)}>
        <option value="">Select result</option><option value="passed">Passed</option><option value="failed">Failed</option>
      </select></label>
      <button disabled={save.isPending} className="btn-primary">Record result</button>
      {save.error && <ErrorText>{save.error.message}</ErrorText>}
      {save.isSuccess && <p role="status">Result recorded</p>}
    </form>
  </details>;
}
