    document.addEventListener('alpine:init', () => {
      window.Alpine.data('g2Settings', () => ({
        t(key, fallback, params) {
          return window.t ? window.t(key, fallback, params) : (fallback || key);
        },
        openHelp(sec) { this.helpSec = sec; },
        closeHelp() { this.helpSec = null; },
        helpMeta(sec) {
          const id = sec || this.helpSec;
          return (id && this.helpCatalog[id]) || null;
        },
        helpTitle(sec) {
          const m = this.helpMeta(sec);
          if (!m) return this.t('common.help', 'Help');
          return this.t(m.titleKey, m.title || 'Help');
        },
        loaded: false,
        saving: false,
        saved: false,
        dirty: false,
        error: '',
        runtimeError: '',
        runtimeEnabled: true,
        runtimeLoaded: false,
        runtimeSaving: false,
        hnswRebuilding: false,
        breakerSaving: false,
        bifrostMirrorRequired: true,
        breakerForm: { enabled: true, failure_threshold: 5, open_timeout_seconds: 30 },
        avatarUrl: '',
        faviconUrl: '',
        form: {},
        chatLlms: [],
        orig: '',
        active: 'runtime',
        sections: [
          { id: 'runtime', label: 'Runtime safety' },
          { id: 'general', labelKey: 'settings.navGeneral', label: 'General' },
          { id: 'rate', labelKey: 'settings.navRate', label: 'Rate limit' },
          { id: 'concurrency', labelKey: 'settings.navConcurrency', label: 'Concurrency' },
          { id: 'autoscaling', labelKey: 'settings.navAutoscaling', label: 'Autoscaling' },
          { id: 'extraction', labelKey: 'settings.navExtraction', label: 'Extraction' },
          { id: 'chunking', labelKey: 'settings.navChunking', label: 'Chunking' },
          { id: 'memory', label: 'Agent memory' },
          { id: 'knowledge', labelKey: 'settings.navKnowledge', label: 'Knowledge sync' },
          { id: 'quota', labelKey: 'settings.navQuota', label: 'Token quotas' },
          { id: 'smtp', labelKey: 'settings.navSmtp', label: 'SMTP' },
          { id: 'observability', labelKey: 'settings.navObservability', label: 'Observability' },
        ],
        memoryLoaded: false,
        memorySaving: false,
        memoryError: '',
        memoryForm: { enabled: false, backend_url: '', docker_container: '', provision_mode: 'http_admin', root_token: '', has_root_token: false },
        memoryEnabledAtLoad: false,
        memorySidecar: { reachable: false, admin_ok: false, probe_error: '', start_error: '' },
        smtpTestTo: '',
        smtpTesting: false,
        smtpTestMsg: '',
        alertFirings: [],
        grafanaObs: { enabled: false },
        grafanaShowPass: false,
        helpSec: null,
        helpCatalog: {
          general: {
            titleKey: 'settings.helpGeneralTitle', title: 'About General',
            intros: [{ key: 'settings.helpGeneralIntro', fallback: 'Instance identity and end-user chat branding. Saved with Save all (avatar uploads immediately).' }],
            fields: [
              { labelKey: 'settings.appDisplayName', label: 'App display name', textKey: 'settings.helpGeneralAppDisplayName', fallback: 'Name shown in sidebar, login and browser title.' },
              { labelKey: 'settings.logLevel', label: 'Log level', textKey: 'settings.helpGeneralLogLevel', fallback: 'DEBUG = verbose server traces; INFO = quieter production default.' },
              { labelKey: 'settings.dashboardWindow', label: 'Dashboard window', textKey: 'settings.helpGeneralDashboard', fallback: 'Hours of usage/stats averaged on the home dashboard (1–168).' },
              { labelKey: 'settings.brandingAvatar', label: 'Branding avatar', textKey: 'settings.helpGeneralAvatar', fallback: 'Logo on login, sidebar and footer. Upload or remove here (does not wait for Save all).' },
              { labelKey: 'settings.brandAccent', label: 'Accent color', textKey: 'settings.helpGeneralAccent', fallback: 'Primary accent for end-user chat (#RRGGBB).' },
              { labelKey: 'settings.brandRadius', label: 'Corner radius', textKey: 'settings.helpGeneralRadius', fallback: 'Rounded corners for end-user chat controls (sm / md / lg).' },
              { labelKey: 'settings.showPoweredBy', label: 'Show Powered by GratiaMesh', textKey: 'settings.helpGeneralPoweredBy', fallback: 'Attribution footer on the end-user chat surface.' },
            ],
          },
          rate: {
            titleKey: 'settings.helpRateTitle', title: 'About Rate limit',
            intros: [{ key: 'settings.helpRateIntro', fallback: 'Protects the HTTP API from request bursts. Separate from FinOps token quotas (those limit LLM spend, not request rate).' }],
            fields: [
              { labelKey: 'settings.enableRateLimit', label: 'Enable rate limiting', textKey: 'settings.helpRateEnable', fallback: 'Global switch for HTTP API throttling. Health, docs, and static assets stay exempt.' },
              { labelKey: 'settings.requestsPerMinute', label: 'Requests per minute', textKey: 'settings.helpRateRpm', fallback: 'Anonymous callers: this many requests per client IP and path each minute. A valid session uses a higher per-user ceiling.' },
              { labelKey: 'settings.evalHardGate', label: 'Eval hard gate', textKey: 'settings.helpRateEvalGate', fallback: 'When on, agent Save and prompt-improve Accept are blocked if the linked eval suite fails thresholds. Accept can force with audit.' },
            ],
            noteKey: 'settings.helpRateNote', noteFallback: 'Eval hard gate is a quality gate, not a rate limiter; it lives here as an instance-wide safety switch.',
          },
          concurrency: {
            titleKey: 'settings.helpConcurrencyTitle', title: 'About Concurrency',
            intros: [{ key: 'settings.helpConcurrencyIntro', fallback: 'Caps how much work this instance runs in parallel and how long job history is kept.' }],
            fields: [
              { labelKey: 'settings.maxConcurrentLlm', label: 'Max concurrent LLM calls', textKey: 'settings.helpConcurrencyLlm', fallback: 'Max simultaneous upstream requests to Bifrost. Lower this under provider pressure.' },
              { labelKey: 'settings.maxConcurrentJobs', label: 'Max concurrent jobs', textKey: 'settings.helpConcurrencyJobs', fallback: 'Background workers processing jobs at once (ingest, reindex, eval, …).' },
              { labelKey: 'settings.deleteJobsAfter', label: 'Delete jobs after (days)', textKey: 'settings.helpConcurrencyRetention', fallback: 'Auto-delete background_jobs older than N days, any status.' },
            ],
          },
          autoscaling: {
            titleKey: 'settings.helpAutoscalingTitle', title: 'About Autoscaling',
            intros: [
              { key: 'settings.helpAutoscalingIntro', fallback: 'Internal horizontal scaler for worker (queue depth), MCP sandboxes, and optionally the API. Prefer this over cluster HPA/KEDA on the same Deployments.' },
            ],
            fields: [
              { labelKey: 'settings.autoscalingEnabled', label: 'Enable autoscaler', textKey: 'settings.helpAutoscalingEnabled', fallback: 'Global kill-switch. Off = no reconcile jobs.' },
              { labelKey: 'settings.autoscalingDryRun', label: 'Dry run', textKey: 'settings.helpAutoscalingDryRun', fallback: 'Log scale decisions without changing replica counts. Keep on until you trust the signals.' },
              { labelKey: 'settings.autoscalingWorkerMin', label: 'Worker min replicas', textKey: 'settings.helpAutoscalingWorkerMin', fallback: 'Floor for worker Deployment replicas.' },
              { labelKey: 'settings.autoscalingWorkerMax', label: 'Worker max replicas', textKey: 'settings.helpAutoscalingWorkerMax', fallback: 'Ceiling for queue-driven scale-up.' },
              { labelKey: 'settings.autoscalingTargetJobs', label: 'Target jobs per replica', textKey: 'settings.helpAutoscalingTargetJobs', fallback: 'Desired pending jobs each worker replica should absorb before scaling.' },
              { labelKey: 'settings.autoscalingSandboxDefaults', label: 'Sandbox defaults enabled', textKey: 'settings.helpAutoscalingSbDefaults', fallback: 'Running sandboxes inherit autoscaling unless they opt out. Prefer per-sandbox enable in Deploy when unsure.' },
              { labelKey: 'settings.autoscalingSandboxMax', label: 'Sandbox default max replicas', textKey: 'settings.helpAutoscalingSbMax', fallback: 'Default max replicas for MCP sandbox Deployments (overridable per sandbox).' },
              { labelKey: 'settings.autoscalingAPIEnabled', label: 'API autoscaling', textKey: 'settings.helpAutoscalingApi', fallback: 'Scale API from HTTP p95 / RPS / 5xx. Disable Helm HPA when on.' },
              { labelKey: 'settings.autoscalingAPIMax', label: 'API max replicas', textKey: 'settings.helpAutoscalingApiMax', fallback: 'Hard cap for API scale-up (min always ≥ 1).' },
            ],
            noteKey: 'settings.autoscalingNote', noteFallback: 'Starts in dry-run. Turn dry-run off only after reviewing autoscaling_events and confirming HPA/KEDA are disabled for the worker.',
          },
          extraction: {
            titleKey: 'settings.helpExtractionTitle', title: 'About Document extraction',
            intros: [{ key: 'settings.helpExtractionIntro', fallback: 'How uploaded / synced documents become text before chunking and embedding.' }],
            fields: [
              { labelKey: 'settings.extractionEngine', label: 'Extraction engine', textKey: 'settings.helpExtractionEngine', fallback: 'Tika = external sidecar; Internal = native parsers + OCR; Auto picks per format.' },
              { labelKey: 'settings.ocrOnImages', label: 'OCR on images', textKey: 'settings.helpExtractionOcr', fallback: 'Transcribe scanned pages/images. Only with Internal or Auto.' },
              { labelKey: 'settings.maxFileSize', label: 'Max file size', textKey: 'settings.helpExtractionMaxBytes', fallback: 'Max bytes per file; 0 = engine default.' },
              { labelKey: 'settings.ocrMaxPerSync', label: 'OCR images per sync', textKey: 'settings.helpExtractionOcrSync', fallback: 'Vision OCR budget for one sync. 0 = unlimited. Default 50.' },
              { labelKey: 'settings.ocrMaxPerDay', label: 'OCR images per day', textKey: 'settings.helpExtractionOcrDay', fallback: 'Per-worker daily OCR cap (UTC). 0 = unlimited (default). Prefer LLM token quotas for FinOps.' },
              { labelKey: 'settings.entityExtractionLlm', label: 'Graph entity extraction LLM', textKey: 'settings.helpExtractionEntityLlm', fallback: 'Chat model for knowledge-graph entity extraction. Empty = built-in fallback model.' },
            ],
          },
          chunking: {
            titleKey: 'settings.helpChunkingTitle', title: 'About Chunking',
            intros: [{ key: 'settings.helpChunkingIntro', fallback: 'Default text split size for RAG when a knowledge collection does not set its own values.' }],
            fields: [
              { labelKey: 'settings.chunkSize', label: 'Chunk size', textKey: 'settings.helpChunkingSize', fallback: 'Characters per retrieved chunk. Larger = more context, fewer chunks; smaller = finer retrieval.' },
              { labelKey: 'settings.chunkOverlap', label: 'Chunk overlap', textKey: 'settings.helpChunkingOverlap', fallback: 'Characters shared between neighbors so sentences are not cut at boundaries.' },
            ],
            noteKey: 'settings.helpChunkingNote', noteFallback: 'Changing defaults does not re-chunk existing collections until you reindex.',
          },
          knowledge: {
            titleKey: 'settings.helpKnowledgeTitle', title: 'About Knowledge sync',
            intros: [{ key: 'settings.helpKnowledgeIntro', fallback: 'Safety valves for remote sync jobs (S3, Drive, Git, Web) so a large source cannot flood the ingest queue.' }],
            fields: [
              { labelKey: 'settings.maxObjectsFiles', label: 'Max objects / files', textKey: 'settings.helpKnowledgeMaxObjects', fallback: 'First number: max objects listed per sync run. Second (title Max enqueue): max files allowed onto the queue from that run.' },
              { labelKey: 'settings.enqueueBatch', label: 'Enqueue batch', textKey: 'settings.helpKnowledgeBatch', fallback: 'Files enqueued per worker slice (controls job granularity).' },
              { labelKey: 'settings.maxPendingIngests', label: 'Max pending ingests', textKey: 'settings.helpKnowledgePending', fallback: 'When pending ingest jobs exceed this, new syncs pause until the queue drains.' },
              { labelKey: 'settings.downloadMaxBytes', label: 'Remote download max', textKey: 'settings.helpKnowledgeDownload', fallback: 'Max bytes per SharePoint/Drive file download into the worker. Default 50 MiB; keep ≤ extraction max.' },
            ],
          },
          quota: {
            titleKey: 'settings.quotaHelpTitle', title: 'About default token quotas',
            intros: [
              { key: 'settings.quotaHelpIntro', fallback: '' },
              { key: 'settings.quotaHelpResolve', fallback: '' },
            ],
            fields: [
              { labelKey: 'settings.quotaUsers', label: 'Users', textKey: 'settings.quotaHelpFieldUsers', fallback: '' },
              { labelKey: 'settings.quotaAgents', label: 'Agents', textKey: 'settings.quotaHelpFieldAgents', fallback: '' },
              { labelKey: 'settings.quotaLlms', label: 'LLM providers', textKey: 'settings.quotaHelpFieldLlms', fallback: '' },
              { labelKey: 'settings.quotaEnable', label: 'Cap tokens', textKey: 'settings.quotaHelpFieldCap', fallback: '' },
              { labelKey: 'common.limitTokens', label: 'Limit (tokens)', textKey: 'settings.quotaHelpFieldLimit', fallback: '' },
              { labelKey: 'common.period', label: 'Period', textKey: 'settings.quotaHelpFieldPeriod', fallback: '' },
              { labelKey: 'common.days', label: 'Days', textKey: 'settings.quotaHelpFieldDays', fallback: '' },
              { labelKey: 'common.timezone', label: 'Timezone', textKey: 'settings.quotaHelpFieldTz', fallback: '' },
              { labelKey: 'settings.quotaWarnPercent', label: 'Soft-warn at % of quota', textKey: 'settings.quotaHelpFieldWarn', fallback: '' },
              { labelKey: 'settings.alertRoles', label: 'Soft-warn recipients (roles)', textKey: 'settings.quotaHelpFieldRoles', fallback: '' },
              { labelKey: 'settings.alertEmails', label: 'Soft-warn recipients (emails)', textKey: 'settings.quotaHelpFieldEmails', fallback: '' },
            ],
            noteKey: 'settings.quotaHelpNot', noteFallback: '',
          },
          smtp: {
            titleKey: 'settings.helpSmtpTitle', title: 'About SMTP',
            intros: [{ key: 'settings.helpSmtpIntro', fallback: 'Delivery channel for product emails (eval suite notify, FinOps soft-warn, channel test). Alert rules themselves live on Operate resources or Token quotas — not here.' }],
            fields: [
              { labelKey: 'settings.smtpHost', label: 'SMTP host', textKey: 'settings.helpSmtpHost', fallback: 'Mail server hostname (e.g. smtp.example.com). Required with From to mark the channel configured.' },
              { labelKey: 'settings.smtpPort', label: 'Port', textKey: 'settings.helpSmtpPort', fallback: 'SMTP port (often 587 with STARTTLS, or 465).' },
              { labelKey: 'settings.smtpTls', label: 'STARTTLS', textKey: 'settings.helpSmtpTls', fallback: 'Upgrade the connection with STARTTLS after connect.' },
              { labelKey: 'settings.smtpFrom', label: 'From address', textKey: 'settings.helpSmtpFrom', fallback: 'Envelope From / visible sender for platform mail.' },
              { labelKey: 'settings.smtpUsername', label: 'Username', textKey: 'settings.helpSmtpUser', fallback: 'Optional auth user; empty for open relay / IP allowlist.' },
              { labelKey: 'settings.smtpPassword', label: 'Password', textKey: 'settings.helpSmtpPassword', fallback: 'Stored encrypted; leave blank on save to keep the current secret.' },
              { labelKey: 'settings.testSmtp', label: 'Test channel', textKey: 'settings.helpSmtpTest', fallback: 'Send a test email with the last saved settings (save host/from first if you changed them).' },
              { labelKey: 'settings.recentFirings', label: 'Recent deliveries', textKey: 'settings.helpSmtpFirings', fallback: 'Last delivery attempts (any product alert). Full inbox will live under Operate → Alerts later.' },
            ],
          },
          observability: {
            titleKey: 'settings.helpObservabilityTitle', title: 'About Observability',
            intros: [{ key: 'settings.helpObservabilityIntro', fallback: 'Opt-in Prometheus + Grafana stack. One Grafana admin until IdP SSO (deferred). Official dashboards live under folder Official.' }],
            fields: [
              { labelKey: 'settings.grafanaUrl', label: 'Grafana URL', textKey: 'settings.helpGrafanaUrl', fallback: 'Public URL from Helm observability.grafana.publicURL (GRATIA_GRAFANA_PUBLIC_URL).' },
              { labelKey: 'settings.grafanaPassword', label: 'Admin password', textKey: 'settings.helpGrafanaPassword', fallback: 'Set on install/upgrade: observability.grafana.adminPassword in values or --set. Synced into Grafana on every pod start.' },
            ],
            noteKey: 'settings.helpObservabilityNote', noteFallback: 'Reset: change the Helm password and make observability-up, or make observability-grafana-reset-password. Do not commit real passwords.',
          },
        },
        quotaKinds: [
          { id: 'user', labelKey: 'settings.quotaUsers', label: 'Users', hintKey: 'settings.quotaUsersHint', hint: 'Fallback for users without an explicit quota.' },
          { id: 'agent', labelKey: 'settings.quotaAgents', label: 'Agents', hintKey: 'settings.quotaAgentsHint', hint: 'Fallback for agents without an explicit quota.' },
          { id: 'llm', labelKey: 'settings.quotaLlms', label: 'LLM providers', hintKey: 'settings.quotaLlmsHint', hint: 'Fallback for LLM providers without an explicit quota.' },
        ],

        async init() {
          this.loadRuntimeSafety();
          this.loadMemorySettings();
          await this.load();
          // Dirty tracking: cualquier cambio en form (via x-model) marca cambios sin guardar.
          this.$watch('form', () => {
            this.dirty = !this.loaded || JSON.stringify(this.serialize()) !== this.orig;
          }, { deep: true });
        },

        async loadMemorySettings() {
          this.memoryError = '';
          try {
            const res = await fetch('/api/v1/admin/memory/health', { credentials: 'include' });
            if (!res.ok) throw new Error('Memory settings unavailable (HTTP ' + res.status + ')');
            const h = await res.json();
            this.memoryForm = {
              enabled: h.enabled === true,
              backend_url: h.backend_url || '',
              docker_container: h.docker_container || '',
              provision_mode: h.provision_mode_effective || h.provision_mode || 'http_admin',
              root_token: '',
              has_root_token: h.has_root_token === true,
            };
            this.memoryEnabledAtLoad = h.enabled === true;
            this.memorySidecar = {
              reachable: h.sidecar_reachable === true,
              admin_ok: h.sidecar_admin_ok === true,
              probe_error: h.sidecar_probe_error || '',
              start_error: h.sidecar_start_error || '',
            };
            this.memoryLoaded = true;
          } catch (e) {
            this.memoryLoaded = false;
            this.memoryError = String(e?.message || e);
          }
        },
        async saveMemorySettings() {
          if (!this.memoryLoaded || this.memorySaving) return;
          const enabling = !!this.memoryForm.enabled && !this.memoryEnabledAtLoad;
          if (enabling) {
            const ok = await window.gmConfirm({
              title: this.t('settings.memoryEnableTitle', 'Enable agent memory'),
              message: this.t(
                'settings.memoryEnableConfirm',
                'Start the ai-memory sidecar (Docker or Kubernetes) and attach memory tools to agents? This may take up to a minute on first start.'
              ),
              confirmText: this.t('settings.memoryEnableConfirmBtn', 'Enable and start'),
            });
            if (!ok) return;
          }
          this.memorySaving = true;
          this.memoryError = '';
          try {
            const body = {
              enabled: !!this.memoryForm.enabled,
              backend_url: String(this.memoryForm.backend_url || '').trim(),
              docker_container: String(this.memoryForm.docker_container || '').trim(),
              provision_mode: String(this.memoryForm.provision_mode || 'http_admin').trim(),
            };
            if (String(this.memoryForm.root_token || '').trim()) {
              body.root_token = this.memoryForm.root_token.trim();
            }
            const res = await fetch('/api/v1/admin/memory/settings', {
              method: 'PUT',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.memoryForm.enabled = data.enabled === true;
            this.memoryForm.backend_url = data.backend_url || '';
            this.memoryForm.docker_container = data.docker_container || '';
            this.memoryForm.provision_mode = data.provision_mode_effective || data.provision_mode || 'http_admin';
            this.memoryForm.has_root_token = data.has_root_token === true;
            this.memoryForm.root_token = '';
            this.memoryEnabledAtLoad = data.enabled === true;
            this.memorySidecar = {
              reachable: data.sidecar_reachable === true,
              admin_ok: data.sidecar_admin_ok === true,
              probe_error: data.sidecar_probe_error || '',
              start_error: data.sidecar_start_error || '',
            };
            const sidecarBad = data.enabled === true && (!data.sidecar_reachable || data.sidecar_start_error);
            if (sidecarBad) {
              const msg = data.sidecar_start_error || data.sidecar_probe_error || this.t('settings.memorySidecarUnreachable', 'Sidecar not reachable');
              this.memoryError = msg;
              window.gmToast && window.gmToast({ message: msg, type: 'error' });
            } else {
              window.gmToast && window.gmToast({ message: this.t('settings.memorySaved', 'Memory settings saved'), type: 'success' });
            }
          } catch (e) {
            this.memoryError = String(e?.message || e);
          } finally {
            this.memorySaving = false;
          }
        },

        async rebuildHnsw() {
          if (this.hnswRebuilding) return;
          const ok = await window.gmConfirm({
            title: 'Rebuild HNSW index',
            message: 'Enqueue a background rebuild of the partial vector indexes with the saved m and ef_construction values?',
            confirmText: 'Rebuild index',
          });
          if (!ok) return;
          this.hnswRebuilding = true;
          try {
            const res = await fetch('/api/v1/app-settings/hnsw-rebuild', { method: 'POST', credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            if (window.gmToast) window.gmToast({ message: 'HNSW rebuild enqueued', type: 'success' });
          } catch (e) {
            if (window.gmToast) window.gmToast({ message: String(e?.message || e), type: 'error' });
          } finally {
            this.hnswRebuilding = false;
          }
        },
        async loadRuntimeSafety() {
          this.runtimeError = '';
          try {
            const runtimeRes = await fetch('/api/v1/admin/runtime-config', { credentials: 'include' });
            if (!runtimeRes.ok) throw new Error('Runtime safety settings are unavailable.');
            const runtime = await runtimeRes.json();
            this.runtimeEnabled = runtime.enabled === true;
            if (runtime.bifrost_mirror_required === true || runtime.bifrost_mirror_required === false) {
              this.bifrostMirrorRequired = runtime.bifrost_mirror_required === true;
            }
            if (this.bifrostMirrorRequired) {
              const breakerRes = await fetch('/api/v1/admin/bifrost-breaker', { credentials: 'include' });
              if (!breakerRes.ok) throw new Error('Bifrost breaker settings are unavailable.');
              const breaker = await breakerRes.json();
              this.breakerForm = {
                enabled: breaker.enabled === true,
                failure_threshold: Number(breaker.failure_threshold) || 5,
                open_timeout_seconds: Number(breaker.open_timeout_seconds) || 30,
              };
            }
            this.runtimeLoaded = true;
          } catch (e) {
            this.runtimeLoaded = false;
            this.runtimeError = String(e?.message || e);
          }
        },
        async toggleRuntime() {
          if (!this.runtimeLoaded || this.runtimeSaving) return;
          const enabled = !this.runtimeEnabled;
          const ok = await window.gmConfirm({
            title: enabled ? 'Enable agent executions' : 'Disable all agent executions',
            message: enabled
              ? 'Allow new agent runs across this GratiaMesh instance?'
              : 'Stop new agent runs globally? Existing runs will not be interrupted.',
            confirmText: enabled ? 'Enable runs' : 'Disable runs',
            danger: !enabled,
          });
          if (!ok) return;
          this.runtimeSaving = true;
          this.runtimeError = '';
          try {
            const res = await fetch('/api/v1/admin/runtime-config', {
              method: 'PATCH', credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ enabled }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.runtimeEnabled = data.enabled === true;
          } catch (e) {
            this.runtimeError = String(e?.message || e);
          } finally {
            this.runtimeSaving = false;
          }
        },
        async saveBreakerConfig() {
          if (!this.runtimeLoaded || this.breakerSaving || !this.bifrostMirrorRequired) return;
          const threshold = Number(this.breakerForm.failure_threshold);
          const timeout = Number(this.breakerForm.open_timeout_seconds);
          if (!Number.isInteger(threshold) || threshold < 1 || threshold > 100 || !Number.isInteger(timeout) || timeout < 1 || timeout > 1800) {
            this.runtimeError = 'Failure threshold must be 1–100 and recovery seconds 1–1800.';
            return;
          }
          if (!this.breakerForm.enabled) {
            const ok = await window.gmConfirm({
              title: 'Disable Bifrost circuit breaker',
              message: 'This removes automatic protection from repeated upstream failures. Continue?',
              confirmText: 'Disable breaker', danger: true,
            });
            if (!ok) return;
          }
          this.breakerSaving = true;
          this.runtimeError = '';
          try {
            const payload = {
              enabled: !!this.breakerForm.enabled,
              failure_threshold: threshold,
              open_timeout_seconds: timeout,
            };
            const res = await fetch('/api/v1/admin/bifrost-breaker', {
              method: 'PATCH', credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(payload),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.breakerForm = {
              enabled: data.enabled === true,
              failure_threshold: Number(data.failure_threshold),
              open_timeout_seconds: Number(data.open_timeout_seconds),
            };
          } catch (e) {
            this.runtimeError = String(e?.message || e);
          } finally {
            this.breakerSaving = false;
          }
        },
        parseQuota(raw) {
          if (!raw) return null;
          if (typeof raw === 'string') {
            try { return JSON.parse(raw); } catch { return null; }
          }
          return typeof raw === 'object' ? raw : null;
        },
        hydrateQuotas(data) {
          ['user', 'agent', 'llm'].forEach((kind) => {
            const key = kind === 'user' ? 'default_user_token_quota'
              : kind === 'agent' ? 'default_agent_token_quota' : 'default_llm_token_quota';
            const q = this.parseQuota(data[key]);
            const enabled = !!(q && Number(q.limit_tokens) > 0);
            this.form['quota_' + kind + '_enabled'] = enabled;
            this.form['quota_' + kind + '_limit'] = enabled ? Number(q.limit_tokens) : '';
            this.form['quota_' + kind + '_period'] = (q && q.period) || 'day';
            this.form['quota_' + kind + '_days'] = (q && q.period_days != null) ? Number(q.period_days) : 30;
            this.form['quota_' + kind + '_tz'] = (q && q.timezone) || data.token_quota_timezone || 'UTC';
          });
        },
        hydrateAutoscaling(data) {
          const c = this.parseQuota(data.autoscaling_config) || {};
          const w = (c.worker && typeof c.worker === 'object') ? c.worker : {};
          const sb = (c.sandbox_defaults && typeof c.sandbox_defaults === 'object') ? c.sandbox_defaults : {};
          this.form.as_enabled = !!c.enabled;
          this.form.as_dry_run = c.dry_run !== false;
          this.form.as_worker_min = Number(w.min_replicas) > 0 ? Number(w.min_replicas) : 1;
          this.form.as_worker_max = Number(w.max_replicas) > 0 ? Number(w.max_replicas) : 5;
          this.form.as_target_jobs = Number(w.target_jobs_per_replica) > 0 ? Number(w.target_jobs_per_replica) : 2;
          this.form.as_sb_defaults_enabled = !!sb.enabled;
          this.form.as_sb_max = Number(sb.max_replicas) > 0 ? Number(sb.max_replicas) : 3;
          const api = (c.api && typeof c.api === 'object') ? c.api : {};
          this.form.as_api_enabled = !!api.enabled;
          this.form.as_api_max = Number(api.max_replicas) > 0 ? Number(api.max_replicas) : 6;
          this.form._as_raw = c;
        },
        hydrateOCR(data) {
          const cfg = data.extraction_ocr_config || {};
          // Missing keys → defaults shown in UI (sync 50, day unlimited).
          this.form.ocr_max_images_per_sync =
            cfg.max_images_per_sync == null ? 50 : Number(cfg.max_images_per_sync);
          this.form.ocr_max_images_per_day =
            cfg.max_images_per_day == null ? 0 : Number(cfg.max_images_per_day);
          this.form.ocr_mode = cfg.mode || 'tesseract_then_vision';
        },
        ocrConfigPayload() {
          const prev = this.form.extraction_ocr_config && typeof this.form.extraction_ocr_config === 'object'
            ? { ...this.form.extraction_ocr_config }
            : {};
          const sync = parseInt(this.form.ocr_max_images_per_sync, 10);
          const day = parseInt(this.form.ocr_max_images_per_day, 10);
          prev.max_images_per_sync = Number.isFinite(sync) && sync >= 0 ? sync : 50;
          prev.max_images_per_day = Number.isFinite(day) && day >= 0 ? day : 0;
          prev.mode = ['tesseract_then_vision', 'tesseract_only', 'vision_only'].includes(this.form.ocr_mode)
            ? this.form.ocr_mode
            : 'tesseract_then_vision';
          return prev;
        },
        hydrateEvalOps(data) {
          const c = this.parseQuota(data.eval_operational_config) || {};
          this.form.eval_max_cost_usd_per_run = (c.max_cost_usd_per_run != null && c.max_cost_usd_per_run !== '')
            ? Number(c.max_cost_usd_per_run) : '';
          this.form.eval_max_concurrency = (c.max_concurrency != null && c.max_concurrency !== '')
            ? Number(c.max_concurrency) : '';
        },
        buildEvalOperationalConfig() {
          const out = {};
          const cost = Number(this.form.eval_max_cost_usd_per_run);
          if (!Number.isNaN(cost) && cost > 0) out.max_cost_usd_per_run = cost;
          const conc = parseInt(this.form.eval_max_concurrency, 10);
          if (!Number.isNaN(conc) && conc > 0) out.max_concurrency = conc;
          return out;
        },
        hydrateBrand(data) {
          const bt = this.parseQuota(data.brand_theme) || {};
          this.form.brand_primary = typeof bt.primary === 'string' && bt.primary ? bt.primary : '#0f766e';
          this.form.brand_secondary = typeof bt.secondary === 'string' && bt.secondary ? bt.secondary : '#64748b';
          this.form.brand_accent = typeof bt.accent === 'string' && bt.accent ? bt.accent : '#6366f1';
          this.form.brand_surface = typeof bt.surface === 'string' && bt.surface ? bt.surface : '#1e293b';
          this.form.brand_on_primary = typeof bt.on_primary === 'string' && bt.on_primary ? bt.on_primary : '#ffffff';
          this.form.brand_radius = bt.radius || 'md';
          this.form.show_powered_by = data.show_powered_by !== false;
          this.form._brand_raw = bt;
          this.faviconUrl = data.branding_favicon_url || data.favicon_url || '';
        },
        brandPayload() {
          const raw = (this.form._brand_raw && typeof this.form._brand_raw === 'object') ? this.form._brand_raw : {};
          const out = Object.assign({}, raw);
          const hex = (v) => {
            const s = String(v || '').trim();
            return /^#[0-9a-fA-F]{6}$/.test(s) ? s.toLowerCase() : '';
          };
          out.primary = hex(this.form.brand_primary);
          out.secondary = hex(this.form.brand_secondary);
          out.accent = hex(this.form.brand_accent);
          out.surface = hex(this.form.brand_surface);
          out.on_primary = hex(this.form.brand_on_primary);
          out.radius = this.form.brand_radius || 'md';
          return out;
        },
        autoscalingPayload() {
          const base = (this.form._as_raw && typeof this.form._as_raw === 'object')
            ? JSON.parse(JSON.stringify(this.form._as_raw))
            : {};
          const worker = (base.worker && typeof base.worker === 'object') ? base.worker : {};
          const sbDef = (base.sandbox_defaults && typeof base.sandbox_defaults === 'object') ? base.sandbox_defaults : {};
          let minR = parseInt(this.form.as_worker_min, 10);
          let maxR = parseInt(this.form.as_worker_max, 10);
          let target = parseInt(this.form.as_target_jobs, 10);
          let sbMax = parseInt(this.form.as_sb_max, 10);
          let apiMax = parseInt(this.form.as_api_max, 10);
          if (!Number.isFinite(minR) || minR < 1) minR = 1;
          if (!Number.isFinite(maxR) || maxR < 1) maxR = 5;
          if (maxR < minR) maxR = minR;
          if (!Number.isFinite(target) || target < 1) target = 2;
          if (!Number.isFinite(sbMax) || sbMax < 1) sbMax = 3;
          if (!Number.isFinite(apiMax) || apiMax < 1) apiMax = 6;
          const api = (base.api && typeof base.api === 'object') ? base.api : {};
          return Object.assign({}, base, {
            enabled: !!this.form.as_enabled,
            dry_run: !!this.form.as_dry_run,
            worker: Object.assign({}, worker, {
              enabled: worker.enabled !== false,
              min_replicas: minR,
              max_replicas: maxR,
              target_jobs_per_replica: target,
            }),
            sandbox_defaults: Object.assign({}, sbDef, {
              enabled: !!this.form.as_sb_defaults_enabled,
              max_replicas: sbMax,
              min_replicas: Number(sbDef.min_replicas) >= 0 ? Number(sbDef.min_replicas) : 1,
            }),
            api: Object.assign({}, api, {
              enabled: !!this.form.as_api_enabled,
              max_replicas: apiMax,
              min_replicas: Number(api.min_replicas) >= 1 ? Number(api.min_replicas) : 1,
            }),
          });
        },
        quotaPayload(kind) {
          if (!this.form['quota_' + kind + '_enabled']) return { limit_tokens: 0 };
          const tl = parseInt(this.form['quota_' + kind + '_limit'], 10);
          if (!Number.isFinite(tl) || tl < 1) return { limit_tokens: 0 };
          const period = this.form['quota_' + kind + '_period'] || 'day';
          if (period === 'rolling_days') {
            return {
              limit_tokens: tl,
              period: 'rolling_days',
              period_days: parseInt(this.form['quota_' + kind + '_days'], 10) || 30,
            };
          }
          return {
            limit_tokens: tl,
            period,
            timezone: this.form['quota_' + kind + '_tz'] || 'UTC',
          };
        },

        serialize() {
          const n = (v, d) => (v === '' || v == null ? d : Number(v));
          const out = {
            app_display_name: this.form.app_display_name || '',
            application_log_level: this.form.application_log_level || 'INFO',
            dashboard_stats_hours: n(this.form.dashboard_stats_hours, 24),
            rate_limit_enabled: !!this.form.rate_limit_enabled,
            rate_limit_per_minute: n(this.form.rate_limit_per_minute, 60),
            eval_hard_gate_enabled: !!this.form.eval_hard_gate_enabled,
            data_product_bind_requires_passed: !!this.form.data_product_bind_requires_passed,
            eval_operational_config: this.buildEvalOperationalConfig(),
            max_concurrent_upstream: n(this.form.max_concurrent_upstream, 8),
            max_concurrent_jobs: n(this.form.max_concurrent_jobs, 4),
            job_retention_days: n(this.form.job_retention_days, 60),
            hnsw_m: n(this.form.hnsw_m, 16),
            hnsw_ef_construction: n(this.form.hnsw_ef_construction, 64),
            hnsw_ef_search: n(this.form.hnsw_ef_search, 40),
            hnsw_partial_min_chunks: n(this.form.hnsw_partial_min_chunks, 5000),
            chat_retention_days: n(this.form.chat_retention_days, 0),
            usage_retention_days: n(this.form.usage_retention_days, 0),
            audit_retention_days: n(this.form.audit_retention_days, 0),
            export_retention_days: n(this.form.export_retention_days, 0),
            extraction_mode: this.form.extraction_mode || 'tika',
            extraction_ocr_enabled: !!this.form.extraction_ocr_enabled,
            extraction_max_bytes: n(this.form.extraction_max_bytes, 0),
            extraction_ocr_config: this.ocrConfigPayload(),
            entity_extraction_llm_id: this.form.entity_extraction_llm_id || null,
            default_chunk_size: n(this.form.default_chunk_size, 1200),
            default_chunk_overlap: n(this.form.default_chunk_overlap, 200),
            knowledge_s3_max_objects: n(this.form.knowledge_s3_max_objects, 5000),
            knowledge_s3_max_enqueue: n(this.form.knowledge_s3_max_enqueue, 100),
            knowledge_s3_enqueue_batch: n(this.form.knowledge_s3_enqueue_batch, 50),
            knowledge_ingest_max_pending: n(this.form.knowledge_ingest_max_pending, 500),
            knowledge_download_max_bytes: n(this.form.knowledge_download_max_bytes, 52428800),
            default_user_token_quota: this.quotaPayload('user'),
            default_agent_token_quota: this.quotaPayload('agent'),
            default_llm_token_quota: this.quotaPayload('llm'),
            autoscaling_config: this.autoscalingPayload(),
            brand_theme: this.brandPayload(),
            show_powered_by: !!this.form.show_powered_by,
            smtp_host: this.form.smtp_host || '',
            smtp_port: n(this.form.smtp_port, 587),
            smtp_tls: this.form.smtp_tls !== false,
            smtp_from: this.form.smtp_from || '',
            smtp_username: this.form.smtp_username || '',
            token_quota_warn_percent: n(this.form.token_quota_warn_percent, 80),
            alert_default_recipients: this.alertRecipientsPayload(),
          };
          if (this.form.smtp_password) {
            out.smtp_password = this.form.smtp_password;
          }
          return out;
        },

        alertRecipientsPayload() {
          const roles = String(this.form.alert_roles_str || '')
            .split(',')
            .map((s) => s.trim().toLowerCase())
            .filter(Boolean);
          const emails = String(this.form.alert_emails_str || '')
            .split(',')
            .map((s) => s.trim().toLowerCase())
            .filter(Boolean);
          return { roles: roles.length ? roles : ['admin'], emails };
        },

        hydrateAlerts(data) {
          const r = data.alert_default_recipients || {};
          this.form.alert_roles_str = Array.isArray(r.roles) ? r.roles.join(', ') : 'admin';
          this.form.alert_emails_str = Array.isArray(r.emails) ? r.emails.join(', ') : '';
          this.form.smtp_password = '';
          if (!this.form.smtp_port) this.form.smtp_port = 587;
          if (this.form.token_quota_warn_percent == null || this.form.token_quota_warn_percent <= 0) {
            this.form.token_quota_warn_percent = 80;
          }
          if (this.form.smtp_tls == null) this.form.smtp_tls = true;
        },

        fmtFiringTime(iso) {
          if (!iso) return '—';
          const d = new Date(iso);
          return isNaN(d) ? '—' : d.toLocaleString();
        },
        firingStatusClass(st) {
          if (st === 'sent') return 'g2-badge--ok';
          if (st === 'failed') return 'g2-badge--danger';
          if (st === 'skipped') return 'g2-badge--warn';
          return 'g2-badge--neutral';
        },

        async loadFirings() {
          try {
            const res = await fetch('/api/v1/alerts/firings?limit=20', { credentials: 'include' });
            if (!res.ok) {
              this.alertFirings = [];
              return;
            }
            const data = await res.json();
            this.alertFirings = Array.isArray(data.items) ? data.items : [];
          } catch (_e) {
            this.alertFirings = [];
          }
        },

        async loadGrafanaObs() {
          try {
            const res = await fetch('/api/v1/admin/observability/grafana', { credentials: 'include' });
            if (!res.ok) {
              this.grafanaObs = { enabled: false };
              return;
            }
            this.grafanaObs = await res.json();
          } catch (_e) {
            this.grafanaObs = { enabled: false };
          }
        },

        async testSmtp() {
          this.smtpTesting = true;
          this.smtpTestMsg = '';
          try {
            const res = await fetch('/api/v1/alerts/channel/test', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ to: this.smtpTestTo || undefined }),
            });
            const body = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.smtpTestMsg = body.error || body.message || 'Test failed';
              return;
            }
            this.smtpTestMsg = this.t('settings.testSmtpOk', 'Test email sent.');
            await this.loadFirings();
          } catch (_e) {
            this.smtpTestMsg = 'Test failed';
          } finally {
            this.smtpTesting = false;
          }
        },

        async load() {
          try {
            const res = await fetch('/api/v1/app-settings', { credentials: 'include' });
            if (!res.ok) throw new Error('unauthorized');
            const data = await res.json();
            if (data.bifrost_mirror_required === true || data.bifrost_mirror_required === false) {
              this.bifrostMirrorRequired = data.bifrost_mirror_required === true;
            }
            this.form = Object.assign({}, data);
            if (!this.form.entity_extraction_llm_id) this.form.entity_extraction_llm_id = '';
            this.hydrateQuotas(data);
            this.hydrateAutoscaling(data);
            this.hydrateBrand(data);
            this.hydrateAlerts(data);
            this.hydrateEvalOps(data);
            this.hydrateOCR(data);
            await this.loadChatLlms();
            await this.loadFirings();
            await this.loadGrafanaObs();
            this.avatarUrl = data.avatar_url || '';
            this.orig = JSON.stringify(this.serialize());
            this.dirty = false;
          } catch (_e) {
            this.error = 'Failed to load settings.';
          } finally {
            this.loaded = true;
          }
        },

        async loadChatLlms() {
          try {
            const res = await fetch('/api/v1/llm', { credentials: 'include' });
            if (!res.ok) {
              this.chatLlms = [];
              return;
            }
            const list = await res.json();
            this.chatLlms = (Array.isArray(list) ? list : []).filter((llm) => {
              if (llm.enabled === false) return false;
              const t = (llm.type || (llm.extra && llm.extra.gm && llm.extra.gm.type) || 'llm').toLowerCase();
              return t === 'llm' || t === 'chat';
            }).map((llm) => ({
              id: llm.id,
              name: llm.name || llm.id,
              model_name: llm.model_name || llm.modelName || '',
            }));
          } catch (_e) {
            this.chatLlms = [];
          }
        },

        async save() {
          this.saving = true;
          this.error = '';
          try {
            const res = await fetch('/api/v1/app-settings', {
              method: 'PATCH',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify(this.serialize()),
            });
            if (!res.ok) throw new Error('save failed');
            const saved = await res.json().catch(() => null);
            if (saved) {
              this.form = Object.assign({}, saved);
              this.hydrateQuotas(saved);
              this.hydrateAutoscaling(saved);
              this.hydrateBrand(saved);
              this.hydrateAlerts(saved);
              await this.loadFirings();
            }
            this.orig = JSON.stringify(this.serialize());
            this.dirty = false;
            this.saved = true;
            setTimeout(() => (this.saved = false), 2500);
          } catch (_e) {
            this.error = 'Failed to save settings. Check values and try again.';
          } finally {
            this.saving = false;
          }
        },

        async uploadAvatar(ev) {
          const file = ev.target.files && ev.target.files[0];
          if (!file) return;
          const body = new FormData();
          body.append('avatar', file);
          try {
            const res = await fetch('/api/v1/app-settings/branding/avatar', {
              method: 'POST',
              body,
              credentials: 'include',
            });
            if (!res.ok) throw new Error('upload failed');
            this.avatarUrl = URL.createObjectURL(file);
            await this.load();
          } catch (_e) {
            this.error = 'Avatar upload failed.';
          } finally {
            ev.target.value = '';
          }
        },

        async deleteAvatar() {
          try {
            await fetch('/api/v1/app-settings/branding/avatar', { method: 'DELETE', credentials: 'include' });
            this.avatarUrl = '';
            await this.load();
          } catch (_e) {
            this.error = 'Failed to remove avatar.';
          }
        },

        async uploadFavicon(ev) {
          const file = ev.target.files && ev.target.files[0];
          if (!file) return;
          const body = new FormData();
          body.append('file', file);
          try {
            const res = await fetch('/api/v1/app-settings/branding/favicon', {
              method: 'POST',
              body,
              credentials: 'include',
            });
            if (!res.ok) throw new Error('upload failed');
            this.faviconUrl = '/api/v1/branding/favicon';
            await this.load();
          } catch (_e) {
            this.error = 'Favicon upload failed.';
          } finally {
            ev.target.value = '';
          }
        },

        async deleteFavicon() {
          try {
            await fetch('/api/v1/app-settings/branding/favicon', { method: 'DELETE', credentials: 'include' });
            this.faviconUrl = '';
            await this.load();
          } catch (_e) {
            this.error = 'Failed to remove favicon.';
          }
        },

        go(id) {
          this.active = id;
          const el = document.getElementById('section-' + id);
          if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
        },

        onScroll() {
          const pos = window.scrollY + 96;
          let cur = this.sections[0].id;
          document.querySelectorAll('[data-sec]').forEach((el) => {
            const top = el.getBoundingClientRect().top + window.scrollY;
            if (top <= pos) cur = el.dataset.sec;
          });
          this.active = cur;
        },
      }));
    });
