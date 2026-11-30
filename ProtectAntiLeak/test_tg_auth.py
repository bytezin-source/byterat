import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

from tg_auth import allowed, parse_allowed_users


class AllowlistTest(unittest.TestCase):
    def test_empty_allowlist_is_fail_closed(self):
        self.assertFalse(allowed(123, set()))
        self.assertTrue(allowed(123, set(), allow_any=True))

    def test_members_only(self):
        users = {1, 2}
        self.assertTrue(allowed(2, users))
        self.assertFalse(allowed(3, users))

    def test_parse_ignores_blanks_and_garbage(self):
        self.assertEqual(parse_allowed_users(" 1, ,2, x ,3 "), {1, 2, 3})
        self.assertEqual(parse_allowed_users(None), set())


if __name__ == "__main__":
    unittest.main()
