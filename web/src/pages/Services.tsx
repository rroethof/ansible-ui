import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Copy, KeyRound, Plus } from "lucide-react";
import { api, type APIToken, type ServiceAccount } from "../lib/api";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { Field, Modal, Spinner } from "../components/ui";
import { useConfirm, useToast } from "../components/feedback";

const access = (run?: boolean) => run ? "Read + launch templates" : "Read only";
const date = (value?: string | null) => value ? new Date(value).toLocaleString() : "Never";

function Scope({run, setRun, allowed}: {run:boolean;setRun:(value:boolean)=>void;allowed:boolean}) {
  return <Field label="Permissions">
    <select className="input" value={run ? "run" : "read"} onChange={e=>setRun(e.target.value==="run")}>
      <option value="read">{access()}</option>
      <option value="run" disabled={!allowed}>{access(true)}</option>
    </select>
  </Field>;
}

export function Services() {
  const {user} = useAuth();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const toast = useToast();
  const [creating, create] = useState(false);
  const [selected, select] = useState("");
  const q = useQuery({queryKey:["services",user?.id],queryFn:api.services,enabled:!isDemo(),gcTime:0});
  const projects = useQuery({queryKey:["projects",user?.id],queryFn:api.listProjects,enabled:!isDemo()});
  const remove = useMutation({
    mutationFn:api.deleteService,
    onSuccess:()=>{select("");qc.invalidateQueries({queryKey:["services"]});qc.invalidateQueries({queryKey:["security"]});},
    onError:(e:Error)=>toast.error(e.message),
  });
  if (isDemo()) return <p>Service accounts are available on self-hosted installations.</p>;
  const current = q.data?.find(a=>a.id===selected) ?? q.data?.[0];
  return <div className="space-y-4">
    <section className="card space-y-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="flex items-center gap-2 font-semibold"><Bot size={18}/> Service accounts</h2>
        <button className="btn-primary" onClick={()=>create(true)}><Plus size={15}/>New service account</button>
      </div>
      <p className="text-sm text-ink-dim">For automation only. Each account is limited to one project and its owner's current permissions. Browser sign-in is unavailable.</p>
      {q.isLoading ? <Spinner/> : q.isError ? <p role="alert">Could not load service accounts.</p> :
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {q.data?.map(a=><button key={a.id} onClick={()=>select(a.id)} aria-pressed={a.id===current?.id}
            className={"space-y-1 rounded-lg border p-3 text-left "+(a.id===current?.id?"border-accent":"border-border")}>
            <strong className="block truncate">{a.name}</strong>
            <p className="break-words text-sm text-ink-dim">{a.purpose}</p>
            <p className="text-xs">Owner · {a.owner}</p>
            <p className="text-xs">{projects.data?.find(p=>p.id===a.projectId)?.name ?? a.projectId} · {access(a.allowRun)}</p>
          </button>)}
        </div>}
      {current && <div className="flex flex-wrap items-center justify-between gap-3">
        <code className="text-xs text-ink-dim">Audit actor · service:{current.id}</code>
        <button className="btn-outline" disabled={remove.isPending} onClick={async()=>{
          if(await confirm({title:"Delete "+current.name+"?",body:"This also revokes all its tokens immediately.",confirmLabel:"Delete"}))remove.mutate(current.id);
        }}>Delete service account</button>
      </div>}
    </section>
    {current && <ApiTokens key={current.id} service={current}/>}
    {creating && <NewService close={()=>create(false)} saved={id=>{select(id);create(false);qc.invalidateQueries({queryKey:["services"]});}}/>}
  </div>;
}

function NewService({close,saved}:{close:()=>void;saved:(id:string)=>void}) {
  const {user}=useAuth();
  const projects=useQuery({queryKey:["projects",user?.id],queryFn:api.listProjects});
  const users=useQuery({queryKey:["users","service-owners"],queryFn:api.listUsers});
  const [name,setName]=useState("");
  const [purpose,setPurpose]=useState("");
  const [ownerId,setOwner]=useState("");
  const [projectId,setProject]=useState("");
  const [allowRun,setRun]=useState(false);
  const save=useMutation({mutationFn:()=>api.createService({name,purpose,ownerId,projectId,allowRun}),onSuccess:a=>saved(a.id)});
  return <Modal open onClose={close} title="New service account" footer={<button className="btn-primary" onClick={()=>save.mutate()}
    disabled={!name.trim()||!purpose.trim()||!ownerId||!projectId||save.isPending}>Create account</button>}>
    <div className="space-y-4">
      <Field label="Name"><input className="input" value={name} maxLength={80} onChange={e=>setName(e.target.value)} placeholder="nightly-monitor"/></Field>
      <Field label="Purpose"><input className="input" value={purpose} maxLength={500} onChange={e=>setPurpose(e.target.value)} placeholder="Report failed runs"/></Field>
      <Field label="Owner"><select className="input" value={ownerId} onChange={e=>setOwner(e.target.value)}>
        <option value="">Select owner</option>{users.data?.filter(u=>!u.suspended&&!u.mustChange).map(u=><option key={u.id} value={u.id}>{u.username}</option>)}
      </select></Field>
      <Field label="Project"><select className="input" value={projectId} onChange={e=>setProject(e.target.value)}>
        <option value="">Select project</option>{projects.data?.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}
      </select></Field>
      <Scope run={allowRun} setRun={setRun} allowed/>
      {save.error && <p role="alert">{save.error.message}</p>}
    </div>
  </Modal>;
}

export function ApiTokens({service}:{service?:ServiceAccount}) {
  const {user}=useAuth();
  const qc=useQueryClient();
  const confirm=useConfirm();
  const toast=useToast();
  const [dialog,open]=useState<APIToken | "new" | null>(null);
  const tokens=useQuery({queryKey:["tokens",user?.id,service?.id],queryFn:()=>api.listTokens(service?.id),gcTime:0,enabled:!isDemo()});
  const projects=useQuery({queryKey:["projects",user?.id],queryFn:api.listProjects,enabled:!isDemo()});
  const refresh=()=>{qc.invalidateQueries({queryKey:["tokens"]});qc.invalidateQueries({queryKey:["security"]});};
  const del=useMutation({mutationFn:(id:string)=>api.deleteToken(id,service?.id),onSuccess:refresh,onError:(e:Error)=>toast.error(e.message)});
  if(isDemo())return <p className="mb-4 text-sm">API tokens are available on self-hosted installations.</p>;
  return <section className="card mb-4 divide-y divide-border">
    <div className="flex flex-wrap items-center justify-between gap-3 p-4">
      <div><h2 className="text-sm font-semibold">{service ? service.name+" · API tokens":"Personal API tokens"}</h2>
        <p className="text-xs text-ink-dim">One project per token · expires after 1–365 days</p></div>
      <button className="btn-outline" onClick={()=>open("new")}><Plus size={15}/>New token</button>
    </div>
    {tokens.isLoading?<Spinner/>:tokens.isError?<p role="alert" className="p-4">Could not load tokens.</p>:!tokens.data?.length?<p className="p-4 text-sm text-ink-dim">No tokens issued.</p>:tokens.data.map(t=>
      <div key={t.id} className="flex flex-wrap items-center gap-3 p-4">
        <KeyRound size={16} className="text-accent"/>
        <div className="min-w-0 flex-1 space-y-1 text-xs text-ink-dim">
          <h3 className="truncate text-sm font-semibold text-ink">{t.name || t.prefix}</h3>
          {t.projectId?<p>{projects.data?.find(p=>p.id===t.projectId)?.name ?? t.projectId} · {access(t.allowRun)}</p>:<p className="text-amber-500">Legacy · inherits your permissions across projects</p>}
          <p>{t.prefix}… · Last used {date(t.lastUsedAt)} · Expires {date(t.expiresAt)}</p>
          {t.rotatedAt&&<p>Rotated {date(t.rotatedAt)}</p>}
          <code>{t.id}</code>
        </div>
        {t.projectId&&t.expiresAt&&Date.parse(t.expiresAt)>Date.now()&&<button className="btn-outline" onClick={()=>open(t)}>Rotate</button>}
        <button className="btn-outline" disabled={del.isPending} onClick={async()=>{
          if(await confirm({title:"Revoke "+t.name+"?",body:"Requests using this token will stop working.",confirmLabel:"Revoke"}))del.mutate(t.id);
        }}>Revoke</button>
      </div>)}
    {dialog&&<TokenDialog close={()=>open(null)} current={dialog==="new"?undefined:dialog} service={service} refresh={refresh}/>}
  </section>;
}

function TokenDialog({current,service,close,refresh}:{current?:APIToken;service?:ServiceAccount;close:()=>void;refresh:()=>void}) {
  const {user}=useAuth();
  const toast=useToast();
  const projects=useQuery({queryKey:["projects",user?.id],queryFn:api.listProjects});
  const [name,setName]=useState("");
  const [projectId,setProject]=useState(service?.projectId ?? "");
  const [allowRun,setRun]=useState(false);
  const [days,setDays]=useState(30);
  const [secret,setSecret]=useState("");
  const issue=useMutation({
    gcTime:0,
    mutationFn:async()=>{
      const t=current?await api.rotateToken(current.id,days,service?.id):await api.createToken({name,projectId,allowRun,expiresDays:days},service?.id);
      setSecret(t.token ?? "");
    },onSuccess:refresh,
  });
  const allowed=service?.allowRun ?? !!projects.data?.find(p=>p.id===projectId)?.capabilities?.includes("run");
  return <Modal open onClose={()=>{if(!issue.isPending)close();}} title={current?"Rotate "+current.name:"New API token"}
    footer={secret?<button className="btn-primary" onClick={close}>Done</button>:<button className="btn-primary" onClick={()=>issue.mutate()}
      disabled={issue.isPending||!Number.isInteger(days)||days<1||days>365||(!current&&(!name.trim()||!projectId))}>{current?"Rotate and invalidate old token":"Create token"}</button>}>
    {secret?<div className="space-y-3">
      <p className="text-sm">Save this token now. It will only be shown once.</p>
      <code className="block break-all rounded-lg border border-border p-3 text-sm">{secret}</code>
      <button className="btn-outline" onClick={async()=>{try{await navigator.clipboard.writeText(secret);toast.success("Copied");}catch{toast.error("Select the token and copy manually.");}}}><Copy size={14}/>Copy token</button>
    </div>:<div className="space-y-4">
      {current?<p className="text-sm">The old token stops working immediately. Project and permissions stay the same.</p>:<>
        <Field label="Name"><input className="input" value={name} maxLength={100} onChange={e=>setName(e.target.value)} placeholder="monitoring"/></Field>
        <Field label="Project"><select className="input" disabled={!!service} value={projectId} onChange={e=>{setProject(e.target.value);setRun(false);}}>
          <option value="">Select project</option>{projects.data?.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}
        </select></Field>
        <Scope run={allowRun} setRun={setRun} allowed={allowed}/>
      </>}
      <Field label="Expires in days"><input className="input" type="number" min={1} max={365} value={days} onChange={e=>setDays(Number(e.target.value))}/></Field>
      {issue.error&&<p role="alert">{issue.error.message}</p>}
    </div>}
  </Modal>;
}
