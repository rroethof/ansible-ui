import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Shield, Users } from "lucide-react";
import { api, type DirectoryRule, type Project } from "../lib/api";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { useConfirm, useToast } from "../components/feedback";

const defaults = {
  private: "Only assigned users and global administrators",
  internal: "Viewer access for other signed-in users",
  open: "Project administrator access for other signed-in users",
};

export function ProjectAccess({ project: p }: {project: Project}) {
  const { user } = useAuth();
  const admin = user?.role === "admin" && !isDemo();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const toast = useToast();
  const [mode, setMode] = useState(p.visibility ?? "private");
  const [draft,setDraft] = useState<DirectoryRule[]>();
  const dir = useQuery({queryKey:["directory",p.id,user?.id],queryFn:()=>api.directory(p.id),enabled:admin,gcTime:0});
  const rules = draft ?? dir.data?.rules ?? [];
  const refresh = () => {
    for (const key of ["directory","project","projects","security","account"]) qc.invalidateQueries({queryKey:[key]});
  };
  const sync = useMutation({
    mutationFn:(digest:string)=>api.syncDirectory(p.id,rules,digest),
    onSuccess:(_,digest)=>{ if(digest){setDraft(undefined);refresh();toast.success("Directory grants synchronized");} },
    onError:(e:Error)=>toast.error(e.message),
  });
  const visibility = useMutation({
    mutationFn:()=>api.visibility(p.id,mode),
    onSuccess:()=>{refresh();sync.reset();toast.success("Project access saved");},
    onError:(e:Error)=>toast.error(e.message),
  });
  const edit = (next:DirectoryRule[]) => {setDraft(next);sync.reset();};
  const preview = sync.variables === "" ? sync.data : undefined;
  if (!p.visibility) return null;
  return <div className="mb-5 space-y-4">
    <section className="card space-y-3 p-4">
      <h2 className="flex items-center gap-2 font-semibold"><Shield size={16}/>Project access · {p.visibility}</h2>
      <p className="text-sm text-ink-dim">Your permissions · {p.capabilities?.join(", ") || "none"}</p>
      {admin && <>
        {p.reviewAccess && <p className="text-sm text-amber-500">Migrated project. Confirm the current visibility or choose another default.</p>}
        <div className="grid gap-3 md:grid-cols-3">{(Object.keys(defaults) as Array<keyof typeof defaults>).map(v =>
          <button key={v} aria-pressed={mode===v} onClick={()=>setMode(v)} className={"rounded-lg border p-3 text-left "+(mode===v?"border-accent":"border-border")}>
            <span className="text-sm font-semibold capitalize">{v}</span>
            <span className="mt-1 block text-xs text-ink-dim">{defaults[v]}</span>
          </button>)}</div>
        <button className="btn-primary" disabled={visibility.isPending || (mode===p.visibility && !p.reviewAccess)}
          onClick={async()=>{if(await confirm({title:"Confirm "+mode+" visibility",body:defaults[mode]}))visibility.mutate();}}>Save visibility</button>
      </>}
    </section>
    {admin && <section className="card space-y-3 p-4">
      <h2 className="flex items-center gap-2 font-semibold"><Users size={16}/>LDAP project roles</h2>
      {dir.isError && <p role="alert">Could not load directory settings.</p>}
      {dir.data && <>
        <p className="text-xs text-ink-dim">{dir.data.enabled ? "Use the full group value. First match wins. Local assignments take priority. Changes apply on sync and future LDAP sign-ins." : "LDAP is disabled. Remove all rules to clear existing mapped roles."}</p>
        <fieldset disabled={sync.isPending} className="space-y-2">
          {rules.map((rule,i)=><div key={i} className="flex flex-wrap gap-2">
            <input aria-label={"LDAP group "+(i+1)} className="input min-w-48 flex-1" placeholder="CN=Automation,OU=Groups,DC=example,DC=org" value={rule.group}
              onChange={e=>edit(rules.map((v,j)=>i===j?{...v,group:e.target.value}:v))}/>
            <select className="input max-w-36" aria-label="Project role" value={rule.role} onChange={e=>edit(rules.map((v,j)=>i===j?{...v,role:e.target.value}:v))}>
              {["viewer","editor","admin"].map(v=><option key={v}>{v}</option>)}
            </select>
            <button className="btn-outline" onClick={()=>edit(rules.filter((_,j)=>i!==j))}>Remove</button>
          </div>)}
          <div className="flex flex-wrap gap-2">
            <button className="btn-outline" disabled={!dir.data.enabled} onClick={()=>edit([...rules,{group:"",role:"viewer"}])}>Add group</button>
            <button className="btn-outline" disabled={rules.some(v=>!v.group.trim())} onClick={()=>sync.mutate("")}>{sync.isPending?"Checking…":"Preview sync"}</button>
            {draft && <button className="btn-outline" onClick={()=>{setDraft(undefined);sync.reset();}}>Discard</button>}
          </div>
        </fieldset>
        <p className="text-xs text-ink-dim">Accounts appear after LDAP sign-in. Only matching groups are shown.</p>
        <div className="divide-y divide-border">{(preview?.rows ?? dir.data.users ?? []).map(row=>
          <div key={row.id} className="space-y-1 py-2 text-xs">
            <strong>{row.username}</strong> · Local {row.local || "—"} · LDAP {row.mapped || "—"}
            {preview && <>
              <span> → {row.proposed || "none"}</span>
              {row.conflict && <span className="ml-2 text-amber-500">Overlapping assignments</span>}
              <p className="break-all text-ink-dim">{row.matches.join(" · ") || "No match"}</p>
              <p>Effective · {row.effective.source} · {row.effective.role || "no access"} · {row.effective.caps?.join(", ")}</p>
            </>}
          </div>)}</div>
        {preview && <button className="btn-primary" disabled={sync.isPending} onClick={async()=>{
          if(await confirm({title:"Apply LDAP rules and grants?",body:"Replace mapped roles for this project. Users losing a match return to their local role or the project default."}))sync.mutate(preview.digest);
        }}>Save rules and sync ({preview.rows.length})</button>}
      </>}
    </section>}
  </div>;
}
