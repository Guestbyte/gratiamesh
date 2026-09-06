# k3s-dev/Makefile
# ============================================================================
# Comandos para gestionar el entorno de desarrollo k3s + helm chart de gratia.
# ============================================================================

# Variables — dev (default targets)
K3S_CONFIG      := ~/.kube/config
KUBECONFIG_ENV  := KUBECONFIG=$(K3S_CONFIG)
HELM_CHART      := ./helm/gratiamesh
RELEASE_NAME    := gratiamesh-dev
NAMESPACE       := gratiamesh
REPO_ROOT       := $(abspath $(CURDIR)/../..)
BACKEND_SRC     := $(REPO_ROOT)/gratia-backend
GOMOD_CACHE     ?= $(HOME)/go/pkg/mod
GO_BUILD_CACHE  ?= $(HOME)/.cache/go-build
GO_BUILD_CACHE_API    ?= $(HOME)/.cache/go-build-gratiamesh-api
GO_BUILD_CACHE_WORKER ?= $(HOME)/.cache/go-build-gratiamesh-worker
GRATIA_URL      ?= https://gratiamesh.local

# Variables — prod local (paralelo a dev)
PROD_RELEASE    := gratiamesh-prod
PROD_NAMESPACE  := gratiamesh-prod
GRATIA_PROD_URL ?= https://gratiamesh.prod.local
# Cursor/IDE shells may set MAKE to a broken AppImage path.
MAKE_CMD        := $(shell command -v gmake 2>/dev/null || command -v make 2>/dev/null || echo make)

# Bind-mount paths for dev mode (computed from repo root, not committed).
HELM_DEV_SETS   := \
	--set devRuntime.sourcePath=$(BACKEND_SRC) \
	--set devRuntime.goModCachePath=$(GOMOD_CACHE) \
	--set devRuntime.goBuildCachePathApi=$(GO_BUILD_CACHE_API) \
	--set devRuntime.goBuildCachePathWorker=$(GO_BUILD_CACHE_WORKER)

# ============================================================================
# Setup
# ============================================================================

.PHONY: help
help: ## Mostrar esta ayuda
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-25s\033[0m %s\n", $$1, $$2}'

.PHONY: install
install: ## Instalar k3s single-node + configurar kubectl
	@./install.sh

.PHONY: uninstall
uninstall: ## Destruir el cluster k3s (¡DESTRUCTIVO!)
	@./uninstall.sh

# ============================================================================
# TLS con mkcert (cert autofirmado para *.gratiamesh.local)
# ============================================================================

.PHONY: mkcert-install
mkcert-install: ## Instalar mkcert (cert local autofirmado)
	@if command -v mkcert > /dev/null 2>&1; then \
		echo "mkcert ya está instalado."; \
		mkcert -version; \
	else \
		echo "Instalando mkcert..."; \
		if [ -f /etc/debian_version ]; then \
			sudo apt-get update -qq; \
			sudo apt-get install -y libnss3-tools wget; \
		fi; \
		wget -q https://github.com/FiloSottile/mkcert/releases/download/v1.4.4/mkcert-v1.4.4-linux-amd64 -O /tmp/mkcert; \
		chmod +x /tmp/mkcert; \
		sudo mv /tmp/mkcert /usr/local/bin/mkcert; \
		echo "mkcert instalado."; \
	fi

.PHONY: mkcert-generate
mkcert-generate: ## Generar cert autofirmado para *.gratiamesh.local y crear Secret
	@if ! command -v mkcert > /dev/null 2>&1; then \
		echo "Error: mkcert no está instalado. Ejecuta: make mkcert-install"; \
		exit 1; \
	fi
	@if ! command -v kubectl > /dev/null 2>&1 && ! command -v k3s > /dev/null 2>&1; then \
		echo "Error: kubectl/k3s no encontrado. Ejecuta: make install"; \
		exit 1; \
	fi
	@echo "Generando cert para *.gratiamesh.local + *.gratiamesh.prod.local..."
	@CERTS_DIR=$$HOME/certs; \
	mkdir -p $$CERTS_DIR; \
	cd $$CERTS_DIR && \
		mkcert -cert-file gratiamesh.pem -key-file gratiamesh-key.pem \
			"gratiamesh.local" \
			"*.gratiamesh.local" \
			"gratiamesh.prod.local" \
			"*.gratiamesh.prod.local" \
			"localhost" \
			"127.0.0.1" 2>&1 | tail -5
	@echo "Creando Secret gratiamesh-local-tls en namespaces $(NAMESPACE) y $(PROD_NAMESPACE)..."
	@KUBECTL_CMD=$$(command -v k3s-kubectl 2>/dev/null || command -v kubectl); \
	if [ -z "$$KUBECTL_CMD" ]; then \
		echo "Error: no se encontró kubectl"; \
		exit 1; \
	fi; \
	for NS in $(NAMESPACE) $(PROD_NAMESPACE); do \
		KUBECONFIG=$(K3S_CONFIG) $$KUBECTL_CMD create namespace $$NS 2>/dev/null || true; \
		KUBECONFIG=$(K3S_CONFIG) $$KUBECTL_CMD -n $$NS create secret tls gratiamesh-local-tls \
			--cert=$$HOME/certs/gratiamesh.pem \
			--key=$$HOME/certs/gratiamesh-key.pem \
			--dry-run=client -o yaml | KUBECONFIG=$(K3S_CONFIG) $$KUBECTL_CMD apply -f -; \
	done
	@echo "✓ Cert y Secret listos."

.PHONY: hosts-add
hosts-add: ## Añadir entradas a /etc/hosts para *.gratiamesh.local
	@echo "Añadiendo entradas a /etc/hosts..."
	@HOSTS="gratiamesh.local grafana.gratiamesh.local bifrost.gratiamesh.local seaweedfs.gratiamesh.local tika.gratiamesh.local gratiamesh.prod.local grafana.gratiamesh.prod.local bifrost.gratiamesh.prod.local seaweedfs.gratiamesh.prod.local tika.gratiamesh.prod.local"; \
	FAIL=0; \
	for H in $$HOSTS; do \
		if grep -qE "(^|[[:space:]])$$H($$|[[:space:]])" /etc/hosts 2>/dev/null; then \
			echo "  ✓ Ya existe: $$H"; \
		else \
			if sudo sh -c "echo '127.0.0.1 $$H' >> /etc/hosts"; then \
				echo "  + Añadido: $$H"; \
			else \
				echo "  ✗ No se pudo añadir: $$H (sudo requerido)"; \
				FAIL=1; \
			fi; \
		fi; \
	done; \
	if [ $$FAIL -ne 0 ]; then \
		echo ""; \
		echo "Ejecuta manualmente:"; \
		echo "  sudo sh -c 'printf \"%s\\n\" \"127.0.0.1 gratiamesh.prod.local\" \"127.0.0.1 bifrost.gratiamesh.prod.local\" \"127.0.0.1 seaweedfs.gratiamesh.prod.local\" \"127.0.0.1 tika.gratiamesh.prod.local\" >> /etc/hosts'"; \
		exit 1; \
	fi
	@echo "✓ /etc/hosts actualizado."

.PHONY: check-hosts
check-hosts: ## Verificar que /etc/hosts tiene las entradas necesarias
	@HOSTS="gratiamesh.local grafana.gratiamesh.local bifrost.gratiamesh.local seaweedfs.gratiamesh.local tika.gratiamesh.local gratiamesh.prod.local grafana.gratiamesh.prod.local bifrost.gratiamesh.prod.local seaweedfs.gratiamesh.prod.local tika.gratiamesh.prod.local"; \
	MISSING=0; \
	for H in $$HOSTS; do \
		if grep -qE "(^|[[:space:]])$$H($$|[[:space:]])" /etc/hosts 2>/dev/null; then \
			echo "  ✓ $$H"; \
		else \
			echo "  ✗ FALTA: $$H"; \
			MISSING=$$((MISSING+1)); \
		fi; \
	done; \
	if [ $$MISSING -gt 0 ]; then \
		echo ""; \
		echo "Ejecuta: make hosts-add"; \
		exit 1; \
	fi
	@echo "✓ Todos los hosts configurados."

.PHONY: tls-clean
tls-clean: ## Eliminar el Secret de TLS (los archivos en ~/certs/ se conservan)
	@KUBECTL_CMD=$$(command -v k3s-kubectl 2>/dev/null || command -v kubectl); \
	KUBECONFIG=$(K3S_CONFIG) $$KUBECTL_CMD delete secret gratiamesh-local-tls -n $(NAMESPACE) 2>/dev/null || echo "El secret no existe."
	@echo "Los archivos de cert en ~/certs/ se conservan."
	@echo "Para eliminarlos: rm -f ~/certs/gratiamesh.pem ~/certs/gratiamesh-key.pem"

# ============================================================================
# Modo DEV (air + bind mounts + hot reload)
# ============================================================================

.PHONY: recover-disk
recover-disk: ## Liberar DiskPressure + recrear PVC SeaweedFS (5Gi, volumeSizeLimitMB=512)
	@bash $(CURDIR)/recover-local-disk.sh

.PHONY: dev
dev: ## Instalar chart en modo dev (golang:1.25-alpine + air + bind-mount)
	@echo "==> Installing chart in dev mode (golang + air, bind-mount: $(BACKEND_SRC))..."
	$(KUBECONFIG_ENV) helm upgrade --install $(RELEASE_NAME) $(HELM_CHART) \
		--namespace $(NAMESPACE) --create-namespace \
		-f $(HELM_CHART)/values.yaml \
		-f $(HELM_CHART)/values-dev.yaml \
		$(HELM_DEV_SETS)
	@echo "==> Waiting for pods to be ready (first boot: air install + go build may take ~2 min)..."
	$(KUBECONFIG_ENV) kubectl wait --for=condition=ready pod \
		-l app.kubernetes.io/component=api \
		-n $(NAMESPACE) --timeout=600s || true
	@echo ""
	@echo "==> DONE. Cluster upgraded."
	@echo "API:     https://gratiamesh.local"
	@echo "Logs:    make logs-api"
	@echo "Kubectl: export KUBECONFIG=$(K3S_CONFIG)"

.PHONY: observability-up
observability-up: ## Enable bundled Prometheus+Grafana (opt-in; syncs Official dashboards first via root make)
	@echo "==> Syncing Official Grafana dashboards into Helm chart files..."
	@$(MAKE_CMD) -C $(REPO_ROOT) observability-sync-dashboards
	@echo "==> Enabling observability stack (Prometheus + Grafana)..."
	@SCRAPE=$${OBSERVABILITY_SCRAPE_TOKEN:-}; \
	GPASS=$${OBSERVABILITY_GRAFANA_PASSWORD:-}; \
	PGPASS=$${OBSERVABILITY_GRAFANA_PG_PASSWORD:-}; \
	CUR=$$($(KUBECONFIG_ENV) helm get values $(RELEASE_NAME) -n $(NAMESPACE) -o json 2>/dev/null || echo '{}'); \
	if [ -z "$$SCRAPE" ]; then SCRAPE=$$(printf '%s' "$$CUR" | /usr/bin/python3 -c 'import sys,json; d=json.load(sys.stdin); print((d.get("observability") or {}).get("scrapeToken") or "")' 2>/dev/null || true); fi; \
	if [ -z "$$GPASS" ]; then GPASS=$$(printf '%s' "$$CUR" | /usr/bin/python3 -c 'import sys,json; d=json.load(sys.stdin); print(((d.get("observability") or {}).get("grafana") or {}).get("adminPassword") or "")' 2>/dev/null || true); fi; \
	if [ -z "$$PGPASS" ]; then PGPASS=$$(printf '%s' "$$CUR" | /usr/bin/python3 -c 'import sys,json; d=json.load(sys.stdin); print(((d.get("observability") or {}).get("postgres") or {}).get("password") or "")' 2>/dev/null || true); fi; \
	if [ -z "$$SCRAPE" ]; then SCRAPE=$$(openssl rand -hex 24); echo "  scrape token: generated"; else echo "  scrape token: preserved"; fi; \
	if [ -z "$$GPASS" ]; then GPASS=$$(openssl rand -hex 12); echo "  grafana admin password: $$GPASS"; else echo "  grafana admin password: preserved"; fi; \
	if [ -z "$$PGPASS" ]; then PGPASS=$$(openssl rand -hex 16); echo "  grafana PG RO password: generated"; else echo "  grafana PG RO password: preserved"; fi; \
	$(KUBECONFIG_ENV) helm upgrade --install $(RELEASE_NAME) $(HELM_CHART) \
		--namespace $(NAMESPACE) --create-namespace \
		-f $(HELM_CHART)/values.yaml \
		-f $(HELM_CHART)/values-dev.yaml \
		$(HELM_DEV_SETS) \
		--set observability.enabled=true \
		--set observability.scrapeToken=$$SCRAPE \
		--set observability.grafana.adminPassword=$$GPASS \
		--set observability.postgres.password=$$PGPASS \
		--set observability.grafana.host=grafana.gratiamesh.local \
		--set observability.grafana.publicURL=https://grafana.gratiamesh.local
	@echo ""
	@echo "==> Waiting for Grafana..."
	@$(KUBECONFIG_ENV) kubectl wait --for=condition=ready pod \
		-l app.kubernetes.io/component=grafana \
		-n $(NAMESPACE) --timeout=300s || true
	@echo "==> Verifying Official dashboards ConfigMap matches chart source (fresh-install parity)..."
	@$(KUBECONFIG_ENV) kubectl get cm $(RELEASE_NAME)-grafana-dashboards -n $(NAMESPACE) -o jsonpath='{.data}' \
	  | $(REPO_ROOT)/deploy/observability/scripts/verify-official-dashboards-cm.py \
	      $(REPO_ROOT)/deploy/observability/dashboards
	@echo "==> Waiting for Grafana to re-provision Official from ConfigMap..."
	@$(KUBECONFIG_ENV) kubectl rollout restart deployment/$(RELEASE_NAME)-grafana -n $(NAMESPACE)
	@$(KUBECONFIG_ENV) kubectl rollout status deployment/$(RELEASE_NAME)-grafana -n $(NAMESPACE) --timeout=180s
	@echo "==> Verifying live Grafana SQLite Official uids/titles..."
	@POD=$$($(KUBECONFIG_ENV) kubectl get pods -n $(NAMESPACE) -l app.kubernetes.io/component=grafana --field-selector=status.phase=Running -o jsonpath='{.items[0].metadata.name}'); \
	rm -f /tmp/gratiamesh-gf-verify.db; \
	$(KUBECONFIG_ENV) kubectl cp -n $(NAMESPACE) "$$POD:/var/lib/grafana/grafana.db" /tmp/gratiamesh-gf-verify.db -c grafana >/dev/null; \
	/usr/bin/python3 $(REPO_ROOT)/deploy/observability/scripts/verify-official-dashboards-live.py /tmp/gratiamesh-gf-verify.db \
	  $(REPO_ROOT)/deploy/observability/dashboards; \
	rm -f /tmp/gratiamesh-gf-verify.db
	@echo "Grafana: https://grafana.gratiamesh.local  (user: admin)"
	@echo "Official: Overview, Security & Audit, FinOps, Education, Data Engineer, Agent(+PublicOps)"
	@echo "Add host if needed: make hosts-add"
	@echo "Docs: docs/PLAN_PROMETHEUS_GRAFANA.md · docs/OPERATIONS.md § Prometheus/Grafana"
	@echo "Grafana password: Helm observability.grafana.adminPassword · Settings → Observability · make observability-grafana-reset-password"

.PHONY: observability-grafana-reset-password
observability-grafana-reset-password: ## Force-sync Grafana admin password from Secret (cli + rollout)
	@echo "==> Resetting Grafana admin password from Secret GF_SECURITY_ADMIN_PASSWORD..."
	@PASS=$$($(KUBECONFIG_ENV) kubectl get secret $(RELEASE_NAME)-api-secret -n $(NAMESPACE) -o jsonpath='{.data.GF_SECURITY_ADMIN_PASSWORD}' | base64 -d); \
	if [ -z "$$PASS" ]; then echo "ERROR: GF_SECURITY_ADMIN_PASSWORD missing (enable observability and set observability.grafana.adminPassword)" >&2; exit 1; fi; \
	POD=$$($(KUBECONFIG_ENV) kubectl get pods -n $(NAMESPACE) -l app.kubernetes.io/component=grafana --field-selector=status.phase=Running -o jsonpath='{.items[0].metadata.name}'); \
	if [ -z "$$POD" ]; then echo "ERROR: no running Grafana pod" >&2; exit 1; fi; \
	$(KUBECONFIG_ENV) kubectl exec -n $(NAMESPACE) "$$POD" -c grafana -- \
	  grafana cli --homepath /usr/share/grafana admin reset-admin-password "$$PASS"
	@echo "==> Rolling Grafana to re-run admin-pass-sync init..."
	@$(KUBECONFIG_ENV) kubectl rollout restart deployment/$(RELEASE_NAME)-grafana -n $(NAMESPACE)
	@$(KUBECONFIG_ENV) kubectl rollout status deployment/$(RELEASE_NAME)-grafana -n $(NAMESPACE) --timeout=180s
	@echo "==> Done. Login: admin / (Secret password). Also shown in Settings → Observability."

.PHONY: observability-down
observability-down: ## Disable bundled Prometheus+Grafana (keeps PVCs until helm uninstall / pvc delete)
	@echo "==> Disabling observability stack..."
	$(KUBECONFIG_ENV) helm upgrade --install $(RELEASE_NAME) $(HELM_CHART) \
		--namespace $(NAMESPACE) --create-namespace \
		-f $(HELM_CHART)/values.yaml \
		-f $(HELM_CHART)/values-dev.yaml \
		$(HELM_DEV_SETS) \
		--set observability.enabled=false
	@echo "==> Done. PVCs may remain: kubectl get pvc -n $(NAMESPACE) | grep -E 'prometheus|grafana'"

.PHONY: mcp-poc-deploy
mcp-poc-deploy: ## Deploy MCP PoC runner from seed fixture
	@echo "==> Creating ConfigMap gratiamesh-mcp-poc from seed + runner..."
	@$(KUBECONFIG_ENV) kubectl create configmap gratiamesh-mcp-poc \
		-n $(NAMESPACE) \
		--from-file=main.py=$(REPO_ROOT)/sandbox/mcp-runner-py/main.py \
		--from-file=seed.json=$(REPO_ROOT)/fixtures/seed/dev-baseline.json \
		--dry-run=client -o yaml | $(KUBECONFIG_ENV) kubectl apply -f -
	@echo "==> Applying MCP PoC deployment/service..."
	@$(KUBECONFIG_ENV) kubectl apply -f $(CURDIR)/mcp-poc.yaml
	@echo "==> Rolling MCP PoC pod to pick up ConfigMap changes..."
	@$(KUBECONFIG_ENV) kubectl rollout restart deployment/gratiamesh-mcp-poc -n $(NAMESPACE)
	@echo "==> Waiting for MCP PoC pod..."
	@$(KUBECONFIG_ENV) kubectl wait --for=condition=ready pod \
		-l app.kubernetes.io/component=mcp-poc \
		-n $(NAMESPACE) --timeout=180s
	@echo "==> MCP PoC ready at http://gratiamesh-mcp-poc.$(NAMESPACE).svc.cluster.local:8080/mcp"

.PHONY: mcp-poc-delete
mcp-poc-delete: ## Remove MCP PoC runner resources
	@$(KUBECONFIG_ENV) kubectl delete -f $(CURDIR)/mcp-poc.yaml --ignore-not-found
	@$(KUBECONFIG_ENV) kubectl delete configmap gratiamesh-mcp-poc -n $(NAMESPACE) --ignore-not-found

.PHONY: mcp-poc-logs
mcp-poc-logs: ## Follow MCP PoC runner logs
	$(KUBECONFIG_ENV) kubectl logs -n $(NAMESPACE) -l app.kubernetes.io/component=mcp-poc -f

.PHONY: mcp-go-image
mcp-go-image: ## Build+import gratiamesh-mcp-go:local (prebuilt runner)
	@$(MAKE_CMD) -C $(REPO_ROOT) mcp-go-image

.PHONY: seed
seed: ## Import demo LLMs + knowledge + agents (OPENROUTER_API_KEY in repo .env)
	@bash $(REPO_ROOT)/scripts/seed-import.sh \
		$(REPO_ROOT)/fixtures/seed/dev-baseline.json \
		$(GRATIA_URL)

.PHONY: dev-down
dev-down: ## Desinstalar chart (sin destruir k3s)
	$(KUBECONFIG_ENV) helm uninstall $(RELEASE_NAME) --namespace $(NAMESPACE) || true
	$(KUBECONFIG_ENV) kubectl delete namespace $(NAMESPACE) --ignore-not-found

.PHONY: dev-clean
dev-clean: dev-down ## Limpiar volumes huérfanos
	$(KUBECONFIG_ENV) kubectl get pv -o json | \
		jq -r '.items[] | select(.spec.claimRef.namespace=="$(NAMESPACE)") | .metadata.name' | \
		xargs -I {} $(KUBECONFIG_ENV) kubectl delete pv {} 2>/dev/null || true
	docker volume prune -f

# ============================================================================
# Modo PROD-LIKE (imágenes built, sin bind mounts)
# ============================================================================
.PHONY: build
build: ## Local prod-like: build api + worker + mcp-go images
	@$(MAKE_CMD) -C $(REPO_ROOT) frontend-embed

	# Build api (distroless, CGO=0)
	docker build -f $(REPO_ROOT)/Dockerfile -t gratiamesh-api:latest --build-arg ROLE=api $(REPO_ROOT)
	# Build worker (debian-slim, CGO=1, con DuckDB)
	docker build -f $(REPO_ROOT)/Dockerfile -t gratiamesh-worker:latest --build-arg ROLE=worker $(REPO_ROOT)
	# Prebuilt Go MCP sandbox runner (local k3s only)
	@$(MAKE_CMD) -C $(REPO_ROOT) docker-build-mcp-go IMAGE_TAG=latest

.PHONY: prod
prod: build ## Local prod-like install (ns gratiamesh-prod) — not real CI/CD production
	@echo "==> Installing chart in PROD mode (ns $(PROD_NAMESPACE), release $(PROD_RELEASE))..."
	@./import-image.sh gratiamesh-api:latest gratiamesh-worker:latest gratiamesh-mcp-go:local gratiamesh-mcp-go:latest
	$(KUBECONFIG_ENV) helm upgrade --install $(PROD_RELEASE) $(HELM_CHART) \
		--namespace $(PROD_NAMESPACE) --create-namespace \
		-f $(HELM_CHART)/values.yaml \
		-f $(HELM_CHART)/values-prod.yaml
	@echo "==> Waiting for API pods..."
	$(KUBECONFIG_ENV) kubectl wait --for=condition=ready pod \
		-l app.kubernetes.io/component=api,app.kubernetes.io/instance=$(PROD_RELEASE) \
		-n $(PROD_NAMESPACE) --timeout=600s || true
	@echo ""
	@echo "==> DONE. Local prod-like release ready (not CI/CD production)."
	@echo "API:     $(GRATIA_PROD_URL)"
	@echo "Logs:    make prod-logs-api"
	@echo "Down:    make prod-down"
	@echo "Smoke:   GRATIA_URL=$(GRATIA_PROD_URL) $(REPO_ROOT)/scripts/smoke-prod-local.sh"

.PHONY: prod-down
prod-down: ## Desinstalar release production (sin tocar dev)
	$(KUBECONFIG_ENV) helm uninstall $(PROD_RELEASE) --namespace $(PROD_NAMESPACE) || true
	$(KUBECONFIG_ENV) kubectl delete namespace $(PROD_NAMESPACE) --ignore-not-found

.PHONY: prod-clean
prod-clean: prod-down ## Borrar PVCs huérfanos del namespace prod
	$(KUBECONFIG_ENV) kubectl get pv -o json | \
		jq -r '.items[] | select(.spec.claimRef.namespace=="$(PROD_NAMESPACE)") | .metadata.name' | \
		xargs -I {} $(KUBECONFIG_ENV) kubectl delete pv {} 2>/dev/null || true

.PHONY: prod-status
prod-status: ## Estado pods production
	$(KUBECONFIG_ENV) kubectl get pods -n $(PROD_NAMESPACE) -o wide

.PHONY: prod-logs-api
prod-logs-api: ## Logs API production (follow)
	$(KUBECONFIG_ENV) kubectl logs -n $(PROD_NAMESPACE) -l app.kubernetes.io/component=api,app.kubernetes.io/instance=$(PROD_RELEASE) -f

.PHONY: prod-logs-worker
prod-logs-worker: ## Logs worker production (follow)
	$(KUBECONFIG_ENV) kubectl logs -n $(PROD_NAMESPACE) -l app.kubernetes.io/component=worker,app.kubernetes.io/instance=$(PROD_RELEASE) -f

.PHONY: prod-port-forward-api
prod-port-forward-api: ## Port-forward API prod → localhost:8081
	$(KUBECONFIG_ENV) kubectl port-forward -n $(PROD_NAMESPACE) svc/$(PROD_RELEASE)-api 8081:8080

.PHONY: prod-api
prod-api: prod ## Alias: install production local

.PHONY: prod-worker
prod-worker: prod ## Alias (api+worker en un release; usar prod)

.PHONY: lite
lite: build ## Instalar chart en modo lite (single-binary con DuckDB)
	@./import-image.sh gratiamesh-worker:latest  # lite usa la imagen del worker
	$(KUBECONFIG_ENV) helm upgrade --install $(RELEASE_NAME) $(HELM_CHART) \
		--namespace $(NAMESPACE) --create-namespace \
		-f $(HELM_CHART)/values.yaml \
		-f $(HELM_CHART)/values-lite.yaml

# ============================================================================
# Operaciones del cluster
# ============================================================================

.PHONY: status
status: ## Estado del cluster y pods
	$(KUBECONFIG_ENV) kubectl get nodes
	$(KUBECONFIG_ENV) kubectl get pods -n $(NAMESPACE)

# Optional: LOGS_SINCE=30m make logs  (default 15m for stern / kubectl --since)
LOGS_SINCE ?= 15m

.PHONY: logs
logs: ## Logs unidos de todos los pods del ns dev (follow, prefix por pod)
	@if command -v stern >/dev/null 2>&1; then \
		echo "[logs] stern ns=$(NAMESPACE) since=$(LOGS_SINCE) (Ctrl-C to stop)"; \
		$(KUBECONFIG_ENV) stern '.*' -n $(NAMESPACE) --since=$(LOGS_SINCE) --color=auto --max-log-requests=40; \
	else \
		echo "[logs] kubectl merged streams ns=$(NAMESPACE) since=$(LOGS_SINCE) (Ctrl-C to stop)"; \
		echo "[logs] tip: install stern for a cleaner UX — https://github.com/stern/stern"; \
		pids=""; \
		$(KUBECONFIG_ENV) kubectl logs -n $(NAMESPACE) -f --prefix=true --all-containers=true \
			--ignore-errors=true --max-log-requests=40 --since=$(LOGS_SINCE) \
			-l app.kubernetes.io/instance=$(RELEASE_NAME) & pids="$$pids $$!"; \
		$(KUBECONFIG_ENV) kubectl logs -n $(NAMESPACE) -f --prefix=true --all-containers=true \
			--ignore-errors=true --max-log-requests=40 --since=$(LOGS_SINCE) \
			-l gratiamesh.io/mcp-sandbox=true & pids="$$pids $$!"; \
		trap 'kill $$pids 2>/dev/null' EXIT INT TERM; \
		wait $$pids; \
	fi

.PHONY: logs-api
logs-api: ## Logs del api (follow)
	$(KUBECONFIG_ENV) kubectl logs -n $(NAMESPACE) -l app.kubernetes.io/component=api -f

.PHONY: logs-worker
logs-worker: ## Logs del worker (follow)
	$(KUBECONFIG_ENV) kubectl logs -n $(NAMESPACE) -l app.kubernetes.io/component=worker -f

.PHONY: exec-api
exec-api: ## Shell en el pod del api
	$(KUBECONFIG_ENV) kubectl exec -n $(NAMESPACE) -it deploy/$(RELEASE_NAME)-api -- /bin/sh

.PHONY: exec-worker
exec-worker: ## Shell en el pod del worker
	$(KUBECONFIG_ENV) kubectl exec -n $(NAMESPACE) -it deploy/$(RELEASE_NAME)-worker -- /bin/sh

.PHONY: port-forward-api
port-forward-api: ## Port-forward del api a localhost:8080
	$(KUBECONFIG_ENV) kubectl port-forward -n $(NAMESPACE) svc/$(RELEASE_NAME)-api 8080:8080

.PHONY: port-forward-postgres
port-forward-postgres: ## Port-forward de postgres a localhost:5432
	$(KUBECONFIG_ENV) kubectl port-forward -n $(NAMESPACE) svc/$(RELEASE_NAME)-postgres 5432:5432

.PHONY: restart-api
restart-api: ## Reiniciar el deployment del api
	$(KUBECONFIG_ENV) kubectl rollout restart deploy/$(RELEASE_NAME)-api -n $(NAMESPACE)
	$(KUBECONFIG_ENV) kubectl rollout status deploy/$(RELEASE_NAME)-api -n $(NAMESPACE)

.PHONY: restart-worker
restart-worker: ## Reiniciar el deployment del worker
	$(KUBECONFIG_ENV) kubectl rollout restart deploy/$(RELEASE_NAME)-worker -n $(NAMESPACE)
	$(KUBECONFIG_ENV) kubectl rollout status deploy/$(RELEASE_NAME)-worker -n $(NAMESPACE)

# ============================================================================
# E2E (Playwright via port-forward)
# ============================================================================

E2E_ARGS ?=

.PHONY: test-e2e
test-e2e: ## Playwright E2E (port-forward API :8080 + embed)
	@$(MAKE_CMD) -C $(REPO_ROOT) frontend-embed
	@echo "==> Playwright E2E (port-forward $(RELEASE_NAME)-api → localhost:8080)..."
	@set -e; \
	$(KUBECONFIG_ENV) kubectl port-forward -n $(NAMESPACE) svc/$(RELEASE_NAME)-api 8080:8080 & \
	PF_PID=$$!; \
	trap 'kill $$PF_PID 2>/dev/null || true' EXIT INT TERM; \
	for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do \
		curl -sf http://localhost:8080/health >/dev/null 2>&1 && break; \
		sleep 2; \
	done; \
	curl -sf http://localhost:8080/health >/dev/null || (echo "API not ready on :8080"; exit 1); \
	cd $(REPO_ROOT)/gratia-frontend && PLAYWRIGHT_BASE_URL=http://localhost:8080 npx playwright test $(E2E_ARGS)

.PHONY: test-e2e-targeted
test-e2e-targeted: ## Playwright subset (E2E_ARGS='e2e/console/login.spec.ts')
	@$(MAKE_CMD) test-e2e E2E_ARGS="$(E2E_ARGS)"

# ============================================================================
# Helm operations
# ============================================================================

.PHONY: helm-lint-prod
helm-lint-prod: ## Validar chart con values-prod.yaml
	helm lint $(HELM_CHART) -f $(HELM_CHART)/values.yaml -f $(HELM_CHART)/values-prod.yaml

.PHONY: helm-lint
helm-lint: ## Validar el chart con helm lint
	helm lint $(HELM_CHART) -f $(HELM_CHART)/values.yaml -f $(HELM_CHART)/values-dev.yaml $(HELM_DEV_SETS)

.PHONY: helm-template
helm-template: ## Renderizar el chart (debug)
	helm template $(RELEASE_NAME) $(HELM_CHART) -n $(NAMESPACE) \
		-f $(HELM_CHART)/values-dev.yaml $(HELM_DEV_SETS) | less

.PHONY: helm-diff
helm-diff: ## Diff entre chart deployed y local (requiere helm-diff plugin)
	helm diff upgrade $(RELEASE_NAME) $(HELM_CHART) -n $(NAMESPACE) \
		-f $(HELM_CHART)/values-dev.yaml || true

.PHONY: helm-history
helm-history: ## Historial de releases
	$(KUBECONFIG_ENV) helm history $(RELEASE_NAME) -n $(NAMESPACE)
