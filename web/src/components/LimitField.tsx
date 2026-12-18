import { useEffect, useId, useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { Check, ChevronDown, RefreshCw, Search, Server } from "lucide-react";
import { api, type Inventory } from "../lib/api";
import { usePrefs } from "../lib/prefs";
import { Spinner } from "./ui";

type Props = {
  projectId: string;
  inventoryId: string;
  inventories?: Inventory[];
  onInventoryChange?: (id: string) => void;
  value: string;
  onChange: (limit: string) => void;
};

export function LimitField({ projectId, inventoryId, inventories = [], onInventoryChange, value, onChange }: Props) {
  const { t } = usePrefs();
  const id = useId();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  useEffect(() => setSearch(""), [inventoryId]);

  // A run has only one inventory. Browse the alternatives until a host
  // is picked, then bind both the preview and the run to that inventory.
  const browse = !inventoryId && !!onInventoryChange && !value.trim();
  const sources = inventoryId
    ? [{ id: inventoryId, name: inventories.find(i => i.id === inventoryId)?.name }]
    : [
        { id: "", name: t("launch.projectDefault") },
        ...(browse ? inventories.filter(i => i.type === "file" || i.type === "static") : []),
      ];
  const results = useQueries({
    queries: sources.map(source => ({
      queryKey: source.id ? ["inventory-hosts", source.id] : ["project-hosts", projectId],
      queryFn: () => source.id ? api.inventoryHosts(source.id) : api.projectHosts(projectId),
      enabled: open && !!projectId,
      retry: false,
      refetchOnWindowFocus: false,
    })),
  });
  const fetching = results.some(result => result.isFetching);
  const query = search.trim().toLowerCase();
  const selected = new Set(value.split(",").map(s => s.trim()).filter(Boolean));
  const groups = sources.map((source, i) => {
    const result = results[i];
    const hosts = result.isError ? [] : result.data?.hosts ?? [];
    const matches = open ? hosts.filter(h => h.toLowerCase().includes(query)) : [];
    return { ...source, result, hosts, matches };
  });
  const total = groups.reduce((n, group) => n + group.hosts.length, 0);
  // Preserve typed patterns and limits from another inventory unchanged.
  const manual = [...selected].some(part => !groups[0].hosts.includes(part));
  const toggle = (sourceId: string, host: string) => {
    if (sourceId !== inventoryId) onInventoryChange?.(sourceId);
    const next = new Set(selected);
    if (next.has(host)) next.delete(host);
    else next.add(host);
    onChange([...next].join(","));
  };

  return (
    <div className="min-w-0">
      <label className="label" htmlFor={id}>{t("run.limit")}</label>
      <div className="flex items-center gap-1.5">
        <input id={id} className="input min-w-0 flex-1" value={value}
          onChange={e => onChange(e.target.value)} placeholder="all" />
        <button type="button" className="btn-outline shrink-0" disabled={!projectId}
          aria-expanded={open} aria-controls={id + "-hosts"}
          onClick={() => { setOpen(!open); setSearch(""); }}>
          <Server size={14} /> Hosts <ChevronDown size={14} className={open ? "rotate-180" : ""} />
        </button>
      </div>
      {open && (
        <div id={id + "-hosts"} className="mt-1.5 rounded-lg border border-border bg-surface p-2"
          onKeyDown={e => {
            if (e.key === "Escape") {
              e.stopPropagation();
              setOpen(false);
              document.getElementById(id)?.focus();
            }
          }}>
          <div className="flex items-center gap-1">
            <div className="relative min-w-0 flex-1">
              <Search size={14} className="absolute left-2 top-1/2 -translate-y-1/2 text-ink-faint" />
              <input autoFocus aria-label="Search hosts" className="input pl-7 text-xs" placeholder="Search hosts…"
                value={search} onChange={e => setSearch(e.target.value)}
                onKeyDown={e => { if (e.key === "Enter") e.preventDefault(); }} />
            </div>
            <button type="button" className="btn-ghost p-1.5" aria-label="Refresh hosts" title="Refresh hosts"
              disabled={fetching} onClick={() => results.forEach(result => void result.refetch())}>
              <RefreshCw size={14} className={fetching ? "animate-spin" : ""} />
            </button>
          </div>
          <div className="mt-2 text-xs text-ink-dim">
            {browse && sources.length > 1 && (
              <p className="mb-2">Choosing a host also selects its inventory.</p>
            )}
            {manual && !fetching && total > 0 && (
              <p className="mb-2 text-warn">Limit contains a pattern or a name outside this list. Clear the input to select hosts.</p>
            )}
            <div className="max-h-56 overflow-y-auto">
              {groups.map(({ id: sourceId, name, result, hosts, matches }) => {
                if (!sourceId && sources.length > 1 && result.data?.unsupported) return null;
                if (hosts.length && !matches.length && !result.isError) return null;
                return (
                  <div key={sourceId} className="mb-1">
                    {name && (
                      <div className="sticky top-0 flex justify-between gap-2 bg-surface px-1.5 py-1 font-semibold text-ink">
                        <span className="break-all">{name}</span>
                        <span className="font-normal text-ink-faint">{hosts.length}</span>
                      </div>
                    )}
                    {result.data?.state==="incomplete" && <p className="text-warn">Incomplete inventory. Verify the selection.</p>}
                    {result.isLoading ? <Spinner /> : result.isError ? (
                      <span role="alert">
                        {/vault secrets|decrypt/i.test(result.error.message)
                          ? "Ansible Vault blocked this preview. Enter a limit manually."
                          : "Could not load hosts. Check the inventory source or enter a limit manually."}
                      </span>
                    ) : result.data?.unsupported ? result.data.message : !hosts.length ? t("pd.noHosts") : matches.map(host => (
                    <button key={host} type="button" role="checkbox" aria-checked={selected.has(host)}
                      disabled={manual} onClick={() => toggle(sourceId, host)}
                      className="flex w-full items-center gap-2 rounded px-1.5 py-1.5 text-left hover:bg-accent/10 disabled:opacity-50">
                      <span className="grid h-4 w-4 shrink-0 place-items-center rounded border border-border-strong text-accent">
                        {selected.has(host) && <Check size={12} />}
                      </span>
                      <span className="break-all font-mono">{host}</span>
                    </button>
                    ))}
                  </div>
                );
              })}
              {query && !fetching && total > 0 && groups.every(g => !g.matches.length) && <p>No matching hosts</p>}
            </div>
            {browse && inventories.some(i => i.type !== "file" && i.type !== "static") && (
              <p>Select a dynamic inventory explicitly. Cloud and URL inventories require a manual limit.</p>
            )}
            <div className="mt-2 flex items-center justify-between border-t border-border pt-1">
              <span>{manual ? "Manual limit" : selected.size + " selected"} · {total} hosts</span>
              <button type="button" className="btn-ghost px-2 py-1 text-xs" onClick={() => setOpen(false)}>Done</button>
            </div>
          </div>
        </div>
      )}
      <span className="mt-1 block text-xs text-ink-faint">{t("launch.limitHint")}</span>
    </div>
  );
}
