import sys
import unittest
from pathlib import Path
from xml.etree import ElementTree

sys.path.insert(0, str(Path(__file__).resolve().parent))

import dex_wrap


class EscapeTest(unittest.TestCase):
    def test_java_literal_escapes_quotes_and_backslashes(self):
        self.assertEqual(dex_wrap._java_string('https://x/"; bad\\'),
                         'https://x/\\"; bad\\\\')
        self.assertEqual(dex_wrap._java_string("a\nb\tc"), "a\\nb\\tc")

    def test_xml_text_escapes_markup(self):
        self.assertEqual(dex_wrap._xml_text('Cash & "Cia" <x>'),
                         'Cash &amp; &quot;Cia&quot; &lt;x&gt;')

    def test_build_tools_sort_is_numeric(self):
        names = ["9.0.0", "34.0.0", "33.0.1"]
        names.sort(key=dex_wrap._version_key, reverse=True)
        self.assertEqual(names, ["34.0.0", "33.0.1", "9.0.0"])

    def test_manifest_with_special_label_is_valid_xml(self):
        manifest = dex_wrap.MANIFEST_XML.format(
            pkg="com.x.y", name=dex_wrap._xml_text('Cash & "Cia" <x>'),
            min_api=24, icon_decl="", cleartext="false",
        )
        root = ElementTree.fromstring(manifest)
        self.assertEqual(root.find("application").get(
            "{http://schemas.android.com/apk/res/android}label"), 'Cash & "Cia" <x>')

    def test_manifest_declares_data_sync_permission(self):
        manifest = dex_wrap.MANIFEST_XML.format(
            pkg="com.x.y", name="X", min_api=24, icon_decl="", cleartext="false")
        self.assertIn(
            'android.permission.FOREGROUND_SERVICE_DATA_SYNC', manifest)

    def test_loader_java_keeps_a_valid_server_literal(self):
        java = dex_wrap.LOADER_JAVA.format(
            pkg="com.x.y",
            server_url=dex_wrap._java_string('https://x/"; bad\\'),
            main_pkg="com.bank",
            main_act=".Main",
            expect_sha256="ab" * 32,
            expect_cert_sha256="cd" * 32,
        )
        self.assertIn('private static final String SERVER   = "https://x/\\"; bad\\\\";', java)


if __name__ == "__main__":
    unittest.main()
