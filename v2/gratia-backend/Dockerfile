# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh v2 — Dockerfile
# =============================================================================
# Multi-stage: Go 1.25 builder → distroless runtime
# =============================================================================

FROM alpine:3.19 AS builder

RUN apk add --no-cache ca-certificates tzdata wget tar

# Download and install Go 1.25.10 (same as development toolchain)
RUN wget -q -O /tmp/go1.25.10.tar.gz \
    https://go.dev/dl/go1.25.10.linux-amd64.tar.gz && \
    tar -C /usr/local -xzf /tmp/go1.25.10.tar.gz && \
    rm /tmp/go1.25.10.tar.gz

ENV PATH=/usr/local/go/bin:$PATH
ENV GOTOOLCHAIN=local

# Verify Go version
RUN go version

WORKDIR /src/gratia-backend

COPY go.mod go.sum ./
RUN go mod download

COPY . ./

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags='-w -s -extldflags "-static"' \
    -trimpath \
    -o /bin/gratia \
    .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /bin/gratia /bin/gratia

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/bin/gratia"]
