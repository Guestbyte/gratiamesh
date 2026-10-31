.PHONY: help check-go dev dev-down seed logs logs-dev mcp-go-image docker-build-mcp-go dev-clean dev-reset observability-up observability-down observability-sync-dashboards test test-v test-db test-llmgateway test-race fuzz lint build docker-build docker-smoke go-version go-update go-mod-tidy vet sqlc-generate postgres-clean run-binary docs trivy-fs trivy-container trivy-security frontend-install frontend-build frontend-sync frontend-embed test-e2e test-e2e-targeted test-e2e-bare test-e2e-vps vps-sync vps-deploy vps-compose-deploy test-all verify-release build-binaries build-binaries-api build-binaries-worker clean-cli install-cli test-cli clean-cli bare-dev bare-down bare-restore bare-logs bare-compose-up bare-compose-prod bare-compose-down bare-migrate-export compose-up compose-up-all compose-down
.DEFAULT_GOAL := help

# =============================================================================
# GratiaMesh — Makefile
# =============================================================================
# Go monolítico + Bifrost + PostgreSQL 18 + Tika
# =============================================================================

# Directory where THIS Makefile lives (always correct regardless of CWD)
ROOT   := $(realpath $(dir $(lastword $(MAKEFILE_LIST))))
BACK   := $(ROOT)/gratia-backend
FRONT  := $(ROOT)/gratia-frontend
BIN    := $(ROOT)/bin
E2E_ARGS ?=

# Demo seed (fixtures/seed/*.json → API import)
SEED_FILE   ?= $(ROOT)/fixtures/seed/dev-baseline.json
GRATIA_URL  ?= https://gratiamesh.local
K3S_DEV     := $(ROOT)/deploy/k3s-dev
BARE_DEV    := $(ROOT)/deploy/bare
KUBECONFIG  ?= $(HOME)/.kube/config

# Recursive targets: use system make. Cursor/IDE shells may set MAKE to a broken AppImage path.
MAKE_CMD := $(shell command -v gmake 2>/dev/null || command -v make 2>/dev/null || echo make)

# Trivy (Aqua Security): vuln/secret/misconfig — runs via Docker (no local install).
# Override: make trivy-fs TRIVY_IMAGE=aquasec/trivy:0.61.0
TRIVY_IMAGE ?= aquasec/trivy:latest
# Comma-separated: UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL (empty = all)
TRIVY_SEVERITY ?=

# Go 1.26 binary — portable: uses whatever 'go' is in PATH by default.
# Override if you have a toolchain installed elsewhere:
#   make GO=/custom/path/to/go build
GO     ?= go
FUZZTIME ?= 3s

# =============================================================================
# Go version check (runs on make help / before build)
# =============================================================================

.PHONY: check-go
check-go:
	@GO_VERSION=$$($(GO) version 2>/dev/null || echo "none") ; \
	if [ "$$GO_VERSION" = "none" ]; then \
		echo "ERROR: Go not found: $(GO)" ; \
		echo "  Install Go 1.26+, or override: make GO=/path/to/go <command>" ; \
		exit 1 ; \
	fi ; \
	GO_MINOR=$$(echo "$$GO_VERSION" | sed -E 's/.*go([0-9]+\.[0-9]+).*/\1/') ; \
	if ! echo "$$GO_MINOR" | grep -Eq '^1\.(2[6-9]|[3-9][0-9])$$'; then \
		echo "WARNING: Go $$GO_MINOR found. This project requires Go 1.26+" >&2 ; \
		echo "  Override: make GO=/path/to/go1.26 <command>" ; \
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
	@echo "Development (k3s-dev):"
	@echo "  make dev               Deploy/upgrade k3s chart (air hot reload)"
	@echo "  make dev-down          Uninstall chart + namespace"
	@echo "  make seed              Import demo LLMs + knowledge + agents"
	@echo "  make sync-platform-assistant-catalog  Refresh boot catalog from seed (gm_* + gratia-assistant)"
	@echo "  make mcp-go-image      Local only: rebuild+import Go MCP runner into k3s"
	@echo "  make logs              Follow merged logs (all pods in ns gratiamesh)"
	@echo "  make dev-clean         WIPE k3s PVCs (DESTRUCTIVE)"
	@echo "  make dev-reset         dev-clean + dev + seed (DESTRUCTIVE)"
	@echo ""
	@echo "Development (bare / compose — recommended for local UI):"
	@echo "  make bare-compose-up   DEV Compose: Air + bind-mount + deps + Caddy"
	@echo "  make bare-compose-prod Smoke: static api/worker images + deps"
	@echo "  make bare-compose-down Stop Compose (+ Caddy)"
	@echo "  make bare-logs         Follow api/worker (compose or host logs)"
	@echo "  make bare-dev          Fallback: deps Docker + api/worker on host"
	@echo "  make bare-down         Stop bare host processes + caddy + deps"
	@echo "  make bare-restore      Restore .bare-migrate SQL into bare postgres"
	@echo "  make bare-migrate-export  Snapshot k3s PG + config-bundle → .bare-migrate/"
	@echo "  make compose-up        Docker Compose stack (local HTTP :8080)"
	@echo "  make compose-up-all    Same stack, one container for api+worker (volumes kept)"
	@echo "  make memory-up         Opt-in: ai-memory sidecar (compose profile memory)"
	@echo "  make compose-down      Stop Compose stack (volumes kept)"
	@echo "  make test-e2e-bare     Playwright against http://127.0.0.1:8080 (no k3s pf)"
	@echo "  make vps-sync          Rsync repo → OVH test VPS (.secrets/vps-ovh-test.env)"
	@echo "  make vps-deploy        vps-sync + build + bare-host-restart on VPS"
	@echo "  make vps-compose-deploy  vps-sync + Docker images + gratiamesh-compose up (public VPS)"
	@echo "  make test-e2e-vps      Playwright against GRATIA_PUBLIC_URL (default OVH host)"
	@echo "  make functional-vps    API functional smoke (agents + provider) on GRATIA_PUBLIC_URL"
	@echo "  Docs: deploy/bare/README.md"
	@echo "  cd deploy/k3s-dev && make help   More k3s targets (logs, port-forward, …)"
	@echo "  cd deploy/k3s-dev && make prod   Local prod-like ns (not real CI/CD prod)"
	@echo ""
	@echo "Frontend & E2E:"
	@echo "  make frontend-embed    Build Astro + sync to go:embed (+ air rebuild k3s/compose)"
	@echo "  make observability-up  Enable Prometheus+Grafana (k3s-dev)"
	@echo "  make observability-down Disable observability stack"
	@echo "  make observability-sync-dashboards  Regen Official Grafana JSON + sync to Helm files"
	@echo "  make observability-grafana-reset-password  Sync Helm admin password into Grafana"
	@echo "  make test-e2e          Playwright (k3s port-forward :8080)"
	@echo "  make test-all          lint + Go tests + frontend-embed + E2E"
	@echo "  make verify-release    test-all + build + docker-build + docker-smoke"
	@echo ""
	@echo "Testing (PostgreSQL on localhost:5432 — use: cd deploy/k3s-dev && make port-forward-postgres):"
	@echo "  make test              Run ALL Go tests"
	@echo "  make test-v            Run ALL tests verbose"
	@echo "  make test-db           Database tests (internal/db)"
	@echo "  make test-llmgateway   LLM gateway tests (internal/llmgateway)"
	@echo "  make test-storage-int  SeaweedFS S3 integration (requires S3_ENDPOINT)"
	@echo "  make test-race         Tests with race detector"
	@echo "  make fuzz              Deterministic properties + bounded Go fuzz campaigns"
	@echo ""
	@echo "Database:"
	@echo "  make psql              Open psql shell"
	@echo "  make sqlc-generate     Regenerate sqlc code"
	@echo "  make postgres-clean    WIPE PostgreSQL data (DESTRUCTIVE)"
	@echo "  (migrations run automatically on gratiamesh startup via goose)"
	@echo ""
	@echo "Build & Quality:"
	@echo "  make build             Compile binary -> bin/gratia"
	@echo "  make docker-build      Build images api + worker + mcp-go"
	@echo "  make docker-smoke      HTTP smoke checks (set GRATIA_URL)"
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
	@echo "  make go-update         Install Go 1.26.10 system-wide (sudo)"
	@echo "  make go-mod-tidy       Run go mod tidy"
	@echo ""
	@echo "One-shot:"
	@echo "  make run-binary        Build + run binary (no Docker)"
	@echo "  make docs              Show README"
	@echo ""
	@echo "Examples:"
	@echo "  make dev && make seed"
	@echo "  make build && $(BIN)/gratia"
	@echo ""

# =============================================================================
# DEVELOPMENT (k3s-dev)
# =============================================================================

dev:
	$(MAKE_CMD) -C $(K3S_DEV) dev

dev-down:
	$(MAKE_CMD) -C $(K3S_DEV) dev-down

seed:
	@echo "[seed] Importing $(SEED_FILE) → $(GRATIA_URL)"
	@bash $(ROOT)/scripts/seed-import.sh "$(SEED_FILE)" "$(GRATIA_URL)"

.PHONY: sync-platform-assistant-catalog
sync-platform-assistant-catalog: ## Sync embedded platformassist catalog from seed
	@bash $(ROOT)/scripts/sync-platform-assistant-catalog.sh "$(SEED_FILE)"

.PHONY: observability-up observability-down observability-sync-dashboards observability-grafana-reset-password

observability-up: observability-sync-dashboards
	$(MAKE_CMD) -C $(K3S_DEV) observability-up

observability-down:
	$(MAKE_CMD) -C $(K3S_DEV) observability-down

observability-grafana-reset-password: ## Sync Helm Secret admin password into Grafana DB (cli + restart)
	$(MAKE_CMD) -C $(K3S_DEV) observability-grafana-reset-password

.PHONY: observability-sync-dashboards
observability-sync-dashboards: ## Regenerate Official Grafana dashboards and sync into Helm chart files
	@export PATH="$$HOME/.nvm/versions/node/v22.12.0/bin:$$PATH"; \
	  node $(ROOT)/deploy/observability/scripts/gen-official-dashboards.mjs
	@mkdir -p $(ROOT)/deploy/k3s-dev/helm/gratiamesh/files/observability/dashboards
	@cp $(ROOT)/deploy/observability/dashboards/overview.json \
	    $(ROOT)/deploy/observability/dashboards/ciso.json \
	    $(ROOT)/deploy/observability/dashboards/finops.json \
	    $(ROOT)/deploy/observability/dashboards/education.json \
	    $(ROOT)/deploy/observability/dashboards/data-engineer.json \
	    $(ROOT)/deploy/observability/dashboards/agent.json \
	    $(ROOT)/deploy/k3s-dev/helm/gratiamesh/files/observability/dashboards/
	@echo "[observability-sync-dashboards] synced overview/ciso/finops/education/data-engineer/agent → helm files"
	@for f in overview ciso finops education data-engineer agent; do \
	  if ! cmp -s "$(ROOT)/deploy/observability/dashboards/$$f.json" \
	              "$(ROOT)/deploy/k3s-dev/helm/gratiamesh/files/observability/dashboards/$$f.json"; then \
	    echo "ERROR: helm copy mismatch for $$f.json" >&2; exit 1; \
	  fi; \
	done

logs logs-dev:
	$(MAKE_CMD) -C $(K3S_DEV) logs

dev-clean:
	@echo "[dev-clean] WARNING: Deletes k3s namespace gratiamesh and PVCs."
	@read -p "Type 'yes' to confirm: " confirm && [ "$${confirm}" = "yes" ] || exit 1
	$(MAKE_CMD) -C $(K3S_DEV) dev-clean

dev-reset:
	@$(MAKE_CMD) dev-clean
	@$(MAKE_CMD) dev
	@$(MAKE_CMD) seed

# =============================================================================
# BARE / COMPOSE LOCAL (api+worker host or containers; deps in Docker)
# =============================================================================

bare-dev bare-down bare-restore bare-logs bare-compose-up bare-compose-prod bare-compose-down bare-migrate-export bare-host-up bare-host-restart bare-host-down bare-try-up bare-try-down memory-secrets memory-up memory-down memory-status memory-backup memory-smoke memory-product-happy-path memory-happy-path memory-ops-check:
	$(MAKE_CMD) -C $(BARE_DEV) $@

memory-happy-path-vps:
	@chmod +x $(ROOT)/deploy/bare/scripts/memory-product-happy-path.sh
	@curl -fsSk --retry 10 --retry-delay 2 "$(GRATIA_PUBLIC_URL)/health" >/dev/null
	@GRATIA_URL="$(GRATIA_PUBLIC_URL)" $(ROOT)/deploy/bare/scripts/memory-product-happy-path.sh

compose-up:
	@chmod +x $(ROOT)/scripts/install-compose.sh
	@GRATIA_COMPOSE_DIR=$(ROOT)/deploy/compose $(ROOT)/scripts/install-compose.sh up

compose-up-all: ## One container: worker image as api + job runner (keeps postgres/seaweed volumes)
	@chmod +x $(ROOT)/deploy/compose/gratia-all.sh
	docker compose -f $(ROOT)/deploy/compose/docker-compose.yml -f $(ROOT)/deploy/compose/docker-compose.all.yml --profile memory --profile public up -d --scale worker=0

compose-down:
	@chmod +x $(ROOT)/scripts/install-compose.sh
	@GRATIA_COMPOSE_DIR=$(ROOT)/deploy/compose $(ROOT)/scripts/install-compose.sh down

test-e2e-bare: frontend-embed
	@echo "[test-e2e-bare] Playwright → http://127.0.0.1:8080 (bare api must be up)"
	@curl -fsS --retry 30 --retry-delay 2 --retry-connrefused http://127.0.0.1:8080/health >/dev/null
	@cd $(FRONT) && PLAYWRIGHT_BASE_URL=http://127.0.0.1:8080 npx playwright test $(E2E_ARGS)

GRATIA_PUBLIC_URL ?= https://gratiamesh.com
vps-sync:
	@chmod +x $(ROOT)/scripts/vps-sync.sh
	@$(ROOT)/scripts/vps-sync.sh

vps-deploy:
	@chmod +x $(ROOT)/scripts/vps-sync.sh $(ROOT)/scripts/vps-deploy.sh
	@$(ROOT)/scripts/vps-deploy.sh

vps-compose-deploy:
	@chmod +x $(ROOT)/scripts/vps-sync.sh $(ROOT)/scripts/vps-compose-deploy.sh
	@$(ROOT)/scripts/vps-compose-deploy.sh

test-e2e-vps: frontend-install
	@echo "[test-e2e-vps] Playwright → $(GRATIA_PUBLIC_URL)"
	@curl -fsSk --retry 15 --retry-delay 3 "$(GRATIA_PUBLIC_URL)/health" >/dev/null
	@mkdir -p $(FRONT)/e2e/.auth
	@cd $(FRONT) && PLAYWRIGHT_BASE_URL="$(GRATIA_PUBLIC_URL)" npx playwright test $(E2E_ARGS)

functional-vps: ## API smoke (agents, models, datasources) on GRATIA_PUBLIC_URL (override GRATIA_URL)
	@chmod +x $(ROOT)/scripts/vps-functional-round.sh
	@GRATIA_URL="$${GRATIA_URL:-$(GRATIA_PUBLIC_URL)}" $(ROOT)/scripts/vps-functional-round.sh

# =============================================================================
# TESTING (requires PostgreSQL running on localhost:5432)
# =============================================================================

test:
	@echo "[test] Running all Go tests..."
	cd $(BACK) && $(GO) test -count=1 ./...
	@echo "[test] All tests passed"

test-storage-int:
	@echo "[test-storage-int] SeaweedFS integration (S3_ENDPOINT=http://127.0.0.1:8333)"
	cd $(BACK) && $(GO) test -tags=integration -count=1 ./internal/storage/... -run TestS3Seaweed

test-v:
	@echo "[test-v] Running all tests verbose..."
	cd $(BACK) && $(GO) test -count=1 -v ./...

test-db:
	@echo "[test-db] Running database tests..."
	cd $(BACK) && $(GO) test -count=1 -v ./internal/db/...

test-llmgateway:
	@echo "[test-llmgateway] Running LLM gateway tests..."
	cd $(BACK) && $(GO) test -count=1 -v ./internal/llmgateway/...

test-race:
	@echo "[test-race] Running tests with race detector..."
	cd $(BACK) && $(GO) test -race -count=1 ./...

# Deterministic property checks plus bounded Go fuzz campaigns for protocol, MIME/Tika, and jobs.
fuzz:
	@echo "[fuzz] Running deterministic property checks and Go fuzz campaigns ($(FUZZTIME) each)..."
	cd $(BACK) && $(GO) test -count=1 -run '^TestProperty' ./internal/chatprotocol && \
		$(GO) test -count=1 -run '^TestProperty' ./internal/extraction && \
		$(GO) test -count=1 -run '^TestProperty' ./internal/jobs && \
		$(GO) test -run '^$$' -fuzz '^FuzzSanitizeOpenAIAgentMessages$$' -fuzztime=$(FUZZTIME) ./internal/chatprotocol && \
		$(GO) test -run '^$$' -fuzz '^FuzzTextExtractorValidUTF8$$' -fuzztime=$(FUZZTIME) ./internal/extraction && \
		$(GO) test -run '^$$' -fuzz '^FuzzTikaExtractResponse$$' -fuzztime=$(FUZZTIME) ./internal/extraction && \
		$(GO) test -run '^$$' -fuzz '^FuzzDefaultPriority$$' -fuzztime=$(FUZZTIME) ./internal/jobs

# =============================================================================
# DATABASE
# =============================================================================

psql:
	@echo "[psql] Connecting (requires: cd deploy/k3s-dev && make port-forward-postgres)..."
	PGPASSWORD=gratiamesh psql -h localhost -U gratiamesh -d gratiamesh

sqlc-generate:
	@echo "[sqlc-generate] Regenerating sqlc code..."
	cd $(BACK) && find internal/db -maxdepth 1 -name '*.sql.go' -delete && find internal/db -maxdepth 1 -name 'db.go' -delete && find internal/db -maxdepth 1 -name 'models.go' -delete && find internal/db -maxdepth 1 -name 'querier.go' -delete && sqlc generate
	@echo "[sqlc-generate] Done. Verify $(BACK)/internal/db/"

postgres-clean:
	@echo "[postgres-clean] Este target no existe en bare/compose. Para resetear la BD:"
	@echo "  - k3s-dev:  make dev-clean (borra PVCs y namespace gratiamesh)"
	@echo "  - bare:     make bare-compose-down && docker volume rm gratiamesh-bare_bare_pgdata"
	@exit 1

# =============================================================================
# BUILD \u0026 QUALITY
# =============================================================================

frontend-install:
	cd $(FRONT) && npm install

frontend-build:
	@echo "[frontend-build] Building Astro..."
	cd $(FRONT) && npm run build

EMBED_DIST := $(BACK)/internal/static/web/dist

frontend-sync:
	@echo "[frontend-sync] Syncing dist → $(EMBED_DIST)/"
	@mkdir -p $(EMBED_DIST)
	rsync -a --delete $(FRONT)/dist/ $(EMBED_DIST)/

frontend-embed: frontend-build frontend-sync
	@touch $(BACK)/internal/static/embed.go
	@echo "[frontend-embed] Triggering air rebuild (k3s and/or bare compose)…"
	@KUBECONFIG=$(KUBECONFIG) kubectl exec -n gratiamesh deploy/gratiamesh-dev-api -- touch /app/internal/static/embed.go 2>/dev/null || true
	@docker exec gratiamesh-api touch /app/internal/static/embed.go 2>/dev/null || true
	@sleep 8

test-e2e:
	$(MAKE_CMD) -C $(K3S_DEV) test-e2e E2E_ARGS="$(E2E_ARGS)"

test-e2e-targeted:
	$(MAKE_CMD) -C $(K3S_DEV) test-e2e-targeted E2E_ARGS="$(E2E_ARGS)"

test-all: lint test fuzz frontend-embed test-e2e
	@echo "[test-all] Backend + frontend E2E OK"

verify-release: test-all build docker-build docker-smoke
	@echo "[verify-release] Release path OK"

build: frontend-embed
	@echo "[build] Building gratia binary..."
	@mkdir -p $(BIN)
	cd $(BACK) && $(GO) build -o $(BIN)/gratia .
	@echo "[build] Binary ready: $(BIN)/gratia"
	@ls -lh $(BIN)/gratia

# -----------------------------------------------------------------------------
# Static Linux release binaries (bare-metal deploy, PLAN_BARE_METAL_DEPLOY §F1)
#   make build-binaries → bin/gratia-{api,worker}-linux-{amd64,arm64}
# Docs: docs/RELEASE_BINARIES.md
# -----------------------------------------------------------------------------
GOARCHES     ?= amd64 arm64
VERSION      ?= $(shell cat $(ROOT)/VERSION 2>/dev/null || echo dev)
GIT_SHA      ?= $(shell git -C $(ROOT) rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_VERSION := $(VERSION)-$(GIT_SHA)
GIT_SHA_FULL ?= $(shell git -C $(ROOT) rev-parse HEAD 2>/dev/null || echo unknown)
BUILD_DATE   ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS      := -s -w -X gratia/internal/build.Version=$(BUILD_VERSION) -X gratia/internal/build.Commit=$(GIT_SHA_FULL) -X gratia/internal/build.BuildDate=$(BUILD_DATE)
BUILD_TARGETS := $(foreach arch,$(GOARCHES),build-binaries-api-$(arch) build-binaries-worker-$(arch))

build-binaries: check-go $(BUILD_TARGETS) ## Build static Linux api+worker binaries (amd64+arm64) in bin/
	@echo "[build-binaries] Version: $(BUILD_VERSION)"
	@ls -lh $(BIN)/gratia-*-linux-*

build-binaries-api: $(foreach arch,$(GOARCHES),build-binaries-api-$(arch)) ## Build api binaries only
build-binaries-worker: $(foreach arch,$(GOARCHES),build-binaries-worker-$(arch)) ## Build worker binaries only

define BINARIES_RULE_API # $(1)=arch
build-binaries-api-$(1):
	@echo "[build-binaries-api-$(1)] Building gratia-api-linux-$(1) ($(BUILD_VERSION))..."
	@mkdir -p $(BIN)
	cd $(BACK) && CGO_ENABLED=0 GOOS=linux GOARCH=$(1) $$(GO) build \
		-tags api \
		-ldflags '$$(LDFLAGS)' \
		-trimpath \
		-o $$(BIN)/gratia-api-linux-$(1) .
endef

define BINARIES_RULE_WORKER # $(1)=arch
build-binaries-worker-$(1):
	@echo "[build-binaries-worker-$(1)] Building gratia-worker-linux-$(1) (CGO_ENABLED=1, $(BUILD_VERSION))..."
	@mkdir -p $(BIN)
	cd $(BACK) && CGO_ENABLED=1 GOOS=linux GOARCH=$(1) $$(GO) build \
		-tags worker \
		-ldflags '$$(LDFLAGS)' \
		-trimpath \
		-o $$(BIN)/gratia-worker-linux-$(1) .
endef
$(foreach arch,$(GOARCHES),$(eval $(call BINARIES_RULE_API,$(arch))))
$(foreach arch,$(GOARCHES),$(eval $(call BINARIES_RULE_WORKER,$(arch))))

# Local k3s-dev images only (not the real production CI/CD path):
#   gratiamesh-api:latest     — distroless, CGO=0, sin DuckDB
#   gratiamesh-worker:latest  — debian-slim, CGO=1, con DuckDB
#   gratiamesh-mcp-go:local   — golang toolchain + prebuilt MCP runner binary
IMAGE_TAG ?= latest
MCP_GO_IMAGE_LOCAL ?= gratiamesh-mcp-go:local
MCP_GO_IMAGE_RELEASE ?= gratiamesh-mcp-go:$(IMAGE_TAG)
MCP_GO_DOCKERFILE := $(BACK)/internal/sandbox/operator/Dockerfile
MCP_GO_CONTEXT := $(BACK)/internal/sandbox/operator

docker-build: docker-build-api docker-build-worker docker-build-mcp-go ## Local: build api + worker + MCP Go runner

docker-build-api: ## Local: build gratiamesh-api:[IMAGE_TAG]
	@echo "[docker-build-api] Building gratiamesh-api:$(IMAGE_TAG)..."
	docker build -f $(ROOT)/Dockerfile -t gratiamesh-api:$(IMAGE_TAG) \
		--build-arg ROLE=api \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(GIT_SHA_FULL) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		$(ROOT)
	@docker images gratiamesh-api:$(IMAGE_TAG) --format "table {{.Repository}}\t{{.Tag}}\t{{.Size}}"

docker-build-sandbox-operator: ## Local: build gratiamesh sandbox-operator sidecar
	@echo "[docker-build-sandbox-operator] Building gratiamesh-sandbox-operator:$(IMAGE_TAG)..."
	docker build -f $(ROOT)/Dockerfile -t gratiamesh-sandbox-operator:$(IMAGE_TAG) \
		--build-arg ROLE=sandbox-operator \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(GIT_SHA_FULL) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		$(ROOT)

docker-build-worker: ## Local: build gratiamesh-worker:[IMAGE_TAG]
	@echo "[docker-build-worker] Building gratiamesh-worker:$(IMAGE_TAG)..."
	docker build -f $(ROOT)/Dockerfile -t gratiamesh-worker:$(IMAGE_TAG) \
		--build-arg ROLE=worker \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(GIT_SHA_FULL) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		$(ROOT)
	@docker images gratiamesh-worker:$(IMAGE_TAG) --format "table {{.Repository}}\t{{.Tag}}\t{{.Size}}"

docker-build-mcp-go: ## Local: build gratiamesh-mcp-go (:local + :IMAGE_TAG)
	@echo "[docker-build-mcp-go] Building $(MCP_GO_IMAGE_RELEASE)..."
	docker build -f $(MCP_GO_DOCKERFILE) -t $(MCP_GO_IMAGE_RELEASE) -t $(MCP_GO_IMAGE_LOCAL) $(MCP_GO_CONTEXT)
	@docker images gratiamesh-mcp-go --format "table {{.Repository}}\t{{.Tag}}\t{{.Size}}"

# Local k3s helper: build MCP Go image and import into containerd.
mcp-go-image: docker-build-mcp-go ## Local: build + import gratiamesh-mcp-go into k3s
	@echo "[mcp-go-image] Importing $(MCP_GO_IMAGE_LOCAL) into k3s..."
	@bash $(K3S_DEV)/import-image.sh $(MCP_GO_IMAGE_LOCAL)
	@echo "[mcp-go-image] Done. Redeploy Go sandboxes if already running."

# DEPRECATED: local prod smoke is k8s — `cd deploy/k3s-dev && make prod`
# (URL https://gratiamesh.prod.local). Kept only for emergency host debugging.
docker-run-prod:
	@echo "[docker-run-prod] DEPRECATED — use: cd deploy/k3s-dev && make prod (https://gratiamesh.prod.local)"
	@echo "[docker-run-prod] Este target será eliminado. Usa make prod en deploy/k3s-dev."

docker-smoke:
	@echo "[docker-smoke] HTTP checks against $(GRATIA_URL)..."
	@curl -fsSk "$(GRATIA_URL)/health" | grep -q . || (echo "FAIL: /health" && exit 1)
	@curl -fsSk "$(GRATIA_URL)/api/v1/ready" | grep -q . || (echo "FAIL: /ready" && exit 1)
	@curl -fsSkL -o /dev/null -w "%{http_code}" "$(GRATIA_URL)/admin/login/" | grep -qE '200|301' || (echo "FAIL: /admin/login" && exit 1)
	@curl -fsSk "$(GRATIA_URL)/admin/" | grep -q GratiaMesh || (echo "FAIL: /admin/ console HTML" && exit 1)
	@echo "[docker-smoke] OK"

lint: vet
	@echo "[lint] Running staticcheck..."
	@which staticcheck \u003e /dev/null 2\u003e\u00261 \
		&& (cd $(BACK) && staticcheck ./...) \
		|| echo "[lint] staticcheck not installed. Run: go install honnef.co/go/tools/cmd/staticcheck@latest"

vet:
	@echo "[vet] Running go vet..."
	cd $(BACK) && $(GO) vet ./...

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
	@echo "[go-update] Updating Go to 1.26.10..."
	@echo "Downloading go1.26.10..."
	@wget -q --show-progress -O /tmp/go1.26.10.tar.gz \
		https://go.dev/dl/go1.26.10.linux-amd64.tar.gz
	@if [ "$$(id -u)" = "0" ]; then \
		rm -rf /usr/local/go && tar -C /usr/local -xzf /tmp/go1.26.10.tar.gz; \
		echo "[go-update] Installed: $$(/usr/local/go/bin/go version)"; \
		echo "Add to PATH: export PATH=/usr/local/go/bin:$$PATH"; \
	elif sudo -n true 2>/dev/null; then \
		sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go1.26.10.tar.gz; \
		echo "[go-update] Installed: $$(/usr/local/go/bin/go version)"; \
		echo "Add to PATH: export PATH=/usr/local/go/bin:$$PATH"; \
	else \
		mkdir -p "$$HOME/sdk" && rm -rf "$$HOME/sdk/go1.26.10" && \
		tar -C /tmp -xzf /tmp/go1.26.10.tar.gz && mv /tmp/go "$$HOME/sdk/go1.26.10"; \
		echo "[go-update] No sudo — installed to $$HOME/sdk/go1.26.10"; \
		echo "$$($$HOME/sdk/go1.26.10/bin/go version)"; \
		echo "Add to PATH: export PATH=$$HOME/sdk/go1.26.10/bin:$$PATH"; \
	fi

go-mod-tidy:
	cd $(BACK) && $(GO) mod tidy

# =============================================================================
# ONE-SHOT
# =============================================================================

run-binary: build
	@echo "[run-binary] Starting $(BIN)/gratia..."
	$(BIN)/gratia

docs:
	@less $(ROOT)/README.md

# Render C4 (PlantUML), the communication sketch and docs/flows/*.d2 into docs/assets/.
# C4 needs Java, Graphviz and plantuml (or PLANTUML_JAR). The sketch and flows need d2.
# PNG for the sketch and flows needs rsvg-convert. C4 PNG comes from PlantUML.
PLANTUML_JAR ?=
diagrams:
	@command -v d2 >/dev/null || { echo "d2 not on PATH"; exit 1; }
	@if command -v plantuml >/dev/null 2>&1; then \
		plantuml -charset UTF-8 -tpng -o ../assets docs/c4/*.puml; \
		plantuml -charset UTF-8 -tsvg -o ../assets docs/c4/*.puml; \
	elif [ -n "$(PLANTUML_JAR)" ] && [ -f "$(PLANTUML_JAR)" ]; then \
		java -jar "$(PLANTUML_JAR)" -charset UTF-8 -tpng -o ../assets docs/c4/*.puml; \
		java -jar "$(PLANTUML_JAR)" -charset UTF-8 -tsvg -o ../assets docs/c4/*.puml; \
	else \
		echo "plantuml not found (install plantuml or set PLANTUML_JAR)"; exit 1; \
	fi
	d2 --layout dagre --pad 40 docs/ARCHITECTURE.d2 docs/assets/gratiamesh-architecture.svg
	@for f in docs/flows/*.d2; do \
		base=$$(basename "$$f" .d2); \
		d2 --pad 28 "$$f" "docs/assets/flow-$$base.svg"; \
	done
	@if command -v rsvg-convert >/dev/null; then \
		rsvg-convert -w 1400 docs/assets/gratiamesh-architecture.svg -o docs/assets/gratiamesh-architecture.png; \
		for f in docs/assets/flow-*.svg; do \
			rsvg-convert -w 1600 "$$f" -o "$${f%.svg}.png"; \
		done; \
	fi

# =============================================================================
# CLI (gratiamesh-cli)
# =============================================================================

CLI_DIR := $(ROOT)/gratiamesh-cli
CLI_BIN := $(BIN)/gratiamesh-cli
CLI_INSTALL_DIR ?= $(HOME)/.local/bin

build-cli:
	@echo "[build-cli] Building gratiamesh CLI..."
	cd $(CLI_DIR) && $(GO) build -o $(CLI_BIN) .
	@ln -sfn gratiamesh-cli $(BIN)/gratiamesh
	@echo "[build-cli] CLI ready: $(CLI_BIN) (symlink $(BIN)/gratiamesh)"

install-cli: build-cli
	@echo "[install-cli] Installing to $(CLI_INSTALL_DIR)/gratiamesh..."
	@mkdir -p "$(CLI_INSTALL_DIR)"
	install "$(CLI_BIN)" "$(CLI_INSTALL_DIR)/gratiamesh"
	@echo "[install-cli] Installed. Ensure $(CLI_INSTALL_DIR) is on PATH, then run 'gratiamesh --help'"
	@echo "[install-cli] Override: make install-cli CLI_INSTALL_DIR=/usr/local/bin"

test-cli:
	@echo "[test-cli] Running CLI tests..."
	cd $(CLI_DIR) && $(GO) test -count=1 ./...
	@echo "[test-cli] CLI tests OK"

clean-cli:
	rm -f $(CLI_BIN) $(BIN)/gratiamesh
	@echo "[clean-cli] CLI binary removed"
