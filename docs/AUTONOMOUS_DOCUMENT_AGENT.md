# Autonomous Document Agent (Self-Managed Data Products + S3 Archival)

An agent can organize incoming user documents (photos of receipts, car maintenance reports, invoices, IDs, bank statements, PDFs) into structured Postgres tables (**Data Products**) and archive every original file durably in S3.

## How it works

1. **Opt-in per agent (`context_policy.autonomous_catalog`):** disabled by default. When enabled, the agent receives:
   - `list_certified_objects` — lists its bound data products (marking agent-created ones with `created_by_agent: true`) so it reuses existing tables instead of duplicating them.
   - `create_data_product` — creates a new `tabular` data product in production, creates its `gratia_records` table, binds it to the agent, grants `write` ACL exclusively to the chatting user, and records an audit event (`data_product.agent_create`).
   - `extend_data_product` — adds new columns (`ALTER TABLE ADD COLUMN`) only to data products previously created by the same agent (`data_product.agent_extend`).
   - `upsert_record` — accepts `attachment_id` (exposed automatically in chat image/PDF notes) or `archive_attachment: true` to copy the chat attachment into durable S3 storage and link `document_id` on the row.
2. **Durable S3 archival:**
   - If `archive_knowledge_id` is set (or the agent has a `files` knowledge collection bound), attachments are archived under `knowledge/<kb_id>/<doc_id>/<filename>`, registered in `gratia.knowledge_documents` with `source_uri = chat-attachment://<attachment_id>` (deduplicated across multiple rows from the same document), queued for OCR/indexing, and downloadable at `GET /api/v1/knowledge/{kb_id}/documents/{doc_id}/file`.
   - Without a knowledge collection, attachments fall back to the durable `userdocs/<user_id>/<attachment_id>/<filename>` prefix in S3 (independent of chat session deletion).
3. **Chat PDFs & images:**
   - Images include `[Attached image: <name> (attachment_id=<uuid>, type=<mime>)]` alongside the vision payload.
   - Digital PDFs attached in chat have their text extracted via `pdftotext` (capped to 16 KB) and included with `attachment_id`.
4. **Safety & HITL:**
   - `upsert_record`, `create_data_product`, and `extend_data_product` are classified as `mutating`; `delete_record` is `dangerous`.
   - Guardrails: per-agent limits (`max_data_products` default 25 / cap 100, `max_columns` default 30 / cap 50), sanitized SQL identifiers, exclusive user write ACL, PII policy enforcement, and audit trail.

## Agent configuration (`context_policy`)

```json
{
  "autonomous_catalog": {
    "enabled": true,
    "archive_knowledge_id": "<optional-files-knowledge-uuid>",
    "max_data_products": 25,
    "max_columns": 30
  }
}
```

No new environment variables are required if S3 object storage (`S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`) is already configured.
