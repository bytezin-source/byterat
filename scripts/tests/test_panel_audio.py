#!/usr/bin/env python3
"""Panel audio tab: one-shot/loop choice must reach the play_sound command."""

import unittest
from pathlib import Path

PANEL = Path(__file__).resolve().parents[2] / "server" / "panel" / "index.html"


class PanelAudioTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.html = PANEL.read_text()

    def test_audio_tab_exists(self):
        self.assertIn(":audio", self.html)
        self.assertIn("function audioTabHtml", self.html)

    def test_mode_switch_and_loop_payload(self):
        self.assertIn("data-sound-mode", self.html)
        self.assertIn("soundLoop", self.html)
        self.assertIn("loop: !!st.soundLoop", self.html)

    def test_audio_accepts_common_containers(self):
        self.assertIn(".m4a", self.html)
        self.assertIn(".ogg", self.html)

    def test_stop_command_survives(self):
        self.assertIn("action: 'stop_sound'", self.html)


if __name__ == "__main__":
    unittest.main()
