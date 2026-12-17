import { useState, createContext, useContext, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Wrench } from "lucide-react";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { Modal, Field, ErrorText, Spinner } from "./ui";
import { useToast } from "./feedback";

const Control = createContext<{
  paused?: boolean;
  busy: boolean;
  change: () => void;
} | null>(null);

export function MaintenanceProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const enabled = user?.role === "admin" && !isDemo();
  const qc = useQueryClient();
  const [dialog, setDialog] = useState<"pause" | "resume" | null>(null);
  const [reason, setReason] = useState("");
  const [until, setUntil] = useState("");
  const [selected, setSelected] = useState("");
  const toast = useToast();
  const key = ["maintenance", "dispatch", user?.id];
  const status = useQuery({
    queryKey: key,
    queryFn: api.dispatchStatus,
    enabled: !!user && !isDemo(),
    refetchInterval: 15000,
    retry: false,
  });
  const paused = status.isError ? undefined : status.data?.paused;
  const toggle = useMutation({
    mutationFn: () =>
      api.pauseDispatch(
        dialog === "pause",
        dialog === "pause" ? reason.trim() : "",
        dialog === "pause" && until ? new Date(until).toISOString() : "",
      ),
    onSuccess: async (result) => {
      await qc.cancelQueries({ queryKey: key });
      qc.setQueryData(key, result);
      setDialog(null);
      toast.success(result.paused ? "Maintenance on · Dispatch paused" : "Maintenance off · Dispatch resumed");
    },
    onError: (e) => toast.error((e as Error).message),
    onSettled: () => qc.invalidateQueries({ queryKey: ["maintenance"] }),
  });
  const queue = useQuery({
    queryKey: ["maintenance", "queue", user?.id],
    queryFn: api.resumeQueue,
    enabled: enabled && dialog === "resume",
    refetchInterval: 10000,
    retry: false,
  });
  const cancel = useMutation({
    mutationFn: () => api.cancelWaiting(selected, reason.trim()),
    onSuccess: () => {
      setSelected("");
      setReason("");
      toast.success("Queued run canceled");
    },
    onError: (e) => toast.error(e.message),
    onSettled: () => qc.invalidateQueries({ queryKey: ["maintenance"] }),
  });
  const change = () => {
    if (!enabled || paused === undefined) return;
    setReason("");
    setUntil("");
    setSelected("");
    setDialog(paused ? "resume" : "pause");
  };
  const resuming = dialog === "resume";
  const jobs = queue.data || [];
  const busy = toggle.isPending || cancel.isPending;
  return (
    <Control.Provider value={enabled ? { paused, busy, change } : null}>
      <Notice.Provider value={paused ? status.data : undefined}>{children}</Notice.Provider>
      {enabled && dialog && (
        <Modal
          open
          onClose={() => {
            if (!busy) setDialog(null);
          }}
          title={resuming ? "Resume dispatch" : "Pause dispatch"}
          subtitle={
            resuming
              ? "Queued work can start immediately. Approval requests stay on hold."
              : "Active runs finish. New work waits until an administrator resumes dispatch."
          }
          footer={
            <>
              <button className="btn-outline" disabled={busy} onClick={() => setDialog(null)}>
                Close
              </button>
              <button
                className="btn-primary"
                disabled={
                  busy ||
                  (resuming && (!queue.data || queue.isError || !!selected || !paused)) ||
                  (!resuming && paused !== false)
                }
                onClick={() => toggle.mutate()}
              >
                {resuming ? "Resume dispatch" : "Pause dispatch"}
              </button>
            </>
          }
        >
          {resuming ? (
            <div className="space-y-2 text-sm">
              {queue.isError ? (
                <ErrorText>{queue.error.message}</ErrorText>
              ) : !queue.data ? (
                <Spinner />
              ) : (
                <>
                  <p>
                    {jobs.filter((j) => j.status === "queued").length} queued ·{" "}
                    {jobs.filter((j) => j.status === "awaiting").length} awaiting approval
                  </p>
                  <div className="max-h-72 overflow-y-auto">
                    {jobs.map((j, i) => {
                      const prev = jobs[i - 1];
                      return (
                        <div key={j.id}>
                          {(!prev || j.project !== prev.project || j.scheduleId !== prev.scheduleId) && (
                            <h4 className="mt-3 font-semibold">
                              {j.project} · {j.schedule || "Manual / other"}{" "}
                              {j.scheduleId && <small>{j.scheduleId}</small>}
                            </h4>
                          )}
                          <div className="flex items-center justify-between gap-2 border-b border-border py-2">
                            <div>
                              {j.name} · {j.status}
                              <div className="text-xs text-ink-faint">
                                {j.id} · {new Date(j.created).toLocaleString()}
                              </div>
                            </div>
                            {j.status === "queued" && !j.workflow && !j.protected && (
                              <button
                                className="btn-outline"
                                disabled={busy}
                                onClick={() => {
                                  setSelected(j.id);
                                  setReason("");
                                }}
                              >
                                Cancel run
                              </button>
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                  {selected && (
                    <Field label={"Audit reason for canceling " + selected}>
                      <input
                        className="input"
                        maxLength={500}
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                      />
                      <div className="mt-2 flex gap-2">
                        <button className="btn-outline" disabled={busy} onClick={() => setSelected("")}>
                          Keep run
                        </button>
                        <button
                          className="btn-outline text-danger"
                          disabled={!reason.trim() || busy}
                          onClick={() => cancel.mutate()}
                        >
                          Confirm cancellation
                        </button>
                      </div>
                    </Field>
                  )}
                </>
              )}
            </div>
          ) : (
            <div className="space-y-3">
              <Field label="Reason (visible to all users)">
                <input
                  className="input"
                  maxLength={500}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </Field>
              <Field label="Expected end (local time)" hint="Optional. Dispatch does not resume automatically.">
                <input
                  className="input"
                  type="datetime-local"
                  value={until}
                  onChange={(e) => setUntil(e.target.value)}
                />
              </Field>
            </div>
          )}
        </Modal>
      )}
    </Control.Provider>
  );
}

const Notice = createContext<{ reason?: string; until?: string } | undefined>(undefined);
export function MaintenanceBanner() {
  const notice = useContext(Notice);
  if (!notice) return null;
  return (
    <div role="status" className="break-words border-b border-warn/30 bg-warn/10 px-4 py-2 text-sm text-warn">
      <strong>Maintenance · Dispatch paused</strong>
      {notice.reason && <> · {notice.reason}</>}
      {notice.until && <> · Expected end {new Date(notice.until).toLocaleString()}</>}
    </div>
  );
}

export function MaintenanceSwitch({ compact = false }: { compact?: boolean }) {
  const control = useContext(Control);
  if (!control) return null;
  const { paused, busy, change } = control;
  const label =
    paused === undefined
      ? "Maintenance status unavailable"
      : paused
        ? "Maintenance on · Dispatch paused"
        : "Maintenance off · Dispatch enabled";
  return (
    <button
      type="button"
      role="switch"
      aria-label="Maintenance mode"
      aria-checked={!!paused}
      aria-busy={busy}
      title={label}
      disabled={busy || paused === undefined}
      onClick={change}
      className={
        "btn-outline gap-2 whitespace-nowrap " +
        (compact ? "md:hidden px-2 " : "hidden md:inline-flex ") +
        (paused ? "border-warn/60 bg-warn/10 text-warn" : "text-ink-dim")
      }
    >
      {compact ? <Wrench size={15} /> : <span>Maintenance</span>}
      {paused === undefined ? (
        "?"
      ) : (
        <span aria-hidden className={"relative h-4 w-7 rounded-full " + (paused ? "bg-warn" : "bg-border-strong")}>
          <span
            className={
              "absolute left-0.5 top-0.5 h-3 w-3 rounded-full bg-white transition-transform " +
              (paused ? "translate-x-3" : "")
            }
          />
        </span>
      )}
    </button>
  );
}
