# Host storage and release retention

Open **Administration → Upgrade & recovery → Host storage**. Each device appears once. The API warns when available bytes or available inodes reach 15% or less. Missing directories appear as unknown. Samples expire after 15 minutes. Check mounts with `findmnt -T` before relying on the figures. A missing mount can expose its parent filesystem.

## Optional Linux collector

Use Python 3.9+ and systemd. Check `docker info --format '{{.DockerRootDir}}'` and the configured containerd root separately. Set absolute host directories in a root-owned `/etc/ansible-ui-storage.conf`, for example

```ini
DOCKER_ROOT=/var/lib/docker
CONTAINERD_ROOT=/var/lib/containerd
DATABASE_ROOT=/srv/ansible-ui/db
DATA_ROOT=/srv/ansible-ui/data
BACKUP_ROOT=/srv/backups
```

Run as root from the checkout. The timer only samples capacity and backup timestamps every five minutes.

```sh
install -Dm0644 deploy/storage.py /usr/local/lib/ansible-ui/storage.py
install -m0644 deploy/ansible-ui-storage.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl start ansible-ui-storage.service
systemctl enable --now ansible-ui-storage.timer
cat /var/lib/ansible-ui-storage/status.json
```

Add `/var/lib/ansible-ui-storage:/run/ansible-ui-storage:ro` to the API service volumes and recreate that service. Mount the directory for atomic updates. Never mount the Docker socket. For a one-time console check use `python3 deploy/storage.py scan --docker /var/lib/docker --containerd /var/lib/containerd`. The latest backup timestamp comes from the newest nonempty `*/production.dump` with a nonempty sibling `SHA256SUMS` under BACKUP_ROOT. Verify checksums and test restores separately.

## Manual image retention

On the Docker host, first verify the running version, rollback pair and backup. Avoid concurrent deployments. For example, with v1.16.0 running

```sh
python3 deploy/storage.py images --containerd /var/lib/containerd --rollback v1.15.0 --pin v1.13.0 --select v1.14.0
```

Review the selected tags. Only repeat the same command with `--confirm <confirmation>` when ready to remove them. Repeat `--pin` and `--select` for additional versions. The rollback choice is mandatory. Containers including stopped ones protect matching tags and IDs. Only complete stable ansible-ui/api and ansible-ui/runner pairs qualify. Each removal rechecks the inventory. Removal can stop mid-pair if the host changes. Inspect the remaining tags before proceeding.

Docker estimates cover all unused images including protected ones. Shared layers, delayed garbage collection and unrelated writes affect the measured free-byte change per device. The command never prunes volumes or deletes backups. Manage backup retention separately.
