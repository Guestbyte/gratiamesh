"""
Operaciones de objetos sobre la configuración persistida (p. ej. futuros uploads).
"""

from __future__ import annotations

import logging
from typing import Optional

from sqlalchemy.orm import Session

logger = logging.getLogger(__name__)

from botocore.exceptions import ClientError

from backend.services.s3_dynamic import client_from_storage_source
from backend.services.storage_crud import resolve_purpose


def build_object_key(prefix: str, *parts: str) -> str:
    segs = [p.strip().strip("/") for p in (prefix, *parts) if p and p.strip()]
    return "/".join(segs)


def _ensure_bucket_exists(client, bucket: str) -> Optional[str]:
    """
    Asegura que el bucket existe (MinIO/S3 suelen fallar en put si no existe).
    Devuelve None si OK, o mensaje de error si no se pudo crear/verificar.
    """
    b = (bucket or "").strip()
    if not b:
        return "Empty bucket name"
    try:
        client.head_bucket(Bucket=b)
        return None
    except ClientError as e:
        code = (e.response.get("Error") or {}).get("Code", "") or ""
        http = (e.response.get("ResponseMetadata") or {}).get("HTTPStatusCode")
        if code in ("404", "NoSuchBucket", "NotFound") or http == 404:
            try:
                client.create_bucket(Bucket=b)
                return None
            except Exception as ce:
                msg = f"Could not create bucket {b!r}: {ce}"
                logger.error(msg)
                return msg
        msg = f"head_bucket failed for {b!r}: {e}"
        logger.error(msg)
        return msg
    except Exception as e:
        msg = f"head_bucket failed for {b!r}: {e}"
        logger.error(msg)
        return msg


def put_bytes_for_purpose(
    db: Session,
    purpose: str,
    relative_key: str,
    body: bytes,
    content_type: Optional[str] = None,
) -> tuple[bool, Optional[str]]:
    """
    Sube bytes al bucket/prefijo resueltos para el propósito.
    relative_key no debe empezar por /.

    Returns:
        (True, None) si OK, o (False, mensaje de error) si falla.
    """
    resolved = resolve_purpose(db, purpose)
    if not resolved:
        logger.warning(f"No storage binding for purpose {purpose!r}")
        return False, "No storage binding or missing credentials"
    src, ak, sk, bucket, pfx = resolved
    client = client_from_storage_source(src, ak, sk)
    bucket_err = _ensure_bucket_exists(client, bucket)
    if bucket_err:
        return False, bucket_err
    key = build_object_key(pfx, relative_key) if pfx else relative_key.lstrip("/")
    try:
        extra = {}
        if content_type:
            extra["ContentType"] = content_type
        client.put_object(Bucket=bucket, Key=key, Body=body, **extra)
        return True, None
    except Exception as e:
        msg = str(e)
        logger.error(
            f"S3 put_object failed for purpose={purpose} bucket={bucket!r} key={key!r}: {e}"
        )
        return False, msg


def get_bytes_for_purpose(
    db: Session,
    purpose: str,
    relative_key: str,
) -> tuple[bytes, str | None] | None:
    """
    Descarga un objeto del bucket del propósito.
    Devuelve (body, content_type) o None si no hay binding o falla la lectura.
    """
    resolved = resolve_purpose(db, purpose)
    if not resolved:
        return None
    src, ak, sk, bucket, pfx = resolved
    client = client_from_storage_source(src, ak, sk)
    key = build_object_key(pfx, relative_key) if pfx else relative_key.lstrip("/")
    try:
        o = client.get_object(Bucket=bucket, Key=key)
        body = o["Body"].read()
        ct = o.get("ContentType")
        return (body, ct)
    except Exception as e:
        logger.error(f"S3 get_object failed for purpose={purpose} key={key!r}: {e}")
        return None


def delete_object_for_purpose(db: Session, purpose: str, relative_key: str) -> bool:
    """Elimina un objeto del bucket del propósito; False si no hay binding o falla."""
    resolved = resolve_purpose(db, purpose)
    if not resolved:
        return False
    src, ak, sk, bucket, pfx = resolved
    client = client_from_storage_source(src, ak, sk)
    key = build_object_key(pfx, relative_key) if pfx else relative_key.lstrip("/")
    try:
        client.delete_object(Bucket=bucket, Key=key)
        return True
    except Exception as e:
        logger.error(f"S3 delete_object failed for purpose={purpose} key={key!r}: {e}")
        return False
