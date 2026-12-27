# Running through a Galaxy outage

Use **Settings → System → Galaxy**. Leave existing installations in legacy mode until every target runner has been updated and warmed. An empty cache cannot recover collections from an unavailable server.

## Rollout

1. Back up the database, project files, APP_SECRET and volumes. Update API and runners together. For a custom deployment give each runner a private persistent volume mounted at `/var/lib/aui-galaxy` and set `GALAXY_CACHE_DIR` to that path. The directory must be writable by UID 10001, mode 0700. Never share it between runner processes or mount it into the API.
2. Set a strong, persistent APP_SECRET. Use trusted runner connections and separate pools for mutually untrusted projects. The runner executes arbitrary project code with its own Unix identity. Encrypted bundles detect modification, but a job with that identity can still delete files or consume disk space.
3. Choose your approved source. For Galaxy NG enter its HTTPS **repository API base** supplied by the administrator, for example `https://hub.example.org/api/galaxy/content/approved/`. Install the CA in all runners. Use a read-only token. Leave the URL empty only for public Galaxy. Changing URL clears the saved token unless you enter a replacement. No alternative package provider is configured.
4. Choose **Prefer cache** in the project overrides and save. Managed modes reject custom Galaxy flags and repository Galaxy configuration. Keep projects with unsupported source or signature policies in legacy mode until their policies are supported. Never disable verification to enable caching.
5. Under **Dependency management**, select the project, enter a unique runner tag and queue **Refresh**. Follow the run link. This installs dependencies without starting a playbook. Repeat on each eligible runner. The lab overlay has individual `lab-a` and `lab-b` tags. Local projects use the built-in runner.
6. Queue **Validate** on each runner. Compare the version list with your approved versions. Test the offline checkbox on a harmless playbook before moving production schedules. Set **Prefer cache** as the global default when ready.

## Policy and lifecycle

| Mode | Normal run |
|---|---|
| Legacy | Existing per-process cache and resolution rules. Restarting clears it. |
| Online | Install and verify a fresh set. An explicit pin protects an existing set. |
| Prefer cache | Restore a matching verified generation without upstream discovery. On a miss, install and validate. |
| Offline | Only restore a matching generation. Missing or invalid data fails before playbook execution. |

Global offline takes precedence. The run dialog can require offline use, never relax it. Offline applies to dependency preparation. Project Git synchronization, inventory and the playbook itself can still require network access. The scheduler filters out runners without managed-cache support. It does not guarantee a cache hit on a given member of a pool. Use unique tags or warm all members.

Enter `@warm` instead of a cron expression for a one-time default-pool warm-up in prefer-cache mode. It checks the local set first, retries in subsequent 15-minute slots on failure and clears its schedule after success. No playbook runs. Clear the schedule to stop future attempts.

An optional five-field UTC cron expression in project settings schedules refresh in the default pool. Save to activate, clear to disable. The elected scheduler claims a due minute once. Paused dispatch and normal queue limits still apply. Explicit refresh failure is reported as failure and leaves the previous generation available. The runner retries recognized transient CLI failures twice with exponential delays and jitter, observes numeric Retry-After when present and stops retrying on longer waits. A failed series opens a one-minute cooldown for that source. Authentication and verification failures never trigger a source switch.

## Validation and recovery

The key binds the project, repository, runtime, configuration, source, credential and exact requirement file contents. A changed input needs a new warm-up. Floating Git branches are resolved to commits at install time. Prefer-cache retains that revision until refresh. Use explicit versions for reproducible changes. Use named mappings for collections and roles, including SSH Git roles with explicit branches. The runner checks installed versions, declared dependencies, collection file checksums and role installation metadata. Bundles use authenticated encryption derived from APP_SECRET and the project ID. Each run restores private working files. The existing capture ceiling is 64 MiB and 25,000 files per set.

Pinning blocks refresh and replacement. Unpin before rollback. Rollback uses the previous authenticated generation of the same key. Preview reports retained data and never removes anything. Monitor volume usage separately. There is no automatic disk cache pruning.

For disconnected transfer, copy the complete `<set>.bundle` from a trusted warmed runner to `<set>.bundle.import` in the destination volume with UID 10001 and mode 0600. Use the same application secret, project, source, requirements and runtime. Queue **Import** and then **Validate**. An arbitrary collection archive is not a trusted runner bundle. Never import an unknown signing key or upload a token in a log.

## Operations

The admin endpoint `POST /api/settings/galaxy/tasks` accepts `projectId`, optional `runnerTag` and `action` (refresh, validate, pin, unpin, preview, rollback or import). It returns a run ID. Settings responses mask the token and expose `tokenSet`. Send `keepToken: true` with an empty token to preserve it on the same server. Use `policy.mode`, `policy.projects` and `policy.schedules` for configuration.

Review task requests and dispatch events in the audit log and results in run history. The Runners view, protected Prometheus metrics (`ansibleui_galaxy_*`) and Zabbix runner discovery expose bytes, local restores, failed installations and retries. Reimport the template for new items. Counters reset on runner restart. A successful cache hit says nothing about current upstream availability.

Run `VERIFY_RESILIENCE=1 python3 -B deploy/stable-test.py <tag>` with built images and websockets 15 for the disposable CLI fixture. It never needs a live Galaxy service.

## Private Galaxy and Pulp

The API reads up to 16 named, operator-approved sources from `GALAXY_SERVERS_FILE`. Mount this JSON file read-only into the API, never into runners or project directories. Limit access to the API service account. Replace the illustrative credentials below through your secret provisioning workflow.

```json
{
  "community": {
    "url": "https://hub.example.org/pulp_ansible/galaxy/community/",
    "username": "aui-reader",
    "password": "<read-only password>",
    "monitor": true
  },
  "internal": {
    "url": "https://hub.example.org/pulp_ansible/galaxy/internal/",
    "token": "<read-only token>"
  }
}
```

Use Basic authentication only if the server accepts it. Omit both credentials for anonymous access. Use an HTTPS base ending in a slash on port 443 or 8443. The probe expects `api/` discovery and `api/v3/collections/`. It never follows redirects. Only the API reads the profiles file. The selected credentials travel in the encrypted dispatch envelope and are passed to the runner for installation. Use a protected network or authenticated encrypted transport between API and runner. Never grant the reader publication or sync privileges.

Example Compose override for a private CA. Build `trust.pem` from the standard public roots plus your internal CA certificate. Keep all private keys off the application containers.

```yaml
services:
  api:
    environment:
      GALAXY_SERVERS_FILE: /run/aui-galaxy/servers.json
      SSL_CERT_FILE: /run/trust.pem
    volumes:
      - ./galaxy:/run/aui-galaxy:ro
      - ./trust.pem:/run/trust.pem:ro
  runner:
    environment:
      SSL_CERT_FILE: /run/trust.pem
    volumes:
      - ./trust.pem:/run/trust.pem:ro
```

1. Configure a Pulp collection remote with TLS validation, immediate download, transitive dependencies and a limited requirements list. Associate it with a private repository and publish a distribution at the configured base path. Use a separate distribution for internal content.
2. Open **Settings → System → Galaxy**. Test each profile. The API checks discovery and authenticated index access and displays the first 100 collections with their highest versions. A reachable empty index still needs a sync.
3. Choose a managed dependency mode and default profile. Under **Dependency management** select a project and optionally override the source. Save settings. Each project uses exactly one source. There is no implicit fallback. Switching source or credentials requires a new cache warm-up.
4. Use **Refresh** and **Validate** on each runner. The connection test runs from the API, whereas installation runs from the runner. A scheduled `@warm` waits for a successful nonempty index when monitoring is enabled.

With `monitor: true` the API checks the source every five minutes independently of job execution. For disconnected installations turn monitoring off. To supply sync evidence, atomically publish `/run/aui-galaxy/<profile>.json`, for example `{"state":"completed","success":1798358400}` with the last successful sync time in Unix seconds. A missing timestamp means no success has been reported. Collection metadata alone cannot verify local artifact availability.

Run `VERIFY_PULP=1 python3 -B deploy/stable-test.py <tag>` with built images to test authentication, TLS, a project override and installation of a locally built collection against the disposable fixture.

## Seed an empty Pulp mirror during a Galaxy outage

The optional host helper targets the Pulp 3.123.2 all-in-one Docker image with
pulp_ansible 0.30.4. It uses plugin internals. Retest before upgrading Pulp.
Only the host operator needs Docker access. Do not mount the Docker socket in
Ansible UI. Keep the runner pointed at Pulp. Projects never supply download URLs.

The helper reads /opt/ansible-ui/galaxy/community.json from the host sync job.
Only a failed sync with zero content and a fresh HTTP 500, 502, 503 or 504
from the public Galaxy API enables automatic import. TLS, DNS and authentication
errors stop the automatic path. Keep the original non-mirroring Galaxy sync
enabled and serialize imports with that job. A populated mirror is left alone.

1. Back up the database, Pulp storage and settings. Review deploy/pulp-lock.json.
   Each entry pins an ansible-collections repository, commit, version and SHA-256
   of its codeload archive. These are source builds, not signed Galaxy artifacts.
   Review changes to the lock like executable code. A changed archive fails closed.
2. Install pulp-fallback.py, pulp-build.py, pulp-import.py and pulp-lock.json from
   deploy together in /usr/local/lib/ansible-ui, root owned, mode 0644. The build
   runs in a locally available runner image without networking. Run a dry run first.

       python3 -IB /usr/local/lib/ansible-ui/pulp-fallback.py --image ansible-ui/runner:v1.16.3

3. For automatic operation add the following drop-in to the host sync service.
   Use systemctl daemon-reload. The service must be able to write the state
   directory. Allow time for Pulp validation and avoid concurrent writers.

       [Service]
       TimeoutStartSec=45min
       ExecStartPost=/usr/bin/python3 -IB /usr/local/lib/ansible-ui/pulp-fallback.py --image ansible-ui/runner:v1.16.3 --publish

4. For manual import stop the timer and wait until sync completes. Append
   --offline /path/to/archives to the dry run, then repeat with --publish.
   Supply one REPO.tgz per pin, for example community.general.tgz, from
   https://codeload.github.com/ansible-collections/REPO/tar.gz/COMMIT.
   Manual mode skips the live HTTP test. The digest and empty-mirror rules still apply.
   Restart the timer. Remove the drop-in and reload systemd to disable fallback.

The builder checks declared dependencies and installs the entire set offline.
Pulp imports into a separate aui-bootstrap repository with no distribution.
A single new community version exposes the complete set. If an import fails,
inspect the task in Pulp before retrying. Never distribute the staging repository.
Do not reuse its name for other content. Restoring the previous repository
version removes the publication. Restore the matching Pulp backup for full rollback.

Settings shows the last bootstrap separately from upstream success. Alert on
ansibleui_galaxy_sync_failed or ansibleui_galaxy_mirror_stale (no successful
upstream sync yet or older than 48 hours). The fallback timestamp gauge is zero
after a subsequent successful upstream sync. Confirm the new index from the
runner and validate the dependency cache before scheduling playbooks.
