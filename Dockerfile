# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh v2 — Dockerfile
# =============================================================================
# Multi-stage: Go builder → distroless runtime
# =============================================================================
# The Astro frontend is pre-built by `make frontend-embed` and committed at
# gratia-backend/internal/static/web/dist (see internal/static/embed.go). We
# intentionally skip the Node build stage here so the image only depends on
# the Go toolchain and stays reproducible regardless of npm/Node drift.

# -----------------------------------------------------------------------------
# Stage 1: Build Go backend
# -----------------------------------------------------------------------------
FROM golang:1.25-alpine AS go-builder

RUN apk add --no-cache ca-certificates tzdata git

WORKDIR /src/gratia-backend

COPY gratia-backend/go.mod gratia-backend/go.sum ./
RUN go mod download

COPY gratia-backend/ ./

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags='-w -s -extldflags "-static"' \
    -trimpath \
    -o /bin/gratia \
    .

# -----------------------------------------------------------------------------
# Stage 3: Distroless runtime
# -----------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=go-builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=go-builder /bin/gratia /bin/gratia

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/bin/gratia"]
