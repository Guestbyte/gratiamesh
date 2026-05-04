"""API: catálogo PostgreSQL y topología de replicación."""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy.orm import Session

from backend.core.config import get_settings
from backend.core.crypto_secrets import decrypt_secret
from backend.core.database import get_catalog_db, reinit_app_engines
from backend.models.catalog import DatabaseTopology
from backend.schemas.database_cluster import (
    DatabaseTopologyResponse,
    DatabaseTopologyUpdate,
    ExternalDatabaseConnectionCreate,
    ExternalDatabaseConnectionResponse,
    ExternalDatabaseConnectionUpdate,
    PostgresTestRequest,
    PostgresTestResponse,
    ReplicationRunResponse,
)
from backend.services.builtin_catalog_connection import (
    BUILTIN_CATALOG_CONNECTION_ID,
    build_builtin_catalog_connection_response,
    test_catalog_sqlite_engine,
)
from backend.services.database_connections_crud import (
    create_connection,
    delete_connection,
    get_connection,
    list_connections,
    test_saved_connection,
    update_connection,
    validate_topology_references,
)
from backend.services.database_topology import (
    build_postgres_url,
    get_or_create_topology,
)
from backend.services.db_replication import run_data_replication, test_postgres_url

router = APIRouter()


def _topology_response(row: DatabaseTopology) -> DatabaseTopologyResponse:
    return DatabaseTopologyResponse.model_validate(row)


@router.get("/topology", response_model=DatabaseTopologyResponse)
def get_topology(db: Session = Depends(get_catalog_db)):
    row = get_or_create_topology(db)
    return _topology_response(row)


@router.patch("/topology", response_model=DatabaseTopologyResponse)
def patch_topology(body: DatabaseTopologyUpdate, db: Session = Depends(get_catalog_db)):
    row = get_or_create_topology(db)
    patch = body.model_dump(exclude_unset=True)
    if "primary_kind" in patch:
        row.primary_kind = patch["primary_kind"]
    if "external_connection_id" in patch:
        eid = patch["external_connection_id"]
        if eid is not None and not validate_topology_references(db, eid):
            raise HTTPException(
                status_code=400, detail="external_connection_id not found"
            )
        row.external_connection_id = eid
    if "replication_enabled" in patch:
        row.replication_enabled = patch["replication_enabled"]
    if "replication_interval_seconds" in patch:
        row.replication_interval_seconds = patch["replication_interval_seconds"]

    if row.primary_kind == "postgresql" and row.external_connection_id is None:
        raise HTTPException(
            status_code=400,
            detail="primary postgresql requires external_connection_id",
        )

    db.commit()
    db.refresh(row)
    reinit_app_engines()
    return _topology_response(row)


@router.get("/connections", response_model=list[ExternalDatabaseConnectionResponse])
def get_connections(db: Session = Depends(get_catalog_db)):
    settings = get_settings()
    builtin = build_builtin_catalog_connection_response(settings)
    rest = [
        ExternalDatabaseConnectionResponse.model_validate(r)
        for r in list_connections(db)
    ]
    return [builtin, *rest]


@router.post(
    "/connections", response_model=ExternalDatabaseConnectionResponse, status_code=201
)
def post_connection(
    body: ExternalDatabaseConnectionCreate,
    db: Session = Depends(get_catalog_db),
):
    from sqlalchemy.exc import IntegrityError

    try:
        row = create_connection(db, body)
        test_saved_connection(db, row.id)
        db.refresh(row)
        return ExternalDatabaseConnectionResponse.model_validate(row)
    except IntegrityError:
        db.rollback()
        raise HTTPException(status_code=409, detail="Connection name already exists")


@router.put(
    "/connections/{connection_id}", response_model=ExternalDatabaseConnectionResponse
)
def put_connection(
    connection_id: int,
    body: ExternalDatabaseConnectionUpdate,
    db: Session = Depends(get_catalog_db),
):
    from sqlalchemy.exc import IntegrityError

    if connection_id == BUILTIN_CATALOG_CONNECTION_ID:
        raise HTTPException(
            status_code=403,
            detail="Cannot modify the built-in catalog connection (use DATABASE_URL / deployment).",
        )

    try:
        row = update_connection(db, connection_id, body)
    except IntegrityError:
        db.rollback()
        raise HTTPException(status_code=409, detail="Connection name already exists")
    if not row:
        raise HTTPException(status_code=404, detail="Connection not found")
    test_saved_connection(db, connection_id)
    db.refresh(row)
    return ExternalDatabaseConnectionResponse.model_validate(row)


@router.delete("/connections/{connection_id}", status_code=204)
def del_connection(connection_id: int, db: Session = Depends(get_catalog_db)):
    if connection_id == BUILTIN_CATALOG_CONNECTION_ID:
        raise HTTPException(
            status_code=403,
            detail="Cannot delete the built-in catalog database connection.",
        )
    if not delete_connection(db, connection_id):
        raise HTTPException(status_code=404, detail="Connection not found")
    reinit_app_engines()
    return None


@router.post("/test-connection", response_model=PostgresTestResponse)
def post_test_connection(
    body: PostgresTestRequest, db: Session = Depends(get_catalog_db)
):
    if body.connection_id is not None:
        if body.connection_id == BUILTIN_CATALOG_CONNECTION_ID:
            ok, msg = test_catalog_sqlite_engine()
            return PostgresTestResponse(ok=ok, message=msg)
        row = get_connection(db, body.connection_id)
        if not row:
            raise HTTPException(status_code=404, detail="Connection not found")
        pwd = decrypt_secret(row.password_encrypted or "")
        if not pwd:
            return PostgresTestResponse(ok=False, message="Password not set")
        url = build_postgres_url(
            host=row.host,
            port=row.port,
            db_user=row.db_user,
            password=pwd,
            database=row.database,
            sslmode=row.sslmode or "prefer",
        )
    else:
        if not body.host or not body.db_user or not body.password or not body.database:
            raise HTTPException(
                status_code=422,
                detail="Provide connection_id or host, db_user, password, database",
            )
        url = build_postgres_url(
            host=body.host.strip(),
            port=body.port or 5432,
            db_user=body.db_user.strip(),
            password=body.password,
            database=body.database.strip(),
            sslmode=(body.sslmode or "prefer").strip(),
        )
    ok, msg = test_postgres_url(url)
    return PostgresTestResponse(ok=ok, message=msg)


@router.post("/replication/run", response_model=ReplicationRunResponse)
def post_replication_run(db: Session = Depends(get_catalog_db)):
    ok, msg, n = run_data_replication()
    return ReplicationRunResponse(ok=ok, message=msg, rows_copied=n)
