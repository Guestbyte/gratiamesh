import asyncio
import base64
import json
import logging
from datetime import datetime, timezone

import httpx
import logfire

from backend.core.crypto_secrets import decrypt_secret
from backend.core.utc_now import utc_now_naive
from backend.models.webhook import Webhook
from backend.models.webhook_delivery import WebhookDelivery

logger = logging.getLogger(__name__)

WEBHOOK_DELIVERY_QUEUE: asyncio.Queue[dict] = asyncio.Queue(maxsize=1000)

HTTP_TIMEOUT_SECONDS = 30
RETRY_DELAYS: list[float] = [0, 5, 15, 45]


def _build_headers(wh: Webhook) -> dict[str, str]:
    headers: dict[str, str] = {"Content-Type": "application/json"}
    if wh.auth_type == "bearer":
        secret = (
            decrypt_secret(wh.auth_secret_encrypted) if wh.auth_secret_encrypted else ""
        )
        if secret:
            headers["Authorization"] = f"Bearer {secret}"
    elif wh.auth_type == "basic":
        secret = (
            decrypt_secret(wh.auth_secret_encrypted) if wh.auth_secret_encrypted else ""
        )
        if secret:
            encoded = base64.b64encode(secret.encode("utf-8")).decode("ascii")
            headers["Authorization"] = f"Basic {encoded}"
    elif wh.auth_type == "custom":
        secret = (
            decrypt_secret(wh.auth_secret_encrypted) if wh.auth_secret_encrypted else ""
        )
        if secret:
            try:
                custom = json.loads(secret)
                if isinstance(custom, dict):
                    headers.update(custom)
            except (json.JSONDecodeError, TypeError):
                pass

    if wh.custom_headers_json:
        try:
            extra = json.loads(wh.custom_headers_json)
            if isinstance(extra, dict):
                headers.update(extra)
        except (json.JSONDecodeError, TypeError):
            pass

    return headers


def _record_delivery(
    db,
    webhook_id: int,
    event_type: str,
    payload_json: str,
    status_code: int | None,
    response_body: str | None,
    retry_count: int,
    success: bool,
) -> None:
    delivery = WebhookDelivery(
        webhook_id=webhook_id,
        event_type=event_type,
        payload_json=payload_json,
        status_code=status_code,
        response_body=response_body,
        retry_count=retry_count,
        success=success,
        attempted_at=utc_now_naive(),
    )
    db.add(delivery)
    db.commit()


async def _send_webhook_request(
    url: str,
    headers: dict[str, str],
    payload_json: str,
) -> tuple[int | None, str | None, bool]:
    try:
        async with httpx.AsyncClient(timeout=HTTP_TIMEOUT_SECONDS) as client:
            resp = await client.post(url, headers=headers, content=payload_json)
            success = 200 <= resp.status_code < 300
            body = resp.text[:4096] if resp.text else None
            return resp.status_code, body, success
    except (httpx.HTTPError, httpx.TimeoutException) as exc:
        logger.warning("webhook delivery failed: %s", exc)
        return None, str(exc)[:1024], False


async def deliver_webhook(wh: Webhook, event_type: str, payload: dict, db) -> None:
    payload_json = json.dumps(payload, default=str)
    headers = _build_headers(wh)
    success = False
    status_code: int | None = None
    response_body: str | None = None

    for attempt, delay in enumerate(RETRY_DELAYS):
        if delay > 0:
            await asyncio.sleep(delay)

        status_code, response_body, success = await _send_webhook_request(
            wh.url,
            headers,
            payload_json,
        )
        if success:
            _record_delivery(
                db,
                wh.id,
                event_type,
                payload_json,
                status_code,
                response_body,
                attempt,
                True,
            )
            return

    _record_delivery(
        db,
        wh.id,
        event_type,
        payload_json,
        status_code,
        response_body,
        len(RETRY_DELAYS) - 1,
        False,
    )


def enqueue_webhook_delivery(
    webhook_id: int,
    event_type: str,
    payload: dict,
) -> bool:
    try:
        WEBHOOK_DELIVERY_QUEUE.put_nowait(
            {
                "webhook_id": webhook_id,
                "event_type": event_type,
                "payload": payload,
            }
        )
        return True
    except asyncio.QueueFull:
        logger.warning("webhook delivery queue full, dropping event %s", event_type)
        return False


async def deliver_test_webhook(wh: Webhook) -> dict:
    """Send a test payload to a webhook and return the result."""
    import time

    payload = {
        "event_type": "webhook.test",
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "data": {"message": "This is a test webhook delivery"},
    }
    payload_json = json.dumps(payload, default=str)
    headers = _build_headers(wh)
    start = time.time()
    status_code, response_body, success = await _send_webhook_request(
        wh.url,
        headers,
        payload_json,
    )
    latency_ms = round((time.time() - start) * 1000, 2)
    error = None if success else (response_body or "Webhook delivery failed")
    return {
        "success": success,
        "status_code": status_code,
        "response_body": response_body,
        "latency_ms": latency_ms,
        "error": error,
    }


@logfire.instrument("run_webhook_delivery_loop")
async def run_webhook_delivery_loop() -> None:
    from backend.core.database import get_session_local
    from backend.models.webhook import Webhook as WebhookModel

    logger.info("webhook delivery loop started")
    while True:
        item = await WEBHOOK_DELIVERY_QUEUE.get()
        SessionLocal = get_session_local()
        db = SessionLocal()
        try:
            wh = (
                db.query(WebhookModel)
                .filter(WebhookModel.id == item["webhook_id"])
                .first()
            )
            if not wh or not wh.enabled:
                continue
            await deliver_webhook(wh, item["event_type"], item["payload"], db)
        except Exception:
            logger.exception("error in webhook delivery loop")
        finally:
            db.close()
