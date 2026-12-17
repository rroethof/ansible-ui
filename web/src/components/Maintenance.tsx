import { createContext, useContext, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Wrench } from "lucide-react";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { isDemo } from "../lib/demo";
import { useConfirm, useToast } from "./feedback";

const Control = createContext<{
  paused?: boolean;
  busy: boolean;
  change: () => void;
} | null>(null);

export function MaintenanceProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const enabled = user?.role === "admin" && !isDemo();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const toast = useToast();
  const key = ["maintenance", "dispatch", user?.id];
  const status = useQuery({
    queryKey: key,
    queryFn: api.dispatchStatus,
    enabled,
    refetchInterval: 15000,
    retry: false,
  });
  const paused = status.isError ? undefined : status.data?.paused;
  const toggle = useMutation({
    mutationFn: api.pauseDispatch,
    onSuccess: async (result) => {
      await qc.cancelQueries({ queryKey: key });
      qc.setQueryData(key, result);
      toast.success(result.paused ? "Maintenance on · Dispatch paused" : "Maintenance off · Dispatch resumed");
    },
    onError: (e) => toast.error((e as Error).message),
    onSettled: () => qc.invalidateQueries({ queryKey: ["maintenance"] }),
  });
  const change = async () => {
    if (!enabled || paused === undefined || toggle.isPending) return;
    const label = paused ? "Resume dispatch" : "Pause dispatch";
    if (await confirm({
      title: label + "?",
      body: paused ? "Queued runs may start immediately." :
        "Active runs finish. New launches and schedules will queue until an administrator resumes dispatch.",
      confirmLabel: label,
    })) toggle.mutate(!paused);
  };
  return <Control.Provider value={enabled ? { paused, busy: toggle.isPending, change } : null}>
    {children}
  </Control.Provider>;
}

export function MaintenanceSwitch({ compact = false }: { compact?: boolean }) {
  const control = useContext(Control);
  if (!control) return null;
  const { paused, busy, change } = control;
  const label = paused === undefined ? "Maintenance status unavailable" :
    paused ? "Maintenance on · Dispatch paused" : "Maintenance off · Dispatch enabled";
  return (
    <button type="button" role="switch" aria-label="Maintenance mode" aria-checked={!!paused}
      aria-busy={busy} title={label} disabled={busy || paused === undefined} onClick={change}
      className={"btn-outline gap-2 whitespace-nowrap " + (compact ? "md:hidden px-2 " : "hidden md:inline-flex ") +
        (paused ? "border-warn/60 bg-warn/10 text-warn" : "text-ink-dim")}>
      {compact ? <Wrench size={15} /> : <span>Maintenance</span>}
      {paused === undefined ? "?" :
        <span aria-hidden className={"relative h-4 w-7 rounded-full " + (paused ? "bg-warn" : "bg-border-strong")}>
          <span className={"absolute left-0.5 top-0.5 h-3 w-3 rounded-full bg-white transition-transform " + (paused ? "translate-x-3" : "")} />
        </span>}
    </button>
  );
}
