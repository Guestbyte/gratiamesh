document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2Memories', () => ({
    t(key, fallback, params) {
      return window.t ? window.t(key, fallback, params) : (fallback || key);
    },
    rows: [],
    agents: [],
    health: null,
    loading: true,
    saving: false,
    error: '',
    q: '',
    modalOpen: false,
    editing: false,
    editingId: '',
    slugTouched: false,
    detailOpen: false,
    detail: null,
    members: [],
    membersSaving: false,
    form: { name: '', slug: '', description: '', writeBudgetPerRun: 5 },

    filtered() {
      const q = (this.q || '').trim().toLowerCase();
      if (!q) return this.rows;
      return this.rows.filter((m) => {
        const hay = [m.name, m.slug, m.description, m.status].join(' ').toLowerCase();
        return hay.includes(q);
      });
    },

    async load() {
      this.loading = true;
      this.error = '';
      try {
        await Promise.all([this.loadHealth(), this.loadList(), this.loadAgents()]);
      } catch (e) {
        this.error = e.message || String(e);
      } finally {
        this.loading = false;
      }
    },

    async loadHealth() {
      const res = await fetch('/api/v1/admin/memory/health', { credentials: 'include' });
      if (!res.ok) throw new Error('Memory health unavailable (HTTP ' + res.status + ')');
      this.health = await res.json();
    },

    async loadList() {
      const res = await fetch('/api/v1/agent-memories', { credentials: 'include' });
      if (!res.ok) throw new Error('Could not list memories (HTTP ' + res.status + ')');
      const data = await res.json();
      this.rows = data.items || [];
    },

    async loadAgents() {
      const res = await fetch('/api/v1/agents', { credentials: 'include' });
      this.agents = (res.ok ? await res.json() : []) || [];
    },

    healthSummary() {
      const h = this.health || {};
      const on = h.enabled ? this.t('memories.enabled', 'enabled') : this.t('memories.disabled', 'disabled');
      const mcp = h.mcp_url || h.backend_url || '—';
      const token = h.has_root_token ? this.t('memories.rootTokenSet', 'root token set') : this.t('memories.rootTokenMissing', 'root token missing');
      return this.t('memories.healthLine', 'Sidecar {state} · MCP {url} · {token}', { state: on, url: mcp, token });
    },

    healthStatusLine() {
      const st = (this.health && this.health.memory_status) || {};
      const parts = Object.keys(st)
        .sort()
        .map((k) => `${k}: ${st[k]}`);
      if (!parts.length) return '';
      return this.t('memories.statusCounts', 'Memories by status: {counts}', { counts: parts.join(', ') });
    },

    slugify(name) {
      return String(name || '')
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-|-$/g, '')
        .slice(0, 48);
    },

    onNameInput() {
      if (!this.slugTouched) this.form.slug = this.slugify(this.form.name);
    },

    blankForm() {
      return { name: '', slug: '', description: '', writeBudgetPerRun: 5 };
    },

    openCreate() {
      this.editing = false;
      this.editingId = '';
      this.error = '';
      this.slugTouched = false;
      this.form = this.blankForm();
      this.modalOpen = true;
    },

    closeModal() {
      this.modalOpen = false;
      this.error = '';
    },

    async openDetail(row) {
      this.detailOpen = true;
      this.detail = row;
      this.members = [];
      this.error = '';
      try {
        const res = await fetch('/api/v1/agent-memories/' + encodeURIComponent(row.id), { credentials: 'include' });
        if (!res.ok) throw new Error('Could not load memory (HTTP ' + res.status + ')');
        const data = await res.json();
        this.detail = data.memory || row;
        this.members = (data.members || []).map((m) => ({
          agent_id: m.agent_id || m.agentId,
          access: m.access || 'read',
        }));
      } catch (e) {
        this.error = e.message || String(e);
      }
    },

    closeDetail() {
      this.detailOpen = false;
      this.detail = null;
      this.members = [];
    },

    memberAccess(agentId) {
      const id = String(agentId);
      const m = this.members.find((x) => String(x.agent_id) === id);
      return m ? m.access : '';
    },

    isMember(agentId) {
      return !!this.memberAccess(agentId);
    },

    toggleMember(agentId, checked) {
      const id = String(agentId);
      if (!checked) {
        this.members = this.members.filter((x) => String(x.agent_id) !== id);
        return;
      }
      if (!this.members.some((x) => String(x.agent_id) === id)) {
        this.members.push({ agent_id: id, access: 'read' });
      }
    },

    setMemberAccess(agentId, access) {
      const id = String(agentId);
      const idx = this.members.findIndex((x) => String(x.agent_id) === id);
      if (idx < 0) return;
      this.members[idx].access = access === 'write' ? 'write' : 'read';
    },

    async saveForm() {
      const name = (this.form.name || '').trim();
      if (!name) {
        this.error = this.t('memories.nameRequired', 'Name is required.');
        return;
      }
      const slug = (this.form.slug || '').trim() || this.slugify(name);
      const budget = parseInt(this.form.writeBudgetPerRun, 10);
      const body = {
        name,
        slug,
        description: (this.form.description || '').trim(),
        write_budget_per_run: Number.isFinite(budget) && budget > 0 ? budget : 5,
      };
      this.saving = true;
      this.error = '';
      try {
        const url = this.editing
          ? '/api/v1/agent-memories/' + encodeURIComponent(this.editingId)
          : '/api/v1/agent-memories';
        const res = await fetch(url, {
          method: this.editing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          throw new Error(data.error || ('HTTP ' + res.status));
        }
        const saved = await res.json();
        this.closeModal();
        await this.loadList();
        window.gmToast && window.gmToast({
          message: this.editing
            ? this.t('memories.updated', 'Memory updated')
            : this.t('memories.created', 'Memory created; provisioning runs in background'),
          type: 'success',
        });
        if (!this.editing && saved && saved.id) await this.openDetail(saved);
      } catch (e) {
        this.error = e.message || String(e);
      } finally {
        this.saving = false;
      }
    },

    async saveMembers() {
      if (!this.detail?.id) return;
      this.membersSaving = true;
      this.error = '';
      try {
        const res = await fetch('/api/v1/agent-memories/' + encodeURIComponent(this.detail.id) + '/members', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ members: this.members }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          throw new Error(data.error || ('HTTP ' + res.status));
        }
        window.gmToast && window.gmToast({ message: this.t('memories.membersSaved', 'Agent bindings saved'), type: 'success' });
      } catch (e) {
        this.error = e.message || String(e);
      } finally {
        this.membersSaving = false;
      }
    },

    async deleteDetail() {
      if (!this.detail?.id) return;
      const ok = await window.gmConfirm({
        title: this.t('memories.deleteTitle', 'Delete memory'),
        message: this.t('memories.deleteMsg', 'Remove this shared memory and all agent bindings?'),
        confirmText: this.t('common.delete', 'Delete'),
        cancelText: this.t('common.cancel', 'Cancel'),
        danger: true,
      });
      if (!ok) return;
      this.saving = true;
      try {
        const res = await fetch('/api/v1/agent-memories/' + encodeURIComponent(this.detail.id), {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          throw new Error(data.error || ('HTTP ' + res.status));
        }
        this.closeDetail();
        await this.loadList();
        window.gmToast && window.gmToast({ message: this.t('memories.deleted', 'Memory deleted'), type: 'success' });
      } catch (e) {
        this.error = e.message || String(e);
      } finally {
        this.saving = false;
      }
    },

    statusClass(status) {
      const s = String(status || '').toLowerCase();
      if (s === 'ready' || s === 'active') return 'g2-badge--success';
      if (s === 'error' || s === 'failed') return 'g2-badge--danger';
      if (s === 'provisioning' || s === 'pending') return 'g2-badge--warn';
      return 'g2-badge--neutral';
    },
  }));
});
