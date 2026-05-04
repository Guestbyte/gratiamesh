"""API REST: catálogo de conexiones vectoriales."""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.schemas.vector_endpoint import (
    VectorEndpointCreate,
    VectorEndpointResponse,
    VectorEndpointTestRequest,
    VectorEndpointTestResponse,
    VectorEndpointUpdate,
)
from backend.services.vector_endpoint_crud import (
    create_vector_endpoint,
    delete_vector_endpoint,
    get_vector_endpoint,
    list_vector_endpoints,
    probe_saved_endpoint,
    probe_vector_connection,
    update_vector_endpoint,
)
from backend.services.vector_endpoint_kinds import endpoint_kind_to_vector_backend


def _to_response(row) -> VectorEndpointResponse:
    return VectorEndpointResponse(
        id=row.id,
        name=row.name,
        kind=row.kind,
        vector_backend=endpoint_kind_to_vector_backend(row.kind),
        created_at=row.created_at,
    )


router = APIRouter()


@router.get("", response_model=list[VectorEndpointResponse])
def list_endpoints(db: Session = Depends(get_db)):
    return [_to_response(r) for r in list_vector_endpoints(db)]


@router.post("", response_model=VectorEndpointResponse, status_code=201)
def post_endpoint(body: VectorEndpointCreate, db: Session = Depends(get_db)):
    try:
        row = create_vector_endpoint(db, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409, detail="Vector endpoint name already exists"
        )
    return _to_response(row)


@router.put("/{endpoint_id}", response_model=VectorEndpointResponse)
def put_endpoint(
    endpoint_id: int,
    body: VectorEndpointUpdate,
    db: Session = Depends(get_db),
):
    try:
        row = update_vector_endpoint(db, endpoint_id, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409, detail="Vector endpoint name already exists"
        )
    if not row:
        raise HTTPException(status_code=404, detail="Vector endpoint not found")
    return _to_response(row)


@router.delete("/{endpoint_id}", status_code=204)
def delete_endpoint(endpoint_id: int, db: Session = Depends(get_db)):
    try:
        ok = delete_vector_endpoint(db, endpoint_id)
    except ValueError as e:
        raise HTTPException(status_code=409, detail=str(e)) from e
    if not ok:
        raise HTTPException(status_code=404, detail="Vector endpoint not found")
    return None


@router.post("/test-connection", response_model=VectorEndpointTestResponse)
def post_test_connection(body: VectorEndpointTestRequest):
    ok, msg = probe_vector_connection(body)
    return VectorEndpointTestResponse(ok=ok, message=msg)


@router.post(
    "/{endpoint_id}/test-connection", response_model=VectorEndpointTestResponse
)
def post_test_saved(endpoint_id: int, db: Session = Depends(get_db)):
    row = get_vector_endpoint(db, endpoint_id)
    if not row:
        raise HTTPException(status_code=404, detail="Vector endpoint not found")
    ok, msg = probe_saved_endpoint(db, endpoint_id)
    return VectorEndpointTestResponse(ok=ok, message=msg)
