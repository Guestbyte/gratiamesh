/* g2ModelsPoolPart — Model Pools (Phase 1) mixin for g2Models */
window.g2ModelsPoolPart = function () {
  return {
    poolModalOpen: false,
    poolEditing: false,
    poolEditingId: null,
    poolSaving: false,
    poolError: '',
    poolHealthMap: {},
    poolSimLoading: false,
    poolSimFailed: [],
    poolSimQuery: '',
    poolSimResult: null,
    poolForm: {
      name: '',
      description: '',
      enabled: true,
      strategy: 'priority',
      maxAttempts: 3,
      attemptTimeoutMs: 45000,
      totalTimeoutMs: 120000,
      capTools: false,
      capVision: false,
      capReasoning: false,
      allowedRegionsText: '',
      stickyPerRun: true,
      pinnedLlmId: '',
      pinnedEffort: '',
      selectorLlmId: '',
      selectorTimeoutMs: 800,
      members: [],
    },

    isPool(m) {
      if (!m) return false;
      if (m.is_pool) return true;
      if ((m.provider || '').toLowerCase() === 'gratia') return true;
      const ex = window.g2ModelsParseLlmExtra(m);
      return !!(ex && ex.gm && ex.gm.route);
    },

    poolRoute(m) {
      const ex = window.g2ModelsParseLlmExtra(m);
      return (ex && ex.gm && ex.gm.route) || null;
    },

    poolMemberCount(m) {
      const r = this.poolRoute(m);
      return r && Array.isArray(r.members) ? r.members.length : 0;
    },

    poolHealth(m) {
      return (m && this.poolHealthMap && this.poolHealthMap[m.id]) || null;
    },

    poolHealthLabel(m) {
      const h = this.poolHealth(m);
      if (!h) return '';
      return h.healthy_count + '/' + h.total_count + ' ' + h.status;
    },

    poolHealthClass(m) {
      const h = this.poolHealth(m);
      if (!h) return 'g2-badge--neutral';
      if (h.status === 'healthy') return 'g2-badge--ok';
      if (h.status === 'degraded') return 'g2-badge--warn';
      return 'g2-badge--danger';
    },

    realChatModels() {
      return (this.models || []).filter((m) => !this.isPool(m) && this.type(m) === 'llm');
    },

    async loadPoolHealths() {
      const pools = (this.models || []).filter((m) => this.isPool(m));
      if (!pools.length) return;
      const next = Object.assign({}, this.poolHealthMap);
      await Promise.all(pools.map(async (p) => {
        try {
          const res = await fetch('/api/v1/llm/' + encodeURIComponent(p.id) + '/pool/health', { credentials: 'include' });
          if (res.ok) next[p.id] = await res.json();
        } catch (_e) { /* ignore transient health errors */ }
      }));
      this.poolHealthMap = next;
    },

    openPoolCreate() {
      const real = this.realChatModels();
      this.poolEditing = false;
      this.poolEditingId = null;
      this.poolError = '';
      this.poolSimResult = null;
      this.poolSimFailed = [];
      this.poolSimQuery = '';
      this.poolForm = {
        name: '',
        description: '',
        enabled: true,
        strategy: 'priority',
        maxAttempts: 3,
        attemptTimeoutMs: 45000,
        totalTimeoutMs: 120000,
        capTools: false,
        capVision: false,
        capReasoning: false,
        allowedRegionsText: '',
        stickyPerRun: true,
        pinnedLlmId: '',
        pinnedEffort: '',
        selectorLlmId: real[0] ? real[0].id : '',
        selectorTimeoutMs: 800,
        members: real.slice(0, 2).map((m) => ({ llm_id: m.id, enabled: true, weight: 1, reasoning_effort: '', description: '' })),
      };
      if (this.poolForm.members.length < 2) {
        while (this.poolForm.members.length < 2) {
          this.poolForm.members.push({ llm_id: real[0] ? real[0].id : '', enabled: true, weight: 1, reasoning_effort: '', description: '' });
        }
      }
      this.poolModalOpen = true;
    },

    openPoolEdit(m) {
      const r = this.poolRoute(m) || {};
      const caps = Array.isArray(r.require_capabilities) ? r.require_capabilities : [];
      this.poolEditing = true;
      this.poolEditingId = m.id;
      this.poolError = '';
      this.poolSimResult = null;
      this.poolSimFailed = [];
      this.poolSimQuery = '';
      this.poolForm = {
        name: m.name || '',
        description: r.description || '',
        enabled: window.g2ModelsPgBool(m.enabled) !== false,
        strategy: r.strategy || 'priority',
        maxAttempts: r.max_attempts || 3,
        attemptTimeoutMs: r.attempt_timeout_ms || 45000,
        totalTimeoutMs: r.total_timeout_ms || 120000,
        capTools: caps.includes('tools'),
        capVision: caps.includes('vision'),
        capReasoning: caps.includes('reasoning'),
        allowedRegionsText: Array.isArray(r.allowed_regions) ? r.allowed_regions.join(', ') : '',
        stickyPerRun: r.sticky_per_run !== false,
        pinnedLlmId: r.pinned_llm_id || '',
        pinnedEffort: r.pinned_reasoning_effort || '',
        selectorLlmId: r.selector_llm_id || '',
        selectorTimeoutMs: r.selector_timeout_ms || 800,
        members: (Array.isArray(r.members) ? r.members : []).map((mem) => ({
          llm_id: mem.llm_id || '',
          enabled: mem.enabled !== false,
          weight: mem.weight || 1,
          reasoning_effort: mem.reasoning_effort || '',
          description: mem.description || '',
        })),
      };
      this.poolModalOpen = true;
    },

    addPoolMember() {
      const real = this.realChatModels();
      this.poolForm.members.push({
        llm_id: real[0] ? real[0].id : '',
        enabled: true,
        weight: 1,
        reasoning_effort: '',
        description: '',
      });
    },

    removePoolMember(idx) {
      if (this.poolForm.members.length <= 2) return;
      this.poolForm.members.splice(idx, 1);
    },

    movePoolMember(idx, delta) {
      const target = idx + delta;
      if (target < 0 || target >= this.poolForm.members.length) return;
      const arr = this.poolForm.members;
      const tmp = arr[idx];
      arr[idx] = arr[target];
      arr[target] = tmp;
    },

    poolMemberWeightPct(mem) {
      const total = this.poolForm.members.reduce((s, x) => s + (x.enabled ? Math.max(1, Number(x.weight) || 1) : 0), 0);
      if (!total || !mem.enabled) return '0%';
      return Math.round((Math.max(1, Number(mem.weight) || 1) / total) * 100) + '%';
    },

    buildPoolPayload() {
      const f = this.poolForm;
      const reqCaps = [];
      if (f.capTools) reqCaps.push('tools');
      if (f.capVision) reqCaps.push('vision');
      if (f.capReasoning) reqCaps.push('reasoning');
      const regions = (f.allowedRegionsText || '')
        .split(',')
        .map((s) => s.trim().toLowerCase())
        .filter(Boolean);
      const route = {
        description: (f.description || '').trim(),
        strategy: f.strategy || 'priority',
        max_attempts: Number(f.maxAttempts) || 3,
        attempt_timeout_ms: Number(f.attemptTimeoutMs) || 45000,
        total_timeout_ms: Number(f.totalTimeoutMs) || 120000,
        require_capabilities: reqCaps,
        allowed_regions: regions,
        sticky_per_run: !!f.stickyPerRun,
        pinned_llm_id: (f.pinnedLlmId || '').trim(),
        pinned_reasoning_effort: (f.pinnedEffort || '').trim(),
        selector_llm_id: f.strategy === 'auto' ? (f.selectorLlmId || '').trim() : '',
        selector_timeout_ms: f.strategy === 'auto' ? (Number(f.selectorTimeoutMs) || 800) : 0,
        members: f.members.map((m) => ({
          llm_id: m.llm_id,
          enabled: !!m.enabled,
          weight: Math.max(1, Number(m.weight) || 1),
          reasoning_effort: (m.reasoning_effort || '').trim(),
          description: (m.description || '').trim(),
        })),
      };
      const name = (f.name || '').trim();
      return {
        name,
        provider: 'gratia',
        model_name: name,
        type: 'llm',
        enabled: !!f.enabled,
        extra: { gm: { type: 'llm', route } },
      };
    },

    async savePool() {
      if (!(this.poolForm.name || '').trim()) {
        this.poolError = 'Pool name is required.';
        return;
      }
      if (this.poolForm.strategy === 'auto' && !(this.poolForm.selectorLlmId || '').trim()) {
        this.poolError = 'Selector LLM is required for auto strategy.';
        return;
      }
      this.poolSaving = true;
      this.poolError = '';
      try {
        const url = this.poolEditing ? '/api/v1/llm/' + encodeURIComponent(this.poolEditingId) : '/api/v1/llm';
        const res = await fetch(url, {
          method: this.poolEditing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(this.buildPoolPayload()),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.poolError = data.error || 'Could not save model pool.';
          return;
        }
        this.poolModalOpen = false;
        await this.load();
      } catch (e) {
        this.poolError = e?.message || 'Could not save model pool.';
      } finally {
        this.poolSaving = false;
      }
    },

    async clearPoolPin() {
      if (!this.poolEditingId) {
        this.poolForm.pinnedLlmId = '';
        this.poolForm.pinnedEffort = '';
        return;
      }
      try {
        const res = await fetch('/api/v1/llm/' + encodeURIComponent(this.poolEditingId) + '/pool/pin', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ pinned_llm_id: '', pinned_reasoning_effort: '' }),
        });
        if (res.ok) {
          this.poolForm.pinnedLlmId = '';
          this.poolForm.pinnedEffort = '';
          await this.load();
        }
      } catch (_e) {}
    },

    toggleSimFail(llmId) {
      const i = this.poolSimFailed.indexOf(llmId);
      if (i >= 0) this.poolSimFailed.splice(i, 1);
      else this.poolSimFailed.push(llmId);
    },

    async runPoolSimulate() {
      if (!this.poolEditingId) return;
      this.poolSimLoading = true;
      this.poolSimResult = null;
      try {
        const res = await fetch('/api/v1/llm/' + encodeURIComponent(this.poolEditingId) + '/pool/simulate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ failed_llm_ids: this.poolSimFailed, query: (this.poolSimQuery || '').trim() }),
        });
        if (res.ok) this.poolSimResult = await res.json();
      } finally {
        this.poolSimLoading = false;
      }
    },
  };
};
