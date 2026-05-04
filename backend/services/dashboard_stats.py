"""
Agregaciones ligeras para KPIs del dashboard (una sola ronda de consultas).
"""

from __future__ import annotations

from datetime import datetime
from pathlib import Path

import logfire
from sqlalchemy.engine.url import make_url
from sqlalchemy import func, or_
from sqlalchemy.orm import Session as DBSession

from backend.core.utc_now import utc_now_naive
from backend.models.agent import Agent
from backend.models.daily_token_totals import DailyTokenTotals
from backend.models.datasource import Datasource
from backend.models.llm import LLM
from backend.models.subscription import Subscription
from backend.models.user import Session as SessionRow
from backend.models.user import User
from backend.services.app_settings_service import get_app_settings
from backend.services.token_budget import bucket_day_utc


def _sqlite_database_file_size_bytes(database_url: str) -> int:
    """Tamaño en bytes del fichero SQLite en disco; 0 si :memory:, no SQLite o error."""
    if ":memory:" in database_url:
        return 0
    try:
        u = make_url(database_url)
    except Exception:
        return 0
    if u.drivername != "sqlite":
        return 0
    db = u.database
    if db is None or db == "":
        return 0
    p = Path(db)
    if not p.is_absolute():
        p = Path.cwd() / p
    try:
        return int(p.resolve().stat().st_size)
    except OSError:
        return 0


@logfire.instrument("get_dashboard_stats")
def get_dashboard_stats(db: DBSession, *, version: str, database_url: str) -> dict:
    """Devuelve contadores para el panel de inicio."""
    now = utc_now_naive()

    users_total = db.query(func.count(User.id)).scalar() or 0
    users_enabled = (
        db.query(func.count(User.id)).filter(User.enabled.is_(True)).scalar() or 0
    )
    admins = db.query(func.count(User.id)).filter(User.is_admin.is_(True)).scalar() or 0

    llms_total = db.query(func.count(LLM.id)).scalar() or 0
    llms_enabled = (
        db.query(func.count(LLM.id)).filter(LLM.enabled.is_(True)).scalar() or 0
    )
    llm_providers_distinct = (
        db.query(func.count(func.distinct(LLM.provider))).scalar() or 0
    )

    agents_total = db.query(func.count(Agent.id)).scalar() or 0
    agents_enabled = (
        db.query(func.count(Agent.id)).filter(Agent.enabled.is_(True)).scalar() or 0
    )

    datasources_total = db.query(func.count(Datasource.id)).scalar() or 0
    datasources_enabled = (
        db.query(func.count(Datasource.id))
        .filter(Datasource.enabled.is_(True))
        .scalar()
        or 0
    )

    subscriptions_total = db.query(func.count(Subscription.id)).scalar() or 0
    subscriptions_executed_at_least_once = (
        db.query(func.count(Subscription.id))
        .filter(Subscription.last_execution.isnot(None))
        .scalar()
        or 0
    )

    active_sessions = (
        db.query(func.count(SessionRow.session_id))
        .filter(or_(SessionRow.expires_at.is_(None), SessionRow.expires_at > now))
        .scalar()
        or 0
    )

    database_file_bytes = _sqlite_database_file_size_bytes(database_url)

    day_utc = bucket_day_utc()
    g_tot = (
        db.query(DailyTokenTotals)
        .filter(
            DailyTokenTotals.bucket_day == day_utc,
            DailyTokenTotals.scope == "global",
            DailyTokenTotals.scope_id == 0,
        )
        .first()
    )
    p_day = int(g_tot.prompt_tokens or 0) if g_tot else 0
    c_day = int(g_tot.completion_tokens or 0) if g_tot else 0

    settings_row = get_app_settings(db)
    mx_glob = max(0, int(settings_row.max_daily_tokens_global or 0))
    mx_u = max(0, int(settings_row.max_daily_tokens_per_user or 0))
    mx_ag = max(0, int(settings_row.max_daily_tokens_per_agent or 0))
    mx_lm = max(0, int(settings_row.max_daily_tokens_per_llm or 0))

    return {
        "version": version,
        "users_total": int(users_total),
        "users_enabled": int(users_enabled),
        "admins": int(admins),
        "llms_total": int(llms_total),
        "llms_enabled": int(llms_enabled),
        "llm_providers_distinct": int(llm_providers_distinct),
        "agents_total": int(agents_total),
        "agents_enabled": int(agents_enabled),
        "datasources_total": int(datasources_total),
        "datasources_enabled": int(datasources_enabled),
        "subscriptions_total": int(subscriptions_total),
        "subscriptions_executed_at_least_once": int(
            subscriptions_executed_at_least_once
        ),
        "active_sessions": int(active_sessions),
        "database_file_bytes": int(database_file_bytes),
        "tokens_day_utc_prompt": p_day,
        "tokens_day_utc_completion": c_day,
        "tokens_day_utc_total": p_day + c_day,
        "max_daily_tokens_global": mx_glob,
        "max_daily_tokens_per_user": mx_u,
        "max_daily_tokens_per_agent": mx_ag,
        "max_daily_tokens_per_llm": mx_lm,
    }
