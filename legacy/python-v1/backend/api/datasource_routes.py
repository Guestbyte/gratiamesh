"""CRUD datasources + probe + import SofIA."""

from __future__ import annotations

from fastapi import APIRouter, Body, Depends, HTTPException
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.domain.datasource_types import DATASOURCE_TYPES
from backend.schemas.datasource import (
    DatasourceCreate,
    DatasourceImportSofiaResponse,
    DatasourceProbeRequest,
    DatasourceProbeResponse,
    DatasourceResponse,
    DatasourceUpdate,
)
from backend.services.datasource_import_sofia import import_sofia_datasources_export
from backend.services.datasource_probe import probe_datasource
from backend.services.datasource_validation import validate_datasource_config
from backend.services.datasources_crud import (
    create_datasource,
    delete_datasource,
    get_datasource,
    list_datasources,
    update_datasource,
)

router = APIRouter()


@router.get("/datasources/types", response_model=list[str])
def list_datasource_types():
    """Tipos admitidos (paridad con catálogo SofIA Admin)."""
    return list(DATASOURCE_TYPES)


@router.post("/datasources/import-sofia", response_model=DatasourceImportSofiaResponse)
def import_sofia_datasources_endpoint(
    body: dict = Body(...),
    db: Session = Depends(get_db),
):
    """
    Importa desde JSON exportado en SofIA Admin (`datasources` + `_metadata`).
    No sobrescribe nombres ni `id` de SofIA ya importados.
    """
    try:
        result = import_sofia_datasources_export(db, body)
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e)) from e
    return DatasourceImportSofiaResponse(**result)


@router.post("/datasources/probe", response_model=DatasourceProbeResponse)
def probe_datasource_body(
    body: DatasourceProbeRequest,
):
    """
    Prueba conectividad sin persistir (formulario crear/editar).
    Devuelve `sample` con tablas, claves S3, ficheros Drive, etc. cuando hay éxito.
    """
    try:
        validate_datasource_config(body.type, body.config)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    ok, msg, sample = probe_datasource(body.type, body.config)
    return DatasourceProbeResponse(ok=ok, message=msg, sample=sample)


@router.post(
    "/datasources/{datasource_id}/probe", response_model=DatasourceProbeResponse
)
def probe_datasource_by_id(
    datasource_id: int,
    db: Session = Depends(get_db),
):
    """Prueba la configuración guardada del datasource."""
    row = get_datasource(db, datasource_id)
    if not row:
        raise HTTPException(status_code=404, detail="Datasource not found")
    try:
        validate_datasource_config(row.type, row.config)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    ok, msg, sample = probe_datasource(row.type, row.config)
    return DatasourceProbeResponse(ok=ok, message=msg, sample=sample)


@router.get("/datasources", response_model=list[DatasourceResponse])
def list_datasources_endpoint(
    skip: int = 0,
    limit: int = 200,
    db: Session = Depends(get_db),
):
    rows = list_datasources(db, skip=skip, limit=min(max(1, limit), 500))
    return [DatasourceResponse.model_validate(r) for r in rows]


@router.get("/datasources/{datasource_id}", response_model=DatasourceResponse)
def get_datasource_endpoint(datasource_id: int, db: Session = Depends(get_db)):
    row = get_datasource(db, datasource_id)
    if not row:
        raise HTTPException(status_code=404, detail="Datasource not found")
    return DatasourceResponse.model_validate(row)


@router.post("/datasources", response_model=DatasourceResponse, status_code=201)
def create_datasource_endpoint(body: DatasourceCreate, db: Session = Depends(get_db)):
    try:
        row = create_datasource(db, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail=f"Datasource with name {body.name!r} already exists",
        ) from None
    return DatasourceResponse.model_validate(row)


@router.put("/datasources/{datasource_id}", response_model=DatasourceResponse)
def update_datasource_endpoint(
    datasource_id: int,
    body: DatasourceUpdate,
    db: Session = Depends(get_db),
):
    try:
        row = update_datasource(db, datasource_id, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail="Datasource name conflict (unique constraint)",
        ) from None
    if not row:
        raise HTTPException(status_code=404, detail="Datasource not found")
    return DatasourceResponse.model_validate(row)


@router.delete("/datasources/{datasource_id}", status_code=204)
def delete_datasource_endpoint(datasource_id: int, db: Session = Depends(get_db)):
    if not delete_datasource(db, datasource_id):
        raise HTTPException(status_code=404, detail="Datasource not found")
    return None
