"""Avatar / branding: MinIO (purpose avatars) si hay binding; si no, BLOB en app_settings; legado en disco."""

from __future__ import annotations

from pathlib import Path

from fastapi import HTTPException
from sqlalchemy.orm import Session

from backend.models.app_settings import AppSettings
from backend.services.app_settings_service import get_app_settings

AVATAR_FILENAME = "system-avatar"
MAX_AVATAR_BYTES = 2 * 1024 * 1024
PUBLIC_AVATAR_PATH = "/api/v1/branding/avatar"
# Objeto fijo en el bucket del propósito `avatars` (prefijo del binding se antepone).
SYSTEM_AVATAR_OBJECT_KEY = "system/gratiamesh-brand-avatar"
STORAGE_PURPOSE_AVATARS = "avatars"


def branding_dir() -> Path:
    """Directorio `data/branding` bajo la raíz del paquete backend (cwd típico: /app)."""
    return Path(__file__).resolve().parents[2] / "data" / "branding"


def avatar_disk_path() -> Path:
    return branding_dir() / AVATAR_FILENAME


def detect_image_mime(data: bytes) -> str:
    if len(data) > MAX_AVATAR_BYTES:
        raise HTTPException(status_code=413, detail="Image too large (max 2 MB)")
    if len(data) < 12:
        raise HTTPException(status_code=400, detail="Invalid image")
    if data.startswith(b"\x89PNG\r\n\x1a\n"):
        return "image/png"
    if data[:3] == b"\xff\xd8\xff":
        return "image/jpeg"
    if data[:6] in (b"GIF87a", b"GIF89a"):
        return "image/gif"
    if data.startswith(b"RIFF") and len(data) >= 12 and data[8:12] == b"WEBP":
        return "image/webp"
    raise HTTPException(
        status_code=400, detail="Unsupported format (use PNG, JPEG, GIF or WebP)"
    )


def _unlink_disk_legacy() -> None:
    p = avatar_disk_path()
    if p.is_file():
        try:
            p.unlink()
        except OSError:
            pass


def has_system_avatar(row: AppSettings | None) -> bool:
    if row is None:
        return False
    m = getattr(row, "system_avatar_mime", None)
    if not m or not str(m).strip():
        return False
    backend = getattr(row, "system_avatar_backend", None)
    if backend == "database":
        return bool(getattr(row, "system_avatar_blob", None))
    if backend == "s3":
        return True
    # Legado: solo mime + fichero en disco (antes de backend/blob)
    return avatar_disk_path().is_file()


def avatar_url_for_row(row: AppSettings) -> str | None:
    if not has_system_avatar(row):
        return None
    return PUBLIC_AVATAR_PATH


def avatar_storage_for_row(row: AppSettings) -> str | None:
    """s3 | database | filesystem — coherente con system_avatar_backend y legado en disco."""
    if not has_system_avatar(row):
        return None
    backend = getattr(row, "system_avatar_backend", None)
    if backend == "s3":
        return "s3"
    if backend == "database":
        return "database"
    if avatar_disk_path().is_file():
        return "filesystem"
    return None


def app_settings_response_from_row(row: AppSettings):
    from backend.schemas.app_settings import AppSettingsResponse
    from backend.services.app_settings_service import get_llm_provider_defaults_from_row

    base = AppSettingsResponse.model_validate(row)
    sk = getattr(row, "langfuse_secret_key", None)
    lsk = getattr(row, "langsmith_api_key", None)
    mt = getattr(row, "metrics_token", None)
    sp = getattr(row, "smtp_password_encrypted", None)
    sg = getattr(row, "sendgrid_api_key_encrypted", None)
    rs = getattr(row, "resend_api_key_encrypted", None)
    return base.model_copy(
        update={
            "avatar_url": avatar_url_for_row(row),
            "avatar_storage": avatar_storage_for_row(row),
            "llm_provider_defaults": get_llm_provider_defaults_from_row(row),
            "langfuse_secret_key_set": bool(sk and str(sk).strip()),
            "langsmith_api_key_set": bool(lsk and str(lsk).strip()),
            "metrics_token_set": bool(mt and str(mt).strip()),
            "smtp_password_set": bool(sp and str(sp).strip()),
            "sendgrid_api_key_set": bool(sg and str(sg).strip()),
            "resend_api_key_set": bool(rs and str(rs).strip()),
        }
    )


def save_system_avatar(db: Session, data: bytes) -> AppSettings:
    from backend.models.storage_config import StoragePurposeBinding
    from backend.services.storage_crud import resolve_purpose
    from backend.services.storage_files import (
        delete_object_for_purpose,
        put_bytes_for_purpose,
    )

    mime = detect_image_mime(data)
    row = get_app_settings(db)
    prev_backend = getattr(row, "system_avatar_backend", None)

    binding = (
        db.query(StoragePurposeBinding)
        .filter(StoragePurposeBinding.purpose == STORAGE_PURPOSE_AVATARS)
        .first()
    )
    resolved = resolve_purpose(db, STORAGE_PURPOSE_AVATARS)
    if binding and not resolved:
        raise HTTPException(
            status_code=400,
            detail=(
                "Avatars storage is mapped but credentials are missing or invalid. "
                "Open Settings → Storage, edit the MinIO source, and save the access key and secret."
            ),
        )

    if resolved:
        ok, err = put_bytes_for_purpose(
            db,
            STORAGE_PURPOSE_AVATARS,
            SYSTEM_AVATAR_OBJECT_KEY,
            data,
            content_type=mime,
        )
        if ok:
            _unlink_disk_legacy()
            row.system_avatar_mime = mime
            row.system_avatar_backend = "s3"
            row.system_avatar_blob = None
            db.commit()
            db.refresh(row)
            return row
        raise HTTPException(
            status_code=502,
            detail=(
                "Could not upload to object storage (MinIO/S3). "
                f"{err or 'Unknown error'}. "
                "Check that the bucket exists, the mapping for avatars is correct, and the endpoint is reachable from the backend."
            ),
        )

    # Sin binding para avatars → BLOB en la BD
    if prev_backend == "s3":
        delete_object_for_purpose(db, STORAGE_PURPOSE_AVATARS, SYSTEM_AVATAR_OBJECT_KEY)
    _unlink_disk_legacy()
    row.system_avatar_mime = mime
    row.system_avatar_backend = "database"
    row.system_avatar_blob = data
    db.commit()
    db.refresh(row)
    return row


def clear_system_avatar(db: Session) -> AppSettings:
    from backend.services.storage_files import delete_object_for_purpose

    row = get_app_settings(db)
    bk = getattr(row, "system_avatar_backend", None)
    if bk == "s3":
        delete_object_for_purpose(db, STORAGE_PURPOSE_AVATARS, SYSTEM_AVATAR_OBJECT_KEY)
    _unlink_disk_legacy()
    row.system_avatar_mime = None
    row.system_avatar_backend = None
    row.system_avatar_blob = None
    db.commit()
    db.refresh(row)
    return row


def read_avatar_bytes(db: Session) -> tuple[bytes, str] | None:
    from backend.services.storage_files import get_bytes_for_purpose

    row = get_app_settings(db)
    if not has_system_avatar(row):
        return None
    mime = str(row.system_avatar_mime or "").strip()
    backend = getattr(row, "system_avatar_backend", None)

    if backend == "s3":
        pair = get_bytes_for_purpose(
            db, STORAGE_PURPOSE_AVATARS, SYSTEM_AVATAR_OBJECT_KEY
        )
        if not pair:
            return None
        data, ct = pair
        if ct and str(ct).strip().lower().startswith("image/"):
            return (data, str(ct).split(";")[0].strip())
        return (data, mime)

    if backend == "database":
        blob = getattr(row, "system_avatar_blob", None)
        if not blob:
            return None
        return (bytes(blob), mime)

    p = avatar_disk_path()
    if p.is_file():
        return (p.read_bytes(), mime)
    return None
