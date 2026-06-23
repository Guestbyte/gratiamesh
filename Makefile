.PHONY: help check-go dev dev-down dev-observability compose-config secrets-init seed dev-clean dev-reset test test-v test-db test-llmgateway test-race lint build docker-build docker-run-prod docker-smoke go-version go-update go-mod-tidy vet sqlc-generate postgres-clean run-binary docs ps trivy-fs trivy-container trivy-security frontend-install frontend-build frontend-sync frontend-embed test-e2e test-e2e-targeted test-all verify-release
.DEFAULT_GOAL := help

# =============================================================================
# GratiaMesh — Makefile
# =============================================================================
# Go monolítico + Bifrost + PostgreSQL 17 + Tika
# =============================================================================

# Directory where THIS Makefile lives (always correct regardless of CWD)
ROOT   := $(realpath $(dir $(lastword $(MAKEFILE_LIST))))
BACK   := $(ROOT)/gratia-backend
FRONT  := $(ROOT)/gratia-frontend
BIN    := $(ROOT)/bin
E2E_ARGS ?=

# Demo seed (fixtures/seed/*.json → API import)
SEED_FILE   ?= $(ROOT)/fixtures/seed/dev-baseline.json
GRATIA_URL  ?= http://localhost:8080

COMPOSE_FILE := $(ROOT)/docker-compose.yml
COMPOSE      := docker compose -f $(COMPOSE_FILE)

# Recursive targets: use system make. Cursor/IDE shells may set MAKE to a broken AppImage path.
MAKE_CMD := $(shell command -v gmake 2>/dev/null || command -v make 2>/dev/null || echo make)

# Trivy (Aqua Security): vuln/secret/misconfig — runs via Docker (no local install).
# Override: make trivy-fs TRIVY_IMAGE=aquasec/trivy:0.61.0
TRIVY_IMAGE ?= aquasec/trivy:latest
# Comma-separated: UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL (empty = all)
TRIVY_SEVERITY ?=

# Go 1.25 binary — portable: uses whatever 'go' is in PATH by default.
# Override if you have a toolchain installed elsewhere:
#   make GO=/custom/path/to/go build
GO     ?= go

# =============================================================================
# Go version check (runs on make help / before build)
# =============================================================================

.PHONY: check-go
check-go:
	@GO_VERSION=$$($(GO) version 2>/dev/null || echo "none") ; \
	if [ "$$GO_VERSION" = "none" ]; then \
		echo "ERROR: Go not found: $(GO)" ; \
		echo "  Install Go 1.25+, or override: make GO=/path/to/go <command>" ; \
		exit 1 ; \
	fi ; \
	GO_MINOR=$$(echo "$$GO_VERSION" | sed -E 's/.*go([0-9]+\.[0-9]+).*/\1/') ; \
	if ! echo "$$GO_MINOR" | grep -Eq '^1\.(2[5-9]|[3-9][0-9])$$'; then \
		echo "WARNING: Go $$GO_MINOR found. This project requires Go 1.25+" >&2 ; \
		echo "  Override: make GO=/path/to/go1.25 <command>" ; \
	fi ; \
	echo "Go: $$GO_VERSION (from: $(shell which $(GO)))"

# =============================================================================
# HELP
# =============================================================================

help: check-go
	@echo ""
	@echo "======================================================================="
	@echo "              GratiaMesh — Development Commands"
	@echo "======================================================================="
	@echo ""
	@echo "Directory : $(ROOT)"
	@echo "Go binary : $(GO)"
	@echo ""
	@echo "Development:"
	@echo "  make secrets-init      Create .secrets/*.txt from examples (required for compose)"
	@echo "  make dev               Start full stack via Docker Compose"
	@echo "  make dev-down          Stop all containers"
	@echo "  make frontend-build    Build Astro static site"
	@echo "  make frontend-embed    Build + sync dist to internal/static/web/dist (go:embed)"
	@echo "  make test-e2e          Playwright E2E (stack + embed required)"
	@echo "  make test-all          lint + Go tests + frontend-embed + E2E"
	@echo "  make verify-release    test-all + build + docker-build + docker-smoke"
	@echo "  make dev-observability Start with Jaeger (T17)"
	@echo "  make seed              Import demo LLMs + knowledge + agents (requires: make dev)"
	@echo "  make dev-clean         WIPE Postgres + SeaweedFS + MinIO volumes (DESTRUCTIVE)"
	@echo "  make dev-reset         dev-clean + dev + seed (fresh local install)"
	@echo "  make ps                Show running containers"
	@echo "  make compose-config    Validate docker-compose.yml"
	@echo ""
	@echo "Testing (requires PostgreSQL on localhost:5432):"
	@echo "  make test              Run ALL Go tests"
	@echo "  make test-v            Run ALL tests verbose"
	@echo "  make test-db           Database tests (internal/db)"
	@echo "  make test-llmgateway   LLM gateway tests (internal/llmgateway)"
	@echo "  make test-storage-int  SeaweedFS S3 integration (requires S3_ENDPOINT)"
	@echo "  make test-race         Tests with race detector"
	@echo ""
	@echo "Database:"
	@echo "  make psql              Open psql shell"
	@echo "  make sqlc-generate     Regenerate sqlc code"
	@echo "  make postgres-clean    WIPE PostgreSQL data (DESTRUCTIVE)"
	@echo "  (migrations run automatically on gratiamesh startup via goose)"
	@echo ""
	@echo "Build & Quality:"
	@echo "  make build             Compile binary -> bin/gratia"
	@echo "  make docker-build      Build Docker image gratiamesh:latest"
	@echo "  make docker-run-prod   Run gratiamesh:latest on :8081 (needs stack DB up)"
	@echo "  make docker-smoke      HTTP smoke checks on :8080 (dev or prod)"
	@echo "  make lint              go vet + staticcheck"
	@echo "  make vet               go vet only"
	@echo ""
	@echo "Security (Trivy via Docker):"
	@echo "  make trivy-fs          Scan gratia-backend tree (vuln, secret, misconfig)"
	@echo "  make trivy-container   Scan image gratiamesh:latest (needs: make docker-build)"
	@echo "  make trivy-security    Run trivy-fs + trivy-container"
	@echo "  Optional: TRIVY_SEVERITY=HIGH,CRITICAL  (default: all severities)"
	@echo ""
	@echo "Go Toolchain:"
	@echo "  make go-version        Show Go version"
	@echo "  make go-update         Install Go 1.25 system-wide (sudo)"
	@echo "  make go-mod-tidy       Run go mod tidy"
	@echo ""
	@echo "One-shot:"
	@echo "  make run-binary        Build + run binary (no Docker)"
	@echo "  make docs              Show README"
	@echo ""
	@echo "Examples:"
	@echo "  make dev test-v              # Stack + all tests"
	@echo "  make build \u0026\u0026 $(BIN)/gratia   # Build and run"
	@echo "  make test-db test-llmgateway  # Specific suites"
	@echo ""

# =============================================================================
# DEVELOPMENT
# =============================================================================

secrets-init:
	@mkdir -p $(ROOT)/.secrets
	@if [ ! -f $(ROOT)/.secrets/db_password.txt ]; then \
		cp $(ROOT)/.secrets/db_password.txt.example $(ROOT)/.secrets/db_password.txt; \
		echo "[secrets-init] Created .secrets/db_password.txt"; \
	else \
		echo "[secrets-init] .secrets/db_password.txt already exists"; \
	fi
	@if [ ! -f $(ROOT)/.secrets/bifrost_db_password.txt ]; then \
		cp $(ROOT)/.secrets/bifrost_db_password.txt.example $(ROOT)/.secrets/bifrost_db_password.txt; \
		echo "[secrets-init] Created .secrets/bifrost_db_password.txt"; \
	else \
		echo "[secrets-init] .secrets/bifrost_db_password.txt already exists"; \
	fi

dev: secrets-init
	@echo "[dev] Starting GratiaMesh from $(ROOT)..."
	$(COMPOSE) up -d --build
	@echo "[dev] Waiting for seaweedfs (master + S3)..."
	@i=0; while [ $$i -lt 40 ]; do \
		wget -qO- http://127.0.0.1:9333/cluster/status 2>/dev/null | grep -q IsLeader && nc -z 127.0.0.1 8333 2>/dev/null && break; \
		sleep 3; i=$$((i+1)); \
	done; \
	if ! wget -qO- http://127.0.0.1:9333/cluster/status 2>/dev/null | grep -q IsLeader; then \
		echo "[dev] FAIL: seaweedfs not ready (master :9333 / S3 :8333)"; \
		$(COMPOSE) logs seaweedfs --tail 40; exit 1; \
	fi
	@echo "[dev] Waiting for bifrost..."
	@i=0; while [ $$i -lt 40 ]; do \
		curl -sf http://localhost:8082/v1/models >/dev/null 2>&1 && break; \
		sleep 3; i=$$((i+1)); \
	done; \
	if ! curl -sf http://localhost:8082/v1/models >/dev/null 2>&1; then \
		echo "[dev] FAIL: bifrost not healthy on :8082"; \
		$(COMPOSE) logs bifrost --tail 40; exit 1; \
	fi
	@echo "[dev] Waiting for gratiamesh (air first build + migrations)..."
	@i=0; while [ $$i -lt 60 ]; do \
		curl -sf http://localhost:8080/health >/dev/null 2>&1 && break; \
		sleep 3; i=$$((i+1)); \
	done; \
	if ! curl -sf http://localhost:8080/health >/dev/null 2>&1; then \
		echo "[dev] FAIL: gratiamesh not healthy after 180s"; \
		$(COMPOSE) logs gratiamesh --tail 40; exit 1; \
	fi
	@$(COMPOSE) up -d gratia-frontend
	@echo "[dev] Stack running:"
	@echo "  API (embed) : http://localhost:8080"
	@echo "  UI (HMR)    : http://localhost:4321"
	@echo "  Bifrost     : http://localhost:8082"
	@echo "  Postgres    : localhost:5432"
	@echo "  Tika        : http://localhost:9998"
	@echo "  SeaweedFS   : http://localhost:8333 (S3 API, platform storage)"
	@echo "  MinIO (ext) : http://localhost:9000 (S3 API) · console http://localhost:9001"

dev-down:
	@echo "[dev-down] Stopping stack..."
	$(COMPOSE) down

seed:
	@echo "[seed] Importing $(SEED_FILE) → $(GRATIA_URL)"
	@bash $(ROOT)/scripts/seed-import.sh "$(SEED_FILE)" "$(GRATIA_URL)"

dev-clean:
	@echo "[dev-clean] WARNING: Deletes ALL local data (Postgres, SeaweedFS S3, MinIO)."
	@echo "[dev-clean] LLM keys in DB, knowledge files, agents, users (except migrations on next dev)."
	@read -p "Type 'yes' to confirm: " confirm && [ "$${confirm}" = "yes" ] || exit 1
	$(MAKE_CMD) dev-down
	@echo "[dev-clean] Removing volume data (docker-created files may need root)..."
	@docker run --rm -v "$(ROOT)/.docker-volumes:/data" alpine \
		sh -c 'rm -rf /data/pgdata /data/seaweedfs /data/minio' \
		|| rm -rf "$(ROOT)/.docker-volumes/pgdata" "$(ROOT)/.docker-volumes/seaweedfs" "$(ROOT)/.docker-volumes/minio"
	@echo "[dev-clean] Volumes removed. Run 'make dev' then 'make seed'."

dev-reset:
	@$(MAKE_CMD) dev-clean
	@$(MAKE_CMD) dev
	@$(MAKE_CMD) seed

dev-observability:
	@echo "[dev-observability] Starting with Jaeger..."
	docker compose -f $(COMPOSE_FILE) --profile observability up -d --build
	@echo "[dev-observability] Jaeger UI: http://localhost:16686"

ps:
	@$(COMPOSE) ps

compose-config:
	@echo "[compose-config] Validating $(COMPOSE_FILE)..."
	$(COMPOSE) config -q
	@echo "[compose-config] Valid OK"

# =============================================================================
# TESTING (requires PostgreSQL running on localhost:5432)
# =============================================================================

test:
	@echo "[test] Running all Go tests..."
	cd $(BACK) \u0026\u0026 $(GO) test -count=1 ./...
	@echo "[test] All tests passed"

test-storage-int:
	@echo "[test-storage-int] SeaweedFS integration (S3_ENDPOINT=http://127.0.0.1:8333)"
	cd $(BACK) && $(GO) test -tags=integration -count=1 ./internal/storage/... -run TestS3Seaweed

test-v:
	@echo "[test-v] Running all tests verbose..."
	cd $(BACK) \u0026\u0026 $(GO) test -count=1 -v ./...

test-db:
	@echo "[test-db] Running database tests..."
	cd $(BACK) \u0026\u0026 $(GO) test -count=1 -v ./internal/db/...

test-llmgateway:
	@echo "[test-llmgateway] Running LLM gateway tests..."
	cd $(BACK) \u0026\u0026 $(GO) test -count=1 -v ./internal/llmgateway/...

test-race:
	@echo "[test-race] Running tests with race detector..."
	cd $(BACK) \u0026\u0026 $(GO) test -race -count=1 ./...

# =============================================================================
# DATABASE
# =============================================================================

psql:
	@echo "[psql] Connecting to gratia database..."
	PGPASSWORD=gratia psql -h localhost -U gratia -d gratia

sqlc-generate:
	@echo "[sqlc-generate] Regenerating sqlc code..."
	cd $(BACK) \u0026\u0026 find internal/db -maxdepth 1 -name '*.sql.go' -delete \u0026\u0026 find internal/db -maxdepth 1 -name 'db.go' -delete \u0026\u0026 find internal/db -maxdepth 1 -name 'models.go' -delete \u0026\u0026 find internal/db -maxdepth 1 -name 'querier.go' -delete \u0026\u0026 sqlc generate
	@echo "[sqlc-generate] Done. Verify $(BACK)/internal/db/"

postgres-clean:
	@echo "[postgres-clean] WARNING: This will DELETE all PostgreSQL data!"
	@read -p "Type 'yes' to confirm: " confirm \u0026\u0026 [ "$${confirm}" = "yes" ] || exit 1
	$(MAKE_CMD) dev-down
	rm -rf "$(ROOT)/.docker-volumes/pgdata"
	@echo "[postgres-clean] Data wiped. Run 'make dev' to recreate."

# =============================================================================
# BUILD \u0026 QUALITY
# =============================================================================

frontend-install:
	cd $(FRONT) \u0026\u0026 npm install

frontend-build:
	@echo "[frontend-build] Building Astro..."
	cd $(FRONT) \u0026\u0026 npm run build

EMBED_DIST := $(BACK)/internal/static/web/dist

frontend-sync:
	@echo "[frontend-sync] Syncing dist → $(EMBED_DIST)/"
	@mkdir -p $(EMBED_DIST)
	rsync -a --delete $(FRONT)/dist/ $(EMBED_DIST)/

frontend-embed: frontend-build frontend-sync
	@touch $(BACK)/internal/static/embed.go
	@echo "[frontend-embed] Triggering gratiamesh rebuild (go:embed picks up web/dist)..."
	@docker compose -f $(ROOT)/docker-compose.yml exec -T gratiamesh touch internal/static/embed.go 2>/dev/null || true
	@sleep 10

test-e2e: frontend-embed
	@echo "[test-e2e] Waiting for gratiamesh after embed rebuild..."
	@sleep 3
	cd $(FRONT) \u0026\u0026 npx playwright test $(E2E_ARGS)

test-e2e-targeted:
	$(MAKE_CMD) test-e2e E2E_ARGS="$(E2E_ARGS)"

test-all: lint test frontend-embed test-e2e
	@echo "[test-all] Backend + frontend E2E OK"

verify-release: test-all build docker-build docker-smoke
	@echo "[verify-release] Release path OK"

build: frontend-embed
	@echo "[build] Building gratia binary..."
	@mkdir -p $(BIN)
	cd $(BACK) \u0026\u0026 $(GO) build -o $(BIN)/gratia .
	@echo "[build] Binary ready: $(BIN)/gratia"
	@ls -lh $(BIN)/gratia

docker-build:
	@echo "[docker-build] Building production image (Astro + Go monolith)..."
	docker build -f $(ROOT)/Dockerfile -t gratiamesh:latest $(ROOT)
	@echo "[docker-build] Image gratiamesh:latest ready"
	@docker images gratiamesh:latest --format "table {{.Repository}}\t{{.Tag}}\t{{.Size}}"

# Production image smoke on :8081 (gratia-db must be reachable on compose network).
DOCKER_PROD_NAME ?= gratiamesh-prod-test
DOCKER_PROD_PORT ?= 8081
DOCKER_NETWORK   ?= $(shell docker compose -f $(ROOT)/docker-compose.yml ps -q gratia-db 2>/dev/null | xargs -r docker inspect -f '{{range $$k, $$v := .NetworkSettings.Networks}}{{$$k}}{{end}}' 2>/dev/null | head -1)

docker-run-prod: docker-build
	@echo "[docker-run-prod] Starting $(DOCKER_PROD_NAME) on port $(DOCKER_PROD_PORT)..."
	@docker rm -f $(DOCKER_PROD_NAME) 2>/dev/null || true
	@if [ -z "$(DOCKER_NETWORK)" ]; then \
		echo "[docker-run-prod] FAIL: start DB first (make dev)"; exit 1; \
	fi
	@docker run -d --name $(DOCKER_PROD_NAME) \
		--network $(DOCKER_NETWORK) \
		-p $(DOCKER_PROD_PORT):8080 \
		-e DATABASE_URL="postgres://gratia:gratia@gratia-db:5432/gratia?sslmode=disable&search_path=gratia,public" \
		-e JWT_SECRET="gratia-jwt-secret-change-me-in-production" \
		gratiamesh:latest
	@echo "[docker-run-prod] Waiting for /health on :$(DOCKER_PROD_PORT)..."
	@timeout 90 sh -c 'until curl -sf http://localhost:$(DOCKER_PROD_PORT)/health >/dev/null 2>&1; do sleep 2; done' \
		|| (docker logs $(DOCKER_PROD_NAME) --tail 30; docker rm -f $(DOCKER_PROD_NAME); exit 1)
	@curl -sf http://localhost:$(DOCKER_PROD_PORT)/health
	@echo ""
	@echo "[docker-run-prod] OK — http://localhost:$(DOCKER_PROD_PORT)"

docker-run-prod-down:
	@docker rm -f $(DOCKER_PROD_NAME) 2>/dev/null || true

docker-smoke:
	@echo "[docker-smoke] HTTP checks against running stack..."
	@curl -sf http://localhost:8080/health | grep -q . || (echo "FAIL: /health" \u0026\u0026 exit 1)
	@curl -sf http://localhost:8080/api/v1/ready | grep -q . || (echo "FAIL: /ready" \u0026\u0026 exit 1)
	@curl -sfL -o /dev/null -w "%{http_code}" http://localhost:8080/login/ | grep -qE '200|301' || (echo "FAIL: /login" && exit 1)
	@curl -sf http://localhost:8080/ | grep -q GratiaMesh || (echo "FAIL: / dashboard HTML" \u0026\u0026 exit 1)
	@echo "[docker-smoke] OK"

lint: vet
	@echo "[lint] Running staticcheck..."
	@which staticcheck \u003e /dev/null 2\u003e\u00261 \
		\u0026\u0026 (cd $(BACK) \u0026\u0026 staticcheck ./...) \
		|| echo "[lint] staticcheck not installed. Run: go install honnef.co/go/tools/cmd/staticcheck@latest"

vet:
	@echo "[vet] Running go vet..."
	cd $(BACK) \u0026\u0026 $(GO) vet ./...

# =============================================================================
# SECURITY — Trivy (filesystem + container image)
# =============================================================================

# Shared docker args: optional severity gate for CI (e.g. TRIVY_SEVERITY=HIGH,CRITICAL)
TRIVY_SEVERITY_ARG := $(if $(strip $(TRIVY_SEVERITY)),--severity $(TRIVY_SEVERITY),)

trivy-fs:
	@echo "[trivy-fs] Scanning $(BACK) (Trivy image: $(TRIVY_IMAGE))..."
	docker pull -q $(TRIVY_IMAGE)
	docker run --rm \
		-v $(BACK):/src:ro \
		-w /src \
		$(TRIVY_IMAGE) fs $(TRIVY_SEVERITY_ARG) \
		--scanners vuln,secret,misconfig \
		--exit-code 0 \
		.
	@echo "[trivy-fs] Done."

trivy-container:
	@echo "[trivy-container] Scanning Docker image gratiamesh:latest (Trivy: $(TRIVY_IMAGE))..."
	@echo "  Build image first if missing: make docker-build"
	docker pull -q $(TRIVY_IMAGE)
	docker run --rm \
		-v /var/run/docker.sock:/var/run/docker.sock \
		$(TRIVY_IMAGE) image $(TRIVY_SEVERITY_ARG) \
		--scanners vuln,secret,misconfig \
		--exit-code 0 \
		gratiamesh:latest
	@echo "[trivy-container] Done."

trivy-security: trivy-fs trivy-container
	@echo "[trivy-security] Filesystem + container scans finished."

# =============================================================================
# GO TOOLCHAIN
# =============================================================================

go-version:
	@echo "Project Go: $$($(GO) version)"
	@echo "System Go:  $$(go version 2\u003e/dev/null || echo 'not in PATH')"

go-update:
	@echo "[go-update] Updating Go to 1.25..."
	@echo "Downloading go1.25.10..."
	@wget -q --show-progress -O /tmp/go1.25.10.tar.gz \
		https://go.dev/dl/go1.25.10.linux-amd64.tar.gz
	@echo "Installing to /usr/local/go (requires sudo)..."
	@if [ "$$(id -u)" != "0" ]; then \
		sudo rm -rf /usr/local/go \u0026\u0026 \
		sudo tar -C /usr/local -xzf /tmp/go1.25.10.tar.gz; \
	else \
		rm -rf /usr/local/go \u0026\u0026 \
		tar -C /usr/local -xzf /tmp/go1.25.10.tar.gz; \
	fi
	@echo "[go-update] Installed: $$(/usr/local/go/bin/go version)"
	@echo "Add to your shell profile: export PATH=/usr/local/go/bin:$$$$$$PATH"

go-mod-tidy:
	cd $(BACK) \u0026\u0026 $(GO) mod tidy

# =============================================================================
# ONE-SHOT
# =============================================================================

run-binary: build
	@echo "[run-binary] Starting $(BIN)/gratia..."
	$(BIN)/gratia

docs:
	@less $(ROOT)/README.md

# =============================================================================
# CLI (gratiamesh-cli)
# =============================================================================

CLI_DIR := $(ROOT)/gratiamesh-cli
CLI_BIN := $(BIN)/gratiamesh-cli

build-cli:
	@echo "[build-cli] Building gratiamesh CLI..."
	cd $(CLI_DIR) \u0026\u0026 $(GO) build -o $(CLI_BIN) .
	@echo "[build-cli] CLI ready: $(CLI_BIN)"

install-cli: build-cli
	@echo "[install-cli] Installing to /usr/local/bin/gratiamesh..."
	install $(CLI_BIN) /usr/local/bin/gratiamesh
	@echo "[install-cli] Installed. Run 'gratiamesh --help'"

test-cli:
	@echo "[test-cli] Running CLI tests..."
	cd $(CLI_DIR) \u0026\u0026 $(GO) test -count=1 ./...
	@echo "[test-cli] CLI tests OK"

clean-cli:
	rm -f $(CLI_BIN)
	@echo "[clean-cli] CLI binary removed"
