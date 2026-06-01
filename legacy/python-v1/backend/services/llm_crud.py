"""
Servicio CRUD para LLMs (SQLite).
"""

import logfire
from sqlalchemy.orm import Session

from backend.domain.llm_providers import (
    UnknownLlmProviderError,
    normalize_llm_provider,
    validate_llm_provider_configuration,
)
from backend.models.llm import LLM
from backend.schemas.llm import LLMCreate, LLMUpdate


@logfire.instrument("list_llms")
def list_llms(db: Session, skip: int = 0, limit: int = 100) -> list[LLM]:
    """Lista LLMs con paginación."""
    return db.query(LLM).offset(skip).limit(limit).all()


@logfire.instrument("list_enabled_llms")
def list_enabled_llms(db: Session) -> list[LLM]:
    """LLMs con `enabled=True`, ordenados por nombre (p. ej. GET /raw/v1/models)."""
    return db.query(LLM).filter(LLM.enabled.is_(True)).order_by(LLM.name.asc()).all()


@logfire.instrument("get_llm")
def get_llm(db: Session, llm_id: int) -> LLM | None:
    """Obtiene un LLM por id."""
    return db.query(LLM).filter(LLM.id == llm_id).first()


@logfire.instrument("get_llm_by_name")
def get_llm_by_name(db: Session, name: str) -> LLM | None:
    """Obtiene un LLM por nombre lógico (campo `name`, único)."""
    return db.query(LLM).filter(LLM.name == name).first()


@logfire.instrument("get_llm_for_chat_model")
def get_llm_for_chat_model(db: Session, model: str) -> LLM | None:
    """
    Resuelve el LLM para el campo `model` en chat completions.

    Primero por nombre lógico (`name`); si no hay coincidencia, por id de
    proveedor (`model_name`), p. ej. ``gpt-4o-mini``.
    """
    s = (model or "").strip()
    if not s:
        return None
    llm = get_llm_by_name(db, s)
    if llm:
        return llm
    return db.query(LLM).filter(LLM.model_name == s).first()


@logfire.instrument("create_llm")
def create_llm(db: Session, llm_in: LLMCreate) -> LLM:
    """Crea un nuevo LLM."""
    data = llm_in.model_dump()
    llm = LLM(**data)
    db.add(llm)
    db.commit()
    db.refresh(llm)
    return llm


def _effective_llm_policy_fields(
    llm: LLM, incoming: LLMUpdate
) -> tuple[str, str | None, str | None, dict | None]:
    """Fusiona fila actual + payload parcial para validar reglas por proveedor."""
    prov_raw = incoming.provider if incoming.provider is not None else llm.provider
    try:
        prov = normalize_llm_provider(str(prov_raw or ""))
    except UnknownLlmProviderError as e:
        raise ValueError(str(e)) from e
    base = incoming.base_url if incoming.base_url is not None else llm.base_url
    key = incoming.api_key if incoming.api_key is not None else llm.api_key
    extra = incoming.extra if incoming.extra is not None else llm.extra
    return prov, base, key, extra


@logfire.instrument("update_llm")
def update_llm(db: Session, llm_id: int, llm_in: LLMUpdate) -> LLM | None:
    """Actualiza un LLM existente."""
    llm = get_llm(db, llm_id)
    if not llm:
        return None
    data = llm_in.model_dump(exclude_unset=True)
    try:
        prov_eff, base_eff, key_eff, extra_eff = _effective_llm_policy_fields(
            llm, llm_in
        )
        validate_llm_provider_configuration(
            provider_canonical=prov_eff,
            base_url=base_eff,
            api_key=key_eff,
            extra=extra_eff if isinstance(extra_eff, dict) else None,
        )
    except ValueError as e:
        raise ValueError(str(e)) from e
    for k, v in data.items():
        setattr(llm, k, v)
    if llm.provider:
        try:
            llm.provider = normalize_llm_provider(llm.provider)
        except UnknownLlmProviderError:
            pass
    db.commit()
    db.refresh(llm)
    return llm


@logfire.instrument("delete_llm")
def delete_llm(db: Session, llm_id: int) -> bool:
    """Elimina un LLM. Retorna True si existía y fue eliminado."""
    llm = get_llm(db, llm_id)
    if not llm:
        return False
    db.delete(llm)
    db.commit()
    return True
