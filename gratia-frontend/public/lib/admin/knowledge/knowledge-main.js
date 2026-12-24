/* g2KnowledgeMainPart — mixin for g2Knowledge */
(function () {
  window.g2KnowledgeMainPart = function () {
    return {
        rows: [],
        embeddingLlms: [],
        chatLlms: [],
        datasources: [],
        loading: true,
        saving: false,
        probing: false,
        probingDi: false,
        probeMsg: '',
        diStatus: null,
        diStatusTimer: null,
        error: '',
        detailError: '',
        q: '',
        statusFilter: '',
        sourceFilter: '',
        docsFilter: '',
        embeddingFilter: '',
        selectedIds: [],
        page: 1,
        limit: 25,
        modalOpen: false,
        editing: false,
        editingId: '',
        slugTouched: false,
        detailOpen: false,
        detail: null,
        docs: [],
        docsLoading: false,
        docAclTarget: null,
        docAclInput: '',
        docAclMsg: '',
        docQ: '',
        docPage: 1,
        docLimit: 10,
        form: {},


        blankForm() {
          return {
            name: '',
            slug: '',
            description: '',
            source_type: 'files',
            embedding_llm_id: '',
            extraction_mode: 'inherit',
            extraction_ocr_mode: 'inherit',
            discovery_profile: 'off',
            di_enabled: false,
            di_auto_create_dp: false,
            di_schema_drift_on_sync: false,
            di_llm_id: '',
            di_llm_probed: false,
            sync_schedule: '',
            s3_connection_mode: 'platform',
            s3_bucket: '',
            s3_prefix: '',
            datasource_id: '',
            aws_access_key_id: '',
            aws_secret_access_key: '',
            aws_region: 'us-east-1',
            endpoint_url: '',
            bucket_name: '',
            path_prefix: '',
            drive_connection_mode: 'external_inline',
            drive_folder_id: '',
            drive_sa_json: '',
            git_connection_mode: 'external_inline',
            repo_url: '',
            user_name: '',
            user_pat: '',
            git_path_prefix: '',
            git_branch: '',
            web_inline_config_text: '{"url":""}',
            feed_url: '',
            microsoft365_connection_mode: 'external_inline',
            microsoft365_folder_path: '',
            microsoft365_inline_json: '',
            azure_blob_connection_mode: 'external_inline',
            azure_blob_prefix: '',
            azure_blob_file_pattern: '*',
            azure_blob_inline_json: '',
            sftp_host: '',
            sftp_port: 22,
            sftp_username: '',
            sftp_password: '',
            sftp_private_key: '',
            sftp_remote_path: '/inbox',
            sftp_file_pattern: '*',
            sftp_blob_mode: 'remote',
            sftp_ack: 'delete',
            sftp_done_path: '/inbox/done',
            sftp_archive_days: 90,
            sftp_archive_max_gb: 0,
            azure_search_connection_mode: 'external_inline',
            azure_search_mode: 'index',
            azure_search_endpoint: '',
            azure_search_index: '',
            azure_search_kb: '',
            azure_search_auth: 'key',
            azure_search_api_key: '',
            azure_search_id_field: 'id',
            azure_search_title_field: 'title',
            azure_search_content_fields: 'content',
            azure_search_inline_json: '',
            graph_config_text: '{"schema_hint":"","max_traversal_depth":5}',
            graph_write_enabled: false,
            data_classification: 'unclassified',
            contains_pii: false,
            acl_emails: '',
            acl_groups: '',
          };
        },
        azureSearchTestMsg: '',
        azureSearchTestQuery: 'what is covered?',

        pgText(v) { return window.g2PgText(v); },
        llmName(id) {
          if (!id) return '';
          const l = this.embeddingLlms.find((x) => x.id === id);
          return l ? l.name : String(id).slice(0, 8);
        },
        statusClass(s) {
          const v = String(s || '').toLowerCase();
          if (v === 'ready') return 'ok';
          if (v === 'error') return 'off';
          if (v === 'degraded' || v === 'scheduled' || v === 'processing') return 'warn';
          return 'muted';
        },
        sourceType(k) { return String(k?.sourceType || k?.source_type || 'files').toLowerCase(); },
        slugOf(k) { return String(k?.slug || '').trim(); },
        onNameInput() {
          if (this.slugTouched || this.editing) return;
          const fn = window.gratiaSlugFromName;
          if (typeof fn === 'function') {
            this.form.slug = fn(this.form.name, 'knowledge');
          }
        },
        effectiveSlug() {
          const raw = String(this.form.slug || '').trim();
          if (raw) {
            const norm = window.gratiaNormalizeSlug;
            return typeof norm === 'function' ? norm(raw, 'knowledge') : raw;
          }
          const fn = window.gratiaSlugFromName;
          return typeof fn === 'function' ? fn(this.form.name, 'knowledge') : '';
        },
        statusOf(k) { return String(this.pgText(k?.status) || 'pending').toLowerCase(); },
        embeddingId(k) { return this.pgText(k?.embeddingLlmId || k?.embedding_llm_id); },
        docCount(k) {
          const n = k?.documentCount ?? k?.document_count ?? 0;
          return Number(n) || 0;
        },
        agentCount(k) {
          const n = k?.agentCount ?? k?.agent_count ?? 0;
          return Number(n) || 0;
        },
        isSyncable(st) {
          return ['s3', 'drive', 'git', 'web', 'rss', 'microsoft365', 'azure_blob', 'sftp'].includes(st);
        },
        sftpAckPreview() {
          const f = this.form;
          if (f.sftp_blob_mode !== 'mirror') return '';
          const path = (f.sftp_remote_path || '/').trim() || '/';
          if (f.sftp_ack === 'move') {
            return `Will move to ${(f.sftp_done_path || '/inbox/done').trim()} after ingest`;
          }
          return `Will delete ${path} files after ingest`;
        },
        sftpBlobBadge(k) {
          const cfg = k?.sftpInlineConfig || k?.sftp_inline_config;
          let mode = '';
          if (cfg && typeof cfg === 'object') mode = cfg.blob_mode || cfg.blobMode || '';
          if (!mode && typeof cfg === 'string') {
            try { mode = JSON.parse(cfg).blob_mode || ''; } catch (_) {}
          }
          return mode === 'mirror' ? 'Mirrored' : (mode === 'remote' ? 'Remote' : '');
        },
        isRemoteSearch(st) {
          return st === 'azure_ai_search';
        },
        discoveryProfile(k) {
          if (k && (k.di_enabled === true || k.diEnabled === true)) return 'deep';
          return String(this.pgText(k?.discoveryProfile || k?.discovery_profile) || 'off').toLowerCase();
        },
        diEnabled(k) {
          if (!k) return !!this.form?.di_enabled;
          if (typeof k.di_enabled === 'boolean') return k.di_enabled;
          if (typeof k.diEnabled === 'boolean') return k.diEnabled;
          return this.discoveryProfile(k) !== 'off';
        },
        onDiEnabledChange() {
          if (!this.form.di_enabled) {
            this.form.di_auto_create_dp = false;
            this.form.di_schema_drift_on_sync = false;
            this.form.di_llm_probed = false;
            this.form.discovery_profile = 'off';
            return;
          }
          this.form.discovery_profile = 'deep';
        },
        onDiLlmChange() {
          this.form.di_llm_probed = false;
          this.error = this.t('knowledge.diProbeRequiredAfterLlmChange', 'DI LLM changed — probe again before saving with Data Intelligence on.');
        },
        diSaveBlocked() {
          return !!(this.form?.di_enabled && this.form?.source_type !== 'graph' && !this.form?.di_llm_probed);
        },
        diInProgress() {
          return !!(this.diStatus && this.diStatus.in_progress);
        },
        diLatestRunLabel() {
          const run = this.diStatus?.latest_run;
          if (!run) return '';
          if (run.profile === 'paused' || (run.error_text && String(run.error_text).toLowerCase().includes('probe'))) {
            return run.error_text || this.t('knowledge.diPausedBanner', 'Data Intelligence is on but paused until the DI LLM probe succeeds.');
          }
          if (this.diInProgress()) {
            return this.t('knowledge.diInProgress', 'Data Intelligence is running…');
          }
          if (run.status === 'failed') {
            return run.error_text || this.t('knowledge.diRunFailed', 'Last DI run failed.');
          }
          if (run.status === 'completed') {
            const d = run.details || {};
            const findings = d.findings_upserted ?? d.findings;
            if (findings != null) {
              return this.t('knowledge.diLastRunOk', 'Last DI run completed ({n} findings).', { n: findings });
            }
            return this.t('knowledge.diLastRunDone', 'Last DI run completed.');
          }
          return '';
        },
        stopDiStatusPoll() {
          if (this.diStatusTimer) {
            clearInterval(this.diStatusTimer);
            this.diStatusTimer = null;
          }
        },
        startDiStatusPoll() {
          this.stopDiStatusPoll();
          this.refreshDiStatus();
          this.diStatusTimer = setInterval(() => this.refreshDiStatus(), 3000);
        },
        async refreshDiStatus() {
          if (!this.editingId && !this.detail?.id) return;
          const id = this.detail?.id || this.editingId;
          try {
            const res = await fetch('/api/v1/knowledge/' + id + '/discovery/status', { credentials: 'include' });
            if (!res.ok) return;
            this.diStatus = await res.json().catch(() => null);
            if (this.diStatus && !this.diStatus.in_progress && this.diStatusTimer) {
              // One more findings refresh when a run finishes.
              if (this.findingsOpen) this.loadFindings?.();
            }
          } catch (_e) { /* ignore */ }
        },
        async probeDiLlm() {
          if (!this.editingId) {
            this.error = this.t('knowledge.diProbeAfterCreate', 'Save the collection first, then probe the DI LLM.');
            window.gmToast?.({ message: this.error, type: 'error' });
            return;
          }
          const ok = await (window.gmConfirm?.({
            title: this.t('knowledge.diProbe', 'Probe DI LLM'),
            message: this.t('knowledge.diProbeConfirm', 'Send a short probe to the DI LLM? No document text is sent.'),
            confirmText: this.t('common.continue', 'Continue'),
          }) ?? true);
          if (!ok) return;
          this.probingDi = true;
          this.error = '';
          try {
            const res = await fetch('/api/v1/knowledge/' + this.editingId + '/probe-di-llm', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ di_llm_id: this.form.di_llm_id || null }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.error = data.error || this.t('knowledge.diProbeFail', 'DI LLM probe failed.');
              this.form.di_llm_probed = false;
              window.gmToast?.({ message: this.error, type: 'error' });
              return;
            }
            this.form.di_llm_probed = true;
            if (data.di_llm_id) this.form.di_llm_id = data.di_llm_id;
            if (this.detail) {
              this.detail.di_llm_probed = true;
              this.detail.diLlmProbed = true;
            }
            window.gmToast?.({ message: this.t('knowledge.diProbeOk', 'DI LLM probe OK.'), type: 'success' });
            this.startDiStatusPoll();
          } catch (_e) {
            this.error = this.t('knowledge.diProbeFail', 'DI LLM probe failed.');
            this.form.di_llm_probed = false;
            window.gmToast?.({ message: this.error, type: 'error' });
          } finally {
            this.probingDi = false;
          }
        },
        async runDiFull() {
          if (this.diSaveBlocked() || (this.detail && this.diEnabled(this.detail) && !(this.detail.di_llm_probed || this.detail.diLlmProbed || this.form.di_llm_probed))) {
            this.detailError = this.t('knowledge.diProbeBeforeRun', 'Probe the DI LLM in Settings before running Data Intelligence.');
            window.gmToast?.({ message: this.detailError, type: 'error' });
            return;
          }
          const ok = await (window.gmConfirm?.({
            title: this.t('knowledge.findingsRunScan', 'Run discovery scan'),
            message: this.t('knowledge.diRunConfirm', 'Run full Data Intelligence on this collection? This uses the DI LLM.'),
            confirmText: this.t('common.run', 'Run'),
          }) ?? true);
          if (!ok) return;
          return this.runDiscoveryScan('full');
        },
        async rediscoverSchema() {
          const ok = await (window.gmConfirm?.({
            title: this.t('knowledge.diRediscover', 'Rediscover schema'),
            message: this.t('knowledge.diRediscoverConfirm', 'Propose new columns for existing data products? Uses DI LLM once.'),
            confirmText: this.t('common.run', 'Run'),
          }) ?? true);
          if (!ok) return;
          return this.runDiscoveryScan('schema_only');
        },

        syncPath(st) {
          return {
            s3: 'sync-s3',
            drive: 'sync-drive',
            git: 'sync-git',
            web: 'sync-web',
            rss: 'sync-rss',
            microsoft365: 'sync-microsoft365',
            azure_blob: 'sync-azure-blob',
            sftp: 'sync-sftp',
          }[st] || '';
        },
        truncate(s, n) {
          if (!s) return '';
          const str = String(s);
          return str.length > n ? str.slice(0, n) + '…' : str;
        },
        docName(d) {
          return this.pgText(d.filename || d.fileName || d.name || d.sourceUri || d.source_uri) || d.id;
        },
        docContentType(d) {
          return this.pgText(d.contentType || d.content_type || '');
        },
        docFileSize(d) {
          const n = Number(d.fileSize ?? d.file_size ?? 0);
          return Number.isFinite(n) ? n : 0;
        },
        docSizeLabel(d) {
          const n = this.docFileSize(d);
          if (n <= 0) return '—';
          if (n < 1024) return n + ' B';
          return (n / 1024).toFixed(n >= 10240 ? 0 : 1) + ' KB';
        },
        docExtractedText(d) {
          return this.pgText(d.extractedText || d.extracted_text || '');
        },
        openDocPreview(d) {
          if (!d) return;
          const raw = this.docExtractedText(d);
          this.docPreview = {
            name: this.docName(d),
            contentType: this.docContentType(d),
            sizeLabel: this.docSizeLabel(d),
            text: raw ? (raw.length > 60000 ? raw.slice(0, 60000) + '\n…' : raw) : '',
          };
          this.docPreviewOpen = true;
        },
        closeDocPreview() {
          this.docPreviewOpen = false;
          this.docPreview = null;
        },
        detailMeta(k) {
          if (!k) return '';
          const parts = [];
          const sched = this.pgText(k.syncSchedule || k.sync_schedule);
          if (sched) parts.push('schedule: ' + sched);
          const emb = this.llmName(this.embeddingId(k));
          if (emb) parts.push('emb: ' + emb);
          parts.push(this.docCount(k) + ' docs · ' + this.agentCount(k) + ' agents');
          return parts.join(' · ');
        },
        matchStatus(status, filter) {
          if (!filter) return true;
          const s = String(status || '').toLowerCase();
          if (filter === 'processing') {
            return ['processing', 'extracting', 'embedding', 'chunking'].includes(s);
          }
          if (filter === 'error_degraded') return s === 'error' || s === 'degraded';
          return s === filter;
        },
        countStatus(key) {
          return this.rows.filter((k) => this.matchStatus(this.statusOf(k), key)).length;
        },
        datasourcesByKind(kinds) {
          const set = new Set(kinds.map((k) => String(k).toLowerCase()));
          return this.datasources.filter((d) => set.has(String(d.kind || '').toLowerCase()));
        },

        get filtered() {
          const query = this.q.trim().toLowerCase();
          return this.rows.filter((k) => {
            const name = (k.name || '').toLowerCase();
            const slug = this.slugOf(k).toLowerCase();
            const desc = this.pgText(k.description).toLowerCase();
            if (query && !`${name} ${slug} ${desc}`.includes(query)) return false;
            if (this.statusFilter && !this.matchStatus(this.statusOf(k), this.statusFilter)) return false;
            if (this.sourceFilter && this.sourceType(k) !== this.sourceFilter) return false;
            if (this.embeddingFilter && this.embeddingId(k) !== this.embeddingFilter) return false;
            const docs = this.docCount(k);
            if (this.docsFilter === 'has' && docs <= 0) return false;
            if (this.docsFilter === 'empty' && docs > 0) return false;
            return true;
          });
        },
        get pagedRows() {
          const from = (this.page - 1) * this.limit;
          return this.filtered.slice(from, from + this.limit);
        },
        get allSelected() {
          return this.pagedRows.length > 0 && this.pagedRows.every((k) => this.selectedIds.includes(k.id));
        },
        get range() {
          if (!this.filtered.length) return '';
          const from = (this.page - 1) * this.limit + 1;
          const to = Math.min(this.page * this.limit, this.filtered.length);
          return `${from}–${to} of ${this.filtered.length}`;
        },
        get filteredDocs() {
          const q = this.docQ.trim().toLowerCase();
          return this.docs.filter((d) => !q || this.docName(d).toLowerCase().includes(q));
        },
        get pagedDocs() {
          const from = (this.docPage - 1) * this.docLimit;
          return this.filteredDocs.slice(from, from + this.docLimit);
        },

        setStatusFilter(v) { this.statusFilter = v; this.page = 1; this.selectedIds = []; },
        changePage(d) { this.page = Math.max(1, this.page + d); },
        toggleSelect(id) {
          this.selectedIds = this.selectedIds.includes(id)
            ? this.selectedIds.filter((x) => x !== id)
            : [...this.selectedIds, id];
        },
        toggleAll(checked) {
          this.selectedIds = checked ? this.pagedRows.map((k) => k.id) : [];
        },

        notFound: false,
        settingsOpen: true,
        tocSection: '',
        docPreviewOpen: false,
        docPreview: null,
        editorMode: false,

        editPath(id) {
          return '/admin/discover/knowledge/edit?id=' + encodeURIComponent(id || 'new');
        },
        gotoCreate() {
          window.location.href = this.editPath('new');
        },
        gotoEdit(k) {
          if (!k?.id) return;
          window.location.href = this.editPath(k.id);
        },
        backToList() {
          window.location.href = '/admin/discover/knowledge/';
        },
        jumpToSection(id) {
          if (!id) return;
          // WordPress folds: open native <details> (all sections are closable folds).
          if (id === 'settings') this.settingsOpen = true;
          if (id === 'documents') this.docsOpen = true;
          if (id === 'graph') {
            this.graphOpen = true;
            if (this.switchGraphTab) this.switchGraphTab(this.graphTab || 'nodes');
          }
          if (id === 'intelligence') {
            this.findingsOpen = true;
            if (!this.findings?.length && this.loadFindings) this.loadFindings();
          }
          if (id === 'catalog') {
            this.catalogOpen = true;
            if (!this.catalog?.length && this.loadCatalog) this.loadCatalog();
          }
          if (id === 'snapshots') {
            this.snapshotsOpen = true;
            if (this.loadSnapshots) this.loadSnapshots();
          }
          if (id === 'ingest') {
            this.ingestOpen = true;
            if (this.loadIngest) this.loadIngest();
          }
          this.$nextTick(() => {
            const root =
              (this.$el && this.$el.closest && this.$el.closest('.g2-page')) ||
              document.querySelector('.g2-page');
            if (!root) return;
            const el = root.querySelector('[data-kedit-sec="' + id + '"]');
            if (!el) return;
            if (el.tagName === 'DETAILS') el.open = true;
            this.tocSection = id;
            const y = el.getBoundingClientRect().top + window.scrollY - 110;
            window.scrollTo({ top: Math.max(0, y), behavior: 'smooth' });
            const focusable = el.querySelector('input, textarea, select, button, summary');
            if (focusable && typeof focusable.focus === 'function') {
              try { focusable.focus({ preventScroll: true }); } catch (_e) { /* ignore */ }
            }
          });
        },
        jumpToSettings() {
          this.jumpToSection('settings');
        },

        async initList() {
          this.editorMode = false;
          await this.load();
          // Legacy deep-link /knowledge/?id= → edit page
          try {
            const id = new URLSearchParams(window.location.search).get('id');
            if (id) {
              window.location.replace(this.editPath(id));
            }
          } catch (_e) { /* ignore */ }
        },

        async initEditor() {
          this.editorMode = true;
          this.notFound = false;
          const params = new URLSearchParams(window.location.search);
          const id = params.get('id') || 'new';
          await this.load();
          if (id === 'new') {
            this.openCreate();
            return;
          }
          const row = (this.rows || []).find((r) => String(r.id) === String(id));
          if (!row) {
            this.notFound = true;
            return;
          }
          this.openEdit(row);
          await this.openDetail(row);
          // Settings fold stays open; sync native <details open> if Alpine re-rendered.
          this.settingsOpen = true;
          this.$nextTick(() => {
            const el = document.getElementById('knowledge-settings');
            if (el && el.tagName === 'DETAILS') el.open = true;
          });
        },

        async load() {
          this.loading = true;
          try {
            const [kr, lr, dr] = await Promise.all([
              fetch('/api/v1/knowledge', { credentials: 'include' }),
              fetch('/api/v1/llm', { credentials: 'include' }),
              fetch('/api/v1/datasources', { credentials: 'include' }),
            ]);
            this.rows = (kr.ok ? await kr.json() : []) || [];
            const llms = (lr.ok ? await lr.json() : []) || [];
            this.embeddingLlms = llms.filter((l) => {
              const t = String(
                l.type || l.llm_type || l.extra?.gm?.type || '',
              ).toLowerCase();
              return t === 'embeddings' || t === 'embedding';
            }).filter((l) => l.enabled !== false);
            this.chatLlms = llms.filter((l) => {
              const t = String(
                l.type || l.llm_type || l.extra?.gm?.type || '',
              ).toLowerCase();
              return t !== 'embeddings' && t !== 'embedding' && l.enabled !== false;
            });
            this.datasources = (dr.ok ? await dr.json() : []) || [];
          } catch (_e) {
            this.rows = [];
            this.embeddingLlms = [];
            this.chatLlms = [];
            this.datasources = [];
          } finally {
            this.loading = false;
          }
        },

        openCreate() {
          this.editing = false;
          this.editingId = '';
          this.slugTouched = false;
          this.form = this.blankForm();
          this.error = '';
          this.probeMsg = '';
          this.modalOpen = true;
          this.detail = null;
          this.detailOpen = false;
          this.settingsOpen = true;
        },
        openEdit(k) {
          if (!k?.id) return;
          this.editing = true;
          this.editingId = k.id;
          this.slugTouched = true;
          this.error = '';
          this.probeMsg = '';
          let graphText = '{"schema_hint":"","max_traversal_depth":5}';
          const cfg = k.graphConfig || k.graph_config;
          if (cfg) {
            try {
              graphText = typeof cfg === 'string' ? cfg : JSON.stringify(cfg, null, 2);
            } catch (_e) { /* keep default */ }
          }
          this.form = {
            ...this.blankForm(),
            name: k.name || '',
            slug: this.slugOf(k),
            description: this.pgText(k.description),
            source_type: this.sourceType(k),
            embedding_llm_id: this.embeddingId(k),
            extraction_mode: this.pgText(k.extractionMode || k.extraction_mode) || 'inherit',
            extraction_ocr_mode: this.pgText(k.extractionOcrMode || k.extraction_ocr_mode) || 'inherit',
            discovery_profile: this.pgText(k.discoveryProfile || k.discovery_profile) || 'off',
            di_enabled: !!(k.di_enabled ?? k.diEnabled) || (String(this.pgText(k.discoveryProfile || k.discovery_profile) || 'off').toLowerCase() !== 'off'),
            di_auto_create_dp: !!(k.di_auto_create_dp ?? k.diAutoCreateDp),
            di_schema_drift_on_sync: !!(k.di_schema_drift_on_sync ?? k.diSchemaDriftOnSync),
            di_llm_id: this.pgText(k.di_llm_id || k.diLlmId) || '',
            di_llm_probed: !!(k.di_llm_probed ?? k.diLlmProbed),
            sync_schedule: this.pgText(k.syncSchedule || k.sync_schedule),
            graph_config_text: graphText,
            graph_write_enabled: !!(k.graphWriteEnabled ?? k.graph_write_enabled),
            data_classification: k.dataClassification || k.data_classification || 'unclassified',
            contains_pii: !!(k.containsPii ?? k.contains_pii),
            acl_emails: '',
            acl_groups: '',
          };
          this.loadKnowledgeACL(k.id);
          this.modalOpen = true;
        },
        closeModal() {
          if (this.editorMode) {
            this.backToList();
            return;
          }
          this.modalOpen = false;
          this.error = '';
          this.probeMsg = '';
        },
        async loadKnowledgeACL(id) {
          if (!id) return;
          try {
            const res = await fetch('/api/v1/resource-acl?resource_type=knowledge&resource_id=' + encodeURIComponent(id), { credentials: 'include' });
            if (!res.ok) return;
            const body = await res.json();
            if (this.editingId !== id) return;
            this.form.acl_emails = (body.emails || []).join(', ');
            this.form.acl_groups = (body.groups || []).join(', ');
          } catch (_e) { /* keep blank */ }
        },

        wrapDriveSa(raw) {
          const t = (raw || '').trim();
          if (!t) return null;
          try {
            const j = JSON.parse(t);
            if (j.service_account_json) return { service_account_json: j.service_account_json };
            return { service_account_json: j };
          } catch (_e) { return null; }
        },
        parseWebConfig() {
          const raw = String(this.form.web_inline_config_text || '').trim();
          if (!raw) return {};
          try {
            const j = JSON.parse(raw);
            if (j.url && !j.seed_urls) {
              return { seed_urls: [String(j.url).trim()].filter(Boolean), ...j };
            }
            return j;
          } catch (_e) {
            return { __error: 'Invalid web_inline_config JSON.' };
          }
        },
        parseGraphConfig() {
          const raw = String(this.form.graph_config_text || '').trim();
          if (!raw) return {};
          try {
            return JSON.parse(raw);
          } catch (_e) {
            return { __error: 'Invalid graph_config JSON.' };
          }
        },

        buildCreateBody() {
          const f = this.form;
          const body = {
            name: (f.name || '').trim(),
            description: (f.description || '').trim(),
            source_type: f.source_type,
            extraction_mode: f.extraction_mode || 'inherit',
            extraction_ocr_mode: f.extraction_ocr_mode || 'inherit',
            discovery_profile: f.di_enabled ? 'deep' : 'off',
            di_enabled: !!f.di_enabled,
            di_auto_create_dp: !!f.di_auto_create_dp,
            di_schema_drift_on_sync: !!f.di_schema_drift_on_sync,
            di_llm_id: f.di_llm_id || null,
          };
          const slug = this.effectiveSlug();
          if (slug) body.slug = slug;
          if (f.source_type !== 'graph') body.embedding_llm_id = f.embedding_llm_id;
          if (this.isSyncable(f.source_type)) body.sync_schedule = f.sync_schedule || '';

          if (f.source_type === 's3') {
            body.s3_connection_mode = f.s3_connection_mode || 'platform';
            if (body.s3_connection_mode === 'platform') {
              body.s3_bucket = (f.s3_bucket || '').trim();
              body.s3_prefix = (f.s3_prefix || '').trim();
            } else if (body.s3_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
              body.s3_bucket = (f.s3_bucket || '').trim();
              body.s3_prefix = (f.s3_prefix || '').trim();
            } else {
              body.s3_inline_config = {
                aws_access_key_id: (f.aws_access_key_id || '').trim(),
                aws_secret_access_key: f.aws_secret_access_key || '',
                aws_region: (f.aws_region || 'us-east-1').trim(),
                endpoint_url: (f.endpoint_url || '').trim(),
                bucket_name: (f.bucket_name || '').trim(),
                path_prefix: (f.path_prefix || '').trim(),
              };
              body.s3_prefix = body.s3_inline_config.path_prefix;
            }
          }
          if (f.source_type === 'drive') {
            body.drive_connection_mode = f.drive_connection_mode || 'external_inline';
            body.drive_folder_id = (f.drive_folder_id || '').trim();
            if (body.drive_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
            } else {
              const wrap = this.wrapDriveSa(f.drive_sa_json);
              if (wrap) body.drive_inline_config = wrap;
            }
          }
          if (f.source_type === 'git') {
            body.git_connection_mode = f.git_connection_mode || 'external_inline';
            body.git_path_prefix = (f.git_path_prefix || '').trim();
            body.git_branch = (f.git_branch || '').trim();
            if (body.git_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
            } else {
              body.git_inline_config = {
                repo_url: (f.repo_url || '').trim(),
                user_name: (f.user_name || '').trim(),
                user_pat: f.user_pat || '',
              };
            }
          }
          if (f.source_type === 'web') {
            const cfg = this.parseWebConfig();
            if (cfg.__error) return { __error: cfg.__error };
            body.web_inline_config = cfg;
          }
          if (f.source_type === 'rss') body.feed_url = (f.feed_url || '').trim();
          if (f.source_type === 'microsoft365') {
            body.microsoft365_connection_mode = f.microsoft365_connection_mode || 'external_inline';
            body.microsoft365_folder_path = (f.microsoft365_folder_path || '').trim();
            if (body.microsoft365_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
            } else {
              const raw = String(f.microsoft365_inline_json || '').trim();
              if (raw) {
                try {
                  body.microsoft365_inline_config = JSON.parse(raw);
                } catch (_e) {
                  return { __error: 'Invalid Microsoft 365 inline JSON.' };
                }
              }
            }
          }
          if (f.source_type === 'azure_blob') {
            body.azure_blob_connection_mode = f.azure_blob_connection_mode || 'external_inline';
            body.azure_blob_prefix = (f.azure_blob_prefix || '').trim();
            body.azure_blob_file_pattern = (f.azure_blob_file_pattern || '*').trim() || '*';
            if (body.azure_blob_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
            } else {
              const raw = String(f.azure_blob_inline_json || '').trim();
              if (raw) {
                try {
                  body.azure_blob_inline_config = JSON.parse(raw);
                } catch (_e) {
                  return { __error: 'Invalid Azure Blob inline JSON.' };
                }
              }
            }
          }
          if (f.source_type === 'sftp') {
            const gb = Number(f.sftp_archive_max_gb) || 0;
            body.sftp_inline_config = {
              host: (f.sftp_host || '').trim(),
              port: Number(f.sftp_port) || 22,
              username: (f.sftp_username || '').trim(),
              password: f.sftp_password || '',
              private_key: f.sftp_private_key || '',
              remote_path: (f.sftp_remote_path || '').trim(),
              file_pattern: (f.sftp_file_pattern || '*').trim() || '*',
              blob_mode: f.sftp_blob_mode || 'remote',
              ack: f.sftp_blob_mode === 'mirror' ? (f.sftp_ack || 'delete') : '',
              remote_done_path: f.sftp_ack === 'move' ? (f.sftp_done_path || '').trim() : '',
              archive_after_days: f.sftp_blob_mode === 'mirror' ? (Number(f.sftp_archive_days) || 0) : 0,
              archive_max_bytes: f.sftp_blob_mode === 'mirror' && gb > 0 ? Math.round(gb * 1024 * 1024 * 1024) : 0,
              archive_action: 'delete',
              host_key_policy: 'accept_new',
            };
          }
          if (f.source_type === 'azure_ai_search') {
            body.azure_search_connection_mode = f.azure_search_connection_mode || 'external_inline';
            if (body.azure_search_connection_mode === 'external_datasource') {
              body.datasource_id = f.datasource_id;
            } else {
              const raw = String(f.azure_search_inline_json || '').trim();
              if (raw) {
                try {
                  body.azure_search_inline_config = JSON.parse(raw);
                } catch (_e) {
                  return { __error: 'Invalid Azure AI Search inline JSON.' };
                }
              } else {
                const authUI = f.azure_search_auth || 'key';
                const authType = authUI === 'entra' ? 'entra_client' : (authUI === 'key' ? 'api_key' : authUI);
                body.azure_search_inline_config = {
                  mode: f.azure_search_mode || 'index',
                  endpoint: (f.azure_search_endpoint || '').trim(),
                  index_name: (f.azure_search_index || '').trim(),
                  knowledge_base_name: (f.azure_search_kb || '').trim(),
                  auth_type: authType,
                  api_key: f.azure_search_api_key || '',
                  id_field: (f.azure_search_id_field || 'id').trim() || 'id',
                  title_field: (f.azure_search_title_field || 'title').trim() || 'title',
                  content_fields: String(f.azure_search_content_fields || 'content')
                    .split(',')
                    .map((s) => s.trim())
                    .filter(Boolean),
                };
              }
            }
          }
          if (f.source_type === 'graph') {
            const cfg = this.parseGraphConfig();
            if (cfg.__error) return { __error: cfg.__error };
            body.graph_config = cfg;
          }
          return body;
        },

        buildProbePayload(kind) {
          const f = this.form;
          if (kind === 's3') {
            const payload = { s3_connection_mode: f.s3_connection_mode || 'platform' };
            if (payload.s3_connection_mode === 'platform') {
              payload.s3_bucket = (f.s3_bucket || '').trim();
              payload.s3_prefix = (f.s3_prefix || '').trim();
            } else if (payload.s3_connection_mode === 'external_datasource') {
              payload.datasource_id = f.datasource_id;
              payload.s3_bucket = (f.s3_bucket || '').trim();
              payload.s3_prefix = (f.s3_prefix || '').trim();
            } else {
              payload.s3_inline_config = {
                aws_access_key_id: (f.aws_access_key_id || '').trim(),
                aws_secret_access_key: f.aws_secret_access_key || '',
                aws_region: (f.aws_region || 'us-east-1').trim(),
                endpoint_url: (f.endpoint_url || '').trim(),
                bucket_name: (f.bucket_name || '').trim(),
                path_prefix: (f.path_prefix || '').trim(),
              };
              payload.s3_prefix = payload.s3_inline_config.path_prefix;
            }
            return payload;
          }
          if (kind === 'drive') {
            const mode = f.drive_connection_mode || 'external_inline';
            const payload = {
              drive_connection_mode: mode,
              drive_folder_id: (f.drive_folder_id || '').trim(),
            };
            if (mode === 'external_datasource') payload.datasource_id = f.datasource_id;
            else payload.drive_inline_config = this.wrapDriveSa(f.drive_sa_json) || { service_account_json: {} };
            return payload;
          }
          if (kind === 'git') {
            const mode = f.git_connection_mode || 'external_inline';
            const payload = {
              git_connection_mode: mode,
              git_path_prefix: (f.git_path_prefix || '').trim(),
              git_branch: (f.git_branch || '').trim(),
            };
            if (mode === 'external_datasource') payload.datasource_id = f.datasource_id;
            else {
              payload.git_inline_config = {
                repo_url: (f.repo_url || '').trim(),
                user_name: (f.user_name || '').trim(),
                user_pat: f.user_pat || '',
              };
            }
            return payload;
          }
          if (kind === 'web') {
            const cfg = this.parseWebConfig();
            return { web_inline_config: cfg.__error ? {} : cfg };
          }
          if (kind === 'rss') return { feed_url: (f.feed_url || '').trim() };
          if (kind === 'microsoft365') {
            const mode = f.microsoft365_connection_mode || 'external_inline';
            const payload = {
              microsoft365_connection_mode: mode,
              microsoft365_folder_path: (f.microsoft365_folder_path || '').trim(),
            };
            if (mode === 'external_datasource') payload.datasource_id = f.datasource_id;
            else {
              try {
                payload.microsoft365_inline_config = JSON.parse(String(f.microsoft365_inline_json || '{}'));
              } catch (_e) {
                payload.microsoft365_inline_config = {};
              }
            }
            return payload;
          }
          if (kind === 'sftp') {
            const body = this.buildCreateBody();
            return { sftp_inline_config: body.sftp_inline_config || {} };
          }
          return {};
        },

        async probe(kind) {
          this.probing = true;
          this.probeMsg = 'Testing…';
          const path = kind === 'microsoft365' ? 'microsoft365-probe' : `${kind}-probe`;
          try {
            const res = await fetch(`/api/v1/knowledge/${path}`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(this.buildProbePayload(kind)),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok || data.ok === false) {
              this.probeMsg = data.message || data.error || 'Connection failed';
            } else {
              this.probeMsg = data.message || 'Connected';
            }
          } catch (e) {
            this.probeMsg = e.message || 'Probe failed';
          } finally {
            this.probing = false;
          }
        },

        async save() {
          if (this.editing) return this.saveEdit();
          return this.saveCreate();
        },

        async saveCreate() {
          const body = this.buildCreateBody();
          if (body.__error) { this.error = body.__error; return; }
          if (!body.name) { this.error = 'Name is required.'; return; }
          if (body.di_enabled) {
            this.error = this.t('knowledge.diCreateBlocked', 'Create the collection first, then enable Data Intelligence and probe the DI LLM.');
            window.gmToast?.({ message: this.error, type: 'error' });
            return;
          }
          if (body.source_type !== 'graph' && !body.embedding_llm_id) {
            this.error = 'Select an embedding model.';
            return;
          }
          if (body.source_type === 'rss' && !body.feed_url) { this.error = 'Feed URL is required.'; return; }
          if (body.source_type === 'git' && body.git_connection_mode !== 'external_datasource' && !body.git_inline_config?.repo_url) {
            this.error = 'Repo URL is required.';
            return;
          }
          if (body.source_type === 'drive' && body.drive_connection_mode !== 'external_datasource' && !body.drive_inline_config) {
            this.error = 'Valid service account JSON is required.';
            return;
          }
          if (['s3', 'drive', 'git', 'microsoft365'].includes(body.source_type)) {
            const modeKey = body.source_type === 's3' ? 's3_connection_mode'
              : body.source_type === 'drive' ? 'drive_connection_mode'
              : body.source_type === 'git' ? 'git_connection_mode'
              : 'microsoft365_connection_mode';
            if (body[modeKey] === 'external_datasource' && !body.datasource_id) {
              this.error = 'Select a datasource.';
              return;
            }
          }
          this.saving = true;
          this.error = '';
          try {
            const res = await fetch('/api/v1/knowledge', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.error = data.error || 'Could not create collection.';
              return;
            }
            await this.load();
            const created = data?.id ? data : null;
            if (created?.id) {
              window.location.href = this.editPath(created.id);
              return;
            }
            this.backToList();
          } catch (_e) {
            this.error = 'An error occurred. Try again.';
          } finally {
            this.saving = false;
          }
        },

        async saveEdit() {
          if (!this.form.name?.trim()) { this.error = 'Name is required.'; return; }
          if (this.form.source_type !== 'graph' && !this.form.embedding_llm_id) {
            this.error = 'Select an embedding model.';
            return;
          }
          if (this.diSaveBlocked()) {
            this.error = this.t('knowledge.diProbeBeforeSave', 'Probe the DI LLM successfully before saving with Data Intelligence on.');
            window.gmToast?.({ message: this.error, type: 'error' });
            return;
          }
          this.saving = true;
          this.error = '';
          const body = {
            name: this.form.name.trim(),
            description: (this.form.description || '').trim(),
            extraction_mode: this.form.extraction_mode,
            extraction_ocr_mode: this.form.extraction_ocr_mode,
            discovery_profile: this.form.di_enabled ? 'deep' : 'off',
            di_enabled: !!this.form.di_enabled,
            di_auto_create_dp: !!this.form.di_auto_create_dp,
            di_schema_drift_on_sync: !!this.form.di_schema_drift_on_sync,
            di_llm_id: this.form.di_llm_id || null,
            data_classification: this.form.data_classification || 'unclassified',
            contains_pii: !!this.form.contains_pii,
          };
          const slug = this.effectiveSlug();
          if (slug) body.slug = slug;
          if (this.form.source_type !== 'graph') body.embedding_llm_id = this.form.embedding_llm_id;
          if (this.isSyncable(this.form.source_type)) body.sync_schedule = this.form.sync_schedule || '';
          if (this.form.source_type === 'graph') {
            const cfg = this.parseGraphConfig();
            if (cfg.__error) { this.error = cfg.__error; this.saving = false; return; }
            body.graph_config = cfg;
            body.graph_write_enabled = !!this.form.graph_write_enabled;
          }
          try {
            const res = await fetch('/api/v1/knowledge/' + this.editingId, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.error = data.error || 'Could not save.';
              return;
            }
            const emails = (this.form.acl_emails || '').split(',').map((s) => s.trim()).filter(Boolean);
            const groups = (this.form.acl_groups || '').split(',').map((s) => s.trim()).filter(Boolean);
            const aclRes = await fetch('/api/v1/resource-acl', {
              method: 'PUT',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ resource_type: 'knowledge', resource_id: this.editingId, emails, groups }),
            });
            if (!aclRes.ok) {
              const aclData = await aclRes.json().catch(() => ({}));
              this.error = aclData.error || 'Saved the collection, but not who can use it.';
              return;
            }
            await this.load();
            const updated = this.rows.find((x) => x.id === this.editingId);
            if (updated) {
              this.detail = updated;
              this.openEdit(updated);
            }
            if (window.gmToast) {
              window.gmToast({ message: this.t('knowledge.saved', 'Collection saved'), type: 'success' });
            }
          } catch (_e) {
            this.error = 'An error occurred. Try again.';
          } finally {
            this.saving = false;
          }
        },

        async openDetail(k) {
          this.detail = k;
          this.detailOpen = true;
          this.detailError = '';
          this.docQ = '';
          this.docPage = 1;
          this.graphTab = 'nodes';
          this.graphNodeQ = '';
          this.graphViewStats = '';
          this.graphMutations = [];
          this.hideAddNodeForm();
          this.hideAddEdgeForm();
          this.extractionMsg = '';
          this.extractionTestText = '';
          this.findingsStatus = '';
          this.findingsType = '';
          this.findingsOpen = false;
          this.findingsOffset = 0;
          this.docsOpen = false;
          this.graphOpen = false;
          this.catalogOpen = false;
          this.snapshotsOpen = false;
          this.ingestOpen = false;
          this.settingsOpen = true; // Settings fold starts open
          this.initGraphSettingsFromDetail(k);
          await this.refreshDetail(k.id);
        },
        closeDetail() {
          this.destroyGraphCy();
          this.detailOpen = false;
          this.detail = null;
          this.docs = [];
          this.graphNodes = [];
          this.graphEdges = [];
          this.graphMutations = [];
          this.findings = [];
          this.findingsTotal = 0;
          this.snapshots = [];
        },

        openDocAcl(d) {
          this.docAclTarget = d;
          this.docAclInput = (d?.allowed_groups || []).join(', ');
          this.docAclMsg = '';
        },
        async saveDocAcl() {
          if (!this.detail?.id || !this.docAclTarget?.id) return;
          this.saving = true;
          this.docAclMsg = '';
          try {
            const groups = String(this.docAclInput || '').split(',').map((s) => s.trim()).filter(Boolean);
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/documents/${this.docAclTarget.id}/acl`, {
              method: 'PUT',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ allowed_groups: groups }),
            });
            const body = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(body.error || ('HTTP ' + res.status));
            this.docAclMsg = 'Saved.';
            await this.loadDocs();
            this.docAclTarget = null;
          } catch (e) {
            this.docAclMsg = String(e?.message || e);
          } finally {
            this.saving = false;
          }
        },
        async retryDoc(d) {
          if (!this.detail?.id || !d?.id) return;
          const ok = await window.gmConfirm({
            title: 'Retry ingest',
            message: 'Re-queue extraction and indexing for this file?',
            confirmText: 'Retry',
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/documents/${d.id}/retry`, {
              method: 'POST',
              credentials: 'include',
            });
            if (!res.ok) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Retry failed.';
              return;
            }
            await this.loadDocs();
          } finally {
            this.saving = false;
          }
        },

        async deleteDoc(d) {
          if (!this.detail?.id || !d?.id) return;
          const ok = await window.gmConfirm({
            title: 'Remove document',
            message: 'Remove this file from the collection and delete its vectors?',
            confirmText: 'Remove',
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/documents/${d.id}`, {
              method: 'DELETE',
              credentials: 'include',
            });
            if (!res.ok) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Delete failed.';
              return;
            }
            await this.loadDocs();
            await this.load();
          } finally {
            this.saving = false;
          }
        },
    };
  };
})();
