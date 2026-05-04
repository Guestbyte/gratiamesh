"""
API de alertas: CRUD reglas + estado + mute + test email.
"""

from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.schemas.alerts import (
    AlertMuteRequest,
    AlertRuleCreate,
    AlertRuleResponse,
    AlertRuleUpdate,
    AlertsListResponse,
    AlertRuleStateResponse,
    AlertRuleWithStateResponse,
    AlertTestEmailRequest,
    AlertTestEmailResponse,
)
from backend.services.alert_rules_service import (
    create_rule,
    delete_rule,
    ensure_state,
    get_rule,
    list_rules,
    mute_rule,
    parse_rule_config,
    parse_state_context,
    rule_to_emails,
    update_rule,
)
from backend.services.app_settings_service import get_app_settings
from backend.services.email_delivery import EmailDeliveryError, send_test_email

router = APIRouter(prefix="/alerts", tags=["alerts"])


@router.get("", response_model=AlertsListResponse)
def list_alert_rules(db: Session = Depends(get_db)):
    items = []
    for r, st in list_rules(db):
        to, cc = rule_to_emails(r)
        rule = AlertRuleResponse(
            id=r.id,
            name=r.name,
            enabled=bool(r.enabled),
            severity=r.severity,
            type=r.type,
            config=parse_rule_config(r),
            schedule_seconds=int(r.schedule_seconds),
            for_seconds=int(r.for_seconds),
            cooldown_seconds=int(r.cooldown_seconds),
            to_emails=to,
            cc_emails=cc,
            created_at=r.created_at,
            updated_at=r.updated_at,
        )
        state = None
        if st is not None:
            state = AlertRuleStateResponse(
                rule_id=st.rule_id,
                state=st.state,
                first_met_at=st.first_met_at,
                last_eval_at=st.last_eval_at,
                last_triggered_at=st.last_triggered_at,
                last_notified_at=st.last_notified_at,
                mute_until=st.mute_until,
                last_error=st.last_error,
                last_context=parse_state_context(st),
            )
        items.append(AlertRuleWithStateResponse(rule=rule, state=state))
    return AlertsListResponse(items=items)


@router.post("", response_model=AlertRuleResponse)
def create_alert_rule(body: AlertRuleCreate, db: Session = Depends(get_db)):
    r = create_rule(
        db,
        name=body.name,
        enabled=body.enabled,
        severity=body.severity,
        type=body.type,
        config=body.config,
        schedule_seconds=body.schedule_seconds,
        for_seconds=body.for_seconds,
        cooldown_seconds=body.cooldown_seconds,
        to_emails=body.to_emails,
        cc_emails=body.cc_emails,
    )
    to, cc = rule_to_emails(r)
    return AlertRuleResponse(
        id=r.id,
        name=r.name,
        enabled=bool(r.enabled),
        severity=r.severity,
        type=r.type,
        config=parse_rule_config(r),
        schedule_seconds=int(r.schedule_seconds),
        for_seconds=int(r.for_seconds),
        cooldown_seconds=int(r.cooldown_seconds),
        to_emails=to,
        cc_emails=cc,
        created_at=r.created_at,
        updated_at=r.updated_at,
    )


@router.patch("/{rule_id}", response_model=AlertRuleResponse)
def patch_alert_rule(
    rule_id: int, body: AlertRuleUpdate, db: Session = Depends(get_db)
):
    r = get_rule(db, rule_id)
    if not r:
        raise HTTPException(status_code=404, detail="Rule not found")
    r2 = update_rule(
        db,
        r,
        name=body.name,
        enabled=body.enabled,
        severity=body.severity,
        type=body.type,
        config=body.config,
        schedule_seconds=body.schedule_seconds,
        for_seconds=body.for_seconds,
        cooldown_seconds=body.cooldown_seconds,
        to_emails=body.to_emails,
        cc_emails=body.cc_emails,
    )
    to, cc = rule_to_emails(r2)
    return AlertRuleResponse(
        id=r2.id,
        name=r2.name,
        enabled=bool(r2.enabled),
        severity=r2.severity,
        type=r2.type,
        config=parse_rule_config(r2),
        schedule_seconds=int(r2.schedule_seconds),
        for_seconds=int(r2.for_seconds),
        cooldown_seconds=int(r2.cooldown_seconds),
        to_emails=to,
        cc_emails=cc,
        created_at=r2.created_at,
        updated_at=r2.updated_at,
    )


@router.delete("/{rule_id}")
def delete_alert_rule(rule_id: int, db: Session = Depends(get_db)):
    r = get_rule(db, rule_id)
    if not r:
        raise HTTPException(status_code=404, detail="Rule not found")
    delete_rule(db, r)
    return {"ok": True}


@router.post("/{rule_id}/mute", response_model=AlertRuleStateResponse)
def post_mute(rule_id: int, body: AlertMuteRequest, db: Session = Depends(get_db)):
    st = mute_rule(db, rule_id, mute_seconds=body.mute_seconds)
    return AlertRuleStateResponse(
        rule_id=st.rule_id,
        state=st.state,
        first_met_at=st.first_met_at,
        last_eval_at=st.last_eval_at,
        last_triggered_at=st.last_triggered_at,
        last_notified_at=st.last_notified_at,
        mute_until=st.mute_until,
        last_error=st.last_error,
        last_context=parse_state_context(st),
    )


@router.post("/test-email", response_model=AlertTestEmailResponse)
async def post_test_email(body: AlertTestEmailRequest, db: Session = Depends(get_db)):
    row = get_app_settings(db)
    try:
        await send_test_email(row, to_email=body.to_email)
        return AlertTestEmailResponse(success=True)
    except EmailDeliveryError as e:
        return AlertTestEmailResponse(success=False, error=str(e))
