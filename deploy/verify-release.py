"""Verify downloaded release assets against a separately trusted Git revision."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import subprocess
import tarfile


def members(data):
    files = {}
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as archive:
        for member in archive:
            if member.isdir():
                continue
            if not member.isfile() or member.name in files:
                raise ValueError("Unexpected archive member")
            files[member.name] = (member.mode & 0o111, hashlib.sha256(archive.extractfile(member).read()).digest())
    return files


def verify(directory, tag, commit):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag) or not re.fullmatch("[0-9a-f]{40}", commit):
        raise ValueError("Expected vX.Y.Z and the full trusted commit ID")
    manifest = json.loads((directory / "manifest.json").read_text(encoding="utf-8"))
    if (manifest["schema"], manifest["version"], manifest["commit"]) != (1, tag, commit):
        raise ValueError("Manifest does not match expected release")
    ref = "refs/tags/" + tag + "^{commit}"
    if subprocess.check_output(["git", "rev-parse", ref], text=True).strip() != commit:
        raise ValueError("Local tag points to another commit")
    assets = {name: (directory / name).read_bytes() for name in ("source.tar", "upgrade.md")}
    if manifest["sha256"] != {name: hashlib.sha256(content).hexdigest() for name, content in assets.items()}:
        raise ValueError("Checksum mismatch")
    expected = subprocess.check_output(["git", "archive", "--format=tar", commit])
    if members(assets["source.tar"]) != members(expected):
        raise ValueError("Source differs from trusted commit")
    text = subprocess.check_output(["git", "show", commit + ":CHANGELOG.md"], text=True)
    match = re.search(r"^## " + re.escape(tag[1:]) + r" - \d{4}-\d{2}-\d{2}$", text, re.M)
    if not match:
        raise ValueError("Missing version in changelog")
    notes = re.split(r"^## ", text[match.end():], maxsplit=1, flags=re.M)[0].strip()
    if "### Upgrade notes" not in notes or manifest["upgradeNotes"] != notes or assets["upgrade.md"] != (notes + "\n").encode():
        raise ValueError("Upgrade notes differ from trusted commit")
    print("Verified", tag, commit, "source.tar and upgrade.md")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("tag")
    parser.add_argument("commit")
    args = parser.parse_args()
    verify(args.directory, args.tag, args.commit)
