# Architecture

Ansible UI consists of a Go API with an embedded React frontend, a runner
and PostgreSQL. The browser connects to the API over HTTP and WebSocket.
The runner executes playbooks and streams terminal output back through the API.

## Deployment shape

The API serves the compiled frontend, REST endpoints and WebSocket connections
on one port. The local startup script and Docker Compose are separate options.

- **Docker**: three independent `docker run` containers (`deploy/docker-run.sh`) — postgres,
  runner, api — on one network, sharing a named volume for `/data`.
- **Kubernetes**: a Helm chart (`deploy/helm/ansible-ui`) runs api + runner as **one pod**,
  the runner as a **sidecar**, sharing an emptyDir/PVC at `/data`; api reaches the runner at
  `localhost:8081`. Postgres is bundled (toggle) or external.

## Services

### web (embedded in the api)
The single-page app is built by the api image's node stage and embedded into the Go binary.
The api serves static assets (hashed, cached immutably) and falls back to `index.html` for
client-side routes. Auth never guards static paths — only `/api` and `/ws`.

### api (Go)
The control plane and the only service the browser talks to.

- **REST** for projects, inventories, templates and runs (Go 1.22 `net/http.ServeMux`).
- **Persistence** in Postgres via `pgx` (schema applied idempotently at boot).
- **Seeding**: the demo Ansible project is embedded in the binary (`go:embed`) and
  materialised into the shared data volume on first boot, along with a default inventory
  and starter templates.
- **Run manager**: on launch it resolves the working directory, inventory and environment,
  persists a `pending` run, then dials the runner. It relays the runner's byte stream to:
  - every subscribed browser (live, via `/ws/runs/{id}`), and
  - an in-memory buffer that is persisted to Postgres when the run finishes (for replay).
- **Event bus**: a fan-out hub publishes run lifecycle events to `/ws/events`, which the
  SPA uses to update lists and the dashboard live.
- **Recap parsing**: the stored output's `PLAY RECAP` is parsed (ANSI-stripped) into
  ok/changed/failed/… counts.

### runner (Go + ansible-core)
The execution sandbox — the only component with Ansible installed.

- Exposes `GET /v1/exec` (WebSocket). The api sends an `ExecSpec`; the runner builds the
  `ansible-playbook` argument list (as a slice — never a shell string) and starts it inside
  a **pseudo-terminal** (`creack/pty`) with `TERM=xterm-256color` and forced colour.
- Streams raw PTY bytes back as base64 frames; relays `resize` and `cancel` control frames.
- Cancellation signals the process group (`SIGINT → SIGTERM → SIGKILL`). Because the PTY
  layer calls `setsid`, the child is its own session/process-group leader, so the whole
  tree of Ansible workers is signalled via the negative PID.

### Inventory previews

The [Limit picker](../web/src/components/LimitField.tsx) requests host lists
when opened. With no fixed inventory or limit, the form can issue a separate
request for each eligible file or static inventory. The UI keeps each list
under its source ID. Selecting a host sets the inventory ID and the limit
together. The run request still carries a single inventory and one limit string.

The [API resolver](../internal/api/inventory_resolve.go) sends an inventory
specification to the built-in runner at `POST /v1/inventory/list`. It reads
the current workspace without switching branches. The runner executes
`ansible-inventory -i <source> --list`. The API ignores `_meta`, sorts the
groups and returns a sorted list of distinct inventory hostnames. The public
response excludes host variables. A group can contain child groups.

The [runner](../internal/runner/inventory.go) sets two environment variables
only for the inventory listing subprocess:

- `ANSIBLE_VARS_ENABLED=` clears the enabled variable plugins, including
  the default loader for `group_vars` and `host_vars`.
- `ANSIBLE_RUN_VARS_PLUGINS=demand` prevents eager loading at inventory startup.

This also applies to host discovery when enabling a monitor. Playbook
execution, fact gathering and ping use separate subprocesses. No Vault
credential is added to the listing request. The runner can still return
a Vault error if resolving the source requires decryption.

For the regression test, install `ansible-inventory` and run
`go test -v ./internal/runner -run '^TestInventoryPreviewSkipsVaultVariables$'`.
The test skips when the executable is missing. It checks that a nested YAML
inventory returns two hosts without loading adjacent variable files.

### postgres
Stores projects, inventories, templates, and runs (including the full captured output as
`bytea` for replay).

## The live-terminal data path

```
ansible-playbook (PTY)
   │ raw bytes (ANSI, CR/LF, cursor moves)
   ▼
runner  ── base64 "stdout" frames over WS ──▶  api
                                                │  ├─▶ append to in-memory run buffer ─▶ Postgres (on finish)
                                                │  └─▶ fan-out to each browser subscriber
                                                ▼
                                      /ws/runs/{id} (binary frames)
                                                │
                                                ▼
                                       xterm.js  term.write(bytes)
```

- **Late join**: opening a run that is already in progress sends the buffered-so-far bytes
  first (a snapshot), then live frames — so you never miss output.
- **Finished run**: opening a completed run replays the stored output instantly, then ends.
- **Resize**: xterm's `FitAddon` + a `ResizeObserver` send `{type:"resize",cols,rows}` up
  the same socket; the api forwards it to the runner, which resizes the PTY.

## Why split api and runner?

- **Isolation**: only the runner mounts Ansible and executes playbooks. The api stays a
  small, stateless-ish gateway.
- **Version control**: the Ansible version is pinned in the runner image, independent of
  the host — guaranteeing compatibility on any host OS (the demo runs on a RHEL 7 host
  with no Python 3, Node or Go installed; everything lives in containers).
- **Scalability**: the runner is the natural unit to scale or sandbox per-tenant.

## Data & volumes

- `ansible_data` (shared by api + runner at `/data`): `projects/<slug>/…` working trees and
  per-run materialised inventories under `runs/<id>/`.
- `ansible_pg`: PostgreSQL data for the local startup script. Compose uses the volume keys `data` and `pgdata`.

The API and runner use UID and GID 10001. They share write access to
the project volume. Before upgrading an older installation, back up the
volume and verify its ownership and permissions for this account.

## Security notes

- The runner passes arguments to Ansible directly. Only run trusted playbooks.
- Use the first-run setup to create an administrator. Review project permissions
  before granting access to a runner or stored credentials.
- The demo credentials are examples. Keep real secrets outside project files.

## Backup, retention & export

For the local Docker installation, pause writes and let active runs finish.
Use a private backup directory outside the checkout. The following commands
create a database dump and a copy of the shared data volume.

```sh
umask 077
docker exec ansible-ui-postgres pg_dump -U ansible -d ansible_ui -Fc > ansible_ui.dump
docker run --rm -v ansible_data:/data:ro alpine tar czf - -C /data . > ansible_data.tgz
```

Keep a separate recovery copy of `APP_SECRET`. Restoring the database without
the matching key leaves encrypted credentials unreadable.

**Retention (Settings → Retention & export, admin):** `runsDays` / `auditDays` auto-delete
finished runs / audit events older than N days (0 = keep forever). A sweep runs on save, on
boot, and hourly; deleting a run also drops its on-disk artifacts. Active/queued runs are never
swept. Stored as `app_settings` (`retention.runs_days` / `retention.audit_days`).

**Export (compliance):** `GET /api/audit/export` and `GET /api/runs/export` (admin) stream the
full audit log / run history as CSV.
