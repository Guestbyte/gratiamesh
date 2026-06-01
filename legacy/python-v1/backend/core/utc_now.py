"""UTC naive para columnas SQLAlchemy `DateTime` sin `timezone=True`."""

from __future__ import annotations

from datetime import datetime, timezone


def utc_now_naive() -> datetime:
    """Momento UTC como datetime naive (sustituto de `datetime.utcnow()` deprecado)."""
    return datetime.now(timezone.utc).replace(tzinfo=None)
