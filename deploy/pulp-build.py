"""Run only inside a network-disabled, unprivileged runner container."""
import hashlib
import json
from pathlib import Path
import subprocess
import tarfile

from packaging.specifiers import SpecifierSet
import yaml

lock = json.loads(Path("/lock.json").read_text())
archives = []
for name, pin in lock.items():
    repo = pin["repo"]
    source = Path("/sources", repo + ".tgz")
    if hashlib.file_digest(source.open("rb"), "sha256").hexdigest() != pin["sha256"]:
        raise ValueError(f"{name}: source digest mismatch")
    with tarfile.open(source) as tar:
        tar.extractall("/tmp", filter="data")
    root = Path("/tmp", repo + "-" + pin["commit"])
    meta = yaml.safe_load((root / "galaxy.yml").read_text())
    if meta["namespace"] + "." + meta["name"] != name or meta["version"] != pin["version"]:
        raise ValueError(f"{name}: unexpected identity or version")
    subprocess.run(["ansible-galaxy", "collection", "build", str(root),
                    "--output-path", "/out"], check=True)
    file = Path("/out", name.replace(".", "-") + "-" + pin["version"] + ".tar.gz")
    with tarfile.open(file) as tar:
        manifest = json.load(tar.extractfile("MANIFEST.json"))["collection_info"]
    for dependency, spec in manifest["dependencies"].items():
        if dependency not in lock or (spec != "*" and lock[dependency]["version"] not in SpecifierSet(spec)):
            raise ValueError(f"{name}: missing dependency {dependency} {spec}")
    archives.append(str(file))

subprocess.run(["ansible-galaxy", "collection", "install", "--offline",
                "-p", "/tmp/collections", *archives], check=True)
