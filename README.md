# Ansible UI

`Build it. Secure it. Automate it. Own it.`

[**Try the live demo**](https://rroethof.github.io/ansible-ui/) · [Releases](https://github.com/rroethof/ansible-ui/releases)

Ansible UI is a self-hosted web application for running Ansible playbooks.
You can choose an inventory, set variables and follow each task in a live
terminal. When a run finishes, you can reopen its output and check which
hosts changed or failed.

Maintained by [Ronny Roethof](https://github.com/rroethof).

### Account and administration

The [v0.5.0 milestone](https://github.com/rroethof/ansible-ui/milestone/1)
covers account management and browser trust.
**My account** keeps the existing `/settings` URL. Administrators
can open **Administration → Users** at `/admin` to search by username or
email, filter by role, status and second factor, and sort by name or creation date.

Select a username to review project roles, token metadata, recent activity and
the most recent sign-in recorded since upgrading. Local accounts support email
and role edits. Email used for verification is locked. Directory profiles and
roles remain externally managed. Administrators cannot modify their own access.

Choose **Suspend** in the account details and confirm with **Suspend** to preserve their history and deny new sign-ins across providers.
Suspension and forced password changes invalidate sessions, browser trust and
API tokens. Reactivation does not restore tokens. Other profile edits end sessions
and browser trust. Existing connections are checked on their next authenticated
request. Removing a directory account does not prevent automatic provisioning.

A required password change applies to local users who know their current password.
After sign-in and any second factor, only password change and logout are available.
Choose a different password (12–72 bytes) and sign in again. Account details and
changes require a browser session. The static demo does not perform these actions.

Choose **Roethof** (default) or **Classic** under **My account → Preferences → Theme**.
Appearance follows your system unless you choose Light or Dark. The sidebar
toggle saves a manual override. Select System to follow your device again.
Preferences stay in this browser, including an existing light or dark choice.

Open **Administration → System** to check the release version. The
**Ronny's Ansible UI** link under **Feature flags** opens the GitHub repository.

Version **1.16.4** fixes installation of Galaxy collections without a version constraint.
Managed requirements without a version use the resolver default. Explicit pins and ranges are preserved.
The optional [Pulp fallback](docs/GALAXY.md#seed-an-empty-pulp-mirror-during-a-galaxy-outage) builds pinned GitHub sources for an empty mirror and reports stale upstream syncs.
See the [release notes](CHANGELOG.md#1162---2026-12-27) and
[image rebuild instructions](#build-container-images).

### Operations

The landing page shows your pinned and recent tasks, failed runs, upcoming schedules in browser time, runner health and waiting jobs. Open a task to review the matching templates and choose targets before launch. Open a queued run for its age and dispatch reason. The previous dashboard remains under **Overview**, with **Activity** and **History** alongside it.

Administrators can [drain a runner](docs/RUNNERS.md#rolling-maintenance) without interrupting assigned work. Use [Monitoring](docs/MONITORING.md#runner-telemetry) to track queue age, preparation time and Galaxy cache outcomes.

### Incident inbox

On **Operations**, expand an active incident to inspect the first and latest failure times, retained run links and the last comparable success. **Acknowledge** records ownership and a short note. Enter the exact username of an active project operator or leave it empty. Use **Edit assignment** to hand over. Acknowledgment does not suppress notifications, change run results or pause a schedule. Notes are visible to project viewers. Keep secrets out of them.

A later successful Ansible play can mark the incident **recovered** when it starts after the latest failure and matches the execution context and observed hosts. The inbox separates projects, playbooks, templates, inventories, limits, tags, environments, check mode, schedules, workflow steps and manual or webhook launches. It uses a digest of sorted host aliases from a single standard recap. Different or missing coverage across failures requires manual review. A partial retry, skipped-only host or ambiguous recap cannot confirm recovery. Choose **Resolve** with a reason after verifying the outcome. **Closed** distinguishes manual resolution from automatic recovery.

The inbox tracks runs finishing from v1.6.0 onwards. Removing the latest failed run, including through retention, removes the associated incident. Previous run links only cover retained history. View access controls reads, and operators need both view and run permissions to make changes. Audit records the actor, incident ID and action without copying notes.

See the [roadmap after v1.15.0](docs/ROADMAP.md) for milestones and acceptance tests.

### Sessions and trusted browsers

In **My account**, review active sessions and trusted browsers. **End session**
signs out one session and leaves browser trust intact. **Forget** removes trust
and ends all sessions linked to that browser. **Forget all trusted browsers**
does this for the entire account. Administrators can use the monitor icon in
**Administration → Users** to forget another user's browsers without resetting
their authenticator.

Browser and OS labels are estimates. The connection IP is the direct peer and
may identify a reverse proxy. Last login records use of browser trust, not
background requests. Older records may lack metadata. End sessions created
before tracking separately. Revocation applies on the next authenticated request.

### Change authenticator apps

In **My account → Change authenticator**, enter a fresh code from your current app.
Scan the QR code in the new app and confirm with its code within ten minutes.
Cancel or let the request expire to keep the current app. Confirmation signs you
out on every device and clears browser trust. Sign in using the next code from
the new app. If you lost access, ask another administrator to reset your factor.

### Upgrading to 0.4.0

Back up PostgreSQL and the application secret first. Existing browser sessions expire.
Local, LDAP and single sign-on users without a second factor scan a QR code with an
authenticator at their next login. Existing authenticator and email codes still work.
Complete verification within ten minutes (five attempts per challenge). Keep a second
administrator available to reset a lost factor. Only administrators can switch off the
requirement under **Administration → Authentication & roles**. Enrolled users still need their second factor afterwards.

After a valid code, you can trust a private browser for 30 days. Signing out keeps
that choice. Use **My account** to forget all trusted browsers. Set `COOKIE_SECURE=true`
behind HTTPS. Automation can continue to use API tokens. Factor management requires
a browser session.

Use the pencil on **Schedules** to change the name, template or workflow within
the same project, timing and active state. One-time dates use your local time.
The standalone Hosts page was removed. Inventory selection and run limits remain.

## Service accounts and API tokens

Use **Administration → Service accounts** to create a non-interactive identity.
Choose a name, purpose, active owner, project and permission level. Administrators
issue and manage its tokens there. Service accounts have no password, browser
session, LDAP login or MFA enrollment. For personal access use **Settings → Personal API tokens**.

- **Read only** allows GET requests for projects, templates and runs (lists and
  individual records), stats and insights. It also permits the corresponding MCP
  read tools. Treat run metadata and template variables as confidential.
- **Read + launch templates** additionally permits an empty POST to
  `/api/templates/{id}/run` and the MCP `run_template` tool. Stored settings
  and approval requirements apply. Overrides, ad hoc runs, log streams, secrets,
  edits and administration are outside both scopes.
- Each token covers one project. The server checks its owner's current permissions
  on every request. Losing run access leaves only reads if view is still granted.
  Losing view blocks the token. Restoring those permissions can restore access.
  Suspending an owner revokes their tokens. Deleting a service, owner or project
  deletes its associated tokens.
- Choose an expiry of 1–365 days. Save the secret when it appears. Only a hash
  and display prefix are stored. Rotation immediately invalidates the old secret
  and keeps the scope. For an overlap, issue another token, switch clients and
  revoke the old one. Expired tokens must be replaced. Check last use in the
  token list and search Audit by token ID or the displayed service actor.
- Existing personal tokens are marked **Legacy** and keep their original expiry
  and account-wide permissions. Replace them explicitly when ready. They cannot
  be rotated into another unrestricted token.

### Read-only monitoring example

Issue a read-only service token. Supply it to the monitoring process as
`AUI_TOKEN` through a secret manager. Set `AUI_URL` to the HTTPS base URL.
The following example reports project statistics and failed runs without a browser session.

```bash
export AUI_URL=https://ansible.example.org
printf 'Authorization: Bearer %s\n' "$AUI_TOKEN" | curl -fsS -H @- "$AUI_URL/api/stats"
printf 'Authorization: Bearer %s\n' "$AUI_TOKEN" | curl -fsS -H @- "$AUI_URL/api/runs?status=failed&limit=10"
```

Prometheus and Zabbix continue to use their separate `METRICS_TOKEN`.
Do not put secrets in query strings or commit them to Git.

## Project access and LDAP

Open **Projects → Members** to see your effective permissions. New projects
start Private and the creator gets a local administrator role. Global administrators
can change visibility and configure LDAP project roles. Project managers can
assign built-in or custom roles to individual users.

| Visibility | Default for other signed-in users |
| --- | --- |
| Private | No project access |
| Internal | Viewer |
| Open | Project administrator, including managing members |

On upgrade, projects with local members become Internal. Those without members
become Open. **Review access** marks migrated projects until a global administrator
saves the visibility. Removing the last local assignment never changes this setting.
Review the default before removing a role. In an Open project removing a viewer
assignment can give that user project administrator rights.

Global administrators always have full access. Next come local project roles,
the first matching LDAP rule and finally the visibility default. Roles do not
stack. Viewer grants read access. Editor adds run and edit. Project administrator
adds management. Custom roles use only their configured capabilities. Include
`view` for users who need to browse the project.

### Configure directory grants

1. Configure the LDAP service account and search filter. Use LDAPS or StartTLS.
   Verify the group attribute in **Administration → Authentication & roles**.
   The default is `memberOf`. Existing global login rules are separate.
2. In the project's Members tab, add an exact group value such as
   `CN=Operations,OU=Groups,DC=example,DC=org`. Matching ignores case.
   Order matters. Only groups returned by the directory are considered.
3. Choose **Preview sync**. Check matched groups, local overrides, current
   and proposed grants, conflicts and the effective capabilities. Historical
   external accounts without a recorded LDAP login must sign in through LDAP
   before appearing. The preview does not provision new directory users.
4. Choose **Save rules and sync**. The server repeats the lookup and rejects
   changed previews. A failed or ambiguous lookup cancels the entire operation.
   An absent entry or no matching group removes the mapped grant. Removing all
   rules and syncing clears mapped access without a directory lookup.
5. Subsequent LDAP authentication refreshes that user's project grants.
   For an immediate group change, preview and sync again. There is no background
   polling. Role changes apply to new requests. Already running jobs and existing
   streams are not terminated. Shared resources and global administrators remain
   shared across projects. Use separate infrastructure for untrusted tenants.

## Monitoring and logging

Open **Administration → Monitoring & Logging** to check runner availability,
queue age and recent delivery errors. Download the [Zabbix 7.0 template](web/public/monitoring/zabbix.yaml),
[Wazuh rules](web/public/monitoring/wazuh.xml) and Prometheus examples there.
Zabbix and Wazuh are opt-in. Both metrics endpoints now require `METRICS_TOKEN`.
Download the [runs](web/public/monitoring/grafana-runs.json) and
[runners](web/public/monitoring/grafana-runners.json) dashboards for Grafana.
The Diagnostics panel highlights rejected requests, missing scrapes and offline runners.
Before upgrading existing log exporters, configure `SYSLOG_DESTINATIONS`
and `LOG_HTTP_DESTINATIONS` on the API. See the [setup guide](docs/MONITORING.md).

## Schedules

### Maintenance calendar

Select one project and open **Schedules**. The calendar shows the next start
of each active schedule, planned windows and the next paused batch until its
deadline. Times include the project zone and UTC offset. A paused batch
still needs manual continuation.

Project managers can choose **Manage windows**. Enter start and end in UTC,
choose an IANA display zone such as `Europe/Amsterdam` and enter excluded
dates in that zone. For example, on 25 October 2026 both 00:30 UTC and
01:30 UTC display as 02:30 in Amsterdam, with different offsets.

Add comma-separated host aliases for conflict checks. Overlapping windows
and paused batches sharing an exact alias are flagged. The host list is
advisory and does not change Ansible targets. Schedules show a start instant
without a resolved host list or duration. Unknown targets cannot rule out a
conflict. Different aliases for the same machine are not matched.

**Restrict all project run starts** is off by default. When enabled it applies
to every project run, including manual launches, scheduled jobs and workflow
steps. Starts are allowed from the start time up to, but excluding, the end.
An excluded date overrides every window. No windows means no starts.
An open window never launches work. A missed schedule is skipped and logged.
Queued work that outlives its original window fails with a reason in the run
log. Submit a new request to try again. Running playbooks can finish.

### Schedule timing

Open **Schedules** and expand **Next five occurrences** to see a recurring schedule in its configured timezone, including UTC offsets. New schedules start with your browser timezone. Existing schedules keep server time unless you select an IANA zone such as `Europe/Amsterdam`. During the spring clock change, nonexistent local times are skipped. During the autumn change, a repeated local time can run twice. A one-time job uses a single instant selected in browser local time.

| Overlap policy | When another occurrence is unfinished |
| --- | --- |
| Queue all (default) | Keep each occurrence. Runner capacity determines concurrency. |
| Skip | Skip this occurrence. The schedule shows the last skip and the blocking run ID. |
| Keep latest | Replace unstarted queued occurrences of this schedule after a successful submission. Leave running work, partially started workflows and approval requests intact. |

Policies use the schedule ID. Two schedules targeting the same template are independent. Work queued before the upgrade has no schedule ID and is preserved. Maintenance keeps the scheduler running. During API downtime, an overdue recurring schedule fires once on restart.

## Maintenance and failed runs

Administrators can switch **Maintenance** on or off in the page header beside
**New run**. On phones, use the wrench switch. Confirm the change to pause or
resume dispatch across runners. Open **Administration → Maintenance** to check
the queue, [host storage and image retention](docs/STORAGE.md) and the record retention preview. Exports remain under **Monitoring & Logging**. New jobs can still queue. Follow the
[backup and recovery guide](docs/RECOVERY.md) for a consistent snapshot and rollback.

Run logs refresh during quiet tasks even when the viewer connected before dispatch. Canceling a live run from the viewer requires project run access.

When pausing, enter an optional public reason and expected end. All signed-in users see the banner. The end time is informational. An administrator must resume dispatch. Review queued work by project and schedule before resuming. To cancel a stale standalone job, choose **Cancel run**, provide an audit reason and confirm. Workflow steps and approval-protected jobs are excluded from this cancellation control. Check for new arrivals before resuming.

On a completed run, open **Host recap** to jump to the most severe recorded
task event per host. A rescued or ignored failure can appear even on a successful
run. The links use standard Ansible text output. Custom callbacks may omit them.
The runner logs the Git revision checked out for execution. New runs retain the selected
inventory name. Historical runs fall back to recorded inventory arguments.

## Security and audit

The API serves [security.txt](internal/webui/security.txt) at
`/.well-known/security.txt` for [private product reports](SECURITY.md).
If you host Ansible UI, publish your own contact and disclosure policy at that
path on your HTTPS origin through your reverse proxy. Renew the file before
its Expires date.

Open **Administration → Security** at `/admin/security` to review active accounts
without MFA, known logins older than 90 days, Open projects and
tokens expiring within 30 days. An unknown login date does not prove inactivity.

Administrators can adjust session duration (1–720 hours), browser trust
(1–30 days) and the failed attempt limit (3–30 per ten minutes). Duration
changes apply to new sessions and trust grants. Sensitive changes to users,
roles, memberships, tokens, settings and recovery codes require a browser
session verified within five minutes. A trusted browser alone does not count.

With an authenticator enabled, open **Settings** to generate eight single-use
recovery codes. Save them offline when displayed. Generating a new set revokes
the old one. After the first login step, use a code to start authenticator
replacement. Cancelling consumes that code but keeps the existing authenticator.
Confirm the new authenticator to finish, then generate fresh recovery codes.

In **Audit**, filter by actor, project, time, event and result. Administrators
can download the full filtered CSV beyond the 500-row display limit.
Other users see only their own activity. Correlate requests using
`X-Request-ID` and run events using the run ID. Older records fall back to
their event ID and may lack project information.

## Working with playbooks

The repository picker uses a generic Git fork icon for repositories from
any provider. Check the empty repository view when updating Lucide icons.

- Connect a Git repository or work with files in a project.
- Save the playbook, inventory, credentials and run options as a template.
- Start a run manually, schedule it or combine templates in a workflow.
- Review previous runs and use the task output to investigate failures.

The runner also supports scripts and infrastructure tools such as Terraform
and OpenTofu. See the [architecture](docs/ARCHITECTURE.md) for how the API,
runner and PostgreSQL work together.

### Galaxy dependency cache

Use [private Galaxy profiles](docs/GALAXY.md#private-galaxy-and-pulp) to select a Pulp repository per project. Test the HTTPS connection and inspect collection versions in **Settings → System → Galaxy**. Server credentials stay in an API-only file.

See [Galaxy resilience and private Galaxy NG](docs/GALAXY.md) for managed online, prefer-cache and offline operation. Use **Settings → System → Galaxy → Dependency management** to warm and validate each runner without launching a playbook. Use `@warm` for one-time recovery after an outage. Managed bundles live on a dedicated persistent volume. Existing installations retain legacy behavior until you choose a mode.

The run log shows queue time, checkout, Galaxy installation and playbook time. Git runs use the commit recorded at launch, even after waiting for approval or maintenance. Commit project inputs to Git and declare generated files as artifacts. The runner removes the temporary checkout after execution. Keep infrastructure state outside a Git checkout.

Pin public Galaxy requirements for the fastest warm runs. For example, in `requirements.yml` use

```yaml
collections:
  - name: ansible.posix
    version: "2.1.0"
```

In legacy mode a runner keeps verified installations in memory per project. The key covers the source, requirement files, resolved versions, configuration and Galaxy runtime. Each run gets a private copy. With a single combined requirements file the runner also checks named SSH Git role branches and unversioned public collections before reuse. These checks still require network access. Unsupported formats, private Galaxy servers, custom Galaxy arguments and unresolved references use the regular installation path. An installation error stops the play.

Choose **Refresh Galaxy dependencies for this run** during target review to rebuild the matching entry. Check the log for hit count, installation size and previous use. Each legacy runner keeps at most 64 entries and 128 MiB of cached files. Installations over 64 MiB are skipped. Entries expire after 24 hours of inactivity and are cleaned up on access or insertion. Restarting a runner clears its cache. A separate runner starts cold.

### Review and repeat runs

Open a run and choose the rerun action to review the current template, inventory and limit. Supply fresh survey answers and any ad-hoc variables again. Project access and approval rules still apply. For runs recorded before 1.1, select the inventory manually.

The preview uses Ansible's list of hosts for the current checkout. Zero matches block launch. Confirm an unrestricted limit or an unavailable preview explicitly. A preview cannot predict changes to dynamic inventories or playbook behaviour at execution time.

For new runs with an unambiguous final PLAY RECAP, choose **Retry failed hosts** and optionally include unreachable hosts. Retry requires a verified target list within the original scope. If the inventory was removed or the recap cannot be verified, start a new run after checking the targets.

### Upgrade and recovery

Open **Administration → Upgrade & recovery** for a read-only preflight.
Compare API and runner versions, check free space, review work and upcoming
schedules, and see the latest operator-reported backup and restore results.
The separate record form never runs Docker or requests deployment credentials.

Starting with v1.10.0, releases include `manifest.json`, `source.tar` and
`upgrade.md`. Follow the [operator guide](docs/RECOVERY.md) to verify these
assets against a trusted commit and rehearse an upgrade with a second account.

### Staged maintenance

Open the arrow next to **Run** and choose **Staged run** in **Templates**
or on a single unconditional task in **Workflows**. Use an Ansible task with saved defaults and a complete
host preview. Surveys, custom arguments, build and deploy templates are
unsupported. Standard approvals apply to each batch.

For independent approval, use a Git-backed task. A second person reviews
the revision, all batches and the deadline in the run details. Only the
requester can continue the plan. A valid approval can cover later batches
for up to one hour. After expiry the next batch needs fresh approval.
Changes to reviewed inputs or loss of reviewer access require a new plan.

1. Choose **Review hosts**. Select the pilot aliases and enter a follow-up
   batch size and the latest start time in your browser's local time zone.
   Check the entire list before selecting **Start pilot**. Plans support
   2–1,000 aliases across 2–100 batches.
2. Open the run details or **Recent runs** in Workflows. Check the per-host results
   and run log. A complete, successful recap is required. Failed, unreachable,
   skipped-only or missing hosts block progression. Remaining includes hosts
   without a confirmed result.
3. Choose **Continue batch** for each subsequent batch. Pauses survive a
   restart. A changed target list or Git revision requires a fresh review.
   A deadline prevents new starts and leaves running playbooks to finish.
   If a plan stops, review the remaining aliases before creating a new plan.
   A new plan is independent of earlier runs.

The runner checks Ansible target aliases. Delegation, inventory aliases pointing
to the same machine and tasks inside playbooks still require human review.
Use a separate explicitly authorized playbook for reboots. Staging never adds
a reboot. Prefer committed Git inputs because local files can change in place.

### Change reports

Open a staged run in **Runs** or expand a plan under **Workflows → Recent runs**.
Choose **Change report → View / print** and use your browser to print or
save a PDF. **Download JSON** returns the same evidence with `schemaVersion` 1.
Both actions require a browser session and current project view permission.
The API records `change.export` before returning a report.

Enter a non-sensitive ticket ID in **Change reference** when planning a
change. The report lists the requester, available approvers, revision,
inventory and template IDs, reviewed aliases, deadline and generation time.
A missing approver or revision means the value was unavailable or inapplicable.

The summary counts each host once in the change phase. Outstanding includes
unstarted hosts and hosts without a verified result. A failed post-check
can coexist with a completed change. Inspect the separate pre-check and
post-check rows and follow their run links before closing a ticket.
Reports reflect the time of export. A retained plan can show saved outcomes
after a run or its output expires. Missing evidence is marked explicitly.

The exports exclude raw logs, variables, credentials and free-text approval
reasons. They still contain internal host aliases and user identities.
Store exported copies where only authorized readers can access them.

### Service health checks

In a Git-backed project, use the arrow next to **Run**, open **Staged run → Review hosts** and select
**Check a service before and after each batch**. Review the TCP port, host
aliases, commit and deadline. Optionally select a separate Ansible task in
the same project for recovery. Leave the checkbox clear to keep the usual
one-step batches.

The runner creates a private validation file inside the isolated job directory.
The fixed Ansible playbook uses one `ansible.builtin.wait_for`
task. It opens a TCP connection to `127.0.0.1` on each managed host, with a
10-second wait per host and a 120-second execution limit for the phase
(or the shorter task limit). Use a port that listens on loopback. A passing
probe does not verify HTTP responses, TLS, or external reachability.
The validation task makes no configuration changes. Inventory, connection
plugins, dependencies and repository content must still be trusted.

1. Start the pilot pre-check. Open its output and review every host.
2. Continue to **Change**, then manually start **Post-check**. Each phase
   uses the reviewed revision and batch aliases. Approval rules and project
   windows apply to each start. Leave enough time for the post-check.
3. Review the results before continuing to another batch. Missing results,
   timeouts, unreachable hosts and failed checks stop the plan. If a change
   fails or the deadline passes, verify service state manually.

On failure, follow the recovery checklist in the run details. **Review
recovery task** filters Templates to the selected task. Confirm the affected
hosts, limit and permissions separately. Nothing is retried, rolled back
or rebooted automatically. Start a fresh plan only after verifying recovery.

### Independent production approvals

For a Git-backed Ansible template, enable **Require approval before each run**
and **Require a different approver**. Project managers control this option.
Ordinary approvals keep their existing behavior. This is a template policy.
Review other templates and ad hoc run permissions separately.

1. Review the resolved targets, enter a reason and optionally a change reference.
   These fields appear in run history. Keep credentials and secrets out of them.
2. A different signed-in manager opens the run, checks the Git commit, inventory,
   limit and target count, then approves or rejects it within one hour.
3. The server verifies both accounts, the current Git revision, input versions
   and resolved hosts at approval and again before dispatch. The runner checks
   targets again. If a check fails or the deadline passes, submit a fresh request.
   Look up the run ID in Audit to trace the decision.

Independent requests require an interactive session and a complete target preview.
Schedules, workflows, webhooks, commit triggers and bearer tokens cannot launch
these templates. Check automation dependencies before enabling the option.
The rule does not retroactively stop work already running.

### Personal greeting

Open **Settings → Display name** to set your name for the dashboard and sidebar.
Clear the field and save to use your username again. Sign-in, audit attribution
and approval identities always use the original account.

### Inventory changes

Open **Projects → Inventories → View hosts → Inventory changes** to compare
two saved versions. Refresh the host list to capture a change. History starts
with the first complete, non-empty result. Reviewed launches flag newly
targeted hosts even when the total stays the same.
See [inventory history and limits](docs/INVENTORIES.md#inventory-history).

### Choose hosts with Limit

Open **Hosts** next to **Limit** in **New run** or an Ansible template.
Select a host under its inventory heading, then add other hosts from that
inventory. You can also enter a pattern such as `web:!web02`.

**An empty limit removes the restriction.** Review the inventory and the
limit before launching. The playbook's own host pattern still applies.

See [Choosing hosts for an Ansible run](docs/INVENTORIES.md) for template
prompts, multiple YAML inventories, encrypted variables and troubleshooting.

### Finding templates and following runs

**Templates** opens on **Tasks** for daily work. Select **Build**, **Deploy**
or **All** to change the type filter. Search and application filters still apply.

Use the star on a task to pin it to your own **Pinned** tab. **Recent** sorts templates by your last recorded launch. Both tabs span projects you can still view. A shortcut opens the current template with its normal prompts and approval rules. It never saves the hosts from a previous launch.

Select a project, open **Runs → Host history** and enter an exact inventory
alias. Choose **Only this inventory** to isolate one inventory ID. Identical
aliases in other inventories remain separate. Runs without a recorded
inventory ID stay separate even when their display names match.

Each page combines up to 25 matching run logs with membership changes
derived from up to 20 retained inventory versions. The first retained
membership is a baseline. Timestamps record observations, not the exact
time of a change. Retention and incomplete refreshes can leave gaps.
**Last failure** opens the saved task output. **Open incident** links to
an active incident for that failed or unreachable host's run.

Click a failed host in a staged plan to open the corresponding history.
These observations do not test current availability or trigger network probes.

On a completed template run, choose **Compare** and pick one of the 100 most recent other completed runs of that template. Review revision, inventory, limit, duration and changed task links side by side. Task numbers follow the output order of each run and can shift between revisions. The comparison omits task titles, raw output, variables and arguments.

History and comparison rely on a single standard Ansible text recap and logs up to 8 MiB. Custom callbacks may leave gaps. History shows the configured retention period and flags projects where retention has removed runs since v1.4.0. No second copy of deleted logs is kept.

During a run the console follows live output, checks for missed lines every
two seconds and loads the stored log when the run finishes.

## Run locally from source

You need Docker with Linux containers, Bash, Make and OpenSSL.
Run the following commands from the repository root on a fresh installation.

```bash
# Create local settings once. Keep this file for subsequent starts.
mkdir -p "$HOME/.config/ansible-ui"
(umask 077; set -C; {
  echo "APP_SECRET=$(openssl rand -hex 32)"
  echo "POSTGRES_PASSWORD=$(openssl rand -hex 24)"
  echo "WEB_PORT=127.0.0.1:8080"
} > "$HOME/.config/ansible-ui/local.env")
```

Load the settings in each new shell before starting the application.

```bash
set -a
source "$HOME/.config/ansible-ui/local.env"
set +a
make up
```

This builds the API and runner images locally and starts both containers
with PostgreSQL. Open [localhost:8080](http://localhost:8080) and create the
first administrator account.

### Try a playbook

Open **Demo · Ansible Examples**, select **Hello World** and launch the
template. The [playbook](examples/project/playbooks/01-hello.yml) runs
against localhost inside the runner. Look for the greeting in the terminal
and the host recap at the end. See the [other examples](examples/project/README.md)
for more playbooks.

## Configuration and data

| Setting | Purpose |
| --- | --- |
| `APP_SECRET` | Encrypts stored credentials. Retain the same key when restarting or restoring data. |
| `POSTGRES_PASSWORD` | Initializes the database password. Editing the file alone will not change an existing database password. |
| `WEB_PORT` | Sets the Docker host binding. Use `127.0.0.1:8088` if port 8080 is occupied. |
| `ANSIBLE_HOST_KEY_CHECKING` | Defaults to `False` for rebuilt hosts. Set to `True` and provision known host keys to verify SSH server identity. Git uses separate SSH settings. |
| `COOKIE_SECURE` | Set to `true` when the browser connects over HTTPS. Leave unset for local HTTP. |

The [local startup script](deploy/docker-run.sh) enables demo data.
`make logs` follows API and runner output. `make down` removes the containers
and keeps the `ansible_pg` and `ansible_data` volumes. Back up both volumes
and store the encryption key separately.

### Upgrade checks for authentication and runners

- Before upgrading, verify a local administrator login or a working LDAP,
  OIDC or SAML account. Built-in RADIUS and TACACS+ login has been removed.
  Existing LDAP settings are unchanged.
- Keep managing secret servers in the UI. Use HTTPS with a trusted certificate
  on 443 or 8443, or 8200 for Vault. Private unicast addresses are allowed.
  Loopback, link-local addresses and redirects are blocked. TLS 1.2 or newer is required. Install internal
  CA certificates in the API trust store before switching. Re-enter the
  credential when changing the destination or account.
- Run custom applications only from approved executables. Set
  `RUNNER_CUSTOM_BINARIES` on each runner to a comma-separated list of
  absolute paths, for example `/usr/local/bin/report,/opt/tools/check`.
  The default is empty. Built-in applications do not need entries.
- Use project-relative inventory and script paths. The API and runner must
  use the same absolute `DATA_DIR` path for shared checkouts. Git remotes support
  HTTPS, HTTP, SSH and user@host:path syntax. Local Git hooks are disabled.
  Runners need Git 2.25 or newer to stage literal filenames via standard input.
  Git author names and email addresses must fit on one line.
  Treat repositories and playbooks as trusted code and keep the runner
  network private.

## Build container images

Build from source with Go 1.26 or newer. The containers build with Go 1.27
and Node 26. The API runs on Alpine 3.25. The runner uses Python 3.14
with ansible-core 2.20. Review its [controller support matrix](https://docs.ansible.com/projects/ansible/latest/reference_appendices/release_and_maintenance.html)
before changing Python.

Rebuild both images from the updated source and recreate the API and runner
containers. Keep the existing database, data directory and `APP_SECRET`.
The API image embeds the web bundle. Rebuilding it picks up frontend updates
as well as changes to Go dependencies. If you build the frontend separately,
use Node.js 22.12 or newer and run `npm ci` in `web/` before `npm run build`.

To build without starting any containers, run the following from the repository root.

```bash
TAG=dev make build
```

This creates `ansible-ui/api:dev` (including the web interface) and
`ansible-ui/runner:dev` in the local Docker image store. To use these images
with the local settings loaded above, run `TAG=dev bash deploy/docker-run.sh up`.
This replaces the three local containers and reuses their volumes.

### Docker Compose

For a separate Compose installation, load the settings described above,
choose an unused host port and build the local test images first.

```bash
TAG=local-test make build
WEB_PORT=127.0.0.1:18081 TAG=local-test docker compose -p aui-demo -f deploy/docker-compose.yml up -d
```

Compose uses its own volumes and defaults to `SEED_DEMO=false`. Set it to
`true` for a fresh demo installation. Keep the same secrets on subsequent
starts. Both app containers require write access to the shared volume as
UID/GID 10001. Check permissions before upgrading an existing volume.

### Container health

Run `docker ps` to see the health of each container. For a Compose stack,
the API waits for PostgreSQL and the built-in runner to become healthy.

| Service | Local check | Interval |
| --- | --- | --- |
| API | `GET /api/health` on port 8080 | 15 seconds |
| Runner | `GET /healthz` on port 8081 | 15 seconds |
| PostgreSQL | `pg_isready` | 5 seconds |

The API and runner have a 20-second startup grace period. After startup,
three consecutive failures mark a service unhealthy. These checks confirm
that the services respond. They do not execute playbooks or test external
repositories. To inspect recent checks, use
`docker inspect --format '{{json .State.Health}}' CONTAINER_NAME`.

## Using multiple runners

A runner executes a job. One built-in runner is enough for the local demo.
Add runners when jobs need to reach different networks or when independent
runs should share the workload. For example, two runners tagged `lab` with
one slot each can run two lab jobs at once. A third waits for a free slot.
Adding runners does not split a single playbook across machines.

**Extra runners require a Git-backed project.** Choose the tag in the
template’s **Runner** field. An inventory’s **Runner tag (affinity)** takes
precedence. Untagged jobs keep using the built-in runner.

See [Set up a runner pool](docs/RUNNERS.md) for a tested Compose example,
network requirements and troubleshooting.

## Project documentation

- [Develop locally, test changes and enable the commit hook](CONTRIBUTING.md)
- [Development practices](BEST_PRACTICES.md)
- [API reference](docs/API.md)
- [Roadmap after v1.15.0](docs/ROADMAP.md) · [Changelog](CHANGELOG.md)
- [Report a security issue](SECURITY.md)

## Repository automation

CI starts a temporary PostgreSQL 16 cluster on the GitHub runner for database
tests. It listens on loopback with a random password and stops after the tests.

Grouped Dependabot proposals target `develop`. Review Go, web, image and
Actions updates separately. Test xterm with its add-ons and CodeMirror with
its language packages. Transfer approved changes to a documented maintenance
commit and link the original proposals before closing them.

To check the versions used for authentication and CSS processing, run the
following commands from the repository root after installing the frontend
dependencies with `npm ci` in `web/`.

```bash
go list -m github.com/Azure/go-ntlmssp
(cd web && npm ls postcss-selector-parser)
```

Every commit must update both this README and the [changelog](CHANGELOG.md#unreleased).
[Enable the local hook](CONTRIBUTING.md#prepare-a-commit) to check staged changes.

Use `develop` for daily work and explicitly select it as the base of ordinary
pull requests. The default branch `master` accepts [stable release PRs](CONTRIBUTING.md#publish-a-stable-release)
from `release/vX.Y.Z` branches, including patch releases. The required checks
are **Stable release**, **Documentation per commit**, **Go and Ansible**
and **Frontend build**.

[Report a bug or request a feature](https://github.com/rroethof/ansible-ui/issues/new/choose).
Use the [private reporting process](SECURITY.md) for security issues.
The pull request template asks for verification steps and upgrade impact.

- Dependabot targets `develop` for weekly version updates. Security updates
  can still target the default branch.
- CodeQL runs for Go, JavaScript/TypeScript and Actions on pushes and pull
  requests to both branches, weekly and on manual runs.
- For the static demo, select **GitHub Actions** under **Settings → Pages**.
  Changes to `web/` or the Pages workflow on `master` publish the demo.
  You can also run **Deploy demo to GitHub Pages** manually on `master`.
  It uses mock data and the project path `/ansible-ui/`.

## Stable release verification

Follow the [installation and distribution checklist](docs/RELEASE.md) to verify
a clean HTTPS installation, live WebSocket output, upgrade and rollback.

## License

Ronny Roethof’s original contributions are licensed under the
[GNU GPL version 3 only](LICENSES/GPL-3.0-only.txt) (`GPL-3.0-only`).
The license for inherited code remains unverified. Read the
[license scope](LICENSE) before redistributing code or container images.
