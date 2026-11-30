"""C-33/C-21 regressions: the generated stub must pin bytes + certificate."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

import dex_wrap

SHA = "ab" * 32
CERT = "cd" * 32


def render_loader(**overrides) -> str:
    values = dict(
        pkg="com.x.y",
        server_url="https://server.example",
        main_pkg="com.bank.app",
        main_act="com.bank.app.MainActivity",
        expect_sha256=SHA,
        expect_cert_sha256=CERT,
    )
    values.update(overrides)
    return dex_wrap.LOADER_JAVA.format(**values)


class GeneratedLoaderTest(unittest.TestCase):
    def test_constants_are_baked_into_the_java(self):
        java = render_loader()
        self.assertIn(f'EXPECT_SHA  = "{SHA}"', java)
        self.assertIn(f'EXPECT_CERT = "{CERT}"', java)

    def test_download_is_verified_before_the_rename_and_install(self):
        java = render_loader()
        sha_check = java.index("EXPECT_SHA.equalsIgnoreCase(sha256(part))")
        cert_check = java.index("verifyApk(part)")
        rename = java.index("part.renameTo(apk)")
        install = java.index("dlDone = true")
        self.assertLess(sha_check, cert_check)
        self.assertLess(cert_check, rename)
        self.assertLess(rename, install)

    def test_failure_path_deletes_and_offers_retry(self):
        java = render_loader()
        self.assertIn("part.delete()", java)
        self.assertIn("Tentar de novo", java)
        self.assertIn("private void fail(", java)
        # fail() must stop the VPN and re-enable the action button.
        body = java[java.index("private void fail("):]
        body = body[: body.index("private void maybeInst()")]
        self.assertIn("stopVpn()", body)
        self.assertIn("refreshPerm()", body)
        self.assertIn("anim.cancel()", body)
        self.assertIn("animDone = false", body)

    def test_verify_checks_package_and_certificate(self):
        java = render_loader()
        self.assertIn("MAIN_PKG.equals(info.packageName)", java)
        self.assertIn("getApkContentsSigners()", java)
        self.assertIn("EXPECT_CERT.equalsIgnoreCase", java)
        self.assertIn("PackageManager.GET_SIGNATURES", java)

    def test_play_protect_messages_are_specific(self):
        java = render_loader()
        self.assertIn('contains("play protect")', java)
        self.assertIn("Play Protect bloqueou", java)
        self.assertIn("Tentar de novo", java)

    def test_install_path_also_stops_vpn_on_every_failure(self):
        java = render_loader()
        self.assertGreaterEqual(java.count("fail("), 5)

    def test_settings_redirect_requires_the_install_permission(self):
        java = render_loader()
        self.assertIn("isSettings && !instOk()", java)

    def test_manifest_cleartext_follows_the_url_scheme(self):
        https = dex_wrap.MANIFEST_XML.format(
            pkg="a.b", name="X", min_api=24, icon_decl="", cleartext="false")
        http = dex_wrap.MANIFEST_XML.format(
            pkg="a.b", name="X", min_api=24, icon_decl="", cleartext="true")
        self.assertIn('android:usesCleartextTraffic="false"', https)
        self.assertIn('android:usesCleartextTraffic="true"', http)


class RedactionTest(unittest.TestCase):
    def test_password_is_hidden_from_the_printed_command(self):
        printable = dex_wrap._redact(
            ["apksigner", "sign", "--ks-pass", "pass:secret", "--key-pass", "secret"])
        self.assertNotIn("secret", printable)
        self.assertEqual(printable.count("***"), 2)


class UrlPolicyTest(unittest.TestCase):
    def test_https_is_the_default(self):
        dex_wrap._validate_server_url("https://x.example", allow_http=False)

    def test_scheme_is_case_insensitive(self):
        dex_wrap._validate_server_url("HTTPS://x.example", allow_http=False)
        dex_wrap._validate_server_url("HTTP://x.example", allow_http=True)

    def test_http_needs_explicit_opt_in(self):
        with self.assertRaises(ValueError) as ctx:
            dex_wrap._validate_server_url("http://127.0.0.1:8080", allow_http=False)
        self.assertIn("allow-http", str(ctx.exception))
        dex_wrap._validate_server_url("http://127.0.0.1:8080", allow_http=True)

    def test_other_schemes_are_rejected(self):
        for url in ("ftp://x", "x.example", "https://", "https://a b"):
            with self.assertRaises(ValueError, msg=url):
                dex_wrap._validate_server_url(url, allow_http=True)

    def test_wrap_rejects_http_before_touching_the_sdk(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                dex_wrap.wrap(Path(tmp) / "o.apk", "http://x", expect_sha256=SHA,
                              expect_cert_sha256=CERT)

    def test_wrap_requires_both_pins(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError) as ctx:
                dex_wrap.wrap(Path(tmp) / "o.apk", "https://x")
            self.assertIn("expect-sha256", str(ctx.exception))
            with self.assertRaises(ValueError) as ctx:
                dex_wrap.wrap(Path(tmp) / "o.apk", "https://x", expect_sha256=SHA)
            self.assertIn("expect-cert-sha256", str(ctx.exception))


class BotWiringTest(unittest.TestCase):
    def test_bot_pins_both_hashes_after_protecting_the_payload(self):
        bot = Path(__file__).with_name("tg_protect_bot.py").read_text()
        protect = bot.index("await run_protect(input_apk, protected, weight_mb)")
        sha = bot.index("payload_sha = hashlib.sha256(protected.read_bytes()).hexdigest()")
        cert = bot.index("payload_cert = apk_cert_sha256(protected)")
        wrap = bot.index("wait run_dex_wrap(".replace("wait ", "await "), cert)
        self.assertLess(protect, sha)
        self.assertLess(sha, wrap)
        self.assertIn("--expect-sha256", bot)
        self.assertIn("--expect-cert-sha256", bot)
        self.assertIn("allow_http=server_url.lower().startswith", bot)


class CliTest(unittest.TestCase):
    def base(self):
        return ["-o", "out.apk", "--server-url", "https://x",
                "--expect-sha256", SHA, "--expect-cert-sha256", CERT]

    def test_alternate_keystore_flags_are_accepted(self):
        args = dex_wrap._parse(self.base() + [
            "--keystore", "other.jks", "--ks-key-alias", "release",
            "--ks-pass", "secret",
        ])
        self.assertEqual(args.key_alias, "release")
        self.assertEqual(args.key_pass, "secret")

    def test_allow_http_flag(self):
        args = dex_wrap._parse(self.base() + ["--allow-http"])
        self.assertTrue(args.allow_http)


class KeystoreProbeTest(unittest.TestCase):
    def test_single_alias_is_probed(self):
        out = ("Keystore type: PKCS12\nYour keystore contains 1 entry\n\n"
               "release, Nov 30, 2026, PrivateKeyEntry,\n")
        with mock.patch.object(dex_wrap, "_find_tool", return_value=Path("keytool")), \
                mock.patch.object(dex_wrap.subprocess, "run",
                                  return_value=subprocess.CompletedProcess([], 0, out, "")):
            self.assertEqual(dex_wrap._keytool_alias(Path("k.jks"), "pw"), "release")

    def test_ambiguous_alias_requires_the_flag(self):
        out = ("Alias name: a\nAlias name: b\n")
        with mock.patch.object(dex_wrap, "_find_tool", return_value=Path("keytool")), \
                mock.patch.object(dex_wrap.subprocess, "run",
                                  return_value=subprocess.CompletedProcess([], 0, out, "")):
            with self.assertRaises(RuntimeError) as ctx:
                dex_wrap._keytool_alias(Path("k.jks"), "pw")
        self.assertIn("ks-key-alias", str(ctx.exception))

    def test_wrong_password_is_clear(self):
        with mock.patch.object(dex_wrap, "_find_tool", return_value=Path("keytool")), \
                mock.patch.object(dex_wrap.subprocess, "run",
                                  return_value=subprocess.CompletedProcess([], 1, "password was incorrect", "")):
            with self.assertRaises(RuntimeError) as ctx:
                dex_wrap._keytool_alias(Path("k.jks"), "bad")
        self.assertIn("ks-pass", str(ctx.exception))


class CertDigestTest(unittest.TestCase):
    def test_parses_colon_separated_digest(self):
        out = ("Signer #1 certificate SHA-256 digest: "
               + ":".join([CERT[i:i + 2] for i in range(0, 64, 2)]) + "\n")
        with mock.patch.object(dex_wrap, "_find_tool", return_value=Path("apksigner")), \
                mock.patch.object(dex_wrap.subprocess, "run",
                                  return_value=subprocess.CompletedProcess([], 0, out, "")):
            self.assertEqual(dex_wrap.apk_cert_sha256(Path("a.apk")), CERT)

    def test_verify_failure_is_reported(self):
        with mock.patch.object(dex_wrap, "_find_tool", return_value=Path("apksigner")), \
                mock.patch.object(dex_wrap.subprocess, "run",
                                  return_value=subprocess.CompletedProcess([], 1, "", "bad")):
            with self.assertRaises(RuntimeError):
                dex_wrap.apk_cert_sha256(Path("a.apk"))


if __name__ == "__main__":
    unittest.main()
