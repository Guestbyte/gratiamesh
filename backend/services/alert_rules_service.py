"""
CRUD de reglas de alerta y su estado.
"""

from __future__ import annotations

import json
from datetime import datetime, timedelta, timezone
from typing import Any

from sqlalchemy.orm import Session

from backend.models.alert_rule import AlertRule
from backend.models.alert_rule_state import AlertRuleState


def _emails_to_csv(items: list[str]) -> str:
    # Validación ligera: backend email_delivery limpia también; aquí solo persistimos.
    out = []
    for x in items:
        s = (x or "").strip()
        if s:
            out.append(s[:320])
    return ",".join(out)


def _csv_to_emails(v: str | None) -> list[str]:
    if not v:
        return []
    return [x.strip() for x in v.split(",") if x.strip()]


def list_rules(db: Session) -> list[tuple[AlertRule, AlertRuleState | None]]:
    rules = db.query(AlertRule).order_by(AlertRule.id.asc()).all()
    if not rules:
        return []
    ids = [r.id for r in rules]
    states = db.query(AlertRuleState).filter(AlertRuleState.rule_id.in_(ids)).all()
    st_map = {s.rule_id: s for s in states}
    return [(r, st_map.get(r.id)) for r in rules]


def get_rule(db: Session, rule_id: int) -> AlertRule | None:
    return db.query(AlertRule).filter(AlertRule.id == int(rule_id)).first()


def get_rule_state(db: Session, rule_id: int) -> AlertRuleState | None:
    return (
        db.query(AlertRuleState).filter(AlertRuleState.rule_id == int(rule_id)).first()
    )


def ensure_state(db: Session, rule_id: int) -> AlertRuleState:
    st = get_rule_state(db, rule_id)
    if st:
        return st
    st = AlertRuleState(rule_id=int(rule_id), state="OK")
    db.add(st)
    db.commit()
    db.refresh(st)
    return st


def create_rule(
    db: Session,
    *,
    name: str,
    enabled: bool,
    severity: str,
    type: str,
    config: dict[str, Any],
    schedule_seconds: int,
    for_seconds: int,
    cooldown_seconds: int,
    to_emails: list[str],
    cc_emails: list[str],
) -> AlertRule:
    r = AlertRule(
        name=str(name).strip()[:128] or "Alert",
        enabled=bool(enabled),
        severity=str(severity).strip()[:16] or "warning",
        type=str(type).strip()[:64],
        config_json=json.dumps(config or {}, ensure_ascii=False),
        schedule_seconds=max(10, int(schedule_seconds)),
        for_seconds=max(0, int(for_seconds)),
        cooldown_seconds=max(0, int(cooldown_seconds)),
        to_emails_csv=_emails_to_csv(to_emails),
        cc_emails_csv=_emails_to_csv(cc_emails),
    )
    db.add(r)
    db.commit()
    db.refresh(r)
    ensure_state(db, r.id)
    return r


def update_rule(
    db: Session,
    rule: AlertRule,
    *,
    name: str | None = None,
    enabled: bool | None = None,
    severity: str | None = None,
    type: str | None = None,
    config: dict[str, Any] | None = None,
    schedule_seconds: int | None = None,
    for_seconds: int | None = None,
    cooldown_seconds: int | None = None,
    to_emails: list[str] | None = None,
    cc_emails: list[str] | None = None,
) -> AlertRule:
    if name is not None:
        rule.name = (str(name).strip() or rule.name)[:128]
    if enabled is not None:
        rule.enabled = bool(enabled)
    if severity is not None:
        rule.severity = (str(severity).strip() or rule.severity)[:16]
    if type is not None:
        rule.type = (str(type).strip() or rule.type)[:64]
    if config is not None:
        rule.config_json = json.dumps(config or {}, ensure_ascii=False)
    if schedule_seconds is not None:
        rule.schedule_seconds = max(10, int(schedule_seconds))
    if for_seconds is not None:
        rule.for_seconds = max(0, int(for_seconds))
    if cooldown_seconds is not None:
        rule.cooldown_seconds = max(0, int(cooldown_seconds))
    if to_emails is not None:
        rule.to_emails_csv = _emails_to_csv(to_emails)
    if cc_emails is not None:
        rule.cc_emails_csv = _emails_to_csv(cc_emails)
    db.commit()
    db.refresh(rule)
    ensure_state(db, rule.id)
    return rule


def delete_rule(db: Session, rule: AlertRule) -> None:
    db.query(AlertRuleState).filter(AlertRuleState.rule_id == rule.id).delete()
    db.delete(rule)
    db.commit()


def mute_rule(db: Session, rule_id: int, *, mute_seconds: int) -> AlertRuleState:
    st = ensure_state(db, rule_id)
    now = datetime.now(timezone.utc)
    s = max(0, int(mute_seconds))
    st.mute_until = (now + timedelta(seconds=s)) if s else None
    db.commit()
    db.refresh(st)
    return st


def parse_rule_config(rule: AlertRule) -> dict[str, Any]:
    raw = getattr(rule, "config_json", None)
    if not raw or not isinstance(raw, str):
        return {}
    try:
        v = json.loads(raw)
        return v if isinstance(v, dict) else {}
    except Exception:
        return {}


def rule_to_emails(rule: AlertRule) -> tuple[list[str], list[str]]:
    return (_csv_to_emails(rule.to_emails_csv), _csv_to_emails(rule.cc_emails_csv))


def parse_state_context(st: AlertRuleState | None) -> dict[str, Any] | None:
    if not st:
        return None
    raw = getattr(st, "last_context_json", None)
    if not raw or not isinstance(raw, str):
        return None
    try:
        v = json.loads(raw)
        return v if isinstance(v, dict) else None
    except Exception:
        return None
