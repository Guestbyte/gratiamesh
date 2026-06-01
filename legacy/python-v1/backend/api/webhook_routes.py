"""API REST: webhooks CRUD + test delivery."""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException, Request
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.schemas.webhook import (
    WebhookCreate,
    WebhookResponse,
    WebhookTestResponse,
    WebhookUpdate,
)
from backend.services.webhook_crud import (
    create_webhook,
    delete_webhook,
    get_webhook,
    list_webhooks,
    update_webhook,
    webhook_to_response,
)
from backend.services.webhook_delivery import deliver_test_webhook

router = APIRouter(tags=["webhooks"])


def _require_admin(request: Request):
    """Defense-in-depth: ensure the caller is admin (middleware already enforces this)."""
    user = getattr(request.state, "user", None)
    if not user or not user.is_admin:
        raise HTTPException(status_code=403, detail="Admin required")
    return user


@router.get("", response_model=list[WebhookResponse])
def list_webhooks_endpoint(
    request: Request,
    skip: int = 0,
    limit: int = 100,
    db: Session = Depends(get_db),
):
    """List all webhooks."""
    _require_admin(request)
    return [webhook_to_response(wh) for wh in list_webhooks(db, skip=skip, limit=limit)]


@router.get("/{webhook_id}", response_model=WebhookResponse)
def get_webhook_endpoint(
    request: Request,
    webhook_id: int,
    db: Session = Depends(get_db),
):
    """Get a single webhook by id."""
    _require_admin(request)
    wh = get_webhook(db, webhook_id)
    if not wh:
        raise HTTPException(status_code=404, detail="Webhook not found")
    return webhook_to_response(wh)


@router.post("", response_model=WebhookResponse, status_code=201)
def create_webhook_endpoint(
    request: Request,
    body: WebhookCreate,
    db: Session = Depends(get_db),
):
    """Create a new webhook."""
    _require_admin(request)
    try:
        return webhook_to_response(create_webhook(db, body))
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc


@router.put("/{webhook_id}", response_model=WebhookResponse)
def update_webhook_endpoint(
    request: Request,
    webhook_id: int,
    body: WebhookUpdate,
    db: Session = Depends(get_db),
):
    """Update an existing webhook."""
    _require_admin(request)
    wh = update_webhook(db, webhook_id, body)
    if not wh:
        raise HTTPException(status_code=404, detail="Webhook not found")
    return webhook_to_response(wh)


@router.delete("/{webhook_id}", status_code=204)
def delete_webhook_endpoint(
    request: Request,
    webhook_id: int,
    db: Session = Depends(get_db),
):
    """Delete a webhook."""
    _require_admin(request)
    if not delete_webhook(db, webhook_id):
        raise HTTPException(status_code=404, detail="Webhook not found")
    return None


@router.post("/{webhook_id}/test", response_model=WebhookTestResponse)
async def test_webhook_endpoint(
    request: Request,
    webhook_id: int,
    db: Session = Depends(get_db),
):
    """Send a test payload to the webhook URL and report the result."""
    _require_admin(request)
    wh = get_webhook(db, webhook_id)
    if not wh:
        raise HTTPException(status_code=404, detail="Webhook not found")
    return await deliver_test_webhook(wh)
