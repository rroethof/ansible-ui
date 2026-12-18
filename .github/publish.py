"""Publish the dated section added by a stable release merge."""
import hashlib
import json
import tempfile
import os
import re
import runpy
import subprocess
from pathlib import Path

policy = runpy.run_path(str(Path(__file__).with_name("check-release.py")))


def entry(text):
    match = policy["heading"].search(text)
    if not match:
        raise ValueError("Missing dated release heading")
    notes = re.split(r"^## ", text[match.end():], maxsplit=1, flags=re.M)[0].strip()
    if not notes:
        raise ValueError("Empty release notes")
    return "v" + ".".join(match.groups()), notes


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def release_assets(directory, sha, tag, notes):
    if not re.fullmatch(r"[a-f0-9]{40}", sha) or not re.fullmatch("v" + policy["version"], tag):
        raise ValueError("Invalid source revision or tag")
    if "### Upgrade notes" not in notes:
        raise ValueError("Add upgrade notes to the changelog")
    archive = directory / "source.tar"
    upgrade = directory / "upgrade.md"
    manifest = directory / "manifest.json"
    subprocess.run(["git", "archive", "--format=tar", "--output", str(archive), sha], check=True)
    upgrade.write_text(notes + "\n", encoding="utf-8")
    data = {"schema": 1, "version": tag, "commit": sha, "upgradeNotes": notes,
            "sha256": {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in (archive, upgrade)}}
    manifest.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    return [str(p) for p in (archive, upgrade, manifest)]


def publish(sha, tag, notes, assets=()):
    ref = "refs/tags/" + tag
    if output("git", "tag", "--list", tag):
        if output("git", "rev-list", "-1", ref) != sha:
            raise ValueError(f"{tag} already points to another commit")
    else:
        subprocess.run(["gh", "api", "repos/{owner}/{repo}/git/refs", "--silent",
                        "-f", f"ref={ref}", "-f", f"sha={sha}"], check=True)
    if subprocess.run(["gh", "release", "view", tag, "--json", "url"]).returncode == 0:
        return
    subprocess.run(["gh", "release", "create", tag, "--verify-tag", "--title", tag,
                    "--notes-file", "-", *assets], input=notes, text=True, check=True)


if __name__ == "__main__":
    base, head = os.environ["BASE"], os.environ["GITHUB_SHA"]
    before, after = map(policy["versions"], (base, head))
    if after != before:
        tag, notes = entry(output("git", "show", head + ":CHANGELOG.md"))
        repo = os.environ["GITHUB_REPOSITORY"]
        policy["check"](repo, repo, "release/" + tag, before, after)
        # Bootstrap the five releases that predate automatic publication.
        if tag == "v0.2.2":
            history = output("git", "rev-list", "--first-parent", "--max-count=5", base)
            previous = []
            for commit in reversed(history.splitlines()):
                previous.append((commit, *entry(output("git", "show", commit + ":CHANGELOG.md"))))
            if [item[1] for item in previous] != ["v0.1.0", "v0.1.1", "v0.1.2", "v0.2.0", "v0.2.1"]:
                raise ValueError("Unexpected release history")
            for item in previous:
                publish(*item)
        with tempfile.TemporaryDirectory() as tmp:
            assets = release_assets(Path(tmp), head, tag, notes)
            publish(head, tag, notes, assets)
