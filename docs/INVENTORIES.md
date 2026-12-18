# Choosing hosts for an Ansible run

Use **Inventories** to choose the source of the host list. Use **Limit** to
select a subset of those hosts. A run uses one inventory, even when a
template offers several choices.

> **Before launching**, check the inventory name and the text in **Limit**.
> Clearing the last host removes the limit. The playbook can then target
> every host matched by each play's `hosts:` pattern.

## Select one or more hosts

1. Open **New run** and choose the project and Ansible playbook.
2. Select an inventory. If you need to search several inventories first,
   leave **Project default** selected and **Limit** empty.
3. Open **Hosts** next to **Limit**. Search by inventory hostname or alias.
   Search ignores case. Clearing the search keeps your selections.
4. Tick a host. When several inventories are shown, the first tick also
   selects that host's inventory. Add more hosts from the same inventory.
5. Choose **Done**. Check the comma-separated names and choose **Launch**.

**Example.** A maintenance playbook targets the group `web`, which contains
`web01` and `web02`. Select `web01` to run the play on just that host. If you
also select `db01`, the play still only runs on `web01` because `db01` is
outside the play's group. A later play targeting `db` could run on `db01`.

### Search across inventories

Suppose both `staging.yml` and `production.yml` contain a host called `web01`.
With **Project default** selected, look for the inventory heading above the
host. Selecting `web01` under `staging.yml` sets the inventory to staging
and the limit to `web01`. The two inventories are never merged.

- To search across inventories again, clear **Limit**, select **Project
  default** and reopen **Hosts**. Make a new selection before launching.
- If you change the inventory manually, the limit text stays in place.
  Check it even when the new inventory has hosts with the same names.
- In the template editor, choosing a host from a different inventory also
  changes the template's default inventory when you save it.

## Configure a template

In the template editor, choose the default under **Inventories**. Use
**Additional inventories** to specify permitted alternatives. An empty
alternatives list leaves the project's inventories available when the
inventory prompt is enabled. The template default and **Project default**
remain available.

Under **Prompts — ask the operator at launch**, use these settings:

| Operator should choose | Inventories | Limit |
| --- | --- | --- |
| Neither, use saved settings | Off | Off |
| Hosts within the saved inventory | Off | On |
| An inventory with the saved limit | On | Off |
| An inventory and individual hosts | On | On |

For a template that should open with a combined search, choose **Project
default**, leave **Limit** empty, enable both prompts and save. At launch,
the picker only offers eligible alternatives. An inventory's runner tag can
also change where the job runs. See [runner selection](RUNNERS.md#route-a-job).

## Which hosts appear?

| Inventory source | Preview behaviour |
| --- | --- |
| Project default | Reads `inventory.ini` in the project root if present. With inventory selection enabled and no limit, the picker also searches saved static and file inventories. |
| File | Resolves the saved project-relative path, including YAML and INI files in subdirectories. |
| Static | Resolves the inline inventory saved in Ansible UI. |
| Dynamic | Select it explicitly before opening **Hosts**. Previewing it can execute the inventory script. Use trusted sources only. |
| Cloud or URL | Resolves at run time. Enter an Ansible pattern manually. |

The preview uses the current project workspace on the built-in runner.
A different Git revision, changed dynamic data or a different execution
runner can change the host list at launch. Use **Refresh hosts** to repeat
the lookup. It does not update the Git checkout.

### Enter a pattern manually

The text field accepts Ansible limit patterns. These examples use the
[demo inventory](../examples/project/inventory.ini) and assume a play targeting `all`.

| Limit | Matching hosts |
| --- | --- |
| `web01` | `web01` |
| `web01,db01` | `web01` and `db01` |
| `web` | `web01` and `web02` |
| `web:!web02` | `web01` |
| Empty | All hosts matched by the play |

The picker disables its checkboxes when the limit contains a pattern or a
name outside the current list. Clear the text to switch back to checkboxes.

## Ansible Vault and host previews

The runner asks Ansible for host names and group membership without loading
variable plugins. A readable YAML inventory can therefore be previewed even
when separate `group_vars` or `host_vars` files are encrypted with Ansible Vault.

The inventory source itself must be readable. An encrypted inventory file
or a plugin that needs secrets to discover hosts may still require manual
input. **Limit does not supply Vault credentials.** Configure the template's
**Vault credential** or the **Vault credentials** launch prompt as usual.
A successful preview only confirms that the inventory could be listed.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| No **Limit** field at launch | Verify the template uses Ansible and enable the **Limit** prompt. |
| Only one inventory appears | Check the selected inventory, saved limit, **Inventories** prompt and allowed alternatives. |
| Empty list under **Project default** | Check for `inventory.ini` or add the YAML file as a saved file inventory in the project. |
| A search misses a host | Clear the search, check the inventory alias and use **Refresh hosts**. The alias can differ from the value of `ansible_host`. |
| **Could not load hosts** | Check the saved path relative to the project root, the workspace checkout and the built-in runner's health. |
| **Ansible Vault blocked this preview** | Check whether the source itself needs decryption. For separate encrypted variable files, verify the built-in runner has the preview fix. |
| The run reports no matching hosts | Compare the selected inventory, the limit and the play's `hosts:` pattern. Do not remove the limit just to make the run start. |

## Verify an installation

The picker is part of the API image. The Vault preview fix is part of the
runner image. Update both using the same build and the installation's
existing Compose project, environment file, volumes and secrets. Wait for
active runs to finish before replacing containers.

For the local laptop stack, run from the repository root:

```bash
TAG=local-test make build
docker compose --env-file .env.local -p aui-localtest -f deploy/docker-compose.yml up -d --wait --pull never
docker compose --env-file .env.local -p aui-localtest -f deploy/docker-compose.yml ps
```

If you use an additional runner overlay, include it as described in the
[runner guide](RUNNERS.md). Check that PostgreSQL, the API and runner are
healthy. Reload the page once after the update.

To verify the picker without starting a job, open the demo project, choose
its file inventory and select `web01` and `db01`. Confirm that **Limit**
shows `web01,db01`, then cancel. To verify the pattern separately using the
local runner image, run this from the repository root:

```bash
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges \
  -v "$PWD/examples/project:/demo:ro" -w /demo --entrypoint ansible \
  ansible-ui/runner:local-test all -i inventory.ini --list-hosts --limit web01,db01
```

The expected result is two hosts, `web01` and `db01`. This command only lists
the matches. It does not execute a playbook.

For implementation details, see [inventory resolution](ARCHITECTURE.md#inventory-previews)
and the [inventory endpoints](API.md#inventories).

## Inventory history

Open **Projects → Inventories → View hosts** and refresh a saved static,
file or dynamic inventory. The Limit picker also records successful lookups.
Select two versions in **Inventory changes** to inspect aliases and direct
group memberships. A rename appears as a removal and an addition.

Each inventory keeps up to 20 distinct successive versions, with a limit of
10,000 hosts and 1 MiB per snapshot. Variables and credentials are excluded.
Deleting the inventory deletes its history. Empty, incomplete or failed
lookups leave previous versions intact. Check the refresh status before
using a comparison. Implicit defaults and URL or cloud sources have no history.

Launch review uses a separate baseline from the previous reviewed run for
the same project, template, playbook and inventory. Check newly targeted
aliases before accepting. A changed preview requires another review.
Schedules and API calls without review do not receive this interactive check.
Dynamic sources can change between lookup and execution.
