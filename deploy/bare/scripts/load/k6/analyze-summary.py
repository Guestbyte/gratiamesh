#!/usr/bin/env python3
"""Detailed report from k6 --summary-export JSON."""
import json
import sys
from pathlib import Path


def pct(d, key, default=0):
    return float(d.get(key, d.get("med", default)) or default)


def metric_values(m, key):
    raw = m.get(key, {})
    if isinstance(raw, dict) and "values" in raw:
        return raw["values"]
    return raw if isinstance(raw, dict) else {}


def fail_rate(fail):
    if "rate" in fail:
        return float(fail["rate"])
    if "value" in fail:
        return float(fail["value"])
    if "passes" in fail and "fails" in fail:
        tot = fail["passes"] + fail["fails"]
        return (fail["passes"] / tot) if tot else 0.0
    return 0.0


def main():
    path = Path(sys.argv[1] if len(sys.argv) > 1 else "/opt/cursor/artifacts/load-test/k6-summary-export.json")
    data = json.loads(path.read_text())
    m = data.get("metrics", data)
    checks = data.get("root_group", {}).get("checks", {})

    dur = metric_values(m, "http_req_duration")
    wait = metric_values(m, "http_req_waiting")
    it = metric_values(m, "iteration_duration")
    fail = metric_values(m, "http_req_failed")
    reqs = metric_values(m, "http_reqs")
    iters = metric_values(m, "iterations")
    vus = metric_values(m, "vus_max")
    chk = metric_values(m, "checks")

    lines = [
        "# k6 load analysis",
        f"Source: `{path}`",
        "",
        "## Global HTTP",
        "| Metric | Value |",
        "|--------|-------|",
        f"| Requests | {reqs.get('count', 0):.0f} @ {reqs.get('rate', 0):.1f}/s |",
        f"| Iterations | {iters.get('count', 0):.0f} @ {iters.get('rate', 0):.1f}/s |",
        f"| Max VUs | {vus.get('max', vus.get('value', '?'))} |",
        f"| HTTP failed | {fail_rate(fail)*100:.2f}% |",
        f"| Checks failed | {chk.get('fails', 0)} |",
        f"| p50 | {pct(dur, 'med'):.1f} ms |",
        f"| p90 | {pct(dur, 'p(90)'):.1f} ms |",
        f"| p95 | {pct(dur, 'p(95)'):.1f} ms |",
        f"| p99 | {pct(dur, 'p(99)'):.1f} ms |",
        f"| max | {pct(dur, 'max'):.1f} ms |",
        f"| avg | {pct(dur, 'avg'):.1f} ms |",
        "",
        "## TTFB (http_req_waiting)",
        f"p50 {pct(wait,'med'):.1f} ms · p95 {pct(wait,'p(95)'):.1f} ms · p99 {pct(wait,'p(99)'):.1f} ms · max {pct(wait,'max'):.1f} ms",
        "",
        "## Iteration duration (full scenario loop)",
        f"p50 {pct(it,'med'):.1f} ms · p90 {pct(it,'p(90)'):.1f} ms · p95 {pct(it,'p(95)'):.1f} ms · p99 {pct(it,'p(99)'):.1f} ms · max {pct(it,'max'):.1f} ms",
        "",
        "## Per-endpoint latency (tags)",
    ]
    tagged = []
    for name, metric in m.items():
        if not name.startswith("http_req_duration{") or "expected_response" in name:
            continue
        v = metric_values(m, name) if name in m else metric.get("values", metric)
        tagged.append((name, v))
    tagged.sort(key=lambda x: -pct(x[1], "p(95)"))
    if tagged:
        lines += [
            "| endpoint | p50 | p90 | p95 | p99 | max |",
            "|----------|-----|-----|-----|-----|-----|",
        ]
        for name, v in tagged:
            short = name.split("endpoint:")[-1].rstrip("}") if "endpoint:" in name else name
            lines.append(
                f"| {short} | {pct(v,'med'):.0f} | {pct(v,'p(90)'):.0f} | {pct(v,'p(95)'):.0f} | {pct(v,'p(99)'):.0f} | {pct(v,'max'):.0f} |"
            )
    else:
        lines.append("_No endpoint tags in this export._")

    lines += ["", "## Checks", "| check | pass | fail |", "|-------|------|------|"]
    for name, c in sorted(checks.items()):
        if not name.endswith(" status"):
            continue
        lines.append(f"| {name.replace(' status','')} | {c.get('passes',0)} | {c.get('fails',0)} |")

    out = Path(sys.argv[2] if len(sys.argv) > 2 else "/opt/cursor/artifacts/load-test/load-analysis.md")
    out.write_text("\n".join(lines) + "\n")
    print(out.read_text())


if __name__ == "__main__":
    main()
