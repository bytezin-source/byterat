"""Shared protection policy flags.

The ZIP local-header spoof slows static analysis but Play Protect's verifier
reads those headers and aborts the install with
INSTALL_FAILED_VERIFICATION_FAILURE. Keep it disabled until a verifier-safe
variant is proven. Mirror of zipHeaderSpoofEnabled in server/builder.go; see
docs/operations/play-protect.md.
"""

ZIP_HEADER_SPOOF_ENABLED = False


def zip_header_spoof_args() -> list[str]:
    """Extra protect_apk.py args for the current spoof policy."""
    return [] if ZIP_HEADER_SPOOF_ENABLED else ["--no-zip-header-spoof"]
