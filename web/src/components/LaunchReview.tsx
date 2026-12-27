import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { api, type LaunchRequest, type Run, type TargetPreview } from "../lib/api";
import { Checkbox, ErrorText, Modal, Spinner } from "./ui";

// Keep survey answers out of the query cache and the browser URL.
export function LaunchReview({ body, templateId, previous, close, back }: {
  body: Partial<LaunchRequest>; templateId?: string; previous?: Run;
  close: () => void; back: () => void;
}) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [preview, setPreview] = useState<TargetPreview>();
  const [offlineGalaxy,setOfflineGalaxy]=useState(false);
  const [refreshGalaxy, setRefreshGalaxy] = useState(false);
  const [retry, setRetry] = useState(false);
  const [unreachable, setUnreachable] = useState(false);
  const [reason,setReason]=useState("");
  const [reference,setReference]=useState("");
  const [accepted, setAccepted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const from = previous?.id;
  useEffect(() => {
    let current = true;
    setPreview(undefined);
    setError("");
    setAccepted(false);
    api.previewLaunch({ ...body, review: { from, retry, unreachable } }, templateId)
      .then(p => { if (current) setPreview(p); })
      .catch(e => { if (current) setError(e.message); });
    return () => { current = false; };
  }, [body, templateId, from, retry, unreachable]);

  const unknown = preview?.ansible && preview.hosts === null;
  const legacy = previous && !previous.source && preview?.ansible;
  const unrestricted = preview?.ansible && (!preview.limit.trim() || ["all", "*"].includes(preview.limit.trim()));
  const expanded = !!preview?.added?.length;
  const needsAck = unknown || unrestricted || legacy || expanded;
  const empty = preview?.ansible && preview.hosts?.length === 0;
  const submit = async () => {
    if (!preview || busy || empty || (needsAck && !accepted)) return;
    setBusy(true);
    try {
      const input = { ...body, review: { reason, reference, from, retry, unreachable, offlineGalaxy, refreshGalaxy, confirm: preview.fingerprint, acceptUnknown: accepted } };
      const run = templateId ? await api.runTemplate(templateId, input) : await api.createRun(input as LaunchRequest);
      void qc.invalidateQueries({queryKey:["runs"]});
      close();
      navigate("/runs/" + run.id);
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };
  return <Modal open onClose={busy ? () => {} : close} title={previous ? "Review rerun" : "Review targets"}
    subtitle="Nothing starts until you confirm."
    footer={<>
      <button className="btn-outline" onClick={back} disabled={busy}>Back</button>
      <button className="btn-primary" onClick={submit} disabled={!preview || (preview.independent && (unknown || !reason.trim())) || !!error || empty || busy || (needsAck && !accepted)}>
        {busy && <Spinner />}{preview?.approval ? "Request approval" : "Confirm launch"}
      </button>
    </>}>
    <div className="space-y-4 text-sm">
      {preview?.independent && <div className="space-y-2">
        <p>A different manager must approve within one hour. Do not include secrets.</p>
        <label className="block">Reason for change<input required className="input" maxLength={240} value={reason} onChange={e=>setReason(e.target.value)}/></label>
        <label className="block">Change reference (optional)<input className="input" maxLength={80} value={reference} onChange={e=>setReference(e.target.value)}/></label>
        {unknown && <ErrorText>Resolve the inventory and playbook before requesting approval.</ErrorText>}
      </div>}
      {previous && <div className="rounded-lg border border-border p-3 text-ink-dim">
        <div className="label">Previous run</div>
        <p className="break-all">{previous.playbook} · {previous.inventoryName || "Inventory not recorded"}</p>
        <p>Limit · {previous.limit || "Unrestricted"} · {previous.check ? "Check mode" : "Execute"}</p>
        <p>Tags · {previous.tags || "All"} · Skip · {previous.skipTags || "None"}</p>
      </div>}
      {error && <ErrorText>{error}</ErrorText>}
      {!preview && !error && <div className="flex items-center gap-2"><Spinner /> Resolving targets…</div>}
      {preview && <>
        <div>
          <div className="label">Proposed run</div>
          <p className="break-all">{preview.playbook} {preview.ansible && "· " + preview.inventory}</p>
          {preview.ansible && <>
            <p className="break-all">Limit · {preview.limit || "Unrestricted"} · {body.check ? "Check mode" : "Execute"}</p>
            <p>Tags · {body.tags || "All"} · Skip · {body.skipTags || "None"}</p>
          </>}
          {preview.approval && <p className="text-warn">Project approval is required.</p>}
        </div>
        {preview.ansible && <>
          <Checkbox checked={refreshGalaxy} onChange={v=>{setRefreshGalaxy(v);if(v)setOfflineGalaxy(false)}} label="Refresh Galaxy dependencies for this run" />
          <Checkbox checked={offlineGalaxy} onChange={v=>{setOfflineGalaxy(v);if(v)setRefreshGalaxy(false)}} label="Use only verified local Galaxy dependencies" />
        </>}
        {preview.canRetry && <div className="space-y-2">
          <Checkbox checked={retry} onChange={v => { setPreview(undefined); setRetry(v); setUnreachable(v && !preview.failed); }}
            label={preview.failed ? `Retry failed hosts (${preview.failed} failed, ${preview.unreachable} unreachable)` : `Retry unreachable hosts (${preview.unreachable})`} />
          {retry && preview.unreachable > 0 && preview.failed > 0 &&
            <Checkbox checked={unreachable} onChange={v => {setPreview(undefined); setUnreachable(v);}} label="Include unreachable hosts" />}
          {retry && !preview.failed && <p>Only unreachable hosts are selected.</p>}
        </div>}
        {preview.ansible && preview.hosts && <div>
          <div className="label">{preview.hosts.length} matching hosts</div>
          <div className="max-h-40 overflow-auto break-all font-mono text-xs">{preview.hosts.join(", ")}</div>
        </div>}
        {preview.dynamic && <p className="text-sm text-ink-dim">Dynamic sources can change between checks. Verified targets are checked again on the runner.</p>}
        {preview.baseline && preview.hosts && <div className="rounded-md border border-border p-3 text-sm">
          <p>Previous reviewed selection · {preview.previousCount} hosts → {preview.hosts.length} now</p>
          {expanded && <div role="alert" className="mt-1 text-warn">
            <strong>{preview.added!.length} newly targeted {preview.added!.length === 1 ? "host" : "hosts"}</strong>
            <p className="max-h-24 overflow-auto break-all font-mono text-xs">{preview.added!.join(", ")}</p>
          </div>}
        </div>}
        {empty && <ErrorText>No hosts match. Go back and review the selection.</ErrorText>}
        {unknown && <p className="text-warn">Target preview unavailable. Verify the inventory and play before continuing.</p>}
        {legacy && <p className="text-warn">Historical run without an inventory ID. Verify your selection manually.</p>}
        {unrestricted && <p className="text-warn">No host restriction. All hosts matched by the play may run.</p>}
        {!empty && needsAck && <Checkbox checked={accepted} onChange={setAccepted} label={expanded ? "I reviewed the newly targeted hosts and accept this scope" : "I reviewed the inventory and target scope"} />}
      </>}
    </div>
  </Modal>;
}
