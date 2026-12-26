/* Shared API key, OAuth client and Data Product connection UI */
(function () {
  async function request(url, method = 'GET', body) {
    const opts = { method, credentials: 'include' };
    if (body !== undefined) {
      opts.headers = { 'Content-Type': 'application/json' };
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || ('HTTP ' + res.status));
    }
    return res.status === 204 ? null : res.json();
  }

  const split = (s) => String(s || '').split(/[,\n]/).map((x) => x.trim()).filter(Boolean);

  function shared() {
    return {
      origin: window.location.origin,
      keys: [],
      keysLoading: true,
      busy: false,
      error: '',
      revealedKey: '',
      revealedId: '',
      revealedScopes: [],
      keyOpen: false,
      keyDraft: { name: '', access: 'read', mcp: false, scopes: ['dp:read'], days: '90', dps: [], dpText: '' },
      t(k, f, p) {
        try { if (window.gmI18n?.t) return window.gmI18n.t(k, f, p) || f; } catch (_e) {}
        return f || k;
      },
      async copyText(text) {
        try {
          await navigator.clipboard.writeText(text || '');
          window.gmToast?.({ message: this.t('common.copied', 'Copied'), type: 'success' });
          return true;
        } catch (_e) {
          this.error = this.t('connections.copyFailed', 'Could not copy. Select the text and copy it manually.');
          return false;
        }
      },
      async copyAndClose() {
        if (await this.copyText(this.revealedKey)) this.clearKey();
      },
      clearKey() {
        this.revealedKey = '';
        this.revealedId = '';
        this.revealedScopes = [];
      },
      async loadKeys() {
        this.keysLoading = true;
        try {
          const data = await request('/api/v1/auth/api-keys');
          this.keys = data.items || [];
        } catch (e) {
          this.error = e.message;
        } finally {
          this.keysLoading = false;
        }
      },
      async createKey() {
        if (this.busy || this.revealedKey) return;
        this.error = '';
        const d = this.keyDraft;
        const p = this.product;
        const scopes = p
          ? ['dp:read', ...(d.access === 'write' && this.mode === 'crud' ? ['dp:write'] : []), ...(d.mcp ? ['mcp'] : [])]
          : [...d.scopes];
        if (!scopes.length) {
          this.error = this.t('connections.scopeRequired', 'Select at least one scope.');
          return;
        }
        const body = { name: d.name.trim(), scopes };
        const ids = p ? [p.id] : (this.productsAvailable ? [...d.dps] : split(d.dpText));
        if (ids.length) body.allowed_dp_ids = ids;
        if (d.days) body.expires_at = new Date(Date.now() + Number(d.days) * 86400000).toISOString();
        this.busy = true;
        try {
          const data = await request('/api/v1/auth/api-keys', 'POST', body);
          this.revealedKey = data.api_key;
          this.revealedId = data.id;
          this.revealedScopes = data.scopes || scopes;
          this.keyOpen = false;
          await this.loadKeys();
        } catch (e) {
          this.error = e.message;
        } finally {
          this.busy = false;
        }
      },
      async revokeKey(k) {
        if (this.busy) return;
        const ok = window.gmConfirm ? await window.gmConfirm({
          title: this.t('connections.revokeTitle', 'Revoke API key?'),
          message: this.t('connections.revokeMsg', 'Integrations using this key will stop working immediately.'),
          confirmText: this.t('connections.revoke', 'Revoke'),
          danger: true,
        }) : false;
        if (!ok) return;
        this.busy = true;
        this.error = '';
        try {
          await request('/api/v1/auth/api-keys/' + encodeURIComponent(k.id), 'DELETE');
          if (this.revealedId === k.id) this.clearKey();
          await this.loadKeys();
        } catch (e) {
          this.error = e.message;
        } finally {
          this.busy = false;
        }
      },
      keyStatus(k) {
        if (!k.enabled) return 'Revoked';
        if (k.expires_at && new Date(k.expires_at) <= new Date()) return 'Expired';
        return 'Active';
      },
      statusBadge(k) {
        const s = this.keyStatus(k);
        return s === 'Active' ? 'g2-badge--success' : s === 'Expired' ? 'g2-badge--warn' : 'g2-badge--danger';
      },
      scopeText(k) {
        return k.scopes == null ? this.t('connections.legacy', 'Unrestricted (legacy)') : (k.scopes.join(', ') || '—');
      },
      dateText(v) {
        return v ? new Date(v).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : this.t('connections.never', 'Never');
      },
    };
  }

  window.g2DPConnect = function (dp) {
    const slug = String(dp.product_key || dp.name || '').toLowerCase()
      .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80);
    const c = {
      ...shared(),
      product: dp,
      knowledgeLinks: [],
      init() {
        this.keyDraft.name = 'dp-' + (slug || String(dp.id).slice(0, 8));
        this.loadKeys();
      },
      destroy() {
        this.clearKey();
      },
      get mode() {
        const p = this.product;
        if (String(p.source_type || '').toLowerCase() === 'sql_query') return 'sql';
        if (p.kind !== 'metric' && (p.records_relation || p.recordsRelation)) return 'crud';
        return 'contract';
      },
      get hasKnowledge() {
        return this.knowledgeLinks.some((lk) => lk.data_product_id === this.product.id);
      },
      get searchCurl() {
        const p = this.product;
        const body = { query: 'cancellation policy', top_k: 5 };
        if (this.mode === 'sql') {
          let sc = p.source_config || {};
          if (typeof sc === 'string') { try { sc = JSON.parse(sc); } catch (_e) { sc = {}; } }
          let schema = p.attribute_schema || p.attributeSchema || {};
          if (typeof schema === 'string') { try { schema = JSON.parse(schema); } catch (_e) { schema = {}; } }
          const fields = (Array.isArray(schema.fields) ? schema.fields : []).filter((f) => f && f.name).filter((f) => !f.pii_handling || f.pii_handling === 'none' || f.pii_handling === 'allow');
          const q = (v) => '`' + v + '`';
          const col = fields.length ? q(fields[0].name) : 'COUNT(*)';
          body.sql = 'SELECT ' + col + ' FROM ' + q(sc.schema || 'schema') + '.' + q(sc.relation || 'table') + ' LIMIT 10';
          body.limit = 10;
        }
        return this.curl('POST', this.origin + '/api/v1/data-products/' + p.id + '/search', body);
      },
      get modeLabel() {
        return { sql: 'SQL Read-Only', crud: 'CRUD', contract: 'Read-Only Contract' }[this.mode];
      },
      get endpoints() {
        const base = this.origin + '/api/v1/data-products/' + this.product.id;
        let list;
        if (this.mode === 'sql') list = [{ method: 'POST', url: base + '/query' }];
        else if (this.mode === 'crud') list = [
          { method: 'GET', url: base + '/records' },
          { method: 'POST', url: base + '/records' },
          { method: 'POST', url: base + '/aggregate' },
        ];
        else list = [{ method: 'GET', url: this.origin + '/api/v1/knowledge/catalog/products/' + this.product.id }];
        if (this.hasKnowledge) list.push({ method: 'POST', url: base + '/search' });
        return list;
      },
      curl(method, url, body) {
        let s = 'curl -sS ' + (method === 'GET' ? '' : '-X ' + method + ' ') + '"' + url + '" \\\n  -H "Authorization: Bearer ' + (this.revealedKey || 'sl_YOUR_KEY') + '"';
        if (body) s += ' \\\n  -H "Content-Type: application/json" \\\n  -d \'' + JSON.stringify(body) + '\'';
        return s;
      },
      get curlSnippet() {
        const ep = this.endpoints[0];
        if (this.mode === 'sql') return this.curl('POST', ep.url, { limit: 10 });
        if (this.mode === 'crud') return this.curl('GET', ep.url + '?limit=10');
        return this.curl('GET', ep.url);
      },
      get extraSnippets() {
        if (this.mode !== 'crud') return [];
        const base = this.origin + '/api/v1/data-products/' + this.product.id;
        return [
          { title: this.t('connections.upsert', 'Upsert a record (replace values with fields from Schema; send If-Match with the current ETag for conditional updates)'), text: this.curl('POST', base + '/records', { external_key: 'record-1', values: {} }) },
          { title: this.t('connections.aggregate', 'Aggregate records'), text: this.curl('POST', base + '/aggregate', { op: 'count' }) },
        ];
      },
      get mcpSnippet() {
        return JSON.stringify({
          mcpServers: {
            gratia: {
              url: this.origin + '/api/v1/mcp',
              headers: { Authorization: 'Bearer ' + (this.revealedKey || '<API_KEY_OR_JWT>') },
            },
          },
        }, null, 2);
      },
      get dpKeys() {
        return this.keys.filter((k) => (k.allowed_dp_ids || []).includes(this.product.id));
      },
      get oauthScopes() {
        return this.mode === 'crud' ? 'openid profile dp:read dp:write' : 'openid profile dp:read';
      },
    };
    return c;
  };

  window.g2IdentityConnections = function () {
    return {
      ...shared(),
      clients: [],
      clientsLoading: true,
      canManageClients: false,
      clientOpen: false,
      clientError: '',
      createdClient: '',
      clientDraft: { name: '', redirect_uris: '', allowed_origins: '', allowed_scopes: ['openid', 'profile', 'dp:read'] },
      products: [],
      productsAvailable: false,
      async init() {
        const perms = (window.gmEnsurePermissions && await window.gmEnsurePermissions()) || [];
        this.canManageClients = perms.includes('settings.manage');
        await Promise.all([
          this.loadKeys(),
          this.canManageClients ? this.loadClients() : Promise.resolve(),
          (async () => {
            try {
              const data = await request('/api/v1/knowledge/catalog/products');
              this.products = data.items || [];
              this.productsAvailable = true;
            } catch (_e) {
              this.productsAvailable = false;
            }
          })(),
        ]);
        this.clientsLoading = false;
        this.$nextTick(() => this.scrollToAnchor());
      },
      scrollToAnchor() {
        if (['#oauth-clients', '#api-keys'].includes(location.hash)) {
          document.getElementById(location.hash.slice(1))?.scrollIntoView();
        }
      },
      async loadClients() {
        try {
          const data = await request('/api/v1/admin/oauth-clients');
          this.clients = data.items || [];
        } catch (e) {
          this.clientError = e.message;
        }
      },
      async createClient() {
        if (this.busy) return;
        this.clientError = '';
        const d = this.clientDraft;
        if (!d.allowed_scopes.length) {
          this.clientError = this.t('connections.scopeRequired', 'Select at least one scope.');
          return;
        }
        this.busy = true;
        try {
          const c = await request('/api/v1/admin/oauth-clients', 'POST', {
            name: d.name.trim(),
            redirect_uris: split(d.redirect_uris),
            allowed_origins: split(d.allowed_origins),
            allowed_scopes: [...d.allowed_scopes],
            is_public: true,
          });
          this.createdClient = c.client_id;
          this.clientDraft = { name: '', redirect_uris: '', allowed_origins: '', allowed_scopes: ['openid', 'profile', 'dp:read'] };
          this.clientOpen = false;
          await this.loadClients();
        } catch (e) {
          this.clientError = e.message;
        } finally {
          this.busy = false;
        }
      },
      async deleteClient(c) {
        if (this.busy) return;
        const ok = window.gmConfirm ? await window.gmConfirm({
          title: this.t('connections.deleteClient', 'Delete OAuth client?'),
          message: c.name + ' — ' + this.t('connections.deleteClientMsg', 'Applications using this client will lose access.'),
          confirmText: this.t('common.delete', 'Delete'),
          danger: true,
        }) : false;
        if (!ok) return;
        this.busy = true;
        this.clientError = '';
        try {
          await request('/api/v1/admin/oauth-clients/' + encodeURIComponent(c.id), 'DELETE');
          if (this.createdClient === c.client_id) this.createdClient = '';
          await this.loadClients();
        } catch (e) {
          this.clientError = e.message;
        } finally {
          this.busy = false;
        }
      },
      dpNames(k) {
        if (k.allowed_dp_ids == null) return this.t('common.all', 'All');
        if (!k.allowed_dp_ids.length) return this.t('common.none', 'None');
        return k.allowed_dp_ids.map((id) => {
          const p = this.products.find((x) => x.id === id);
          return p ? (p.display_name || p.name) : id;
        }).join(', ');
      },
    };
  };
})();
