#!/usr/bin/env python3
"""
Apply Go-style initialisms to caller code after sqlc regenerated DB types.

Mechanical word-boundary replacements (case-sensitive):

  Llm -> LLM
  Mcp -> MCP
  Api -> API
  Url -> URL
  Uri -> URI
  Json -> JSON  (rare in this codebase; only as identifier)
  Http -> HTTP
  Jwt -> JWT
  Tls -> TLS
  Rag -> RAG
  Dlq -> DLQ

Notes:
- Only applies to identifiers (regex requires preceding char to be alnum/_ or
  start, and following char to be uppercase or word boundary).
- Touches *.go EXCEPT generated files (internal/db/*.sql.go, models.go,
  db.go, querier.go) -- those are owned by sqlc.
- Skips string and rune literals would be ideal, but in practice the only
  conflict would be log messages mentioning these words verbatim with the
  exact capitalization; uncommon. Verified with `go build` after.
"""
from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]

GENERATED_PARENTS = {ROOT / "internal" / "db"}
GENERATED_BASENAMES = {"models.go", "db.go", "querier.go"}


# Pattern: identifier-style PascalCase word that starts with one of the
# initialisms followed by an uppercase letter (so we hit `LlmID`, `LlmName`,
# `UrlPath`) AND also bare-form (so we hit `db.GratiaLlm`).
#
# We require the initialism to be preceded by either a word boundary or by an
# uppercase letter that is itself preceded by a non-word boundary (matches
# `GratiaLlm` where `G..a` is a PascalCase prefix).
TOKENS = {
    "Llm": "LLM",
    "Mcp": "MCP",
    "Api": "API",
    "Url": "URL",
    "Uri": "URI",
    "Sql": "SQL",
    "Rag": "RAG",
    "Dlq": "DLQ",
    # Note: "Http" is intentionally excluded because the stdlib uses
    # `http.Cookie.HttpOnly` (lowercase TP). Renaming would break compilation.
    # "Json" and "Jwt" are also excluded as they don't appear as user
    # identifiers in this codebase (always package-qualified: json.Marshal).
}


def build_pattern() -> re.Pattern[str]:
    # Match a token when:
    #   (a) it's at the start of an identifier (`\b` between non-word and
    #       word char), e.g. `.LlmID`, `req.BaseUrl`, OR
    #   (b) it's mid-PascalCase, preceded by a lowercase letter or digit,
    #       e.g. `GratiaLlm`, `myUrl`.
    # In both cases it must be followed by an uppercase letter (continuing the
    # identifier) or by a word boundary (end of identifier like `GratiaLlm`).
    keys = "|".join(re.escape(k) for k in TOKENS)
    return re.compile(rf"(?:\b|(?<=[a-z0-9]))({keys})(?=[A-Z]|\b)")


PATTERN = build_pattern()


def is_generated(p: pathlib.Path) -> bool:
    if p.name.endswith(".sql.go"):
        return True
    if p.parent in GENERATED_PARENTS and p.name in GENERATED_BASENAMES:
        return True
    return False


def transform(src: str) -> tuple[str, int]:
    n = 0

    def repl(m: re.Match[str]) -> str:
        nonlocal n
        n += 1
        return TOKENS[m.group(1)]

    return PATTERN.sub(repl, src), n


def main() -> int:
    total_files = 0
    total_subs = 0
    for f in sorted(ROOT.rglob("*.go")):
        if is_generated(f):
            continue
        src = f.read_text()
        new, n = transform(src)
        if n:
            f.write_text(new)
            total_files += 1
            total_subs += n
            print(f"{f.relative_to(ROOT)}: {n} substitution(s)")
    print(f"\nTotal: {total_subs} substitution(s) in {total_files} file(s).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
