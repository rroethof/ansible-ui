import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch, call
import storage


class StorageTests(unittest.TestCase):
    def test_group_and_publish(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            paths = dict(docker=root, data=root, backups=root, database=root/"missing")
            sample = storage.collect(paths)
            self.assertIsNone(sample["backupAt"])
            self.assertEqual(sample["unknown"], ["containerd", "database"])
            self.assertEqual(sample["filesystems"][0]["roles"], ["docker", "data", "backups"])
            folder = root/"test"
            folder.mkdir()
            (folder/"production.dump").write_bytes(b"example")
            self.assertIsNone(storage.collect(paths)["backupAt"])
            (folder/"SHA256SUMS").write_text("manifest")
            sample = storage.collect(paths)
            self.assertGreater(sample["backupAt"], 0)
            storage.publish(sample, root)
            raw = (root/"status.json").read_text()
            self.assertNotIn(tmp, raw)
            self.assertEqual(json.loads(raw), sample)

    def test_release_protection(self):
        versions = [f"v1.{i}.0" for i in range(6)]
        images = {tag: "id-"+tag for v in versions for tag in storage.tags(v)}
        del images[storage.tags(versions[0])[0]]
        used = [storage.tags(versions[5])[0], images[storage.tags(versions[4])[1]]]

        def plan(selected):
            return storage.preview(images, used, versions[3], [versions[2]], selected)

        self.assertEqual(plan([])["available"], [versions[1]])
        for version in versions[:1]+versions[2:]+["latest"]:
            with self.assertRaises(ValueError):
                plan([version])
        preview = plan([versions[1]])
        token = preview["confirmation"]
        with patch("storage.docker") as docker, patch("storage.inventory") as current:
            with self.assertRaises(ValueError):
                storage.apply(preview, plan([])["confirmation"], images, used)
            for stale in [(images, []), ({**images, preview["selected"][0]: "new"}, used)]:
                current.return_value = stale
                with self.assertRaises(ValueError):
                    storage.apply(preview, token, images, used)
            docker.assert_not_called()
            first, second = preview["selected"]
            remaining = images.copy()
            del remaining[first]
            current.side_effect = [(images, used), (remaining, used)]
            storage.apply(preview, token, images, used)
            self.assertEqual(docker.call_args_list, [call("image", "rm", "--no-prune", t)
                                                      for t in (first, second)])


if __name__ == "__main__":
    unittest.main()
