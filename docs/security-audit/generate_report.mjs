#!/usr/bin/env node
/**
 * generate_report.mjs — Generate security audit report PDF (A4).
 *
 * Stack: Node >= 22 (native WebSocket) + Google Chrome headless via DevTools Protocol.
 * - Writes self-contained HTML (inline SVG charts) under docs/security-audit/
 * - Prints PDF via CDP with ~2cm margins and header/footer with title and page number.
 *
 * Usage:  node generate_report.mjs
 * Output: docs/security-audit/relatorio-auditoria-seguranca.pdf
 * Canonical English audit: docs/audits/security-audit-2026-07-16.md
 */
import { writeFile, mkdir, rm } from 'node:fs/promises';
import { spawn } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const OUT_HTML = path.join(__dirname, 'relatorio-auditoria-seguranca.html');
const OUT_PDF = path.join(__dirname, 'relatorio-auditoria-seguranca.pdf');

const PALETTE = {
  critica: '#B91C1C',
  alta: '#EA580C',
  media: '#D97706',
  baixa: '#2563EB',
  informativa: '#6B7280',
  positivo: '#059669',
};

// ---------------------------------------------------------------------------
// Dados da auditoria (verificados no código: caminho + linha + trecho)
// ---------------------------------------------------------------------------
const CAT1 = '1 · Banco sem tranca (isolamento)';
const CAT2 = '2 · Permissão no navegador';
const CAT3 = '3 · IDOR';
const CAT4 = '4 · Chaves expostas';
const CAT5 = '5 · Inputs sem tratamento (XSS)';

const findings = [
  // ----------------------------- CATEGORIA 1 -------------------------------
  {
    id: 'F-01',
    cat: CAT1,
    sev: 'alta',
    area: 'Isolamento / RBAC por recurso',
    where:
      'gratia-backend/internal/server/routes_knowledge.go:33, routes_agents.go:100, routes_llms.go:109, routes_sandboxes.go:29, routes_tools.go:164, routes_datasources.go:44',
    code: 'GET /api/v1/knowledge/{id}/documents        → deps.withAuth\nGET /api/v1/agents/{id}                       → deps.withAuth\nGET /api/v1/llm/providers                      → deps.withAuth\nGET /api/v1/sandboxes                          → deps.withAuth\nGET /api/v1/mcp/servers/{id}                   → deps.withAuth\nGET /api/v1/datasources/{id}                   → deps.withAuth',
    desc: 'O mecanismo de isolamento do projeto é somente RBAC por papel (withAuth/withAdmin) no router: o modelo de dados não possui coluna user_id/tenant/org em knowledge, knowledge_documents, datasources, data_retrievers, data_agents, agents, llm_providers, llms, tools, mcp_servers e sandboxes. Consequência: qualquer usuário autenticado (papel +withAuth+) lista/baixa/busca/inspeciona TODOS os recursos globais da instância, incluindo documentos corporativos de knowledge (conteúdo, preview, download), prompts de sistema de agentes, config de datasources/MCP e sandboxes.',
    exploit: 'Usuário não-admin com credencial válida executa GET /api/v1/knowledge/{id}/documents/{docId}/file e GET /api/v1/agents que devolve systemPrompt, knowledgeIds, tokenQuota, contextPolicy e toolIds (newAgentResponse). Não há mecanismo de ownership nem RLS equivalente.',
    refs: ['CAT1'],
  },
  {
    id: 'F-02',
    cat: CAT1,
    sev: 'media',
    area: 'Métricas agregadas para qualquer role',
    where: 'gratia-backend/internal/server/routes_dashboard.go:31-33; handlers/metrics_chat.go:26; handlers/metrics_overview.go',
    code: 's.registerRoute(GET, "/api/v1/metrics/chat",     deps.withAuth(...ChatMetrics))\ns.registerRoute(GET, "/api/v1/metrics/overview", deps.withAuth(...MetricsOverview))',
    desc: 'Métricas globais de uso (requests, tokens, unique_users, error_rate) são servidas para qualquer usuário autenticado. São agregações semowner, mas revelam volume operacional da plataforma e expõem dados de todos os usuários de forma agregada.',
    exploit: 'Qualquer usuário com conta consulta GET /api/v1/metrics/chat e obtém volume de tráfego e usuários únicos da instância inteira.',
    refs: ['CAT1'],
  },
  // ----------------------------- CATEGORIA 2 -------------------------------
  {
    id: 'F-03',
    cat: CAT2,
    sev: 'baixa',
    area: 'Gates de papel no frontend',
    where: 'gratia-frontend/src/components/layout/Sidebar.astro (links para todas as seções); sem lógica isAdmin canEdit na UI',
    code: '// Sidebar exibe links de gestão, configuração e sistema para qualquer\n// usuário logado; a ocultação por role não existe no cliente.',
    desc: 'O frontend NÃO esconde UI por papel: exibe menus de usuários, jobs, webhooks, sandboxes, settings para todos. A verificação equivalente existe e está correta no backend (withAdmin), portanto não há violação de segregação de privilégio via navegador. É um risco de engenharia social/confusão e aumenta a superfície de onde o servidor precisa bloquear (design permissivo), mas o backend cumpre a função de autorização.',
    exploit: 'Sem exploit direto. Recomendação defensiva: ocultar itens de menu por role e retornar 403 padronizado.',
    refs: ['CAT2'],
  },
  // ----------------------------- CATEGORIA 3 -------------------------------
  {
    id: 'F-04',
    cat: CAT3,
    sev: 'alta',
    area: 'IDOR — activity logs por ID',
    where: 'gratia-backend/internal/server/routes_dashboard.go:25; handlers/dashboard.go:239-306',
    code: 's.registerRoute(GET, "/api/v1/dashboard/activity/{id}", deps.withAuth(DashboardActivityDetail))\n\nrow, err := queries.GetUsageLogByID(ctx, id)   // dashboard.go:249\nout := activityDetailResponse{ UserID, UserEmail, UserName, Metadata: parsedMeta }',
    desc: 'GET /api/v1/dashboard/activity/{id} aceita qualquer UUID de log de uso e devolve o registro completo de QUALQUER usuário: user_id, user_email, user_name, model e metadata (preview de prompt, respostas, tool calls, finish_reason, mensagem de erro). Não há verificação de que o log pertence ao chamador nem exigência de papel admin — apenas autenticação.',
    exploit: 'Enumerando UUIDs, um usuário não-admin recupera histórico de prompts/respostas e identidade de outros usuários (exfiltração cross-user e possível PII).',
    refs: ['CAT3'],
  },
  {
    id: 'F-05',
    cat: CAT3,
    sev: 'media',
    area: 'Uso do LLM cross-user',
    where: 'gratia-backend/internal/server/routes_llms.go:204; handlers/llm_usage.go:38-122',
    code: 's.registerRoute(GET, "/api/v1/llm/{id}/usage", deps.withAuth(handlers.LLMUsage))\n\nuserLabel := row.UserEmail    // llm_usage.go:94 — nome/email de quem chamou o LLM',
    desc: 'GET /api/v1/llm/{id}/usage (withAuth) devolve estatísticas agregadas e as últimas N requisições daquele LLM, incluindo e-mail/nome de CADA usuário que o usou. É dado de outros usuários sem exigir admin, agravando o F-01 no plano de dados de uso.',
    exploit: 'Qualquer usuário tokeniza uma lista com identificação (e-mail/nome) de todos os consumidores daquele modelo e volumes de uso.',
    refs: ['CAT3'],
  },
  // ----------------------------- CATEGORIA 4 -------------------------------
  {
    id: 'F-06',
    cat: CAT4,
    sev: 'alta',
    area: 'Segredos hardcoded/default em Helm values',
    where:
      'deploy/k3s-dev/helm/gratiamesh/values.yaml; values-dev.yaml; values-prod.yaml; templates/api-secret.yaml:9-20; templates/bifrost.yaml:49-51',
    code: '# values.yaml / values-dev.yaml / values-prod.yaml\njwt.secret: "dev-only-not-secure-change-in-prod"   # 34 chars — PASSA a validação\nbifrost.encryptionKey: "changeme" / "changeme-prod-local"\npostgres.auth.password: "gratiamesh"\nstorage.secretKey: "gratia_dev_secret"\nmcpPublishKey: "dev-mcp-key" / "prod-local-mcp-key"\n\n# templates/api-secret.yaml injeta direto em Secret k8s:\nJWT_SECRET: {{ .Values.jwt.secret | default "dev-secret-change-in-prod" }}',
    desc: 'Os charts Helm trazem secrets de ambiente (JWT, chave de cifra do Bifrost, senha do Postgres, secret do S3, chave de publicação MCP) com defaults públicos conhecidos. JWT: os defaults com 34 e 39 caracteres passam a validação mínima de 32 (jwt.go:47), e o NewTokenService só rejeita um único valor (gratia-dev-secret) — portanto um deploy em produção que não sobrescreva roda com JWT_SECRET público conhecido → qualquer atacante pode forjar JWTs com papel admin.',
    exploit: 'helm install sem override => JWT_SECRET público conhecido. Assinatura de tokens HS256 (jwt.go:116-123) com segredo adivinhável/comum viabiliza forjar token role=admin para qualquer user_id.',
    refs: ['CAT4'],
  },
  {
    id: 'F-07',
    cat: CAT4,
    sev: 'media',
    area: 'Fallback de chave MCP em dev permitido na aplicação',
    where: 'gratia-backend/internal/handlers/sandboxes.go:56-90 (MCPInternalKeyMiddleware, resolveMCPPublishKey)',
    code: 'func resolveMCPPublishKey() string {\n  if k := os.Getenv("GRATIA_MCP_PUBLISH_KEY"); k != "" { return k }\n  if allowInsecureMCPPublishKey() { return "dev-mcp-key" }\n  return ""\n}\n// APP_ENV in {"development","dev","local","test"} => true',
    desc: 'Se GRATIA_MCP_PUBLISH_KEY estiver ausente e APP_ENV for dev/local/test, a aplicação usa um default público ("dev-mcp-key"). Em ambientes de dev compartilhados ou por erro de config, qualquer um que conheça o default publica MCP snapshots via rota com MCPInternalKeyMiddleware.',
    exploit: 'Necessita falta de env var + APP_ENV dev. Eleva o risco de exposição do F-06 no meio do caminho.',
    refs: ['CAT4'],
  },
  {
    id: 'F-08',
    cat: CAT4,
    sev: 'media',
    area: 'Validação de startup parcial (fail-closed incompleto)',
    where: 'gratia-backend/internal/auth/jwt.go:37-48; internal/server/server.go:131-134',
    code: 'switch {\ncase secret == "":\n  return nil, errors.New("JWT_SECRET is required")\ncase secret == devJWTSecret:                     // só este valor\n  return nil, errors.New("... known development default")\ncase len(secret) < MinJWTSecretLength:           // >= 32\n  ...}\n// startups com "dev-only-not-secure-change-in-prod" (34) são aceitos',
    desc: 'O serviço falha ao arrancar sem JWT_SECRET (bom), mas o conjunto de rejeição é uma lista de um único valor. Defaults públicos dos charts (34/39 chars) passam e só a ausência/curto gera erro. Falta também validação de startup para Bifrost encryption key, senha do Postgres e storage secret.',
    exploit: 'Deploy com default de chart conhecido roda em produção silenciosamente.',
    refs: ['CAT4'],
  },
  {
    id: 'F-09',
    cat: CAT4,
    sev: 'baixa',
    area: 'Credenciais padrão de seed e DB',
    where: 'migrations/00001... (seed user root/root); deploy/charts (postgres:5432 gratiamesh/gratiamesh); README/DEPLOY (docs)',
    code: '# docs e .env.example documentam uso inicial:\nroot / root   (usuário seed — documentado para ROTAR)\npostgres gratiamesh:gratiamesh',
    desc: 'Credencial de seed root/root e senha do Postgres gratiamesh/gratiamesh são públicas e fáceis de esquecer em ambiente real. A documentação avisa para rotar, mas não há política de forçar rotação do seed user nem senha do banco.',
    exploit: 'Instância exposta com seed não rotado => acesso admin completo em produção.',
    refs: ['CAT4'],
  },
  {
    id: 'F-10',
    cat: CAT4,
    sev: 'informativa',
    area: 'Histórico git e bundle do frontend',
    where: 'Busca por sk-*, sk-ant-, sk-or-v1, ghp_, glpat-, AKIA em todo o repo, histório git (git log -S pickaxe) e docs/security-audit',
    code: 'Nenhum segredo real encontrado. Apenas fixtures de teste\n(gratia-backend/internal/configbundle/scope_test.go:218) e placeholders\n(.env.example:3-6, ARCHITECTURE.md:44).',
    desc: 'Verificação abrangente não encontrou chaves de API reais commitadas no histórico nem no bundle JS. A redação (redact.go) e os testes de crypto são os únicos pontos onde strings parecidas com chave aparecem (para validar redação/cifra).',
    exploit: 'Ponto verificado positivo; manter política de gitignore (.env) e considerar secret-scanning (gitleaks) em CI.',
    refs: ['CAT4'],
  },
  // ----------------------------- CATEGORIA 5 -------------------------------
  {
    id: 'F-11',
    cat: CAT5,
    sev: 'alta',
    area: 'XSS refletido — Toast global',
    where: 'gratia-frontend/src/components/ui/Toast.astro:119-178, especialmente 151-153',
    code: 'const toast = document.createElement("div");\ntoast.className = "gm-toast gm-toast--" + type;\n...\ntoast.innerHTML = `\n  <span class="gm-toast__icon">${icons[type] || icons.info}</span>\n  <span style="flex:1;min-width:0;">${message}</span>\n  ...`;   // message sem escaping',
    desc: 'window.gmToast é montada no BaseLayout e usada por toda a UI com dados de erro vindos da API (ex.: assistant-widget envia err.message que inclui data.error do servidor; uploads/erros de fetch/chat). A mensagem é interpolada em innerHTML sem escape. Se o backend refletir de volta texto controlado pelo usuário num erro (ex.: nome de arquivo inválido, payload de erro), o payload <>script<> roda no contexto de qualquer usuário (inclusive admin).',
    exploit: 'Entrada do usuário refletida em mensagem de erro -> insertion de HTML/script. Ausência de CSP script-src (F-12) facilita a execução.',
    refs: ['CAT5'],
  },
  {
    id: 'F-12',
    cat: CAT5,
    sev: 'media',
    area: 'CSP insuficiente',
    where: 'gratia-backend/internal/middleware/security_headers.go:13-27',
    code: 'h.Set("Content-Security-Policy", "frame-ancestors \u0027none\u0027")\n// sem script-src / object-src / base-uri / style-src',
    desc: 'A CSP atual só bloqueia framing (frame-ancestors). Não há script-src, object-src nem base-uri; a UI usa muito inline <script>. Isso elimina o melhor controle de mitigação de XSS do navegador e agrava qualquer vetor de script injetado no DOM (como o F-11).',
    exploit: 'Sem CSP, browsers executam qualquer script injetado sem restrição de origem.',
    refs: ['CAT5'],
  },
  {
    id: 'F-13',
    cat: CAT5,
    sev: 'media',
    area: 'Markdown da assistant-widget aceita URLs javascript:/data:',
    where: 'gratia-frontend/public/lib/v2/assistant-widget.js:36-131 (md/mdInline), especialmente :128',
    code: 'mdInline(s) {\n  return String(s||\u0027\u0027)\n    .replace(/`([^`]+)`/g, "<code>$1</code>")\n    ...\n    .replace(/\\[([^\\]]+)\\]\\(([^)]+)\\)/g,\n      \u0027<a href="$2" target="_blank" rel="noopener">$1</a>\u0027);   // aceita qq esquema',
    desc: 'O escapa prévio evita HTML direto, mas o regex de link aceita qualquer esquema de URL ([^)]+). [clique](javascript:alert(1)) e [x](data:text/html;base64,...) geram âncoras executáveis. A widget é gateada para admins (probe, linha 160), mas mensagens do agente/LLM podem conter tal markdown.',
    exploit: 'É preciso um agente/LLM ou entrada já na sessão produzir a string. Severidade média (admin-only + gate), mas vetor real de XSS no console.',
    refs: ['CAT5'],
  },
  {
    id: 'F-14',
    cat: CAT5,
    sev: 'baixa',
    area: 'Confiança em X-Forwarded-For sem proxy confiável',
    where: 'gratia-backend/internal/handlers/hooks_inbound.go:241 (clientIP); handlers/chat_log.go (clientIPFromRequest)',
    code: 'func clientIP(r *http.Request) string {\n  if xff := r.Header.Get("X-Forwarded-For"); xff != "" { ... }  // confia no header',
    desc: 'As allowlists de IP dos webhooks inbound (e o log) usam o X-Forwarded-For sem validar que a requisição passou por um proxy que sobrescreve o header. Se o ingress não sanitizar ou houver acesso direto à API, um atacante falsifica o header para burlar allowlist.',
    exploit: 'Condicional ao deployment: Traefik normalmente sobrescreve XFF; risco real quando a API é exposta vencendo uma rede não confiável.',
    refs: ['CAT5'],
  },
];

// Pontos verificados e CORRETOS (pontos fortes) — evidência de cobertura.
const strengths = [
  {
    title: 'Ownership verificado em objetos de chat/responses/agent-runs',
    where: 'handlers/chat_sessions.go, chat_messages_ops.go, chat_messages_enhanced.go, chat_attachments.go, responses_lifecycle.go, agents.go',
    evidence:
      'requireSessionOwner / requireSessionAndUser (validate uid === session.UserID); messages validam SessionID+UserID;\nGetResponse/DeleteResponse usam responsesUserID; GetAgentRun valida uid != run.UserID.',
  },
  {
    title: 'Rotas administrativas protegidas por withAdmin em toda a superfície escrita/gestão',
    where: 'routes_users.go, routes_settings.go, routes_admin.go, routes_webhooks.go, routes_providers.go, routes_auth.go, routes_sandboxes.go (escritas)',
    evidence:
      'Create/Update/Delete de users, API keys, app-settings, branding, jobs/DLQ, exports, webhooks (management), providers, keys, configuração de sandbox/tools/agents/knowledge/datasources/data-agents/MCP e LLM => deps.withAdmin.',
  },
  {
    title: 'Auth JWT fail-closed sem fallback de dev',
    where: 'auth/jwt.go:34-49',
    evidence:
      'NewTokenService falha sem segredo, rejeita segredo curto (<32) e o default conhecido "gratia-dev-secret"; sem dev fallback. HS256 com método verificado (jwt.go:116-123).',
  },
  {
    title: 'Redação de credenciais nas respostas de provider/datasource/knowledge',
    where: 'handlers/llm_provider.go:276-291; datasources/config_secrets.go; handlers/datasource_response.go; GetKnowledgeDetail',
    evidence:
      'newLLMProviderResponse só expõe has_api_key; RedactConfigJSON remove password/aws_secret/user_pat/private_key; respostas de datasource/knowledge não devolvem credenciais S3 em claro (blank-on-update preserva e não vaza).',
  },
  {
    title: 'Webhooks inbound protegidos por HMAC + allowlist de IP + rate limit',
    where: 'handlers/hooks_inbound.go; server/routes_webhooks.go',
    evidence:
      'Verificação de assinatura HMAC de payload, IP allowed list, rate limiter e idempotência antes de despachar ao agente; placeholderUserID determinístico para webhooks anônimos.',
  },
  {
    title: 'Renderização de markdown segura no fluxo de chat end-user',
    where: 'gratia-frontend/src/pages/app/index.astro:509-540 (renderMarkdown, escapeHTML)',
    evidence:
      'Escape de & < > " \u0027 antes de qualquer transformação e link regex restrito a (https?://). Referência de boas práticas para os demais pontos de renderização.',
  },
  {
    title: 'Headers de segurança base emitidos em todas as respostas',
    where: 'middleware/security_headers.go:13-27',
    evidence:
      'X-Content-Type-Options: nosniff, X-Frame-Options: DENY, Referrer-Policy, Permissions-Policy e HSTS condicional HTTPS (limitação: CSP só frame-ancestors — ver F-12).',
  },
  {
    title: 'Histórico git e bundle sem segredos reais',
    where: 'varredura completa + git log -S pickaxe',
    evidence:
      'Nenhuma chave de API real commitada (apenas fixtures de teste/placeholders). Política .gitignore de .env consistente (F-10).',
  },
];

// Recomendações priorizadas
const recommendations = [
  {
    prio: 'P1',
    title: 'Introduzir isolamento efetivo por tenant/owner',
    sev: 'alta',
    body: 'Adicionar coluna owner_tenant(user_id ou organization_id) nas tabelas globais (knowledge, knowledge_documents, agents, datasources, data_agents, llm_providers, mcp_servers, sandboxes) via migração Goose, e filtrar listas/detalhes/search/download pelo owner do chamador. Para instâncias single-tenant, restringir esses reads a admin em vez de any authenticated user.',
  },
  {
    prio: 'P1',
    title: 'Remover defaults de segredo dos charts e fail-closed seu uso',
    sev: 'alta',
    body: 'Eliminar defaults públicos de JWT/Bifrost/Postgres/S3/MCP nos Helm values; exigir override explícito (required) para valores de produção; ampliar a validação de startup do JWT para rejeitar qualquer segredo listado como default público e falhar se GRATIA_MCP_PUBLISH_KEY faltar em produção.',
  },
  {
    prio: 'P1',
    title: 'Corrigir XSS refletido do Toast e reforçar CSP',
    sev: 'alta',
    body: 'Escapar message no gmToast (textContent) e sanear toda entrada vinda da API antes de injetar innerHTML; adicionar CSP com script-src self + hash/nonce para os inline scripts, object-src \u0027none\u0027 e base-uri \u0027self\u0027.',
  },
  {
    prio: 'P2',
    title: 'Restringir dashboard activity e LLM usage a admin',
    sev: 'media',
    body: 'Mover GET /api/v1/dashboard/activity/{id}, /stats, /metrics/chat, /metrics/overview e /llm/{id}/usage para deps.withAdmin (ou filtrar por ownership quando o propósito for self-service).',
  },
  {
    prio: 'P2',
    title: 'Sanear renderização markdown da assistant-widget',
    sev: 'media',
    body: 'Restringir o regex de URL das âncoras a esquemas permitidos (https?://, mailto:) e salvar um allowlist de hosts; aplicar os mesmos cuidados de app/index.astro.renderMarkdown.',
  },
  {
    prio: 'P3',
    title: 'Validar X-Forwarded-For contra proxy confiável',
    sev: 'baixa',
    body: 'Configurar trusted proxy (Forwarded/X-Forwarded-For gerado pelo ingress) e nunca confiar no header quando a origem não for a rede do proxy; documentar requisito no runbook de deploy.',
  },
  {
    prio: 'P3',
    title: 'Gates de role no frontend (defesa em profundidade)',
    sev: 'baixa',
    body: 'Ocultar itens de menu admin por role (me.role) e padronizar resposta 403 no backend. Não substitui o controle no servidor, mas reduz superfície e confusão.',
  },
];

// Issues para o GitHub (agrupadas para evitar spam)
const issues = [
  {
    n: 1,
    title: '[Segurança] Ausência de isolamento por tenant/owner nos recursos globais — leitura por qualquer usuário autenticado',
    labels: 'security, alta',
    problem:
      'O modelo de dados não possui user_id/tenant nas tabelas knowledge, knowledge_documents, agents, datasources, data_retrievers, data_agents, llm_providers, mcp_servers e sandboxes. O router protege as rotas READ com deps.withAuth (apenas autenticação), não com admin nem com filtro por owner. Assim, qualquer usuário não-admin autenticado pode listar, baixar e buscar o conteúdo de TODOS os recursos da instância.\n\nPor que é explorável: basta uma credencial válida de usuário comum. Em uma instância com usuários não confiáveis ou sem isolamento multi-org, documentos corporativos de knowledge, prompts de agentes e configurações de datasource/MCP ficam acessíveis.',
    impact:
      'Exposição de dado corporativo/PII, perda de confidencialidade, impossibilidade de multi-tenancy.',
    evidence:
      'routes_knowledge.go:33 (GET /knowledge/{id}/documents → withAuth) e :147-155 (GET /knowledge/{id} → withAuth); routes_agents.go:98-110 (GET /agents/{id} → withAuth); handlers/agents_response.go:63-96 (newAgentResponse expõe systemPrompt, knowledgeIds, tokenQuota, contextPolicy, toolIds); knowledge_documents.go:215-247 (download sem ownership); routes_tools.go:141-176 (mcp servers withAuth); routes_sandboxes.go:29-67.',
    fix: 'Migração Goose adicionando owner/tenant às tabelas globais; filtragem por owner nas queries sqlc; para instâncias single-tenant, restringir leituras a admin.',
    ac:
      '- [ ] Migração com owner_id/tenant_id nas tabelas globais\n- [ ] Listas/detalhe/search/download filtram por owner\n- [ ] Um usuário não-admin não vê recursos de outro tenant (teste e2e)\n- [ ] Docs de isolamento atualizados em AGENTS.md/ARCHITECTURE.md',
  },
  {
    n: 2,
    title: '[Segurança] IDOR: GET /api/v1/dashboard/activity/{id} expõe logs de uso cross-user (e-mails e prompts)',
    labels: 'security, alta',
    problem:
      'DashboardActivityDetail busca por ID de log via GetUsageLogByID sem verificar ownership nem exigir admin. Retorna user_id, user_email, user_name e metadata com preview de prompts/respostas de qualquer usuário.\n\nPor que é explorável: UUIDs de usage_log podem ser enumerados; qualquer usuário autenticado obtém histórico e identidade de outros usuários.',
    impact: 'Exfiltração de prompts/respostas (dado sensível) e PII com papel não-admin.',
    evidence:
      'routes_dashboard.go:25 (withAuth em /dashboard/activity/{id}); dashboard.go:239-306 (GetUsageLogByID → activityDetailResponse{UserEmail, UserName, Metadata}).',
    fix: 'Mover a rota para withAdmin OU validar que o log pertence ao chamador quando o uso for self-service.',
    ac:
      '- [ ] Rotas de activity/detail exigem admin ou ownership\n- [ ] Teste: usuário B recebe 403/404 ao consultar log do usuário A\n- [ ] Teste e2e no dashboard',
  },
  {
    n: 3,
    title: '[Segurança] XSS refletido no Toast global (innerHTML sem escape)',
    labels: 'security, alta',
    problem:
      'window.gmToast insere a mensagem (muitas vezes err.message/data.error vindos da API, controlados ou refletidos) direto em toast.innerHTML sem escaping. Em combinação com CSP fraca, qualquer texto controlado pelo usuário que apareça numa mensagem de erro vira vetor de script no contexto do app.\n\nPor que é explorável: erros de upload/chat/fetch refletem entradas como nome de arquivo ou payload; <img onerror> ou <script> são executados.',
    evidence:
      'Toast.astro:151-153 (innerHTML com ${message}); assistant-widget.js (notify → gmToast com err.message); BaseLayout monta o Toast em todas as páginas.',
    fix: 'Usar textContent para a mensagem ou escapar com a função escapeHtml do projeto; adicionar CSP script-src.',
    impact: 'Execução de script no contexto do usuário logado (possivelmente admin), roubo de sessão/credenciais, keylogging.',
    ac:
      '- [ ] message renderizada via textContent (testes com payloads <>/img onerror)\n- [ ] CSP script-src self+nonce/hash ativa no backend\n- [ ] Playwright assertando ausência de execução de script injetado',
  },
  {
    n: 4,
    title: '[Segurança] Defaults de segredos nos Helm charts passam a validação de startup (JWT, Bifrost, MCP)',
    labels: 'security, alta',
    problem:
      'values.yaml/values-dev.yaml/values-prod.yaml contêm jwt.secret, bifrost.encryptionKey, postgres.auth.password, storage.secretKey e mcpPublishKey com valores públicos conhecidos. Os defaults de JWT (34/39 chars) superam o mínimo de 32 e o NewTokenService só rejeita o valor "gratia-dev-secret" — logo um deploy de produção sem override roda com assinatura JWT pública.\n\nPor que é explorável: executar helm install sem personalizar => qualquer um conhece o segredo e pode forjar JWTs HS256 com role=admin.',
    evidence:
      'values-prod.yaml (jwt.secret "prod-local-change-me-before-real-deploy"; bifrost.encryptionKey "changeme-prod-local"; mcpPublishKey "prod-local-mcp-key"); templates/api-secret.yaml:9-20; templates/bifrost.yaml:49-51; auth/jwt.go:37-48; sandboxes.go:56-90 (fallback "dev-mcp-key").',
    fix: 'required nos templates para valores de produção; remover defaults públicos; validação de startup com lista de valores proibidos; documentar geração via helm-gen da CLI.',
    impact: 'Comprometimento total da instância (auth por forjamento de token), cifra Bifrost quebrada, senha do banco pública.',
    ac:
      '- [ ] Nenhum secret default público presente em values de prod\n- [ ] Instalação sem secrets falha com erro claro\n- [ ] Teste: JWT_SECRET idêntico a qualquer default é rejeitado no boot\n- [ ] GRATIA_MCP_PUBLISH_KEY obrigatória fora de dev',
  },
  {
    n: 5,
    title: '[Segurança] Renderização markdown da assistant-widget aceita javascript:/data: nas âncoras (XSS)',
    labels: 'security, média',
    problem:
      'mdInline constrói <a href="$2"> com regex aceitando qualquer esquema ([^)]+). Markdown do tipo [clique](javascript:alert(document.cookie)) vira âncora executável. A widget é admin-gated, mas o conteúdo vem de agentes/LLMs.\n\nPor que é explorável: um agente (ou prompt injection via RAG) que devolva markdown com link javascript: executa script no contexto de sessões admin.',
    impact:
      'Execução de script no console de administração (contexto admin).',
    evidence: 'assistant-widget.js:123-130 (mdInline) e :36-131 (md).',
    fix: 'Restringir esquemas a https?:// e mailto: (whitelist) e escapá-los; reutilizar o renderMarkdown de app/index.astro.',
    ac:
      '- [ ] Links com javascript:/data: não geram âncora\n- [ ] Teste unitário do renderer com payloads maliciosos\n- [ ] Teste e2e da widget',
  },
  {
    n: 6,
    title: '[Segurança] CSP insuficiente — sem script-src/object-src/base-uri',
    labels: 'security, média',
    problem:
      'A CSP emitida só cobre frame-ancestors. Sem script-src nem object-src, navegadores executam qualquer script injetado/DOM-based.\n\nPor que é explorável: neutraliza o controle que melhor mitiga os vetores de XSS existentes (F-11/F-13).',
    impact: 'Sem CSP, browsers executam script injetado sem restrição (XSS viável).',
    evidence: 'middleware/security_headers.go:25 (Content-Security-Policy: frame-ancestors \u0027none\u0027).',
    fix: 'Adicionar script-src self com nonce/hash para os inline scripts Astro; object-src none; base-uri self; frame-ancestors none.',
    ac:
      '- [ ] CSP com script-src emitida (teste curl)\n- [ ] UI continua funcional (regressão e2e)\n- [ ] Violations reportadas/sem erros de console',
  },
  {
    n: 7,
    title: '[Segurança] Métricas agregadas e uso LLM expõem dados cross-user com withAuth',
    labels: 'security, média',
    problem:
      'GET /api/v1/metrics/chat, /metrics/overview e GET /api/v1/llm/{id}/usage são withAuth. O último devolve e-mail/nome dos usuários que usaram o LLM.\n\nPor que é explorável: qualquer usuário de conta observa volumes e identidades de toda a plataforma.',
    impact: 'Vazamento de PII e inteligência operacional para papéis não-admin.',
    evidence: 'routes_dashboard.go:31-33; routes_llms.go:204; handlers/llm_usage.go:94 (userLabel = row.UserEmail).',
    fix: 'Restringir a admin ou filtrar por owner quando self-service; agregar sem PII para não-admin.',
    ac:
      '- [ ] Rotas de métricas/usage exigem admin (ou ownership)\n- [ ] Teste de acesso não-admin retorna 403\n- [ ] E2E atualizado',
  },
  {
    n: 8,
    title: '[Segurança] Fallback da chave MCP "dev-mcp-key" aceito quando APP_ENV é dev/local/test',
    labels: 'security, média',
    problem:
      'resolveMCPPublishKey retorna "dev-mcp-key" se GRATIA_MCP_PUBLISH_KEY estiver ausente e o ambiente for development/dev/local/test. Ambientes de dev compartilhados (ou config errada) deixam a rota de publicação de MCP aberta com chave conhecida.\n\nPor que é explorável: conhecer o default permite publicar/consumir MCP snapshots.',
    impact: 'Publicação não autorizada de sandboxes MCP com chave conhecida.',
    evidence: 'handlers/sandboxes.go:56-90.',
    fix: 'Exigir chave explícita também em dev/local quando houver tráfego não confiável; gerar por padrão (make secrets-init) e validar força mínima.',
    ac:
      '- [ ] Sem env var, serviço falha ou usa chave forte aleatória\n- [ ] Testes que validam APP_ENV em prod não aceitam fallback',
  },
  {
    n: 9,
    title: '[Segurança] Allowlist de IP de webhooks confia em X-Forwarded-For sem proxy confiável',
    labels: 'security, baixa',
    problem:
      'clientIP (hooks_inbound) usa o header X-Forwarded-For para decidir a allowlist de IP. Se a API for acessível fora de um ingress que sobrescreve o header, o atacante falsifica o IP e burla a allowlist.',
    impact: 'Execução de webhooks de IPs não autorizados (forwarding para agente/LMs).',
    evidence: 'handlers/hooks_inbound.go:241; handlers/chat_log.go (clientIPFromRequest).',
    fix: 'Só confiar em XFF após proxy confiável (RemoteAddr); configurar ingress para sobrescrever; documentar.',
    ac:
      '- [ ] clientIP ignora XFF quando origem não é o proxy\n- [ ] Teste com XFF spoofed retorna 403\n- [ ] Runbook de deploy documenta exigência',
  },
  {
    n: 10,
    title: '[Segurança] UI mostra menus de administração a todos os usuários (design permissivo)',
    labels: 'security, baixa',
    problem:
      'Sidebar e páginas v2 não ocultam por role; qualquer usuário logado vê os atalhos de users/jobs/webhooks/sandboxes/settings. O backend bloqueia com withAdmin (correto), mas a superfície é confusa e dificulta operação.',
    impact: 'Baixo risco de segurança; melhora de controle superficial e engenharia social.',
    evidence: 'gratia-frontend/src/components/layout/Sidebar.astro; V2Layout.astro.',
    fix: 'Ocultar itens por me.role; padronizar 403; manter autorização no servidor.',
    ac:
      '- [ ] Menus sensíveis ocultos para role não-admin\n- [ ] Backend continua retornando 403 (authorização no servidor)',
  },
];

// ---------------------------------------------------------------------------
// Helpers de HTML
// ---------------------------------------------------------------------------
function esc(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}
function nl2br(s) {
  return esc(s).replace(/\n/g, '<br/>');
}
function chip(sev) {
  const p = PALETTE[sev];
  return `<span class="chip" style="background:${p}1a;color:${p};border-color:${p}55">${sev.toUpperCase()}</span>`;
}

// Donut chart (SVG) por severidade
function donutChart(counts) {
  const total = Object.values(counts).reduce((a, b) => a + b, 0);
  const R = 78;
  const C = 2 * Math.PI * R;
  const order = ['critica', 'alta', 'media', 'baixa', 'informativa'];
  let acc = 0;
  const segs = order
    .map((k) => {
      const v = counts[k] || 0;
      const frac = total ? v / total : 0;
      const dash = frac * C;
      const offset = -acc * C;
      acc += frac;
      if (v === 0) return '';
      return `<circle class="donut-seg" cx="50%" cy="50%" r="${R}" stroke="${PALETTE[k]}"
        stroke-dasharray="${dash.toFixed(2)} ${(C - dash).toFixed(2)}"
        stroke-dashoffset="${offset.toFixed(2)}" stroke-width="26" fill="none"/>`;
    })
    .join('');
  return `<div class="chart-row">
    <svg viewBox="0 0 220 220" class="donut" role="img" aria-label="Gráfico de rosca por severidade">
      <circle cx="110" cy="110" r="${R}" fill="none" stroke="#0f172a14" stroke-width="26"/>
      ${segs}
      <text x="110" y="106" text-anchor="middle" class="donut-label">${total}</text>
      <text x="110" y="124" text-anchor="middle" class="donut-sub">achados</text>
    </svg>
    <div class="legend">
      ${order.map((k) => `<div class="legend-item"><span class="swatch" style="background:${PALETTE[k]}"></span>${k[0].toUpperCase() + k.slice(1)}: <b>${counts[k]}</b></div>`).join('')}
    </div>
  </div>`;
}

// Bar chart por categoria (empilhado por severidade)
function barChart(byCat) {
  const cats = Object.keys(byCat);
  const sevs = ['critica', 'alta', 'media', 'baixa', 'informativa'];
  const maxTotal = Math.max(...cats.map((c) => Object.values(byCat[c]).reduce((a, b) => a + b, 0)));
  const W = 46;
  const GAP = 26;
  const H = 170;
  const totalW = cats.length * W + (cats.length - 1) * GAP;
  const labelH = 72;
  const svgH = H + labelH;

  const bars = cats
    .map((c, i) => {
      const counts = byCat[c];
      let accPct = 0;
      let segs = '';
      sevs.forEach((sev) => {
        const v = counts[sev];
        if (!v) return;
        const h = (v / maxTotal) * H;
        const y = H - (accPct + v / maxTotal) * H;
        accPct += v / maxTotal;
        segs += `<rect x="${i * (W + GAP)}" y="${y.toFixed(1)}" width="${W}" height="${h.toFixed(1)}"
          fill="${PALETTE[sev]}" rx="2"><title>${c}: ${sev} = ${v}</title></rect>`;
      });
      const px = i * (W + GAP) + W / 2;
      const [num, rest] = c.split(' \u00b7 ');
      const words = rest.split(' ');
      const halves =
        words.length <= 1
          ? [rest, '']
          : [words.slice(0, Math.ceil(words.length / 2)).join(' '), words.slice(Math.ceil(words.length / 2)).join(' ')];
      return `${segs}
        <text x="${px}" y="${H + 12}" text-anchor="middle" class="bar-label">${esc(num + ' \u00b7 ' + halves[0])}</text>
        ${halves[1] ? `<text x="${px}" y="${H + 26}" text-anchor="middle" class="bar-label">${esc(halves[1])}</text>` : ''}
        <text x="${px}" y="${H + 42}" text-anchor="middle" class="bar-total">${Object.values(counts).reduce((a, b) => a + b, 0)}</text>`;
    })
    .join('');

  return `<svg viewBox="0 0 ${totalW} ${svgH}" width="100%" class="barchart" role="img" aria-label="Gráfico de barras por categoria">
    ${bars}
  </svg>
  <div class="legend legend-l">${sevs.map((k) => `<div class="legend-item"><span class="swatch" style="background:${PALETTE[k]}"></span>${k}</div>`).join('')}</div>`;
}

function findingTable(items) {
  const rows = items
    .map(
      (f) => `<tr>
      <td class="nowrap">${chip(f.sev)}</td>
      <td class="loc">${esc(f.where)}</td>
      <td><div class="fdesc">${esc(f.desc)}</div>
          <pre class="fsnip">${esc(f.code)}</pre></td>
    </tr>`
    )
    .join('');
  return `<table class="find-table"><thead><tr><th>Severidade</th><th>Arquivo : linha</th><th>Descrição</th></tr></thead><tbody>${rows}</tbody></table>`;
}

// ---------------------------------------------------------------------------
// Cálculos agregados
// ---------------------------------------------------------------------------
const sevCounts = { critica: 0, alta: 0, media: 0, baixa: 0, informativa: 0 };
const catShort = (cat) => cat.split(' \u00b7 ')[0] + ' \u00b7 ' + cat.split(' \u00b7 ')[1];
const byCat = {};
for (const f of findings) {
  sevCounts[f.sev]++;
  const k = catShort(f.cat);
  if (!byCat[k]) byCat[k] = { critica: 0, alta: 0, media: 0, baixa: 0, informativa: 0 };
  byCat[k][f.sev]++;
}
const byCatKeys = Object.keys(byCat);

// ---------------------------------------------------------------------------
// Página de Issues para o GitHub (blocos delimitados)
// ---------------------------------------------------------------------------
const issueBlocks = issues
  .map(
    (ise, i) => `<div class="issue">
      <div class="issue-head"><span class="issue-num">ISSUE ${ise.n}</span>
      <div class="issue-title">${esc(ise.title)}</div>
      <span class="issue-labels">Labels sugeridas: <code>${esc(ise.labels)}</code></span></div>
      <p><b>Problema e por que é explorável:</b><br/>${nl2br(ise.problem)}</p>
      <p><b>Evidência (arquivo:linha):</b><br/><pre>${esc(ise.evidence)}</pre></p>
      ${ise.impact ? `<p><b>Impacto:</b><br/>${esc(ise.impact)}</p>` : ''}
      <p><b>Sugestão de correção:</b><br/>${esc(ise.fix)}</p>
      <p><b>Critérios de aceite:</b></p>
      <pre>${esc(ise.ac)}</pre>
      <div class="issue-hr">--- FIM ISSUE ${ise.n} ---</div>
    </div>`
  )
  .join('');

// ---------------------------------------------------------------------------
// HTML
// ---------------------------------------------------------------------------
const today = new Date();
const when = today.toLocaleDateString('pt-BR', { day: '2-digit', month: 'long', year: 'numeric' });

const html = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
<meta charset="utf-8"/>
<title>Relatório de Auditoria de Segurança — GratiaMesh</title>
<style>
  @page {
    size: A4;
    margin: 20mm 18mm 20mm 18mm;
  }
  * { box-sizing: border-box; }
  body { font-family: "DejaVu Sans", "Segoe UI", Arial, sans-serif; color: #0f172a; margin: 0; font-size: 9.6pt; line-height: 1.45; }
  h1 { font-size: 21pt; }
  h2 { font-size: 14pt; color: #0f172a; border-bottom: 2.5px solid #0f172a; padding-bottom: 4px; margin: 26px 0 10px; }
  h3 { font-size: 11pt; margin: 16px 0 6px; color: #1e293b; }
  p { margin: 6px 0; }
  code { background: #f1f5f9; border-radius: 3px; padding: 0 4px; font-family: "DejaVu Sans Mono", monospace; font-size: 8.6pt; }
  pre { background: #0f172a; color: #e2e8f0; border-radius: 6px; padding: 8px 10px; font-family: "DejaVu Sans Mono", monospace; font-size: 7.8pt; line-height: 1.4; white-space: pre-wrap; word-break: break-word; margin: 6px 0; }
  table { border-collapse: collapse; width: 100%; margin: 8px 0; }
  th { text-align: left; background: #0f172a; color: #fff; padding: 6px 8px; font-size: 8.6pt; }
  td { border: 1px solid #e2e8f0; padding: 6px 8px; vertical-align: top; font-size: 8.8pt; }
  td.loc { font-family: "DejaVu Sans Mono", monospace; font-size: 7.6pt; color: #334155; width: 34%; }
  .nowrap { white-space: nowrap; }
  .find-table td, .find-table th { font-size: 8.2pt; }
  .find-table tr { page-break-inside: avoid; }
  .fsnip { margin: 6px 0 0; font-size: 7.2pt; }
  .fdesc { margin: 0; }

  .chip { display: inline-block; border: 1px solid; border-radius: 999px; padding: 2px 8px; font-size: 7.2pt; font-weight: 700; letter-spacing: .3px; }
  .cover { text-align: center; padding-top: 40mm; page-break-after: always; }
  .cover .proj { font-size: 26pt; font-weight: 800; color: #0f172a; margin: 10px 0 2px; }
  .cover .sub { font-size: 12.5pt; color: #475569; margin-bottom: 30px; }
  .cover .meta { display: inline-block; text-align: left; font-size: 10pt; color: #334155; border-top: 1px solid #cbd5e1; padding-top: 14px; margin-top: 18px; min-width: 400px; }
  .cover .meta b { color: #0f172a; }
  .cover .meta div { margin-bottom: 8px; }
  .cover .palette { margin-top: 26px; font-size: 8.6pt; color: #64748b; }
  .cover .palette .sw { display: inline-block; width: 12px; height: 12px; border-radius: 3px; margin: 0 4px -2px 12px; }

  .chart-row { display: flex; align-items: center; gap: 26px; margin: 10px 0 4px; page-break-inside: avoid; }
  .donut { width: 210px; height: 210px; flex: 0 0 210px; }
  .donut-label { font-size: 20pt; font-weight: 800; fill: #0f172a; }
  .donut-sub { font-size: 8.5pt; fill: #64748b; }
  .legend { display: flex; flex-direction: column; gap: 5px; font-size: 9pt; }
  .legend-l { flex-direction: row; flex-wrap: wrap; gap: 12px; margin-top: 4px; font-size: 8.4pt; }
  .legend-item { display: flex; align-items: center; gap: 7px; }
  .swatch { display: inline-block; width: 12px; height: 12px; border-radius: 3px; }
  .barchart { margin-top: 8px; page-break-inside: avoid; }
  .legend, .legend-l { page-break-inside: avoid; }
  .bar-label { font-size: 7.4pt; fill: #334155; }
  .bar-total { font-size: 9pt; font-weight: 700; fill: #0f172a; }

  .kpis { display: flex; gap: 10px; margin: 8px 0 4px; }
  .kpi { flex: 1; border: 1px solid #e2e8f0; border-radius: 8px; padding: 8px 10px; text-align: center; }
  .kpi .n { font-size: 17pt; font-weight: 800; }
  .kpi .l { font-size: 7.6pt; color: #64748b; text-transform: uppercase; letter-spacing: .3px; }

  .sw-card { background: #f0fdf9; border: 1px solid #05966933; border-left: 4px solid #059669; border-radius: 6px; padding: 8px 10px; margin: 8px 0; }
  .sw-card .t { font-weight: 700; color: #065f46; margin-bottom: 3px; }
  .sw-card .w { font-family: "DejaVu Sans Mono", monospace; font-size: 7.4pt; color: #065f4680; margin-bottom: 4px; }

  .weak { background: #fef2f2; border: 1px solid #b91c1c33; border-left: 4px solid #b91c1c; border-radius: 6px; padding: 8px 10px; margin: 8px 0; }

  .rec { margin: 7px 0; border: 1px solid #e2e8f0; border-radius: 6px; padding: 7px 10px; }
  .rec .p { display: inline-block; border-radius: 999px; padding: 1px 9px; font-weight: 800; font-size: 7.6pt; color: #fff; margin-right: 8px; }

  .issue { border: 1px solid #cbd5e1; border-radius: 8px; padding: 10px 12px; margin: 12px 0; page-break-inside: auto; }
  .issue-num { display: inline-block; background: #0f172a; color: #fff; border-radius: 999px; padding: 1px 10px; font-weight: 800; font-size: 7.8pt; margin-bottom: 5px; }
  .issue-title { font-weight: 700; font-size: 9.4pt; margin: 3px 0; }
  .issue-labels { font-size: 8pt; color: #475569; }
  .issue-hr { margin-top: 8px; border-top: 1px dashed #94a3b8; padding-top: 5px; font-family: monospace; font-size: 7.6pt; color: #64748b; text-align: center; }

  .pagebreak { page-break-before: always; }
  .small { font-size: 8.2pt; color: #64748b; }
  .method li { margin-bottom: 4px; }
</style>
</head>
<body>

<!-- ======================= CAPA ======================= -->
<div class="cover">
  <div class="sub">AUDITORIA DE SEGURANÇA — ANÁLISE ESTÁTICA DE CÓDIGO-FONTE</div>
  <div class="proj">GratiaMesh</div>
  <div class="sub">Relatório de Auditoria de Segurança</div>
  <div class="meta">
    <div><b>Data:</b> ${when}</div>
    <div><b>Escopo auditado:</b> Monorepo GratiaMesh — gratia-backend (Go 1.25, Chi, pgx/sqlc, JWT+Argon2id), gratia-frontend (Astro 5 + Tailwind, JS vanilla), deploy/k3s-dev (Helm + Docker/k3s), histórico git e bundle frontend.</div>
    <div><b>Metodologia:</b> auditoria estática de código-fonte, arquivo por arquivo, com mapeamento de cada categoria para a stack real detectada (ver nota abaixo).</div>
    <div><b>Total de achados:</b> ${findings.length} (${sevCounts.critica} crítica, ${sevCounts.alta} alta, ${sevCounts.media} média, ${sevCounts.baixa} baixa, ${sevCounts.informativa} informativa).</div>
  </div>
  <div class="palette">
    <span class="sw" style="background:#B91C1C"></span>Crítica
    <span class="sw" style="background:#EA580C"></span>Alta
    <span class="sw" style="background:#D97706"></span>Média
    <span class="sw" style="background:#2563EB"></span>Baixa
    <span class="sw" style="background:#6B7280"></span>Informativa
    <span class="sw" style="background:#059669"></span>Ponto forte
  </div>
</div>

<!-- ======================= NOTA METODOLÓGICA ======================= -->
<div class="pagebreak"></div>
<h2>Nota metodológica — como as categorias foram mapeadas para a stack</h2>
<ul class="method">
  <li><b>Stack detectada:</b> backend em <b>Go 1.25</b> com router <b>chi/v5</b>, persistência via <b>pgx/v5 + sqlc</b> (queries em <code>queries/*.sql</code>, migrações <b>Goose</b>), autenticação <b>JWT (HS256) + Argon2id</b>, webhooks com <b>HMAC</b>, object storage <b>SeaweedFS (S3)</b>. Frontend <b>Astro 5 + Tailwind v4</b>, JS vanilla (Alpine para dinâmica). Deploy: <b>Docker/k3s + Helm</b> em <code>deploy/k3s-dev</code>, CI em GitLab.</li>
  <li><b>Cat. 1 (Banco sem tranca):</b> como não há RLS/Supabase, o mecanismo de isolamento é o middleware <code>withAuth</code>/<code>withAdmin</code> + filtros de ownership nos handlers. Verifiquei o modelo de dados (ausência de <code>user_id</code>/tenant nas tabelas globais), o router (middlewares por rota) e os handlers de listagem/agregação/relatório/importação.</li>
  <li><b>Cat. 2 (Permissão no navegador):</b> cruzei os gates visuais do frontend (Sidebar/Layouts v2) com a autorização real de cada endpoint sensível (<code>withAdmin</code>) e validei que o backend bloqueia toda operação privilegiada.</li>
  <li><b>Cat. 3 (IDOR):</b> percorri TODOS os handlers do backend que operam por id (path/query/body): sessions, messages, attachments, responses, agent-runs, dashboard, knowledge, datasources, agents, LLMs, sandboxes, tools, MCP — verificando verificação de ownership para cada um.</li>
  <li><b>Cat. 4 (Chaves expostas):</b> busquei API keys/tokens/senhas no código Go, fixtures, configurações, Helm charts (values/*.yaml + templates), docs, CI e histórico git (<code>git log -S</code> pickaxe), e no bundle do frontend.</li>
  <li><b>Cat. 5 (Inputs sem tratamento/XSS):</b> localizei innerHTML/<code>x-html</code>/renderizadores de markdown; verifiquei se há lib de sanitização (não há; existe helper próprio <code>escapeHtml</code>/<code>esc</code>) e onde é/quem não é aplicada; no backend, procurei input de usuário em respostas/html/e-mails.</li>
  <li><b>Limitação:</b> auditoria estática; não foram executados exploits em ambiente real. Condições de explorabilidade estão anotadas em cada achado.</li>
</ul>

<!-- ======================= RESUMO EXECUTIVO ======================= -->
<div class="pagebreak"></div>
<h2>Resumo executivo</h2>
<p>A auditoria encontrou <b>${findings.length} achados</b> em <b>5 categorias</b>. O núcleo do risco está em duas direções: <b>(a) ausência de isolamento</b> — o modelo de dados é global e as rotas de leitura usam <code>withAuth</code>, permitindo que qualquer usuário autenticado acesse todos os recursos (knowledge, agentes, datasources, LLMs, sandboxes/MCP) e até dados de uso de outros usuários (dashboard activity, LLM usage); e <b>(b) defaults de segredo público</b> nos Helm charts que passam a validação de startup do JWT, viabilizando forjamento de tokens admin em deploys não personalizados. No plano web, há um <b>XSS refletido</b> no toast global e fraqueza de CSP que amplifica os vetores de renderização markdown.</p>

<div class="kpis">
  <div class="kpi"><div class="n" style="color:#B91C1C">${sevCounts.critica}</div><div class="l">Crítica</div></div>
  <div class="kpi"><div class="n" style="color:#EA580C">${sevCounts.alta}</div><div class="l">Alta</div></div>
  <div class="kpi"><div class="n" style="color:#D97706">${sevCounts.media}</div><div class="l">Média</div></div>
  <div class="kpi"><div class="n" style="color:#2563EB">${sevCounts.baixa}</div><div class="l">Baixa</div></div>
  <div class="kpi"><div class="n" style="color:#059669">${strengths.length}</div><div class="l">Pontos fortes verificados</div></div>
</div>

<h3>Achados por severidade</h3>
${donutChart(sevCounts)}

<h3>Achados por categoria</h3>
${barChart(byCat)}

<!-- ======================= PONTOS FORTES / FRACOS ======================= -->
<div class="pagebreak"></div>
<h2>Pontos fortes — o que está protegido (verificado)</h2>
${strengths.map((s) => `
<div class="sw-card"><div class="t">✔ ${esc(s.title)}</div><div class="w">${esc(s.where)}</div><div>${esc(s.evidence)}</div></div>`).join('')}

<h2>Pontos fracos — riscos centrais</h2>
<div class="weak"><b>1. Sem isolamento por tenant/owner nos recursos globais.</b> Knowledge, agentes, datasources, data-retrievers, data-agents, LLMs, providers, tools, MCP e sandboxes não têm <code>user_id</code>/tenant e seus reads são <code>withAuth</code>: qualquer usuário autenticado lê tudo (F-01).</div>
<div class="weak"><b>2. IDOR no dashboard e uso LLM.</b> <code>GET /dashboard/activity/{id}</code> devolve logs (com e-mail e preview de prompt) de qualquer usuário; <code>GET /llm/{id}/usage</code> identifica consumidores (F-04, F-05).</div>
<div class="weak"><b>3. Defaults de segredo público nos charts passam a validação.</b> JWT default (34/39 chars) roda em produção sem override; chave de cifra do Bifrost <code>changeme</code>; senha do Postgres pública (F-06/08/09).</div>
<div class="weak"><b>4. XSS refletido (Toast) + CSP fraca + markdown com javascript: URLs.</b> F-11/12/13.</div>
<div class="weak"><b>5. O frontend não oculta UI por papel</b> (design permissivo) — o backend protege bem, mas a superfície confunde (F-03).</div>

<!-- ======================= TABELA DE ACHADOS ======================= -->
<div class="pagebreak"></div>
<h2>Achados detalhados por categoria</h2>
<h3>Categoria 1 · Banco sem tranca (isolamento de inquilino/dono)</h3>
${findingTable(findings.filter((f) => f.cat === CAT1))}
<h3>Categoria 2 · Permissão definida no navegador</h3>
${findingTable(findings.filter((f) => f.cat === CAT2))}
<h3>Categoria 3 · IDOR</h3>
${findingTable(findings.filter((f) => f.cat === CAT3))}
<h3>Categoria 4 · Chaves expostas (hardcode)</h3>
${findingTable(findings.filter((f) => f.cat === CAT4))}
<h3>Categoria 5 · Inputs sem tratamento (XSS)</h3>
${findingTable(findings.filter((f) => f.cat === CAT5))}

<!-- ======================= RECOMENDAÇÕES ======================= -->
<div class="pagebreak"></div>
<h2>Recomendações priorizadas</h2>
${recommendations.map((r) => `
<div class="rec"><span class="p" style="background:${PALETTE[r.sev]}">${r.prio}</span>
  <b>${esc(r.title)}</b> <span class="chip" style="background:${PALETTE[r.sev]}1a;color:${PALETTE[r.sev]};border-color:${PALETTE[r.sev]}55">${r.sev.toUpperCase()}</span>
  <div>${esc(r.body)}</div></div>`).join('')}

<!-- ======================= ISSUES PARA O GITHUB ======================= -->
<div class="pagebreak"></div>
<h2>Issues para o GitHub</h2>
<p class="small">Textos completos de issues em Markdown, prontos para copiar e colar no rastreador (agrupadas por tema para evitar spam). Cada bloco está delimitado por <code>--- ISSUE n ---</code> e <code>--- FIM ISSUE n ---</code>.</p>
${issueBlocks}

</body>
</html>`;

// ---------------------------------------------------------------------------
// Geração
// ---------------------------------------------------------------------------
async function main() {
  await mkdir(__dirname, { recursive: true });
  await rm(OUT_PDF, { force: true });
  await rm(path.join(__dirname, '.chrome-profile'), { recursive: true, force: true });
  await writeFile(OUT_HTML, html, 'utf8');
  console.log(`[1/2] HTML gerado: ${OUT_HTML} (${html.length} bytes)`);

  const chrome = spawn('google-chrome-stable', [
    '--headless=new',
    '--no-sandbox',
    '--disable-gpu',
    '--disable-dev-shm-usage',
    '--remote-debugging-port=9222',
    '--user-data-dir=' + path.join(__dirname, '.chrome-profile'),
    'file://' + OUT_HTML,
  ], { stdio: ['ignore', 'ignore', 'pipe'] });

  let stderr = '';
  chrome.stderr.on('data', (d) => (stderr += d));
  const delay = (ms) => new Promise((res) => setTimeout(res, ms));

  // conecta ao WebSocket da página aberta com o HTML
  let pageWs = null;
  for (let i = 0; i < 60; i++) {
    await delay(150);
    try {
      const pages = await fetch('http://127.0.0.1:9222/json').then((r) => r.json());
      const page = pages.find((p) => p.type === 'page');
      if (page && page.webSocketDebuggerUrl) { pageWs = page.webSocketDebuggerUrl; break; }
    } catch { /* retry */ }
  }
  if (!pageWs) {
    console.error('[ERRO] não consegui a página do Chrome. stderr:', stderr.slice(-500));
    chrome.kill();
    process.exit(1);
  }

  const sock = new WebSocket(pageWs);
  await new Promise((res, rej) => { sock.onopen = res; sock.onerror = rej; });
  let msgId = 0;
  const pending = new Map();
  sock.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
  };
  const send = (method, params = {}) =>
    new Promise((res) => {
      const id = ++msgId;
      pending.set(id, (m) => res(m.result || m));
      sock.send(JSON.stringify({ id, method, params }));
    });

  await delay(1500); // deixa o layout estabilizar

  const pageW = 210 / 25.4;
  const pageH = 297 / 25.4;
  const result = await send('Page.printToPDF', {
    printBackground: true,
    displayHeaderFooter: true,
    headerTemplate: `<div style="font-size:8px;color:#94a3b8;padding:0 18mm;margin:0;width:100%;text-align:right;">GratiaMesh — Auditoria de Segurança</div>`,
    footerTemplate: `<div style="font-size:8px;color:#64748b;padding:0 18mm;width:100%;text-align:center;">Relatório de Auditoria de Segurança — GratiaMesh · página <span class="pageNumber"></span> de <span class="totalPages"></span></div>`,
    paperWidth: pageW,
    paperHeight: pageH,
    marginTop: 0.6,
    marginBottom: 0.7,
    marginLeft: 0.5,
    marginRight: 0.5,
    preferCSSPageSize: false,
  });

  if (!result || !result.data) {
    console.error('[ERRO] printToPDF falhou:', JSON.stringify(result).slice(0, 400));
    sock.close();
    chrome.kill();
    process.exit(1);
  }
  await writeFile(OUT_PDF, Buffer.from(result.data, 'base64'));
  sock.close();
  chrome.kill();
  console.log(`[2/2] PDF gerado: ${OUT_PDF}`);
}

main().catch((e) => { console.error(e); process.exit(1); });