import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type Run, type LaunchRequest } from "../lib/api";
import { LaunchReview } from "../components/LaunchReview";
import { ErrorText, Field, Modal, Spinner } from "../components/ui";
import { RunTemplateDialog } from "./Templates";
import { parseExtraVars } from "../lib/extravars";

export function Rerun({ run, close }: { run: Run; close: () => void }) {
  const [body, setBody] = useState<Partial<LaunchRequest>>();
  const [inventory, setInventory] = useState(run.source?.inventoryId ?? "__choose__");
  const [vars, setVars] = useState("");
  const ansible = !run.app || run.app === "ansible";
  const templateId = run.source?.templateId || run.templateId || undefined;
  const template = useQuery({queryKey:["rerun-template", templateId], queryFn: () => api.getTemplate(templateId!), enabled: !!templateId, retry:false});
  const options = useQuery({queryKey:["inventories",run.projectId],queryFn:()=>api.listInventories(run.projectId),
    enabled:ansible && !templateId && !run.source});
  if (body) return <LaunchReview previous={run} body={body} templateId={templateId}
    close={close} back={() => setBody(undefined)} />;
  if (templateId) {
    if (template.isError || !template.data || template.isFetching)
      return <Modal open onClose={close} title="Review rerun">
        {template.isError ? <ErrorText>Template no longer available. Review project access or start a new run.</ErrorText> : <Spinner />}
      </Modal>;
    return <RunTemplateDialog template={template.data} previous={run} busy={false} onClose={close} onSubmit={setBody} />;
  }
  const parsed = parseExtraVars(vars);
  return <Modal open onClose={close} title="Review run inputs" subtitle={run.playbook}
    footer={<>
      <button className="btn-outline" onClick={close}>Cancel</button>
      <button className="btn-primary" disabled={!!parsed.error || (ansible && inventory === "__choose__")}
        onClick={() => setBody({
          projectId: run.projectId, app: run.app, action: run.action, name: run.name, playbook: run.playbook,
          inventoryId: ansible ? inventory : undefined, environmentId: run.environmentId ?? undefined,
          runnerTag: run.source?.runnerTag, limit: run.limit, tags: run.tags, skipTags: run.skipTags,
          check: run.check, diff: run.diff, verbosity: run.verbosity, workspace: run.workspace, extraVars: parsed.vars,
        })}>Review targets</button>
    </>}>
    <div className="space-y-3">
      {ansible && !run.source && <Field label="Inventory" hint="Historical run. Select the intended inventory explicitly.">
        <select className="input" value={inventory} onChange={e => setInventory(e.target.value)}>
          <option value="__choose__" disabled>Choose an inventory</option>
          <option value="">Project default (inventory.ini)</option>
          {options.data?.map(i => <option key={i.id} value={i.id}>{i.name}</option>)}
        </select>
      </Field>}
      <Field label="Extra variables" hint="Previous values, raw arguments and secrets are not copied. Re-enter required inputs or use New run.">
        <textarea className="input font-mono" value={vars} onChange={e => setVars(e.target.value)} />
      </Field>
      {parsed.error && <ErrorText>{parsed.error}</ErrorText>}
    </div>
  </Modal>;
}
