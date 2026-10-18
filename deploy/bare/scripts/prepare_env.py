#!/usr/bin/env python3
"""Build deploy/bare/.env without reintroducing weak JWT defaults."""

from __future__ import annotations

import os
import re
import secrets
import tempfile
from pathlib import Path

_WEAK_MARKERS = (
    "change-me",
    "changeme",
    "change-in-prod",
    "dev-secret",
    "prod-local",
    "example",
    "placeholder",
    "replace-this",
)
_PROVIDER_PREFIXES = (
    "OPENROUTER_",
    "OPENAI_",
    "ANTHROPIC_",
    "GOOGLE_",
    "LANGSMITH_",
    "LANGFUSE_",
)


def is_strong_jwt_secret(secret: str) -> bool:
    normalized = secret.strip().lower()
    return len(normalized) >= 32 and not any(marker in normalized for marker in _WEAK_MARKERS)


def _read_env_value(path: Path, key: str) -> str:
    if not path.is_file():
        return ""
    prefix = f"{key}="
    found = ""
    for line in path.read_text().splitlines():
        if line.startswith(prefix):
            found = line[len(prefix) :].strip().strip("\"'")
    return found


def _put_env_value(text: str, key: str, value: str) -> str:
    prefix = f"{key}="
    lines = text.splitlines()
    replaced = False
    result = []
    for line in lines:
        if line.startswith(prefix):
            if not replaced:
                result.append(f"{key}={value}")
                replaced = True
            continue
        result.append(line)
    if not replaced:
        result.append(f"{key}={value}")
    return "\n".join(result) + "\n"


def _provider_lines(root_env: Path) -> list[str]:
    if not root_env.is_file():
        return []
    return [
        line
        for line in root_env.read_text().splitlines()
        if line and not line.lstrip().startswith("#") and line.startswith(_PROVIDER_PREFIXES)
    ]


_PRESERVE_ENV_KEYS = (
    "GRATIA_PUBLIC_HOST",
    "BARE_USE_RELEASE_BINARIES",
    "GRATIA_COOKIE_SECURE",
    "AI_MEMORY_ROOT_TOKEN",
    "AI_MEMORY_TOKEN_PEPPER",
    "AI_MEMORY_EMBEDDING_PROVIDER",
    "GRATIA_AI_MEMORY_URL",
)


def _merge_preserved_keys(text: str, target: Path) -> str:
    if not target.is_file():
        return text
    for key in _PRESERVE_ENV_KEYS:
        val = _read_env_value(target, key)
        if val:
            text = _put_env_value(text, key, val)
    return text


def prepare_env(example: Path, target: Path, root_env: Path) -> None:
    target.parent.mkdir(parents=True, exist_ok=True)
    existing = _read_env_value(target, "JWT_SECRET")
    jwt_secret = existing if is_strong_jwt_secret(existing) else secrets.token_urlsafe(32)

    text = _put_env_value(example.read_text(), "JWT_SECRET", jwt_secret)
    text = _merge_preserved_keys(text, target)
    providers = _provider_lines(root_env)
    if providers:
        text += "\n# --- merged from repo .env (provider keys) ---\n"
        text += "\n".join(providers) + "\n"

    fd, temp_name = tempfile.mkstemp(prefix=".env.", dir=target.parent)
    try:
        os.fchmod(fd, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as stream:
            stream.write(text)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temp_name, target)
        os.chmod(target, 0o600)
    except BaseException:
        try:
            os.unlink(temp_name)
        except FileNotFoundError:
            pass
        raise


def main() -> None:
    bare_dir = Path(__file__).resolve().parent.parent
    repo_root = bare_dir.parent.parent
    prepare_env(bare_dir / "env.dev.example", bare_dir / ".env", repo_root / ".env")
    print("[bare-env] local environment ready; JWT secret preserved or generated (value withheld)")


if __name__ == "__main__":
    main()
