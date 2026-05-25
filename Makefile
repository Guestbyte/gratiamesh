.PHONY: help dev dev-down dev-observability compose-config test test-v test-db test-llmgateway lint build docker-build go-update psql run-binary docs
.DEFAULT_GOAL := help

# =============================================================================
# GratiaMesh v2 — Makefile
# =============================================================================
# Go monolítico + Bifrost + PostgreSQL 17 + Tika
# =============================================================================

# Colors for terminal output
BLUE   := \033[34m
GREEN  := \033[32m
YELLOW := \033[33m
RED    := \033[31m
CYAN   := \033[36m
BOLD   := \033[1m
RESET  := \033[0m

# Go 1.25 binary (auto-downloaded by Go toolchain into module cache)
GO := /home/fortiz/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.10.linux-amd64/bin/go

# =============================================================================
# HELP
# =============================================================================

## Show this help message with all available commands
help:
	@echo ""
	@echo "$(BOLD)$(CYAN)GratiaMesh v2 — Development Commands$(RESET)"
	@echo ""
	@echo "$(BOLD)$(YELLOW)Stack:$(RESET) Go 1.25 + Chi + eino + Bifrost + PostgreSQL 17 + Tika"
	@echo "$(BOLD)$(YELLOW)Go binary:$(RESET) $(GO)"
	@echo ""
	@echo "$(BOLD)$(GREEN)Development:$(RESET)"
	@echo "  make dev              Start full stack (docker compose up -d --build)"
	@echo "  make dev-down         Stop all containers"
	@echo "  make dev-observability Start with Jaeger profiling (T17)"
	@echo "  make ps               Show running containers"
	@echo "  make compose-config   Validate docker-compose.yml"
	@echo ""
	@echo "$(BOLD)$(GREEN)Testing:$(RESET)"
	@echo "  make test             Run ALL Go tests (requires PostgreSQL :5432)"
	@echo "  make test-v           Run ALL tests with verbose output"
	@echo "  make test-db          Run database tests (internal/db)"
	@echo "  make test-llmgateway  Run LLM gateway tests (internal/llmgateway)"
	@echo "  make test-race        Run tests with race detector"
	@echo ""
	@echo "$(BOLD)$(GREEN)Database:$(RESET)"
	@echo "  make psql             Open psql to gratia database"
	@echo "  make migrate-up       Apply goose migrations"
	@echo "  make migrate-down     Rollback last goose migration"
	@echo "  make migrate-status   Check migration status"
	@echo "  make sqlc-generate    Regenerate sqlc code from queries/"
	@echo "  make postgres-clean   Wipe PostgreSQL volume (RESETS DATA)"
	@echo ""
	@echo "$(BOLD)$(GREEN)Build & Quality:$(RESET)"
	@echo "  make build            Compile gratia binary -> bin/gratia"
	@echo "  make docker-build     Build Docker image gratiamesh:latest"
	@echo "  make lint             Run go vet + staticcheck"
	@echo "  make vet              Run go vet only"
	@echo ""
	@echo "$(BOLD)$(GREEN)Go Toolchain:$(RESET)"
	@echo "  make go-version      Show Go version"
	@echo "  make go-update       Install Go 1.25 system-wide (sudo required)"
	@echo "  make go-mod-tidy     Run go mod tidy"
	@echo ""
	@echo "$(BOLD)$(GREEN)One-shot:$(RESET)"
	@echo "  make run-binary       Build + run binary (no Docker)"
	@echo "  make docs             Show README with less"
	@echo ""
	@echo "$(BOLD)$(YELLOW)Examples:$(RESET)"
	@echo "  make dev test-v              Start stack and run all tests"
	@echo "  make build && ./bin/gratia   Build and run binary"
	@echo "  make test-db test-llmgateway Run specific test suites"
	@echo ""

# =============================================================================
# DEVELOPMENT
# =============================================================================

## Start core stack: gratiamesh + bifrost + postgresql (Tika is optional via profile v2)
dev:
	@echo "$(CYAN)[dev] Starting GratiaMesh v2 core stack...$(RESET)"
	cd "$(CURDIR)" && docker compose up -d --build
	@echo "$(GREEN)[dev] Stack running:$(RESET)"
	@echo "  API     : http://localhost:8080"
	@echo "  Bifrost : http://localhost:8082"
	@echo "  Postgres: localhost:5432"
	@echo "  $(YELLOW)Tika    : (inactive, use --profile v2 to start)$(RESET)"

## Stop all containers
dev-down:
	@echo "$(CYAN)[dev-down] Stopping stack...$(RESET)"
	cd "$(CURDIR)" && docker compose down

## Start with Jaeger observability profile (T17)
dev-observability:
	@echo "$(CYAN)[dev-observability] Starting with Jaeger...$(RESET)"
	@echo "$(YELLOW)NOTE: Requires OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4317$(RESET)"
	cd "$(CURDIR)" && docker compose --profile observability up -d --build
	@echo "$(GREEN)Jaeger UI: http://localhost:16686$(RESET)"

## Show running container status
ps:
	@docker compose ps

## Validate docker-compose.yml
compose-config:
	@echo "$(CYAN)[compose-config] Validating docker-compose.yml...$(RESET)"
	cd "$(CURDIR)" && docker compose config -q
	@echo "$(GREEN)[compose-config] Valid OK$(RESET)"

# =============================================================================
# TESTING (requires PostgreSQL running on localhost:5432)
# =============================================================================

## Run ALL Go tests
test:
	@echo "$(CYAN)[test] Running all Go tests...$(RESET)"
	cd gratia-backend && $(GO) test -count=1 ./...
	@echo "$(GREEN)[test] All tests passed ✓$(RESET)"

## Run ALL tests with verbose output
test-v:
	@echo "$(CYAN)[test-v] Running all tests (verbose)...$(RESET)"
	cd gratia-backend && $(GO) test -count=1 -v ./...

## Run database tests (internal/db)
test-db:
	@echo "$(CYAN)[test-db] Running database tests...$(RESET)"
	cd gratia-backend && $(GO) test -count=1 -v ./internal/db/...

## Run LLM gateway tests (internal/llmgateway)
test-llmgateway:
	@echo "$(CYAN)[test-llmgateway] Running Bifrost gateway tests...$(RESET)"
	cd gratia-backend && $(GO) test -count=1 -v ./internal/llmgateway/...

## Run tests with race detector (slower, thorough)
test-race:
	@echo "$(CYAN)[test-race] Running tests with race detector...$(RESET)"
	cd gratia-backend && $(GO) test -race -count=1 ./...

# =============================================================================
# DATABASE
# =============================================================================

## Open psql to gratia database
psql:
	@echo "$(CYAN)[psql] Connecting to gratia database...$(RESET)"
	PGPASSWORD=gratia psql -h localhost -U gratia -d gratia

## Apply goose migrations (T5)
migrate-up:
	@echo "$(CYAN)[migrate-up] Applying migrations...$(RESET)"
	@cd gratia-backend && $(GO) run cmd/migrate/main.go || \
		( $(GO) get github.com/pressly/goose/v3 && $(GO) run cmd/migrate/main.go )

## Rollback last migration
migrate-down:
	@echo "$(YELLOW)[migrate-down] Rolling back last migration...$(RESET)"
	@echo "$(RED)WARNING: This may lose data!$(RESET)"
	@read -p "Continue? [y/N] " confirm && [ "$$confirm" = "y" ] || exit 1
	PGPASSWORD=gratia goose -dir gratia-backend/migrations postgres "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable" down

## Check migration status
migrate-status:
	@echo "$(CYAN)[migrate-status] Checking migrations...$(RESET)"
	PGPASSWORD=gratia goose -dir gratia-backend/migrations postgres "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable" status

## Regenerate sqlc code from queries/
sqlc-generate:
	@echo "$(CYAN)[sqlc-generate] Regenerating sqlc code...$(RESET)"
	cd gratia-backend && rm -rf internal/db/*.go && sqlc generate
	@echo "$(GREEN)[sqlc-generate] Done. Verify internal/db/ is updated.$(RESET)"

## WIPE PostgreSQL data volume (DESTRUCTIVE)
postgres-clean:
	@echo "$(RED)[postgres-clean] WARNING: This will DELETE all PostgreSQL data!$(RESET)"
	@read -p "Type 'yes' to confirm: " confirm && [ "$$confirm" = "yes" ] || exit 1
	make dev-down
	docker volume rm v2_gratia_pgdata 2>/dev/null || true
	@echo "$(GREEN)[postgres-clean] Volume removed. Run 'make dev' to recreate.$(RESET)"

# =============================================================================
# BUILD & QUALITY
# =============================================================================

## Compile gratia binary -> bin/gratia
build:
	@echo "$(CYAN)[build] Building gratia binary...$(RESET)"
	@mkdir -p bin
	cd gratia-backend && $(GO) build -o ../bin/gratia .
	@echo "$(GREEN)[build] Binary ready: bin/gratia$(RESET)"
	@ls -lh bin/gratia

## Build Docker image
docker-build:
	@echo "$(CYAN)[docker-build] Building Docker image...$(RESET)"
	cd gratia-backend && docker build -t gratiamesh:latest .
	@echo "$(GREEN)[docker-build] Image gratiamesh:latest ready$(RESET)"

## Run go vet + staticcheck
lint: vet
	@echo "$(CYAN)[lint] Running staticcheck...$(RESET)"
	@which staticcheck > /dev/null 2>&1 \
		&& (cd gratia-backend && staticcheck ./...) \
		|| echo "$(YELLOW)[lint] staticcheck not installed. Skip.$(RESET)"

## Run go vet only
vet:
	@echo "$(CYAN)[vet] Running go vet...$(RESET)"
	cd gratia-backend && $(GO) vet ./...

# =============================================================================
# GO TOOLCHAIN
# =============================================================================

## Show current Go version
go-version:
	@echo "$(BOLD)Project Go:$(RESET)  $$($(GO) version)"
	@echo "$(BOLD)System Go:$(RESET) $$(go version 2>/dev/null || echo 'not in PATH')"

## Install Go 1.25 system-wide (requires sudo once)
go-update:
	@echo "$(CYAN)[go-update] Updating Go to 1.25...$(RESET)"
	@echo "$(YELLOW)Downloading go1.25.10...$(RESET)"
	@wget -q --show-progress -O /tmp/go1.25.10.tar.gz \
		https://go.dev/dl/go1.25.10.linux-amd64.tar.gz
	@echo "$(YELLOW)Installing to /usr/local/go (requires sudo)...$(RESET)"
	@if [ "$$(id -u)" != "0" ]; then \
		sudo rm -rf /usr/local/go && \
		sudo tar -C /usr/local -xzf /tmp/go1.25.10.tar.gz; \
	else \
		rm -rf /usr/local/go && \
		tar -C /usr/local -xzf /tmp/go1.25.10.tar.gz; \
	fi
	@echo "$(GREEN)[go-update] Installed: $$(/usr/local/go/bin/go version)$(RESET)"
	@echo "$(YELLOW)Add to your shell profile: export PATH=/usr/local/go/bin:$$$PATH$(RESET)"

## Run go mod tidy
go-mod-tidy:
	cd gratia-backend && $(GO) mod tidy

# =============================================================================
# ONE-SHOT
# =============================================================================

## Build + run binary directly (no Docker)
run-binary: build
	@echo "$(CYAN)[run-binary] Starting bin/gratia...$(RESET)"
	./bin/gratia

## Show README
docs:
	@less README.md
