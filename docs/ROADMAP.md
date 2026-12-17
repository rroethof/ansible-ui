# Ansible UI roadmap after v1.0.0

These milestones cover the first five minor releases after 1.0. See the changelog for release dates.
Work starts on `develop`. Stable releases reach `master` through release pull requests.
See the [changelog](../CHANGELOG.md) for shipped features and [milestones](https://github.com/rroethof/ansible-ui/milestones) for scheduled work.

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
