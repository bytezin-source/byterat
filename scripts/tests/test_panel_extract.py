#!/usr/bin/env python3
"""C-32: panel extraction survives </script> inside template literals."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import panel_js


class ExtractTest(unittest.TestCase):
    def write(self, text: str) -> Path:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "index.html"
        path.write_text(text)
        return path

    def test_template_line_does_not_end_extraction(self):
        path = self.write(
            "<html><script>\n"
            "const t = `\n</script>\n`;\n"
            "const y = 2;\n"
            "</script>\n</html>\n"
        )
        out = panel_js.extract(path)
        self.assertIn("const y = 2;", out)
        self.assertEqual(out.count("</script>"), 1)

    def test_regex_after_return_does_not_end_extraction(self):
        path = self.write(
            "<script>\n"
            "function f() { return /<\\/script>/; }\n"
            "const b = 2;\n"
            "</script>"
        )
        out = panel_js.extract(path)
        self.assertIn("const b = 2;", out)

    def test_string_and_comments_are_ignored(self):
        path = self.write(
            "<script>\n"
            "const a = '</script>';\n"
            "// </script>\n"
            "const b = 1;\n"
            "</script>"
        )
        self.assertIn("const b = 1;", panel_js.extract(path))

    def test_missing_start_marker_is_clear(self):
        path = self.write("<html></html>")
        with self.assertRaises(panel_js.PanelExtractError) as ctx:
            panel_js.extract(path)
        self.assertIn("<script>", str(ctx.exception))

    def test_missing_end_marker_is_clear(self):
        path = self.write("<script>\nconst a = 1;\n")
        with self.assertRaises(panel_js.PanelExtractError) as ctx:
            panel_js.extract(path)
        self.assertIn("</script>", str(ctx.exception))

    def test_parallel_runs_do_not_share_a_temp_file(self):
        scripts = Path(__file__).resolve().parent.parent
        script = scripts / "panel_js.py"
        src = self.write("<script>\nconst a = 1;\n</script>\n")
        with tempfile.TemporaryDirectory() as tmp:
            procs = [
                subprocess.Popen([sys.executable, str(script), str(src), f"{tmp}/a{i}.js"])
                for i in range(4)
            ]
            self.assertEqual([p.wait() for p in procs], [0, 0, 0, 0])
            for i in range(4):
                self.assertIn("const a = 1;", Path(tmp, f"a{i}.js").read_text())


if __name__ == "__main__":
    unittest.main()
