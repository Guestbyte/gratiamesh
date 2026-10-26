#!/usr/bin/env python3
"""Rewrite markdown links to gitignored docs/private/* to public equivalents."""
from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

PRIVATE_IN_URL = re.compile(
    r"\[[^\]]*\]\((?:\.\./)*(?:docs/)?private/[^)]+\)|"
    r"\[[^\]]*\]\([^)]*docs/private/[^)]+\)"
)

# Whole markdown links whose URL contains docs/private or private/docs
LINK = re.compile(r"\[([^\]]*)\]\(([^)]+)\)")


def public_roadmap_href(from_root: str) -> str:
    if from_root.startswith("docs/"):
        return "../PUBLIC_ROADMAP.md"
    return "PUBLIC_ROADMAP.md"


def open_source_href(from_root: str) -> str:
    if from_root.startswith("docs/"):
        return "OPEN_SOURCE_STRATEGY.md"
    return "docs/OPEN_SOURCE_STRATEGY.md"


def sandbox_href(from_root: str) -> str:
    if from_root.startswith("docs/"):
        return "SANDBOX_PLAN.md"
    return "docs/SANDBOX_PLAN.md"


def rewrite_link(label: str, url: str, from_root: str) -> str:
    if "private" not in url and "docs/private" not in url:
        return f"[{label}]({url})"
    low = (label + url).lower()
    if "murcia" in low or "plan_murcia" in low:
        return f"[{label}]({sandbox_href(from_root)})"
    if any(
        x in url
        for x in (
            "PRODUCT_STRATEGY",
            "PLAN_USE_CASES",
            "informe-go-to-market",
            "TOOLS_SKILLS",
        )
    ):
        return f"[{label}]({open_source_href(from_root)})"
    return f"[{label}]({public_roadmap_href(from_root)})"


def fix_text(text: str, rel: str) -> str:
    def sub_link(m: re.Match[str]) -> str:
        return rewrite_link(m.group(1), m.group(2), rel)

    text = LINK.sub(sub_link, text)

    # Backtick paths (maintainers note — no broken markdown links)
    text = text.replace(
        "`docs/private/TODO.md`",
        "`PUBLIC_ROADMAP.md`",
    )
    text = text.replace("docs/private/TODO.md", "PUBLIC_ROADMAP.md")
    text = text.replace(
        "`docs/private/docs/TODO_DEFERRED.md`",
        "`PUBLIC_ROADMAP.md` (ítems diferidos resumidos)",
    )
    text = text.replace(
        "docs/private/docs/TODO_DEFERRED.md",
        "PUBLIC_ROADMAP.md",
    )
    text = text.replace(
        "`docs/private/docs/PRODUCT_STRATEGY.md`",
        "`docs/OPEN_SOURCE_STRATEGY.md`",
    )
    text = text.replace(
        "docs/private/docs/PRODUCT_STRATEGY.md",
        "docs/OPEN_SOURCE_STRATEGY.md",
    )
    text = text.replace(
        "`docs/private/docs/PLAN_USE_CASES.md`",
        "`PUBLIC_ROADMAP.md`",
    )
    text = text.replace(
        "docs/private/docs/PLAN_USE_CASES.md",
        "PUBLIC_ROADMAP.md",
    )
    text = text.replace(
        "`docs/private/docs/PLAN_MURCIA_AGENT_TOOLS.md`",
        "`docs/SANDBOX_PLAN.md`",
    )
    text = text.replace(
        "docs/private/docs/PLAN_MURCIA_AGENT_TOOLS.md",
        "docs/SANDBOX_PLAN.md",
    )
    # Maintainer-only folder (no URL)
    text = text.replace(
        "repositorio privado / `docs/private/`.",
        "detalle de backlog en equipo (no publicado en el clon OSS).",
    )
    text = text.replace(
        "Detalle de casos de uso: `docs/private/` (privado).",
        "Detalle de casos de uso: ver `PUBLIC_ROADMAP.md` y presets en este repo.",
    )
    text = text.replace(
        "ver informe GTM interno en `docs/private/` (privado).",
        "contacto comercial vía canales del mantenedor (ver `docs/OPEN_SOURCE_STRATEGY.md`).",
    )
    text = text.replace(
        "detalle de producto en `docs/private/` (privado).",
        "detalle de producto en `docs/OPEN_SOURCE_STRATEGY.md` y `PUBLIC_ROADMAP.md`.",
    )
    text = text.replace(
        "Una copia local puede vivir en `docs/private/docs/TOOLS_SKILLS_KNOWLEDGE.md` (carpeta gitignored en este repo).",
        "Documentación extendida de skills/tools puede mantenerse en copia local gitignored (`docs/private/`, solo mantenedores).",
    )
    return text


def main() -> None:
    for path in sorted(ROOT.rglob("*.md")):
        if "docs/private" in path.as_posix():
            continue
        if "node_modules" in path.parts:
            continue
        if path.is_relative_to(ROOT / "legacy"):
            continue
        rel = path.relative_to(ROOT).as_posix()
        original = path.read_text(encoding="utf-8")
        if "private" not in original and "docs/private" not in original:
            continue
        updated = fix_text(original, rel)
        if updated != original:
            path.write_text(updated, encoding="utf-8")
            print("updated", rel)


if __name__ == "__main__":
    main()
