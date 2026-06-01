"""Tipos de datasource alineados con SofIA Admin / sofia_core.constants.DatasourceConstants."""

from __future__ import annotations

from typing import Any, FrozenSet

# Valores de `type` en export JSON y en columna `datasources.type`
SQL_TYPE = "sql"
GIT_TYPE = "git"
SHAREPOINT_TYPE = "sharepoint"
SHAREPOINT_GRAPH_TYPE = "sharepoint-graph"
DRIVE_TYPE = "drive"
S3_TYPE = "s3"
SMB_TYPE = "smb"

DATASOURCE_TYPES: tuple[str, ...] = (
    SQL_TYPE,
    GIT_TYPE,
    SHAREPOINT_TYPE,
    SHAREPOINT_GRAPH_TYPE,
    DRIVE_TYPE,
    S3_TYPE,
    SMB_TYPE,
)

DATASOURCE_TYPE_SET: FrozenSet[str] = frozenset(DATASOURCE_TYPES)

# Campos que no forman parte del "config" técnico al normalizar filas de export (van a columnas top-level)
EXPORT_TOP_LEVEL_KEYS: FrozenSet[str] = frozenset({"id", "name", "type"})


def normalize_export_row(row: dict[str, Any]) -> tuple[str, str, dict[str, Any]]:
    """De una fila del export SofIA a (name, type, config)."""
    name = (row.get("name") or "").strip()
    dtype = (row.get("type") or "").strip()
    config = {k: v for k, v in row.items() if k not in EXPORT_TOP_LEVEL_KEYS}
    return name, dtype, config


def required_keys_for_type(dtype: str) -> frozenset[str]:
    if dtype == SQL_TYPE:
        return frozenset({"database_dialect", "database_path"})
    if dtype == GIT_TYPE:
        return frozenset({"repo_url", "user_name", "user_pat"})
    if dtype == SHAREPOINT_TYPE:
        return frozenset({"site_url", "client_id", "client_secret"})
    if dtype == SHAREPOINT_GRAPH_TYPE:
        return frozenset({"tenant_id", "client_id", "client_secret", "site_hostname"})
    if dtype == DRIVE_TYPE:
        return frozenset({"service_account_json"})
    if dtype == S3_TYPE:
        return frozenset(
            {"aws_access_key_id", "aws_secret_access_key", "aws_region", "bucket_name"}
        )
    if dtype == SMB_TYPE:
        # `port` por defecto 445 en probe/CRUD si falta
        return frozenset({"server_name", "username", "password", "share_name"})
    return frozenset()
