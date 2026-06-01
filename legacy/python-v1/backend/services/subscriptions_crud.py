"""
Servicio CRUD para Subscriptions (SQLite).
"""

import logfire
from sqlalchemy.orm import Session

from backend.models.subscription import Subscription
from backend.schemas.subscription import SubscriptionCreate, SubscriptionUpdate


@logfire.instrument("list_subscriptions")
def list_subscriptions(
    db: Session, skip: int = 0, limit: int = 100
) -> list[Subscription]:
    """Lista suscripciones con paginación."""
    return db.query(Subscription).offset(skip).limit(limit).all()


@logfire.instrument("get_subscription")
def get_subscription(db: Session, subscription_id: int) -> Subscription | None:
    """Obtiene una suscripción por id."""
    return db.query(Subscription).filter(Subscription.id == subscription_id).first()


@logfire.instrument("create_subscription")
def create_subscription(db: Session, sub_in: SubscriptionCreate) -> Subscription:
    """Crea una nueva suscripción."""
    sub = Subscription(
        name=sub_in.name,
        url=sub_in.url,
        cron=sub_in.cron,
        user_ids=sub_in.user_ids,
        roles=sub_in.roles,
        enabled=sub_in.enabled,
    )
    db.add(sub)
    db.commit()
    db.refresh(sub)
    return sub


@logfire.instrument("update_subscription")
def update_subscription(
    db: Session, subscription_id: int, sub_in: SubscriptionUpdate
) -> Subscription | None:
    """Actualiza una suscripción existente."""
    sub = get_subscription(db, subscription_id)
    if not sub:
        return None
    data = sub_in.model_dump(exclude_unset=True)
    for k, v in data.items():
        setattr(sub, k, v)
    db.commit()
    db.refresh(sub)
    return sub


@logfire.instrument("delete_subscription")
def delete_subscription(db: Session, subscription_id: int) -> bool:
    """Elimina una suscripción. Retorna True si existía y fue eliminada."""
    sub = get_subscription(db, subscription_id)
    if not sub:
        return False
    db.delete(sub)
    db.commit()
    return True
