# Bare-metal / Compose local environment
SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

ROOT := $(realpath $(dir $(lastword $(MAKEFILE_LIST)))/../..)
BARE := $(ROOT)/deploy/bare
MIGRATE_DIR ?= $(ROOT)/.bare-migrate
CADDY ?= $(shell command -v caddy 2>/dev/null || echo caddy)
CADDY_HTTPS_PORT ?= 443
MAKE_CMD := $(shell command -v gmake 2>/dev/null || command -v make 2>/dev/null || echo make)
# Caddy in Docker (--network host) binds :443 without setcap. Traefik/svclb must be down first.
CADDY_BIN := $(shell readlink -f $$(command -v caddy) 2>/dev/null || command -v caddy)
CADDY_IMAGE ?= caddy:2.7.6-alpine
PROFILES ?=
comma := ,

COMPOSE_DEPS := -f docker-compose.deps.yml
COMPOSE_DEV  := $(COMPOSE_DEPS) -f docker-compose.api.dev.yml
COMPOSE_PROD := $(COMPOSE_DEPS) -f docker-compose.api.yml
COMPOSE_TRY  := $(COMPOSE_DEPS) -f docker-compose.api.yml -f docker-compose.try.yml

.PHONY: help bare-env bare-deps-up bare-deps-down bare-caddy-up bare-caddy-down \
	bare-build bare-run bare-stop bare-status bare-dev bare-down bare-restore \
	bare-migrate-export bare-hosts bare-logs bare-compose-build bare-compose-up \
	bare-compose-prod bare-compose-down bare-wait-health bare-wait-api \
	bare-host-up bare-host-restart bare-host-down bare-caddy-public-up bare-caddy-public-down \
	bare-try-up bare-try-down memory-secrets memory-up memory-down memory-status memory-backup

help:
	@echo "Bare / Compose local (see $(BARE)/README.md)"
	@echo "  make -C deploy/bare bare-compose-up   # DEV: Air + bind-mount + deps + Caddy"
	@echo "  make -C deploy/bare bare-compose-prod # smoke: static api/worker images"
	@echo "  make -C deploy/bare bare-compose-down # stop compose (+ Caddy)"
	@echo "  make -C deploy/bare bare-logs         # docker compose logs (or host log files)"
	@echo "  make -C deploy/bare bare-dev          # fallback: deps + host api/worker + Caddy"
	@echo "  make -C deploy/bare bare-down         # stop host processes + caddy + deps"
	@echo "  make -C deploy/bare bare-restore      # load .bare-migrate into postgres"
	@echo "  make -C deploy/bare bare-migrate-export  # snapshot from live k3s"
	@echo "  make -C deploy/bare bare-try-up           # P0 try: deps + build api/worker (HTTP :8080)"
	@echo "  make -C deploy/bare memory-up             # opt-in: start ai-memory sidecar (profile memory)"

bare-env:
	@python3 $(BARE)/scripts/prepare_env.py

bare-hosts:
	@$(MAKE_CMD) -C $(ROOT)/deploy/k3s-dev hosts-add || \
	  echo "[bare-hosts] WARN: hosts-add incomplete (sudo?). Dev hosts usually already present."

bare-deps-up: bare-env
	@echo "[bare-deps] starting postgres bifrost seaweedfs $(PROFILES)"
	@cd $(BARE) && docker compose -f docker-compose.deps.yml --env-file .env \
	  $(if $(PROFILES),--profile $(subst $(comma), --profile ,$(PROFILES)),) \
	  up -d
	@$(MAKE_CMD) bare-wait-health

bare-deps-down:
	@cd $(BARE) && docker compose -f docker-compose.deps.yml --profile tika --profile observability --profile memory down

bare-wait-health:
	@echo "[bare-deps] waiting for postgres…"
	@for i in $$(seq 1 40); do \
	  docker exec gratiamesh-postgres pg_isready -U gratiamesh -d gratiamesh >/dev/null 2>&1 && break; \
	  sleep 1; \
	done
	@docker exec gratiamesh-postgres pg_isready -U gratiamesh -d gratiamesh
	@echo "[bare-deps] waiting for bifrost /v1/models…"
	@for i in $$(seq 1 40); do \
	  curl -fsS http://127.0.0.1:18080/v1/models >/dev/null 2>&1 && break; \
	  sleep 2; \
	done
	@curl -fsS http://127.0.0.1:18080/v1/models >/dev/null
	@echo "[bare-deps] healthy"

bare-caddy-up:
	@test -f $$HOME/certs/gratiamesh.pem || { echo "missing mkcert certs — cd deploy/k3s-dev && make mkcert-generate"; exit 1; }
	@mkdir -p $(BARE)/run $(BARE)/logs
	@docker rm -f gratiamesh-caddy >/dev/null 2>&1 || true
	@if [[ -f $(BARE)/run/caddy.pid ]] && kill -0 $$(cat $(BARE)/run/caddy.pid) 2>/dev/null; then \
	  kill $$(cat $(BARE)/run/caddy.pid) 2>/dev/null || true; \
	  rm -f $(BARE)/run/caddy.pid; \
	fi
	@echo "[bare-caddy] docker $(CADDY_IMAGE) --network host → https://gratiamesh.local:$(CADDY_HTTPS_PORT)"
	@docker run -d --name gratiamesh-caddy --restart unless-stopped --network host \
	  -e CADDY_HTTPS_PORT=$(CADDY_HTTPS_PORT) \
	  -e CADDY_HTTP_PORT=$${CADDY_HTTP_PORT:-8088} \
	  -v $(BARE)/Caddyfile.docker:/etc/caddy/Caddyfile:ro \
	  -v $$HOME/certs:/certs:ro \
	  $(CADDY_IMAGE) caddy run --config /etc/caddy/Caddyfile >/dev/null
	@sleep 2
	@docker ps --filter name=gratiamesh-caddy --format '{{.Status}}' | grep -qi up \
	  || { echo "[bare-caddy] failed:"; docker logs gratiamesh-caddy 2>&1 | tail -20; exit 1; }
	@echo "[bare-caddy] up"

bare-caddy-down:
	@docker rm -f gratiamesh-caddy >/dev/null 2>&1 || true
	@if [[ -f $(BARE)/run/caddy.pid ]]; then \
	  kill $$(cat $(BARE)/run/caddy.pid) 2>/dev/null || true; \
	  rm -f $(BARE)/run/caddy.pid; \
	fi
	@echo "[bare-caddy] stopped"

bare-build:
	@$(MAKE_CMD) -C $(ROOT) build

bare-run:
	@chmod +x $(BARE)/scripts/run-processes.sh
	@$(BARE)/scripts/run-processes.sh start

bare-stop:
	@chmod +x $(BARE)/scripts/run-processes.sh
	@$(BARE)/scripts/run-processes.sh stop

bare-status:
	@$(BARE)/scripts/run-processes.sh status || true
	@curl -fsS http://127.0.0.1:8080/health 2>/dev/null | head -c 200 || echo "api: no /health yet"
	@echo

# Fallback: api/worker as host processes (no Air). Prefer bare-compose-up for DEV.
bare-dev: bare-deps-up bare-build bare-run bare-caddy-up
	@$(MAKE_CMD) bare-hosts || true
	@echo ""
	@echo "[bare-dev] ready (host binaries; prefer make bare-compose-up for Air):"
	@echo "  UI     https://gratiamesh.local/login   (root / root)"
	@echo "  API    http://127.0.0.1:8080/health     (E2E BASE_URL)"
	@echo "  Bifrost http://127.0.0.1:18080"
	@echo "  logs   make bare-logs  →  $(BARE)/logs/{api,worker}.log"
	@echo "  restore: make bare-restore"

bare-down: bare-stop bare-caddy-down bare-deps-down
	@echo "[bare-down] done"

# Deps in Docker (no Tika/observability profiles); api/worker as release binaries on host.
bare-host-up: bare-env bare-deps-up
	@echo "[bare-host] building frontend embed + linux binaries (GOARCHES=amd64)…"
	@$(MAKE_CMD) -C $(ROOT) frontend-embed GOARCHES=amd64 build-binaries
	@chmod +x $(BARE)/scripts/run-processes.sh
	@BARE_USE_RELEASE_BINARIES=1 $(BARE)/scripts/run-processes.sh start
	@$(MAKE_CMD) bare-caddy-public-up
	@echo ""
	@echo "[bare-host] ready:"
	@grep -E '^GRATIA_PUBLIC_HOST=' $(BARE)/.env | sed 's/^/  Public  https:/' | sed 's/GRATIA_PUBLIC_HOST=//' || echo "  Public  (set GRATIA_PUBLIC_HOST in deploy/bare/.env)"
	@echo "  API     http://127.0.0.1:8080/health"
	@echo "  logs    tail -f $(BARE)/logs/api.log $(BARE)/logs/worker.log"
	@echo "  E2E     make test-e2e-vps GRATIA_PUBLIC_URL=https://\$$GRATIA_PUBLIC_HOST"

bare-host-restart:
	@BARE_USE_RELEASE_BINARIES=1 $(BARE)/scripts/run-processes.sh restart

bare-host-down: bare-caddy-public-down
	@BARE_USE_RELEASE_BINARIES=1 $(BARE)/scripts/run-processes.sh stop || true
	@$(MAKE_CMD) bare-deps-down

bare-caddy-public-up:
	@chmod +x $(BARE)/scripts/caddy-public-up.sh
	@set -a && . $(BARE)/.env && set +a && $(BARE)/scripts/caddy-public-up.sh

bare-caddy-public-down:
	@chmod +x $(BARE)/scripts/caddy-public-down.sh
	@$(BARE)/scripts/caddy-public-down.sh

bare-restore:
	@chmod +x $(BARE)/scripts/restore-from-migrate.sh
	@MIGRATE_DIR=$(MIGRATE_DIR) $(BARE)/scripts/restore-from-migrate.sh
	@echo "[bare-restore] restart api/worker to pick up DB"
	@$(BARE)/scripts/run-processes.sh restart || true

bare-migrate-export:
	@mkdir -p $(MIGRATE_DIR)
	@echo "[migrate] pg_dump from k3s postgres…"
	@kubectl exec -n gratiamesh gratiamesh-dev-postgres-0 -- pg_dump -U gratiamesh -d gratiamesh --format=plain \
	  | gzip -c > $(MIGRATE_DIR)/gratiamesh.sql.gz
	@kubectl exec -n gratiamesh gratiamesh-dev-postgres-0 -- pg_dump -U gratiamesh -d gratiamesh --format=custom -f /tmp/gratiamesh.dump
	@kubectl cp gratiamesh/gratiamesh-dev-postgres-0:/tmp/gratiamesh.dump $(MIGRATE_DIR)/gratiamesh.dump
	@echo "[migrate] config export via CLI…"
	@$(ROOT)/bin/gratiamesh-cli auth login -s https://gratiamesh.local --insecure --email root --password root >/dev/null
	@$(ROOT)/bin/gratiamesh-cli config export \
	  --include app_settings,llms,agents,tools,tool_groups,mcp_servers,sandboxes,knowledge,datasources,data_retrievers,data_agents \
	  --out $(MIGRATE_DIR)/config-bundle.tar.gz -s https://gratiamesh.local --insecure
	@echo "[migrate] wrote $(MIGRATE_DIR)"

bare-logs:
	@if docker ps --format '{{.Names}}' 2>/dev/null | grep -qx gratiamesh-api; then \
	  echo "[bare-logs] docker compose api+worker (Ctrl-C to stop)"; \
	  cd $(BARE) && docker compose $(COMPOSE_DEV) --env-file .env logs -f --tail=80 api worker; \
	elif [[ -f $(BARE)/logs/api.log ]]; then \
	  echo "[bare-logs] host process logs"; \
	  tail -n 80 -F $(BARE)/logs/api.log $(BARE)/logs/worker.log; \
	else \
	  echo "[bare-logs] no api container or $(BARE)/logs/api.log — is the stack up?"; \
	  exit 1; \
	fi

bare-compose-build:
	@$(MAKE_CMD) -C $(ROOT) docker-build
	@docker tag gratiamesh-api:latest gratiamesh-api:local
	@docker tag gratiamesh-worker:latest gratiamesh-worker:local

bare-wait-api:
	@echo "[bare-compose] waiting for api /health (Air cold build can take several minutes)…"
	@ok=0; for i in $$(seq 1 180); do \
	  if curl -fsS http://127.0.0.1:8080/health >/dev/null 2>&1; then ok=1; break; fi; \
	  sleep 2; \
	done; \
	if [[ "$$ok" != "1" ]]; then \
	  echo "[bare-compose] api /health not ready — recent api logs:"; \
	  docker logs gratiamesh-api 2>&1 | tail -40; \
	  exit 1; \
	fi
	@curl -fsS http://127.0.0.1:8080/health
	@echo ""

# DEV stack: Air + bind-mount + deps + Grafana + Caddy. No docker-build required.
bare-compose-up: bare-env
	@chmod +x $(BARE)/scripts/air-entrypoint.sh $(BARE)/scripts/run-processes.sh
	@echo "[bare-compose] stopping host api/worker if any…"
	@$(BARE)/scripts/run-processes.sh stop || true
	@$(MAKE_CMD) bare-caddy-down || true
	@# Drop static-image containers if switching from bare-compose-prod
	@cd $(BARE) && docker compose $(COMPOSE_PROD) --env-file .env stop api worker 2>/dev/null || true
	@cd $(BARE) && docker compose $(COMPOSE_PROD) --env-file .env rm -f api worker 2>/dev/null || true
	@$(MAKE_CMD) bare-hosts || true
	@echo "[bare-compose] starting DEV stack (Air)…"
	@cd $(BARE) && docker compose $(COMPOSE_DEV) --env-file .env up -d
	@$(MAKE_CMD) bare-caddy-up CADDY_HTTPS_PORT=443
	@$(MAKE_CMD) bare-wait-api
	@echo "[bare-compose] ready (Air hot-reload):"
	@echo "  UI       https://gratiamesh.local/login"
	@echo "  Swagger  https://gratiamesh.local/docs"
	@echo "  Grafana  https://grafana.gratiamesh.local  (admin/admin) — Official dashboards"
	@echo "  Prom     http://127.0.0.1:9090"
	@echo "  Bifrost  https://bifrost.gratiamesh.local"
	@echo "  Tika     https://tika.gratiamesh.local"
	@echo "  logs     make bare-logs"

# Smoke / release-like: static api+worker images (needs docker-build).
bare-compose-prod: bare-env
	@chmod +x $(BARE)/scripts/run-processes.sh
	@echo "[bare-compose-prod] stopping host api/worker if any…"
	@$(BARE)/scripts/run-processes.sh stop || true
	@$(MAKE_CMD) bare-caddy-down || true
	@cd $(BARE) && docker compose $(COMPOSE_DEV) --env-file .env stop api worker 2>/dev/null || true
	@cd $(BARE) && docker compose $(COMPOSE_DEV) --env-file .env rm -f api worker 2>/dev/null || true
	@$(MAKE_CMD) bare-compose-build
	@$(MAKE_CMD) bare-hosts || true
	@echo "[bare-compose-prod] starting static images…"
	@cd $(BARE) && docker compose $(COMPOSE_PROD) --env-file .env up -d
	@$(MAKE_CMD) bare-caddy-up CADDY_HTTPS_PORT=443
	@$(MAKE_CMD) bare-wait-api
	@echo "[bare-compose-prod] ready (static images):"
	@echo "  UI       https://gratiamesh.local/login"
	@echo "  logs     make bare-logs"

bare-compose-down: bare-caddy-down
	@cd $(BARE) && docker compose $(COMPOSE_DEV) --env-file .env down --remove-orphans 2>/dev/null || true
	@cd $(BARE) && docker compose $(COMPOSE_PROD) --env-file .env down --remove-orphans 2>/dev/null || true
	@echo "[bare-compose] down (volumes kept)"

# P0 adoption: Docker-only try stack (no mkcert, no Tika). See scripts/try-gratia.sh
bare-try-up: bare-env
	@chmod +x $(ROOT)/scripts/try-gratia.sh
	@GRATIA_TRY_REPO_PATH=$(ROOT) $(ROOT)/scripts/try-gratia.sh up

bare-try-down:
	@chmod +x $(ROOT)/scripts/try-gratia.sh
	@GRATIA_TRY_REPO_PATH=$(ROOT) $(ROOT)/scripts/try-gratia.sh down

# Opt-in ai-memory sidecar (PLAN_AI_MEMORY §6.1). Does not wire agent tools.
memory-secrets: bare-env
	@chmod +x $(BARE)/scripts/memory-secrets.sh
	@$(BARE)/scripts/memory-secrets.sh

memory-up: memory-secrets
	@$(MAKE_CMD) bare-deps-up PROFILES=memory
	@$(MAKE_CMD) memory-status

memory-down:
	@cd $(BARE) && docker compose -f docker-compose.deps.yml --profile memory --env-file .env stop ai-memory 2>/dev/null || true
	@cd $(BARE) && docker compose -f docker-compose.deps.yml --profile memory --env-file .env rm -f ai-memory 2>/dev/null || true
	@echo "[memory] sidecar stopped (volume kept)"

memory-status:
	@docker exec gratiamesh-ai-memory ai-memory status 2>/dev/null || echo "[memory] container not running"
	@code=$$(curl -sS -o /dev/null -w "%{http_code}" -X POST http://127.0.0.1:49374/mcp -H "Content-Type: application/json" -d '{"jsonrpc":"2.0","id":"1","method":"initialize"}' 2>/dev/null || echo 000); \
	 echo "[memory] POST /mcp → HTTP $${code} (401 without Bearer is expected)"

memory-backup:
	@ts=$$(date -u +%Y%m%dT%H%M%SZ); \
	 docker exec gratiamesh-ai-memory ai-memory backup --to /data/backups/$${ts}.tar.gz; \
	 echo "[memory] backup inside volume: /data/backups/$${ts}.tar.gz"

memory-smoke: memory-secrets
	@chmod +x $(BARE)/scripts/memory-smoke.sh
	@GRATIA_AI_MEMORY_DOCKER_CONTAINER=gratiamesh-ai-memory $(BARE)/scripts/memory-smoke.sh

memory-product-happy-path:
	@chmod +x $(BARE)/scripts/memory-product-happy-path.sh
	@GRATIA_URL="$(GRATIA_URL)" $(BARE)/scripts/memory-product-happy-path.sh

memory-happy-path: memory-smoke memory-product-happy-path
	@echo "[memory-happy-path] sidecar + product API OK"

memory-ops-check:
	@chmod +x $(BARE)/scripts/memory-ops-check.sh
	@GRATIA_URL="$(GRATIA_URL)" $(BARE)/scripts/memory-ops-check.sh
