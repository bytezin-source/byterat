"""Unit tests for the ZIP local-header spoof (no Android tools needed)."""

import importlib.util
import struct
import tempfile
import unittest
import zipfile
from pathlib import Path

SPEC = importlib.util.spec_from_file_location("protect_apk", Path(__file__).with_name("protect_apk.py"))
protect_apk = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(protect_apk)


def central_entries(data: bytes) -> dict[str, tuple[int, int, int]]:
    """Parse with the validated finder, never with rfind."""
    eocd = protect_apk._find_eocd_offset(data)
    size = struct.unpack_from("<I", data, eocd + 12)[0]
    off = struct.unpack_from("<I", data, eocd + 16)[0]
    out = {}
    pos = off
    while pos + 46 <= off + size and data[pos:pos + 4] == b"PK\x01\x02":
        nlen = struct.unpack_from("<H", data, pos + 28)[0]
        elen = struct.unpack_from("<H", data, pos + 30)[0]
        clen = struct.unpack_from("<H", data, pos + 32)[0]
        name = data[pos + 46:pos + 46 + nlen].decode()
        out[name] = (pos, struct.unpack_from("<H", data, pos + 8)[0],
                     struct.unpack_from("<I", data, pos + 42)[0])
        pos += 46 + nlen + elen + clen
    return out


class SpoofTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        self.src = self.dir / "in.apk"
        self.dst = self.dir / "out.apk"
        with zipfile.ZipFile(self.src, "w", zipfile.ZIP_DEFLATED) as z:
            z.writestr("AndroidManifest.xml", b"manifest")
            z.writestr("classes.dex", b"dex")
            z.writestr("resources.arsc", b"arsc")
            z.writestr("classes4.dex", b"dex4")
            z.writestr("assets/other.txt", b"other")

    def test_spoofs_only_targets_and_keeps_central_method(self):
        before = self.src.read_bytes()
        central_before = {k: (v[0], v[2]) for k, v in central_entries(before).items()}
        info = protect_apk.spoof_zip_local_headers(self.src, self.dst)
        self.assertTrue(info["enabled"])
        self.assertEqual(set(info["patched"]),
                         {"AndroidManifest.xml", "classes.dex", "resources.arsc", "classes4.dex"})

        after = self.dst.read_bytes()
        entries = central_entries(after)
        # Central offsets/methods stay exactly as before (parse uses the finder).
        self.assertEqual({k: (v[0], v[2]) for k, v in entries.items()}, central_before)
        eocd = protect_apk._find_eocd_offset(after)
        self.assertEqual(struct.unpack_from("<H", after, eocd + 20)[0], info["junk_bytes"])
        self.assertIn(b"PK\x01\x02", after[eocd + 22:])

        for name in ("AndroidManifest.xml", "classes.dex", "resources.arsc", "classes4.dex"):
            local = entries[name][2]
            local_flags = struct.unpack_from("<H", after, local + 6)[0]
            central_flags = entries[name][1]
            self.assertTrue(local_flags & 0x0001, name)
            self.assertTrue(local_flags & 0x0800, name)
            self.assertEqual(local_flags, central_flags, name)
            self.assertEqual(struct.unpack_from("<H", after, local + 8)[0], 20425)
        other = entries["assets/other.txt"][2]
        self.assertEqual(struct.unpack_from("<H", after, other + 8)[0], 8)  # deflate

    def test_finder_rejects_fake_eocd_with_plausible_bounds(self):
        src = bytearray(self.src.read_bytes())
        eocd = protect_apk._find_eocd_offset(src)
        # A fake signature with nonzero cd_size/offset and a *short* comment is
        # a real candidate, but its comment must reach EOF -> rejected here.
        fake = bytearray(src[eocd:eocd + 22])
        struct.pack_into("<H", fake, 20, 0)
        tail = bytes(fake) + b"x" * 30
        struct.pack_into("<H", src, eocd + 20, len(tail))
        path = self.dir / "fake.apk"
        path.write_bytes(bytes(src[:eocd + 22]) + tail)
        self.assertEqual(protect_apk._find_eocd_offset(path.read_bytes()), eocd)

    def test_eocd_with_max_comment_is_found(self):
        data = self.src.read_bytes()
        eocd = protect_apk._find_eocd_offset(data)
        payload = bytearray(bytes(data[:eocd + 22]) + b"c" * 65535)
        struct.pack_into("<H", payload, eocd + 20, 65535)
        # The EOCD now sits exactly len-65557 bytes from the end.
        self.assertEqual(protect_apk._find_eocd_offset(bytes(payload)), eocd)

    def test_parse_central_records_survives_a_prior_spoof(self):
        protect_apk.spoof_zip_local_headers(self.src, self.dst)
        records, _ = protect_apk.parse_central_records(self.dst.read_bytes())
        self.assertEqual(len(records), 5)


if __name__ == "__main__":
    unittest.main()
