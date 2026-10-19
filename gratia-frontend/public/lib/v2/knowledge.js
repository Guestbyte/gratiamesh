    document.addEventListener('alpine:init', () => {
      window.Alpine.data('g2Knowledge', () => ({
        helpSec: null,
        helpCatalog: {
          page: {
            titleKey: 'knowledge.helpPageTitle', title: 'About Knowledge',
            intros: [{ key: 'knowledge.helpPageIntro', fallback: 'Collections used for RAG retrieval, with sync sources, chunking, embeddings and graph memory.' }],
            fields: [
              { labelKey: 'common.newKnowledge', label: 'New collection', textKey: 'knowledge.helpNew', fallback: 'creates a collection (files, sync sources or memory).' },
              { labelKey: 'common.documents', label: 'Documents', textKey: 'knowledge.helpDocuments', fallback: 'files indexed into the collection after upload/reindex.' },
              { labelKey: 'knowledge.extractionConfigTitle', label: 'Entity extraction', textKey: 'knowledge.helpExtraction', fallback: 'LLM-driven extraction of entities and relationships for graph memory.' },
            ],
            noteKey: 'knowledge.helpNote', noteFallback: 'Reindex after schema changes; search uses hybrid RRF over embeddings and keywords.',
          },
          form: {
            titleKey: 'knowledge.helpFormTitle', title: 'Collection form',
            intros: [{ key: 'knowledge.helpFormIntro', fallback: 'Name, embedding model and optional source type for the collection.' }],
          },
          detail: {
            titleKey: 'knowledge.helpDetailTitle', title: 'Collection detail',
            intros: [{ key: 'knowledge.helpDetailIntro', fallback: 'Status, sync sources and documents of the collection, with actions like reindex and settings.' }],
          },
          extraction: {
            titleKey: 'knowledge.helpExtractionTitle', title: 'Entity extraction',
            intros: [{ key: 'knowledge.helpExtractionIntro', fallback: 'Extract entities and relationships from documents into graph memory to power more grounded answers.' }],
          },
          documents: {
            titleKey: 'knowledge.helpDocumentsTitle', title: 'Documents',
            intros: [{ key: 'knowledge.helpDocumentsIntro', fallback: 'Files indexed in the collection. Upload, reindex or remove them individually.' }],
          },
        },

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
        rows: [],
        embeddingLlms: [],
        datasources: [],
        loading: true,
        saving: false,
        probing: false,
        probeMsg: '',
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
        docQ: '',
        docPage: 1,
        docLimit: 10,
        form: {},

        graphTab: 'nodes',
        graphNodes: [],
        graphEdges: [],
        graphMutations: [],
        graphNodesLoading: false,
        graphEdgesLoading: false,
        graphMutationsLoading: false,
        graphViewLoading: false,
        graphViewStats: '',
        graphNodeQ: '',
        graphWriteEnabled: false,
        graphSettingsConfigText: '',
        graphSettingsMsg: '',
        graphCy: null,
        graphNodeNameById: {},
        showAddNodeForm: false,
        showAddEdgeForm: false,
        addNodeForm: { name: '', label: 'Entity' },
        addEdgeForm: { relType: '', sourceNodeId: '', targetNodeId: '' },
        extractionForm: { prompt: '', entityTypes: '', relTypes: '', entityEmbed: false, requireShaped: true },
        extractionTestText: '',
        extractionMsg: '',

        findings: [],
        findingsTotal: 0,
        findingsLoading: false,
        findingsStatus: '',
        findingsType: '',
        findingsOpen: true,

        catalog: [],
        catalogLoading: false,
        catalogOpen: true,
        gateResult: null,
        gateForDpId: '',
        lineage: [],
        lineageLoading: false,
        lineageOpen: false,
        lineageForDpId: '',

        // Data contract UI (PLAN_DATA_CONTRACTS.md §5 UI admin).
        async loadCatalog() {
          if (!this.detail?.id) return;
          this.catalogLoading = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/catalog`, { credentials: 'include' });
            if (!res.ok) {
              this.detailError = `Could not load catalog (${res.status}).`;
              return;
            }
            const data = await res.json();
            this.catalog = data?.data_products || [];
          } catch (e) {
            this.detailError = e.message || 'Could not load catalog.';
          } finally {
            this.catalogLoading = false;
          }
        },
        validationBadgeClass(status) {
          const s = String(status || 'unknown').toLowerCase();
          if (s === 'passed') return 'g2-badge--success';
          if (s === 'failed') return 'g2-badge--danger';
          if (s === 'degraded') return 'g2-badge--warn';
          return 'g2-badge--neutral';
        },
        dpStatusClass(status) {
          const s = String(status || '').toLowerCase();
          if (s === 'production' || s === 'published') return 'g2-badge--success';
          if (s === 'in_review') return 'g2-badge--warn';
          if (s === 'deprecated' || s === 'archived') return 'g2-badge--danger';
          return 'g2-badge--neutral';
        },
        fmtAge(after) {
          if (!after) return '—';
          const ms = Date.now() - new Date(after).getTime();
          if (ms < 60000) return this.t('knowledge.ageJustNow', 'just now');
          if (ms < 3600000) return this.t('knowledge.ageMin', '{n}m ago', { n: Math.max(1, Math.floor(ms / 60000)) });
          if (ms < 86400000) return this.t('knowledge.ageHour', '{n}h ago', { n: Math.floor(ms / 3600000) });
          return this.t('knowledge.ageDay', '{n}d ago', { n: Math.floor(ms / 86400000) });
        },
        async certifyDp(dp) {
          if (!dp?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.certifyTitle', 'Certify data product'),
            message: this.t('knowledge.certifyConfirm', 'Run the data contract gate and promote to production if it passes?'),
            confirmText: this.t('knowledge.certifyRun', 'Run gate'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/catalog/products/${dp.id}/certify`, {
              method: 'POST',
              credentials: 'include',
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Certify failed.';
              return;
            }
            this.gateResult = data?.gate || null;
            this.gateForDpId = dp.id;
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Certify failed.';
          } finally {
            this.saving = false;
          }
        },
        gateItemClass(item) {
          return item?.passed ? 'g2-badge--success' : 'g2-badge--danger';
        },
        async openLineage(dp) {
          if (!dp?.id) return;
          this.lineageForDpId = dp.id;
          this.lineageOpen = true;
          this.lineageLoading = true;
          try {
            const res = await fetch(`/api/v1/knowledge/catalog/products/${dp.id}/lineage`, { credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            this.lineage = data?.items || [];
          } catch (e) {
            this.lineage = [];
            this.detailError = e.message || 'Could not load lineage.';
          } finally {
            this.lineageLoading = false;
          }
        },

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
            graph_config_text: '{"schema_hint":"","max_traversal_depth":5}',
            graph_write_enabled: false,
            data_classification: 'unclassified',
            contains_pii: false,
            acl_emails: '',
            acl_groups: '',
          };
        },

        pgText(v) {
          if (v == null) return '';
          if (typeof v === 'string') return v;
          if (typeof v === 'object' && 'String' in v) return v.Valid === false ? '' : String(v.String || '');
          if (typeof v === 'object' && 'UUID' in v) return v.Valid === false ? '' : String(v.UUID || '');
          return String(v);
        },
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
          return ['s3', 'drive', 'git', 'web', 'rss', 'microsoft365'].includes(st);
        },
        discoveryProfile(k) {
          return String(this.pgText(k?.discoveryProfile || k?.discovery_profile) || 'off').toLowerCase();
        },
        graphCountsLabel() {
          const k = this.detail;
          if (!k) return '';
          const nodes = k.nodeCount ?? k.node_count ?? this.graphNodes.length ?? 0;
          const edges = k.edgeCount ?? k.edge_count ?? this.graphEdges.length ?? 0;
          return `${nodes} nodes · ${edges} edges`;
        },
        syncPath(st) {
          return {
            s3: 'sync-s3',
            drive: 'sync-drive',
            git: 'sync-git',
            web: 'sync-web',
            rss: 'sync-rss',
            microsoft365: 'sync-microsoft365',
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
            this.datasources = (dr.ok ? await dr.json() : []) || [];
          } catch (_e) {
            this.rows = [];
            this.embeddingLlms = [];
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
            discovery_profile: f.discovery_profile || 'off',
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
            this.closeModal();
            await this.load();
            const created = data?.id ? data : null;
            if (created?.id) await this.openDetail(created);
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
          this.saving = true;
          this.error = '';
          const body = {
            name: this.form.name.trim(),
            description: (this.form.description || '').trim(),
            extraction_mode: this.form.extraction_mode,
            extraction_ocr_mode: this.form.extraction_ocr_mode,
            discovery_profile: this.form.discovery_profile,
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
            this.closeModal();
            await this.load();
            if (this.detail?.id === this.editingId) {
              this.detail = this.rows.find((x) => x.id === this.editingId) || this.detail;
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
          this.findingsOpen = true;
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
        },
        initGraphSettingsFromDetail(k) {
          if (!k) return;
          this.graphWriteEnabled = !!(k.graphWriteEnabled ?? k.graph_write_enabled);
          const cfg = k.graphConfig || k.graph_config;
          if (cfg) {
            try {
              this.graphSettingsConfigText = typeof cfg === 'string' ? cfg : JSON.stringify(cfg, null, 2);
            } catch (_e) {
              this.graphSettingsConfigText = '{"schema_hint":"","max_traversal_depth":5}';
            }
          } else {
            this.graphSettingsConfigText = '{"schema_hint":"","max_traversal_depth":5}';
          }
          this.graphSettingsMsg = '';
        },
        async refreshDetail(id) {
          if (!id) return;
          this.docsLoading = true;
          try {
            const isGraph = this.detail && this.sourceType(this.detail) === 'graph';
            const fetches = [fetch(`/api/v1/knowledge/${id}`, { credentials: 'include' })];
            if (!isGraph) fetches.unshift(fetch(`/api/v1/knowledge/${id}/documents`, { credentials: 'include' }));
            const results = await Promise.all(fetches);
            if (!isGraph) {
              const dr = results[0];
              const gr = results[1];
              this.docs = (dr.ok ? await dr.json() : []) || [];
              if (gr.ok) {
                const g = await gr.json();
                this.detail = { ...this.detail, ...g };
                this.initGraphSettingsFromDetail(this.detail);
                if (Array.isArray(g.documents) && g.documents.length && !this.docs.length) {
                  this.docs = g.documents;
                }
              }
            } else {
              const gr = results[0];
              if (gr.ok) {
                const g = await gr.json();
                this.detail = { ...this.detail, ...g };
                this.initGraphSettingsFromDetail(this.detail);
              }
              this.docs = [];
              await this.switchGraphTab(this.graphTab || 'nodes');
            }
            if (this.discoveryProfile(this.detail) !== 'off') {
              await this.loadFindings();
            } else {
              this.findings = [];
              this.findingsTotal = 0;
            }
            await this.loadCatalog();
          } catch (_e) {
            this.docs = [];
          } finally {
            this.docsLoading = false;
          }
        },
        async loadDocs() {
          if (!this.detail?.id) return;
          await this.refreshDetail(this.detail.id);
        },

        async switchGraphTab(tab) {
          this.graphTab = tab;
          if (tab === 'nodes') await this.loadGraphNodes();
          else if (tab === 'edges') {
            await this.loadGraphNodes();
            await this.loadGraphEdges();
          } else if (tab === 'graphview') {
            await this.$nextTick();
            await this.loadGraphView();
          } else if (tab === 'mutations') await this.loadGraphMutations();
          else if (tab === 'settings') await this.loadExtractionConfig();
        },
        hideAddNodeForm() {
          this.showAddNodeForm = false;
          this.addNodeForm = { name: '', label: 'Entity' };
        },
        hideAddEdgeForm() {
          this.showAddEdgeForm = false;
          this.addEdgeForm = { relType: '', sourceNodeId: '', targetNodeId: '' };
        },
        async submitAddGraphNode() {
          if (!this.detail?.id) return;
          const name = String(this.addNodeForm.name || '').trim();
          if (!name) {
            this.detailError = this.t('knowledge.graphNodeNameRequired', 'Node name required.');
            return;
          }
          const label = String(this.addNodeForm.label || '').trim() || 'Entity';
          this.saving = true;
          this.detailError = '';
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/nodes`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ name, label }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || this.t('knowledge.graphCreateNodeFailed', 'Could not create node.');
              return;
            }
            this.hideAddNodeForm();
            await this.loadGraphNodes();
            await this.load();
            this.detail = this.rows.find((x) => x.id === this.detail.id) || this.detail;
          } catch (e) {
            this.detailError = e.message || this.t('knowledge.graphCreateNodeFailed', 'Could not create node.');
          } finally {
            this.saving = false;
          }
        },
        async submitAddGraphEdge() {
          if (!this.detail?.id) return;
          const relType = String(this.addEdgeForm.relType || '').trim();
          const sourceNodeId = String(this.addEdgeForm.sourceNodeId || '').trim();
          const targetNodeId = String(this.addEdgeForm.targetNodeId || '').trim();
          if (!relType || !sourceNodeId || !targetNodeId) {
            this.detailError = this.t('knowledge.graphEdgeFieldsRequired', 'rel_type, source and target are required.');
            return;
          }
          this.saving = true;
          this.detailError = '';
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/edges`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({
                rel_type: relType,
                source_node_id: sourceNodeId,
                target_node_id: targetNodeId,
              }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || this.t('knowledge.graphCreateEdgeFailed', 'Could not create edge.');
              return;
            }
            this.hideAddEdgeForm();
            await this.loadGraphEdges();
            await this.load();
            this.detail = this.rows.find((x) => x.id === this.detail.id) || this.detail;
          } catch (e) {
            this.detailError = e.message || this.t('knowledge.graphCreateEdgeFailed', 'Could not create edge.');
          } finally {
            this.saving = false;
          }
        },
        mutationStatusClass(m) {
          const s = String(m?.status || '').toLowerCase();
          if (s === 'failed') return 'off';
          if (s === 'pending' || s === 'running') return 'warn';
          if (s === 'done' || s === 'completed' || s === 'ok') return 'ok';
          return 'muted';
        },
        fmtMutationTime(m) {
          const raw = m?.createdAt || m?.created_at;
          if (!raw) return '—';
          try {
            const d = new Date(raw);
            if (Number.isNaN(d.getTime())) return String(raw);
            return d.toLocaleString(window.i18nLocale === 'es' ? 'es' : 'en');
          } catch (_e) {
            return String(raw);
          }
        },
        async loadGraphMutations() {
          if (!this.detail?.id) return;
          this.graphMutationsLoading = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/mutations`, {
              credentials: 'include',
            });
            if (!res.ok) {
              this.graphMutations = [];
              this.detailError = `Could not load mutations (${res.status}).`;
              return;
            }
            const rows = await res.json();
            this.graphMutations = Array.isArray(rows) ? rows : (rows?.items || []);
          } catch (e) {
            this.graphMutations = [];
            this.detailError = e.message || 'Could not load mutations.';
          } finally {
            this.graphMutationsLoading = false;
          }
        },
        async retryGraphMutation(m) {
          if (!this.detail?.id || !m?.id) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/mutations/${m.id}/retry`, {
              method: 'POST',
              credentials: 'include',
            });
            if (!res.ok) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || this.t('knowledge.graphRetryFailed', 'Retry failed.');
              return;
            }
            await this.loadGraphMutations();
          } finally {
            this.saving = false;
          }
        },
        async loadExtractionConfig() {
          if (!this.detail?.id) return;
          this.extractionMsg = this.t('common.loading', 'Loading…');
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/extraction-config`, {
              credentials: 'include',
            });
            if (!res.ok) {
              this.extractionMsg = `Error ${res.status}`;
              return;
            }
            const cfg = await res.json();
            this.extractionForm = {
              prompt: cfg.prompt_template || cfg.promptTemplate || '',
              entityTypes: (cfg.allowed_entity_types || cfg.allowedEntityTypes || []).join(', '),
              relTypes: (cfg.allowed_rel_types || cfg.allowedRelTypes || []).join(', '),
              entityEmbed: !!(cfg.entity_embedding_enabled ?? cfg.entityEmbeddingEnabled),
              requireShaped: !!(cfg.require_shaped_types ?? cfg.requireShapedTypes),
            };
            const defLen = cfg.default_prompt_length ?? cfg.defaultPromptLength;
            this.extractionMsg = this.t(
              'knowledge.extractionLoaded',
              'Loaded (default prompt: {n} chars).',
              { n: defLen != null ? defLen : '?' },
            );
          } catch (e) {
            this.extractionMsg = e.message || 'Network error';
          }
        },
        async saveExtractionConfig() {
          if (!this.detail?.id) return;
          this.saving = true;
          this.extractionMsg = this.t('common.saving', 'Saving…');
          const body = {
            prompt_template: this.extractionForm.prompt || '',
            allowed_entity_types: String(this.extractionForm.entityTypes || '')
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean),
            allowed_rel_types: String(this.extractionForm.relTypes || '')
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean),
            entity_embedding_enabled: !!this.extractionForm.entityEmbed,
            require_shaped_types: !!this.extractionForm.requireShaped,
          };
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/extraction-config`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify(body),
            });
            if (!res.ok) {
              const err = await res.json().catch(() => ({}));
              this.extractionMsg = `Error ${res.status}: ${err.error || ''}`;
              return;
            }
            this.extractionMsg = this.t('knowledge.extractionSaved', 'Extraction config saved.');
          } catch (e) {
            this.extractionMsg = e.message || 'Network error';
          } finally {
            this.saving = false;
          }
        },
        resetExtractionPrompt() {
          this.extractionForm.prompt = '';
          this.extractionMsg = this.t('knowledge.extractionResetHint', 'Reset to default. Save to apply.');
        },
        async testExtractionPrompt() {
          if (!this.detail?.id) return;
          const text = String(this.extractionTestText || '').trim();
          if (!text) return;
          this.saving = true;
          this.extractionMsg = this.t('knowledge.extractionTesting', 'Testing…');
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/extraction-config/test`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ text }),
            });
            if (!res.ok) {
              this.extractionMsg = `Error ${res.status}`;
              return;
            }
            const data = await res.json();
            const preview = data.prompt_preview || data.promptPreview || '';
            const truncated = preview.length > 500 ? preview.slice(0, 500) + '…' : preview;
            this.extractionMsg = `OK. ${data.warning || ''} Preview: ${truncated}`.trim();
          } catch (e) {
            this.extractionMsg = e.message || 'Network error';
          } finally {
            this.saving = false;
          }
        },
        edgeEndpoint(e, which) {
          const id = which === 'source'
            ? (e.source_node_id || e.sourceNodeId || e.source || '')
            : (e.target_node_id || e.targetNodeId || e.target || '');
          return this.graphNodeNameById[id] || String(id).slice(0, 8) || '—';
        },
        async loadGraphNodes() {
          if (!this.detail?.id) return;
          this.graphNodesLoading = true;
          try {
            const q = (this.graphNodeQ || '').trim();
            const url = q
              ? `/api/v1/knowledge/${this.detail.id}/graph/nodes?q=${encodeURIComponent(q)}`
              : `/api/v1/knowledge/${this.detail.id}/graph/nodes`;
            const res = await fetch(url, { credentials: 'include' });
            if (!res.ok) {
              this.graphNodes = [];
              this.detailError = `Could not load nodes (${res.status}).`;
              return;
            }
            const rows = await res.json();
            this.graphNodes = Array.isArray(rows) ? rows : (rows?.items || []);
            const map = {};
            this.graphNodes.forEach((n) => { if (n?.id) map[n.id] = n.name; });
            this.graphNodeNameById = { ...this.graphNodeNameById, ...map };
          } catch (e) {
            this.graphNodes = [];
            this.detailError = e.message || 'Could not load nodes.';
          } finally {
            this.graphNodesLoading = false;
          }
        },
        async loadGraphEdges() {
          if (!this.detail?.id) return;
          this.graphEdgesLoading = true;
          try {
            if (!Object.keys(this.graphNodeNameById).length) {
              await this.loadGraphNodes();
            }
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/edges`, { credentials: 'include' });
            if (!res.ok) {
              this.graphEdges = [];
              this.detailError = `Could not load edges (${res.status}).`;
              return;
            }
            const rows = await res.json();
            this.graphEdges = Array.isArray(rows) ? rows : (rows?.items || []);
          } catch (e) {
            this.graphEdges = [];
            this.detailError = e.message || 'Could not load edges.';
          } finally {
            this.graphEdgesLoading = false;
          }
        },
        destroyGraphCy() {
          if (this.graphCy) {
            try { this.graphCy.destroy(); } catch (_e) { /* ignore */ }
            this.graphCy = null;
          }
        },
        async ensureCytoscape() {
          if (typeof window.cytoscape !== 'undefined') return true;
          return new Promise((resolve) => {
            const existing = document.querySelector('script[data-v2-cytoscape]');
            if (existing) {
              existing.addEventListener('load', () => resolve(typeof window.cytoscape !== 'undefined'));
              existing.addEventListener('error', () => resolve(false));
              return;
            }
            const s = document.createElement('script');
            s.src = 'https://unpkg.com/cytoscape@3.30.2/dist/cytoscape.min.js';
            s.async = true;
            s.dataset.v2Cytoscape = '1';
            s.onload = () => resolve(typeof window.cytoscape !== 'undefined');
            s.onerror = () => resolve(false);
            document.head.appendChild(s);
          });
        },
        async loadGraphView() {
          if (!this.detail?.id) return;
          this.graphViewLoading = true;
          this.graphViewStats = this.t('knowledge.graphLoadingView', 'Loading…');
          try {
            const ok = await this.ensureCytoscape();
            if (!ok) {
              this.graphViewStats = this.t('knowledge.graphCyMissing', 'Cytoscape failed to load');
              return;
            }
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/render?max_nodes=200`, {
              credentials: 'include',
            });
            if (!res.ok) {
              this.graphViewStats = `Error ${res.status}`;
              return;
            }
            const data = await res.json();
            const nodes = data.nodes || [];
            const edges = data.edges || [];
            await this.$nextTick();
            this.renderCytoscape(nodes, edges);
            if (this.graphCy) {
              try { this.graphCy.resize(); this.graphCy.fit(undefined, 30); } catch (_e) { /* ignore */ }
            }
            const trunc = data.truncated ? ' (truncated)' : '';
            this.graphViewStats = `${nodes.length} nodes · ${edges.length} edges${trunc}`;
          } catch (e) {
            this.graphViewStats = this.t('knowledge.graphViewError', 'Network error');
            console.error('loadGraphView', e);
          } finally {
            this.graphViewLoading = false;
          }
        },
        renderCytoscape(nodes, edges) {
          const container = this.$refs.graphCanvas;
          if (!container || typeof window.cytoscape === 'undefined') return;
          this.destroyGraphCy();
          const cyNodes = nodes.map((n) => ({
            data: { id: n.id, label: n.name, kind: n.label, props: n.properties || {} },
          }));
          const cyEdges = edges.map((e) => ({
            data: {
              id: e.id,
              source: e.source || e.source_node_id || e.sourceNodeId,
              target: e.target || e.target_node_id || e.targetNodeId,
              label: e.rel_type || e.relType || '',
            },
          }));
          this.graphCy = window.cytoscape({
            container,
            elements: { nodes: cyNodes, edges: cyEdges },
            layout: { name: 'cose', animate: false, fit: true, padding: 30 },
            style: [
              { selector: 'node', style: { 'background-color': '#3b82f6', label: 'data(label)', color: '#0f172a', 'font-size': 10, 'text-wrap': 'wrap', 'text-max-width': 80 } },
              { selector: 'node[kind = "Person"]', style: { 'background-color': '#10b981' } },
              { selector: 'node[kind = "Organization"]', style: { 'background-color': '#f59e0b' } },
              { selector: 'node[kind = "Location"]', style: { 'background-color': '#ef4444' } },
              { selector: 'node[kind = "Concept"]', style: { 'background-color': '#8b5cf6' } },
              { selector: 'edge', style: { width: 1.2, 'line-color': '#94a3b8', 'target-arrow-color': '#94a3b8', 'target-arrow-shape': 'triangle', 'curve-style': 'bezier', label: 'data(label)', 'font-size': 8, color: '#475569' } },
            ],
            minZoom: 0.2,
            maxZoom: 3,
            wheelSensitivity: 0.2,
          });
          this.graphCy.on('tap', 'node', (evt) => {
            const n = evt.target.data();
            const msg = `${n.label} (${n.kind})\n\n${JSON.stringify(n.props || {}, null, 2)}`;
            if (window.gmConfirm) {
              window.gmConfirm({ title: n.label || 'Node', message: msg, infoOnly: true, confirmText: 'OK' });
            }
          });
        },
        async deleteGraphNode(n) {
          if (!this.detail?.id || !n?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.graphDeleteNodeTitle', 'Delete node'),
            message: this.t('knowledge.graphDeleteNodeConfirm', 'Delete this node and its edges?'),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/nodes/${n.id}`, {
              method: 'DELETE',
              credentials: 'include',
            });
            if (!res.ok && res.status !== 204) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Delete failed.';
              return;
            }
            await this.loadGraphNodes();
            await this.load();
            this.detail = this.rows.find((x) => x.id === this.detail.id) || this.detail;
          } finally {
            this.saving = false;
          }
        },
        async deleteGraphEdge(e) {
          if (!this.detail?.id || !e?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.graphDeleteEdgeTitle', 'Delete edge'),
            message: this.t('knowledge.graphDeleteEdgeConfirm', 'Delete this edge?'),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/graph/edges/${e.id}`, {
              method: 'DELETE',
              credentials: 'include',
            });
            if (!res.ok && res.status !== 204) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Delete failed.';
              return;
            }
            await this.loadGraphEdges();
            await this.load();
            this.detail = this.rows.find((x) => x.id === this.detail.id) || this.detail;
          } finally {
            this.saving = false;
          }
        },
        async saveGraphSettings() {
          if (!this.detail?.id) return;
          let cfg = {};
          try {
            cfg = JSON.parse(String(this.graphSettingsConfigText || '').trim() || '{}');
          } catch (_e) {
            this.graphSettingsMsg = this.t('knowledge.graphInvalidJson', 'Invalid graph_config JSON.');
            return;
          }
          this.saving = true;
          this.graphSettingsMsg = this.t('common.saving', 'Saving…');
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({
                name: this.detail.name || '',
                graph_write_enabled: !!this.graphWriteEnabled,
                graph_config: cfg,
              }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.graphSettingsMsg = data.error || 'Save failed.';
              return;
            }
            this.detail = { ...this.detail, ...data, graph_write_enabled: this.graphWriteEnabled, graphWriteEnabled: this.graphWriteEnabled, graph_config: cfg, graphConfig: cfg };
            this.graphSettingsMsg = this.t('knowledge.graphSettingsSaved', 'Graph settings saved.');
            await this.load();
          } catch (e) {
            this.graphSettingsMsg = e.message || 'Save failed.';
          } finally {
            this.saving = false;
          }
        },

        findingSummary(f) {
          const p = f?.payload || {};
          const type = f?.finding_type || f?.findingType || '';
          if (type === 'pii') {
            return `${p.pii_type || 'pii'}${p.column_name ? ' · ' + p.column_name : ''}${p.field ? ' · ' + p.field : ''}${p.sample ? ' · ' + p.sample : ''}`;
          }
          if (type === 'glossary_term') return p.term || 'term';
          if (type === 'data_product_candidate') return `${p.kind || 'dp'}: ${p.name || '—'}`;
          return type || 'finding';
        },
        findingEvidence(f) {
          const ev = f?.evidence || {};
          const parts = [];
          if (ev.file_name) parts.push(ev.file_name);
          if (ev.column_name) parts.push('col ' + ev.column_name);
          if (ev.source) parts.push(ev.source);
          return parts.join(' · ') || '—';
        },
        findingMetaLine(f) {
          const conf = typeof f?.confidence === 'number' ? f.confidence.toFixed(2) : '—';
          const by = f?.detected_by || f?.detectedBy || '';
          return `conf ${conf}${by ? ' · ' + by : ''}`;
        },
        findingStatusClass(status) {
          const s = String(status || '').toLowerCase();
          if (s === 'validated') return 'g2-badge--success';
          if (s === 'rejected') return 'g2-badge--danger';
          if (s === 'in_review') return 'g2-badge--warn';
          return 'g2-badge--neutral';
        },
        isFindingTerminal(f) {
          const s = String(f?.status || '').toLowerCase();
          return s === 'validated' || s === 'rejected';
        },
        async loadFindings() {
          if (!this.detail?.id) return;
          if (this.discoveryProfile(this.detail) === 'off') {
            this.findings = [];
            this.findingsTotal = 0;
            return;
          }
          this.findingsLoading = true;
          try {
            const qs = new URLSearchParams({ limit: '100' });
            if (this.findingsStatus) qs.set('status', this.findingsStatus);
            if (this.findingsType) qs.set('finding_type', this.findingsType);
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/findings?${qs}`, {
              credentials: 'include',
            });
            if (!res.ok) {
              this.findings = [];
              this.findingsTotal = 0;
              this.detailError = `Could not load findings (${res.status}).`;
              return;
            }
            const data = await res.json();
            this.findings = data?.items || [];
            this.findingsTotal = data?.total ?? this.findings.length;
          } catch (e) {
            this.findings = [];
            this.findingsTotal = 0;
            this.detailError = e.message || 'Could not load findings.';
          } finally {
            this.findingsLoading = false;
          }
        },
        async patchFinding(f, status) {
          if (!this.detail?.id || !f?.id) return;
          const title =
            status === 'validated' ? this.t('knowledge.findingsValidateTitle', 'Validate finding')
              : status === 'rejected' ? this.t('knowledge.findingsRejectTitle', 'Reject finding')
              : this.t('knowledge.findingsUpdateTitle', 'Update finding');
          const message =
            status === 'validated' ? this.t('knowledge.findingsValidateConfirm', 'Validate this finding and promote it to the certified catalog?')
              : status === 'rejected' ? this.t('knowledge.findingsRejectConfirm', 'Discard this finding? It will not enter the certified catalog.')
              : this.t('knowledge.findingsReviewConfirm', 'Move this finding to in review?');
          const ok = await window.gmConfirm({
            title,
            message,
            danger: status === 'rejected',
            confirmText: status === 'validated' ? this.t('knowledge.findingsValidate', 'Validate')
              : status === 'rejected' ? this.t('knowledge.findingsReject', 'Reject')
              : this.t('common.continue', 'Continue'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/findings/${f.id}`, {
              method: 'PATCH',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ status }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Update failed.';
              return;
            }
            await this.loadFindings();
            // If this was a data_product_candidate promotion, the certified
            // catalog may have changed (create + certify gate).
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Update failed.';
          } finally {
            this.saving = false;
          }
        },
        async runDiscoveryScan() {
          if (!this.detail?.id) return;
          if (this.discoveryProfile(this.detail) === 'off') {
            this.detailError = this.t('knowledge.findingsProfileOff', 'Set Data Intelligence to Light (or higher) in Edit first.');
            return;
          }
          const ok = await window.gmConfirm({
            title: this.t('knowledge.findingsScanTitle', 'Run Data Intelligence'),
            message: this.t('knowledge.findingsScanConfirm', 'Enqueue a discovery scan for this collection?'),
            confirmText: this.t('knowledge.findingsRunScan', 'Run discovery scan'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/discover`, {
              method: 'POST',
              credentials: 'include',
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Could not queue scan.';
              return;
            }
            setTimeout(() => this.loadFindings(), 1500);
          } catch (e) {
            this.detailError = e.message || 'Could not queue scan.';
          } finally {
            this.saving = false;
          }
        },

        async uploadDocs(ev) {
          const files = Array.from(ev.target?.files || []);
          ev.target.value = '';
          if (!files.length || !this.detail?.id) return;
          this.saving = true;
          this.detailError = '';
          try {
            for (const file of files) {
              const fd = new FormData();
              fd.append('file', file);
              const res = await fetch(`/api/v1/knowledge/${this.detail.id}/documents/upload`, {
                method: 'POST',
                body: fd,
                credentials: 'include',
              });
              const data = await res.json().catch(() => ({}));
              if (!res.ok) {
                this.detailError = data.error || 'Upload failed.';
                break;
              }
            }
            await this.loadDocs();
            await this.load();
            this.detail = this.rows.find((x) => x.id === this.detail.id) || this.detail;
          } catch (e) {
            this.detailError = e.message || 'Upload failed.';
          } finally {
            this.saving = false;
          }
        },

        async syncOne(k) {
          if (!k?.id) return;
          const st = this.sourceType(k);
          const path = this.syncPath(st);
          if (!path) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.syncTitle', 'Sync collection'),
            message: this.t('knowledge.syncConfirm', 'Sync {name} from {source}?', { name: k.name, source: st }),
            confirmText: this.t('common.sync', 'Sync'),
          });
          if (!ok) return;
          this.saving = true;
          this.detailError = '';
          try {
            const res = await fetch(`/api/v1/knowledge/${k.id}/${path}`, {
              method: 'POST',
              credentials: 'include',
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Sync failed.';
              if (!this.detailOpen && window.gmConfirm) {
                await window.gmConfirm({ title: this.t('knowledge.syncFailed', 'Sync failed'), message: this.detailError, infoOnly: true, danger: true });
              }
              return;
            }
            await this.load();
            if (this.detail?.id === k.id) {
              this.detail = this.rows.find((x) => x.id === k.id) || this.detail;
              await this.loadDocs();
            }
          } catch (e) {
            this.detailError = e.message || 'Sync failed.';
          } finally {
            this.saving = false;
          }
        },

        async reindex(k) {
          if (!k?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.reindexTitle', 'Reindex collection'),
            message: this.t('knowledge.reindexConfirm', 'Reindex {name}? Existing vectors will be rebuilt.', { name: k.name }),
            confirmText: this.t('common.reindex', 'Reindex'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${k.id}/reindex`, { method: 'POST', credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Reindex failed.';
              return;
            }
            await this.load();
            if (this.detail?.id === k.id) {
              this.detail = this.rows.find((x) => x.id === k.id) || this.detail;
              await this.loadDocs();
            }
          } finally {
            this.saving = false;
          }
        },

        async deleteOne(k, fromDetail) {
          if (!k?.id) return;
          const ok = await window.gmConfirm({
            title: 'Delete collection',
            message: `Delete ${k.name}? This can't be undone.`,
            confirmText: 'Delete',
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            await fetch('/api/v1/knowledge/' + k.id, { method: 'DELETE', credentials: 'include' });
            if (fromDetail) this.closeDetail();
            this.selectedIds = this.selectedIds.filter((id) => id !== k.id);
            await this.load();
          } finally {
            this.saving = false;
          }
        },

        async bulkDelete() {
          if (!this.selectedIds.length) return;
          const ok = await window.gmConfirm({
            title: 'Delete collections',
            message: `Delete ${this.selectedIds.length} collections? This can't be undone.`,
            confirmText: 'Delete',
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            await Promise.all(
              this.selectedIds.map((id) =>
                fetch('/api/v1/knowledge/' + id, { method: 'DELETE', credentials: 'include' }),
              ),
            );
            this.selectedIds = [];
            await this.load();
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
      }));
    });
