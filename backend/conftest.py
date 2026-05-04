"""
Fixtures globales para pytest.

- Configura SQLite en memoria para tests aislados
- Fixture `client`: TestClient de FastAPI (BD limpia por test)
"""

import os

import pytest
from fastapi.testclient import TestClient

# SQLite en memoria antes de importar la app (get_settings usa DATABASE_URL)
os.environ["DATABASE_URL"] = "sqlite:///:memory:"
# No iniciar bucles background durante pytest (evita flakiness con SQLite :memory:)
os.environ["SOFIA_APP_TEST_MODE"] = "1"
# Knowledge: no llamar al proveedor real de embeddings en pytest (validación explícita en tests que la necesiten)
os.environ["SOFIA_KNOWLEDGE_SKIP_EMBEDDING_VALIDATION"] = "1"
# La suite supera el límite global por defecto (100/min por actor) en una sola corrida;
# el login sigue con su cuota propia (10/min en el endpoint).
os.environ["SOFIA_APP_APPLICATION_RATE_LIMIT"] = "100000/minute"

# Limpiar cache de get_settings para que use DATABASE_URL de test
from backend.core.config import get_settings

get_settings.cache_clear()


@pytest.fixture
def client() -> TestClient:
    """TestClient de FastAPI con BD en memoria. BD limpia antes de cada test."""
    from backend.core.database import get_engine, get_session_local
    from backend.core.database_bases import Base, BaseCatalog
    from backend.main import app
    from backend.models.user import Session as SessionModel, User
    from backend.services.auth import COOKIE_NAME, create_session_for_user

    # Limpiar tablas para aislamiento entre tests (app + catálogo en el mismo SQLite)
    engine = get_engine()
    Base.metadata.drop_all(engine, checkfirst=True)
    BaseCatalog.metadata.drop_all(engine, checkfirst=True)
    BaseCatalog.metadata.create_all(engine)
    Base.metadata.create_all(engine)

    from backend.services.seed_auth import seed_default_users

    sl = get_session_local()
    db_seed = sl()
    try:
        seed_default_users(db_seed)
    finally:
        db_seed.close()

    c = TestClient(app)

    # AuthMiddleware en /api/v1/* exige admin. En tests, creamos sesión admin
    # y seteamos la cookie en el client.
    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        admin = db.query(User).filter(User.username == "admin").first()
        if not admin:
            from backend.services.seed_auth import seed_default_users

            seed_default_users(db)
            admin = db.query(User).filter(User.username == "admin").first()
        if not admin:
            admin = db.query(User).filter(User.is_admin == True).first()  # noqa: E712

        # Minimizar estado entre tests
        db.query(SessionModel).delete()
        db.commit()

        session_id, _expires_at = create_session_for_user(db, admin)
        c.cookies.set(COOKIE_NAME, session_id)
    finally:
        db.close()

    # Estado global del semáforo upstream: al recrear tablas por test, default 200 (como app_settings).
    from backend.core.concurrency import configure_upstream_pools

    configure_upstream_pools(200, 80)

    return c
