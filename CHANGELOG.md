# Changelog

This changelog tracks changes made in Ronny Roethof’s Ansible UI repository.

## Unreleased

## 1.16.4 - 2026-12-27

### Fixed

- Omit absent versions when generating Galaxy requirements. This fixes Ansible exit 250 on unversioned collections.

### Upgrade notes

- Update the runner alongside the API. Existing Pulp sources and cache settings are preserved.

## 1.16.3 - 2026-12-27

### Added

- Optional GitHub bootstrap for an empty Pulp community mirror, locked offline archive imports and upstream sync warnings.

### Upgrade notes

- The host helper requires explicit installation. See docs/GALAXY.md for the pinned Pulp version, backup and activation steps.

## 1.16.2 - 2026-12-27

### Added

- Private Galaxy v3 and Pulp profiles with Basic or token authentication, per-project source selection and a connection test.
- Collection counts, latest available versions, sync status, Prometheus gauges and Zabbix discovery. The one-time warm-up waits for a monitored source to contain collections.

### Upgrade notes

- Update API and runners together. Existing Galaxy settings work without a profile file. Mount the approved profiles only into the API, install your CA on both services and test the private source before switching. Follow [Private Galaxy and Pulp](docs/GALAXY.md#private-galaxy-and-pulp). Reimport the Zabbix template to enable discovery.

## 1.16.1 - 2026-12-27

### Added

- Managed Galaxy dependency modes, encrypted runner-local bundles, validation of installed dependencies, bounded transient retries and offline launch review.
- Administrative refresh, validation, pinning, rollback and import jobs, one-shot cache warming after outages, scheduled refreshes and runner statistics for Prometheus and Zabbix.

### Fixed

- A refresh no longer discards a working in-memory entry before the replacement is ready.

### Upgrade notes

- Update both API and runners. Keep legacy mode until a dedicated persistent cache volume and a strong APP_SECRET are configured. Follow [Galaxy setup](docs/GALAXY.md) and pre-warm each runner while your approved source is reachable. Legacy memory entries do not migrate.
- Galaxy settings responses now mask the token. Clients preserving credentials should send an empty token and `keepToken: true` with the unchanged URL. Reimport the Zabbix template to add the new metrics.

## 1.16.0 - 2026-12-22

### Added

- Upgrade & recovery shows shared filesystems once, warns at 15% available bytes or inodes and reports the age of the latest backup.
- Prometheus and Zabbix expose host storage samples. The host command previews selected image pairs and protects container references, rollback images and pins.

### Upgrade notes

- The collector is optional. Follow [Host storage](docs/STORAGE.md) to install the timer and mount its output read-only. Reimport the Zabbix template to enable discovery. Image removal always requires manual selection and confirmation.

### Documentation

- Planning milestones from v1.16.0 through v1.20.0 cover storage, template reviews, maintenance readiness, access reviews and operator handover.

## 1.15.0 - 2026-12-21

### Added

- Printable change reports and versioned JSON downloads for staged plans, including requester, change reference, recorded approvals, Git revision, reviewed scope and per-host outcomes.
- Separate validation results and links to retained runs. Reports flag missing run evidence and count each change target once.
- Current project access is checked on every export and successful exports are logged as `change.export`.

### Upgrade notes

- Rebuild both images. No database migration is needed. New plans retain the reference and revision in batch metadata. Older plans depend on retained run evidence for these fields.
- Use only non-sensitive ticket references. Treat exported hostnames and identities as internal data.

## 1.14.0 - 2026-12-21

### Added

- Search for an exact alias in Runs → Host history. Review inventory membership changes, verified recaps and open incident links together. Filter by inventory ID or open a failed host from a staged run.

### Changed

- Staged run is available from the arrow beside Run on task templates and single-step workflows.

### Upgrade notes

- Rebuild the API and runner. Host history reads retained run logs and inventory snapshots. No new polling or data migration is required.

## 1.13.0 - 2026-12-21

### Added

- Optional TCP service checks before and after each Git-backed maintenance batch, with a separate run log and per-host results for each phase.
- A recovery checklist and link to a separately authorized task when a plan stops.

### Security

- Create validation playbooks exclusively within the verified runner workspace using private, unique files.

### Upgrade notes

- Rebuild the API and every runner before selecting service checks. Existing plans retain their original steps. Checks are opt-in and require a Git revision.
- Allow time for three manual starts per batch. A TCP check verifies a local listener only. No remediation runs automatically.

## 1.12.0 - 2026-12-21

### Added

- Project maintenance calendar in Schedules with UTC offsets, alias conflicts, paused batches and warnings for blocked starts.
- Project managers can restrict run starts to windows and exclude local dates. The scheduler records skipped starts and queued requests retain their original cutoff.

### Upgrade notes

- Rebuild the API and all runners before enabling restrictions. Existing projects remain unrestricted. A runner from an older release cannot check the new cutoff immediately before process start.

## 1.11.0 - 2026-12-19

### Added

- Start staged maintenance directly from a task template and inspect batch results in run details.
- Review all batches of a Git-backed plan with an independent approver. Only the requester can advance the plan after a successful batch.

### Changed

- Updated React and React DOM to 19, Tailwind CSS to 4 with its PostCSS plugin, editor and query packages, Go LDAP and crypto dependencies, and runner Python to 3.14.

### Upgrade notes

- Back up PostgreSQL and configuration before upgrading. Direct plans allow a null workflow ID in workflow runs. Rebuild both images and test custom runner dependencies on Python 3.14. For rollback restore the matching database and previous images.

## 1.10.0 - 2026-12-18

### Added

- Administrator preflight with live API and runner versions, disk space, work in progress and upcoming schedules.
- Separate manual evidence for backups, checksum checks and isolated restore rehearsals.
- Release manifest, source archive, upgrade notes and an external verification tool. The recovery drill now uses a second administrator.

### Upgrade notes

Verify the release against the approved merge commit. Back up the database, data, original secrets and images before upgrading the API and runners together. The API creates the recovery_checks table on startup. Older built-in runners can report an unknown version until updated. Recovery records start empty. Follow docs/RECOVERY.md for verification and rollback.

## 1.9.0 - 2026-12-18

### Added

- Staged maintenance for single-task Ansible workflows with a reviewed pilot, follow-up batches and a latest start time.
- Manual continuation after each successful batch. A restart preserves the gate. A repeated request cannot advance it twice.
- Host summaries for completed, failed, skipped and remaining work. Failed or unreachable hosts stop the plan.

### Upgrade notes

Upgrade API and runner together before starting staged work. Existing workflow launches and schedules keep their current behavior. No reboot is added.

## 1.8.0 - 2026-12-18

### Added

- Optional independent approval for Git-backed Ansible templates. Review the commit, inventory, limit, target count, reason and optional change reference.
- One-hour request expiry, decision audit events and access and target checks before dispatch.
- Personal display names in the dashboard greeting and sidebar, editable in Settings.

### Upgrade notes

Upgrade API and runner together. Existing templates retain their current approval settings.
Independent approval blocks automation and requires a second signed-in manager.
The API adds a display name column at startup. Existing usernames remain unchanged.

## 1.7.0 - 2026-12-18

### Added

- Compare host additions, removals and direct group membership changes in saved inventories.
- Require confirmation for newly targeted hosts compared with a previous reviewed launch.

### Upgrade notes

Upgrade the API and runner together. The API adds inventory history tables and
review metadata on startup. History begins with fresh host lookups. Failed,
partial and empty results preserve the last valid comparison.

## 1.6.0 - 2026-12-17

### Added

- Group repeated run failures on Operations, with retained failure links and previous comparable success.
- Acknowledge, assign, annotate and resolve project incidents. Audit operator actions and automatic recoveries.
- Require matching execution context and host coverage for automatic recovery. Keep ambiguous and partial results open.
- Link the next five milestones and fifteen issues in the roadmap.

### Upgrade notes

The API adds incident storage, indexes and run metadata at startup. Existing runs remain available without retroactive incident creation. Incidents follow retention of the latest failed run. Before an upgrade, stop dispatch, let active jobs finish and back up the database, secrets and files together.

## 1.5.0 - 2026-12-17

### Added

- Open Operations by default with personal task shortcuts, failed runs, schedules, queue and runner health.
- Inspect execution tools, Ansible core, temporary disk space and queue reasons. Drain one runner at a time while preserving inventory affinity.
- Export runner preparation, drain and Galaxy cache data through Prometheus, Grafana and Zabbix. Route maintenance and runner audit events to the Wazuh settings category.

### Upgrade notes

Upgrade the API and built-in runner together. The API adds health and drain columns to PostgreSQL. Older built-in runners cannot answer the new health probe. Reimport monitoring templates and use `runner_id` instead of the removed `runner` name label on load metrics. Review any remote agents advertising `default` before resuming dispatch.

## 1.4.0 - 2026-12-17

### Added

- Pin tasks and find recently launched templates across accessible projects without storing previous host selections.
- Browse host results by project and inventory, follow failures to their log lines and see retention gaps.
- Compare two completed runs of the same template by revision, inventory, limit, duration and changed tasks.

### Upgrade notes

The API adds a personal pins table, run indexes and a retention marker. Existing runs remain available. Historical runs without inventory IDs are shown separately.

## 1.3.0 - 2026-12-17

### Added

- Keep logs current for viewers connected before dispatch and enforce run access on cancellation through the queue viewer.
- Preview the next five cron occurrences with timezone offsets and clock changes.
- Choose queue, skip or keep latest per schedule and see the previous run that caused a skip.
- Show a maintenance banner with an optional reason and expected end. Review the queue by project and schedule, and cancel eligible queued runs with an audit reason.

### Upgrade notes

Existing schedules retain server time and queue all occurrences by default. Previous jobs without a schedule ID remain in the queue. The API applies additive PostgreSQL migrations at startup.

## 1.2.0 - 2026-12-17

### Added

- Show queue, Git, Galaxy and playbook timings in live and saved run logs.
- Run Ansible in private workspaces and check out the Git revision selected at launch.
- Cache verified Galaxy installations per runner and project. Check floating versions before reuse and support a one-run refresh.

### Upgrade notes

Drain pending jobs before upgrading the API and runners together. Existing queued jobs may lack the revision or inline inventory needed for an isolated checkout. Save generated files as artifacts and keep infrastructure state outside Git workspaces. A failed requirements installation now stops execution.

## 1.1.0 - 2026-12-17

### Added

- Review Ansible targets before launch and repeat runs with the original inventory and current approval rules.
- Retry failed hosts from a verified recap and optionally include unreachable hosts.
- Correct the repository link label to **Ronny's Ansible UI**.
- Outline proposed milestones for reruns, dependency caching, schedules, daily operations and runner monitoring in the [roadmap](docs/ROADMAP.md).

### Upgrade notes

Upgrade the API and runners together. Older runs lack the saved inventory identity and require manual selection. Existing API clients can still launch without a review.

## 1.0.0 - 2026-12-17

### Added

- Switch maintenance mode from the admin header beside New run. On mobile, use the wrench switch. Changes require confirmation.
- Open Administration → Maintenance for dispatch status, queue counts, storage and retention. Audit exports stay under Monitoring & Logging.
- Verify a first run through HTTPS and WebSockets with demo seeding disabled. Exercise upgrade and rollback using disposable Compose volumes.
- Include project license notices in the API and runner images and the JetBrains Mono license in the web build.

### Upgrade notes

- Back up PostgreSQL, project files and application secrets together. Check the existing maintenance state before resuming the queue.
- Build the API and runner locally from the same tag. Review the license scope and asset notes in docs/RELEASE.md before redistribution.

## 0.9.0 - 2026-12-17

### Added

- Pause runner dispatch across replicas, inspect queue and storage usage and preview retention before saving.
- Record inventory names with run results and link hosts to relevant task output in saved logs.
- Document recovery and provide an isolated Compose restore rehearsal with an encrypted localhost play.
- Preserve temporary inventories for queued and active runs when launching more work.
- Publish a security contact at `/.well-known/security.txt` and clarify private reporting.
- Expand issue forms and the pull request checklist with environment and test details.

### Upgrade notes

- Back up PostgreSQL, data and application secrets before migration. Upgrade all API replicas before using maintenance mode. New jobs can queue during a pause.
- The API adds a run inventory column and a persistent dispatch setting. Older runs can only show recorded arguments.
- Review the product security contact and publish your own site policy at the reverse proxy where needed.

## 0.8.0 - 2026-12-17

### Added

- Create non-interactive service accounts with a named owner, purpose and project.
- Issue personal and service tokens for read-only access or launching saved templates. REST and MCP enforce current project permissions.
- Rotate, expire and revoke scoped tokens. Inspect last use and audit actions by token ID.

### Upgrade notes

- Existing personal tokens keep their original permissions and expiry and appear as Legacy. New tokens require a project and 1–365 day lifetime.

## 0.7.0 - 2026-12-16

### Added

- Choose Private, Internal or Open project visibility. See effective permissions and review migrated projects in Members.
- Preview LDAP group matches, conflicts and role changes. Apply a verified preview or refresh grants during LDAP authentication.

### Changed

- New projects default to Private. Existing projects retain viewer defaults with members or administrator defaults without members. Removing the last member no longer opens a project.
- Scope project reads, run history, insights, MCP and streaming access to capabilities. Global notification administration and legacy host registry reads require a global administrator.

## 0.6.1 - 2026-12-16

### Added

- Import two Grafana dashboards for runs, queues, runner capacity and event delivery. Review stale polls, rejected scrapes and offline runners in Monitoring & Logging.
- Report idle runners with zero load and expose the sample count for mean run duration.

### Upgrade notes

- Prometheus and Zabbix now require a bearer token. Set `METRICS_TOKEN` on the API and configure collectors before upgrading. An empty value disables access to both endpoints.

## 0.6.0 - 2026-12-16

### Added

- Monitor runner capacity, queue age, run duration, overdue schedules and log delivery errors in Administration and Prometheus. Check database readiness at `/readyz`.
- Import the Zabbix 7.0 HTTP template with runner discovery and configurable alerts. Enable the protected JSON endpoint from Administration.
- Forward selected audit events to container output or syslog with Wazuh rules, a syslog decoder, samples and a test action.

### Changed

- Run database tests in an isolated PostgreSQL 16 cluster on the CI runner to avoid Docker Hub authentication failures.

### Upgrade notes

- Set `SYSLOG_DESTINATIONS` and `LOG_HTTP_DESTINATIONS` on the API before upgrading existing exporters. Empty lists block log forwarding. HTTP collectors require HTTPS and their tokens are write-only.
- Configure `METRICS_TOKEN` before enabling Zabbix. Prometheus clients must send that bearer token once configured.

## 0.5.1 - 2026-12-16

### Added

- Review MFA coverage, stale accounts, unrestricted projects and expiring tokens in Administration → Security.
- Configure session duration, browser trust and login throttling. Generate and revoke single-use authenticator recovery codes.
- Filter audit events and CSV exports by actor, project, time, event and result. Trace related events with correlation IDs.

### Changed

- Sensitive changes require recent browser verification. Personal API tokens cannot perform these changes.
- Limit non-admin activity feeds to the signed-in user and redact sensitive event details before storage and export.

## 0.5.0 - 2026-12-16

### Added

- Open a username to inspect project access, token metadata, security and recent activity. Record the last successful login and provider from this upgrade onward.
- Edit local profiles, require a password change or suspend an account across login providers. Protect the last administrator and reject stale edits.
- List active sessions and trusted browsers in My account. End one session, forget one browser and its linked sessions, or revoke all browser trust for an account.
- Audit browser revocation and session termination. Record browser family, OS and connection IP for new sign-ins.

### Changed

- Label account confirmations with the selected action, including suspension, reactivation and browser revocation.
- Separate My account from Administration. Keep personal preferences, two-factor setup and tokens at `/settings`.
- Group administrative settings by purpose and add user search, role and second-factor filters, and sorting.
- Link the roadmap to GitHub milestones and acceptance criteria through v1.0.0.

### Dependencies

- Migrate to lucide-react 1.91.0 and replace the removed GitHub brand icon in the empty repository view.
- Update OAuth2, OIDC, SAML and PTY. Raise the Go minimum to 1.26.
- Upgrade CodeMirror and xterm 6 with matching fit, web link and WebGL add-ons.
- Build with Go 1.27 and Node 26, run the API on Alpine 3.25 and group weekly dependency proposals.

## 0.4.1 - 2026-12-16

### Added

- Switch authenticator apps in Settings by verifying both apps. The old app remains active until confirmation. A successful switch invalidates all sessions and trusted browsers for that account.

### Fixed

- Remove stray text above the username field on the sign-in page.

## 0.4.0 - 2026-12-16

### Changed

- Require two-factor sign-in by default, including LDAP and SSO. Existing browser sessions expire on upgrade. Only admins can relax this policy.
- Offer 30 days of browser trust after verification and a control to revoke it.
- Edit recurring and one-time schedules in place, including the target and active state.
- Remove the standalone Hosts page while keeping inventory and limit selection.

## 0.3.1 - 2026-12-16

### Changed

- Soften Roethof buttons, links and navigation with copper tones. Add the motto to the sign-in screen and dashboard, with the toolbox fox on the dashboard.

## 0.3.0 - 2026-12-16

### Added

- Introduce Roethof as the default theme with pixel icons, an illustrated login and dashboard, and a Classic option for the previous design.
- Follow the system colour scheme by default and preserve existing light or dark preferences. Add a mobile shortcut to Settings.

## 0.2.3 - 2026-12-15

### Added

- Link to the live demo and GitHub Releases at the top of the README.

## 0.2.2 - 2026-12-15

### Added

- Publish a GitHub Release and matching tag after each stable release merges into `master`. Release notes come from the matching changelog section.
- Publish earlier releases from v0.1.0 through v0.2.1 at their original merge commits.

## 0.2.1 - 2026-12-15

### Fixed

- Show the release version in Settings, the demo, runner registration, MCP and metrics.
- Link to the GitHub repository below Feature flags in Settings.

## 0.2.0 - 2026-12-15

### Fixed

- Preserve the full working directory for nested Git projects and inventory previews on Go 1.25.

### Security

- Pass commit messages through standard input and author details through Git environment variables.
- Stage Git file names through standard input. Use checked IP addresses for
  secret requests and verify the original server name with TLS 1.2 or newer.

- Confined project edits, archive extraction, inventory previews and artifact
  reads to rooted directories. Added validation for Git remotes, references
  and checkout directories.
- Pass infrastructure arguments separately from shell scripts. Require an
  operator-approved executable for custom applications.
- Require verified HTTPS for secret servers, validate destinations on connect,
  reject redirects and require new credentials when switching destinations.
- Return a generic error when a demo request fails.

### Removed

- Removed built-in RADIUS and TACACS+ login and their deployment settings.
  Check the [upgrade instructions](README.md#upgrade-checks-for-authentication-and-runners)
  before replacing containers.

## 0.1.2 - 2026-12-15

### Security

- Updated `github.com/Azure/go-ntlmssp` from 0.1.0 to 0.1.1 and
  `postcss-selector-parser` from 6.1.2 to 6.1.6. Rebuild the application
  images to pick up the updated dependencies. No configuration changes are required.

## 0.1.1 - 2026-12-15

### Security

- Updated Go JOSE to 4.1.6 and goxmldsig to 1.6.0 for the authentication dependencies.
- Upgraded React Router to 7.18.7, removing the separate `@remix-run/router`
  dependency. Updated Vite to 7.3.8, PostCSS to 8.5.35, Browserslist to
  4.29.6 and source-map-js to 1.3.0.
- Rebuild the API and runner images before deploying. No database or
  configuration changes are required.

## 0.1.0 - 2026-12-15

### Security

- Updated `github.com/jackc/pgx/v5` from 5.6.0 to 5.13.0 and
  `golang.org/x/crypto` from 0.48.0 to 0.55.0 to address nine critical
  dependency alerts. Rebuild and replace the API and runner images.

### Fixed

- The Pages demo now deploys from the repository’s default branch, `master`.

- Inventory previews can list hosts when separate group or host variables
  are encrypted with Ansible Vault.

- When no inventory is selected, the Limit picker searches eligible file
  and static inventories even if the project has no `inventory.ini`.

- Run logs now catch up when live output stalls and load the complete log
  automatically when a run ends, including during Galaxy installations.

### Added

- Bug and feature forms, a pull request template and CI for Go, Ansible playbooks and the frontend.

- Weekly Dependabot checks and a CodeQL workflow for Go, the frontend and GitHub Actions.
- A [local hook and CI check](CONTRIBUTING.md#prepare-a-commit) for README and changelog changes in every commit.

- [Search and select multiple inventory hosts](docs/INVENTORIES.md) in **Limit** for new runs,
  template defaults and launch prompts. Manual Ansible patterns remain available.

- Docker health checks for the API and runners. Compose waits for the built-in runner and PostgreSQL before starting the API.

- Optional Compose configuration for two tagged runners and a [setup guide](docs/RUNNERS.md).

### Changed

- Daily work and Dependabot version updates target `develop`. Stable releases reach `master` through a versioned pull request.

- Templates opens on Tasks. Choose Build, Deploy or All to switch the list.

- Updated Go imports and the Helm project link to `github.com/rroethof/ansible-ui`.
- Changed screenshot and SSO verification scripts to locate the repository relative to the script.
- Updated the local installation guide and documented the scope of GPLv3 for original contributions.

### Removed

- Removed the Russian translation and language selector. The interface now uses English.
