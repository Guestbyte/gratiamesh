"""Conector genérico para descarga/lectura desde datasources (paridad SofIA)."""

from __future__ import annotations

import logging
from abc import ABC, abstractmethod
from dataclasses import dataclass
from typing import TYPE_CHECKING, Any

from sqlalchemy import create_engine, text

from backend.services.datasource_probe import build_sqlalchemy_url

if TYPE_CHECKING:
    from backend.models.datasource import Datasource

logger = logging.getLogger(__name__)


@dataclass
class DownloadedFile:
    """Archivo descargado desde un datasource."""

    name: str
    content: bytes
    content_type: str | None = None
    source_uri: str | None = None


class Connector(ABC):
    """Abstracción de conector para datasources (paridad con SofIA connector.py)."""

    @abstractmethod
    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        """Prueba conectividad; retorna dict con sample."""

    @abstractmethod
    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        """Descarga archivos que coincidan con el patrún desde el folder."""

    @staticmethod
    def from_type(ds_type: str) -> "Connector":
        """Factory: retorna el conector adecuado por tipo."""
        mapping = {
            "sql": SqlConnector,
            "s3": S3Connector,
            "drive": DriveConnector,
            "git": GitConnector,
            "sharepoint": SharepointConnector,
            "sharepoint-graph": SharepointGraphConnector,
            "smb": SmbConnector,
        }
        cls = mapping.get(ds_type)
        if not cls:
            raise ValueError(f"Unsupported datasource type: {ds_type}")
        return cls()


class SqlConnector(Connector):
    """Conector SQL: queries + sample rows."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        """Reutiliza la lógica de probe."""
        from backend.services.datasource_probe import probe_sql

        ok, msg, sample = probe_sql(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def query(
        self,
        datasource: Datasource,
        sql_query: str,
        content_columns: list[str] | None = None,
    ) -> list[dict[str, Any]]:
        """Ejecuta la query y devuelve filas con las columnas indicadas."""
        url = build_sqlalchemy_url(datasource.config)
        engine = create_engine(str(url))
        rows: list[dict] = []
        try:
            with engine.connect() as conn:
                result = conn.execute(text(sql_query))
                cols = result.keys()
                for row in result.mappings():
                    item = dict(row)
                    if content_columns:
                        for col in content_columns:
                            if col not in item:
                                logger.warning(
                                    "Column %s not found in query result; available: %s",
                                    col,
                                    list(cols),
                                )
                    rows.append(item)
        finally:
            engine.dispose()
        return rows

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("SQL datasource does not support file download")


class _BlobConnector(Connector):
    """Base para conectores de ficheros (S3, Drive, Git, etc.)."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        return {"ok": True, "message": None, "sample": {}}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError


class S3Connector(_BlobConnector):
    """Conector S3: lista objetos y descarga."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_s3

        ok, msg, sample = probe_s3(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        import fnmatch

        try:
            import boto3
        except ImportError as e:
            raise ValueError("boto3 is not installed") from e

        cfg = datasource.config
        bucket = cfg.get("bucket")
        if not bucket:
            raise ValueError("S3 config missing 'bucket'")

        kwargs = dict(
            aws_access_key_id=cfg.get("aws_access_key_id"),
            aws_secret_access_key=cfg.get("aws_secret_access_key"),
            region_name=(cfg.get("aws_region") or "").strip() or "us-east-1",
        )
        eu = (cfg.get("endpoint_url") or "").strip()
        if eu:
            kwargs["endpoint_url"] = eu
        client = boto3.client("s3", **kwargs)

        prefix = (folder_path or "").lstrip("/")
        if prefix and not prefix.endswith("/"):
            prefix += "/"

        paginator = client.get_paginator("list_objects_v2")
        pages = paginator.paginate(Bucket=bucket, Prefix=prefix)

        files: list[DownloadedFile] = []
        for page in pages:
            for obj in page.get("Contents", []):
                key: str = obj["Key"]
                if key.endswith("/"):
                    continue
                # Match file_pattern against the filename part
                filename = key.split("/")[-1]
                if not fnmatch.fnmatch(filename, file_pattern):
                    continue
                # Non-recursive: key must be exactly one level below prefix
                if not recursive:
                    relative = key[len(prefix) :]
                    if "/" in relative:
                        continue
                try:
                    resp = client.get_object(Bucket=bucket, Key=key)
                    body = resp["Body"].read()
                    ct = _content_type_from_key(key)
                    uri = f"s3-datasource:{datasource.id}:{key}"
                    files.append(
                        DownloadedFile(
                            name=filename, content=body, content_type=ct, source_uri=uri
                        )
                    )
                except Exception:
                    logger.exception("Failed to download s3://%s/%s", bucket, key)
        return files


class DriveConnector(_BlobConnector):
    """Conector Google Drive: lista y descarga ficheros."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_drive

        ok, msg, sample = probe_drive(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("Drive download not yet implemented")


class GitConnector(_BlobConnector):
    """Conector Git: descarga desde repo."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_git

        ok, msg, sample = probe_git(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("Git download not yet implemented")


class SharepointConnector(_BlobConnector):
    """Conector SharePoint REST."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_sharepoint

        ok, msg, sample = probe_sharepoint(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("SharePoint download not yet implemented")


class SharepointGraphConnector(_BlobConnector):
    """Conector SharePoint Graph API."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_sharepoint_graph

        ok, msg, sample = probe_sharepoint_graph(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("SharePoint Graph download not yet implemented")


class SmbConnector(_BlobConnector):
    """Conector SMB/CIFS."""

    async def try_connection(self, datasource: Datasource) -> dict[str, Any]:
        from backend.services.datasource_probe import probe_smb

        ok, msg, sample = probe_smb(datasource.config)
        return {"ok": ok, "message": msg, "sample": sample}

    async def download(
        self,
        datasource: Datasource,
        folder_path: str,
        file_pattern: str,
        recursive: bool = False,
    ) -> list[DownloadedFile]:
        raise NotImplementedError("SMB download not yet implemented")


def _content_type_from_key(key: str) -> str | None:
    kl = key.lower()
    if kl.endswith(".pdf"):
        return "application/pdf"
    if kl.endswith(".json"):
        return "application/json"
    if kl.endswith((".md", ".markdown")):
        return "text/markdown"
    if kl.endswith(".txt"):
        return "text/plain"
    return None
