#!/usr/bin/env python3
"""Verify Grafana Official dashboards ConfigMap has the expected JSON keys."""
from __future__ import annotations

import json
import sys

EXPECTED = (
    "overview.json",
    "ciso.json",
    "finops.json",
    "education.json",
    "data-engineer.json",
    "agent.json",
)


def main() -> int:
    raw = sys.stdin.read().strip()
    if not raw:
        print("ERROR: empty ConfigMap .data", file=sys.stderr)
        return 1
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as exc:
        print(f"ERROR: invalid JSON from kubectl: {exc}", file=sys.stderr)
        return 1
    keys = set(data.keys())
    missing = [k for k in EXPECTED if k not in keys]
    if missing:
        print(f"ERROR: Grafana dashboards ConfigMap missing: {missing}", file=sys.stderr)
        print(f"  present: {sorted(keys)}", file=sys.stderr)
        return 1
    for k in EXPECTED:
        body = data.get(k) or ""
        if '"uid"' not in body and "'uid'" not in body:
            print(f"ERROR: {k} looks empty / not a dashboard JSON", file=sys.stderr)
            return 1
    print(f"[verify-official-dashboards] OK — {len(EXPECTED)} Official JSON keys in ConfigMap")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
