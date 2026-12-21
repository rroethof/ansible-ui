import { Link, useNavigate } from "react-router-dom";
import { ChevronDown } from "lucide-react";
import { useId, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type Template, type WorkflowRun } from "../lib/api";
import { ErrorText, Modal, Spinner } from "./ui";

type LaunchProps={wf:{id:string;name:string};direct?:boolean;edit?:()=>void;reason?:string};

export function TemplateStages({task,edit}:{task:Template;edit:()=>void}){
  const reason=task.app!=="ansible" ? "Requires an Ansible task" :
    task.surveyVars?.length ? "Survey fields require a regular run" :
    task.cliArgs?.length ? "Custom arguments prevent target review" :
    task.inventoryIds?.length && !task.inventoryId ? "Select a default inventory" : "";
  return <StageLauncher wf={task} direct edit={edit} reason={reason}/>;
}

export function StageLauncher({wf,direct,edit,reason}:LaunchProps) {
  const [open,setOpen]=useState(false);
  const menu=useRef<HTMLDivElement>(null);
  const id=useId();
  return <>
    <button type="button" aria-label={"More run options for "+wf.name} title="More run options"
      className="btn-primary px-2 py-1.5" popoverTarget={id}
      onClick={e=>{
        const rect=e.currentTarget.getBoundingClientRect();
        if(menu.current){
          const style=menu.current.style;
          style.left=Math.max(8,rect.right-(reason?240:160))+"px";
          const up=window.innerHeight-rect.bottom<(reason?180:72);
          style.top=up?"auto":rect.bottom+5+"px";
          style.bottom=up?window.innerHeight-rect.top+5+"px":"auto";
        }
      }}><ChevronDown size={14}/></button>
    <div popover="auto" ref={menu} id={id} className="card fixed m-0 p-1 text-sm text-ink shadow-lg" style={{width:reason?240:160}}>
      <button className="btn-ghost w-full justify-start" disabled={!!reason}
        onClick={()=>{menu.current?.hidePopover();setOpen(true)}}>Staged run</button>
      {reason && <p className="p-2 text-xs text-ink-dim">{reason}. <button className="text-accent underline" onClick={()=>{menu.current?.hidePopover();edit?.()}}>Edit template</button></p>}
    </div>
    {open && <Plan wf={wf} direct={direct} edit={edit} close={()=>setOpen(false)}/>}
  </>;
}

function Plan({wf,close,direct,edit}:LaunchProps & {close:()=>void}) {
  const navigate=useNavigate();
  const [reason,setReason]=useState("");
  const [reference,setReference]=useState("");
  const qc=useQueryClient();
  const [probe,setProbe]=useState(false);
  const [port,setPort]=useState(443);
  const [recoveryId,setRecovery]=useState("");
  const [pilot,setPilot]=useState<string[]>([]);
  const [size,setSize]=useState(10);
  const [until,setUntil]=useState("");
  const [search,setSearch]=useState("");
  const preview=useMutation({mutationFn:()=>api.previewStages(wf.id,direct)});
  const plan=preview.data;
  const hosts=plan?.hosts || [];
  const rest=hosts.filter(h=>!pilot.includes(h));
  const batches=[pilot];
  if(Number.isInteger(size) && size>0) {
    for(let i=0;i<rest.length;i+=size) batches.push(rest.slice(i,i+size));
  }
  const start=useMutation({
    mutationFn:()=>api.startStages(wf.id,{requestId:plan!.requestId,fingerprint:plan!.fingerprint,
      port:probe?port:0,recoveryId:probe?recoveryId:"",batches,reason,reference,deadline:new Date(until).toISOString()},direct),
    onSuccess:result=>{void qc.invalidateQueries({queryKey:["workflowRuns"]}); close();if(direct||result.status==="awaiting")navigate("/runs/"+result.runId);}
  });
  const ready=(!probe||(Number.isInteger(port)&&port>0&&port<=65535)) && (!plan?.independent||!!reason.trim()) && !!pilot.length && batches.length>=2 && batches.length<=100 && Date.parse(until)>Date.now();
  return <Modal open onClose={start.isPending?()=>{}:close} title={"Staged run · "+wf.name}
    footer={<>
      <button className="btn-outline" onClick={close} disabled={start.isPending}>Cancel</button>
      {plan ? <button className="btn-primary" disabled={!ready||start.isPending} onClick={()=>start.mutate()}>{plan.independent?"Request approval":probe?"Start pre-check":"Start pilot"}</button>
        : <button className="btn-primary" disabled={preview.isPending} onClick={()=>preview.mutate()}>{preview.isPending && <Spinner/>} Review hosts</button>}
    </>}>
    <div className="space-y-3 text-sm">
      <p>Uses the saved task and workflow defaults. Each batch needs manual continuation. A failed, unreachable or unverified host stops the plan.</p>
      <p className="text-warn">Check the playbook for reboots or delegated tasks before starting. Use a separate authorized action for reboots.</p>
      {plan && <>
        <p className="break-all">Inventory · {plan.inventoryName} · Limit · {plan.limit||"all"} · {plan.revision||"Local files"}</p>
        {!plan.revision && <p className="text-ink-muted">Service checks require a Git-backed project.</p>}
        {plan.revision && <>
          <label className="block"><input type="checkbox" checked={probe} onChange={e=>setProbe(e.target.checked)}/> Check a service before and after each batch</label>
          {probe && <div className="space-y-2 rounded-lg border border-border p-3">
            <label>Local TCP port<input type="number" min={1} max={65535} className="input" value={port||""} onChange={e=>setPort(Number(e.target.value))}/></label>
            <p>Review · Built-in Ansible wait_for checks 127.0.0.1:{port} on each selected host for up to 10 seconds. This checks connectivity only. Each phase needs a manual start.</p>
            <label>Separate recovery task (optional)<select className="input" value={recoveryId} onChange={e=>setRecovery(e.target.value)}>
              <option value="">None</option>
              {Object.entries(plan.recovery??{}).map(([id,name])=><option key={id} value={id}>{name}</option>)}
            </select></label>
          </div>}
        </>}
        {plan.independent && <>
          <p>One independent approval covers this exact plan for up to one hour. Only the requester can continue. Keep secrets out of the reason.</p>
          <label className="block">Reason for change<input className="input" maxLength={240} value={reason} onChange={e=>setReason(e.target.value)}/></label>
        </>}
        <label className="block">Change reference (optional)<input className="input" placeholder="CHG-1234" maxLength={80} value={reference} onChange={e=>setReference(e.target.value)}/>
          <span className="text-xs text-ink-dim">Visible in change reports. Do not enter secrets.</span>
        </label>
        <label className="label">Pilot hosts · {pilot.length} of {hosts.length}
          <input className="input" placeholder="Search hosts" value={search} onChange={e=>setSearch(e.target.value)}/>
        </label>
        <div className="max-h-36 overflow-auto rounded-lg border border-border p-2">
          {hosts.filter(h=>h.toLowerCase().includes(search.toLowerCase())).map(h=>
            <label key={h} className="flex items-center gap-2 break-all py-1 font-mono">
              <input type="checkbox" checked={pilot.includes(h)} onChange={e=>setPilot(e.target.checked?[...pilot,h]:pilot.filter(v=>v!==h))}/>{h}
            </label>)}
        </div>
        <label className="block">Follow-up batch size<input className="input" type="number" min={1} value={size||""} onChange={e=>setSize(Number(e.target.value))}/></label>
        <label className="block">Latest start time (local)<input className="input" type="datetime-local" value={until} onChange={e=>setUntil(e.target.value)}/></label>
        <div className="max-h-40 space-y-1 overflow-auto break-all text-xs">
          {until && <p>Latest start · {new Date(until).toLocaleString()}</p>}
          {batches.map((part,i)=><p key={i}><strong>{i?"Batch "+(i+1):"Pilot"}</strong> · {part.join(", ")||"Select pilot hosts"}</p>)}
        </div>
        {(!rest.length||batches.length>100) && <ErrorText>Include at least one follow-up host and at most 100 batches.</ErrorText>}
      </>}
      {edit && preview.error && <button className="text-accent underline" onClick={()=>{close();edit();}}>Edit template</button>}
      {(preview.error||start.error) && <ErrorText>{(preview.error||start.error)?.message}</ErrorText>}
    </div>
  </Modal>;
}

function HostLink({host,project,inventory}:{host:string;project:string;inventory?:string}){
  const search=new URLSearchParams({tab:"history",host,projectId:project,inventoryId:inventory||""});
  return <Link className="text-accent underline" to={"/runs?"+search} aria-label={"History for "+host}>{host}</Link>;
}

export function ServiceResults({wr}:{wr:WorkflowRun}) {
  const first=wr.steps[0]?.batch;
  if(!first?.port)return null;
  return <div className="space-y-2 text-sm">
    <strong>Service check · TCP 127.0.0.1:{first.port}</strong>
    {wr.steps.map(st=>{
      const b=st.batch;
      if(!b||!st.runId)return null;
      const verified=new Set(b.completed);
      const failed=new Set(b.failed);
      return <details key={st.runId} open={st.status==="failed"}>
        <summary className="cursor-pointer">{st.name} · {st.status}</summary>
        <a className="text-accent underline" href={"/runs/"+st.runId}>View output</a>
        {b.hosts.map(h=><p key={h} className="break-all">{failed.has(h)?<HostLink host={h} project={wr.projectId} inventory={st.inventoryId}/>:h} · {failed.has(h)?"Failed":verified.has(h)?"Passed":st.status==="running"?"Pending":"Unverified"}</p>)}
      </details>;
    })}
    {wr.status==="failed" && <div role="alert" className="rounded border border-border p-2">
      <strong>Recovery checklist</strong>
      <ol className="list-decimal pl-5"><li>Review affected hosts and output for every phase.</li><li>Confirm service state and the last successful change.</li><li>Obtain separate authorization for remediation. Verify recovery before creating another plan.</li></ol>
      {first.recoveryId && <a className="text-accent underline" href={"/templates?recovery="+encodeURIComponent(first.recoveryId)}>Review recovery task</a>}
    </div>}
  </div>;
}

export function ChangeReport({id}:{id:string}) {
  const path="/api/workflow-runs/"+encodeURIComponent(id)+"/report?format=";
  return <div className="flex flex-wrap items-center gap-2 py-2 text-xs">
    <strong>Change report</strong>
    <a className="btn-outline" target="_blank" rel="noopener noreferrer" href={path+"print"}>View / print</a>
    <a className="btn-outline" download href={path+"json"}>Download JSON</a>
  </div>;
}

export function StageProgress({wr}:{wr:WorkflowRun}) {
  const qc=useQueryClient();
  const navigate=useNavigate();
  const steps=wr.steps;
  const next=steps.findIndex(s=>s.status==="pending");
  const deadline=new Date(steps[0].batch!.deadline);
  const resume=useMutation({
    mutationFn:(previous:string)=>api.continueStage(wr.id,previous),
    onSuccess:result=>navigate("/runs/"+result.runId),
    onSettled:()=>qc.invalidateQueries({queryKey:["workflowRuns"]})
  });
  const groups=["completed","failed","skipped"] as const;
  const changes=steps.filter(s=>!s.batch?.phase||s.batch.phase==="Change");
  const done=new Set(changes.flatMap(s=>groups.flatMap(k=>s.batch?.[k]||[])));
  const remaining=changes.flatMap(s=>s.batch?.hosts||[]).filter(h=>!done.has(h));
  return <div className="w-full space-y-2 border-t border-border py-2 text-xs">
    <p>Latest start · {deadline.toLocaleString()}</p>
    <ServiceResults wr={wr}/>
    {!steps[0].batch?.port && steps.map(st=>st.batch?.failed?.map(h=><p key={st.runId+h}>Failed · <HostLink host={h} project={wr.projectId} inventory={st.inventoryId}/></p>))}
    {[...groups,"remaining" as const].map(k=>{
      const hosts=k==="remaining"?remaining:changes.flatMap(s=>s.batch?.[k]||[]);
      return <details key={k}><summary className="cursor-pointer capitalize">{k} · {hosts.length}</summary>
        <p className="break-all font-mono">{hosts.join(", ")||"—"}</p></details>;
    })}
    {wr.status==="paused" && next>0 && <>
      <p className="break-all">Up next · {steps[next].batch?.hosts.join(", ")}</p>
      <button className="btn-outline" disabled={resume.isPending||Date.now()>=deadline.getTime()}
        onClick={()=>resume.mutate(steps[next-1].runId!)}>{steps[next].batch?.phase?"Continue · "+steps[next].name:"Continue batch "+(next+1)}</button>
    </>}
    {resume.error && <ErrorText>{resume.error.message}</ErrorText>}
  </div>;
}
