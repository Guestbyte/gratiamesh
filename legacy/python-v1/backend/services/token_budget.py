"""Presupuesto diario de tokens (ARS test 19) — cuenta y cortafuegos antes de llamar upstream."""

from __future__ import annotations

from datetime import date, datetime, timezone
from typing import TYPE_CHECKING

from fastapi import HTTPException

if TYPE_CHECKING:
    from sqlalchemy.orm import Session


def bucket_day_utc() -> date:
    """Día UTC (bucket diario estable)."""
    return datetime.now(timezone.utc).date()


def token_total(scope_row) -> int:
    return int(scope_row.prompt_tokens or 0) + int(scope_row.completion_tokens or 0)


def _get_or_create_scope(
    db: "Session",
    *,
    day: date,
    scope: str,
    scope_id: int,
):
    from backend.models.daily_token_totals import DailyTokenTotals

    row = (
        db.query(DailyTokenTotals)
        .filter(
            DailyTokenTotals.bucket_day == day,
            DailyTokenTotals.scope == scope,
            DailyTokenTotals.scope_id == scope_id,
        )
        .first()
    )
    if row:
        return row
    row = DailyTokenTotals(
        bucket_day=day,
        scope=scope,
        scope_id=scope_id,
        prompt_tokens=0,
        completion_tokens=0,
        updated_at=datetime.now(timezone.utc),
    )
    db.add(row)
    db.flush()
    return row


def get_totals_map(
    db: "Session",
    *,
    day: date,
    user_id: int | None,
    agent_id: int | None,
    llm_id: int | None,
) -> dict[str, int]:
    """Totals por ámbito (para pre-check): claves opcionales omitidas si no aplican."""
    from backend.models.daily_token_totals import DailyTokenTotals

    out: dict[str, int] = {}
    r0 = (
        db.query(DailyTokenTotals)
        .filter(
            DailyTokenTotals.bucket_day == day,
            DailyTokenTotals.scope == "global",
            DailyTokenTotals.scope_id == 0,
        )
        .first()
    )
    out["global"] = token_total(r0) if r0 else 0

    if user_id is not None:
        ru = (
            db.query(DailyTokenTotals)
            .filter(
                DailyTokenTotals.bucket_day == day,
                DailyTokenTotals.scope == "user",
                DailyTokenTotals.scope_id == int(user_id),
            )
            .first()
        )
        out["user"] = token_total(ru) if ru else 0

    if agent_id is not None:
        ra = (
            db.query(DailyTokenTotals)
            .filter(
                DailyTokenTotals.bucket_day == day,
                DailyTokenTotals.scope == "agent",
                DailyTokenTotals.scope_id == int(agent_id),
            )
            .first()
        )
        out["agent"] = token_total(ra) if ra else 0

    if llm_id is not None:
        rl = (
            db.query(DailyTokenTotals)
            .filter(
                DailyTokenTotals.bucket_day == day,
                DailyTokenTotals.scope == "llm",
                DailyTokenTotals.scope_id == int(llm_id),
            )
            .first()
        )
        out["llm"] = token_total(rl) if rl else 0

    return out


def _limit_enabled(n: int | None) -> bool:
    if n is None:
        return False
    try:
        return int(n) > 0
    except (TypeError, ValueError):
        return False


def estimate_projection_upper_bound(
    *,
    prompt_est: int,
    completion_max: int | None,
) -> int:
    """Cota alta conservadora antes de ejecutar completion (entrada estimada + techo salida)."""
    pe = max(0, int(prompt_est))
    cm = max(0, int(completion_max or 4096))
    return min(999_999_999, pe + cm)


def approx_prompt_tokens_from_messages(messages: list[dict]) -> int:
    chars = 0
    for m in messages:
        try:
            c = m.get("content")
            chars += len(str(c or ""))
        except Exception:
            pass
    return max(1, chars // 4)


def enforce_budget_precheck(
    db: "Session",
    *,
    settings,
    totals: dict[str, int],
    projected_additional: int,
    user_id: int | None,
    agent_id: int | None,
    llm_id: int,
) -> None:
    """
    Si algún ámbito con límite >0 superaría el límite con `projected_additional`, lanza HTTP 429.
    """
    g = totals.get("global", 0)
    lg = getattr(settings, "max_daily_tokens_global", None)
    if _limit_enabled(lg) and int(lg or 0) < g + projected_additional:
        from backend.core.sofia_metrics import observe_token_budget_block

        observe_token_budget_block("global")
        raise HTTPException(
            status_code=429, detail="Daily token budget exceeded (platform)"
        )

    if user_id is not None:
        lu = getattr(settings, "max_daily_tokens_per_user", None)
        if _limit_enabled(lu) and int(lu or 0) < (
            totals.get("user", 0) + projected_additional
        ):
            from backend.core.sofia_metrics import observe_token_budget_block

            observe_token_budget_block("user")
            raise HTTPException(
                status_code=429, detail="Daily token budget exceeded (user)"
            )

    if agent_id is not None:
        la = getattr(settings, "max_daily_tokens_per_agent", None)
        if _limit_enabled(la) and int(la or 0) < (
            totals.get("agent", 0) + projected_additional
        ):
            from backend.core.sofia_metrics import observe_token_budget_block

            observe_token_budget_block("agent")
            raise HTTPException(
                status_code=429, detail="Daily token budget exceeded (agent)"
            )

    ll = getattr(settings, "max_daily_tokens_per_llm", None)
    if _limit_enabled(ll) and int(ll or 0) < (
        totals.get("llm", 0) + projected_additional
    ):
        from backend.core.sofia_metrics import observe_token_budget_block

        observe_token_budget_block("llm")
        raise HTTPException(
            status_code=429, detail="Daily token budget exceeded (model)"
        )


def record_usage(
    db: "Session",
    *,
    prompt_tokens: int,
    completion_tokens: int,
    user_id: int | None,
    agent_id: int | None,
    llm_id: int | None,
) -> None:
    pt = max(0, int(prompt_tokens or 0))
    ct = max(0, int(completion_tokens or 0))
    if pt == 0 and ct == 0:
        return
    day = bucket_day_utc()
    recorded = pt + ct
    g = _get_or_create_scope(db, day=day, scope="global", scope_id=0)
    g.prompt_tokens = int(g.prompt_tokens or 0) + pt
    g.completion_tokens = int(g.completion_tokens or 0) + ct
    if user_id is not None:
        u = _get_or_create_scope(db, day=day, scope="user", scope_id=int(user_id))
        u.prompt_tokens = int(u.prompt_tokens or 0) + pt
        u.completion_tokens = int(u.completion_tokens or 0) + ct
    if agent_id is not None:
        a = _get_or_create_scope(db, day=day, scope="agent", scope_id=int(agent_id))
        a.prompt_tokens = int(a.prompt_tokens or 0) + pt
        a.completion_tokens = int(a.completion_tokens or 0) + ct
    if llm_id is not None:
        lm = _get_or_create_scope(db, day=day, scope="llm", scope_id=int(llm_id))
        lm.prompt_tokens = int(lm.prompt_tokens or 0) + pt
        lm.completion_tokens = int(lm.completion_tokens or 0) + ct
    from backend.core.sofia_metrics import observe_llm_completion_tokens_recorded

    observe_llm_completion_tokens_recorded(recorded)
