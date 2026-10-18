#!/usr/bin/env python3
"""
One-shot refactor: replace manual JSON error responses with the httpx helper.

Transformations (line-by-line, regex-based; verified against `go build`
afterwards):

1) Static message:
     http.Error(w, `{"error":"MSG"}`, STATUS)
     -> httpx.WriteError(w, STATUS, "MSG")

2) Internal (5xx) with err.Error() concatenated:
     http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
     -> httpx.WriteInternalError(w, "<pkg>/<file>", err)

3) Other status with err.Error() concatenated (4xx, etc.):
     http.Error(w, `{"error":"`+err.Error()+`"}`, STATUS)
     -> httpx.WriteErrorFromErr(w, STATUS, err)

Also injects the httpx import if missing.
Does NOT touch *_test.go.
"""
from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]  # gratia-backend
TARGET_DIRS = [
    ROOT / "internal" / "handlers",
    ROOT / "internal" / "auth",
    ROOT / "internal" / "docs",
]

IMPORT_LINE = '\t"gratia/internal/httpx"'

RE_STATIC = re.compile(
    r'http\.Error\(\s*w\s*,\s*`\{"error":"(?P<msg>[^"`]*)"\}`\s*,\s*(?P<status>[A-Za-z0-9_.]+)\s*\)'
)

RE_ERR_INTERNAL = re.compile(
    r'http\.Error\(\s*w\s*,\s*`\{"error":"`\+\s*err\.Error\(\)\s*\+`"\}`\s*,\s*http\.StatusInternalServerError\s*\)'
)

RE_ERR_OTHER = re.compile(
    r'http\.Error\(\s*w\s*,\s*`\{"error":"`\+\s*err\.Error\(\)\s*\+`"\}`\s*,\s*(?P<status>[A-Za-z0-9_.]+)\s*\)'
)


def ensure_import(src: str) -> str:
    if '"gratia/internal/httpx"' in src:
        return src
    # find the existing gratia/internal import group and add ours alphabetically.
    m = re.search(r'\n(\t"gratia/internal/[^"]+"\n)+', src)
    if m:
        block = m.group(0)
        imports = sorted(set(block.strip().split("\n") + [IMPORT_LINE]))
        new_block = "\n" + "\n".join(imports) + "\n"
        return src[: m.start()] + new_block + src[m.end() :]
    # fallback: inject after the first "import (" block.
    m = re.search(r"import \(\n", src)
    if m:
        return src[: m.end()] + IMPORT_LINE + "\n" + src[m.end() :]
    return src


def transform(src: str, ctx: str) -> tuple[str, int]:
    n = 0

    def repl_internal(_m: re.Match[str]) -> str:
        nonlocal n
        n += 1
        return f'httpx.WriteInternalError(w, "{ctx}", err)'

    def repl_other(m: re.Match[str]) -> str:
        nonlocal n
        n += 1
        return f"httpx.WriteErrorFromErr(w, {m.group('status')}, err)"

    def repl_static(m: re.Match[str]) -> str:
        nonlocal n
        n += 1
        # escape quotes if any (none expected because regex disallows ")
        msg = m.group("msg").replace('"', '\\"')
        return f'httpx.WriteError(w, {m.group("status")}, "{msg}")'

    src = RE_ERR_INTERNAL.sub(repl_internal, src)
    src = RE_ERR_OTHER.sub(repl_other, src)
    src = RE_STATIC.sub(repl_static, src)
    if n:
        src = ensure_import(src)
    return src, n


def main() -> int:
    total_files = 0
    total_subs = 0
    for d in TARGET_DIRS:
        if not d.exists():
            continue
        for f in sorted(d.glob("*.go")):
            if f.name.endswith("_test.go"):
                continue
            src = f.read_text()
            ctx = f"{d.name}/{f.stem}"
            new, n = transform(src, ctx)
            if n:
                f.write_text(new)
                total_files += 1
                total_subs += n
                print(f"{f.relative_to(ROOT)}: {n} substitution(s)")
    print(f"\nTotal: {total_subs} substitution(s) in {total_files} file(s).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
