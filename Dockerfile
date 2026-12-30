# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh v2 — Dockerfile (multi-rol)
# =============================================================================
# Genera dos imágenes distintas según --build-arg ROLE:
#
#   docker build -t gratiamesh-api:latest    --build-arg ROLE=api    .
#   docker build -t gratiamesh-worker:latest --build-arg ROLE=worker .
#
# Convenciones (ver DATA_AGENT_PLAN.md §2.1, §2.7 y DEPLOY.md §Imágenes):
#
#   ROLE=api    → CGO=0, distroless static. Sirve HTTP :8080, valida tokens,
#                 habla con Bifrost y PG. NO carga DuckDB. ~62 MB.
#
#   ROLE=sandbox-operator → CGO=0, debian:bookworm-slim. Docker Engine API sidecar :8090.
#
#   ROLE=worker → CGO=1, debian:bookworm-slim con libstdc++. Sirve gRPC :8081,
#                 ejecuta queries de DuckDB sobre SeaweedFS / HTTP Range
#                 Requests. ~150-180 MB (DuckDB CGO + libstdc++).
#
# Multi-stage: Go 1.26 builder → runtime ajustado al rol.
# =============================================================================

# -----------------------------------------------------------------------------
# Build arg: rol (api | worker). Default api para no romper flujos legacy.
# -----------------------------------------------------------------------------
ARG ROLE=api

# -----------------------------------------------------------------------------
# Stage 1a: Go builder (api, CGO=0) — alpine, distroless-friendly
# -----------------------------------------------------------------------------
FROM golang:1.26.12-alpine AS go-builder-api

ARG ROLE=api
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

RUN apk add --no-cache ca-certificates tzdata git

WORKDIR /src/gratia-backend

COPY gratia-backend/go.mod gratia-backend/go.sum ./
RUN go mod download

COPY gratia-backend/ ./

RUN CGO_ENABLED=0 GOOS=linux go build \
    -tags api \
    -ldflags="-w -s -extldflags=-static -X gratia/internal/build.Version=${VERSION} -X gratia/internal/build.Commit=${COMMIT} -X gratia/internal/build.BuildDate=${BUILD_DATE}" \
    -trimpath \
    -o /bin/gratia \
    .

# -----------------------------------------------------------------------------
# Stage 1b: Go builder (worker, CGO=1) — debian-slim, glibc-consistent
# -----------------------------------------------------------------------------
FROM golang:1.26.12-bookworm AS go-builder-worker

ARG ROLE=worker
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        ca-certificates git gcc libc6-dev && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /src/gratia-backend

COPY gratia-backend/go.mod gratia-backend/go.sum ./
RUN go mod download

COPY gratia-backend/ ./

RUN CGO_ENABLED=1 GOOS=linux go build \
    -tags worker \
    -ldflags="-w -s -extldflags=-static -X gratia/internal/build.Version=${VERSION} -X gratia/internal/build.Commit=${COMMIT} -X gratia/internal/build.BuildDate=${BUILD_DATE}" \
    -trimpath \
    -o /bin/gratia \
    .

# -----------------------------------------------------------------------------
# Stage 2a: runtime api (distroless, minimal)
# -----------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot AS runtime-api

COPY --from=go-builder-api /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=go-builder-api /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=go-builder-api /bin/gratia /bin/gratia

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/bin/gratia"]

# -----------------------------------------------------------------------------
# Stage 2b: runtime worker (debian-slim, libstdc++ para DuckDB CGO)
# -----------------------------------------------------------------------------
FROM debian:bookworm-slim AS runtime-worker

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        ca-certificates tzdata libstdc++6 poppler-utils \
        tesseract-ocr tesseract-ocr-spa tesseract-ocr-eng && \
    rm -rf /var/lib/apt/lists/*

# Usuario no-root compatible con distroless (uid 65532).
RUN groupadd -g 65532 gratia && \
    useradd  -u 65532 -g gratia -d /nonexistent -s /usr/sbin/nologin gratia

COPY --from=go-builder-worker /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=go-builder-worker /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=go-builder-worker /bin/gratia /usr/bin/gratia

ENV OMP_THREAD_LIMIT=1

USER 65532:65532

EXPOSE 8081

ENTRYPOINT ["/usr/bin/gratia"]

# -----------------------------------------------------------------------------
# Stage 2c: runtime sandbox-operator (debian-slim, Docker socket client)
# -----------------------------------------------------------------------------
FROM debian:bookworm-slim AS runtime-sandbox-operator

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates tzdata wget && \
    rm -rf /var/lib/apt/lists/*

COPY --from=go-builder-api /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=go-builder-api /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=go-builder-api /bin/gratia /usr/bin/gratia

ENV GRATIA_ROLE=sandbox-operator
EXPOSE 8090

ENTRYPOINT ["/usr/bin/gratia"]

# -----------------------------------------------------------------------------
# Stage final: elige runtime según ROLE
# -----------------------------------------------------------------------------
FROM runtime-${ROLE} AS final
