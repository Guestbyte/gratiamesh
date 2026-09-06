#!/usr/bin/env python3
"""Verify Grafana Official dashboards ConfigMap matches chart source files.

Usage:
  kubectl get cm ... -o jsonpath='{.data}' | verify-official-dashboards-cm.py [dashboards_dir]

If dashboards_dir is omitted, only checks that the 6 Official keys exist.
If provided (e.g. deploy/observability/dashboards), also asserts uid, title,
and panel count match the JSON files that a fresh install would provision.
"""
from __future__ import annotations

import json
import sys
from pathlib import Path

EXPECTED = (
    "overview.json",
    "ciso.json",
    "finops.json",
    "education.json",
    "data-engineer.json",
    "agent.json",
)


def main() -> int:
    dash_dir = Path(sys.argv[1]).resolve() if len(sys.argv) > 1 else None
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

    errors: list[str] = []
    for k in EXPECTED:
        body = data.get(k) or ""
        try:
            cm = json.loads(body)
        except json.JSONDecodeError as exc:
            errors.append(f"{k}: ConfigMap body is not JSON ({exc})")
            continue
        uid = cm.get("uid") or ""
        title = cm.get("title") or ""
        panels = len(cm.get("panels") or [])
        if not uid.startswith("gratiamesh-"):
            errors.append(f"{k}: unexpected uid {uid!r}")
        if dash_dir is None:
            continue
        src_path = dash_dir / k
        if not src_path.is_file():
            errors.append(f"{k}: missing source file {src_path}")
            continue
        src = json.loads(src_path.read_text(encoding="utf-8"))
        if src.get("uid") != uid:
            errors.append(f"{k}: uid CM={uid!r} file={src.get('uid')!r}")
        if src.get("title") != title:
            errors.append(f"{k}: title CM={title!r} file={src.get('title')!r}")
        src_panels = len(src.get("panels") or [])
        if src_panels != panels:
            errors.append(f"{k}: panels CM={panels} file={src_panels}")

    if errors:
        print("ERROR: Official dashboards ConfigMap drift vs fresh-install source:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1

    if dash_dir:
        print(
            f"[verify-official-dashboards] OK — {len(EXPECTED)} Official match {dash_dir} "
            f"(uid/title/panel count)"
        )
    else:
        print(f"[verify-official-dashboards] OK — {len(EXPECTED)} Official JSON keys in ConfigMap")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
