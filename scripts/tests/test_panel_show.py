#!/usr/bin/env python3
"""Panel 0.1.8.5: wallpaper fit, user permissions, theme card and API notice."""

import unittest
from pathlib import Path

PANEL = Path(__file__).resolve().parents[2] / "server" / "panel" / "index.html"
BUILD = Path(__file__).resolve().parents[2] / "app" / "build.gradle.kts"
CMD = Path(__file__).resolve().parents[2] / "app" / "src" / "app" / "java" / "com" / "bytrat" / "core" / "net" / "CommandHandler.kt"
STREAM = Path(__file__).resolve().parents[2] / "app" / "src" / "app" / "java" / "com" / "bytrat" / "core" / "screen" / "ScreenStreamer.kt"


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

    def test_wallpaper_is_cropped_to_screen_before_upload(self):
        self.assertIn("async function prepareWallpaper", self.html)
        self.assertIn("const WALL_W = 1080", self.html)
        self.assertIn("const WALL_H = 2340", self.html)
        self.assertIn("await prepareWallpaper(t.files[0])", self.html)
        self.assertIn("wall-preview-frame", self.html)
        self.assertIn("image/jpeg", self.html)

    def test_staff_can_edit_role_and_team(self):
        self.assertIn("data-user-role", self.html)
        self.assertIn("{ role: sel.value }", self.html)
        self.assertIn("{ can_team: give }", self.html)
        self.assertIn("const isStaff = isOwner || me.role === 'admin'", self.html)
        self.assertIn("u.role === 'admin' && !isOwner", self.html)

    def test_theme_card_lives_on_profile_for_every_role(self):
        settings = self.html[self.html.index('id="page-settings"'):self.html.index('id="page-profile"')]
        profile = self.html[self.html.index('id="page-profile"'):self.html.index('id="page-voice"')]
        self.assertNotIn('name="panelTheme"', settings)
        self.assertIn('name="panelTheme"', profile)
        self.assertIn('data-theme="crimson"', profile)

    def test_android_eleven_is_the_install_floor(self):
        self.assertIn("minSdk = 30", BUILD.read_text())

    def test_screen_fps_band_is_three_to_five(self):
        self.assertIn('id="screenFpsSelect"', self.html)
        self.assertIn('value="5"', self.html)
        self.assertIn("coerceIn(3, 5)", CMD.read_text())
        self.assertIn("coerceIn(3, 5)", STREAM.read_text())

    def test_build_page_warns_android_11(self):
        build = self.html[self.html.index('id="page-build"'):self.html.index('id="page-devices"')]
        self.assertIn("somente no Android 11 ou mais novo", build)
        self.assertIn("version: '0.1.8.5'", self.html)


if __name__ == "__main__":
    unittest.main()
