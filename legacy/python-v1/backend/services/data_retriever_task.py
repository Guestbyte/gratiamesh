"""Background loop: periodic sync of enabled data retrievers."""

from __future__ import annotations

import asyncio

import logfire

from backend.models.data_retriever import DataRetriever

_LOOP_INTERVAL_SECONDS = 300
"""Intervalo en segundos entre sincronizaciones."""


async def run_data_retriever_sync_loop() -> None:
    """Bucle en segundo plano: sync de data retrievers habilitados cada 5 min."""
    await asyncio.sleep(0)
    logfire.info("background task started: data_retriever_sync")

    while True:
        try:
            from backend.core.database import get_session_local

            SessionLocal = get_session_local()
            db = SessionLocal()
            try:
                retrievers = (
                    db.query(DataRetriever)
                    .filter(DataRetriever.enabled.is_(True))
                    .all()
                )
                logfire.debug("data_retriever_sync_loop tick, retrievers={n}", n=len(retrievers))
                for retriever in retrievers:
                    if retriever.datasource and not retriever.datasource.enabled:
                        continue
                    try:
                        from backend.services.data_retriever_sync import (
                            run_data_retriever_sync,
                        )

                        await run_data_retriever_sync(
                            db, retriever.id, mode="incremental"
                        )
                    except Exception:
                        logfire.exception(
                            "sync failed for retriever id={id}",
                            id=retriever.id,
                        )
            finally:
                db.close()
        except Exception:
            logfire.exception("data retriever sync loop failed")

        await asyncio.sleep(_LOOP_INTERVAL_SECONDS)
