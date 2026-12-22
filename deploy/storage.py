#!/usr/bin/env python3
"""Read host filesystem usage or manage explicitly selected Ansible UI image tags."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

ROLES = ("docker", "containerd", "database", "data", "backups")
RELEASE = re.compile(r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)")
COMPONENTS = ("api", "runner")


def collect(paths):
    devices = {}
    missing = []
    for role in ROLES:
        path = paths.get(role)
        if not path or not path.is_absolute() or not path.is_dir():
            missing.append(role)
            continue
        try:
            dev = path.stat().st_dev
            if dev not in devices:
                stat = os.statvfs(path)
                devices[dev] = dict(roles=[], freeBytes=max(0, stat.f_bavail)*stat.f_frsize,
                                    totalBytes=stat.f_blocks*stat.f_frsize,
                                    freeInodes=max(0, stat.f_favail), totalInodes=stat.f_files)
            devices[dev]["roles"].append(role)
        except OSError:
            missing.append(role)
    backup = None
    if "backups" not in missing:
        try:
            times = []
            for folder in paths["backups"].iterdir():
                if folder.is_symlink() or not folder.is_dir():
                    continue
                dump, checksum = folder/"production.dump", folder/"SHA256SUMS"
                if all(not f.is_symlink() and f.is_file() and f.stat().st_size for f in (dump, checksum)):
                    times.append(int(dump.stat().st_mtime))
            backup = max(times, default=None)
        except OSError:
            pass
    return dict(schemaVersion=1, observedAt=int(time.time()), filesystems=list(devices.values()),
                unknown=missing, backupAt=backup)


def publish(snapshot, directory):
    # Rename within the mounted directory so readers never see half a sample.
    with tempfile.NamedTemporaryFile(mode="w", dir=directory, delete=False) as stream:
        try:
            json.dump(snapshot, stream)
            stream.flush()
            os.fchmod(stream.fileno(), 0o644)
            os.replace(stream.name, directory/"status.json")
        finally:
            Path(stream.name).unlink(missing_ok=True)


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, timeout=120).strip()


def inventory():
    images = {}
    for line in docker("image", "ls", "--no-trunc", "--format", "{{.Repository}}:{{.Tag}} {{.ID}}").splitlines():
        tag, image = line.split()
        repo, version = tag.rsplit(":", 1)
        if repo in ("ansible-ui/api", "ansible-ui/runner") and RELEASE.fullmatch(version):
            images[tag] = image
    containers = docker("ps", "-aq", "--no-trunc").split()
    used = set()
    for cid in containers:
        image, tag = docker("container", "inspect", "-f", "{{.Image}} {{.Config.Image}}", cid).split()
        used.update((image, tag))
    return images, sorted(used)


def tags(version):
    return [f"ansible-ui/{component}:{version}" for component in COMPONENTS]


def preview(images, used, rollback, pins, selected):
    if not all(RELEASE.fullmatch(v) for v in [rollback, *pins, *selected]):
        raise ValueError("Expected stable vX.Y.Z releases")
    if not all(t in images for t in tags(rollback)):
        raise ValueError("Rollback needs both retained images")
    protected = set(pins) | {rollback}
    available = []
    for version in sorted({tag.split(":")[1] for tag in images}):
        pair = tags(version)
        if not all(t in images for t in pair) or any(t in used or images[t] in used for t in pair):
            protected.add(version)
        elif version not in protected:
            available.append(version)
    if rollback in {t.split(":")[1] for t in images if t in used or images[t] in used}:
        raise ValueError("Choose a separate known-good rollback pair, not a container's release")
    if set(selected) - set(available) or len(set(selected)) != len(selected):
        raise ValueError("Selection includes a protected, missing or duplicate release")
    chosen = [tag for version in sorted(selected) for tag in tags(version)]
    data = json.dumps([images, sorted(used), rollback, sorted(pins), chosen], sort_keys=True)
    return dict(protected=sorted(protected), available=available, selected=chosen,
                confirmation=hashlib.sha256(data.encode()).hexdigest())


def apply(plan, confirmed, images, used):
    if not plan["selected"] or confirmed != plan["confirmation"]:
        raise ValueError("Selection missing or preview changed. Preview again.")
    expected = images.copy()
    for tag in plan["selected"]:
        if inventory() != (expected, used):
            raise ValueError("Image tags or containers changed. Stop and preview again.")
        docker("image", "rm", "--no-prune", tag)
        del expected[tag]
        print("Removed", tag, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    scan = sub.add_parser("scan")
    clean = sub.add_parser("images")
    for role in ROLES:
        scan.add_argument("--"+role, type=Path)
    scan.add_argument("--output-dir", type=Path, help="Publish status.json atomically in a trusted directory")
    clean.add_argument("--rollback", required=True)
    clean.add_argument("--pin", action="append", default=[])
    clean.add_argument("--select", action="append", default=[])
    clean.add_argument("--confirm")
    clean.add_argument("--containerd", type=Path, required=True)
    args = parser.parse_args()
    if args.command == "scan":
        sample = collect(vars(args))
        if args.output_dir:
            publish(sample, args.output_dir)
        else:
            print(json.dumps(sample, indent=2))
        return
    if docker("context", "inspect", "--format", "{{.Endpoints.docker.Host}}") != "unix:///var/run/docker.sock" or os.getenv("DOCKER_HOST"):
        raise ValueError("Use the local default Docker socket")
    paths = dict(docker=Path(docker("info", "-f", "{{.DockerRootDir}}")), containerd=args.containerd)
    before = collect(paths)
    if set(before["unknown"]) & set(paths):
        raise ValueError("Cannot measure Docker and containerd storage")
    images, used = inventory()
    plan = preview(images, used, args.rollback, args.pin, args.select)
    print(json.dumps(plan, indent=2), flush=True)
    print("Docker estimate across ALL unused images, including protected versions:", flush=True)
    print(docker("system", "df", "--format", "{{.Type}} {{.Reclaimable}}").splitlines()[0], flush=True)
    if args.confirm is None:
        return
    apply(plan, args.confirm, images, used)
    after = collect(paths)
    for old in before["filesystems"]:
        new = next((f for f in after["filesystems"] if f["roles"] == old["roles"]), None)
        print("Measured free-byte change", old["roles"], new["freeBytes"]-old["freeBytes"] if new else "unknown")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        raise SystemExit(str(error))
