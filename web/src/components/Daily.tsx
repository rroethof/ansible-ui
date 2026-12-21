import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router-dom";
import { api, type Observation, type MembershipEvent } from "../lib/api";
import { useProject } from "../lib/project";
import { useAuth } from "../lib/auth";
import { ErrorText, Modal, Spinner } from "./ui";

const stamp = (at: string) => new Date(at).toLocaleString();
const output = (id: string, line: number) => "/runs/" + id + "#line-" + line;

export function HostHistory() {
  const { user } = useAuth();
  const { currentId } = useProject();
  const [params,setParams]=useSearchParams();
  const host=params.get("host")||"";
  const project=params.get("projectId")||currentId;
  const inventory=params.get("inventoryId")||"";
  const [input, setInput] = useState(host);
  const [offset, setOffset] = useState(0);
  const q = useQuery({
    queryKey: ["history", user?.id, currentId,project,inventory, host, offset],
    queryFn: () => api.hostHistory(host,offset,project,inventory),
    retry: false,
    gcTime: 0,
    refetchInterval: 15000,
    refetchOnWindowFocus: true,
  });
  type Event=Observation | (MembershipEvent & {host:string});
  const groups = new Map<string, Event[]>();
  const events:Event[]=[...(q.data?.items??[]),...(q.data?.membership??[]).map(e=>({...e,host}))];
  events.sort((a,b)=>Date.parse(b.at)-Date.parse(a.at));
  for (const o of events) {
    const key = JSON.stringify([o.projectId, o.inventoryId || o.id, o.host]);
    const group = groups.get(key) ?? [];
    group.push(o);
    groups.set(key, group);
  }
  return (
    <div className="space-y-3">
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setOffset(0);
          setParams({tab:"history",host:input.trim()});
        }}
      >
        <input
          aria-label="Inventory hostname"
          className="input max-w-sm"
          placeholder="Exact inventory hostname"
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
        <button className="btn-primary">Find host</button>
        <button
          type="button"
          className="btn-outline"
          onClick={() => {
            setInput("");
            setParams({tab:"history"});
            setOffset(0);
          }}
        >
          Clear
        </button>
      </form>
      <p className="text-xs text-ink-dim">
        Past observations only. No live availability check. Search an exact alias to include inventory changes.
        {host && " Up to 20 retained snapshots per inventory are shown alongside each page of run results."}
        {inventory && <Link className="ml-2 text-accent underline" to={"/runs?"+new URLSearchParams({tab:"history",host})}>All inventories</Link>}
      </p>
      {q.isError ? (
        <ErrorText>{q.error.message}</ErrorText>
      ) : !q.data ? (
        <Spinner />
      ) : (
        <>
          {q.data.retentionDays > 0 && (
            <p className="text-xs text-ink-faint">
              Retention · {q.data.retentionDays} days. Older history may be missing.
            </p>
          )}
          {q.data.truncated && (
            <p className="text-warn text-sm">
              Showing the first 1,500 observations. Search by hostname to narrow the results.
            </p>
          )}
          {q.data.pruned && (
            <p className="text-warn text-sm">
              History gap · Retention removed older runs in this project selection.
            </p>
          )}
          {q.data.gaps > 0 && (
            <p className="text-warn text-sm">
              Missing, oversized or unrecognized logs on this page · {q.data.gaps}
            </p>
          )}
          {!groups.size && <p>No matching observations on this page.</p>}
          {[...groups].map(([key, rows]) => {
            const first = rows[0];
            const lastFailure = rows.find((o):o is Observation => "failure" in o && !!o.failure);
            const membership=rows.filter((o)=>"groups" in o);
            return (
              <details key={key} open={!!host} className="card p-3 text-sm">
                <summary className="cursor-pointer break-words">
                  <strong>{first.host}</strong> · {first.project} · {first.inventory || "Default inventory"}{" "}
                  <span className="text-xs text-ink-faint">
                    {first.inventoryId || "Unverified inventory · single run"}
                  </span>
                  <div className="mt-1 text-xs text-ink-dim">
                    {stamp(first.at)} ·{" "}
                    {"groups" in first ? "Inventory observation" : <><span className={first.failed || first.unreachable ? "text-danger" : "text-ink"}>
                      {first.failed
                        ? "Failed"
                        : first.unreachable
                          ? "Unreachable"
                          : first.changed
                            ? "Changed"
                            : first.ok
                              ? "OK"
                              : "Skipped"}
                    </span>{" "}
                    · {first.changed} changed</>} · {rows.length} observations
                    {lastFailure?.failure && (
                      <>
                        {" "}
                        ·{" "}
                        <Link
                          className="text-accent hover:underline"
                          to={output(lastFailure.id, lastFailure.failure.line)}
                        >
                          Last failure · task #{lastFailure.failure.number}
                        </Link>
                      </>
                    )}
                  </div>
                </summary>
                {first.inventoryId && !inventory && <Link className="text-xs text-accent underline" to={"/runs?"+new URLSearchParams({tab:"history",host:first.host,projectId:first.projectId,inventoryId:first.inventoryId})}>Only this inventory</Link>}
                {host && !membership.length && <p className="text-xs text-ink-dim">No retained membership evidence for this alias.</p>}
                {membership.some(m=>m.gap) && <p className="text-xs text-warn">History gap · Older versions may be missing or the latest refresh was incomplete.</p>}
                {rows.map((o) => "groups" in o ? (
                  <div key={o.id} className="mt-2 border-t border-border pt-2 text-xs break-words">
                    {stamp(o.at)} · <strong>{o.baseline?"First retained membership":!o.groups.length?"Removed from inventory":!o.before?.length?"Added to inventory":"Group change"}</strong>
                    <p>{o.before?.length?o.before.join(", ")+" → ":""}{o.groups.join(", ")||"No membership"}</p>
                  </div>
                ) : (
                  <div key={o.id} className="mt-2 border-t border-border pt-2 text-xs">
                    <Link className="text-accent hover:underline" to={output(o.id, o.line)}>
                      {stamp(o.at)} · {o.id}
                    </Link>{" "}
                    · {o.ok} ok · {o.changed} changed · {o.failed} failed · {o.unreachable} unreachable ·{" "}
                    {o.skipped} skipped
                    {o.incident && <Link className="ml-2 text-danger underline" to={"/?incident="+encodeURIComponent(o.incident)+"#inbox"}>Open incident</Link>}
                    {o.failure && (
                      <>
                        {" "}
                        ·{" "}
                        <Link className="text-accent" to={output(o.id, o.failure.line)}>
                          Task #{o.failure.number}
                        </Link>
                      </>
                    )}
                  </div>
                ))}
              </details>
            );
          })}
          <div className="flex gap-2">
            <button className="btn-outline" disabled={!offset} onClick={() => setOffset(offset - 25)}>
              Newer
            </button>
            <button className="btn-outline" disabled={!q.data.more} onClick={() => setOffset(offset + 25)}>
              Older
            </button>
          </div>
        </>
      )}
    </div>
  );
}

export function CompareRuns({ id, close }: { id: string; close: () => void }) {
  const { user } = useAuth();
  const [other, setOther] = useState("");
  const options = useQuery({
    queryKey: ["compareOptions", user?.id, id],
    queryFn: () => api.comparisonOptions(id),
    retry: false,
    gcTime: 0,
    refetchInterval: 15000,
  });
  const pair = useQuery({
    queryKey: ["compare", user?.id, id, other],
    enabled: !!other && !!options.data?.some((o) => o.id === other),
    queryFn: () => api.compareRuns(id, other),
    retry: false,
    gcTime: 0,
    refetchInterval: 15000,
  });
  return (
    <Modal
      open
      wide
      title="Compare runs"
      subtitle="Choose another completed run of this template. Up to 100 retained runs are listed."
      onClose={close}
    >
      {options.isError ? (
        <ErrorText>{options.error.message}</ErrorText>
      ) : !options.data ? (
        <Spinner />
      ) : !options.data.length ? (
        <p>No other completed runs available.</p>
      ) : (
        <>
          <select
            className="input"
            aria-label="Compare with"
            value={other}
            onChange={(e) => setOther(e.target.value)}
          >
            <option value="">Compare with…</option>
            {options.data.map((o) => (
              <option key={o.id} value={o.id}>
                {stamp(o.at)} · {o.status} · {o.id}
              </option>
            ))}
          </select>
          {other &&
            (!options.data.some((o) => o.id === other) ? (
              <p>Comparison no longer available.</p>
            ) : pair.isError ? (
              <ErrorText>{pair.error.message}</ErrorText>
            ) : !pair.data ? (
              <Spinner />
            ) : (
              <>
                <div className="mt-4 grid gap-3 sm:grid-cols-2">
                  {pair.data.map((run) => (
                    <div key={run.id} className="card min-w-0 space-y-3 break-words p-4 text-sm">
                      <Link to={"/runs/" + run.id} onClick={close} className="text-accent">
                        {run.id}
                      </Link>
                      <p>
                        {stamp(run.at)} · {run.status}
                      </p>
                      <dl className="space-y-3">
                        {Object.entries({
                          Revision: run.revision || "Not recorded",
                          Inventory: (run.inventory || "Default") + " · " + (run.inventoryId || "ID unavailable"),
                          Limit: run.limit || "Unrestricted",
                          Duration: run.duration == null ? "Unavailable" : (run.duration / 1000).toFixed(1) + " s",
                        }).map(([k, v]) => (
                          <div key={k}>
                            <dt className="label">{k}</dt>
                            <dd className="font-mono text-xs">{v}</dd>
                          </div>
                        ))}
                      </dl>
                      <div className="label">Changed tasks</div>
                      <div className="flex flex-wrap gap-2">
                        {!run.changes
                          ? "Recap unavailable"
                          : !run.changes.length
                            ? "No changes reported"
                            : run.changes.map((t) => (
                                <Link
                                  className="chip text-accent"
                                  key={t.line}
                                  to={output(run.id, t.line)}
                                  onClick={close}
                                >
                                  Task #{t.number}
                                </Link>
                              ))}
                      </div>
                    </div>
                  ))}
                </div>
                <div className="mt-3 text-sm text-ink-dim">
                  Differences ·{" "}
                  {(["revision", "inventoryId", "inventory", "limit", "duration"] as const)
                    .filter((k) => pair.data[0][k] !== pair.data[1][k])
                    .map((k) => (k === "inventoryId" ? "inventory ID" : k))
                    .join(", ") || "No recorded metadata differences"}
                </div>
                <p className="mt-3 text-xs text-ink-faint">
                  Task numbers refer to each run’s output order. Open a task to review the log. Names and variables
                  are omitted.
                </p>
              </>
            ))}
        </>
      )}
    </Modal>
  );
}
