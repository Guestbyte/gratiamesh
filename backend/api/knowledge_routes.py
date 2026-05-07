"""CRUD Knowledge, documentos, consulta RAG y chat admin."""

from __future__ import annotations

from urllib.parse import quote

from fastapi import APIRouter, Depends, File, Form, HTTPException, Response, UploadFile
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session
from starlette.requests import Request

from backend.core.database import get_db
from backend.middlewares.rate_limit import (
    CHAT_SURFACE_RATE_LIMIT,
    chat_surface_key_api,
    limiter,
)
from backend.models.knowledge import KnowledgeDocument
from backend.schemas.knowledge import (
    KnowledgeChatRequest,
    KnowledgeChatResponse,
    KnowledgeCreate,
    KnowledgeDocumentPreviewResponse,
    KnowledgeDocumentResponse,
    KnowledgeFeedbackCreate,
    KnowledgeFeedbackResponse,
    KnowledgeQueryRequest,
    KnowledgeQueryResponse,
    KnowledgeResponse,
    KnowledgeSyncFromDriveDatasourceRequest,
    KnowledgeSyncFromDriveDatasourceResponse,
    KnowledgeSyncFromS3DatasourceRequest,
    KnowledgeSyncFromS3DatasourceResponse,
    KnowledgeUpdate,
)
from backend.services.knowledge_crud import (
    create_knowledge,
    delete_document,
    delete_knowledge,
    get_document,
    get_knowledge,
    get_knowledge_row,
    list_documents,
    list_knowledge,
    update_knowledge,
)
from backend.models.knowledge_feedback import KnowledgeChatFeedback
from backend.services.agents_crud import get_agent
from backend.services.knowledge_ingest import (
    ingest_knowledge_document,
    reindex_all_documents,
)
from backend.services.knowledge_drive_sync import sync_knowledge_from_drive_datasource
from backend.services.knowledge_s3_sync import sync_knowledge_from_s3_datasource
from backend.services.knowledge_rag import knowledge_chat_completion, search_knowledge
from backend.services.knowledge_embeddings import validate_embedding_llm_for_knowledge
from backend.services.knowledge_storage import (
    load_document_bytes,
    normalize_file_storage_preference,
    persist_uploaded_bytes,
)
from backend.services.knowledge_text import extract_text_from_document
from backend.services.data_retriever_crud import list_data_retrievers
from backend.services.data_retriever_sync import run_data_retriever_sync
from backend.schemas.data_retriever import DataRetrieverResponse, DataRetrieverSyncResponse

router = APIRouter()

_MAX_UPLOAD_BYTES = 10 * 1024 * 1024
_PREVIEW_TEXT_MAX = 64_000


@router.get("", response_model=list[KnowledgeResponse])
def knowledge_list_endpoint(
    skip: int = 0,
    limit: int = 100,
    db: Session = Depends(get_db),
):
    return list_knowledge(db, skip=skip, limit=limit)


@router.post("", response_model=KnowledgeResponse, status_code=201)
async def knowledge_create_endpoint(
    body: KnowledgeCreate, db: Session = Depends(get_db)
):
    try:
        await validate_embedding_llm_for_knowledge(db, body.embedding_llm_id)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    try:
        return create_knowledge(db, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    except IntegrityError:
        db.rollback()
        raise HTTPException(status_code=409, detail="Knowledge name already exists")


@router.post("/chat/completions", response_model=KnowledgeChatResponse)
@limiter.limit(CHAT_SURFACE_RATE_LIMIT, key_func=chat_surface_key_api)
async def knowledge_chat_endpoint(
    request: Request,
    body: KnowledgeChatRequest,
    db: Session = Depends(get_db),
):
    u = getattr(getattr(request, "state", None), "user", None)
    budget_uid = (
        int(u.id) if u is not None and getattr(u, "id", None) is not None else None
    )
    try:
        text, hits, rej, usage = await knowledge_chat_completion(
            db,
            chat_llm_id=body.llm_id,
            knowledge_ids=body.knowledge_ids,
            messages=body.messages,
            top_k=body.top_k,
            agent_id=body.agent_id,
            budget_user_id=budget_uid,
        )
    except HTTPException:
        raise
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    db.commit()
    return KnowledgeChatResponse(
        message=text, hits=hits, context_rejections=rej, usage=usage
    )


@router.post("/feedback", response_model=KnowledgeFeedbackResponse, status_code=201)
def knowledge_feedback_endpoint(
    body: KnowledgeFeedbackCreate, db: Session = Depends(get_db)
):
    """
    Registra feedback thumbs up/down asociado a bases de conocimiento (outcome ARS test 25).
    """
    if body.agent_id is not None:
        row_a = get_agent(db, body.agent_id)
        if not row_a:
            raise HTTPException(status_code=422, detail="agent_id not found")
    if body.knowledge_ids:
        for kid in body.knowledge_ids:
            if not get_knowledge_row(db, kid):
                raise HTTPException(
                    status_code=422, detail=f"knowledge_id {kid} not found"
                )
    row = KnowledgeChatFeedback(
        thumbs_up=body.thumbs_up,
        note=(body.note or "").strip() or None,
        agent_id=body.agent_id,
        knowledge_ids=list(body.knowledge_ids or []),
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return KnowledgeFeedbackResponse(
        id=row.id,
        thumbs_up=bool(row.thumbs_up),
        note=row.note,
        knowledge_ids=list(row.knowledge_ids or []),
        agent_id=row.agent_id,
    )


@router.get("/{knowledge_id}", response_model=KnowledgeResponse)
def knowledge_get_endpoint(knowledge_id: int, db: Session = Depends(get_db)):
    row = get_knowledge(db, knowledge_id)
    if not row:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    return row


@router.put("/{knowledge_id}", response_model=KnowledgeResponse)
async def knowledge_put_endpoint(
    knowledge_id: int,
    body: KnowledgeUpdate,
    db: Session = Depends(get_db),
):
    row0 = get_knowledge_row(db, knowledge_id)
    if not row0:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    if (
        body.embedding_llm_id is not None
        and body.embedding_llm_id != row0.embedding_llm_id
    ):
        try:
            await validate_embedding_llm_for_knowledge(db, body.embedding_llm_id)
        except ValueError as e:
            raise HTTPException(status_code=422, detail=str(e)) from e
    try:
        row = update_knowledge(db, knowledge_id, body)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    if not row:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    return row


@router.delete("/{knowledge_id}", status_code=204)
def knowledge_delete_endpoint(knowledge_id: int, db: Session = Depends(get_db)):
    if not delete_knowledge(db, knowledge_id):
        raise HTTPException(status_code=404, detail="Knowledge not found")
    return None


@router.get("/{knowledge_id}/documents", response_model=list[KnowledgeDocumentResponse])
def knowledge_documents_list_endpoint(knowledge_id: int, db: Session = Depends(get_db)):
    if not get_knowledge_row(db, knowledge_id):
        raise HTTPException(status_code=404, detail="Knowledge not found")
    return list_documents(db, knowledge_id)


@router.post(
    "/{knowledge_id}/documents",
    response_model=KnowledgeDocumentResponse,
    status_code=201,
)
async def knowledge_documents_upload_endpoint(
    knowledge_id: int,
    db: Session = Depends(get_db),
    file: UploadFile = File(...),
    document_file_storage: str | None = Form(default=None),
):
    k = get_knowledge_row(db, knowledge_id)
    if not k:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    try:
        await validate_embedding_llm_for_knowledge(db, k.embedding_llm_id)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    body = await file.read()
    if len(body) > _MAX_UPLOAD_BYTES:
        raise HTTPException(status_code=413, detail="File too large")
    fn = (file.filename or "upload").strip() or "upload"
    ct = (file.content_type or "").strip() or None
    doc = KnowledgeDocument(
        knowledge_id=knowledge_id,
        filename=fn,
        content_type=ct,
        body=body,
        status="pending",
    )
    db.add(doc)
    try:
        db.flush()
        raw_pref = (document_file_storage or "").strip()
        storage_pref = (
            normalize_file_storage_preference(raw_pref)
            if raw_pref
            else normalize_file_storage_preference(
                getattr(k, "document_file_storage", None)
            )
        )
        persist_uploaded_bytes(db, doc, body, preference=storage_pref)
        db.commit()
    except ValueError as e:
        db.rollback()
        raise HTTPException(status_code=422, detail=str(e)) from e
    except Exception as e:
        db.rollback()
        raise HTTPException(
            status_code=500, detail=f"Could not store document: {e}"
        ) from e
    db.refresh(doc)
    await ingest_knowledge_document(db, doc.id)
    db.refresh(doc)
    return KnowledgeDocumentResponse.model_validate(doc)


@router.delete("/{knowledge_id}/documents/{document_id}", status_code=204)
def knowledge_documents_delete_endpoint(
    knowledge_id: int,
    document_id: int,
    db: Session = Depends(get_db),
):
    if not delete_document(db, knowledge_id, document_id):
        raise HTTPException(status_code=404, detail="Document not found")
    return None


@router.get("/{knowledge_id}/documents/{document_id}/file")
def knowledge_document_file_endpoint(
    knowledge_id: int,
    document_id: int,
    db: Session = Depends(get_db),
):
    doc = get_document(db, knowledge_id, document_id)
    if not doc:
        raise HTTPException(status_code=404, detail="Document not found")
    try:
        raw = load_document_bytes(db, doc)
    except FileNotFoundError:
        raise HTTPException(status_code=404, detail="File missing on disk") from None
    except ValueError as e:
        raise HTTPException(status_code=404, detail=str(e)) from e
    media = doc.content_type or "application/octet-stream"
    ascii_name = (doc.filename or "file").encode("ascii", "replace").decode("ascii")
    disp = f"attachment; filename=\"{ascii_name}\"; filename*=UTF-8''{quote(doc.filename or 'file')}"
    return Response(
        content=raw, media_type=media, headers={"Content-Disposition": disp}
    )


@router.get(
    "/{knowledge_id}/documents/{document_id}/preview",
    response_model=KnowledgeDocumentPreviewResponse,
)
def knowledge_document_preview_endpoint(
    knowledge_id: int,
    document_id: int,
    db: Session = Depends(get_db),
):
    doc = get_document(db, knowledge_id, document_id)
    if not doc:
        raise HTTPException(status_code=404, detail="Document not found")
    try:
        raw = load_document_bytes(db, doc)
    except Exception as e:
        return KnowledgeDocumentPreviewResponse(
            filename=doc.filename,
            content_type=doc.content_type,
            note=f"Could not load file: {e}",
        )
    try:
        text = extract_text_from_document(raw, doc.content_type, doc.filename)
    except ValueError as e:
        return KnowledgeDocumentPreviewResponse(
            filename=doc.filename,
            content_type=doc.content_type,
            note=str(e),
        )
    truncated = len(text) > _PREVIEW_TEXT_MAX
    if truncated:
        text = text[:_PREVIEW_TEXT_MAX]
    return KnowledgeDocumentPreviewResponse(
        filename=doc.filename,
        content_type=doc.content_type,
        text=text,
        truncated=truncated,
    )


@router.post("/{knowledge_id}/reindex", status_code=202)
async def knowledge_reindex_endpoint(knowledge_id: int, db: Session = Depends(get_db)):
    k = get_knowledge_row(db, knowledge_id)
    if not k:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    try:
        await validate_embedding_llm_for_knowledge(db, k.embedding_llm_id)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    await reindex_all_documents(db, knowledge_id)
    return {"status": "ok"}


@router.post(
    "/{knowledge_id}/sync-from-s3-datasource",
    response_model=KnowledgeSyncFromS3DatasourceResponse,
)
async def knowledge_sync_from_s3_datasource_endpoint(
    knowledge_id: int,
    body: KnowledgeSyncFromS3DatasourceRequest,
    db: Session = Depends(get_db),
):
    """
    Descarga objetos indexables (.txt, .md, .pdf, .json) desde el bucket del datasource S3,
    crea o actualiza documentos en esta base y lanza la ingesta vectorial.
    """
    k = get_knowledge_row(db, knowledge_id)
    if not k:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    try:
        await validate_embedding_llm_for_knowledge(db, k.embedding_llm_id)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    try:
        out = await sync_knowledge_from_s3_datasource(
            db,
            knowledge_id=knowledge_id,
            datasource_id=body.datasource_id,
            path_prefix=body.path_prefix,
            max_objects=body.max_objects,
            max_bytes_per_object=body.max_bytes_per_object,
        )
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return KnowledgeSyncFromS3DatasourceResponse(**out)


@router.post(
    "/{knowledge_id}/sync-from-drive-datasource",
    response_model=KnowledgeSyncFromDriveDatasourceResponse,
)
async def knowledge_sync_from_drive_datasource_endpoint(
    knowledge_id: int,
    body: KnowledgeSyncFromDriveDatasourceRequest,
    db: Session = Depends(get_db),
):
    """
    Descarga ficheros indexables desde Google Drive (cuenta del datasource tipo `drive`),
    crea o actualiza documentos en esta base y lanza la ingesta vectorial.
    """
    k = get_knowledge_row(db, knowledge_id)
    if not k:
        raise HTTPException(status_code=404, detail="Knowledge not found")
    try:
        await validate_embedding_llm_for_knowledge(db, k.embedding_llm_id)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    try:
        out = await sync_knowledge_from_drive_datasource(
            db,
            knowledge_id=knowledge_id,
            datasource_id=body.datasource_id,
            folder_id=body.folder_id,
            max_objects=body.max_objects,
            max_bytes_per_object=body.max_bytes_per_object,
        )
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return KnowledgeSyncFromDriveDatasourceResponse(**out)


@router.post("/{knowledge_id}/query", response_model=KnowledgeQueryResponse)
async def knowledge_query_endpoint(
    knowledge_id: int,
    body: KnowledgeQueryRequest,
    db: Session = Depends(get_db),
):
    if not get_knowledge_row(db, knowledge_id):
        raise HTTPException(status_code=404, detail="Knowledge not found")
    try:
        hits, rej = await search_knowledge(
            db,
            knowledge_id=knowledge_id,
            question=body.question,
            top_k=body.top_k,
        )
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    return KnowledgeQueryResponse(hits=hits, context_rejections=rej)


@router.get("/{knowledge_id}/data-retrievers", response_model=list[DataRetrieverResponse])
def list_knowledge_data_retrievers_endpoint(
    knowledge_id: int,
    db: Session = Depends(get_db),
):
    """Lista data retrievers asociados a un knowledge base."""
    if not get_knowledge_row(db, knowledge_id):
        raise HTTPException(status_code=404, detail="Knowledge not found")
    rows = list_data_retrievers(db, knowledge_id=knowledge_id)
    return [DataRetrieverResponse.model_validate(r) for r in rows]


@router.post("/{knowledge_id}/sync-data-retrievers", response_model=DataRetrieverSyncResponse)
async def sync_knowledge_data_retrievers_endpoint(
    knowledge_id: int,
    db: Session = Depends(get_db),
):
    """Ejecuta sync de TODOS los data retrievers asociados a un knowledge base."""
    if not get_knowledge_row(db, knowledge_id):
        raise HTTPException(status_code=404, detail="Knowledge not found")
    rows = list_data_retrievers(db, knowledge_id=knowledge_id)
    if not rows:
        raise HTTPException(status_code=404, detail="No data retrievers found for this knowledge")

    total_created = 0
    total_updated = 0
    total_failed = 0
    messages: list[str] = []

    for retriever in rows:
        if not retriever.enabled:
            continue
        try:
            result = await run_data_retriever_sync(db, retriever.id, mode="full")
            total_created += result.documents_created
            total_updated += result.documents_updated
            total_failed += result.documents_failed
            if result.message:
                messages.append(f"{retriever.name}: {result.message}")
        except Exception as exc:
            total_failed += 1
            messages.append(f"{retriever.name}: {exc}")

    return DataRetrieverSyncResponse(
        ok=total_failed == 0,
        documents_created=total_created,
        documents_updated=total_updated,
        documents_failed=total_failed,
        message="; ".join(messages) if messages else None,
    )
