import struct
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import protect_apk


def write_base(path: Path) -> None:
    with zipfile.ZipFile(path, "w") as zout:
        zout.writestr("classes.dex", b"dex\n035\x00")


class BlendedFlagsTest(unittest.TestCase):
    def test_blended_entries_keep_flag_0x8_and_no_extra(self):
        with tempfile.TemporaryDirectory() as tmp:
            src, dst = Path(tmp) / "in.apk", Path(tmp) / "out.apk"
            write_base(src)
            report = protect_apk.add_random_weight_padding(src, dst, max_bytes=80_000)
            blended = {e["name"] for e in report["entries"] if e["kind"] == "blended"}
            self.assertTrue(blended)
            data = dst.read_bytes()
            records, _ = protect_apk.parse_central_records(data)
            checked = 0
            for record in records:
                if record["filename"] not in blended:
                    continue
                local = int(record["local_offset"])
                self.assertEqual(record["flag"], 0x8, record["filename"])
                self.assertEqual(struct.unpack_from("<H", data, local + 6)[0], 0x8)
                self.assertEqual(struct.unpack_from("<H", data, local + 28)[0], 0)  # local extra
                checked += 1
            self.assertEqual(checked, len(blended))


class DecoyFilesTest(unittest.TestCase):
    def test_mapping_proguard_version_and_buildconfig_are_emitted(self):
        with tempfile.TemporaryDirectory() as tmp:
            src, dst = Path(tmp) / "in.apk", Path(tmp) / "out.apk"
            write_base(src)
            report = protect_apk.add_decoy_assets_and_libs(src, dst)
            names = {e["name"] for e in report["entries"]}
            for expected in ("mapping.txt", "proguard.cfg", "version.json", "BuildConfig.json"):
                self.assertIn(expected, names)
            with zipfile.ZipFile(dst) as zout:
                self.assertIn("mapping.txt", zout.namelist())
                self.assertIn("BuildConfig.json", zout.namelist())


if __name__ == "__main__":
    unittest.main()
