import unittest
from unittest.mock import patch

import hashlib
import json
import runpy
import subprocess
import tempfile
from pathlib import Path

from publish import entry, publish, release_assets


class ReleaseTests(unittest.TestCase):
    def test_manifest(self):
        verify = runpy.run_path("deploy/verify-release.py")["verify"]
        commit = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
        tag, notes = entry(subprocess.check_output(["git", "show", "HEAD:CHANGELOG.md"], text=True))
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            release_assets(directory, commit, tag, notes)
            real = subprocess.check_output

            def git(args, **kw):
                if args[:2] == ["git", "rev-parse"]:
                    return commit
                return real(args, **kw)

            with patch("subprocess.check_output", side_effect=git):
                verify(directory, tag, commit)
                with self.assertRaises(ValueError):
                    verify(directory, tag, "0"*40)
                (directory / "upgrade.md").write_bytes(b"edited")
                with self.assertRaises(ValueError):
                    verify(directory, tag, commit)
                path = directory / "manifest.json"
                data = json.loads(path.read_text())
                data["sha256"]["upgrade.md"] = hashlib.sha256(b"edited").hexdigest()
                path.write_text(json.dumps(data))
                with self.assertRaises(ValueError):
                    verify(directory, tag, commit)

    def test_only_new_section(self):
        text = """## Unreleased
- Later

## 1.2.3 - 2026-12-15

### Fixed

- A fix

## 1.2.2 - 2026-12-14
- Previous"""
        self.assertEqual(entry(text), ("v1.2.3", "### Fixed\n\n- A fix"))

    def test_missing_notes(self):
        for text in ("## Unreleased", "## 1.2.3 - 2026-12-15\n\n## Unreleased"):
            with self.assertRaises(ValueError):
                entry(text)

    @patch("publish.subprocess.run")
    @patch("publish.output", side_effect=["v1.2.3", "abc"])
    def test_existing_release(self, output, run):
        run.return_value.returncode = 0
        publish("abc", "v1.2.3", "Notes")
        self.assertEqual(run.call_count, 1)
        self.assertEqual(run.call_args.args[0][:3], ["gh", "release", "view"])

    @patch("publish.output", side_effect=["v1.2.3", "other"])
    def test_wrong_tag(self, output):
        with self.assertRaises(ValueError):
            publish("abc", "v1.2.3", "Notes")


if __name__ == "__main__":
    unittest.main()
