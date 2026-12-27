"""Opt-in host job for a local Pulp all-in-one container."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

HERE = Path(__file__).resolve().parent
LOCK = HERE / "pulp-lock.json"
STATE = Path("/opt/ansible-ui/galaxy/community.json")


def load_pins():
    pins = json.loads(LOCK.read_text())
    if not pins:
        raise ValueError("Empty lock")
    for name, pin in pins.items():
        for field, pattern in [(name, r"\w+\.\w+"), (pin["repo"], r"\w+\.\w+"),
                               (pin["commit"], "[a-f0-9]{40}"), (pin["sha256"], "[a-f0-9]{64}"),
                               (pin["version"], r"\d+\.\d+\.\d+")]:
            if not re.fullmatch(pattern, field, re.ASCII):
                raise ValueError("Invalid collection lock")
    return pins


def build(pins, work, image, offline):
    sources = work / "sources"
    sources.mkdir()
    sources.chmod(0o755)
    output = work / "output"
    output.mkdir()
    if os.getuid() == 0:
        os.chown(output, 10001, 10001)
    for pin in pins.values():
        repo = pin["repo"]
        dest = sources / (repo + ".tgz")
        if offline:
            dest.write_bytes((offline / dest.name).read_bytes())
        else:
            url = f"https://codeload.github.com/ansible-collections/{repo}/tar.gz/{pin['commit']}"
            subprocess.run(["curl", "-qfsS", "--max-time", "60", "--max-filesize", "33554432",
                            "-o", str(dest), url], check=True)
        if hashlib.sha256(dest.read_bytes()).hexdigest() != pin["sha256"]:
            raise ValueError(f"{repo}: SHA256 mismatch")
        dest.chmod(0o644)
    subprocess.run(["docker", "run", "--rm", "--pull=never", "--network=none",
                    "--user", f"{os.getuid() or 10001}:{os.getgid() or 10001}",
                    "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
                    "--tmpfs", "/tmp:size=512m", "-e", "HOME=/tmp", "-w", "/tmp",
                    "-v", f"{sources}:/sources:ro", "-v", f"{output}:/out",
                    "-v", f"{LOCK}:/lock.json:ro", "-v", f"{HERE}/pulp-build.py:/build.py:ro",
                    "--entrypoint", "python3", image, "-IB", "/build.py"], check=True)
    return output


def publish(pins, output, container):
    import io
    import tarfile
    index = []
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w") as archive:
        for name, pin in pins.items():
            filename = name.replace(".", "-") + "-" + pin["version"] + ".tar.gz"
            path = output / filename
            if path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1:
                raise ValueError("Invalid build output")
            data = path.read_bytes()
            index.append([*name.split("."), pin["version"], hashlib.sha256(data).hexdigest(), filename])
            entry = tarfile.TarInfo(filename)
            entry.size = len(data)
            archive.addfile(entry, io.BytesIO(data))
        entry = tarfile.TarInfo("index.json")
        data = json.dumps(index).encode()
        entry.size = len(data)
        archive.addfile(entry, io.BytesIO(data))
    subprocess.run(["docker", "exec", "-i", "-u", "pulp", container, "pulpcore-manager", "shell",
                    "--verbosity", "0", "-c", (HERE / "pulp-import.py").read_text()],
                   input=stream.getvalue(), check=True)


def eligible(info):
    return info.get("state") == "failed" and info.get("content") == 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True)
    parser.add_argument("--offline", type=Path, help="directory of locked GitHub source archives")
    parser.add_argument("--publish", action="store_true", help="seed the empty community repository")
    parser.add_argument("--container", default="pulp")
    args = parser.parse_args()
    info = json.loads(STATE.read_text()) if args.publish else {}
    if args.publish and not eligible(info):
        return
    if args.publish and not args.offline:
        status = subprocess.check_output(["curl", "-qSs", "--max-time", "15", "-o", "/dev/null",
                                          "-w", "%{http_code}", "https://galaxy.ansible.com/api/"])
        if status not in (b"500", b"502", b"503", b"504"):
            return
    pins = load_pins()
    with tempfile.TemporaryDirectory(dir=STATE.parent if args.publish else None) as tmp:
        work = Path(tmp)
        output = build(pins, work, args.image, args.offline)
        if args.publish:
            if info != json.loads(STATE.read_text()):
                raise RuntimeError("Sync state changed")
            publish(pins, output, args.container)
            info.update(content=len(pins), fallback=int(time.time()),
                        origin="manual" if args.offline else "github")
            updated = work / "status.json"
            updated.write_text(json.dumps(info))
            updated.chmod(0o644)
            updated.replace(STATE)


if __name__ == "__main__":
    main()
