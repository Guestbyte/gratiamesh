"""Validación de `config` según `type` (sin I/O de red)."""

from __future__ import annotations

from typing import Any

from backend.domain.datasource_types import DATASOURCE_TYPE_SET, required_keys_for_type

# Coincide con SofIA Admin datasource-edit (service_account_json).
_DRIVE_SERVICE_ACCOUNT_KEYS: tuple[str, ...] = (
    "auth_provider_x509_cert_url",
    "auth_uri",
    "client_email",
    "client_id",
    "client_x509_cert_url",
    "private_key",
    "private_key_id",
    "project_id",
    "token_uri",
    "type",
    "universe_domain",
)


def validate_datasource_config(dtype: str, config: dict[str, Any]) -> None:
    if dtype not in DATASOURCE_TYPE_SET:
        raise ValueError(f"Unknown datasource type {dtype!r}")
    if not isinstance(config, dict):
        raise ValueError("config must be an object")
    req = required_keys_for_type(dtype)
    missing = [k for k in req if config.get(k) in (None, "")]
    if missing:
        raise ValueError(
            f"Missing required config keys for type {dtype!r}: {', '.join(missing)}"
        )

    if dtype == "drive":
        sa = config.get("service_account_json")
        if not isinstance(sa, dict):
            raise ValueError("service_account_json must be a JSON object")
        missing_sa: list[str] = []
        for k in _DRIVE_SERVICE_ACCOUNT_KEYS:
            v = sa.get(k)
            s = "" if v is None else (v if isinstance(v, str) else str(v))
            if not s.strip():
                missing_sa.append(k)
        if missing_sa:
            raise ValueError(
                "service_account_json must include all Google service-account fields "
                f"(non-empty): {', '.join(missing_sa)}"
            )
