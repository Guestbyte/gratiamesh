# Hybrid SQL + RAG Data Products

Status: implemented in 0.36.0. Read-only Pattern A: a Data Product plus the Knowledge collections linked to it in **Discover → Data Products → Sources**. No database migration is required.

## Architecture

REST, the external MCP server, and internal agents share `dataproducts.SearchDPKnowledge`. It loads links from `gratia.knowledge_data_products`, filters collections by the caller's permissions, groups the remaining collections by embedding model, and runs the existing hybrid vector + trigram + full-text search. Results are merged by reciprocal-rank score and truncated to `top_k`. SQL, when requested, runs through the existing governed `runSQLDataProductQuery` path. The two result sets are returned side by side; they are not joined.

## Approved decisions

1. **ACL intersection.** The caller must be allowed to read the Data Product and each linked Knowledge collection and document.
2. **Dedicated agent tool.** Agents get `search_data_product`; `search_knowledge` is unchanged.
3. **Production gate.** External REST and MCP data reads require `production` or `published`. Administrators can still preview draft and in-review SQL Data Products with `POST /api/v1/knowledge/catalog/products/{pid}/test-query` and manage them through the admin catalog.
4. **Pattern A only.** SQL text columns are not embedded.

## API contract

`POST /api/v1/data-products/{id}/search` (documented in `/openapi.json`)

```json
{"query": "cancellation policy", "top_k": 5, "sql": "SELECT region FROM public.policies LIMIT 10", "limit": 10}
```

- `query`: required unless `sql` is supplied. `top_k`: default 10, maximum 50.
- `sql`: optional, only for `source_type=sql_query` (otherwise `400`). `limit` follows the existing SQL endpoint limits.
- Response: `chunks` (`id`, `knowledge_id`, `document_id`, `title`, `source`, `content`, `score`) and `knowledge_sources` (`id`, `name`). With SQL, also `rows` and `columns`, plus the same `result` and `trace` returned by `/query`.
- A Data Product without visible linked Knowledge returns an empty `chunks` list.

**MCP** (`POST /api/v1/mcp`): `search_data_product` takes `data_product_id`, `query`, `top_k?`, `sql?`, `limit?`. `describe_data_product` returns visible `knowledge_sources` and, when the caller may read the glossary, linked production `glossary_terms`.

**Agent:** `search_data_product(data_product, query, top_k?)` is offered only when at least one attached, visible production Data Product has visible linked Knowledge. It accepts the Data Product name or ID. `list_certified_objects` includes `knowledge_sources`.

**UI:** For SQL Data Products, **Sources** hides extraction, dry-run, and materialization controls and explains semantic search. **Connect** shows the search endpoint, a copyable cURL example, and the MCP tool when Knowledge is linked.

## Security and governance

- Data Product: `dp:read`, token `allowed_dp_ids`, `resource_acl`, and `consumption_policy`.
- Knowledge: `resourceacl.FilterKnowledgeIDs`. Documents: `SearchHybridChunksWithDocACL` with `DocACLScope`, applied before ranking limits. An owner's document-ACL bypass applies only to collections that owner owns. Hidden collections are also omitted from metadata.
- SQL retains read-only validation, row-level security, and PII masking. There is no write-back to the source Connection.
- Agents with `pii_policy=deny` cannot search a Data Product whose visible linked Knowledge is marked as containing PII.
- Non-production Data Products return `409 Conflict` (`data_product_not_in_production`) from `GET /records`, `GET /records/{rid}`, `POST /aggregate`, `POST /query`, and `POST /search`, and an MCP error from the corresponding read tools.
- Successful searches write `data_product.search` audit events with `channel` (`api`, `mcp`, `agent`), `dp_id`, `knowledge_ids`, `chunk_count`, and `row_count`. The raw search query is not audited.
- Graph and remote Azure AI Search collections are not part of this local hybrid index and are skipped.

## Deferred Pattern B

Embedding text columns directly from SQL tables would require synchronization and deletion by primary key, row-level security on vector results, and safeguards against embedding PII. None of that infrastructure exists today, so it is deferred until there is a concrete need.
