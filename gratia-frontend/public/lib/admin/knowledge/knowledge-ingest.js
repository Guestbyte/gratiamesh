/* g2KnowledgeIngestPart — SQL ingest pipelines (ex Data Retrievers) on Knowledge edit */
(function () {
  window.g2KnowledgeIngestPart = function () {
    return {
      ingestOpen: false,
      ingestRows: [],
      ingestLoading: false,
      ingestSaving: false,
      ingestError: '',
      ingestFormOpen: false,
      ingestEditingId: '',
      ingestForm: {
        name: '',
        datasourceId: '',
        enabled: true,
        cronExpression: '',
        sqlQuery: '',
      },

      sqlConnections() {
        const sqlKinds = new Set(['postgres', 'postgresql', 'mysql', 'sqlserver', 'mssql', 'sqlite']);
        return (this.datasources || []).filter((d) => sqlKinds.has(String(d.kind || '').toLowerCase()));
      },

      connectionName(id) {
        const d = (this.datasources || []).find((x) => String(x.id) === String(id));
        return d ? d.name : '';
      },

      async loadIngest() {
        if (!this.detail?.id) return;
        this.ingestLoading = true;
        this.ingestError = '';
        try {
          const res = await fetch('/api/v1/data-retrievers', { credentials: 'include' });
          if (!res.ok) {
            this.ingestError = `Could not load ingest (${res.status}).`;
            this.ingestRows = [];
            return;
          }
          const all = (await res.json()) || [];
          const kid = String(this.detail.id);
          this.ingestRows = (Array.isArray(all) ? all : []).filter((r) => {
            const type = String(r.type || '').toLowerCase();
            const kn = String(r.knowledge_id ?? r.knowledgeId ?? '');
            return kn === kid && type === 'sql';
          });
        } catch (e) {
          this.ingestError = e.message || 'Could not load ingest.';
          this.ingestRows = [];
        } finally {
          this.ingestLoading = false;
        }
      },

      openIngestCreate() {
        this.ingestEditingId = '';
        this.ingestForm = {
          name: (this.detail?.name ? this.detail.name + '-sql' : 'sql-ingest').replace(/\s+/g, '-').toLowerCase(),
          datasourceId: '',
          enabled: true,
          cronExpression: '',
          sqlQuery: '',
        };
        this.ingestFormOpen = true;
        this.ingestError = '';
      },

      openIngestEdit(r) {
        this.ingestEditingId = r.id;
        this.ingestForm = {
          name: r.name || '',
          datasourceId: String(r.datasource_id ?? r.datasourceId ?? ''),
          enabled: !!r.enabled,
          cronExpression: r.cron_expression ?? r.cronExpression ?? '',
          sqlQuery: r.sql_query ?? r.sqlQuery ?? '',
        };
        this.ingestFormOpen = true;
        this.ingestError = '';
      },

      closeIngestForm() {
        this.ingestFormOpen = false;
        this.ingestEditingId = '';
      },

      async saveIngest() {
        if (!this.detail?.id) return;
        if (!this.ingestForm.name?.trim() || !this.ingestForm.datasourceId) {
          this.ingestError = this.t('common.connectionRequired', 'Connection *') + ' / name required';
          return;
        }
        this.ingestSaving = true;
        this.ingestError = '';
        const body = {
          name: this.ingestForm.name.trim(),
          type: 'sql',
          datasource_id: this.ingestForm.datasourceId,
          knowledge_id: this.detail.id,
          enabled: !!this.ingestForm.enabled,
          incremental: false,
          recursive: false,
          content_columns: [], // JSON array → RawMessage
          cron_expression: this.ingestForm.cronExpression.trim() || '',
          sql_query: this.ingestForm.sqlQuery || '',
        };
        try {
          const editing = !!this.ingestEditingId;
          const url = editing
            ? `/api/v1/data-retrievers/${this.ingestEditingId}`
            : '/api/v1/data-retrievers';
          const res = await fetch(url, {
            method: editing ? 'PUT' : 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          if (!res.ok) {
            const err = await res.json().catch(() => ({}));
            this.ingestError = err.error || err.message || `Save failed (${res.status})`;
            return;
          }
          this.closeIngestForm();
          await this.loadIngest();
          if (window.gmToast) {
            window.gmToast({ message: this.t('common.saved', 'Saved'), type: 'success' });
          }
        } catch (e) {
          this.ingestError = e.message || 'Save failed';
        } finally {
          this.ingestSaving = false;
        }
      },

      async syncIngest(r) {
        if (!r?.id) return;
        this.ingestSaving = true;
        try {
          const res = await fetch(`/api/v1/data-retrievers/${r.id}/sync`, {
            method: 'POST',
            credentials: 'include',
          });
          if (!res.ok) {
            const err = await res.json().catch(() => ({}));
            if (window.gmToast) {
              window.gmToast({ message: err.error || `Sync failed (${res.status})`, type: 'error' });
            }
            return;
          }
          if (window.gmToast) {
            window.gmToast({ message: this.t('knowledge.ingestSync', 'Run now') + ' — queued', type: 'success' });
          }
          await this.loadIngest();
        } catch (e) {
          if (window.gmToast) window.gmToast({ message: e.message || 'Sync failed', type: 'error' });
        } finally {
          this.ingestSaving = false;
        }
      },

      async deleteIngest(r) {
        if (!r?.id) return;
        const ok = await window.gmConfirm({
          title: this.t('common.delete', 'Delete'),
          message: this.t('knowledge.ingestTitle', 'SQL ingest') + `: ${r.name}?`,
          confirmText: this.t('common.delete', 'Delete'),
          danger: true,
        });
        if (!ok) return;
        this.ingestSaving = true;
        try {
          const res = await fetch(`/api/v1/data-retrievers/${r.id}`, {
            method: 'DELETE',
            credentials: 'include',
          });
          if (!res.ok && res.status !== 204) {
            if (window.gmToast) window.gmToast({ message: `Delete failed (${res.status})`, type: 'error' });
            return;
          }
          await this.loadIngest();
        } finally {
          this.ingestSaving = false;
        }
      },
    };
  };
})();
