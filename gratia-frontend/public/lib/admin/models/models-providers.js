/* g2ModelsProvidersPart — mixin for g2Models */
(function () {
  window.g2ModelsProvidersPart = function () {
    return {
    gratiaProviders: [],
    gratiaProvidersLoading: false,
    gratiaProvidersError: '',
    gratiaProvidersSaving: false,
    gratiaProviderModalOpen: false,
    gratiaProviderEditing: false,
    gratiaProviderEditingId: '',
    gratiaProviderTestingId: '',
    gratiaProviderForm: { displayName: '', name: '', kind: '', upstream: 'bifrost', apiKey: '', enabled: true, azureEndpoint: '', azureAliasesJson: '', region: '', zdr: false, no_training: false, mask_pii: false },
    gratiaProviderKeyMask: '••••••••••••',
    gratiaProviderFormError: '',
    gratiaProviderTestMsg: {},
    providersLoading: false,

    async loadGratiaProviders() {
      this.gratiaProvidersLoading = true;
      this.gratiaProvidersError = '';
      try {
        const res = await fetch('/api/v1/llm/providers', { credentials: 'include', cache: 'no-store' });
        const data = res.ok ? await res.json() : [];
        if (!res.ok) {
          const err = typeof data === 'object' && data.error ? data.error : this.t('models.providersLoadFailed', 'Could not load providers.');
          this.gratiaProvidersError = err;
          this.gratiaProviders = [];
          return;
        }
        this.gratiaProviders = Array.isArray(data) ? data : [];
      } catch (_e) {
        this.gratiaProviders = [];
        this.gratiaProvidersError = this.t('models.providersLoadFailed', 'Could not load providers.');
      } finally {
        this.gratiaProvidersLoading = false;
      }
    },

    openGratiaProviderCreate() {
      this.gratiaProviderEditing = false;
      this.gratiaProviderEditingId = '';
      this.gratiaProviderForm = { displayName: '', name: '', kind: '', upstream: 'bifrost', apiKey: '', enabled: true, azureEndpoint: '', azureAliasesJson: '', region: '', zdr: false, no_training: false, mask_pii: false };
      this.gratiaProviderFormError = '';
      this.gratiaProviderModalOpen = true;
    },

    openGratiaProviderEdit(p) {
      this.gratiaProviderEditing = true;
      this.gratiaProviderEditingId = p.id;
      const hasKey = !!p.has_api_key;
      let cfg = {};
      try {
        cfg = typeof p.config === 'string' ? JSON.parse(p.config || '{}') : (p.config || {});
      } catch (_e) { cfg = {}; }
      const aliases = cfg.azure_deployments || cfg.deployments || null;
      this.gratiaProviderForm = {
        displayName: p.display_name || p.name || '',
        name: p.name || '',
        kind: p.kind || '',
        upstream: p.upstream || 'bifrost',
        apiKey: hasKey ? this.gratiaProviderKeyMask : '',
        enabled: p.enabled !== false,
        azureEndpoint: cfg.base_url || cfg.endpoint || '',
        azureAliasesJson: aliases ? JSON.stringify(aliases, null, 2) : '',
        region: p.region || '',
        zdr: !!p.zdr,
        no_training: !!p.no_training,
        mask_pii: !!p.mask_pii,
      };
      this.gratiaProviderFormError = '';
      this.gratiaProviderModalOpen = true;
    },

    providerUpstreamHint() {
      const up = (this.gratiaProviderForm.upstream || 'bifrost').trim();
      const kind = (this.gratiaProviderForm.kind || this.gratiaProviderForm.name || '').trim().toLowerCase();
      if (up === 'direct') {
        if (kind && kind !== 'openrouter') {
          return this.t('models.providerDirectUnavailable', 'Direct route is only available for OpenRouter in this release.');
        }
        return this.t('models.providerDirectHint', 'Model id is the provider catalogue id (e.g. openai/gpt-4o). Calls go straight to OpenRouter.');
      }
      return this.t('models.providerBifrostHint', 'Models route through Bifrost as provider/model.');
    },

    directKindDisabled(kind) {
      const k = (kind || '').toLowerCase();
      return k !== 'openrouter' && k !== '';
    },

    providerKindIsAzure() {
      return String(this.gratiaProviderForm.kind || this.gratiaProviderForm.name || '').toLowerCase() === 'azure';
    },

    showProviderEndpointFields() {
      return this.providerKindIsAzure() || (this.gratiaProviderForm.upstream || '').trim() === 'direct';
    },

    providerDefaultBaseUrl() {
      const kind = String(this.gratiaProviderForm.kind || this.gratiaProviderForm.name || '').toLowerCase();
      if (kind === 'openrouter') return 'https://openrouter.ai/api/v1';
      if (kind === 'openai') return 'https://api.openai.com/v1';
      return '';
    },

    providerLabel(p) {
      return (p && (p.display_name || p.name)) || '';
    },
    providerLabelForId(id) {
      const p = (this.gratiaProviders || []).find((x) => x.name === id);
      return p ? this.providerLabel(p) : (id || '');
    },

    async saveGratiaProvider() {
      const name = (this.gratiaProviderForm.name || '').trim();
      const displayName = (this.gratiaProviderForm.displayName || '').trim();
      if (!name) {
        this.gratiaProviderFormError = this.t('models.providerIdRequired', 'Provider id is required. Bifrost and models route on it (openrouter).');
        return;
      }
      if (!this.gratiaProviderEditing && !(this.gratiaProviderForm.apiKey || '').trim()) {
        this.gratiaProviderFormError = this.t('models.providerApiKeyRequired', 'API key is required for a new provider credential.');
        return;
      }
      const kind = (this.gratiaProviderForm.kind || '').trim() || undefined;
      const body = {
        name,
        display_name: displayName,
        kind,
        upstream: (this.gratiaProviderForm.upstream || 'bifrost').trim(),
        enabled: !!this.gratiaProviderForm.enabled,
        region: (this.gratiaProviderForm.region || '').trim(),
        zdr: !!this.gratiaProviderForm.zdr,
        no_training: !!this.gratiaProviderForm.no_training,
        mask_pii: !!this.gratiaProviderForm.mask_pii,
      };
      const apiKey = (this.gratiaProviderForm.apiKey || '').trim();
      if (apiKey && apiKey !== this.gratiaProviderKeyMask) body.api_key = apiKey;
      const isAzure = String(kind || name).toLowerCase() === 'azure';
      const isDirect = (this.gratiaProviderForm.upstream || '').trim() === 'direct';
      if (isAzure || isDirect) {
        let cfg = {};
        if (this.gratiaProviderEditing) {
          const existing = (this.gratiaProviders || []).find((x) => x.id === this.gratiaProviderEditingId);
          try {
            cfg = typeof existing?.config === 'string' ? JSON.parse(existing.config || '{}') : (existing?.config || {});
            if (!cfg || typeof cfg !== 'object') cfg = {};
          } catch (_e) { cfg = {}; }
        }
        const ep = String(this.gratiaProviderForm.azureEndpoint || '').trim();
        if (ep) cfg.base_url = ep.replace(/\/+$/, '');
        else delete cfg.base_url;
        if (isAzure) {
          const rawAliases = String(this.gratiaProviderForm.azureAliasesJson || '').trim();
          if (rawAliases) {
            try {
              const parsed = JSON.parse(rawAliases);
              if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
                this.gratiaProviderFormError = this.t('models.azureAliasesInvalid', 'Deployment aliases must be a JSON object.');
                return;
              }
              cfg.azure_deployments = parsed;
            } catch (_e) {
              this.gratiaProviderFormError = this.t('models.azureAliasesInvalid', 'Deployment aliases must be a JSON object.');
              return;
            }
          }
        }
        body.config = cfg;
      }
      this.gratiaProvidersSaving = true;
      this.gratiaProviderFormError = '';
      try {
        const url = this.gratiaProviderEditing
          ? '/api/v1/llm/providers/' + encodeURIComponent(this.gratiaProviderEditingId)
          : '/api/v1/llm/providers';
        const res = await fetch(url, {
          method: this.gratiaProviderEditing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.gratiaProviderFormError = data.error || this.t('models.providerSaveFailed', 'Could not save provider credential.');
          return;
        }
        this.gratiaProviderModalOpen = false;
        await this.loadGratiaProviders();
        if (window.gmToast) {
          window.gmToast({
            message: this.gratiaProviderEditing
              ? this.t('models.providerUpdated', 'Provider credential updated.')
              : this.t('models.providerCreated', 'Provider credential created.'),
            type: 'success',
          });
        }
      } catch (_e) {
        this.gratiaProviderFormError = this.t('models.providerSaveFailed', 'Could not save provider credential.');
      } finally {
        this.gratiaProvidersSaving = false;
      }
    },

    async testGratiaProvider(p) {
      if (!p || !p.id || this.gratiaProviderTestingId) return;
      this.gratiaProviderTestingId = p.id;
      if (!this.gratiaProviderTestMsg) this.gratiaProviderTestMsg = {};
      try {
        const res = await fetch('/api/v1/llm/providers/' + encodeURIComponent(p.id) + '/test', {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          const msg = data.error || this.t('models.providerTestFailed', 'Connection test failed.');
          this.gratiaProviderTestMsg[p.id] = { ok: false, text: msg };
          if (window.gmToast) window.gmToast({ message: msg, type: 'error', duration: 8000 });
          return;
        }
        const ok = !!data.success;
        const msg = ok
          ? this.t('models.providerTestOk', 'Connection OK — credential is valid.')
          : this.t('models.providerTestInvalid', 'Connection failed: {detail}', { detail: data.error || 'unknown error' });
        this.gratiaProviderTestMsg[p.id] = { ok, text: msg };
        if (window.gmToast) {
          window.gmToast({ message: msg, type: ok ? 'success' : 'error', duration: ok ? 4000 : 8000 });
        }
      } catch (_e) {
        const msg = this.t('models.providerTestFailed', 'Connection test failed.');
        this.gratiaProviderTestMsg[p.id] = { ok: false, text: msg };
        if (window.gmToast) window.gmToast({ message: msg, type: 'error', duration: 8000 });
      } finally {
        this.gratiaProviderTestingId = '';
      }
    },

    async deleteGratiaProvider(p) {
      if (!p || !p.id) return;
      const ok = await window.gmConfirm({
        title: this.t('models.providersDelete', 'Delete provider'),
        message: this.t('models.gratiaProviderDeleteConfirm', 'Delete shared credential for {name}? LLMs using it must have their own key or another provider.', { name: p.name }),
        confirmText: this.t('common.delete', 'Delete'),
        danger: true,
      });
      if (!ok) return;
      this.gratiaProvidersSaving = true;
      try {
        const res = await fetch('/api/v1/llm/providers/' + encodeURIComponent(p.id), {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          this.gratiaProvidersError = data.error || this.t('models.providersDeleteFailed', 'Could not delete provider.');
          return;
        }
        await this.loadGratiaProviders();
      } catch (_e) {
        this.gratiaProvidersError = this.t('models.providersDeleteFailed', 'Could not delete provider.');
      } finally {
        this.gratiaProvidersSaving = false;
      }
    },

    providerName(p) {
      return (p && (p.provider || p.name)) || '';
    },
    keysFor(p) {
      const name = this.providerName(p);
      return (this.bifrostKeys || []).filter((k) => k.provider === name);
    },
    providerMeta(p) {
      const modelsN = (p.models || []).length;
      const keysN = this.keysFor(p).length;
      return this.t('models.providersMeta', '{models} models · {keys} keys', { models: modelsN, keys: keysN });
    },
    async loadBifrostProviders() {
      this.providersListLoading = true;
      this.providersError = '';
      try {
        const [pRes, kRes] = await Promise.all([
          fetch('/v1/providers', { credentials: 'include' }),
          fetch('/v1/providers/keys', { credentials: 'include' }),
        ]);
        const pdata = pRes.ok ? await pRes.json() : [];
        const kdata = kRes.ok ? await kRes.json() : [];
        this.bifrostProviders = Array.isArray(pdata) ? pdata : (pdata && (pdata.providers || pdata.items)) || [];
        this.bifrostKeys = Array.isArray(kdata) ? kdata : (kdata && (kdata.keys || kdata.items)) || [];
        if (!pRes.ok) {
          this.providersError = this.t('models.providersLoadFailed', 'Could not load providers.');
        }
      } catch (_e) {
        this.bifrostProviders = [];
        this.bifrostKeys = [];
        this.providersError = this.t('models.providersLoadFailed', 'Could not load providers.');
      } finally {
        this.providersListLoading = false;
      }
    },
    openProviderModal() {
      this.providerForm = { name: '' };
      this.providerFormError = '';
      this.providerModalOpen = true;
    },
    openKeyModal() {
      this.keyForm = { provider: '', name: '', value: '', models: '*' };
      this.keyFormError = '';
      this.keyModalOpen = true;
      if (!this.bifrostProviders.length) this.loadBifrostProviders();
    },
    async createProvider() {
      const name = (this.providerForm.name || '').trim();
      if (!name) {
        this.providerFormError = this.t('providers.nameRequired', 'Provider name is required.');
        return;
      }
      this.providersSaving = true;
      this.providerFormError = '';
      try {
        const res = await fetch('/v1/providers', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ provider: name }),
        });
        if (res.ok) {
          this.providerModalOpen = false;
          await this.loadBifrostProviders();
          await this.loadProviders();
          if (window.gmToast) window.gmToast({ message: this.t('providers.created', 'Provider created.'), type: 'success' });
          return;
        }
        const data = await res.json().catch(() => ({}));
        if (res.status === 409) {
          this.providerFormError = this.t('providers.conflict', 'Provider already exists (base providers cannot be created via POST).');
        } else {
          this.providerFormError = data.error || this.t('providers.createFailed', 'Could not create provider.');
        }
      } catch (_e) {
        this.providerFormError = this.t('providers.createFailed', 'Could not create provider.');
      } finally {
        this.providersSaving = false;
      }
    },
    async createKey() {
      const provider = (this.keyForm.provider || '').trim();
      const keyName = (this.keyForm.name || '').trim();
      const value = this.keyForm.value || '';
      if (!provider || !keyName || !value) {
        this.keyFormError = this.t('providers.keyRequired', 'Provider, key name and value are required.');
        return;
      }
      const models = String(this.keyForm.models || '*').split(',').map((s) => s.trim()).filter(Boolean);
      const body = {
        id: (crypto.randomUUID && crypto.randomUUID()) || String(Date.now()),
        name: keyName,
        value: { value, env_var: '', from_env: false },
        models: models.length ? models : ['*'],
        enabled: true,
      };
      this.providersSaving = true;
      this.keyFormError = '';
      try {
        const res = await fetch('/v1/providers/' + encodeURIComponent(provider) + '/keys', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (res.ok) {
          this.keyModalOpen = false;
          await this.loadBifrostProviders();
          if (window.gmToast) window.gmToast({ message: this.t('providers.keyCreated', 'Key created.'), type: 'success' });
          return;
        }
        const data = await res.json().catch(() => ({}));
        this.keyFormError = data.error || this.t('providers.keyCreateFailed', 'Could not create key.');
      } catch (_e) {
        this.keyFormError = this.t('providers.keyCreateFailed', 'Could not create key.');
      } finally {
        this.providersSaving = false;
      }
    },
    async deleteProvider(p) {
      const name = this.providerName(p);
      if (!name) return;
      const ok = window.gmConfirm
        ? await window.gmConfirm({
            title: this.t('models.providersDelete', 'Delete provider'),
            message: this.t('models.providersDeleteConfirm', 'Delete provider {name}?', { name }),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          })
        : false;
      if (!ok) return;
      this.providersSaving = true;
      try {
        const res = await fetch('/v1/providers/' + encodeURIComponent(name), {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          this.providersError = data.error || this.t('models.providersDeleteFailed', 'Could not delete provider.');
          return;
        }
        await this.loadBifrostProviders();
        await this.loadProviders();
      } catch (_e) {
        this.providersError = this.t('models.providersDeleteFailed', 'Could not delete provider.');
      } finally {
        this.providersSaving = false;
      }
    },
    };
  };
})();
