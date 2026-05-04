# =============================================================================
# Dockerfile: FastAPI Backend + Astro.js Frontend en una sola imagen
# =============================================================================
# Multi-stage: Node (Alpine) para el build de Astro; Python en Debian slim para
# wheels de dependencias con binarios (p. ej. chromadb → onnxruntime).
# =============================================================================

# -----------------------------------------------------------------------------
# STAGE 1: Build del frontend Astro
# -----------------------------------------------------------------------------
FROM node:22-alpine AS frontend-builder

# Debe coincidir con VERSION en la raíz y con SOFIA_APP_VERSION en la imagen final.
ARG SOFIA_APP_VERSION=0.1.0
ENV PUBLIC_SOFIA_APP_VERSION=${SOFIA_APP_VERSION}

WORKDIR /app/frontend

COPY frontend/package.json ./
COPY frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund --omit=dev

COPY frontend/ ./
# Misma ruta que usa `read-root-version.ts` → `../../../VERSION` desde `src/lib` = `/app/VERSION`
COPY VERSION /app/VERSION
RUN npm run build

# -----------------------------------------------------------------------------
# STAGE 2: Instalar dependencias Python (builder)
# -----------------------------------------------------------------------------
FROM python:3.12-slim-bookworm AS python-builder

WORKDIR /build

RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential libffi-dev \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

# Actualizar pip (CVE-2026-1703)
RUN pip install --no-cache-dir --upgrade pip

COPY backend/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# -----------------------------------------------------------------------------
# STAGE 3: Imagen final
# -----------------------------------------------------------------------------
FROM python:3.12-slim-bookworm

ARG SOFIA_APP_VERSION=0.1.0
ENV SOFIA_APP_VERSION=${SOFIA_APP_VERSION}

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

# Reducir tamaño: no generar .pyc en runtime
ENV PYTHONDONTWRITEBYTECODE=1

# Concurrencia: múltiples workers (uvloop y httptools vienen con uvicorn[standard])
ENV WEB_CONCURRENCY=4

WORKDIR /app

# Solo runtime: copiar site-packages del builder (pip actualizado incluido)
COPY --from=python-builder /usr/local/lib/python3.12/site-packages /usr/local/lib/python3.12/site-packages

COPY VERSION ./VERSION
COPY backend/ ./backend/
COPY --from=frontend-builder /app/frontend/dist ./static

EXPOSE 8000

CMD ["python", "-m", "uvicorn", "backend.main:app", "--host", "0.0.0.0", "--port", "8000"]
