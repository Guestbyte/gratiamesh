"""
API: instancias y sincronización de modelos desde LiteLLM.
"""

from __future__ import annotations

import asyncio
from typing import Any

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy.orm import Session

from backend.core.database import get_db
from backend.models.litellm_instance import LiteLLMInstance
from backend.schemas.litellm_instance import (
    LiteLLMInstanceCreate,
    LiteLLMInstanceResponse,
    LiteLLMInstanceUpdate,
)
from backend.services.litellm_instances_crud import (
    create_litellm_instance,
    delete_litellm_instance,
    list_litellm_instances,
    to_response,
    update_litellm_instance,
    get_litellm_instance,
)
from backend.services.litellm_sync import sync_litellm_instance


router = APIRouter()


@router.get("/litellm-instances", response_model=list[LiteLLMInstanceResponse])
def get_instances(db: Session = Depends(get_db)):
    return [to_response(r) for r in list_litellm_instances(db)]


@router.post(
    "/litellm-instances", response_model=LiteLLMInstanceResponse, status_code=201
)
def post_instance(body: LiteLLMInstanceCreate, db: Session = Depends(get_db)):
    try:
        row = create_litellm_instance(db, body)
    except Exception as e:
        raise HTTPException(status_code=409, detail=str(e))
    return to_response(row)


@router.put("/litellm-instances/{instance_id}", response_model=LiteLLMInstanceResponse)
def put_instance(
    instance_id: int,
    body: LiteLLMInstanceUpdate,
    db: Session = Depends(get_db),
):
    row = update_litellm_instance(db, instance_id, body)
    if not row:
        raise HTTPException(status_code=404, detail="LiteLLM instance not found")
    return to_response(row)


@router.delete("/litellm-instances/{instance_id}", status_code=204)
def delete_instance(instance_id: int, db: Session = Depends(get_db)):
    if not delete_litellm_instance(db, instance_id):
        raise HTTPException(status_code=404, detail="LiteLLM instance not found")
    return None


@router.post("/litellm-instances/{instance_id}/sync", response_model=dict[str, Any])
async def sync_one(
    instance_id: int,
    db: Session = Depends(get_db),
):
    inst = get_litellm_instance(db, instance_id)
    if not inst:
        raise HTTPException(status_code=404, detail="LiteLLM instance not found")
    try:
        created, updated, disabled_missing = await sync_litellm_instance(db, inst)
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))
    return {
        "instance_id": instance_id,
        "created": created,
        "updated": updated,
        "disabled_missing": disabled_missing,
    }
