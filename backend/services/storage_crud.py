"""CRUD y resolución de almacenamiento S3."""

from __future__ import annotations

from sqlalchemy.orm import Session

import logging

from backend.core.crypto_secrets import decrypt_secret, encrypt_secret

logger = logging.getLogger(__name__)
from backend.models.storage_config import StoragePurposeBinding, StorageSource
from backend.schemas.storage import (
    StorageBindingsUpdate,
    StoragePurposeBindingItem,
    StorageSourceCreate,
    StorageSourceUpdate,
)


def list_storage_sources(db: Session) -> list[StorageSource]:
    return db.query(StorageSource).order_by(StorageSource.id.asc()).all()


def get_storage_source(db: Session, source_id: int) -> StorageSource | None:
    return db.query(StorageSource).filter(StorageSource.id == source_id).first()


def get_storage_source_by_name(db: Session, name: str) -> StorageSource | None:
    return db.query(StorageSource).filter(StorageSource.name == name).first()


def create_storage_source(db: Session, data: StorageSourceCreate) -> StorageSource:
    ak = (data.access_key or "").strip()
    sk = (data.secret_key or "").strip()
    row = StorageSource(
        name=data.name.strip(),
        endpoint_url=data.endpoint_url.strip(),
        region=data.region.strip() or "us-east-1",
        use_ssl=data.use_ssl,
        addressing_style=data.addressing_style,
        access_key_encrypted=encrypt_secret(ak),
        secret_key_encrypted=encrypt_secret(sk),
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return row


def update_storage_source(
    db: Session, source_id: int, data: StorageSourceUpdate
) -> StorageSource | None:
    row = get_storage_source(db, source_id)
    if not row:
        return None
    if data.name is not None:
        row.name = data.name.strip()
    if data.endpoint_url is not None:
        row.endpoint_url = data.endpoint_url.strip()
    if data.region is not None:
        row.region = data.region.strip() or "us-east-1"
    if data.use_ssl is not None:
        row.use_ssl = data.use_ssl
    if data.addressing_style is not None:
        row.addressing_style = data.addressing_style
    if data.access_key is not None and data.access_key.strip():
        row.access_key_encrypted = encrypt_secret(data.access_key.strip())
    if data.secret_key is not None and data.secret_key.strip():
        row.secret_key_encrypted = encrypt_secret(data.secret_key.strip())
    db.commit()
    db.refresh(row)
    return row


def delete_storage_source(db: Session, source_id: int) -> bool:
    row = get_storage_source(db, source_id)
    if not row:
        return False
    db.delete(row)
    db.commit()
    return True


def list_bindings(db: Session) -> list[StoragePurposeBinding]:
    return (
        db.query(StoragePurposeBinding)
        .order_by(StoragePurposeBinding.purpose.asc())
        .all()
    )


def replace_bindings(
    db: Session, body: StorageBindingsUpdate
) -> list[StoragePurposeBinding]:
    purposes_seen: set[str] = set()
    for b in body.bindings:
        if b.purpose in purposes_seen:
            raise ValueError(f"Duplicate purpose: {b.purpose}")
        purposes_seen.add(b.purpose)

    db.query(StoragePurposeBinding).delete()
    for item in body.bindings:
        src = get_storage_source(db, item.storage_source_id)
        if not src:
            raise ValueError(f"storage_source_id {item.storage_source_id} not found")
        db.add(
            StoragePurposeBinding(
                purpose=item.purpose,
                storage_source_id=item.storage_source_id,
                bucket_name=item.bucket_name.strip(),
                object_prefix=(item.object_prefix or "").strip().strip("/"),
            )
        )
    db.commit()
    return list_bindings(db)


def source_credentials(source: StorageSource) -> tuple[str, str]:
    return (
        decrypt_secret(source.access_key_encrypted),
        decrypt_secret(source.secret_key_encrypted),
    )


def resolve_purpose(
    db: Session, purpose: str
) -> tuple[StorageSource, str, str, str, str] | None:
    """
    Devuelve (source, access_key, secret_key, bucket, prefix) o None.
    """
    b = (
        db.query(StoragePurposeBinding)
        .filter(StoragePurposeBinding.purpose == purpose)
        .first()
    )
    if not b:
        return None
    src = get_storage_source(db, b.storage_source_id)
    if not src:
        return None
    ak, sk = source_credentials(src)
    if not ak or not sk:
        logger.warning(
            "Storage purpose %r: source id=%s has empty access/secret after decrypt; "
            "re-save credentials in Settings → Storage",
            purpose,
            getattr(src, "id", None),
        )
        return None
    prefix = b.object_prefix or ""
    return (src, ak, sk, b.bucket_name, prefix)
