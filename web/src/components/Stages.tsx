import { useNavigate } from "react-router-dom";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type Template, type WorkflowRun } from "../lib/api";
import { ErrorText, Modal, Spinner } from "./ui";

type LaunchProps={wf:{id:string;name:string};direct?:boolean;edit?:()=>void};

export function TemplateStages({task,edit}:{task:Template;edit:()=>void}){
  const reason=task.app!=="ansible" ? "Requires an Ansible task" :
    task.surveyVars?.length ? "Survey fields require a regular run" :
    task.cliArgs?.length ? "Custom arguments prevent target review" :
    task.inventoryIds?.length && !task.inventoryId ? "Select a default inventory" : "";
  return reason ? <p className="text-xs text-ink-dim">Staged run unavailable · {reason}. <button className="text-accent underline" onClick={edit}>Edit template</button></p>
    : <StageLauncher wf={task} direct edit={edit}/>;
}

export function StageLauncher({wf,direct,edit}:LaunchProps) {
  const [open,setOpen]=useState(false);
  return <>
    <button className="btn-outline" onClick={()=>setOpen(true)}>Staged run</button>
    {open && <Plan wf={wf} direct={direct} edit={edit} close={()=>setOpen(false)}/>}
  </>;
}

function Plan({wf,close,direct,edit}:LaunchProps & {close:()=>void}) {
  const navigate=useNavigate();
  const [reason,setReason]=useState("");
  const [reference,setReference]=useState("");
  const qc=useQueryClient();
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
      batches,reason,reference,deadline:new Date(until).toISOString()},direct),
    onSuccess:result=>{void qc.invalidateQueries({queryKey:["workflowRuns"]}); close();if(direct||result.status==="awaiting")navigate("/runs/"+result.runId);}
  });
  const ready=(!plan?.independent||!!reason.trim()) && !!pilot.length && batches.length>=2 && batches.length<=100 && Date.parse(until)>Date.now();
  return <Modal open onClose={start.isPending?()=>{}:close} title={"Staged run · "+wf.name}
    footer={<>
      <button className="btn-outline" onClick={close} disabled={start.isPending}>Cancel</button>
      {plan ? <button className="btn-primary" disabled={!ready||start.isPending} onClick={()=>start.mutate()}>{plan.independent?"Request approval":"Start pilot"}</button>
        : <button className="btn-primary" disabled={preview.isPending} onClick={()=>preview.mutate()}>{preview.isPending && <Spinner/>} Review hosts</button>}
    </>}>
    <div className="space-y-3 text-sm">
      <p>Uses the saved task and workflow defaults. Each batch needs manual continuation. A failed, unreachable or unverified host stops the plan.</p>
      <p className="text-warn">Check the playbook for reboots or delegated tasks before starting. Use a separate authorized action for reboots.</p>
      {plan && <>
        <p className="break-all">Inventory · {plan.inventoryName} · Limit · {plan.limit||"all"} · {plan.revision||"Local files"}</p>
        {plan.independent && <>
          <p>One independent approval covers this exact plan for up to one hour. Only the requester can continue. Keep secrets out of the reason.</p>
          <label className="block">Reason for change<input className="input" maxLength={240} value={reason} onChange={e=>setReason(e.target.value)}/></label>
          <label className="block">Change reference (optional)<input className="input" maxLength={80} value={reference} onChange={e=>setReference(e.target.value)}/></label>
        </>}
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
  const done=new Set(steps.flatMap(s=>groups.flatMap(k=>s.batch?.[k]||[])));
  const remaining=steps.flatMap(s=>s.batch?.hosts||[]).filter(h=>!done.has(h));
  return <div className="w-full space-y-2 border-t border-border py-2 text-xs">
    <p>Latest start · {deadline.toLocaleString()}</p>
    {[...groups,"remaining" as const].map(k=>{
      const hosts=k==="remaining"?remaining:steps.flatMap(s=>s.batch?.[k]||[]);
      return <details key={k}><summary className="cursor-pointer capitalize">{k} · {hosts.length}</summary>
        <p className="break-all font-mono">{hosts.join(", ")||"—"}</p></details>;
    })}
    {wr.status==="paused" && next>0 && <>
      <p className="break-all">Up next · {steps[next].batch?.hosts.join(", ")}</p>
      <button className="btn-outline" disabled={resume.isPending||Date.now()>=deadline.getTime()}
        onClick={()=>resume.mutate(steps[next-1].runId!)}>Continue batch {next+1}</button>
    </>}
    {resume.error && <ErrorText>{resume.error.message}</ErrorText>}
  </div>;
}
