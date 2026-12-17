/* g2KnowledgeGraphPart — mixin for g2Knowledge */
(function () {
  window.g2KnowledgeGraphPart = function () {
    return {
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


        graphCountsLabel() {
          const k = this.detail;
          if (!k) return '';
          const nodes = k.nodeCount ?? k.node_count ?? this.graphNodes.length ?? 0;
          const edges = k.edgeCount ?? k.edge_count ?? this.graphEdges.length ?? 0;
          return `${nodes} nodes · ${edges} edges`;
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
            }
            // Lazy: Graph / findings / catalog load when their accordion is opened.
            if (this.graphOpen && (this.sourceType(this.detail) === 'graph' || this.diEnabled?.(this.detail))) {
              await this.switchGraphTab(this.graphTab || 'nodes');
            }
            if (this.discoveryProfile(this.detail) === 'off') {
              this.findings = [];
              this.findingsTotal = 0;
            } else if (this.findingsOpen && this.loadFindings) {
              await this.loadFindings();
            }
            if (this.catalogOpen && this.loadCatalog) {
              await this.loadCatalog();
            }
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
            // Wait until the canvas is laid out (x-show / <details> open).
            await this.waitForGraphCanvas();
            await this.loadGraphView();
          } else if (tab === 'mutations') await this.loadGraphMutations();
          else if (tab === 'settings') await this.loadExtractionConfig();
        },
        waitForGraphCanvas(tries = 12) {
          return new Promise((resolve) => {
            const tick = (n) => {
              const el = this.$refs.graphCanvas;
              const ok = el && el.offsetParent !== null && el.clientHeight >= 40 && el.clientWidth >= 40;
              if (ok || n <= 0) {
                resolve(!!ok);
                return;
              }
              requestAnimationFrame(() => tick(n - 1));
            };
            this.$nextTick(() => tick(tries));
          });
        },
        resizeGraphCy() {
          if (!this.graphCy) return;
          try {
            this.graphCy.resize();
            this.graphCy.fit(undefined, 30);
          } catch (_e) { /* ignore */ }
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
            await this.waitForGraphCanvas();
            const painted = this.renderCytoscape(nodes, edges);
            if (painted) {
              requestAnimationFrame(() => {
                this.resizeGraphCy();
                requestAnimationFrame(() => this.resizeGraphCy());
              });
            } else if (nodes.length) {
              this.graphViewStats = this.t('knowledge.graphCyMissing', 'Cytoscape failed to load');
              return;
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
          if (!container || typeof window.cytoscape === 'undefined') return false;
          if (container.clientHeight < 40) {
            // Last-chance: force min height if global CSS failed to apply.
            container.style.minHeight = '420px';
            container.style.height = '420px';
          }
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
          return true;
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
    };
  };
})();
