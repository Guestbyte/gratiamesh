#!/usr/bin/env python3
"""Parse k6 summary JSON and print latency percentiles."""
import json
import sys
from pathlib import Path

def main():
    path = Path(sys.argv[1] if len(sys.argv) > 1 else "/opt/cursor/artifacts/load-test/k6-summary.json")
    data = json.loads(path.read_text())
    m = data.get("metrics", {})
    dur = m.get("http_req_duration", {}).get("values", {})
    failed = m.get("http_req_failed", {}).get("values", {})
    reqs = m.get("http_reqs", {}).get("values", {})
    print(f"file: {path}")
    print(
        "http_req_duration (ms): "
        f"avg={dur.get('avg', 0):.1f} "
        f"p50={dur.get('p(50)', 0):.1f} "
        f"p90={dur.get('p(90)', 0):.1f} "
        f"p95={dur.get('p(95)', 0):.1f} "
        f"p99={dur.get('p(99)', 0):.1f} "
        f"max={dur.get('max', 0):.1f}"
    )
    print(f"http_req_failed: {(failed.get('rate', 0) * 100):.2f}%")
    print(f"http_reqs: count={reqs.get('count', 0)} rate={reqs.get('rate', 0):.2f}/s")
    for name, metric in sorted(m.items()):
        if name.startswith("http_req_duration{") or "scenario" in name:
            v = metric.get("values", {})
            if "p(99)" in v:
                print(f"  {name}: p50={v.get('p(50)',0):.1f} p99={v.get('p(99)',0):.1f}")

if __name__ == "__main__":
    main()
