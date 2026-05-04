"""API REST: fuentes S3 y asignación por propósito."""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy.orm import Session

from backend.core.crypto_secrets import decrypt_secret
from backend.core.database import get_db
from backend.schemas.storage import (
    STORAGE_PURPOSES,
    StorageBindingsUpdate,
    StoragePurposeBindingResponse,
    StorageSourceCreate,
    StorageSourceResponse,
    StorageSourceUpdate,
    StorageTestConnectionRequest,
    StorageTestConnectionResponse,
)
from backend.services.s3_dynamic import test_s3_connection
from backend.services.storage_crud import (
    create_storage_source,
    delete_storage_source,
    get_storage_source,
    list_bindings,
    list_storage_sources,
    replace_bindings,
    update_storage_source,
)

router = APIRouter()


def _to_source_response(row) -> StorageSourceResponse:
    ak = decrypt_secret(row.access_key_encrypted)
    sk = decrypt_secret(row.secret_key_encrypted)
    return StorageSourceResponse(
        id=row.id,
        name=row.name,
        endpoint_url=row.endpoint_url,
        region=row.region,
        use_ssl=row.use_ssl,
        addressing_style=row.addressing_style,
        has_credentials=bool(ak and sk),
        created_at=row.created_at,
    )


@router.get("/sources", response_model=list[StorageSourceResponse])
def list_sources(db: Session = Depends(get_db)):
    return [_to_source_response(r) for r in list_storage_sources(db)]


@router.post("/sources", response_model=StorageSourceResponse, status_code=201)
def post_source(body: StorageSourceCreate, db: Session = Depends(get_db)):
    from sqlalchemy.exc import IntegrityError

    try:
        row = create_storage_source(db, body)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409, detail="Storage source name already exists"
        )
    return _to_source_response(row)


@router.put("/sources/{source_id}", response_model=StorageSourceResponse)
def put_source(
    source_id: int,
    body: StorageSourceUpdate,
    db: Session = Depends(get_db),
):
    from sqlalchemy.exc import IntegrityError

    try:
        row = update_storage_source(db, source_id, body)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409, detail="Storage source name already exists"
        )
    if not row:
        raise HTTPException(status_code=404, detail="Storage source not found")
    return _to_source_response(row)


@router.delete("/sources/{source_id}", status_code=204)
def del_source(source_id: int, db: Session = Depends(get_db)):
    if not delete_storage_source(db, source_id):
        raise HTTPException(status_code=404, detail="Storage source not found")
    return None


@router.get("/bindings", response_model=list[StoragePurposeBindingResponse])
def get_bindings(db: Session = Depends(get_db)):
    return [StoragePurposeBindingResponse.model_validate(r) for r in list_bindings(db)]


@router.put("/bindings", response_model=list[StoragePurposeBindingResponse])
def put_bindings(body: StorageBindingsUpdate, db: Session = Depends(get_db)):
    for b in body.bindings:
        if b.purpose not in STORAGE_PURPOSES:
            raise HTTPException(status_code=422, detail=f"Invalid purpose: {b.purpose}")
    try:
        rows = replace_bindings(db, body)
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e))
    return [StoragePurposeBindingResponse.model_validate(r) for r in rows]


@router.post("/test-connection", response_model=StorageTestConnectionResponse)
def post_test_connection(body: StorageTestConnectionRequest):
    ok, msg, sample = test_s3_connection(
        endpoint_url=body.endpoint_url,
        access_key=body.access_key,
        secret_key=body.secret_key,
        region=body.region,
        use_ssl=body.use_ssl,
        addressing_style=body.addressing_style,
        bucket_name=body.bucket_name,
    )
    return StorageTestConnectionResponse(ok=ok, message=msg, buckets_sample=sample)


@router.post(
    "/sources/{source_id}/test-connection", response_model=StorageTestConnectionResponse
)
def post_test_saved_source(
    source_id: int,
    bucket_name: str | None = None,
    db: Session = Depends(get_db),
):
    row = get_storage_source(db, source_id)
    if not row:
        raise HTTPException(status_code=404, detail="Storage source not found")
    ak = decrypt_secret(row.access_key_encrypted)
    sk = decrypt_secret(row.secret_key_encrypted)
    if not ak or not sk:
        raise HTTPException(
            status_code=400, detail="Credentials not set for this source"
        )
    ok, msg, sample = test_s3_connection(
        endpoint_url=row.endpoint_url,
        access_key=ak,
        secret_key=sk,
        region=row.region,
        use_ssl=row.use_ssl,
        addressing_style=row.addressing_style,
        bucket_name=bucket_name,
    )
    return StorageTestConnectionResponse(ok=ok, message=msg, buckets_sample=sample)
