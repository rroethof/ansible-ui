import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { api, type InventoryChange } from "../lib/api";

function Changes({ title, rows }: { title:string; rows:InventoryChange[] }) {
  if (!rows.length) return null;
  const describe = (names:string[] | null) => names === null ? "Absent" : names.join(", ") || "None";
  return <div>
    <h4 className="font-medium">{title} ({rows.length})</h4>
    {rows.map(r=><p key={r.name} className="break-all font-mono text-xs">
      {r.name} · {describe(r.before)} → {describe(r.after)}
    </p>)}
  </div>;
}

const statusText:Record<string,string> = {
  failed:"Refresh failed. Showing saved history only.",
  incomplete:"Incomplete result. The preview may be partial. No snapshot saved.",
  empty:"Empty inventory. No removals recorded.",
  never:"No refresh recorded for this configuration.",
};

export function InventoryChanges({id, dynamic, busy, stamp, refresh}:{
  id:string; dynamic:boolean; busy:boolean; stamp:number; refresh:()=>void;
}) {
  const [base,setBase]=useState("");
  const [target,setTarget]=useState("");
  const history=useQuery({
    queryKey:["inventory-history",id,stamp], queryFn:()=>api.inventoryHistory(id),
    enabled:!busy, retry:false, gcTime:0,
  });
  const h=history.isError ? undefined : history.data;
  const versions=h?.versions ?? [];
  const selected=(id:string,index:number)=>versions.some(v=>v.id===id) ? id : versions[index]?.id || "";
  const from=selected(base,1), to=selected(target,0);
  const comparison=useQuery({
    queryKey:["inventory-diff",id,from,to], queryFn:()=>api.compareInventory(id,from,to),
    enabled:!!from && !!to && from!==to && !busy, retry:false, gcTime:0,
  });
  const d=comparison.isError ? undefined : comparison.data;
  const picker=(label:string,value:string,set:(v:string)=>void)=><label className="min-w-0">
    {label}
    <select className="input w-full" value={value} onChange={e=>set(e.target.value)}>
      {versions.map((v,i)=><option value={v.id} key={v.id}>#{versions.length-i} · {new Date(v.at).toLocaleString()} · {v.total} hosts</option>)}
    </select>
  </label>;
  return <section className="mb-4 space-y-2 border-b border-border pb-3 text-sm">
    <div className="flex items-center justify-between gap-2">
      <h3 className="font-semibold">Inventory changes</h3>
      <button className="btn-outline" disabled={busy} onClick={()=>{setBase("");setTarget("");refresh();}}>
        <RefreshCw size={14}/> Refresh
      </button>
    </div>
    {dynamic && <p className="text-xs text-ink-dim">Dynamic inventory reflects one point in time. Results may change before execution.</p>}
    {history.isError && <p role="alert">Could not load snapshot history.</p>}
    {h && <>
      <p className="text-xs text-ink-dim">{versions.length} of 20 snapshots retained{h.checked && " · Checked "+new Date(h.checked).toLocaleString()}</p>
      {statusText[h.status] && <p role="status" className="text-warn">{statusText[h.status]}</p>}
      {versions.length<2 ? <p className="text-xs">Two distinct non-empty snapshots are needed for comparison.</p> : <>
        <div className="grid gap-2 sm:grid-cols-2">{picker("From",from,setBase)}{picker("To",to,setTarget)}</div>
        {from===to ? <p>Choose two different snapshots.</p> : comparison.isError ? <p role="alert">Comparison unavailable. Refresh the history.</p> : !d ? <p>Comparing…</p> :
          <div className="max-h-52 space-y-2 overflow-auto rounded-md border border-border p-3">
            <p className="text-xs font-medium"><span className="text-success">+{d.added.length} added</span> · <span className="text-danger">−{d.removed.length} removed</span> · {d.changed.length} moved</p>
            {d.added.length>0 && <p className="break-all font-mono text-xs text-success">+ {d.added.join(", ")}</p>}
            {d.removed.length>0 && <p className="break-all font-mono text-xs text-danger">− {d.removed.join(", ")}</p>}
            <Changes title="Direct memberships" rows={d.changed}/>
            <Changes title="Groups and child groups" rows={d.groups}/>
          </div>}
      </>}
    </>}
  </section>;
}
