"""Check the proposed merge against the last stable version on master."""
import os
import re
import subprocess

number = r"(?:0|[1-9][0-9]*)"
version = rf"({number})\.({number})\.({number})"
heading = re.compile(rf"^## {version} - [0-9]{{4}}-[0-9]{{2}}-[0-9]{{2}}$", re.M)


def versions(ref):
    text = subprocess.check_output(["git", "show", ref + ":CHANGELOG.md"], text=True)
    return [tuple(map(int, v)) for v in heading.findall(text)]


def check(source, repo, branch, before, after):
    match = re.fullmatch("release/v" + version, branch)
    if source != repo or not match:
        raise SystemExit("Use a release/vX.Y.Z branch in this repository. Target develop for daily work.")
    target = tuple(map(int, match.groups()))
    if target <= max(before, default=(0, 0, 0)):
        raise SystemExit("Choose a newer stable version.")
    if after != [target, *before]:
        raise SystemExit("Add one matching '## X.Y.Z - YYYY-MM-DD' entry above earlier releases.")


if __name__ == "__main__":
    current = subprocess.check_output(["git", "show", "HEAD:CHANGELOG.md"], text=True)
    sections = re.split(r"^## ", current, flags=re.M)
    if not any(section.startswith(".".join(map(str, versions("HEAD")[0])) + " - ") and
               re.search(r"^### Upgrade notes\s+\S", section, re.M) for section in sections):
        raise SystemExit("Include upgrade notes in the new release entry.")
    check(os.environ["SOURCE"], os.environ["GITHUB_REPOSITORY"], os.environ["GITHUB_HEAD_REF"],
          versions(os.environ["BASE"]), versions("HEAD"))
