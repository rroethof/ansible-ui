import unittest
from unittest.mock import patch

from publish import entry, publish


class ReleaseTests(unittest.TestCase):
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
