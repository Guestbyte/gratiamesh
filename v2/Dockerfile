# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh v2 — Dockerfile
# =============================================================================
# Multi-stage: Node (Astro) → Go builder → distroless runtime
# =============================================================================

# -----------------------------------------------------------------------------
# Stage 1: Build Astro frontend
# -----------------------------------------------------------------------------
FROM node:20-alpine AS frontend-builder

WORKDIR /src/frontend

COPY gratia-frontend/package.json ./
RUN npm install

COPY gratia-frontend/ ./
RUN npm run build

# -----------------------------------------------------------------------------
# Stage 2: Build Go backend
# -----------------------------------------------------------------------------
FROM golang:1.25-alpine AS go-builder

RUN apk add --no-cache ca-certificates tzdata git

WORKDIR /src/gratia-backend

COPY gratia-backend/go.mod gratia-backend/go.sum ./
RUN go mod download

COPY gratia-backend/ ./

# Copy built frontend into internal/static/web/dist for go:embed (see internal/static/embed.go)
COPY --from=frontend-builder /src/frontend/dist/ ./internal/static/web/dist/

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
