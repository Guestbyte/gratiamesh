"""
Sincronización de modelos desde una instancia LiteLLM hacia la tabla `llms`.
"""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any

import httpx
from sqlalchemy.orm import Session

from backend.core.concurrency import acquire_upstream_slot_worker, upstream_httpx_limits
from backend.models.litellm_instance import LiteLLMInstance
from backend.models.llm import LLM
from backend.core.crypto_secrets import decrypt_secret


def _csv_to_set(v: str | None) -> set[str]:
    if not v:
        return set()
    return {x.strip() for x in v.split(",") if x.strip()}


def _litellm_llm_name(instance: LiteLLMInstance, model_id: str) -> str:
    # DB unique constraint: normalizamos para que no explote por '/' u otros chars.
    safe_model = (model_id or "").strip().replace("/", "_").replace(":", "_")
    return f"litellm_{instance.id}_{safe_model}"


def _ensure_extra_dict(extra: Any) -> dict[str, Any]:
    if not extra or not isinstance(extra, dict):
        return {}
    return extra


def _manual_disabled_reason(extra: dict[str, Any]) -> str | None:
    val = extra.get("litellm_disabled_reason")
    return val if isinstance(val, str) else None


def _set_manual_disabled_reason(extra: dict[str, Any], enabled: bool) -> None:
    # Cuando el usuario deshabilita/enabled un LLM gestionado por LiteLLM, marcamos override manual.
    if not enabled:
        extra["litellm_disabled_reason"] = "manual"
    else:
        # Re-activar manualmente implica que ya no debe considerarse override.
        extra.pop("litellm_disabled_reason", None)


async def fetch_litellm_models(instance: LiteLLMInstance) -> list[dict[str, Any]]:
    api_key = decrypt_secret(instance.api_key_encrypted or "")
    base_url = (instance.base_url or "").strip().rstrip("/")
    if not base_url:
        raise RuntimeError("LiteLLM instance base_url is empty")

    # Asumimos base_url OpenAI-compatible (p.ej. http://host:4000/v1)
    url = base_url + "/models"
    headers: dict[str, str] = {}
    if api_key:
        headers["Authorization"] = f"Bearer {api_key}"

    limits = upstream_httpx_limits()
    async with acquire_upstream_slot_worker():
        async with httpx.AsyncClient(timeout=20.0, limits=limits) as client:
            res = await client.get(
                url, headers=headers, params={"include_metadata": "true"}
            )
            res.raise_for_status()
            payload = res.json()

    return payload.get("data") or []


async def sync_litellm_instance(
    db: Session,
    instance: LiteLLMInstance,
) -> tuple[int, int, int]:
    """
    Devuelve (created, updated, disabled_missing).
    - created: nuevos LLMs
    - updated: LLMs existentes (incluye enabled=true/false por sync)
    - disabled_missing: LLMs deshabilitados por desaparición en LiteLLM
    """
    if not instance.import_enabled:
        return (0, 0, 0)

    models = await fetch_litellm_models(instance)
    include_ids = _csv_to_set(instance.include_model_ids_csv)
    exclude_ids = _csv_to_set(instance.exclude_model_ids_csv)

    desired: list[dict[str, Any]] = []
    desired_model_ids: set[str] = set()
    for m in models:
        mid = (m.get("id") or "").strip()
        if not mid:
            continue
        if include_ids and mid not in include_ids:
            continue
        if exclude_ids and mid in exclude_ids:
            continue
        desired.append(m)
        desired_model_ids.add(mid)

    # Filtramos llms gestionados por esta instancia usando extra.
    all_managed = (
        db.query(LLM).filter(LLM.provider.in_(("litellm", "litellm_proxy"))).all()
    )
    managed_by_instance: list[LLM] = []
    for llm in all_managed:
        extra = llm.extra if isinstance(llm.extra, dict) else None
        if not extra:
            continue
        if extra.get("litellm_instance_id") == instance.id:
            managed_by_instance.append(llm)

    managed_name_to_llm: dict[str, LLM] = {llm.name: llm for llm in managed_by_instance}

    created = 0
    updated = 0

    now = datetime.now(timezone.utc)

    for m in desired:
        model_id = (m.get("id") or "").strip()
        owned_by = m.get("owned_by")
        llm_name = _litellm_llm_name(instance, model_id)
        existing = managed_name_to_llm.get(llm_name)

        extra = {}
        if existing and isinstance(existing.extra, dict):
            extra = existing.extra

        disabled_reason = _manual_disabled_reason(extra)

        if existing:
            # Si el override es manual, no re-habilitamos automáticamente.
            if disabled_reason != "manual":
                existing.enabled = True
                extra.pop("litellm_disabled_reason", None)
            existing.provider = "litellm_proxy"
            existing.model_name = model_id
            existing.base_url = instance.base_url
            existing.api_key = decrypt_secret(instance.api_key_encrypted or "")

            extra["litellm_instance_id"] = instance.id
            extra["litellm_instance_name"] = instance.name
            extra["litellm_model_id"] = model_id
            extra["litellm_owned_by"] = owned_by
            existing.extra = extra

            updated += 1
        else:
            llm = LLM(
                name=llm_name,
                provider="litellm_proxy",
                model_name=model_id,
                base_url=instance.base_url,
                api_key=decrypt_secret(instance.api_key_encrypted or ""),
                enabled=True,
                extra={
                    "litellm_instance_id": instance.id,
                    "litellm_instance_name": instance.name,
                    "litellm_model_id": model_id,
                    "litellm_owned_by": owned_by,
                },
            )
            db.add(llm)
            db.flush()  # ensure PK
            created += 1

    # Deshabilitar los que ya no existen en Lite.
    disabled_missing = 0
    for llm in managed_by_instance:
        extra = llm.extra if isinstance(llm.extra, dict) else {}
        model_id = (extra.get("litellm_model_id") or "").strip()
        if not model_id:
            # Si no sabemos el model_id, lo tratamos como "desconectado" y lo deshabilitamos.
            if llm.enabled:
                llm.enabled = False
                llm.extra = {**extra, "litellm_disabled_reason": "missing"}
                disabled_missing += 1
            continue
        if model_id not in desired_model_ids:
            if llm.enabled or _manual_disabled_reason(extra) != "missing":
                llm.enabled = False
                extra["litellm_disabled_reason"] = "missing"
                llm.extra = extra
                disabled_missing += 1

    instance.last_sync_at = now
    instance.last_sync_message = f"Synced {len(desired_model_ids)} model(s) from lite"
    db.commit()
    return (created, updated, disabled_missing)
