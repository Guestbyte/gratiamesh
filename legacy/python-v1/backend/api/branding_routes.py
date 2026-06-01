"""Branding público (avatar) y gestión admin (subir/eliminar)."""

from __future__ import annotations

from fastapi import APIRouter, Depends, File, HTTPException, UploadFile
from fastapi.responses import Response
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.schemas.app_settings import AppSettingsResponse
from backend.schemas.branding import BrandingPublicResponse
from backend.services.app_settings_service import get_app_settings
from backend.services.branding import (
    app_settings_response_from_row,
    avatar_url_for_row,
    clear_system_avatar,
    read_avatar_bytes,
    save_system_avatar,
)

router = APIRouter()


@router.get("/branding", response_model=BrandingPublicResponse)
def get_branding_public(db: Session = Depends(get_db)):
    """JSON con avatar_url (ruta pública) para login y UI sin sesión."""
    row = get_app_settings(db)
    name = str(getattr(row, "app_display_name", None) or "").strip() or "SofIA"
    return BrandingPublicResponse(
        app_display_name=name[:128],
        avatar_url=avatar_url_for_row(row),
    )


@router.get("/branding/avatar")
def get_branding_avatar(db: Session = Depends(get_db)):
    """Bytes del avatar (PNG/JPEG/GIF/WebP) según MIME en BD."""
    pair = read_avatar_bytes(db)
    if not pair:
        raise HTTPException(status_code=404, detail="No avatar")
    data, mime = pair
    return Response(
        content=data,
        media_type=mime,
        headers={"Cache-Control": "public, max-age=3600"},
    )


@router.post("/app-settings/branding/avatar", response_model=AppSettingsResponse)
async def post_app_settings_branding_avatar(
    file: UploadFile = File(...),
    db: Session = Depends(get_db),
):
    """Sube imagen de sistema (admin). PNG, JPEG, GIF o WebP; máx. 2 MB."""
    raw = await file.read()
    if not raw:
        raise HTTPException(status_code=400, detail="Empty file")
    row = save_system_avatar(db, raw)
    return app_settings_response_from_row(row)


@router.delete("/app-settings/branding/avatar", response_model=AppSettingsResponse)
def delete_app_settings_branding_avatar(db: Session = Depends(get_db)):
    """Elimina avatar de sistema (admin)."""
    row = clear_system_avatar(db)
    return app_settings_response_from_row(row)
