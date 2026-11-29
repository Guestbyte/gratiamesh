/* g2ModelsCatalogPart — mixin for g2Models */
(function () {
  window.g2ModelsCatalogPart = function () {
    return {
    catalogItems: [],
    catalogLoading: false,
    catalogError: '',
    catalogQ: '',
    catalogProvider: '',
    catalogCapability: '',
    catalogRegistered: '',
    catalogPageToken: '',
    catalogNextToken: '',

    get catalogProviderOptions() {
      const fromGratia = (this.gratiaProviders || []).map((p) => p.name).filter(Boolean);
      return [...new Set([...fromGratia, ...(this.providers || []), ...window.g2ModelsFallbackProviders])].sort();
    },

    catalogParams(reset) {
      const params = new URLSearchParams();
      params.set('page_size', '30');
      if (this.catalogProvider) params.set('provider', this.catalogProvider);
      if (this.catalogQ.trim()) params.set('q', this.catalogQ.trim());
      if (this.catalogCapability) params.set('capability', this.catalogCapability);
      if (this.catalogRegistered === 'yes') params.set('registered', 'true');
      if (this.catalogRegistered === 'no') params.set('registered', 'false');
      if (!reset && this.catalogPageToken) params.set('page_token', this.catalogPageToken);
      return params;
    },

    async loadCatalog(reset) {
      if (reset) {
        this.catalogPageToken = '';
        this.catalogItems = [];
      }
      this.catalogLoading = true;
      this.catalogError = '';
      try {
        const res = await fetch('/api/v1/llm/catalog?' + this.catalogParams(reset).toString(), { credentials: 'include' });
        const data = res.ok ? await res.json() : {};
        if (!res.ok) {
          this.catalogError = data.error || this.t('models.catalogLoadFailed', 'Could not load upstream catalog.');
          return;
        }
        const rows = data.data || [];
        this.catalogItems = reset ? rows : [...this.catalogItems, ...rows];
        this.catalogNextToken = data.next_page_token || '';
        if (data.provider && !this.catalogProvider) this.catalogProvider = data.provider;
      } catch (_e) {
        this.catalogError = this.t('models.catalogLoadFailed', 'Could not load upstream catalog.');
      } finally {
        this.catalogLoading = false;
      }
    },

    loadMoreCatalog() {
      if (!this.catalogNextToken || this.catalogLoading) return;
      this.catalogPageToken = this.catalogNextToken;
      return this.loadCatalog(false);
    },

    catalogTags(entry) {
      const tags = [...(entry.categories || [])];
      if (entry.recommendation) tags.unshift(entry.recommendation);
      return tags;
    },

    registerFromCatalog(entry) {
      const slug = (entry.provider_model_id || '').split('/').pop() || entry.provider_model_id || 'model';
      const safeName = slug.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 48) || 'model';
      this.editing = false;
      this.duplicating = false;
      this.editingId = '';
      this.form = {
        type: (entry.capabilities && entry.capabilities.decisions) ? 'decisions'
          : ((entry.capabilities && entry.capabilities.embeddings) ? 'embeddings' : 'llm'),
        name: safeName,
        provider: entry.provider || '',
        modelName: entry.provider_model_id || '',
        baseUrl: '',
        maxInput: entry.context_length ? String(entry.context_length) : '',
        maxOutput: '',
        temperature: '',
        reasoningEffort: entry.suggested_reasoning_effort || '',
        enabled: true,
        hasTokenQuota: false,
        tqLimit: '',
        tqPeriod: 'day',
        tqPeriodDays: '30',
        tqTimezone: 'UTC',
      };
      this.error = '';
      this.testResult = null;
      this.refs = null;
      this.loadProviders();
      this.loadGratiaProviders();
      this.activeTab = 'models';
      this.modalOpen = true;
      if (window.gmToast && !this.providerHasSharedKey(entry.provider)) {
        window.gmToast({ message: this.t('models.missingProviderCredentialHint', 'This provider has no credential yet — add its API key on the Providers tab before saving.'), type: 'warn' });
      }
    },

    openEditFromCatalog(entry) {
      const id = entry && entry.registered_llm_id;
      if (!id) return;
      const m = (this.models || []).find((x) => String(x.id) === String(id));
      if (m) {
        this.activeTab = 'models';
        this.openEdit(m);
      }
    },
    };
  };
})();
