/* g2KnowledgeDiscoveryPart — mixin for g2Knowledge */
(function () {
  window.g2KnowledgeDiscoveryPart = function () {
    return {
        findings: [],
        findingsTotal: 0,
        findingsLoading: false,
        findingsStatus: '',
        findingsType: '',
        findingsQuery: '',
        findingsDedupe: true,
        findingsOpen: false,
        findingsLimit: 100,
        findingsOffset: 0,
        snapshots: [],
        snapshotsOpen: false,
        docsOpen: false,
        graphOpen: false,

        catalog: [],
        catalogGlossary: [],
        catalogLoading: false,
        catalogOpen: false,
        catalogMenu: '',
        gateResult: null,
        gateForDpId: '',
        lineage: [],
        lineageLoading: false,
        lineageOpen: false,
        lineageForDpId: '',
        schemaEditDpId: '',
        schemaEditName: '',
        schemaDraft: null,
        metricEditDpId: '',
        metricEditName: '',
        metricDraft: null,
        recordsDpId: '',
        recordsDpName: '',
        recordsRelationHint: '',
        recordsColumns: [],
        records: [],
        recordsLoading: false,
        recordDraft: null,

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
            this.catalogGlossary = data?.glossary || [];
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
        openMetricEditor(dp) {
          if (!dp?.id) return;
          this.schemaEditDpId = '';
          this.schemaDraft = null;
          this.metricEditDpId = dp.id;
          this.metricEditName = dp.display_name || dp.name || dp.id;
          const anchors = Array.isArray(dp.anchors) ? dp.anchors : [];
          const linked = (this.catalogGlossary || []).find((g) => {
            const link = g.data_product_id || g.dataProductId;
            const id = link && (link.UUID || link.uuid || link);
            return id && String(id) === String(dp.id);
          });
          this.metricDraft = {
            formula: dp.formula || '',
            grain: dp.grain || '',
            owner_function: dp.owner_function || '',
            anchors_text: anchors.map((a) => (typeof a === 'string' ? a : (a?.name || a?.id || JSON.stringify(a)))).join(', '),
            glossary_id: linked ? String(linked.id) : '',
          };
        },
        closeMetricEditor() {
          this.metricEditDpId = '';
          this.metricEditName = '';
          this.metricDraft = null;
        },
        async saveMetricContract() {
          if (!this.metricEditDpId || !this.metricDraft) return;
          const anchors = String(this.metricDraft.anchors_text || '')
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/catalog/products/${this.metricEditDpId}/metric-contract`, {
              method: 'PATCH',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                formula: this.metricDraft.formula,
                grain: this.metricDraft.grain,
                owner_function: this.metricDraft.owner_function,
                anchors,
              }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Could not save metric contract.';
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.metricSaved', 'Metric contract saved'), type: 'success' });
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Could not save metric contract.';
          } finally {
            this.saving = false;
          }
        },
        async linkAndPublishGlossary() {
          if (!this.metricEditDpId || !this.metricDraft?.glossary_id) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/catalog/glossary/${this.metricDraft.glossary_id}/publish`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ data_product_id: this.metricEditDpId }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Glossary link/publish failed.';
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.metricLinked', 'Glossary linked and published'), type: 'success' });
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Glossary link/publish failed.';
          } finally {
            this.saving = false;
          }
        },
        async certifyDp(dp) {
          if (!dp?.id) return;
          const owner = String(dp.owner_function || dp.ownerFunction || '').trim();
          if (!owner) {
            // Gate will fail without owner — open Schema so the user sets it before retrying.
            if (window.gmToast) {
              window.gmToast({
                message: this.t(
                  'knowledge.certifyNeedsOwner',
                  'Owner function is required to certify (team, role, or person accountable). Set it in Schema, Save, then Certify again.',
                ),
                type: 'error',
                duration: 9000,
              });
            }
            if (dp.kind === 'metric' && this.openMetricEditor) this.openMetricEditor(dp);
            else this.openSchemaEditor(dp);
            const panel = document.getElementById('knowledge-catalog');
            if (panel) panel.open = true;
            this.catalogOpen = true;
            this.$nextTick?.(() => {
              const el = document.querySelector('[data-testid="v2-knowledge-schema-owner"], [data-testid="v2-knowledge-metric-owner"]');
              if (el && typeof el.focus === 'function') el.focus();
            });
            return;
          }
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
              const msg = data.error || 'Certify failed.';
              this.detailError = msg;
              if (window.gmToast) window.gmToast({ message: msg, type: 'error' });
              return;
            }
            this.gateResult = data?.gate || null;
            this.gateForDpId = dp.id;
            const panel = document.getElementById('knowledge-catalog');
            if (panel) panel.open = true;
            this.catalogOpen = true;
            const gate = data?.gate;
            if (gate?.passed) {
              if (window.gmToast) window.gmToast({ message: this.t('knowledge.certified', 'Certified — now production.'), type: 'success' });
            } else {
              const fails = (gate?.items || []).filter((i) => !i.passed).map((i) => i.detail || i.label).filter(Boolean);
              const ownerFail = (gate?.items || []).some((i) => !i.passed && (i.key === 'owner' || /owner/i.test(i.label || '')));
              if (ownerFail) {
                if (dp.kind === 'metric' && this.openMetricEditor) this.openMetricEditor(dp);
                else this.openSchemaEditor(dp);
              }
              const msg = fails.length
                ? this.t('knowledge.certifyGateFailed', 'Certify gate failed: {detail}', { detail: fails.join(' · ') })
                : this.t('knowledge.certifyGateFailedShort', 'Certify gate failed — see checklist.');
              this.detailError = msg;
              if (window.gmToast) window.gmToast({ message: msg, type: 'error', duration: 8000 });
            }
            await this.loadCatalog();
          } catch (e) {
            const msg = e.message || 'Certify failed.';
            this.detailError = msg;
            if (window.gmToast) window.gmToast({ message: msg, type: 'error' });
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

        openSchemaEditor(dp) {
          this.closeRecords();
          this.catalogMenu = '';
          this.schemaEditDpId = dp.id;
          this.schemaEditName = dp.display_name || dp.name || '';
          const schema = dp.attribute_schema || { version: 1, fields: [] };
          this.schemaDraft = JSON.parse(JSON.stringify({
            version: schema.version || 1,
            primary_key: schema.primary_key || ['external_key'],
            natural_key: schema.natural_key || [],
            fields: Array.isArray(schema.fields) ? schema.fields : [],
            records_enabled: !!dp.records_enabled,
            owner_function: dp.owner_function || '',
          }));
        },
        closeSchemaEditor() {
          this.schemaEditDpId = '';
          this.schemaEditName = '';
          this.schemaDraft = null;
        },
        addSchemaField() {
          if (!this.schemaDraft) return;
          this.schemaDraft.fields.push({ name: '', type: 'text', description: '', required: false });
        },
        removeSchemaField(idx) {
          if (!this.schemaDraft) return;
          const removed = this.schemaDraft.fields[idx];
          this.schemaDraft.fields.splice(idx, 1);
          if (removed?.name) this.toggleSchemaNaturalKey(removed.name, false);
        },
        isSchemaNaturalKey(name) {
          const n = String(name || '').toLowerCase();
          if (!n || !this.schemaDraft) return false;
          return (this.schemaDraft.natural_key || []).some((x) => String(x).toLowerCase() === n);
        },
        toggleSchemaNaturalKey(name, force) {
          if (!this.schemaDraft) return;
          const n = String(name || '').trim();
          if (!n) return;
          const cur = Array.isArray(this.schemaDraft.natural_key) ? [...this.schemaDraft.natural_key] : [];
          const i = cur.findIndex((x) => String(x).toLowerCase() === n.toLowerCase());
          const on = force === undefined ? i < 0 : !!force;
          if (on && i < 0) cur.push(n);
          if (!on && i >= 0) cur.splice(i, 1);
          this.schemaDraft.natural_key = cur;
        },
        onSchemaTypeChange(field) {
          if (field?.type === 'float' && window.gmToast) {
            window.gmToast({ message: this.t('knowledge.floatWarn', 'Prefer numeric for money; float is approximate.'), type: 'warn' });
          }
        },
        async saveSchemaById(dpId) {
          const dp = (this.catalog || []).find((d) => d.id === dpId);
          if (!dp) return;
          await this.saveSchema(dp);
        },
        async saveSchema(dp) {
          if (!dp?.id || !this.schemaDraft) return;
          const dropFields = [];
          const oldNames = new Set((dp.attribute_schema?.fields || []).map((f) => String(f.name || '').toLowerCase()));
          const newNames = new Set((this.schemaDraft.fields || []).map((f) => String(f.name || '').toLowerCase()));
          for (const n of oldNames) {
            if (n && !newNames.has(n)) dropFields.push(n);
          }
          let confirmDestructive = false;
          if (dropFields.length) {
            const ok = await window.gmConfirm({
              title: this.t('knowledge.dropFieldTitle', 'Drop fields'),
              message: this.t('knowledge.dropFieldMsg', 'Permanently delete column data for: {fields}', { fields: dropFields.join(', ') }),
              confirmText: this.t('common.delete', 'Delete'),
              danger: true,
            });
            if (!ok) return;
            confirmDestructive = true;
          }
          this.saving = true;
          try {
            // Keep natural_key names aligned with current field names (case-insensitive).
            const fieldNames = (this.schemaDraft.fields || [])
              .map((f) => String(f.name || '').trim())
              .filter(Boolean);
            const nk = (this.schemaDraft.natural_key || [])
              .map((x) => String(x || '').trim())
              .filter((x) => fieldNames.some((fn) => fn.toLowerCase() === x.toLowerCase()));
            const body = {
              attribute_schema: {
                version: this.schemaDraft.version || 1,
                primary_key: this.schemaDraft.primary_key || [],
                natural_key: nk,
                fields: this.schemaDraft.fields || [],
              },
              records_enabled: !!this.schemaDraft.records_enabled,
              confirm_destructive: confirmDestructive,
              drop_fields: dropFields,
            };
            const res = await fetch(`/api/v1/knowledge/catalog/products/${dp.id}/attribute-schema`, {
              method: 'PUT',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Schema save failed.';
              return;
            }
            const owner = String(this.schemaDraft.owner_function || '').trim();
            if (owner !== String(dp.owner_function || '').trim()) {
              const ores = await fetch(`/api/v1/knowledge/catalog/products/${dp.id}/metric-contract`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ owner_function: owner }),
              });
              if (!ores.ok) {
                const odata = await ores.json().catch(() => ({}));
                this.detailError = odata.error || 'Owner save failed.';
                if (window.gmToast) window.gmToast({ message: this.detailError, type: 'error' });
                return;
              }
            }
            this.closeSchemaEditor();
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.schemaSaved', 'Attribute schema saved'), type: 'success' });
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Schema save failed.';
          } finally {
            this.saving = false;
          }
        },
        async toggleMaterialize(dp) {
          if (!dp?.id || !this.detail?.id) return;
          const next = !dp.materialize_on_reindex;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/data-products/${dp.id}`, {
              method: 'PUT',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ materialize_on_reindex: next }),
            });
            if (!res.ok) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Link update failed.';
              return;
            }
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Link update failed.';
          } finally {
            this.saving = false;
          }
        },
        async materializeNow(dp) {
          if (!dp?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.materializeTitle', 'Materialize records'),
            message: this.t('knowledge.materializeConfirm', 'Enqueue extract→upsert for this data product from the current knowledge?'),
            confirmText: this.t('knowledge.materializeRun', 'Materialize'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/data-products/${dp.id}/materialize`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ knowledge_id: this.detail.id }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Materialize failed.';
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.materializeQueued', 'Materialize job queued'), type: 'success' });
          } catch (e) {
            this.detailError = e.message || 'Materialize failed.';
          } finally {
            this.saving = false;
          }
        },
        recordsColsFromDp(dp) {
          const fields = dp?.attribute_schema?.fields || [];
          return fields
            .map((f) => String(f.name || '').toLowerCase())
            .filter((n) => n && n !== 'external_key' && n !== 'id');
        },
        async openRecords(dp) {
          if (!dp?.id) return;
          if (this.recordsDpId === dp.id) {
            this.closeRecords();
            return;
          }
          this.closeSchemaEditor();
          this.catalogMenu = '';
          this.recordsDpId = dp.id;
          this.recordsDpName = dp.display_name || dp.name || '';
          this.recordsRelationHint = dp.records_relation || '';
          this.recordsColumns = this.recordsColsFromDp(dp);
          this.recordDraft = null;
          await this.reloadRecords();
        },
        closeRecords() {
          this.recordsDpId = '';
          this.recordsDpName = '';
          this.recordsRelationHint = '';
          this.recordsColumns = [];
          this.records = [];
          this.recordDraft = null;
        },
        async reloadRecords() {
          if (!this.recordsDpId || !this.recordsRelationHint) {
            this.records = [];
            return;
          }
          this.recordsLoading = true;
          try {
            const res = await fetch(`/api/v1/data-products/${this.recordsDpId}/records?limit=50`, { credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Could not load records.';
              this.records = [];
              return;
            }
            this.records = data.items || [];
          } catch (e) {
            this.records = [];
            this.detailError = e.message || 'Could not load records.';
          } finally {
            this.recordsLoading = false;
          }
        },
        startNewRecord() {
          const values = {};
          for (const c of this.recordsColumns) values[c] = '';
          this.recordDraft = { id: null, external_key: '', values };
        },
        editRecord(rec) {
          if (!rec) return;
          const values = {};
          for (const c of this.recordsColumns) {
            values[c] = rec[c] == null ? '' : String(rec[c]);
          }
          this.recordDraft = {
            id: rec.id || null,
            external_key: rec.external_key || '',
            values,
          };
        },
        async saveRecordDraft() {
          if (!this.recordDraft || !this.recordsDpId) return;
          const ek = String(this.recordDraft.external_key || '').trim();
          if (!ek) {
            this.detailError = 'external_key is required';
            return;
          }
          const values = {};
          for (const [k, v] of Object.entries(this.recordDraft.values || {})) {
            if (v === '' || v == null) continue;
            values[k] = v;
          }
          this.saving = true;
          try {
            let res;
            if (this.recordDraft.id) {
              res = await fetch(`/api/v1/data-products/${this.recordsDpId}/records/${this.recordDraft.id}`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ values }),
              });
            } else {
              res = await fetch(`/api/v1/data-products/${this.recordsDpId}/records`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ external_key: ek, values }),
              });
            }
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Record save failed.';
              return;
            }
            this.recordDraft = null;
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.recordSaved', 'Record saved'), type: 'success' });
            await this.reloadRecords();
          } catch (e) {
            this.detailError = e.message || 'Record save failed.';
          } finally {
            this.saving = false;
          }
        },
        async deleteRecord(rec) {
          if (!rec?.id || !this.recordsDpId) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.recordDeleteTitle', 'Delete record'),
            message: this.t('knowledge.recordDeleteConfirm', 'Soft-delete record "{key}"?', { key: rec.external_key || rec.id }),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/data-products/${this.recordsDpId}/records/${rec.id}`, {
              method: 'DELETE',
              credentials: 'include',
            });
            if (!res.ok && res.status !== 204) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Delete failed.';
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.recordDeleted', 'Record deleted'), type: 'success' });
            await this.reloadRecords();
          } catch (e) {
            this.detailError = e.message || 'Delete failed.';
          } finally {
            this.saving = false;
          }
        },
        async publishGlossary(g) {
          if (!g?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.glossaryPublishTitle', 'Publish glossary term'),
            message: this.t('knowledge.glossaryPublishConfirm', 'Publish "{term}" to production for agent lookup?', { term: g.term }),
            confirmText: this.t('knowledge.glossaryPublish', 'Publish'),
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/catalog/glossary/${g.id}/publish`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({}),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Publish failed.';
              return;
            }
            await this.loadCatalog();
          } catch (e) {
            this.detailError = e.message || 'Publish failed.';
          } finally {
            this.saving = false;
          }
        },

        findingTypeLabel(f) {
          const type = String(f?.finding_type || f?.findingType || '').replace(/_/g, ' ');
          return type || 'finding';
        },
        findingKindBadge(f) {
          const type = f?.finding_type || f?.findingType || '';
          if (type !== 'data_product_candidate') return '';
          const kind = String((f?.payload || {}).kind || '').trim();
          return kind || '';
        },
        findingSummary(f) {
          const p = f?.payload || {};
          const type = f?.finding_type || f?.findingType || '';
          let s = '';
          if (type === 'pii') {
            s = `${p.pii_type || 'pii'}${p.column_name ? ' · ' + p.column_name : ''}${p.field ? ' · ' + p.field : ''}${p.sample ? ' · ' + p.sample : ''}`;
          } else if (type === 'glossary_term') {
            s = String(p.term || 'term').replace(/_/g, ' ');
          } else if (type === 'data_product_candidate') {
            // Title = name; kind shown as badge (avoids "entity: foo" / "tabular: foo" wall)
            s = String(p.name || p.display_name || '—').replace(/_/g, ' ');
          } else {
            s = type || 'finding';
          }
          s = String(s).replace(/\s+/g, ' ').trim();
          return s.length > 96 ? s.slice(0, 93) + '…' : s;
        },
        findingEvidence(f) {
          const ev = f?.evidence || {};
          const parts = [];
          if (ev.file_name) parts.push(ev.file_name);
          if (ev.column_name) parts.push('col ' + ev.column_name);
          if (ev.source) parts.push(ev.source);
          const s = parts.join(' · ') || '—';
          return s.length > 72 ? s.slice(0, 69) + '…' : s;
        },
        findingMetaLine(f) {
          const conf = typeof f?.confidence === 'number' ? f.confidence.toFixed(2) : '—';
          const by = f?.detected_by || f?.detectedBy || '';
          return `conf ${conf}${by ? ' · ' + by : ''}`;
        },
        findingDedupeKey(f) {
          const p = f?.payload || {};
          const ev = f?.evidence || {};
          const type = f?.finding_type || f?.findingType || '';
          const kind = String(p.kind || '').toLowerCase();
          const name = String(p.name || p.term || p.pii_type || '').toLowerCase();
          const file = String(ev.file_name || '').toLowerCase();
          const status = String(f?.status || '').toLowerCase();
          return [type, kind, name, file, status].join('|');
        },
        findingSearchBlob(f) {
          const p = f?.payload || {};
          const ev = f?.evidence || {};
          return [
            f?.finding_type || f?.findingType,
            p.kind, p.name, p.display_name, p.term, p.pii_type,
            ev.file_name, ev.source, ev.column_name,
            this.findingSummary(f), this.findingEvidence(f),
          ].filter(Boolean).join(' ').toLowerCase();
        },
        visibleFindings() {
          const q = String(this.findingsQuery || '').trim().toLowerCase();
          let rows = Array.isArray(this.findings) ? this.findings.slice() : [];
          if (q) {
            rows = rows.filter((f) => this.findingSearchBlob(f).includes(q));
          }
          if (!this.findingsDedupe) {
            return rows.map((f) => ({ ...f, _dupCount: 1 }));
          }
          const seen = new Map();
          const out = [];
          for (const f of rows) {
            const key = this.findingDedupeKey(f);
            if (seen.has(key)) {
              const prev = seen.get(key);
              prev._dupCount = (prev._dupCount || 1) + 1;
              // Keep higher confidence / newer as representative
              const prevConf = typeof prev.confidence === 'number' ? prev.confidence : -1;
              const nextConf = typeof f.confidence === 'number' ? f.confidence : -1;
              if (nextConf > prevConf) {
                const idx = out.indexOf(prev);
                const merged = { ...f, _dupCount: prev._dupCount };
                if (idx >= 0) out[idx] = merged;
                seen.set(key, merged);
              }
              continue;
            }
            const row = { ...f, _dupCount: 1 };
            seen.set(key, row);
            out.push(row);
          }
          return out;
        },
        toggleFindings() {
          this.findingsOpen = !this.findingsOpen;
          if (this.findingsOpen && !this.findings.length && !this.findingsLoading) {
            this.findingsOffset = 0;
            this.loadFindings();
          }
        },
        toggleCatalog() {
          this.catalogOpen = !this.catalogOpen;
          if (this.catalogOpen && !this.catalog.length && !this.catalogLoading && this.loadCatalog) {
            this.loadCatalog();
          }
        },
        async loadMoreFindings() {
          await this.loadFindings({ append: true });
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
        async loadFindings(opts = {}) {
          if (!this.detail?.id) return;
          if (this.discoveryProfile(this.detail) === 'off') {
            this.findings = [];
            this.findingsTotal = 0;
            return;
          }
          const append = !!opts.append;
          this.findingsLoading = true;
          try {
            const limit = this.findingsLimit || 25;
            const offset = append ? (this.findings?.length || 0) : 0;
            const qs = new URLSearchParams({ limit: String(limit), offset: String(offset) });
            if (this.findingsStatus) qs.set('status', this.findingsStatus);
            if (this.findingsType) qs.set('finding_type', this.findingsType);
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/findings?${qs}`, {
              credentials: 'include',
            });
            if (!res.ok) {
              if (!append) {
                this.findings = [];
                this.findingsTotal = 0;
              }
              this.detailError = `Could not load findings (${res.status}).`;
              return;
            }
            const data = await res.json();
            const items = data?.items || [];
            this.findings = append ? [...(this.findings || []), ...items] : items;
            this.findingsTotal = data?.total ?? this.findings.length;
            this.findingsOffset = offset;
          } catch (e) {
            if (!append) {
              this.findings = [];
              this.findingsTotal = 0;
            }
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
        async runDiscoveryScan(mode) {
          if (!this.detail?.id) return;
          if (!this.diEnabled?.(this.detail) && this.discoveryProfile(this.detail) === 'off') {
            this.detailError = this.t('knowledge.findingsProfileOff', 'Turn on Data Intelligence in Settings first.');
            return;
          }
          const scanMode = mode || 'full';
          if (!mode) {
            const ok = await window.gmConfirm({
              title: this.t('knowledge.findingsScanTitle', 'Run Data Intelligence'),
              message: this.t('knowledge.findingsScanConfirm', 'Enqueue a discovery scan for this collection?'),
              confirmText: this.t('knowledge.findingsRunScan', 'Run discovery scan'),
            });
            if (!ok) return;
          }
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/discover`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ mode: scanMode }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Could not queue scan.';
              return;
            }
            window.gmToast?.({ message: this.t('knowledge.diQueued', 'Data Intelligence job queued.'), type: 'success' });
            this.startDiStatusPoll?.();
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

        async testAzureSearch(k) {
          if (!k?.id) return;
          this.saving = true;
          this.azureSearchTestMsg = '';
          this.detailError = '';
          try {
            const q = String(this.azureSearchTestQuery || '').trim() || 'what is covered?';
            const res = await fetch(`/api/v1/knowledge/${k.id}/azure-search-test`, {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ query: q, top: 3 }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Test query failed.';
              this.azureSearchTestMsg = this.detailError;
              return;
            }
            const hits = data.sample || data.results || [];
            this.azureSearchTestMsg = hits.length
              ? hits.map((h, i) => `${i + 1}. ${h.title || h.document_id || h.id || 'hit'} (${h.score ?? ''})`).join('\n')
              : (data.ok ? `OK · ${data.hits || 0} hits` : (data.error || data.message || 'No hits.'));
          } catch (e) {
            this.detailError = e.message || 'Test query failed.';
            this.azureSearchTestMsg = this.detailError;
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
            if (this.editorMode) {
              this.backToList();
              return;
            }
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

        async loadSnapshots() {
          if (!this.detail?.id) return;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/snapshots`, { credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Could not load snapshots.';
              return;
            }
            this.snapshots = data.snapshots || [];
          } catch (e) {
            this.detailError = e.message || 'Could not load snapshots.';
          }
        },

        async createSnapshot() {
          if (!this.detail?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.snapshotsCreateTitle', 'Create snapshot'),
            message: this.t('knowledge.snapshotsCreateConfirm', 'Write a Parquet snapshot of the embeddings in {name}?', { name: this.detail.name }),
            confirmText: this.t('knowledge.snapshotsCreate', 'Create snapshot'),
          });
          if (!ok) return;
          this.saving = true;
          this.detailError = '';
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/snapshots`, { method: 'POST', credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Snapshot failed.';
              if (window.gmToast) window.gmToast({ message: this.detailError, type: 'error' });
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.snapshotsQueued', 'Snapshot queued.'), type: 'success' });
            await this.loadSnapshots();
          } finally {
            this.saving = false;
          }
        },

        async restoreSnapshot(s) {
          if (!this.detail?.id || !s?.version) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.snapshotsRestoreTitle', 'Restore snapshot'),
            message: this.t('knowledge.snapshotsRestoreConfirm', 'Restore this snapshot into the collection? Embeddings are replaced. The embedding model is not changed.'),
            confirmText: this.t('knowledge.snapshotsRestore', 'Restore'),
          });
          if (!ok) return;
          this.saving = true;
          this.detailError = '';
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/snapshots/${encodeURIComponent(s.version)}/restore`, { method: 'POST', credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.detailError = data.error || 'Restore failed.';
              if (window.gmToast) window.gmToast({ message: this.detailError, type: 'error' });
              return;
            }
            if (window.gmToast) window.gmToast({ message: this.t('knowledge.snapshotsRestoreQueued', 'Restore queued.'), type: 'success' });
          } finally {
            this.saving = false;
          }
        },

        async deleteSnapshot(s) {
          if (!this.detail?.id || !s?.version) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.snapshotsDeleteTitle', 'Delete snapshot'),
            message: this.t('knowledge.snapshotsDeleteConfirm', 'Delete this snapshot from object storage?'),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            const res = await fetch(`/api/v1/knowledge/${this.detail.id}/snapshots/${encodeURIComponent(s.version)}`, { method: 'DELETE', credentials: 'include' });
            if (!res.ok && res.status !== 204) {
              const data = await res.json().catch(() => ({}));
              this.detailError = data.error || 'Delete failed.';
              return;
            }
            await this.loadSnapshots();
          } finally {
            this.saving = false;
          }
        },

        downloadSnapshot(s) {
          if (!this.detail?.id || !s?.version) return;
          window.location.href = `/api/v1/knowledge/${this.detail.id}/snapshots/${encodeURIComponent(s.version)}/download`;
        },

        async importSnapshot(ev) {
          const file = ev.target.files && ev.target.files[0];
          ev.target.value = '';
          if (!file) return;
          const ok = await window.gmConfirm({
            title: this.t('knowledge.importSnapshotTitle', 'Import snapshot'),
            message: this.t('knowledge.importSnapshotConfirm', 'Create a new collection from this embedding bundle? Vectors are copied. Nothing is re-embedded.'),
            confirmText: this.t('knowledge.importSnapshot', 'Import snapshot'),
          });
          if (!ok) return;
          this.saving = true;
          this.error = '';
          try {
            const body = new FormData();
            body.append('file', file);
            body.append('name', file.name.replace(/\.zip$/i, ''));
            const res = await fetch('/api/v1/knowledge/import', { method: 'POST', credentials: 'include', body });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.error = data.error || 'Import failed.';
              if (window.gmToast) window.gmToast({ message: this.error, type: 'error' });
              return;
            }
            if (window.gmToast) window.gmToast({ message: data.status || 'imported', type: 'success' });
            await this.load();
          } finally {
            this.saving = false;
          }
        },
    };
  };
})();
