import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import protect_policy


class ZipHeaderSpoofPolicyTest(unittest.TestCase):
    def test_disabled_policy_passes_the_disable_flag(self):
        # Play Protect rejects the spoof; every bot build must turn it off.
        self.assertFalse(protect_policy.ZIP_HEADER_SPOOF_ENABLED)
        self.assertEqual(protect_policy.zip_header_spoof_args(),
                         ["--no-zip-header-spoof"])

    def test_enabled_policy_passes_nothing(self):
        old = protect_policy.ZIP_HEADER_SPOOF_ENABLED
        try:
            protect_policy.ZIP_HEADER_SPOOF_ENABLED = True
            self.assertEqual(protect_policy.zip_header_spoof_args(), [])
        finally:
            protect_policy.ZIP_HEADER_SPOOF_ENABLED = old


if __name__ == "__main__":
    unittest.main()
