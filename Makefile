PROJECT_NAME := gratiamesh
DOCKER_IMAGE := gratiamesh
# Semver en fichero VERSION (raíz gratiamesh); usado en build Docker y etiquetas.
VERSION := $(shell tr -d '[:space:]' < VERSION 2>/dev/null || echo 0.1.0)

.PHONY: help
help:
	@echo "Comandos disponibles:"
	@echo "  make dev          - Levantar backend y frontend y mostrar logs (docker compose)"
	@echo "  make dev-langfuse - Como dev + stack Langfuse (perfil compose langfuse)"
	@echo "  make dev-e2e      - Igual que dev con rate limit desactivado (E2E Playwright sin 429)"
	@echo "  make dev-down     - Parar servicios de desarrollo"
	@echo "  make logs         - Ver logs en tiempo real"
	@echo "  make logs-tail    - Últimas 200 líneas (todos los servicios)"
	@echo "  make logs-errors  - Buscar patrones error/exception en logs recientes"
	@echo "  make test-backend - Ejecutar tests de backend (pytest)"
	@echo "  make test-ruff    - Ruff check sobre backend/ (pip install ruff; ver README para format)"
	@echo "  make test-trivy   - Trivy: escaneo imagen $(DOCKER_IMAGE):latest (requiere make docker-build o imagen local; trivy en PATH o vía Docker)"
	@echo "  make test-load           - Test carga: endpoints públicos (Python nativo + httpx)"
	@echo "  make test-load-auth      - Test carga: endpoints autenticados (Python + httpx)"
	@echo "  make test-load-duration  - Test carga: modo duración 30s, 100 concurrentes"
	@echo "  make test-load-history   - Ver tabla comparativa histórica de tests de carga"
	@echo "  make test-load-chat      - Test carga: chat completions (non-stream, mock LLM)"
	@echo "  make test-load-chat-stream - Test carga: chat completions (streaming, mock LLM)"
	@echo "  make test-front          - Ejecutar tests de frontend (vitest)"
	@echo "  make test-front-coverage - Tests frontend con informe de cobertura (HTML en frontend/coverage/)"
	@echo "  make test-e2e            - E2E Playwright completo (stack arriba; recomendado: make dev-e2e)"
	@echo "  make test-e2e-targeted - E2E solo lo relacionado: E2E_ARGS='e2e/foo.spec.ts' o flags de Playwright"
	@echo "  make docker-build - Imagen prod: tags $(DOCKER_IMAGE):$(VERSION) y $(DOCKER_IMAGE):latest"
	@echo "  make docker-run   - Ejecutar imagen :latest localmente"
	@echo "  make docker-stop  - Parar y eliminar contenedor de producción"

.PHONY: dev
dev:
	docker compose up -d && docker compose logs --follow

.PHONY: dev-langfuse
dev-langfuse:
	docker compose --profile langfuse up -d && docker compose --profile langfuse logs --follow

.PHONY: dev-e2e
dev-e2e:
	SOFIA_APP_RATE_LIMIT_ENABLED=false SOFIA_KNOWLEDGE_SKIP_EMBEDDING_VALIDATION=true docker compose up -d && docker compose logs --follow

.PHONY: dev-down
dev-down:
	docker compose down -v

.PHONY: lint-front
lint-front:
	cd frontend && npm audit --audit-level=moderate

.PHONY: lint-backend
lint-backend:
	cd backend && safety check -r requirements.txt || true # Install safety: pip install safety

.PHONY: update-front
update-front:
	cd frontend && npm update && npm audit fix

.PHONY: update-backend
update-backend:
	cd backend && pip install --upgrade -r requirements.txt

.PHONY: logs
logs:
	docker compose logs --follow

.PHONY: logs-tail
logs-tail:
	docker compose logs --tail 200

.PHONY: logs-errors
logs-errors:
	@docker compose logs --tail 400 2>&1 | grep -iE 'error|exception|traceback|failed|fatal|ECONNREFUSED' || echo "(no matches in last 400 lines per service)"

.PHONY: test-backend
test-backend:
	cd backend && pytest

.PHONY: test-ruff
test-ruff:
	ruff check backend/

# Imagen local $(DOCKER_IMAGE):latest (p. ej. tras make docker-build). Usa trivy si está en PATH; si no, contenedor aquasec/trivy con socket Docker.
.PHONY: test-trivy
test-trivy:
	@if command -v trivy >/dev/null 2>&1; then \
		trivy image --exit-code 1 --severity HIGH,CRITICAL $(DOCKER_IMAGE):latest; \
	else \
		docker run --rm -v /var/run/docker.sock:/var/run/docker.sock aquasec/trivy:latest image --exit-code 1 --severity HIGH,CRITICAL $(DOCKER_IMAGE):latest; \
	fi

.PHONY: test-front
test-front:
	cd frontend && npm test

.PHONY: test-front-coverage
test-front-coverage:
	cd frontend && npm run test:coverage

.PHONY: test-e2e
test-e2e:
	cd frontend && npm run test:e2e

# Acota el E2E a lo tocado (archivo, carpeta o -g título). Requiere E2E_ARGS.
# Ejemplos:
#   make test-e2e-targeted E2E_ARGS="e2e/llms-crud.spec.ts"
#   make test-e2e-targeted E2E_ARGS="e2e/knowledge.spec.ts e2e/chat.spec.ts"
#   make test-e2e-targeted E2E_ARGS='-g "LLMs CRUD"'
.PHONY: test-e2e-targeted
test-e2e-targeted:
	@if [ -z "$(strip $(E2E_ARGS))" ]; then \
		echo "Define E2E_ARGS, p. ej. make test-e2e-targeted E2E_ARGS='e2e/llms-crud.spec.ts'"; exit 1; \
	fi
	cd frontend && npx playwright test $(E2E_ARGS)

.PHONY: docker-build
docker-build:
	docker build \
		--build-arg SOFIA_APP_VERSION=$(VERSION) \
		-t $(DOCKER_IMAGE):$(VERSION) \
		-t $(DOCKER_IMAGE):latest \
		.

.PHONY: docker-run
docker-run:
	docker run --rm -p 8000:8000 --name $(PROJECT_NAME) $(DOCKER_IMAGE)

.PHONY: docker-stop
docker-stop:
	- docker stop $(PROJECT_NAME) || true

# ── Load Testing (test de carga) ──────────────────────────────────────────────

# Ejecuta la imagen de producción con rate limit desactivado para benchmarking limpio.
.PHONY: docker-run-load
docker-run-load:
	docker run -d --rm -p 8000:8000 --name $(PROJECT_NAME)-load \
		-e SOFIA_APP_RATE_LIMIT_ENABLED=false \
		$(DOCKER_IMAGE):latest
	@echo "Imagen de producción arrancada con rate limit OFF en :8000"
	@echo "Espera ~10s y ejecuta: make test-load o make test-load-auth"

# Ejecuta la imagen con mock LLM (sin tokens) para testear chat completions.
.PHONY: docker-run-chat-load
docker-run-chat-load:
	docker run -d --rm -p 8000:8000 --name $(PROJECT_NAME)-chat-load \
		-e SOFIA_APP_RATE_LIMIT_ENABLED=false \
		-e SOFIA_LOAD_TEST_MOCK_LLM=1 \
		$(DOCKER_IMAGE):latest
	@echo "Imagen arrancada con MOCK LLM + rate limit OFF en :8000"
	@echo "Espera ~10s y ejecuta: make test-load-chat o make test-load-chat-stream"

# Endpoints públicos: health, ready, version. Sin auth, sin DB (o SELECT 1).
.PHONY: test-load
test-load:
	@python3 scripts/load_test.py \
		--url http://localhost:8000 \
		--endpoints /api/v1/health /api/v1/version /api/v1/ready \
		--concurrency 50 --requests 5000

# Endpoints autenticados: login previo, sesión compartida.
# Ideal para medir overhead de AuthMiddleware + DB.
.PHONY: test-load-auth
test-load-auth:
	@python3 scripts/load_test.py \
		--url http://localhost:8000 --auth \
		--endpoints /api/v1/auth/me /api/v1/llm/providers /api/v1/agents \
		--concurrency 50 --requests 5000

# Modo duración: 30 segundos, 100 concurrentes. Útil para comparar iteraciones.
.PHONY: test-load-duration
test-load-duration:
	@python3 scripts/load_test.py \
		--url http://localhost:8000 \
		--endpoints /api/v1/health /api/v1/ready \
		--concurrency 100 --duration 30

# Ver tabla comparativa histórica de todos los runs de carga.
.PHONY: test-load-history
test-load-history:
	@cat test-results/load/README.md 2>/dev/null || echo "Sin historial. Ejecuta make test-load primero."

# ── Load Testing: Chat Completions (LangGraph + Mock LLM) ─────────────────────

# Test de carga para chat completions (non-streaming) con mock LLM.
# Requiere backend con SOFIA_LOAD_TEST_MOCK_LLM=1 (ver make docker-run-chat-load).
.PHONY: test-load-chat
test-load-chat:
	@python3 scripts/load_test_chat.py \
		--url http://localhost:8000 \
		--model gpt-4o-mini \
		--concurrency 5 --requests 30 --timeout 30

# Test de carga para chat completions (streaming) con mock LLM.
.PHONY: test-load-chat-stream
test-load-chat-stream:
	@python3 scripts/load_test_chat.py \
		--url http://localhost:8000 \
		--model gpt-4o-mini \
		--stream \
		--concurrency 5 --requests 30 --timeout 30
