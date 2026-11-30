#!/usr/bin/env python3
"""C-23/C-24: injection import is capped and only swaps on success."""

import importlib.util
import json
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path

MODULE_PATH = Path(__file__).resolve().parent.parent / "import-injections.py"
SPEC = importlib.util.spec_from_file_location("import_injections", MODULE_PATH)
import_injections = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(import_injections)


PAGE = "<html><head><title>Banco X</title></head><body>ok</body></html>"


def make_zip(path: Path, page: bytes = PAGE.encode(), name: str = "index.html") -> None:
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as zf:
        zf.writestr(name, page)


class ImportTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.src = self.root / "src"
        self.src.mkdir()
        self.out = self.root / "out"
        self.out.mkdir()
        (self.out / "catalog.json").write_text('[{"id":"old"}]')
        (self.out / "old.html").write_text("old")

    def catalog(self):
        return json.loads((self.out / "catalog.json").read_text())

    def test_successful_import_replaces_the_catalog(self):
        make_zip(self.src / "com.banco.app.zip")
        self.assertEqual(import_injections.import_into(self.src, self.out), 1)
        self.assertEqual(self.catalog()[0]["id"], "com.banco.app")
        self.assertTrue((self.out / "com.banco.app.html").exists())
        self.assertFalse((self.out / "old.html").exists())

    def test_empty_source_keeps_the_previous_catalog(self):
        with self.assertRaises(RuntimeError):
            import_injections.import_into(self.src, self.out)
        self.assertEqual(self.catalog()[0]["id"], "old")
        self.assertTrue((self.out / "old.html").exists())

    def test_bad_zip_keeps_the_previous_catalog(self):
        (self.src / "broken.zip").write_bytes(b"not a zip")
        with self.assertRaises(zipfile.BadZipFile):
            import_injections.import_into(self.src, self.out)
        self.assertEqual(self.catalog()[0]["id"], "old")
        self.assertTrue((self.out / "old.html").exists())

    def test_oversized_page_is_skipped(self):
        import_injections.MAX_PAGE_BYTES = 32
        self.addCleanup(setattr, import_injections, "MAX_PAGE_BYTES", 12 * 1024 * 1024)
        make_zip(self.src / "big.zip", b"x" * 200)
        with self.assertRaises(RuntimeError):
            import_injections.import_into(self.src, self.out)
        self.assertEqual(self.catalog()[0]["id"], "old")

    def test_too_many_files_is_skipped(self):
        with zipfile.ZipFile(self.src / "many.zip", "w") as zf:
            zf.writestr("index.html", PAGE)
            for i in range(5):
                zf.writestr(f"a{i}.css", "x")
        import_injections.MAX_ZIP_FILES = 3
        self.addCleanup(setattr, import_injections, "MAX_ZIP_FILES", 400)
        with self.assertRaises(RuntimeError):
            import_injections.import_into(self.src, self.out)


if __name__ == "__main__":
    unittest.main()
