import { MaintenanceCalendar } from "../components/MaintenanceCalendar";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import clsx from "clsx";
import { CalendarClock, Pencil, Plus, Trash2 } from "lucide-react";
import { Page, PageHeader } from "../components/PageHeader";
import { EmptyState, ErrorText, Field, Modal, Segmented, Spinner, Toggle } from "../components/ui";
import { useConfirm } from "../components/feedback";
import { Select } from "../components/Select";
import { api, type Schedule } from "../lib/api";
import { fmtTime, fmtRelative } from "../lib/format";
import { isDemo } from "../lib/demo";
import { usePrefs } from "../lib/prefs";

const presets = [
  { key: "sched.preset5min", cron: "*/5 * * * *" },
  { key: "sched.presetHourly", cron: "0 * * * *" },
  { key: "sched.presetDaily", cron: "0 2 * * *" },
  { key: "sched.presetWeekly", cron: "0 3 * * 1" },
];

export function Schedules() {
  const { t } = usePrefs();
  const schedules = useQuery({
    queryKey: ["schedules"],
    queryFn: () => api.listSchedules(),
    refetchInterval: 15000,
  });
  const [creating, setCreating] = useState(false);

  return (
    <>
      <PageHeader
        title={t("sched.title")}
        subtitle={t("sched.subtitle")}
        actions={
          <button className="btn-primary" onClick={() => setCreating(true)}>
            <Plus size={15} /> {t("sched.new")}
          </button>
        }
      />
      <Page>
        {!isDemo() && <MaintenanceCalendar />}
        {schedules.isLoading ? (
          <div className="flex justify-center py-20 text-ink-faint">
            <Spinner />
          </div>
        ) : schedules.data?.length ? (
          <div className="card divide-y divide-border">
            {schedules.data.map((sc) => (
              <ScheduleRow key={sc.id} schedule={sc} />
            ))}
          </div>
        ) : (
          <EmptyState
            icon={<CalendarClock size={28} />}
            title={t("sched.none")}
            description={t("sched.emptyDesc")}
            action={
              <button className="btn-primary" onClick={() => setCreating(true)}>
                <Plus size={15} /> {t("sched.new")}
              </button>
            }
          />
        )}
      </Page>
      {creating && <ScheduleForm onClose={() => setCreating(false)} />}
    </>
  );
}

function ScheduleRow({ schedule }: { schedule: Schedule }) {
  const { t, lang } = usePrefs();
  const [expanded, setExpanded] = useState(false);
  const [editing, setEditing] = useState(false);
  const confirm = useConfirm();
  const qc = useQueryClient();
  const toggle = useMutation({
    mutationFn: () => api.updateSchedule(schedule.id, { active: !schedule.active }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["schedules"] }),
  });
  const del = useMutation({
    mutationFn: () => api.deleteSchedule(schedule.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["schedules"] }),
  });

  return (
    <div className="flex items-center gap-3 px-4 py-3">
      <CalendarClock size={18} className={schedule.active ? "text-accent" : "text-ink-faint"} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-sm text-ink">{schedule.name || schedule.templateName}</span>
          {schedule.workflowId && (
            <span className="chip text-[10px] uppercase text-accent">{t("nav.workflows")}</span>
          )}
          {schedule.once ? (
            <span className="chip text-info">
              {t("sched.onceTag")} · {fmtTime(schedule.nextRunAt)}
            </span>
          ) : (
            <span className="chip font-mono">
              {schedule.cron} · {schedule.timezone || "Server time"} · {schedule.overlap || "queue"}
            </span>
          )}
        </div>
        <div className="truncate text-xs text-ink-faint">
          {schedule.templateName}
          {schedule.active && schedule.nextRunAt ? (
            <>
              {" "}
              · {t("sched.next")}{" "}
              {schedule.timezone
                ? new Date(schedule.nextRunAt).toLocaleString(undefined, {
                    timeZone: schedule.timezone,
                    timeZoneName: "short",
                  })
                : fmtTime(schedule.nextRunAt)}
            </>
          ) : (
            <>
              {" "}
              ·{" "}
              {schedule.once && schedule.lastRunAt && !schedule.nextRunAt
                ? t("sched.statusDone")
                : t("sched.statusPaused")}
            </>
          )}
          {schedule.lastRunAt ? (
            <>
              {" "}
              · {t("sched.last")} {fmtRelative(schedule.lastRunAt, lang)}
            </>
          ) : null}
        </div>
        {schedule.blockedBy && (
          <p className="text-xs text-warn">
            Last skip {fmtTime(schedule.skippedAt)} · blocked by {schedule.blockedBy}
          </p>
        )}
        {!schedule.once && !isDemo() && (
          <details onToggle={(e) => setExpanded(e.currentTarget.open)} className="mt-1 text-xs text-ink-dim">
            <summary className="cursor-pointer">Next five occurrences</summary>
            {expanded && <SchedulePreview cron={schedule.cron} timezone={schedule.timezone || ""} />}
          </details>
        )}
        {toggle.error && <ErrorText>{toggle.error.message}</ErrorText>}
      </div>
      {editing && <ScheduleForm schedule={schedule} onClose={() => setEditing(false)} />}
      <button
        className="btn-ghost p-1.5"
        title={t("sched.edit")}
        aria-label={t("sched.edit")}
        onClick={() => setEditing(true)}
      >
        <Pencil size={15} />
      </button>
      <button
        disabled={toggle.isPending}
        onClick={() => toggle.mutate()}
        className={clsx("text-xs", schedule.active ? "text-success" : "text-ink-faint")}
        title={schedule.active ? t("sched.pause") : t("sched.resume")}
      >
        {schedule.active ? t("sched.statusActive") : t("sched.statusPaused")}
      </button>
      <button
        className="btn-ghost p-1.5"
        title={t("common.delete")}
        onClick={() => confirm(t("sched.confirmDelete")).then((ok) => ok && del.mutate())}
      >
        <Trash2 size={15} />
      </button>
    </div>
  );
}

function localDate(iso?: string | null) {
  if (!iso) return "";
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 19);
}

function ScheduleForm({ schedule, onClose }: { schedule?: Schedule; onClose: () => void }) {
  const { t } = usePrefs();
  const qc = useQueryClient();
  const templates = useQuery({ queryKey: ["templates"], queryFn: () => api.listTemplates() });
  const workflows = useQuery({ queryKey: ["allWorkflows"], queryFn: api.listAllWorkflows });
  const [target, setTarget] = useState<"template" | "workflow">(schedule?.workflowId ? "workflow" : "template");
  const [templateId, setTemplateId] = useState(schedule?.templateId ?? "");
  const [workflowId, setWorkflowId] = useState(schedule?.workflowId ?? "");
  const [name, setName] = useState(schedule?.name ?? "");
  const [mode, setMode] = useState<"cron" | "once">(schedule?.once ? "once" : "cron");
  const [cron, setCron] = useState(schedule?.cron || "0 2 * * *");
  const [timezone, setTimezone] = useState(
    schedule ? schedule.timezone || "" : Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC",
  );
  const [overlap, setOverlap] = useState(schedule?.overlap || "queue");
  const [runAt, setRunAt] = useState(schedule?.once ? localDate(schedule.nextRunAt) : "");
  const [active, setActive] = useState(schedule?.active ?? true);
  const [error, setError] = useState("");

  const targetIds = target === "workflow" ? { workflowId } : { templateId };
  const targetSet = target === "workflow" ? !!workflowId : !!templateId;
  const create = useMutation({
    mutationFn: () => {
      if (mode === "once" && !runAt) throw new Error(t("sched.pickDate"));
      const time =
        mode === "once"
          ? {
              once: true,
              runAt:
                schedule?.once && localDate(schedule.nextRunAt) === runAt
                  ? schedule.nextRunAt!
                  : new Date(runAt).toISOString(),
            }
          : { once: false, cron };
      const data = { ...targetIds, name, active, timezone: mode === "cron" ? timezone : "", overlap, ...time };
      return schedule ? api.updateSchedule(schedule.id, data) : api.createSchedule(data);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["schedules"] });
      onClose();
    },
    onError: (e) => setError((e as Error).message),
  });

  return (
    <Modal
      open
      onClose={onClose}
      title={t(schedule ? "sched.edit" : "sched.new")}
      subtitle={t("sched.cronHelp")}
      footer={
        <>
          <button className="btn-outline" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button
            className="btn-primary"
            onClick={() => {
              setError("");
              create.mutate();
            }}
            disabled={!targetSet || (mode === "cron" ? !cron : !runAt) || create.isPending}
          >
            {create.isPending ? <Spinner /> : null} {t(schedule ? "common.save" : "common.create")}
          </button>
        </>
      }
    >
      <div className="space-y-4">
        <Segmented
          value={target}
          onChange={(v) => setTarget(v as "template" | "workflow")}
          options={[
            { label: t("sched.targetTemplate"), value: "template" },
            { label: t("sched.targetWorkflow"), value: "workflow" },
          ]}
        />
        {target === "template" ? (
          <Field label={t("sched.template")}>
            <Select
              value={templateId}
              onChange={setTemplateId}
              placeholder={t("sched.selectTemplate")}
              options={(templates.data ?? [])
                .filter((item) => !schedule?.projectId || item.projectId === schedule.projectId)
                .map((tpl) => ({ label: tpl.name, value: tpl.id }))}
            />
          </Field>
        ) : (
          <Field label={t("nav.workflows")}>
            <Select
              value={workflowId}
              onChange={setWorkflowId}
              placeholder={t("sched.selectWorkflow")}
              options={(workflows.data ?? [])
                .filter((item) => !schedule?.projectId || item.projectId === schedule.projectId)
                .map((wf) => ({ label: wf.name, value: wf.id }))}
            />
          </Field>
        )}
        <Field label={t("common.name")} hint={t("common.optional")}>
          <input
            className="input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("sched.namePlaceholder")}
          />
        </Field>
        <Segmented
          value={mode}
          onChange={(m) => setMode(m as "cron" | "once")}
          options={[
            { label: t("sched.recurring"), value: "cron" },
            { label: t("sched.runOnce"), value: "once" },
          ]}
        />
        {mode === "cron" ? (
          <>
            <Field label="Timezone" hint="IANA name. Leave blank for server time.">
              <input
                className="input"
                list="schedule-zones"
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
              />
              <datalist id="schedule-zones">
                {[
                  "UTC",
                  ...((
                    Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] }
                  ).supportedValuesOf?.("timeZone") || ["Europe/Amsterdam"]),
                ].map((z) => (
                  <option key={z} value={z} />
                ))}
              </datalist>
            </Field>
            <Field label={t("sched.cronExpr")}>
              <input
                className="input font-mono"
                value={cron}
                onChange={(e) => setCron(e.target.value)}
                placeholder="0 2 * * *"
              />
            </Field>
            <div className="flex flex-wrap gap-1.5">
              {presets.map((p) => (
                <button
                  key={p.cron}
                  type="button"
                  className="chip hover:border-accent/50 hover:text-ink"
                  onClick={() => setCron(p.cron)}
                >
                  {t(p.key)}
                </button>
              ))}
            </div>
            <SchedulePreview cron={cron} timezone={timezone} />
            <Field
              label="If a previous occurrence is unfinished"
              hint="Latest replaces unstarted queued work only. Approvals and running jobs are preserved."
            >
              <Segmented
                value={overlap}
                onChange={setOverlap}
                options={[
                  { value: "queue", label: "Queue all" },
                  { value: "skip", label: "Skip" },
                  { value: "latest", label: "Keep latest" },
                ]}
              />
            </Field>
          </>
        ) : (
          <Field label={t("sched.runAt")} hint={t("sched.runAtHint")}>
            <input
              className="input"
              type="datetime-local"
              step="1"
              value={runAt}
              onChange={(e) => setRunAt(e.target.value)}
            />
          </Field>
        )}
        <Toggle checked={active} onChange={setActive} label={t("common.active")} />
        {error && <ErrorText>{error}</ErrorText>}
      </div>
    </Modal>
  );
}

function SchedulePreview({ cron, timezone }: { cron: string; timezone: string }) {
  const preview = useQuery({
    enabled: !isDemo(),
    queryKey: ["schedulePreview", cron, timezone],
    queryFn: () => api.schedulePreview(cron, timezone),
    retry: false,
    staleTime: 15000,
    refetchInterval: 60000,
  });
  if (isDemo())
    return <p className="text-xs text-ink-faint">The execution preview requires a connected scheduler.</p>;
  if (preview.isError) return <ErrorText>{preview.error.message}</ErrorText>;
  return (
    <div className="my-2 rounded-lg border border-border bg-bg p-3 text-xs">
      <div className="label">Next five · {timezone || "Server time"}</div>
      {!preview.data && <Spinner />}
      {preview.data?.map((item) => (
        <div key={item.at} className="mt-1 font-mono">
          {item.at.replace("T", " ")} {item.transition && <span className="text-warn">{item.transition}</span>}
        </div>
      ))}
    </div>
  );
}
