# Monitoring and logging

Open **Administration → Monitoring & Logging** at `/admin/logging`. Only administrators
can change collection and delivery. A recent browser verification is required to
save settings or send a test. Test collection queries PostgreSQL locally. The poll
times show actual requests served by this API instance. They reset at restart.

## Upgrade and configuration

Pass these environment variables to the **API**. The supplied Compose file
reads them from the deployment environment. Recreate the API after changing them.
Existing custom Compose files also need the corresponding environment entries.

| Variable | Purpose |
| --- | --- |
| `METRICS_TOKEN` | Long random bearer secret shared by Prometheus and Zabbix. Store it outside Git. |
| `SYSLOG_DESTINATIONS` | Comma-separated exact `host:port` values for run syslog and Wazuh syslog. |
| `LOG_HTTP_DESTINATIONS` | Comma-separated exact HTTPS collector URLs without credentials, query or fragment. Redirects are blocked. |

**Before upgrading existing log exporters**, allow their destinations. Empty
lists block forwarding, including previously saved destinations. Saving a different
HTTP URL or disabling HTTP clears its old token. With the same URL leave the field
blank to keep the current token. Limit access to the settings database and backups.
Allow only trusted destinations and restrict outgoing connections at the network layer.

## Zabbix 7.0

1. Set `METRICS_TOKEN` and pass it to the API. Use HTTPS with a trusted certificate
   and allow only the monitoring server or proxy to reach the metrics endpoints.
   Update any existing Prometheus client at the same time.
2. Enable **Zabbix by HTTP** and save monitoring. Download
   [zabbix.yaml](../web/public/monitoring/zabbix.yaml) and import it under
   **Data collection → Templates**. The template uses the Templates/Applications group.
3. Link **Ansible UI by HTTP** to a host. Set host macro `{$AUI.URL}` to the base URL
   without a trailing slash. Set `{$AUI.TOKEN}` as secret text containing only the token.
4. Check **Latest data** for the database and version, then allow two or three
   one-minute polls for runner discovery. Verify the last poll in Administration.
   Stop a disposable test runner to check the offline trigger. The built-in runner
   is probed every ten seconds by the leader. A sample expires after 45 seconds.

The [dependent items](https://www.zabbix.com/documentation/7.0/en/manual/config/items/itemtypes/dependent_items)
and runner discovery share one HTTP master item at `/metrics/zabbix`. The raw
snapshot has no history. Capacity 0 means unlimited and utilization reports 0.
Adjust `{$AUI.QUEUE.SEC}` (300 seconds), `{$AUI.FAILURES}` (3 in the last hour),
`{$AUI.CAPACITY}` (90 percent for five minutes) and `{$AUI.NODATA}` (5m).
The template also checks version changes, offline runners, database state, overdue
schedules and local log delivery failures. HTTP 401 means missing or invalid token.
HTTP 404 with a valid token means Zabbix collection is disabled.

## Wazuh

Select the event categories and one output. Wazuh is off by default. Only the
integration name, time, actor, event, category, result, project ID and correlation
ID are exported. Correlate with local Audit for details. Usernames are personal
data. Restrict log access and configure retention on the receiver.

- **Container output** emits one JSON line per event. Route only the JSON payload
  with `integration=ansible-ui` through your log driver or collector to an
  agent-readable file. Strip Docker wrappers. Do not mount the Docker socket
  in the application. For example, configure the Wazuh agent as follows.

```xml
<localfile>
  <location>/var/log/ansible-ui/events.jsonl</location>
  <log_format>json</log_format>
</localfile>
```

- **Syslog** uses the saved, enabled run syslog endpoint. Configure and save it
  first. This also sends the existing human-readable run summaries. These include
  run names and are separate from the filtered JSON audit stream. Prefer container
  output if you only want selected events. TCP and UDP are plaintext. Use a local
  relay with encrypted forwarding across networks. Select TCP for newline framing.

On the manager, check for conflicting rule IDs 110600–110618. Copy
[wazuh.xml](../web/public/monitoring/wazuh.xml) to
`/var/ossec/etc/rules/ansible_ui.xml`. For syslog also copy
[decoder.xml](../web/public/monitoring/decoder.xml) to
`/var/ossec/etc/decoders/ansible_ui.xml`. Preserve local file ownership conventions.
Run `/var/ossec/bin/wazuh-logtest < samples.jsonl` using the
[sample events](../web/public/monitoring/samples.jsonl) before restarting the manager.
The first sample should match 110601 and the failed run should match 110609.
Send **Test Wazuh** from the UI and verify rule 110611 at the receiver.
Test saved syslog sends a synthetic event even when Wazuh forwarding is off.

Local write success cannot confirm remote ingestion. At most 32 automatic Wazuh
writes run concurrently per API instance. Excess messages are dropped and counted.
There is no persistent queue or automatic retry. Keep local audit retention enabled
for investigation. Use a durable relay when forwarding must survive outages.

## Prometheus and health

`/api/health` checks process liveness. `/readyz` returns 503 when PostgreSQL
does not respond within two seconds. Runner availability is separate so operators
can still administer a system without runners.

Both metrics endpoints require a bearer token, even with an active browser session.
An empty token denies all scrapes. Before upgrading, generate a random secret
(for example with `openssl rand -hex 32`), set `METRICS_TOKEN` in the protected
API environment, update both collectors and recreate the API. Keep the token out
of URLs, dashboard JSON and Git. Rotate it by repeating these steps. See [scrape configuration](../web/public/monitoring/prometheus.yml)
and [alerts](../web/public/monitoring/alerts.yml). Replace the example hostname and
mount a read-only token file. Test with `promtool check config prometheus.yml`.

Run counts describe retained history and can decrease after cleanup. Duration and
failures cover finished runs in the last hour. Queue age starts at run creation.
Overdue counts active schedules more than one minute late, not historical skips.
Runner labels scale with registered runners. No labels include run IDs, usernames
or playbooks. Delivery failures count local log errors and drops since startup.
Monitor each replica independently for scrape times and errors.

## Grafana dashboards

1. Configure the [Prometheus scrape job](https://prometheus.io/docs/prometheus/latest/configuration/configuration/)
   using the supplied example and a token file readable only by the collector.
   Check that the job named `ansible-ui` reports UP. Use a separate target for each replica.
2. In Grafana, [import a dashboard](https://grafana.com/docs/grafana/latest/dashboards/build-dashboards/import-dashboards/)
   from **Dashboards → New → Import**. Upload [Runs and queues](../web/public/monitoring/grafana-runs.json)
   and then [Runners and delivery](../web/public/monitoring/grafana-runners.json).
   Select your Prometheus data source for each import. Grafana never needs the API token.
3. Choose a time range. Both dashboards default to six hours. Failures and mean
   duration use a rolling hour at each point. No duration samples produce a gap.
   Offline runners report zero connectivity. Missing series produce gaps.
   Zero capacity means unlimited slots. Delivery errors show a five-minute increase.

## Troubleshooting

Open **Administration → Monitoring & Logging → Diagnostics**. The five-minute
warning assumes frequent collection. Local timestamps reset when the API restarts.

| Symptom | Check |
| --- | --- |
| HTTP 401 | Compare the API secret with the collector configuration privately. Forward exactly one Authorization header through the proxy. The rejection timestamp covers both endpoints. |
| HTTP 404 with valid credentials | Enable the corresponding integration and verify the proxy path. |
| No scrape or no graph | Check Prometheus Targets, TLS trust and DNS from the collector. Query `up{job="ansible-ui"}` in Explore. Verify the data source and widen the time range. |
| HTTP 503 | Check `/readyz`, PostgreSQL connectivity and API logs. |
| Runner offline | Check registration, heartbeat connectivity and runner logs. An idle runner still reports zero load. |
| Delivery errors | Check the exact destination allowlist, receiver port and protocol. Compare the last error with the last local write. |
| Local test succeeds without a Wazuh alert | Follow the test event through the relay. Remove container wrappers, verify the decoder and run wazuh-logtest on the received line. Check rule 110611 and manager alert thresholds. |

## Runner telemetry

Reimport the runners dashboard and Zabbix template after upgrading. The leader polls only its configured runner at `/v1/health`. Remote runners include samples in heartbeats. Keep these endpoints private. Check sample freshness with `ansibleui_runner_online` before interpreting disk or preparation figures.

- `ansibleui_queue_oldest_seconds` returns to zero when the queue clears. Drain state is independent of connectivity. `ansibleui_runner_draining` is one while dispatch is disabled for that agent.
- `ansibleui_runner_temp_free_bytes` measures the temporary filesystem. Capabilities report executables found on PATH.
- `ansibleui_runner_preparation_seconds_total` and `ansibleui_runner_prepared_total` cover workspace and Galaxy preparation reaching playbook start. They exclude queue wait, Git sync and execution. Grafana shows a 15-minute mean. Zabbix shows the process mean.
- [Managed Galaxy](GALAXY.md) exports `ansibleui_galaxy_cache_bytes`, `ansibleui_galaxy_offline_total`, `ansibleui_galaxy_failures_total` and `ansibleui_galaxy_retries_total` by runner ID. Local hits do not probe the upstream server.
- `ansibleui_runner_cache_total` distinguishes hit, miss and bypass. Counters reset on runner restart. Group by runner ID, never by runner name or host.
- Enable the **settings** category to forward `maintenance.updated`, `runner.drained` and `runner.resumed` to Wazuh. Free-text reasons remain in local audit records.

## Host capacity

Install the [host collector](STORAGE.md) and import the updated Zabbix template for filesystem discovery. Check `ansibleui_storage_fresh` before using `ansibleui_storage_low`, free and total bytes or inode gauges. A missing `ansibleui_backup_age_seconds` means unknown. Zabbix uses the same `storage` object in its protected snapshot. Check freshness before relying on previously stored values.

## Private Galaxy sources

[Named sources](GALAXY.md#private-galaxy-and-pulp) expose `ansibleui_galaxy_source_up`, `ansibleui_galaxy_source_checked_timestamp_seconds`, `ansibleui_galaxy_collections` and, with sync evidence, `ansibleui_galaxy_last_sync_timestamp_seconds`. The source gauge expires after 15 minutes. A reachable empty Pulp repository returns zero collections. An absent sync timestamp or zero means unknown. Zabbix can discover sources from the protected snapshot. Check sample age before interpreting availability.
