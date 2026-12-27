import runpy
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

job = runpy.run_path(str(Path(__file__).with_name("pulp-fallback.py")))


class BootstrapTests(unittest.TestCase):
    def test_only_empty_failed_sync(self):
        for state in ("completed", "waiting", "running", "failed"):
            for count in (None, 0, 1):
                self.assertEqual(job["eligible"]({"state": state, "content": count}),
                                 state == "failed" and count == 0)

    def test_modified_source_blocks_build(self):
        pins = job["load_pins"]()
        with tempfile.TemporaryDirectory() as tmp, patch("subprocess.run") as run:
            work = Path(tmp)
            (work / (next(iter(pins.values()))["repo"] + ".tgz")).write_bytes(b"modified")
            with self.assertRaisesRegex(ValueError, "SHA256 mismatch"):
                job["build"](pins, work, "runner", work)
            run.assert_not_called()

    def test_source_path_rejected(self):
        pins = job["load_pins"]()
        next(iter(pins.values()))["repo"] = "../other"
        with patch("json.loads", return_value=pins), self.assertRaises(ValueError):
            job["load_pins"]()


if __name__ == "__main__":
    unittest.main()
