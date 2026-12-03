#!/usr/bin/env python3
"""Panel 0.1.8: role gates, CARTO tiles, profile photo and Show card."""

import unittest
from pathlib import Path

PANEL = Path(__file__).resolve().parents[2] / "server" / "panel" / "index.html"


class PanelShowTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.html = PANEL.read_text()

    def test_staff_pages_are_role_gated_in_nav_and_router(self):
        self.assertIn("nav-show", self.html)
        self.assertIn("['users', 'logs', 'debug', 'team'].includes(hash) && role && !staff", self.html)
        self.assertIn("hash === 'show' && role === 'trafer'", self.html)
        self.assertIn("const staff = role === 'owner' || role === 'admin'", self.html)
        self.assertIn("?.remove()", self.html)

    def test_map_uses_carto_with_attribution(self):
        self.assertIn("server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base", self.html)
        self.assertNotIn("tile.openstreetmap.org", self.html)
        self.assertIn("Esri", self.html)

    def test_profile_accepts_png_and_jpeg(self):
        self.assertIn('accept="image/png,image/jpeg"', self.html)
        self.assertIn("/api/profile/avatar", self.html)
        self.assertIn("2 * 1024 * 1024", self.html)

    def test_show_persists_amount_currency_and_phrase(self):
        self.assertIn("id=\"showCanvas\"", self.html)
        self.assertIn("amount_cents: payload.amount_cents", self.html)
        self.assertIn("currency: payload.currency", self.html)
        self.assertIn("phrase: payload.phrase", self.html)

    def test_first_login_picker_offers_six_presets(self):
        self.assertIn('id="avatarPickerModal"', self.html)
        self.assertIn('data-preset="rat-6.png"', self.html)
        self.assertIn("/api/profile/avatar/preset", self.html)
        self.assertIn("byteratAvatarPrompted:", self.html)
        self.assertEqual(self.html.count('class="avatar-picker-opt"'), 6)

    def test_telegram_advice_shows_while_unbound(self):
        self.assertIn('id="tgAdvice"', self.html)
        self.assertIn("/api/telegram/link", self.html)
        self.assertIn("tgAdviceDismissed", self.html)
        self.assertIn("maybeRecommendTg();", self.html)

    def test_show_exports_image(self):
        self.assertIn("id=\"showDownload\"", self.html)
        self.assertIn("byterat-show-", self.html)
        self.assertIn("ClipboardItem", self.html)


if __name__ == "__main__":
    unittest.main()
