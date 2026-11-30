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


class BlendedAfterReferenceTest(unittest.TestCase):
    def test_reference_layout_keeps_flags_equal_and_blended_0x8(self):
        with tempfile.TemporaryDirectory() as tmp:
            src, padded, out = Path(tmp) / "in.apk", Path(tmp) / "pad.apk", Path(tmp) / "out.apk"
            write_base(src)
            report = protect_apk.add_random_weight_padding(src, padded, max_bytes=80_000)
            blended = {e["name"] for e in report["entries"] if e["kind"] == "blended"}
            protect_apk.apply_reference_zip_layout(padded, None)
            data = padded.read_bytes()
            records, _ = protect_apk.parse_central_records(data)
            for record in records:
                local = int(record["local_offset"])
                local_flags = struct.unpack_from("<H", data, local + 6)[0]
                self.assertEqual(local_flags, record["flag"], record["filename"])
                if record["filename"] in blended:
                    self.assertEqual(record["flag"], 0x8, record["filename"])
                    self.assertEqual(struct.unpack_from("<H", data, local + 28)[0], 0)


class PartitionTest(unittest.TestCase):
    def test_partition_keeps_sum_and_is_fast_at_65mb(self):
        import time
        started = time.monotonic()
        lengths = protect_apk.random_partition(65 * 1024 * 1024, 27, 4)
        elapsed = time.monotonic() - started
        self.assertEqual(len(lengths), 27)
        self.assertEqual(sum(lengths), 65 * 1024 * 1024)
        self.assertTrue(all(n >= 4 for n in lengths))
        self.assertLess(elapsed, 2.0)

    def test_partition_rejects_impossible_split(self):
        with self.assertRaises(ValueError):
            protect_apk.random_partition(3, 5)
        self.assertEqual(protect_apk.random_partition(10, 1), [10])

    def test_exact_and_one_byte_splits_are_valid(self):
        # extra == 0 (all minimum) and extra == 1 used to raise in sample().
        for total, parts, minimum in ((4, 4, 1), (5, 4, 1), (20, 5, 4), (21, 5, 4)):
            lengths = protect_apk.random_partition(total, parts, minimum)
            self.assertEqual(len(lengths), parts)
            self.assertEqual(sum(lengths), total)
            self.assertTrue(all(n >= minimum for n in lengths))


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
