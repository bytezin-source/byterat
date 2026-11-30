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
        self.src = Path(self.tmp.name) / "in.apk"
        self.dst = Path(self.tmp.name) / "out.apk"
        with zipfile.ZipFile(self.src, "w", zipfile.ZIP_DEFLATED) as z:
            z.writestr("AndroidManifest.xml", b"manifest")
            z.writestr("classes.dex", b"dex")
            z.writestr("resources.arsc", b"arsc")
            z.writestr("assets/other.txt", b"other")

    def tearDown(self):
        self.tmp.cleanup()

    def test_spoofs_only_targets_and_keeps_central(self):
        before = self.src.read_bytes()
        central_before = {k: v[1:] for k, v in central_entries(before).items()}
        info = protect_apk.spoof_zip_local_headers(self.src, self.dst)
        self.assertTrue(info["enabled"])
        self.assertEqual(set(info["patched"]), {"AndroidManifest.xml", "classes.dex", "resources.arsc"})

        after = self.dst.read_bytes()
        entries = central_entries(after)
        # Central method/offset stay exactly as before.
        self.assertEqual({k: v[1:] for k, v in entries.items()}, central_before)
        # EOCD comment covers the appended fake records.
        eocd = after.rfind(b"PK\x05\x06")
        self.assertEqual(struct.unpack_from("<H", after, eocd + 20)[0], info["junk_bytes"])
        self.assertIn(b"PK\x01\x02", after[eocd + 22:])
        self.assertEqual(struct.unpack_from("<H", after, eocd + 4)[0], 0)

        for name in ("AndroidManifest.xml", "classes.dex", "resources.arsc"):
            local = entries[name][2]
            flags = struct.unpack_from("<H", after, local + 6)[0]
            self.assertTrue(flags & 0x0001, name)
            self.assertEqual(struct.unpack_from("<H", after, local + 8)[0], 20425)
        other = entries["assets/other.txt"][2]
        self.assertEqual(struct.unpack_from("<H", after, other + 8)[0], 8)  # deflate


    def test_finder_rejects_fake_eocd_inside_comment(self):
        import struct as _s
        src = bytearray(self.src.read_bytes())
        eocd = protect_apk._find_eocd_offset(src)
        junk = bytearray(b"PK\x05\x06" + b"\x00" * 18 + b"PK\x05\x06" + b"\x00" * 18)
        _s.pack_into("<H", src, eocd + 20, len(junk))
        with tempfile.NamedTemporaryFile() as f:
            f.write(bytes(src[:eocd + 22]) + bytes(junk))
            f.flush()
            self.assertEqual(protect_apk._find_eocd_offset(Path(f.name).read_bytes()), eocd)


if __name__ == "__main__":
    unittest.main()
