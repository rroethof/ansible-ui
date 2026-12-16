import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery } from "@tanstack/react-query";
import { KeyRound, ShieldCheck, UserRound, FolderOpen } from "lucide-react";
import { api, protection, type Policy } from "../lib/api";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { Field, Spinner } from "../components/ui";
import { useConfirm, useToast } from "../components/feedback";

const cards = [
  ["missing", "Without 2FA", ShieldCheck],
  ["stale", "Inactive for 90 days", UserRound],
  ["open", "Unrestricted projects", FolderOpen],
  ["tokens", "Tokens expiring in 30 days", KeyRound],
] as const;

export function Security() {
  const { user, require2FA } = useAuth();
  const [selected, select] = useState<(typeof cards)[number][0]>("missing");
  const { data, isError } = useQuery({ queryKey: ["security",user?.id], queryFn: api.overview, enabled: !isDemo(), refetchInterval: 60000, gcTime: 0 });
  if (isDemo()) return <p>Security findings are available on self-hosted installations.</p>;
  if (isError) return <p role="alert">Could not load security findings.</p>;
  if (!data) return <Spinner />;
  const f = data.findings;
  return <div className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div><h2 className="font-semibold">Security overview</h2>
        <p className="text-xs text-ink-dim">{f.active} active accounts · {f.unknown} without login history · 2FA {require2FA ? "required" : "optional"}</p></div>
      <Link to="/audit?result=failure" className="btn-outline">Review failed events</Link>
    </div>
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      {cards.map(([key,label,Icon]) => <button key={key} aria-pressed={selected === key} onClick={() => select(key)}
        className={"card p-4 text-left hover:border-accent " + (selected === key ? "ring-1 ring-accent" : "")}>
        <span className="flex items-center gap-2 text-xs text-ink-dim"><Icon size={16}/>{label}</span>
        <span className="mt-2 block text-2xl font-semibold">{f[key]?.length ?? 0}</span>
      </button>)}
    </div>
    <section className="card divide-y divide-border">
      <h3 className="p-4 text-sm font-semibold">{cards.find(([key]) => key === selected)?.[1]}</h3>
      {!f[selected]?.length && <p className="p-4 text-sm text-ink-dim">No matching items.</p>}
      {f[selected]?.map((row,i) => <Link key={i} to={selected === "open" ? "/projects/"+row.id : "/admin?account="+row.id}
        className="flex flex-wrap justify-between gap-2 px-4 py-3 text-sm text-accent hover:underline">
        <span className="break-all">{row.name}</span><span className="text-ink-dim">{row.date ? new Date(row.date).toLocaleString() : "View details"} →</span>
      </Link>)}
    </section>
    <PolicyForm key={JSON.stringify(data.policy)} policy={data.policy} />
  </div>;
}

function PolicyForm({policy}: {policy: Policy}) {
  const [values,set] = useState(policy);
  const toast = useToast();
  const save = useMutation({ mutationFn: api.savePolicy, onSuccess: () => toast.success("Security limits saved") });
  return <form className="card space-y-4 p-4" onSubmit={e => { e.preventDefault(); save.mutate(values); }}>
    <h3 className="font-semibold">Sign-in limits</h3>
    <div className="grid gap-3 md:grid-cols-3">
      {([["sessionHours","Session hours",1,720],["trustDays","Browser trust in days",1,30],["attempts","Attempts per 10 minutes",3,30]] as const).map(([key,title,min,max]) =>
        <Field key={key} label={title} hint={min+"–"+max}>
          <input required className="input" type="number" min={min} max={max} value={values[key] || ""}
            onChange={e => set({...values,[key]: Number(e.target.value)})} />
        </Field>)}
    </div>
    <p className="text-xs text-ink-dim">Duration changes apply to new sessions and newly trusted browsers. Unknown login dates are excluded from inactivity checks.</p>
    {save.error && <p role="alert">{save.error.message}</p>}
    <button className="btn-primary" disabled={save.isPending}>Save limits</button>
  </form>;
}

export function Recovery() {
  const { user } = useAuth();
  const confirm = useConfirm();
  const [codes,set] = useState<string[]>([]);
  const count = useQuery({queryKey:["recovery",user?.id],queryFn:api.codeCount,gcTime:0});
  const change = useMutation({mutationFn: async (generate:boolean) => {
    const result = await api.replaceCodes(generate);
    set(result.codes);
    await count.refetch();
  }});
  async function replace(generate:boolean) {
    const label = generate ? "Generate codes" : "Revoke codes";
    if (await confirm({title:label,body:"All previous codes and pending recovery attempts will stop working.",confirmLabel:label})) change.mutate(generate);
  }
  return <div className="card mb-4 space-y-3 p-4">
    <h2 className="text-sm font-semibold">Recovery codes · {count.data?.remaining ?? "…"} remaining</h2>
    <p className="text-xs text-ink-dim">After signing in, use one code to replace a lost authenticator. Store the codes separately from your password.</p>
    {codes.length > 0 && <div className="space-y-2 rounded border border-border p-3">
      <p className="text-sm">Save these now. You cannot display them again.</p>
      <pre className="select-all whitespace-pre-wrap break-all font-mono text-xs">{codes.join("\n")}</pre>
      <button className="btn-outline" onClick={() => set([])}>I saved the codes</button>
    </div>}
    <div className="flex flex-wrap gap-2">
      <button className="btn-outline" disabled={change.isPending} onClick={() => replace(true)}>Generate codes</button>
      <button className="btn-outline" disabled={change.isPending || !count.data?.remaining} onClick={() => replace(false)}>Revoke codes</button>
    </div>
    {(count.error || change.error) && <p role="alert">{(count.error || change.error)?.message}</p>}
  </div>;
}

export function Verify() {
  const {user} = useAuth();
  const pending = useRef<((ok:boolean)=>void) | null>(null);
  const [open,show] = useState(false);
  const [code,set] = useState("");
  const [note,message] = useState("");
  const [busy,wait] = useState(false);
  const email = !user?.twoFactorEnabled && user?.emailOtpEnabled;
  useEffect(() => {
    protection.verify = done => {
      if (pending.current) return done(false);
      pending.current=done;
      set(""); message(""); show(true);
    };
    return () => { delete protection.verify; pending.current?.(false); pending.current=null; };
  }, []);
  function finish(ok:boolean) {
    pending.current?.(ok); pending.current=null; show(false); set("");
  }
  async function verify(send=false) {
    wait(true);
    try {
      await api.confirmAction(code, send);
      if (send) message("Check your email."); else finish(true);
    } catch (e) {message((e as Error).message);}
    finally {wait(false);}
  }
  if (!open) return null;
  return <div className="fixed inset-0 z-[100] grid place-items-center bg-black/70 p-4">
    <form role="dialog" aria-modal="true" aria-label="Verify identity" className="card w-full max-w-sm space-y-4 p-5"
      onSubmit={e => {e.preventDefault(); void verify();}}>
      <h2 className="font-semibold">Verify your identity</h2>
      <p className="text-sm text-ink-dim">Verification lasts five minutes. If you use single sign-on without 2FA, sign in again.</p>
      {email && <button className="btn-outline" type="button" disabled={busy} onClick={() => verify(true)}>Send email code</button>}
      <Field label={user?.twoFactorEnabled ? "Authenticator code" : email ? "Email code" : "Local password"}>
        <input required autoFocus type="password" className="input" value={code} autoComplete={user?.twoFactorEnabled || email ? "one-time-code" : "current-password"} onChange={e => set(e.target.value)}/>
      </Field>
      {note && <p role="alert" className="text-sm">{note}</p>}
      <div className="flex gap-2"><button className="btn-primary" disabled={busy}>Verify and continue</button>
        <button className="btn-outline" type="button" disabled={busy} onClick={() => finish(false)}>Cancel</button></div>
    </form>
  </div>;
}
