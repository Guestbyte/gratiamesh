"""CRUD data-retrievers + sync + probe."""

from __future__ import annotations

from fastapi import APIRouter, Body, Depends, HTTPException
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.schemas.data_retriever import (
    DataRetrieverCreate,
    DataRetrieverImportSofiaResponse,
    DataRetrieverResponse,
    DataRetrieverSyncResponse,
    DataRetrieverUpdate,
)
from backend.services.data_retriever_crud import (
    DataRetrieverValidationError,
    create_data_retriever,
    delete_data_retriever,
    get_data_retriever,
    list_data_retrievers,
    update_data_retriever,
)
from backend.services.data_retriever_sync import run_data_retriever_sync
from backend.services.data_retriever_import_sofia import import_sofia_data_retrievers_export

router = APIRouter()


@router.get("/data-retrievers", response_model=list[DataRetrieverResponse])
def list_data_retrievers_endpoint(
    knowledge_id: int | None = None,
    datasource_id: int | None = None,
    skip: int = 0,
    limit: int = 200,
    db: Session = Depends(get_db),
):
    """Lista data retrievers con filtros opcionales."""
    rows = list_data_retrievers(
        db, knowledge_id=knowledge_id, datasource_id=datasource_id, skip=skip, limit=limit
    )
    return [DataRetrieverResponse.model_validate(r) for r in rows]


@router.post("/data-retrievers", response_model=DataRetrieverResponse, status_code=201)
def create_data_retriever_endpoint(
    body: DataRetrieverCreate,
    db: Session = Depends(get_db),
):
    """Crea un data retriever (vincula datasource + knowledge)."""
    try:
        row = create_data_retriever(db, body)
    except DataRetrieverValidationError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(status_code=409, detail="Data retriever name already exists")
    return DataRetrieverResponse.model_validate(row)


@router.get("/data-retrievers/{retriever_id}", response_model=DataRetrieverResponse)
def get_data_retriever_endpoint(
    retriever_id: int,
    db: Session = Depends(get_db),
):
    """Obtiene un data retriever por id."""
    row = get_data_retriever(db, retriever_id)
    if not row:
        raise HTTPException(status_code=404, detail="Data retriever not found")
    return DataRetrieverResponse.model_validate(row)


@router.put("/data-retrievers/{retriever_id}", response_model=DataRetrieverResponse)
def update_data_retriever_endpoint(
    retriever_id: int,
    body: DataRetrieverUpdate,
    db: Session = Depends(get_db),
):
    """Actualiza un data retriever (no permite cambiar type/datasource/knowledge)."""
    try:
        row = update_data_retriever(db, retriever_id, body)
    except DataRetrieverValidationError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    if not row:
        raise HTTPException(status_code=404, detail="Data retriever not found")
    return DataRetrieverResponse.model_validate(row)


@router.delete("/data-retrievers/{retriever_id}", status_code=204)
def delete_data_retriever_endpoint(
    retriever_id: int,
    db: Session = Depends(get_db),
):
    """Elimina un data retriever (bloqueado si es el último del knowledge)."""
    try:
        deleted = delete_data_retriever(db, retriever_id)
    except DataRetrieverValidationError as e:
        raise HTTPException(status_code=409, detail=str(e)) from e
    if not deleted:
        raise HTTPException(status_code=404, detail="Data retriever not found")
    return None


@router.post("/data-retrievers/{retriever_id}/sync", response_model=DataRetrieverSyncResponse)
async def sync_data_retriever_endpoint(
    retriever_id: int,
    db: Session = Depends(get_db),
):
    """Ejecuta sync manual para un data retriever."""
    try:
        result = await run_data_retriever_sync(db, retriever_id, mode="full")
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return result


@router.post("/data-retrievers/import-sofia", response_model=DataRetrieverImportSofiaResponse)
def import_sofia_data_retrievers_endpoint(
    body: dict = Body(...),
    db: Session = Depends(get_db),
):
    """
    Importa data retrievers desde JSON exportado en SofIA Admin.
    Requiere que existan datasources y knowledges con los ids indicados.
    """
    try:
        result = import_sofia_data_retrievers_export(db, body)
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e)) from e
    return DataRetrieverImportSofiaResponse(**result)
