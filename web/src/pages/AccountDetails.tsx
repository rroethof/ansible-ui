import { useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Field, Modal, Spinner } from "../components/ui";
import { useConfirm, useToast } from "../components/feedback";
import { api, type User } from "../lib/api";
import { useAuth } from "../lib/auth";

const date = (value?: string | null) => value ? new Date(value).toLocaleString() : "Unknown";

export function accountSource(u: User) {
  if (u.external === undefined) return "Unknown";
  return u.external ? (u.lastProvider?.toUpperCase() || "External") : "Local";
}

export function AccountDetails({ account, onClose }: { account: User; onClose: () => void }) {
  const { user } = useAuth();
  const confirm = useConfirm();
  const toast = useToast();
  const cache = useQueryClient();
  const [initial] = useState(account);
  const [email, setEmail] = useState(initial.email);
  const [role, setRole] = useState(initial.role);
  const self = user?.id === account.id;
  const local = !self && !account.external;
  const details = useQuery({ queryKey: ["account", account.id], queryFn: () => api.account(account.id), gcTime: 0 });
  const update = useMutation({
    mutationFn: (changes: Parameters<typeof api.editAccount>[1]) =>
      api.editAccount(account.id, { ...changes, revision: initial.revision }),
    onSuccess: () => { toast.success("Account updated"); onClose(); },
    onError: (e: Error) => toast.error(e.message),
    onSettled: () => cache.invalidateQueries({ queryKey: ["users"] }),
  });
  const change = async (action: string, values: Parameters<typeof api.editAccount>[1]) => {
    const revoke = values.suspended || values.reset;
    if (await confirm({ title: action + " · " + account.username, confirmLabel: action,
      body: revoke ? "End sessions, forget browsers and permanently revoke all API tokens?" :
        values.suspended === false ? "Access will resume. Revoked tokens stay invalid." : "This ends existing sessions and clears browser trust." })) {
      update.mutate(values);
    }
  };
  const changed = email.trim() !== initial.email || role !== initial.role;
  const data = details.data;
  return <Modal open onClose={onClose} title={account.username}
    subtitle={[accountSource(account), account.suspended ? "Suspended" : "Active", account.twoFactorEnabled ? "TOTP" : account.emailOtpEnabled ? "Email OTP" : "No second factor"].join(" · ")}>
    <div className="space-y-4 text-sm">
      <div className="text-xs text-ink-dim">Created {date(account.createdAt)}<br />
        Last login {date(account.lastLogin)} {account.lastProvider && " · " + account.lastProvider}</div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Email">
          <input type="email" className="input" disabled={!local || account.emailOtpEnabled} value={email} onChange={e => setEmail(e.target.value)} />
        </Field>
        <Field label="Global role">
          <select className="input" disabled={!local} value={role} onChange={e => setRole(e.target.value)}>
            <option value="user">User</option><option value="admin">Admin</option>
          </select>
        </Field>
      </div>
      {account.external && <p className="text-xs text-ink-dim">Profile and role are managed externally. Local suspension overrides sign-in.</p>}
      {account.emailOtpEnabled && <p className="text-xs text-ink-dim">Email is locked while used for verification.</p>}
      {!self && <div className="flex flex-wrap gap-2">
        {local && <button className="btn-primary" disabled={!changed || update.isPending}
          onClick={() => change("Save changes", { email: email.trim() !== initial.email ? email.trim() : undefined, role: role !== initial.role ? role : undefined })}>Save changes</button>}
        {local && <button className="btn-outline" disabled={update.isPending || account.mustChange}
          onClick={() => change("Require password change", { reset: true })}>Require password change</button>}
        <button className="btn-outline" disabled={update.isPending}
          onClick={() => change(account.suspended ? "Reactivate" : "Suspend", { suspended: !account.suspended })}>
          {account.suspended ? "Reactivate" : "Suspend"}</button>
      </div>}
      {details.isLoading && <Spinner />}
      {details.isError && <p role="alert">Could not load access and activity.</p>}
      {data && <>
        <details open><summary className="cursor-pointer font-semibold">Project roles ({data.projects.length})</summary>
          {data.projects.map(p => <div key={p.id} className="flex justify-between gap-2 py-1">
            <Link to={"/projects/" + p.id} className="truncate text-accent">{p.name}</Link>{p.role}
          </div>)}
        </details>
        <details><summary className="cursor-pointer font-semibold">API tokens ({data.tokens?.length ?? 0})</summary>
          {data.tokens?.map(t => <div key={t.id} className="py-1">{t.name} · {t.prefix}…
            <p className="text-xs text-ink-dim">Last use {date(t.lastUsedAt)} · Expires {t.expiresAt ? date(t.expiresAt) : "Never"}</p></div>)}
        </details>
        <details><summary className="cursor-pointer font-semibold">Recent activity ({data.events.length})</summary>
          {data.events.map((e, i) => <p className="py-1 text-xs" key={i}>{date(e.at)} · {e.action}</p>)}
        </details>
      </>}
    </div>
  </Modal>;
}

export function PasswordChange() {
  const { refresh } = useAuth();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const change = useMutation({ mutationFn: () => api.changePassword(current, next), onSuccess: refresh });
  return <main className="mx-auto max-w-md p-6">
    <form className="card space-y-4 p-5" onSubmit={e => { e.preventDefault(); if (next === repeat) change.mutate(); }}>
      <h1 className="font-semibold">Change your password</h1>
      <p className="text-sm text-ink-dim">Your administrator requires a new password. Use 12 to 72 bytes. Sign in again after saving.</p>
      <Field label="Current password"><input className="input" required type="password" autoComplete="current-password" onChange={e => setCurrent(e.target.value)} /></Field>
      <Field label="New password"><input className="input" required type="password" autoComplete="new-password" onChange={e => setNext(e.target.value)} /></Field>
      <Field label="Repeat new password"><input className="input" required type="password" autoComplete="new-password" onChange={e => setRepeat(e.target.value)} /></Field>
      {repeat && next !== repeat && <p role="alert">Passwords do not match.</p>}
      {change.error && <p role="alert">{change.error.message}</p>}
      <button className="btn-primary" disabled={change.isPending || next !== repeat}>Save password</button>
      <button type="button" className="btn-ghost" onClick={async () => { await api.logout(); await refresh(); }}>Sign out</button>
    </form>
  </main>;
}
