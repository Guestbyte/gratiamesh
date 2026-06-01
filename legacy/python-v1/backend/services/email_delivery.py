"""
Envío de emails para alertas.

Backends soportados:
- SMTP (stdlib smtplib)
- Sendgrid (HTTP API)
- Resend (HTTP API)

Los secretos viven en `app_settings` cifrados (Fernet) y no se exponen por API.
"""

from __future__ import annotations

import asyncio
import smtplib
import ssl
from dataclasses import dataclass
from email.message import EmailMessage
from typing import Protocol

import httpx

from backend.core.crypto_secrets import decrypt_secret
from backend.models.app_settings import AppSettings


class EmailDeliveryError(RuntimeError):
    pass


@dataclass(frozen=True)
class EmailPayload:
    to: list[str]
    cc: list[str]
    subject: str
    text: str
    html: str | None = None


class EmailBackend(Protocol):
    async def send(self, payload: EmailPayload) -> None: ...


def _clean_emails(items: list[str] | None) -> list[str]:
    if not items:
        return []
    out: list[str] = []
    for x in items:
        s = (x or "").strip()
        if not s:
            continue
        # Validación mínima (no RFC completa).
        if "@" not in s or "." not in s.split("@", 1)[-1]:
            continue
        out.append(s[:320])
    # Dedup conservando orden
    seen = set()
    dedup: list[str] = []
    for e in out:
        if e.lower() in seen:
            continue
        seen.add(e.lower())
        dedup.append(e)
    return dedup


def _from_fields(row: AppSettings) -> tuple[str, str]:
    name = (getattr(row, "email_from_name", None) or "").strip() or "SofIA"
    email = (getattr(row, "email_from_email", None) or "").strip()
    if not email:
        raise EmailDeliveryError("Email from address is not configured")
    return (name[:128], email[:256])


class SMTPBackend:
    def __init__(self, row: AppSettings):
        self._host = (getattr(row, "smtp_host", None) or "").strip()
        self._port = int(getattr(row, "smtp_port", None) or 0)
        self._user = (getattr(row, "smtp_username", None) or "").strip() or None
        self._pw = decrypt_secret(getattr(row, "smtp_password_encrypted", None) or "")
        self._use_tls = bool(getattr(row, "smtp_use_tls", True))
        self._from_name, self._from_email = _from_fields(row)
        if not self._host or not self._port:
            raise EmailDeliveryError("SMTP host/port not configured")

    async def send(self, payload: EmailPayload) -> None:
        msg = EmailMessage()
        msg["Subject"] = payload.subject[:250]
        msg["From"] = f"{self._from_name} <{self._from_email}>"
        msg["To"] = ", ".join(payload.to)
        if payload.cc:
            msg["Cc"] = ", ".join(payload.cc)
        msg.set_content(payload.text)
        if payload.html:
            msg.add_alternative(payload.html, subtype="html")

        def _send_sync():
            context = ssl.create_default_context()
            if self._use_tls:
                with smtplib.SMTP_SSL(
                    self._host, self._port, context=context, timeout=20
                ) as s:
                    if self._user and self._pw:
                        s.login(self._user, self._pw)
                    s.send_message(msg)
            else:
                with smtplib.SMTP(self._host, self._port, timeout=20) as s:
                    s.ehlo()
                    try:
                        s.starttls(context=context)
                        s.ehlo()
                    except Exception:
                        # Si el servidor no soporta STARTTLS, seguimos en claro (config explícita).
                        pass
                    if self._user and self._pw:
                        s.login(self._user, self._pw)
                    s.send_message(msg)

        try:
            await asyncio.to_thread(_send_sync)
        except Exception as e:
            raise EmailDeliveryError(
                f"SMTP send failed: {type(e).__name__}: {e}"
            ) from e


class SendgridBackend:
    def __init__(self, row: AppSettings):
        self._api_key = decrypt_secret(
            getattr(row, "sendgrid_api_key_encrypted", None) or ""
        )
        self._from_name, self._from_email = _from_fields(row)
        if not self._api_key:
            raise EmailDeliveryError("Sendgrid API key not configured")

    async def send(self, payload: EmailPayload) -> None:
        url = "https://api.sendgrid.com/v3/mail/send"
        headers = {
            "Authorization": f"Bearer {self._api_key}",
            "Content-Type": "application/json",
        }
        personalizations = [{"to": [{"email": e} for e in payload.to]}]
        if payload.cc:
            personalizations[0]["cc"] = [{"email": e} for e in payload.cc]
        content = [{"type": "text/plain", "value": payload.text}]
        if payload.html:
            content.append({"type": "text/html", "value": payload.html})
        body = {
            "from": {"email": self._from_email, "name": self._from_name},
            "personalizations": personalizations,
            "subject": payload.subject[:250],
            "content": content,
        }
        async with httpx.AsyncClient(timeout=20.0) as client:
            r = await client.post(url, headers=headers, json=body)
            if r.status_code >= 300:
                raise EmailDeliveryError(
                    f"Sendgrid HTTP {r.status_code}: {r.text[:500]}"
                )


class ResendBackend:
    def __init__(self, row: AppSettings):
        self._api_key = decrypt_secret(
            getattr(row, "resend_api_key_encrypted", None) or ""
        )
        self._from_name, self._from_email = _from_fields(row)
        if not self._api_key:
            raise EmailDeliveryError("Resend API key not configured")

    async def send(self, payload: EmailPayload) -> None:
        url = "https://api.resend.com/emails"
        headers = {
            "Authorization": f"Bearer {self._api_key}",
            "Content-Type": "application/json",
        }
        body = {
            "from": f"{self._from_name} <{self._from_email}>",
            "to": payload.to,
            "cc": payload.cc or None,
            "subject": payload.subject[:250],
            "text": payload.text,
            "html": payload.html,
        }
        async with httpx.AsyncClient(timeout=20.0) as client:
            r = await client.post(url, headers=headers, json=body)
            if r.status_code >= 300:
                raise EmailDeliveryError(f"Resend HTTP {r.status_code}: {r.text[:500]}")


def email_backend_from_settings(row: AppSettings) -> EmailBackend:
    p = (getattr(row, "email_provider", None) or "disabled").strip().lower()
    if p == "smtp":
        return SMTPBackend(row)
    if p == "sendgrid":
        return SendgridBackend(row)
    if p == "resend":
        return ResendBackend(row)
    raise EmailDeliveryError("Email provider is disabled")


async def send_test_email(row: AppSettings, *, to_email: str) -> None:
    to_list = _clean_emails([to_email])
    if not to_list:
        raise EmailDeliveryError("Invalid test email address")
    backend = email_backend_from_settings(row)
    payload = EmailPayload(
        to=to_list,
        cc=[],
        subject="SofIA Light test email",
        text="This is a test email from SofIA Light alerts system.",
        html=None,
    )
    await backend.send(payload)
