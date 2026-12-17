# Running jobs on more than one runner

A runner is the machine or container that executes a job. Two common setups are:

- **More capacity.** Give two runners the same tag, such as `lab`, to share independent jobs. Each runner has its own checkout. They still share CPU and memory when hosted on one laptop.
- **Different networks.** Place a runner inside each site and give it a site tag. Set the site tag on the inventory so the job runs where its hosts are reachable. A tag selects a destination. It does not grant or restrict user permissions.

## Try two workers on the laptop

The [optional Compose file](../deploy/docker-compose.runners.yml) adds `lab-a` and
`lab-b` alongside the built-in runner. Both have one job slot, use the same
runner image and keep separate workspaces. The API restarts when the token
changes. Wait for running jobs to finish before enabling the overlay.

From the repository root, use the existing laptop installation's private
`.env.local` file. Keep its original database password and application key.
For a fresh installation use the [README](../README.md) to create the settings
and build the images first. Copy your private settings to `.env.local` only if
that file does not exist. Keep it out of Git.

```bash
test -s .env.local && chmod 600 .env.local
# Add a registration token once, without printing it.
if test -s .env.local && ! grep -q '^RUNNER_TOKEN=' .env.local; then
  printf '\nRUNNER_TOKEN=%s\n' "$(openssl rand -hex 32)" >> .env.local
fi

pool() {
  docker compose --env-file .env.local -p aui-localtest \
    -f deploy/docker-compose.yml -f deploy/docker-compose.runners.yml "$@"
}
pool up -d
pool ps
pool logs --tail 10 lab-a lab-b
```

Look for `registered with control plane` in both logs. Open **Runners** and
verify the built-in runner and both lab workers are online. Use the same
Compose files for future updates. To pause the extra workers, run
`pool stop lab-a lab-b`. Resume with `pool start lab-a lab-b`.

## Route a job

1. Connect a Git repository and create a project from it. The local demo
   and other directory-only projects can run only on the built-in runner.
2. Open a template for that project and set **Runner** to `lab`. Leave
   **Runner tag (affinity)** empty on the inventory unless it should override
   the template. An empty selection uses the `default` pool. Local projects stay on the configured built-in runner.
3. Launch two independent jobs with overlapping durations. Make sure template
   limits allow them to overlap. Check the activity on **Runners**.
4. A third job waits if both slots are busy. The dispatcher selects an online
   matching worker with the fewest active jobs. Jobs also stay queued when
   no matching worker is online. Check the spelling and case of the tag.

The [host preview](INVENTORIES.md) uses the built-in runner. For a tagged
job, check that the execution runner can resolve the same inventory and
reach the selected hosts.

## Running on another host

| Setting | Meaning |
| --- | --- |
| `API_URL` | API base URL reachable from the worker, without the `/api` suffix. |
| `RUNNER_ADVERTISE_URL` | Unique WebSocket base URL reachable from the API, without `/v1/exec`. The API also uses HTTP on this address for Git sync. |
| `RUNNER_NAME` | A recognizable name for the Runners page. |
| `RUNNER_TAGS` | Comma-separated tags, for example `lab,amsterdam`. Only share `default` with agents trusted to run untagged Git jobs. |
| `RUNNER_CONCURRENCY` | Concurrent job limit per tagged runner. Zero means unlimited. |
| `RUNNER_TOKEN` | Shared registration and heartbeat secret on the API and workers. |

The worker contacts the API every 15 seconds. After about 45 seconds without
a heartbeat, it is considered offline. Registration alone does not prove that
the API can connect back. Check both directions and ensure the worker can reach
Git and the target hosts. A job already running on a failed worker does not
automatically move to another worker.

Use trusted workers and repositories. Registration is open if the API token is
empty. The token covers registration and heartbeats only. Keep worker endpoints
private and use a protected network between hosts. Do not publish port 8081
to the internet. Use unique addresses instead of scaling a single service with
a shared advertised URL, because the registry identifies runners by URL.

## Rolling maintenance

In **Runners**, check the tag, active count and Ansible version on the replacement first. Select **Drain** as an administrator. The database excludes this runner when claiming new jobs. Already claimed jobs continue. Wait for zero active jobs before stopping it. Drain state survives registration at the same URL. Verify health after replacement, then **Resume** to accept waiting work.

An inventory tag wins over a template tag. Git work can move to another matching online runner with capacity. Directory-only work stays local. A single-runner installation queues work while drained. The built-in runner also serves Git sync and target previews. Drain covers job dispatch only. Use global maintenance and block traffic before stopping that service for a full upgrade.

Run `VERIFY_RUNNERS=1 python3 deploy/stable-test.py v1.5.0` after building both images. This isolated test uses a throwaway Git repository and a second runner. It checks affinity, in-flight work, fallback and metric recovery.
