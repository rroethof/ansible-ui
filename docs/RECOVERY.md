# Maintenance and recovery

## Pause and drain

Open **Administration → Maintenance**, turn on the **Maintenance** switch in the header and confirm **Pause dispatch**. On phones the switch uses a wrench icon beside **New run**. All API replicas using the same database must run v0.9.0 or later. Claimed and running jobs may finish. Manual launches, webhooks, schedules and workflow steps can still enqueue work. Approval requests remain pending. The pause survives restarts. Inspect queued jobs before resuming, especially after changing repository branches or credentials.

The preview counts completed runs by creation date and audit, notification and secret-access records for the proposed day limits. Zero keeps that category forever. Saving triggers immediate cleanup, including associated run artifacts. Counts can change between preview and cleanup. Database size and free bytes on the API data volume refer to separate measurements. Check the PostgreSQL host and backup destination separately.

## Back up the included Docker Compose stack

Freeze incoming traffic and changes. Wait for zero active jobs. Stop every runner and API replica before copying files. A dispatch pause alone still allows database writes. For a first upgrade from v0.8.0, drain the queue first and choose a window without scheduled work. Run from the directory containing the active Compose file. Adapt service names and paths to the installation.

```sh
set -eu
umask 077
backup=$(mktemp -d /var/backups/ansible-ui-XXXXXXXX)
cp -p docker-compose.yml .env "$backup/"
docker compose stop runner api
docker compose exec -T db sh -ec 'pg_dump -Fc -U "$POSTGRES_USER" "$POSTGRES_DB"' > "$backup/db.dump"
docker compose run --rm --no-deps -T --entrypoint tar api -C /data -cf - . > "$backup/data.tar"
docker compose exec -T db pg_restore -l < "$backup/db.dump" >/dev/null
tar -tf "$backup/data.tar" >/dev/null
(cd "$backup" && sha256sum .env docker-compose.yml db.dump data.tar > SHA256SUMS)
```

Keep the original APP_SECRET and other injected secrets in protected escrow. Include overrides, external project paths, SSH material, CA bundles, certificates, private keys, reverse proxy configuration, image digests and the exact previous images. Archive external mounts separately with permissions intact. Encrypt the backup, restrict access, keep an off-host copy and verify it before proceeding. A listing or checksum alone cannot prove restoration.

## Restore and rollback

1. Use a separate machine or isolated Compose project with fresh volumes and no outbound access to real hosts, repositories, mail or monitoring. Bind only to loopback. Keep ingress blocked and runners stopped. Do not copy production data into a demo.
2. Check `sha256sum -c SHA256SUMS` in the backup directory. Restore configuration, secrets and certificates, including the original APP_SECRET. Match PostgreSQL major version and application images. Start only the database with `docker compose up -d --wait db`.
3. For the stock database, run `docker compose exec -T db pg_restore -e -U ansible -d ansible_ui < "$backup/db.dump"` into the empty database. Restore data with `docker compose run --rm --no-deps -T --entrypoint tar api -C /data -xf - < "$backup/data.tar"`. Restore external mounts and ownership separately. Confirm file permissions and compare row counts before starting the API.
4. Disable schedules and integrations in the isolated copy. Inspect pending work before starting any runner. Verify readiness, authentication, run history and project files. Use a disposable credential and localhost-only play for verification. Never run restored production jobs in a drill.
5. For rollback, stop the new services, preserve their state for investigation and restore the matched pre-upgrade database, files, secrets and images together. Reconcile any changes made since the backup before reopening traffic. Start via `docker compose up -d --wait`, check `/readyz` and runner availability, inspect queued runs and resume dispatch explicitly.

## Rehearse with synthetic data

With Docker Compose, Python 3 and both pairs of locally built images, run `python3 deploy/recovery-test.py v0.9.0 v1.0.0` from the repository root. The test uses a random project and loopback port, restores a failed log and encrypted localhost play into fresh volumes, verifies a pause through restart, then resumes and decrypts the play using a recovered Vault credential. It then restores the original images and backup into fresh volumes, checks the failed log and repeats the encrypted localhost play. It removes its own volumes on exit.
