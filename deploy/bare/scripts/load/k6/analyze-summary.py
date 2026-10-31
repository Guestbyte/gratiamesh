#!/usr/bin/env python3
"""Detailed report from k6 --summary-export JSON."""
import json
import re
import sys
from pathlib import Path


def pct(d, key, default=0):
    if key in d and d[key] is not None:
        return float(d[key])
    if key == "p(99)" and "p(99)" not in d:
        return float(d.get("p(95)", d.get("med", default)) or default)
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
        return (fail["fails"] / tot) if tot else 0.0
    return 0.0


def parse_tagged_metrics(m, prefix):
    rows = []
    for name, metric in m.items():
        if not name.startswith(prefix):
            continue
        v = metric if isinstance(metric, dict) and "med" in metric else metric_values(m, name)
        tag = name
        if "{" in name:
            tag = name.split("{", 1)[1].rstrip("}")
        rows.append((tag, v))
    rows.sort(key=lambda x: -pct(x[1], "p(95)"))
    return rows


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
    setup = data.get("setup_data") or {}

    lines = [
        "# k6 load analysis",
        f"Source: `{path}`",
        f"Max VU (setup): {setup.get('maxVu', '?')}",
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
        "## Iteration duration",
        f"p50 {pct(it,'med'):.1f} ms · p90 {pct(it,'p(90)'):.1f} ms · p95 {pct(it,'p(95)'):.1f} ms · p99 {pct(it,'p(99)'):.1f} ms · max {pct(it,'max'):.1f} ms",
        "",
        "## Per-endpoint (`ep_ms` trend)",
    ]
    ep_rows = parse_tagged_metrics(m, "ep_ms{")
    if ep_rows:
        lines += [
            "| tag | p50 | p90 | p95 | p99 | max |",
            "|-----|-----|-----|-----|-----|-----|",
        ]
        for tag, v in ep_rows:
            short = tag
            m_ep = re.search(r"endpoint:([^,}]+)", tag)
            if m_ep:
                short = m_ep.group(1)
            lines.append(
                f"| {short} | {pct(v,'med'):.0f} | {pct(v,'p(90)'):.0f} | {pct(v,'p(95)'):.0f} | {pct(v,'p(99)'):.0f} | {pct(v,'max'):.0f} |"
            )
    else:
        lines.append("_No ep_ms tags in export._")

    fail_rows = parse_tagged_metrics(m, "http_status_fail{")
    lines += ["", "## HTTP failures by endpoint/status"]
    if fail_rows:
        lines += ["| tag | count |", "|-----|-------|"]
        for tag, v in sorted(fail_rows, key=lambda x: -float(x[1].get("count", 0))):
            lines.append(f"| {tag} | {v.get('count', 0):.0f} |")
    else:
        lines.append("_None recorded._")

    lines += ["", "## Checks (failures only)", "| check | pass | fail |", "|-------|------|------|"]
    any_fail = False
    for name, c in sorted(checks.items()):
        if not name.endswith(" status"):
            continue
        f = c.get("fails", 0)
        if f:
            any_fail = True
        lines.append(f"| {name.replace(' status','')} | {c.get('passes',0)} | {f} |")
    if not any_fail:
        lines.append("| _all checks passed_ | | |")

    out = Path(sys.argv[2] if len(sys.argv) > 2 else "/opt/cursor/artifacts/load-test/load-analysis.md")
    out.write_text("\n".join(lines) + "\n")
    print(out.read_text())


if __name__ == "__main__":
    main()
