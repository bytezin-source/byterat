import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

import protect_apk


def toolchain() -> protect_apk.Toolchain:
    return protect_apk.Toolchain(*(Path("fake-tool"),) * 6)


def completed(returncode: int, stdout: str = "") -> subprocess.CompletedProcess:
    return subprocess.CompletedProcess(args=[], returncode=returncode, stdout=stdout, stderr="")


KEYTOOL_LIST = """\
Keystore type: PKCS12
Keystore provider: SUN

Your keystore contains 1 entry

androiddebug, Nov 30, 2026, PrivateKeyEntry,
Certificate fingerprint (SHA-256): AA:BB
"""


class KeystoreReadTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.store = Path(self.tmp.name) / "release.jks"
        self.store.write_bytes(b"original-key-bytes")

    def assert_untouched(self):
        self.assertEqual(self.store.read_bytes(), b"original-key-bytes")

    def test_unreadable_store_aborts_instead_of_replacing(self):
        with mock.patch.object(protect_apk.subprocess, "run",
                               return_value=completed(1, "password was incorrect")):
            with self.assertRaises(protect_apk.KeystoreError) as ctx:
                protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                            "androiddebug", "wrong")
        self.assertIn("não foi possível ler", str(ctx.exception))
        self.assert_untouched()

    def test_keytool_exec_failure_aborts_instead_of_replacing(self):
        with mock.patch.object(protect_apk.subprocess, "run", side_effect=OSError("no keytool")):
            with self.assertRaises(protect_apk.KeystoreError):
                protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                            "androiddebug", "123789456")
        self.assert_untouched()

    def test_keytool_timeout_aborts_instead_of_replacing(self):
        with mock.patch.object(protect_apk.subprocess, "run",
                               side_effect=subprocess.TimeoutExpired("keytool", 15)):
            with self.assertRaises(protect_apk.KeystoreError):
                protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                            "androiddebug", "123789456")
        self.assert_untouched()

    def test_alias_is_matched_case_insensitively(self):
        with mock.patch.object(protect_apk.subprocess, "run",
                               return_value=completed(0, KEYTOOL_LIST)):
            created = protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                                  "AndroidDebug", "123789456")
        self.assertFalse(created)
        self.assert_untouched()

    def test_missing_alias_regenerates_when_not_strict(self):
        def fake_create(_toolchain, store, _dname, _alias, _pass):
            store.write_bytes(b"new-key")

        with mock.patch.object(protect_apk.subprocess, "run",
                               return_value=completed(0, KEYTOOL_LIST)), \
                mock.patch.object(protect_apk, "create_keystore", side_effect=fake_create):
            created = protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                                  "missing", "123789456")
        self.assertTrue(created)
        self.assertEqual(self.store.read_bytes(), b"new-key")

    def test_missing_alias_aborts_when_strict(self):
        with mock.patch.object(protect_apk.subprocess, "run",
                               return_value=completed(0, KEYTOOL_LIST)), \
                mock.patch.object(protect_apk, "create_keystore") as create:
            with self.assertRaises(protect_apk.KeystoreError):
                protect_apk.ensure_keystore(toolchain(), self.store, "CN=x", False,
                                            "missing", "123789456", strict=True)
        create.assert_not_called()
        self.assert_untouched()

    def test_aliases_parse_keytool_listing(self):
        with mock.patch.object(protect_apk.subprocess, "run",
                               return_value=completed(0, KEYTOOL_LIST)):
            aliases = protect_apk._keystore_aliases(toolchain(), self.store, "123789456")
        self.assertEqual(aliases, ["androiddebug"])


class CreateKeystoreTest(unittest.TestCase):
    def test_failed_generation_keeps_the_old_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            store = Path(tmp) / "release.jks"
            store.write_bytes(b"old")
            with mock.patch.object(protect_apk.subprocess, "run",
                                   side_effect=RuntimeError("keytool failed")):
                with self.assertRaises(RuntimeError):
                    protect_apk.create_keystore(toolchain(), store, "CN=x", "androiddebug", "123789456")
            self.assertEqual(store.read_bytes(), b"old")
            self.assertFalse(store.with_name(store.name + ".tmp").exists())

    def test_success_replaces_through_the_temp_file(self):
        def fake_run(cmd, **_kwargs):
            target = Path(cmd[cmd.index("-keystore") + 1])
            self.assertNotEqual(target, store)
            target.write_bytes(b"new")
            return completed(0)

        with tempfile.TemporaryDirectory() as tmp:
            store = Path(tmp) / "release.jks"
            store.write_bytes(b"old")
            with mock.patch.object(protect_apk.subprocess, "run", side_effect=fake_run):
                protect_apk.create_keystore(toolchain(), store, "CN=x", "androiddebug", "123789456")
            self.assertEqual(store.read_bytes(), b"new")
            self.assertFalse(store.with_name(store.name + ".tmp").exists())


if __name__ == "__main__":
    unittest.main()
