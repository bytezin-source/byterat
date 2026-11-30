"""C-15/C-18/C-19/C-22 regressions for protect_apk."""

import contextlib
import io
import os
import shutil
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


class RedactionTest(unittest.TestCase):
    def test_passwords_disappear_from_errors(self):
        printable = protect_apk._redact(
            ["apksigner", "sign", "--ks-pass", "pass:supersecret",
             "--key-pass", "supersecret", "in.apk"])
        self.assertNotIn("supersecret", printable)
        self.assertEqual(printable.count("***"), 2)

    def test_run_error_is_redacted(self):
        failed = subprocess.CompletedProcess([], 1, "bad")
        with mock.patch.object(protect_apk.subprocess, "run", return_value=failed):
            with self.assertRaises(RuntimeError) as ctx:
                protect_apk.run(["keytool", "--storepass", "supersecret"])
        self.assertNotIn("supersecret", str(ctx.exception))


class SdkFallbackTest(unittest.TestCase):
    def test_local_properties_sdk_dir_is_used(self):
        with tempfile.TemporaryDirectory() as tmp:
            sdk = Path(tmp) / "sdk"
            (sdk / "build-tools").mkdir(parents=True)
            props = Path(tmp) / "local.properties"
            props.write_text(f"sdk.dir={sdk}\n")
            env = {k: v for k, v in os.environ.items()
                   if k not in ("ANDROID_HOME", "ANDROID_SDK_ROOT")}
            with mock.patch.object(protect_apk, "LOCAL_PROPERTIES", props), \
                    mock.patch.dict(os.environ, env, clear=True):
                self.assertEqual(protect_apk.find_android_sdk(), sdk)

    def test_windows_escaped_colon_is_unescaped(self):
        with tempfile.TemporaryDirectory() as tmp:
            props = Path(tmp) / "local.properties"
            props.write_text("sdk.dir=C\\:\\\\Android\\\\Sdk\n")
            with mock.patch.object(protect_apk, "LOCAL_PROPERTIES", props):
                self.assertEqual(protect_apk._sdk_from_local_properties(), r"C:\Android\Sdk")

    def test_java_home_keytool_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            binary = Path(tmp) / "bin" / "keytool"
            binary.parent.mkdir(parents=True)
            binary.write_text("#!/bin/sh\n")
            with mock.patch.object(protect_apk.shutil, "which", return_value=None), \
                    mock.patch.dict(os.environ, {"JAVA_HOME": tmp}):
                self.assertEqual(protect_apk.find_keytool(), binary)


class PayloadHelpTest(unittest.TestCase):
    def test_help_documents_db_and_optin(self):
        buffer = io.StringIO()
        with contextlib.redirect_stdout(buffer), self.assertRaises(SystemExit):
            protect_apk.parse_args(["--help"])
        text = buffer.getvalue()
        self.assertIn("assets/<hex>.db", text)
        self.assertIn("32-byte", text)
        self.assertIn("OPT-IN", text)
        self.assertNotIn("16-byte .dat", text)
        self.assertIn("%TEMP%", text)
        self.assertIn("shell-dependent", text)


class EocdBoundsTest(unittest.TestCase):
    def test_short_input_has_a_clear_error(self):
        with self.assertRaises(RuntimeError) as ctx:
            protect_apk._find_eocd_offset(b"")
        self.assertIn("too short", str(ctx.exception))


class VerifySchemesTest(unittest.TestCase):
    def test_missing_v3_is_an_error(self):
        out = ("Verified using v1 scheme (JAR signing): true\n"
               "Verified using v2 scheme (APK Signature Scheme v2): true\n")
        with mock.patch.object(protect_apk, "run", return_value=out):
            with self.assertRaises(RuntimeError) as ctx:
                protect_apk.verify_apk(toolchain(), Path("a.apk"))
        self.assertIn("v3", str(ctx.exception))

    def test_all_three_schemes_pass(self):
        out = "".join(
            f"Verified using {s} scheme (x): true\n" for s in ("v1", "v2", "v3"))
        with mock.patch.object(protect_apk, "run", return_value=out):
            self.assertEqual(protect_apk.verify_apk(toolchain(), Path("a.apk")), out)


class _FakePipeline:
    """Copy-only stand-ins for every tool step, so protect() runs offline."""

    def __init__(self):
        self.calls = []

    def _copy(self, src, dst, *args, **kwargs):
        if isinstance(src, protect_apk.Toolchain):
            src, dst = dst, args[0]
        Path(dst).write_bytes(Path(src).read_bytes())

    def patches(self):
        copy = self._copy
        return [
            mock.patch.object(protect_apk, "find_toolchain", return_value=toolchain()),
            mock.patch.object(protect_apk, "strip_signature_files", side_effect=copy),
            mock.patch.object(protect_apk, "read_package_name", return_value="a.b.c"),
            mock.patch.object(protect_apk, "optimize_resources", side_effect=copy),
            mock.patch.object(protect_apk, "restore_manifest_after_optimize", return_value=False),
            mock.patch.object(protect_apk, "add_random_weight_padding",
                              side_effect=lambda s, d, *a: copy(s, d) or {"enabled": False}),
            mock.patch.object(protect_apk, "add_decoy_assets_and_libs",
                              side_effect=lambda s, d: copy(s, d) or {"entries": []}),
            mock.patch.object(protect_apk, "add_fake_dex_decoys",
                              side_effect=lambda s, d: copy(s, d) or {"entries": []}),
            mock.patch.object(protect_apk, "add_metainf_spam",
                              side_effect=lambda s, d: copy(s, d) or {"entries": []}),
            mock.patch.object(protect_apk, "zipalign", side_effect=copy),
            mock.patch.object(protect_apk, "add_long_filename_bomb",
                              side_effect=lambda s, d: copy(s, d) or {"enabled": False}),
            mock.patch.object(protect_apk, "ensure_keystore", return_value=False),
            mock.patch.object(protect_apk, "sign_apk", side_effect=copy),
            mock.patch.object(protect_apk, "verify_apk",
                              return_value="Verified using v1 scheme (x): true\n"),
            mock.patch.object(protect_apk, "write_report", side_effect=lambda out, *a: out.write_text("{}")),
        ]

    @contextlib.contextmanager
    def active(self):
        stack = contextlib.ExitStack()
        for patch in self.patches():
            stack.enter_context(patch)
        with stack:
            yield

    def run(self, src: Path, out: Path, **kwargs) -> str:
        buffer = io.StringIO()
        with self.active(), contextlib.redirect_stdout(buffer):
            protect_apk.protect(
                src, out, None, kwargs.get("work_dir"), kwargs.get("keep_work", False),
                True, None, False, False, False, True, None, 0, True, None, False,
                False, False, None, False, False, False, None, 0, protect_apk.KEY_ALIAS,
                protect_apk.KEY_PASS, False)
        return buffer.getvalue()


class KeepWorkTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.src = Path(self.tmp.name) / "in.apk"
        self.src.write_bytes(b"apk")

    def test_keep_work_dir_survives_and_is_printed(self):
        out = Path(self.tmp.name) / "out.apk"
        pipeline = _FakePipeline()
        buffer = io.StringIO()
        with pipeline.active(), contextlib.redirect_stdout(buffer):
            protect_apk.protect(
                self.src, out, None, None, True, True, None, False, False, False,
                True, None, 0, True, None, False, False, False, None, False,
                False, False, None, 0, protect_apk.KEY_ALIAS, protect_apk.KEY_PASS,
                False)
        text = buffer.getvalue()
        self.assertIn("Work dir: ", text)
        work = Path(text.rsplit("Work dir: ", 1)[1].strip())
        self.addCleanup(lambda: shutil.rmtree(work, ignore_errors=True))
        self.assertTrue(work.is_dir())

    def test_work_dir_flag_is_used_without_temp(self):
        work = Path(self.tmp.name) / "work"
        out = Path(self.tmp.name) / "out.apk"
        pipeline = _FakePipeline()
        buffer = io.StringIO()
        with pipeline.active(), contextlib.redirect_stdout(buffer):
            protect_apk.protect(
                self.src, out, None, work, True, True, None, False, False, False,
                True, None, 0, True, None, False, False, False, None, False,
                False, False, None, 0, protect_apk.KEY_ALIAS, protect_apk.KEY_PASS,
                False)
        self.assertTrue(work.is_dir())
        self.assertNotIn("Work dir: ", buffer.getvalue())


if __name__ == "__main__":
    unittest.main()
