# GratiaMesh Product FAQ (EN)

## General
- GratiaMesh is a single-binary open-source platform for governed AI context.
- The web UI is a static Astro app embedded in the same binary.

## Deployment
- Requires Go 1.26.8+ to build.
- PostgreSQL 17 is the only datastore (data + vectors + job queue).

## Retrieval
- Hybrid retrieval combines semantic and lexical search using RRF.
- Indexes live in pgvector with HNSW.

## Licensing
- Apache-2.0 with the Open Max model (no feature gates).

## Support
- Contact: support@gratiamesh.example