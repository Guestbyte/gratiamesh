"""CRUD de agentes + avatar (admin); GET avatar público."""

from __future__ import annotations

from fastapi import APIRouter, Body, Depends, File, HTTPException, UploadFile
from fastapi.responses import Response
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session, joinedload

from backend.core.database import get_db
from backend.models.agent import Agent as AgentModel
from backend.schemas.agent import (
    AgentCreate,
    AgentImportSofiaResponse,
    AgentResponse,
    AgentSetEnabled,
    AgentTopologyResponse,
    AgentUpdate,
)
from backend.services.agent_import_sofia import import_sofia_agents_export
from backend.services.agents_crud import (
    agent_to_response,
    clear_agent_avatar,
    create_agent,
    delete_agent,
    list_agents,
    read_agent_avatar_bytes,
    save_agent_avatar,
    update_agent,
)
from backend.services.llm_crud import get_llm

router = APIRouter()


def _get_agent_eager(db: Session, agent_id: int) -> AgentModel | None:
    return (
        db.query(AgentModel)
        .options(joinedload(AgentModel.llm))
        .filter(AgentModel.id == agent_id)
        .first()
    )


def _validate_llm_id(db: Session, llm_id: int | None) -> None:
    if llm_id is None:
        return
    if not get_llm(db, llm_id):
        raise HTTPException(
            status_code=400, detail="llm_id does not reference an existing LLM"
        )


@router.post("/agents/import-sofia", response_model=AgentImportSofiaResponse)
def import_sofia_agents_endpoint(
    body: dict = Body(...),
    db: Session = Depends(get_db),
):
    """
    Importa copilots desde el JSON exportado en SofIA Admin (`copilots` + opcional `models`).

    Resuelve el LLM local por el array `models` del mismo export o por `extra.sofia.source_id`
    si los LLMs se importaron antes con **Import from SofIA**. Valida tipos de agente y reglas
    de `external_agent` (p. ej. `extra.api_config`). No sobrescribe indicadores existentes.
    """
    try:
        result = import_sofia_agents_export(db, body)
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e)) from e
    return AgentImportSofiaResponse(**result)


@router.get("/agents", response_model=list[AgentResponse])
def list_agents_endpoint(
    skip: int = 0,
    limit: int = 200,
    db: Session = Depends(get_db),
):
    rows = list_agents(db, skip=skip, limit=min(max(1, limit), 500))
    return [AgentResponse.model_validate(agent_to_response(r, db)) for r in rows]


@router.get("/agents/{agent_id}", response_model=AgentResponse)
def get_agent_endpoint(agent_id: int, db: Session = Depends(get_db)):
    row = _get_agent_eager(db, agent_id)
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    return AgentResponse.model_validate(agent_to_response(row, db))


@router.get("/agents/{agent_id}/topology", response_model=AgentTopologyResponse)
def get_agent_topology_endpoint(agent_id: int, db: Session = Depends(get_db)):
    """Agente y LLM vinculado (si existe) para grafo en el modal de edición."""
    row = _get_agent_eager(db, agent_id)
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    llm_id = row.llm_id
    llm_name: str | None = None
    if llm_id is not None:
        linked = row.llm if row.llm is not None else get_llm(db, llm_id)
        llm_name = linked.name if linked else None
    return AgentTopologyResponse(
        agent_id=row.id,
        indicator=row.indicator,
        agent_type=row.agent_type,
        enabled=bool(row.enabled),
        llm_id=llm_id,
        llm_name=llm_name,
    )


@router.post("/agents", response_model=AgentResponse, status_code=201)
def create_agent_endpoint(body: AgentCreate, db: Session = Depends(get_db)):
    _validate_llm_id(db, body.llm_id)
    try:
        row = create_agent(db, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail=f"Agent with indicator {body.indicator!r} already exists",
        ) from None
    row2 = _get_agent_eager(db, row.id)
    return AgentResponse.model_validate(agent_to_response(row2 or row, db))


@router.put("/agents/{agent_id}", response_model=AgentResponse)
def update_agent_endpoint(
    agent_id: int, body: AgentUpdate, db: Session = Depends(get_db)
):
    if body.llm_id is not None:
        _validate_llm_id(db, body.llm_id)
    try:
        row = update_agent(db, agent_id, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    row2 = _get_agent_eager(db, agent_id)
    return AgentResponse.model_validate(agent_to_response(row2 or row, db))


@router.delete("/agents/{agent_id}", status_code=204)
def delete_agent_endpoint(agent_id: int, db: Session = Depends(get_db)):
    if not delete_agent(db, agent_id):
        raise HTTPException(status_code=404, detail="Agent not found")
    return None


@router.patch("/agents/{agent_id}/enabled", response_model=AgentResponse)
def patch_agent_enabled_endpoint(
    agent_id: int,
    body: AgentSetEnabled,
    db: Session = Depends(get_db),
):
    row = update_agent(db, agent_id, AgentUpdate(enabled=body.enabled))
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    row2 = _get_agent_eager(db, agent_id)
    return AgentResponse.model_validate(agent_to_response(row2 or row, db))


@router.get("/agents/{agent_id}/avatar")
def get_agent_avatar_public(agent_id: int, db: Session = Depends(get_db)):
    pair = read_agent_avatar_bytes(db, agent_id)
    if not pair:
        raise HTTPException(status_code=404, detail="No avatar")
    data, mime = pair
    return Response(
        content=data,
        media_type=mime,
        headers={"Cache-Control": "public, max-age=3600"},
    )


@router.post("/agents/{agent_id}/avatar", response_model=AgentResponse)
async def post_agent_avatar(
    agent_id: int,
    file: UploadFile = File(...),
    db: Session = Depends(get_db),
):
    raw = await file.read()
    if not raw:
        raise HTTPException(status_code=400, detail="Empty file")
    row = save_agent_avatar(db, agent_id, raw)
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    row2 = _get_agent_eager(db, agent_id)
    return AgentResponse.model_validate(agent_to_response(row2 or row, db))


@router.delete("/agents/{agent_id}/avatar", response_model=AgentResponse)
def delete_agent_avatar(agent_id: int, db: Session = Depends(get_db)):
    row = clear_agent_avatar(db, agent_id)
    if not row:
        raise HTTPException(status_code=404, detail="Agent not found")
    row2 = _get_agent_eager(db, agent_id)
    return AgentResponse.model_validate(agent_to_response(row2 or row, db))
