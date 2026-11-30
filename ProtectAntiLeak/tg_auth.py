"""Telegram allowlist policy (no aiogram import, so it is unit-testable)."""

from __future__ import annotations


def parse_allowed_users(raw: str | None) -> set[int]:
    users: set[int] = set()
    for item in (raw or "").split(","):
        item = item.strip()
        if not item:
            continue
        try:
            users.add(int(item))
        except ValueError:
            continue
    return users


def allowed(user_id: int, allowed_users: set[int], allow_any: bool = False) -> bool:
    """Fail closed: an empty allowlist denies everyone unless ``allow_any`` is set."""
    if allow_any:
        return True
    return user_id in allowed_users
