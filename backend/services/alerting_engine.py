"""
Motor de evaluación de reglas y envío de email.

Notas:
- Cada proceso evalúa reglas (si hay múltiples workers, podría duplicar emails).
  Para gratiamesh dev/prod single-process, OK. Si se ejecuta en multi-worker,
  se recomienda un lock distribuido o ejecutar engine en un solo worker.
"""

from __future__ import annotations

import asyncio
import json
from datetime import datetime, timedelta, timezone
from typing import Any

import logfire
from sqlalchemy.orm import Session

from backend.core.database import get_session_local
from backend.models.alert_rule import AlertRule
from backend.models.alert_rule_state import AlertRuleState
from backend.services.alert_rules_service import parse_rule_config, rule_to_emails
from backend.services.app_settings_service import get_app_settings
from backend.services.email_delivery import (
    EmailDeliveryError,
    EmailPayload,
    email_backend_from_settings,
)
from backend.services.readiness import run_readiness_checks
from backend.services.dashboard_stats import _sqlite_database_file_size_bytes


def _utcnow() -> datetime:
    return datetime.now(timezone.utc)


def _should_notify(st: AlertRuleState, *, now: datetime, cooldown_seconds: int) -> bool:
    if st.mute_until and st.mute_until > now:
        return False
    if cooldown_seconds <= 0:
        return True
    if st.last_notified_at is None:
        return True
    return (now - st.last_notified_at).total_seconds() >= cooldown_seconds


def _eval_db_size_gb(
    db: Session, rule: AlertRule, cfg: dict[str, Any]
) -> tuple[bool, dict[str, Any]]:
    threshold_gb = float(cfg.get("threshold_gb") or 0)
    # Para sqlite: usamos DATABASE_URL desde config (misma lógica del KPI).
    from backend.core.config import get_settings

    database_url = get_settings().database_url
    size_bytes = _sqlite_database_file_size_bytes(database_url)
    size_gb = size_bytes / (1024**3)
    met = threshold_gb > 0 and size_gb >= threshold_gb
    ctx = {
        "size_bytes": int(size_bytes),
        "size_gb": round(size_gb, 3),
        "threshold_gb": threshold_gb,
    }
    return met, ctx


def _eval_readiness_failed(
    db: Session, rule: AlertRule, cfg: dict[str, Any]
) -> tuple[bool, dict[str, Any]]:
    ok, checks, summary = run_readiness_checks()
    met = not ok
    return met, {"checks": checks.model_dump(), "summary": summary}


def _eval_scheduled_task_failures(
    db: Session, rule: AlertRule, cfg: dict[str, Any]
) -> tuple[bool, dict[str, Any]]:
    # Fuente: audit_events kind=system action startswith "task_failed:"
    from backend.models.audit_event import AuditEvent
    from sqlalchemy import func

    window_seconds = int(cfg.get("window_seconds") or 3600)
    threshold = int(cfg.get("threshold") or 1)
    since = _utcnow() - timedelta(seconds=max(60, min(window_seconds, 30 * 24 * 3600)))
    q = (
        db.query(func.count(AuditEvent.id))
        .filter(AuditEvent.event_kind == "system")
        .filter(AuditEvent.action.like("task_failed:%"))
        .filter(AuditEvent.created_at >= since)
    )
    n = int(q.scalar() or 0)
    met = n >= threshold
    return met, {
        "failures": n,
        "threshold": threshold,
        "window_seconds": window_seconds,
    }


_EVAL_BY_TYPE: dict[str, Any] = {
    "db_size_gb": _eval_db_size_gb,
    "readiness_failed": _eval_readiness_failed,
    "scheduled_task_failures": _eval_scheduled_task_failures,
}


async def _notify_rule(
    db: Session, rule: AlertRule, st: AlertRuleState, *, met_ctx: dict[str, Any]
) -> None:
    app = get_app_settings(db)
    backend = email_backend_from_settings(app)
    to, cc = rule_to_emails(rule)
    subject = f"[SofIA][{rule.severity.upper()}] {rule.name}"
    text = (
        f"Alert firing: {rule.name}\n"
        f"Type: {rule.type}\n"
        f"Severity: {rule.severity}\n"
        f"Time (UTC): {_utcnow().isoformat()}\n\n"
        f"Context:\n{json.dumps(met_ctx, indent=2, ensure_ascii=False)}\n"
    )
    payload = EmailPayload(to=to, cc=cc, subject=subject, text=text, html=None)
    await backend.send(payload)


def _transition_state(
    st: AlertRuleState,
    *,
    now: datetime,
    condition_met: bool,
    for_seconds: int,
) -> str:
    if not condition_met:
        st.state = "OK"
        st.first_met_at = None
        return st.state
    if st.first_met_at is None:
        st.first_met_at = now
        st.state = "PENDING" if for_seconds > 0 else "FIRING"
        return st.state
    elapsed = (now - st.first_met_at).total_seconds()
    if for_seconds > 0 and elapsed < for_seconds:
        st.state = "PENDING"
    else:
        st.state = "FIRING"
    return st.state


async def evaluate_rules_once() -> None:
    """Una pasada de evaluación (útil para tests/manual)."""
    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        now = _utcnow()
        rules = db.query(AlertRule).filter(AlertRule.enabled.is_(True)).all()
        for rule in rules:
            st = (
                db.query(AlertRuleState)
                .filter(AlertRuleState.rule_id == rule.id)
                .first()
            )
            if not st:
                st = AlertRuleState(rule_id=rule.id, state="OK")
                db.add(st)
                db.commit()
                db.refresh(st)

            st.last_eval_at = now
            st.last_error = None
            cfg = parse_rule_config(rule)
            fn = _EVAL_BY_TYPE.get(rule.type)
            if fn is None:
                st.last_error = f"Unknown rule type: {rule.type}"[:500]
                db.commit()
                continue
            try:
                met, ctx = fn(db, rule, cfg)
                st.last_context_json = json.dumps(ctx, ensure_ascii=False)
            except Exception as e:
                st.last_error = f"{type(e).__name__}: {e}"[:500]
                db.commit()
                continue

            prev = st.state
            cur = _transition_state(
                st, now=now, condition_met=bool(met), for_seconds=int(rule.for_seconds)
            )
            if cur == "FIRING" and prev != "FIRING":
                st.last_triggered_at = now

            if cur == "FIRING" and _should_notify(
                st, now=now, cooldown_seconds=int(rule.cooldown_seconds)
            ):
                try:
                    await _notify_rule(db, rule, st, met_ctx=ctx)
                    st.last_notified_at = now
                except EmailDeliveryError as e:
                    st.last_error = f"EmailDeliveryError: {e}"[:500]
                except Exception as e:
                    st.last_error = f"{type(e).__name__}: {e}"[:500]

            db.commit()
    finally:
        db.close()


async def run_alerting_engine_loop() -> None:
    await asyncio.sleep(0)
    logfire.info("background task started: alerting_engine")
    # Loop global con tick rápido; cada regla controla su schedule vía last_eval_at.
    while True:
        try:
            await _tick_scheduled()
        except Exception:
            logfire.exception("alerting engine tick failed")
        await asyncio.sleep(5)


async def _tick_scheduled() -> None:
    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        now = _utcnow()
        rules = db.query(AlertRule).filter(AlertRule.enabled.is_(True)).all()
        if not rules:
            return
        for rule in rules:
            st = (
                db.query(AlertRuleState)
                .filter(AlertRuleState.rule_id == rule.id)
                .first()
            )
            if not st:
                st = AlertRuleState(rule_id=rule.id, state="OK")
                db.add(st)
                db.commit()
                db.refresh(st)
            last = st.last_eval_at
            due = last is None or (now - last).total_seconds() >= int(
                rule.schedule_seconds or 60
            )
            if not due:
                continue
            # Reusar implementación común (eval single rule) con commit/notify.
            # Simplificación: evaluamos todas con evaluate_rules_once en tests; aquí per-rule.
        # Para no duplicar lógica, evaluamos todas de golpe cuando hay al menos una due.
    finally:
        db.close()
    await evaluate_rules_once()
