#!/usr/bin/env python3
"""Verify live Grafana SQLite Official dashboards match source JSON (fresh-install parity)."""
from __future__ import annotations

import json
import sqlite3
import sys
from pathlib import Path

EXPECTED_FILES = (
    "overview.json",
    "ciso.json",
    "finops.json",
    "education.json",
    "data-engineer.json",
    "agent.json",
)


def main() -> int:
    if len(sys.argv) < 3:
        print(f"Usage: {sys.argv[0]} grafana.db dashboards_dir", file=sys.stderr)
        return 2
    db_path = Path(sys.argv[1])
    dash_dir = Path(sys.argv[2])
    if not db_path.is_file():
        print(f"ERROR: missing db {db_path}", file=sys.stderr)
        return 1

    conn = sqlite3.connect(str(db_path))
    rows = conn.execute(
        "SELECT uid, title FROM dashboard WHERE is_folder=0 AND uid LIKE 'gratiamesh-%'"
    ).fetchall()
    live = {uid: title for uid, title in rows}
    orphans = conn.execute(
        "SELECT count(*) FROM dashboard_provisioning "
        "WHERE dashboard_id NOT IN (SELECT id FROM dashboard)"
    ).fetchone()[0]
    conn.close()

    errors: list[str] = []
    if orphans:
        errors.append(f"{orphans} orphan dashboard_provisioning row(s)")

    expected_uids: set[str] = set()
    for name in EXPECTED_FILES:
        src = json.loads((dash_dir / name).read_text(encoding="utf-8"))
        uid = src["uid"]
        title = src["title"]
        expected_uids.add(uid)
        if uid not in live:
            errors.append(f"missing live dashboard uid={uid} ({title})")
        elif live[uid] != title:
            errors.append(f"uid={uid} live title={live[uid]!r} expected={title!r}")

    extra = sorted(set(live) - expected_uids)
    if extra:
        errors.append(f"unexpected Official uids in live DB: {extra}")

    if errors:
        print("ERROR: live Grafana Official drift vs fresh-install source:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        print(f"  live={live}", file=sys.stderr)
        return 1

    print(
        f"[verify-official-dashboards-live] OK — {len(expected_uids)} Official "
        f"uids/titles match {dash_dir}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
