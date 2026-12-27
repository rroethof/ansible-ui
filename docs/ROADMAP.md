# Ansible UI roadmap after v1.15.0

These milestones focus on maintaining a production installation and handing it over to another operator. Each includes a test that can run against disposable infrastructure. Dates are open. Project permissions, audit and manual approval rules apply throughout.

## [v1.16.1 · Galaxy resilience](https://github.com/rroethof/ansible-ui/issues?q=is%3Aissue%20milestone%3A%22v1.16.1%20%C2%B7%20Galaxy%20resilience%22)

Keep previously validated dependencies available across Galaxy outages and runner replacements. The [operator guide](GALAXY.md) covers configuration and recovery. Verify a warm run with a simulated HTTP 503, recreate the runner and confirm that changed or corrupt dependencies stop offline execution before the playbook starts.

## [v1.16.0 · Storage and release retention](https://github.com/rroethof/ansible-ui/milestone/24)

- [#162](https://github.com/rroethof/ansible-ui/issues/162) Add a read-only host command to the upgrade preflight. Report free bytes and inodes per filesystem for Docker, containerd, the database, application data and backups. Flag unknown paths and avoid double counting shared storage.
- [#163](https://github.com/rroethof/ansible-ui/issues/163) Preview a release cleanup that protects active containers, the previous known-good API and runner pair, pinned releases and unrecognized tags. Require explicit selection and recheck image IDs before removal. Keep Docker access outside the web application.
- [#164](https://github.com/rroethof/ansible-ui/issues/164) Send capacity and backup-age metrics to Zabbix and Prometheus. Show the difference between reclaimable estimates and measured space after cleanup. Keep backup deletion separate.

**Acceptance test.** Put containerd and Docker on different filesystems. Fill only the containerd filesystem. Verify the warning, dry run and rollback exclusions. Switch the active tag after preview and confirm cleanup refuses the stale selection.

## [v1.17.0 · Template change review](https://github.com/rroethof/ansible-ui/milestone/25)

- [#165](https://github.com/rroethof/ansible-ui/issues/165) Compare a proposed template edit with the last saved revision, highlighting inventory, limit, branch, credentials by reference, runner and approval changes.
- [#166](https://github.com/rroethof/ansible-ui/issues/166) Show affected schedules and workflows before saving. Warn when the target set grows or cannot be resolved.
- [#167](https://github.com/rroethof/ansible-ui/issues/167) Restore an earlier definition as a draft. Recheck permissions and references on save and record the actor. Never restore secret values or launch a job.

**Acceptance test.** Replace one test inventory with a production inventory used by two schedules. Show the broader scope and both schedules. Block saving a stale draft after another edit.

## [v1.18.0 · Maintenance readiness](https://github.com/rroethof/ansible-ui/milestone/26)

- [#168](https://github.com/rroethof/ansible-ui/issues/168) Check the selected Git revision, inventory resolution, eligible runner, required collections and credential references before a maintenance window.
- [#169](https://github.com/rroethof/ansible-ui/issues/169) Estimate whether the plan fits using comparable runs, validation phases and a configurable review allowance. Display sample size and missing evidence.
- [#170](https://github.com/rroethof/ansible-ui/issues/170) Offer an opt-in reminder to the operator when a window approaches with unresolved blockers. Recheck all start conditions at dispatch.

**Acceptance test.** Drain the only matching runner after a successful preview. Show the new blocker without running a playbook. Opening a window must never start a change.

## [v1.19.0 · Access reviews](https://github.com/rroethof/ansible-ui/milestone/27)

- [#171](https://github.com/rroethof/ansible-ui/issues/171) Show why a person or service account has each effective capability, including local assignments, LDAP groups, visibility and token restrictions.
- [#172](https://github.com/rroethof/ansible-ui/issues/172) Surface unused and non-expiring tokens, inactive managers and projects without a replacement manager. Show when directory evidence was last refreshed.
- [#173](https://github.com/rroethof/ansible-ui/issues/173) Preview a departure or role change. Identify orphaned responsibilities and require explicit, audited actions for transfers or revocations.

**Acceptance test.** Remove a local grant while an LDAP group still provides access. Explain the remaining grant, flag stale directory data and leave existing tokens untouched until explicitly revoked.

## [v1.20.0 · Operator handover](https://github.com/rroethof/ansible-ui/milestone/28)

- [#174](https://github.com/rroethof/ansible-ui/issues/174) Build a project handover view with responsible operators, upcoming schedules, paused plans, active incidents and outstanding approvals.
- [#175](https://github.com/rroethof/ansible-ui/issues/175) Produce a redacted installation runbook with release provenance, image versions, upgrade steps, recovery evidence and links to the relevant documentation.
- [#176](https://github.com/rroethof/ansible-ui/issues/176) Guide a second administrator through an isolated restore and record the tested version, elapsed time and unresolved checks. Keep production credentials and private keys out of exports.

**Acceptance test.** A second operator restores a disposable installation from a verified backup without the original maintainer's account, confirms dispatch is paused and runs an approved local test before recording the result.

## Completed releases through v1.15.0

## [v1.11.0 · Staged maintenance from templates](https://github.com/rroethof/ansible-ui/milestone/19)

- [#137](https://github.com/rroethof/ansible-ui/issues/137) Offer **Staged run** on eligible task templates. Show why a template is ineligible and link to the relevant setting. Keep ordinary launches unchanged.
- [#138](https://github.com/rroethof/ansible-ui/issues/138) Reuse the workflow engine for a reviewed pilot and follow-up batches without requiring a manually created one-step workflow. Show the inventory, limit, revision, batch membership and deadline before launch.
- [#139](https://github.com/rroethof/ansible-ui/issues/139) Support independent approval for staged work. Bind the decision to the exact plan and revision. Keep manual continuation between batches and require renewed approval if it expires. Block changed inputs and revoked access.

**Acceptance test.** Starting with no workflows, select two pilot hosts out of ten. The requester cannot approve. A second manager approves the plan. Only the two pilot hosts run. Restart the API, change inventory membership and confirm that the next batch stays blocked.

## [v1.12.0 · Maintenance calendar](https://github.com/rroethof/ansible-ui/milestone/20)

- [#140](https://github.com/rroethof/ansible-ui/issues/140) Show upcoming schedules, planned maintenance and paused batches together in a project calendar with an explicit time zone.
- [#141](https://github.com/rroethof/ansible-ui/issues/141) Flag overlapping time windows involving the same hosts. Mark unresolved dynamic targets as unknown. Do not expose hidden projects or hostnames.
- [#142](https://github.com/rroethof/ansible-ui/issues/142) Allow a project manager to define a maintenance window and excluded dates. Recheck the window before dispatch and explain blocked starts. Opening a window never triggers an update by itself.

**Acceptance test.** Plan two changes that share one host across a daylight-saving transition. Show the conflict and local times correctly. A job queued inside the window cannot start after it closes.

## [v1.13.0 · Service health checks](https://github.com/rroethof/ansible-ui/milestone/21)

- [#143](https://github.com/rroethof/ansible-ui/issues/143) Let operators attach a reviewed, read-only validation playbook to a maintenance plan. Reuse the exact batch aliases and revision.
- [#144](https://github.com/rroethof/ansible-ui/issues/144) Display pre- and post-change results per host. Treat missing results, timeouts and failed checks as reasons to stop.
- [#145](https://github.com/rroethof/ansible-ui/issues/145) Show a recovery checklist and link to a separately authorized remediation task. Keep manual continuation even when validation succeeds.

**Acceptance test.** Both pilot updates succeed but one service check fails. The next batch stays blocked. Show the affected host and check output. No automatic reboot, rollback or retry occurs.

## [v1.14.0 · Host history](https://github.com/rroethof/ansible-ui/milestone/22)

- [#146](https://github.com/rroethof/ansible-ui/issues/146) Search by inventory alias within a project. Keep identical aliases from different inventories separate.
- [#147](https://github.com/rroethof/ansible-ui/issues/147) Link inventory membership changes, verified run outcomes and open incidents in one timeline. Show the observation time and gaps in retained history.
- [#148](https://github.com/rroethof/ansible-ui/issues/148) Link directly from failed batch results to the relevant host history. Derive results from retained evidence without adding reachability polling.

**Acceptance test.** Use the same alias in two inventories. A failure in one remains isolated. Removing project access hides the timeline and search results. An old successful run never implies current availability.

## [v1.15.0 · Change reports](https://github.com/rroethof/ansible-ui/milestone/23)

- [#149](https://github.com/rroethof/ansible-ui/issues/149) Gather the change reference, requester, approver, Git revision, reviewed scope and actual batch outcomes into one report.
- [#150](https://github.com/rroethof/ansible-ui/issues/150) Show completed, failed, skipped and outstanding hosts with links to validation results and relevant run IDs. Identify missing evidence after retention.
- [#151](https://github.com/rroethof/ansible-ui/issues/151) Export a printable report and a versioned JSON summary. Use an allowlist of fields, exclude raw logs, secrets and variables, recheck access and audit exports.

**Acceptance test.** Stop a ten-host plan after a two-host pilot with one failure. Both exports show one completion, one failure and eight outstanding hosts. A synthetic secret in the log is absent. A user who lost access cannot export.

## Completed releases through v1.10.0

## [v1.6.0 · Operations inbox](https://github.com/rroethof/ansible-ui/milestone/14)

- [#112](https://github.com/rroethof/ansible-ui/issues/112) Group consecutive failures by project, template, inventory and target selection. Keep the first failure, latest run, count and timestamps. Separate manual, scheduled and workflow sources.
- [#113](https://github.com/rroethof/ansible-ui/issues/113) Let operators acknowledge an incident with a short note and optional assignee. Record changes in Audit. Acknowledgment leaves run results and notification delivery intact.
- [#114](https://github.com/rroethof/ansible-ui/issues/114) Show open, acknowledged and recovered incidents on Operations. Link to the failing run and the last comparable success. If target coverage cannot be verified, require manual resolution with a reason.

**Acceptance test.** Fail the same scheduled task three times. One incident links all three runs. A successful retry on one host leaves the wider failure open. A confirmed full recovery closes it. A user without project access sees no counts or details.

## [v1.7.0 · Inventory changes](https://github.com/rroethof/ansible-ui/milestone/15)

- [#115](https://github.com/rroethof/ansible-ui/issues/115) Save a bounded, project-scoped snapshot of host identifiers and group memberships after successful supported inventory resolution. Exclude host variables, facts and secrets. Set explicit retention.
- [#116](https://github.com/rroethof/ansible-ui/issues/116) Compare two snapshots and show additions, removals and group changes. Distinguish incomplete, failed and empty resolutions.
- [#117](https://github.com/rroethof/ansible-ui/issues/117) Flag unexpected target expansion at launch review and require renewed confirmation when the reviewed selection changes. Explain limitations for dynamic sources.

**Acceptance test.** Move a host between groups, add two hosts and break the next inventory refresh. Preserve the last valid snapshot and show the failure. No false mass removal is recorded.

## [v1.8.0 · Production approvals](https://github.com/rroethof/ansible-ui/milestone/16)

- [#118](https://github.com/rroethof/ansible-ui/issues/118) Add optional separation of duties to existing approvals. Identify the requester and require an eligible second person. Define automated launch behavior for schedules, workflows, webhooks and service accounts.
- [#119](https://github.com/rroethof/ansible-ui/issues/119) Display the proposed commit, inventory, limit, target count, reason and optional change reference. Expire stale requests and record decisions.
- [#120](https://github.com/rroethof/ansible-ui/issues/120) Recheck access and the reviewed execution inputs before dispatch. Invalidate approval on material changes. Keep non-secret evidence in Audit.

**Acceptance test.** A requester cannot approve their own protected launch. A changed target set or revoked permission prevents dispatch. A reviewer can approve a fresh request and trace the decision to one run.

## [v1.9.0 · Staged maintenance](https://github.com/rroethof/ansible-ui/milestone/17)

- [#121](https://github.com/rroethof/ansible-ui/issues/121) Extend sequential workflows with explicit pilot and follow-up batches from the reviewed target set. Prevent widening or duplicate execution across retries.
- [#122](https://github.com/rroethof/ansible-ui/issues/122) Add stop conditions for failed or unreachable hosts, a maintenance deadline and a manual continuation gate.
- [#123](https://github.com/rroethof/ansible-ui/issues/123) Summarize completed, failed, skipped and remaining hosts. Keep reboot a separate explicitly authorized action.

**Acceptance test.** Two pilot hosts pass before the next batch can start. An unreachable pilot blocks continuation. After a restart the workflow stays paused and completed hosts are not repeated. Test only against disposable systems.

## [v1.10.0 · Upgrade and recovery](https://github.com/rroethof/ansible-ui/milestone/18)

- [#124](https://github.com/rroethof/ansible-ui/issues/124) Add a read-only preflight report for API and runner versions, disk space, active work, upcoming schedules and compatibility. Show unknown when infrastructure data is inaccessible.
- [#125](https://github.com/rroethof/ansible-ui/issues/125) Publish a release manifest with the source commit, checksums and upgrade notes. Provide an operator-run verification procedure outside the API container.
- [#126](https://github.com/rroethof/ansible-ui/issues/126) Record the last confirmed backup and isolated restore rehearsal with timestamp, version and outcome. Distinguish a file checksum from a successful restore. Keep deployment credentials and Docker control outside the web application.

**Acceptance test.** A second administrator upgrades an isolated installation, verifies a synthetic credential and run, and restores the previous version using the documented procedure without the author's account or workstation.

To exercise the inbox against disposable localhost targets, build the release images and run `VERIFY_INCIDENTS=1 python3 deploy/stable-test.py v1.6.0`. Use the PostgreSQL store tests for schedule isolation, stale updates and access changes.

## Earlier releases

## [v1.1.0 · Review targets before running again](https://github.com/rroethof/ansible-ui/milestone/9)

**First case to solve:** a reboot template ran against one host in the second
of two inventories. Opening **Rerun** should show that exact choice and wait
for confirmation. A missing inventory must never silently expand the target.

- [#84](https://github.com/rroethof/ansible-ui/issues/84) Persist inventory ID alongside its display name, template ID, limit and non-secret launch options. Show the previous selection alongside the proposed one. Ask for missing inputs on historical runs.
- [#85](https://github.com/rroethof/ansible-ui/issues/85) Route template reruns through current permissions, prompts and approvals. Resolve credential references again. Never copy saved secret values into the form.
- [#86](https://github.com/rroethof/ansible-ui/issues/86) Preview the intersection of inventory, play host patterns and limit for supported Ansible plays. Show the inventory, host count and authorized hostnames. Distinguish an unrestricted limit, zero matches and an unavailable preview. Block zero matches and require explicit review if targeting cannot be verified.
- [#87](https://github.com/rroethof/ansible-ui/issues/87) Offer **Retry failed hosts** from structured per-host results. Keep the original inventory and limit as bounds. Exclude successful, skipped, rescued and ignored failures. Let the operator opt into unreachable hosts. Disable retry when the result is ambiguous.

**Acceptance test.** Repeat the reboot example after renaming the inventory,
deleting it, revoking access and changing the template. Verify no run starts
without confirmation or bypasses approval. A retry of two failed hosts in a
20-host play must never select the other 18. Test both YAML and dynamic inventories.

## [v1.2.0 · Faster, reproducible runs](https://github.com/rroethof/ansible-ui/milestone/10)

- [#88](https://github.com/rroethof/ansible-ui/issues/88) Show queue, Git, Galaxy and playbook phases with elapsed times, including while the runner is preparing a job. Keep the timeline after reload.
- [#89](https://github.com/rroethof/ansible-ui/issues/89) Give each run an isolated workspace. Pin Git-backed work to its launch revision and record the actual runner revision. Stop with a useful error if the requested revision is unavailable.
- [#90](https://github.com/rroethof/ansible-ui/issues/90) Reuse pinned Galaxy dependencies per project and runner. Include requirements, resolved versions, source identity and runtime versions in the cache key. Revalidate floating references. Never cache credentials or publish an incomplete installation.
- [#91](https://github.com/rroethof/ansible-ui/issues/91) Show cache hits, misses, size and last use. Provide a one-run refresh and bounded cleanup. Stop before launching a play if required dependencies cannot be installed.

**Acceptance test.** Compare cold and warm runs on one runner, then change a
requirement and switch runners. Record download counts and timings. An unchanged
pinned warm run should perform zero dependency downloads. Queue two revisions
of the same project during maintenance and verify each runs its own code.

## [v1.3.0 · Predictable schedules and maintenance](https://github.com/rroethof/ansible-ui/milestone/11)

- [#92](https://github.com/rroethof/ansible-ui/issues/92) Show the next five executions in the selected timezone and flag daylight-saving transitions.
- [#93](https://github.com/rroethof/ansible-ui/issues/93) Add per-schedule overlap rules for queue, skip or keep only the latest occurrence. Show which earlier run caused a skip.
- [#94](https://github.com/rroethof/ansible-ui/issues/94) Preview what will run on resume, grouped by schedule and project. Preserve the existing queue policy by default. Allow an authorized administrator to cancel stale work with an audit reason.
- [#95](https://github.com/rroethof/ansible-ui/issues/95) Show a maintenance banner to all users with an optional reason and expected end. Keep the switch admin-only.

**Acceptance test.** Pause for three intervals, restart the API and resume.
Verify counts for each policy, including one-time schedules, manual jobs and
approval requests. Test both clock changes in Europe/Amsterdam.

## [v1.4.0 · Daily operations](https://github.com/rroethof/ansible-ui/milestone/12)

- [#96](https://github.com/rroethof/ansible-ui/issues/96) Let users pin frequent tasks and find recent templates across permitted projects. Never save a previous host selection as a silent default.
- [#97](https://github.com/rroethof/ansible-ui/issues/97) Add a host history view derived from actual runs. Show last observed result, changes and failures with links to the relevant output. Qualify hostnames by project and inventory. Avoid inferring current availability.
- [#98](https://github.com/rroethof/ansible-ui/issues/98) Compare two runs of a template by revision, inventory, limit, changed tasks and duration. Respect log permissions and redact sensitive fields.

**Acceptance test.** Find the last failed task for a host shared by two inventories.
Verify the histories remain separate and disappear from results when access
is revoked. Show an explicit gap when retention has removed older data.

## [v1.5.0 · Runner health and service monitoring](https://github.com/rroethof/ansible-ui/milestone/13)

The Operations landing page brings personal tasks, recent failures, upcoming schedules, queue and runner health together. Overview, Activity and History remain available.

- [#99](https://github.com/rroethof/ansible-ui/issues/99) Show runner capabilities, installed Ansible version, queue age, free space and the reason a run cannot be assigned.
- [#100](https://github.com/rroethof/ansible-ui/issues/100) Add runner drain mode for rolling maintenance. Keep other eligible runners available and respect inventory affinity.
- [#101](https://github.com/rroethof/ansible-ui/issues/101) Extend the existing Prometheus, Grafana and Zabbix integrations with queue age, preparation time and cache outcomes. Send maintenance and drain events to the existing audit and Wazuh pipeline. Exclude secrets and raw hostnames from metric labels.

**Acceptance test.** Drain one of two runners during a job. Verify the active job
finishes, compatible work moves to the other runner and pinned work waits with
a visible reason. Check that alerts clear on recovery.

## Release checks

- Run Go tests, build the frontend and review security checks on each pull request.
- Exercise first sign-in and the demo playbook on a clean installation.
- Verify streaming, persisted output and the recap after restart.
- For upgrades, check existing permissions and restore a backup before rollout.

## Previous milestones

### [v0.5.0 · Accounts and administration](https://github.com/rroethof/ansible-ui/milestone/1)

- [#41 Separate My account from Administration](https://github.com/rroethof/ansible-ui/issues/41)
- [#42 Build a searchable user directory and account details](https://github.com/rroethof/ansible-ui/issues/42)
- [#43 Manage local and directory accounts safely](https://github.com/rroethof/ansible-ui/issues/43)
- [#44 List trusted browsers and revoke individual sessions](https://github.com/rroethof/ansible-ui/issues/44)

### [v0.5.1 · Security and audit](https://github.com/rroethof/ansible-ui/milestone/2)

- [#45 Add a security overview and account safeguards](https://github.com/rroethof/ansible-ui/issues/45)
- [#46 Standardize audit events and filters](https://github.com/rroethof/ansible-ui/issues/46)

### [v0.6.0 · Monitoring and logging](https://github.com/rroethof/ansible-ui/milestone/3)

- [#47 Extend Prometheus metrics and readiness checks](https://github.com/rroethof/ansible-ui/issues/47)
- [#48 Ship an importable Zabbix by HTTP template](https://github.com/rroethof/ansible-ui/issues/48)
- [#49 Provide Wazuh rules and structured syslog delivery](https://github.com/rroethof/ansible-ui/issues/49)
- [#50 Create Monitoring and Logging settings](https://github.com/rroethof/ansible-ui/issues/50)

### [v0.6.1 · Dashboards and diagnostics](https://github.com/rroethof/ansible-ui/milestone/4)

- [#51 Publish Grafana dashboards and monitoring diagnostics](https://github.com/rroethof/ansible-ui/issues/51)

### [v0.7.0 · Project access and LDAP](https://github.com/rroethof/ansible-ui/milestone/5)

- [#52 Introduce explicit project visibility and effective permissions](https://github.com/rroethof/ansible-ui/issues/52)
- [#53 Map LDAP groups to project roles](https://github.com/rroethof/ansible-ui/issues/53)

### [v0.8.0 · Automation identities](https://github.com/rroethof/ansible-ui/milestone/6)

- [#54 Add service accounts and scoped API tokens](https://github.com/rroethof/ansible-ui/issues/54)

### [v0.9.0 · Maintenance and recovery](https://github.com/rroethof/ansible-ui/milestone/7)

- [#55 Document and test backups, recovery and maintenance mode](https://github.com/rroethof/ansible-ui/issues/55)
- [#56 Make failed runs easier to investigate](https://github.com/rroethof/ansible-ui/issues/56)

### [v1.0.0 · Stable release](https://github.com/rroethof/ansible-ui/milestone/8)

- [#57 Verify stable installation, upgrade and distribution](https://github.com/rroethof/ansible-ui/issues/57)

See the [stable installation and release checklist](RELEASE.md) for reproducible tests and provenance notes.
