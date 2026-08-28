    let currentTab = 'llms';
    let editingLLMId = null;
    let pendingDeleteLLMId = null;
    let pendingTestLlm = null;
    let llmApiKeyPlain = '';
    let llmApiKeyVisible = false;

    function setLlmModalTitle(title) {
      const el = document.querySelector('#llmModal .gm-modal__title');
      if (el) el.textContent = title;
    }

    function llmSaveDefaultLabel() {
      return editingLLMId ? 'Save' : 'Create';
    }

    function llmSaveLoadingLabel() {
      const isEmbed = document.getElementById('llm-type')?.value === 'embeddings';
      if (editingLLMId) return isEmbed ? 'Saving embedding…' : 'Saving…';
      return isEmbed ? 'Creating embedding…' : 'Creating…';
    }

    function resetLlmSaveButton() {
      const btn = document.getElementById('llm-save-btn');
      const cancel = document.getElementById('llm-cancel-btn');
      const testBtn = document.getElementById('llm-test-connection-btn');
      if (btn) {
        btn.disabled = false;
        btn.textContent = llmSaveDefaultLabel();
        btn.removeAttribute('aria-busy');
      }
      if (cancel) cancel.disabled = false;
      if (testBtn) testBtn.disabled = false;
    }

    function clearLlmTestResult() {
      const el = document.getElementById('llm-test-connection-result');
      if (!el) return;
      el.hidden = true;
      el.textContent = '';
      el.className = 'text-sm rounded-lg p-3 hidden border';
    }

    function setLlmTestResult(ok, msg) {
      const el = document.getElementById('llm-test-connection-result');
      if (!el) return;
      el.hidden = false;
      el.className =
        'text-sm rounded-lg p-3 border ' +
        (ok
          ? 'bg-emerald-950/40 border-emerald-700/50 text-emerald-200'
          : 'bg-red-950/30 border-red-600/40 text-red-200');
      el.textContent = msg;
    }

    function buildLlmTestPayload() {
      const provider = document.getElementById('llm-provider')?.value;
      const modelName = document.getElementById('llm-model-name')?.value.trim();
      const baseUrl = document.getElementById('llm-base-url')?.value.trim();
      const llmTypeVal = document.getElementById('llm-type')?.value;
      if (!provider || !modelName) {
        setLlmTestResult(false, 'Provider and model name are required.');
        return null;
      }
      const apiKeyInput = document.getElementById('llm-api-key')?.value.trim() || '';
      let apiKey = '';
      if (llmApiKeyVisible || !llmApiKeyPlain) {
        apiKey = apiKeyInput;
      } else if (apiKeyInput && apiKeyInput !== maskApiKey(llmApiKeyPlain)) {
        apiKey = apiKeyInput;
      }
      if (!apiKey && !editingLLMId) {
        setLlmTestResult(
          false,
          'Enter an API key, or test while editing an existing LLM (uses the stored key).'
        );
        return null;
      }
      const body = { provider, model_name: modelName, type: llmTypeVal || 'llm' };
      if (baseUrl) body.base_url = baseUrl;
      if (apiKey) body.api_key = apiKey;
      if (editingLLMId) body.llm_id = editingLLMId;
      return body;
    }

    async function runLlmTestConnection() {
      clearLlmTestResult();
      const body = buildLlmTestPayload();
      if (!body) return;
      const btn = document.getElementById('llm-test-connection-btn');
      const saveBtn = document.getElementById('llm-save-btn');
      const cancelBtn = document.getElementById('llm-cancel-btn');
      const prev = btn?.textContent;
      if (btn) {
        btn.disabled = true;
        btn.textContent = 'Testing…';
      }
      if (saveBtn) saveBtn.disabled = true;
      if (cancelBtn) cancelBtn.disabled = true;
      try {
        const res = await fetch('/api/v1/llm/test-connection', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          setLlmTestResult(false, data.error || res.statusText || 'Request failed');
          return;
        }
        if (data.success) {
          const isEmbed = body.type === 'embeddings';
          setLlmTestResult(
            true,
            isEmbed
              ? 'Connection OK — embedding model responded via Bifrost.'
              : 'Connection OK — model responded via Bifrost.'
          );
        } else {
          setLlmTestResult(false, data.error || 'Connection failed.');
        }
      } catch (e) {
        setLlmTestResult(false, e?.message || String(e));
      } finally {
        if (btn) {
          btn.disabled = false;
          btn.textContent = prev || 'Test connection';
        }
        if (saveBtn) saveBtn.disabled = false;
        if (cancelBtn) cancelBtn.disabled = false;
      }
    }

    function pgText(v) {
      if (v == null || v === undefined) return '';
      if (typeof v === 'string') return v;
      if (typeof v === 'object' && v.String != null) return String(v.String);
      return '';
    }

    function parseLlmExtra(l) {
      const raw = l && (l.extra ?? l.Extra);
      if (!raw) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      try {
        if (typeof raw !== 'string') return {};
        if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
        // Legacy: Go []byte was base64-encoded in JSON responses.
        return JSON.parse(atob(raw));
      } catch (_e) {
        return {};
      }
    }

    function llmCanDelete(l) {
      if (!l) return true;
      if (l.can_delete != null) return Boolean(l.can_delete);
      if (l.canDelete != null) return Boolean(l.canDelete);
      const ac = Number(l.agent_count ?? l.agentCount ?? 0);
      const kc = Number(l.knowledge_count ?? l.knowledgeCount ?? 0);
      return ac === 0 && kc === 0;
    }

    function llmDeleteBlockedMessage(l) {
      const ac = Number(l?.agent_count ?? l?.agentCount ?? 0);
      const kc = Number(l?.knowledge_count ?? l?.knowledgeCount ?? 0);
      const parts = [];
      if (ac > 0) parts.push(`${ac} agent${ac === 1 ? '' : 's'}`);
      if (kc > 0) parts.push(`${kc} knowledge collection${kc === 1 ? '' : 's'}`);
      if (!parts.length) return 'Other entities are still using this LLM.';
      return `Cannot delete: ${parts.join(' and ')} still use this LLM. Reassign or remove the links first.`;
    }

    function llmType(l) {
      const ex = parseLlmExtra(l);
      const t = ex?.sofia?.type;
      return t === 'embeddings' ? 'embeddings' : 'llm';
    }

    function llmTypeLabel(t) {
      return t === 'embeddings' ? 'Embedding' : 'LLM';
    }

    function maskApiKey(key) {
      if (!key) return '';
      if (key.length <= 8) return '••••••••';
      return key.slice(0, 6) + '•'.repeat(Math.min(12, Math.max(4, key.length - 8))) + key.slice(-2);
    }

    function resetLlmApiKeyField() {
      llmApiKeyPlain = '';
      llmApiKeyVisible = false;
      const input = document.getElementById('llm-api-key');
      const toggle = document.getElementById('llm-api-key-toggle');
      const hint = document.getElementById('llm-api-key-hint');
      const req = document.getElementById('llm-api-key-required');
      if (!input) return;
      input.value = '';
      input.type = 'password';
      input.readOnly = false;
      input.placeholder = 'sk-...';
      if (toggle) {
        toggle.setAttribute('aria-pressed', 'false');
        toggle.title = 'Show API key';
        toggle.setAttribute('aria-label', 'Show API key');
      }
      if (hint) hint.classList.add('hidden');
      if (req) req.classList.remove('hidden');
    }

    function applyLlmApiKeyDisplay() {
      const input = document.getElementById('llm-api-key');
      if (!input) return;
      if (llmApiKeyVisible) {
        input.type = 'text';
        input.readOnly = false;
        input.value = llmApiKeyPlain || input.value;
      } else if (llmApiKeyPlain) {
        input.type = 'text';
        input.readOnly = true;
        input.value = maskApiKey(llmApiKeyPlain);
      } else {
        input.type = 'password';
        input.readOnly = false;
      }
    }

    function setLlmApiKeyForEdit(plainKey) {
      llmApiKeyPlain = plainKey || '';
      llmApiKeyVisible = false;
      const input = document.getElementById('llm-api-key');
      const hint = document.getElementById('llm-api-key-hint');
      const req = document.getElementById('llm-api-key-required');
      if (!input) return;
      input.value = '';
      input.placeholder = 'Leave empty to keep current key';
      applyLlmApiKeyDisplay();
      if (hint) hint.classList.remove('hidden');
      if (req) req.textContent = '';
    }

    function toggleLlmApiKeyVisibility() {
      const input = document.getElementById('llm-api-key');
      const toggle = document.getElementById('llm-api-key-toggle');
      if (!input || !toggle) return;
      if (!llmApiKeyVisible && input.value.trim() && input.value.trim() !== maskApiKey(llmApiKeyPlain)) {
        llmApiKeyPlain = input.value.trim();
      }
      llmApiKeyVisible = !llmApiKeyVisible;
      applyLlmApiKeyDisplay();
      toggle.setAttribute('aria-pressed', String(llmApiKeyVisible));
      toggle.title = llmApiKeyVisible ? 'Hide API key' : 'Show API key';
      toggle.setAttribute('aria-label', llmApiKeyVisible ? 'Hide API key' : 'Show API key');
    }

    document.getElementById('llm-api-key-toggle')?.addEventListener('click', toggleLlmApiKeyVisibility);
    document.getElementById('llm-api-key')?.addEventListener('input', () => {
      const input = document.getElementById('llm-api-key');
      if (!input || input.readOnly) return;
      llmApiKeyPlain = input.value.trim();
    });

    function llmModelName(l) {
      const mn = (l && (l.model_name || l.modelName)) || '';
      if (mn && mn !== 'undefined') return mn;
      return (l && l.name) || '';
    }

    /** Chat API `model` field = gratia llms.name (resolved server-side). */
    function playgroundModelId(l) {
      if (!l || llmType(l) !== 'llm') return '';
      return l.name || '';
    }

    function uniqueDuplicateLlmName(baseName) {
      const base = String(baseName || '').trim() || 'llm';
      const existing = new Set(llmsCache.map((r) => String(r.name)));
      let candidate = `${base} (copy)`;
      let n = 2;
      while (existing.has(candidate)) {
        candidate = `${base} (copy ${n})`;
        n += 1;
      }
      return candidate;
    }

    function switchTab(tab) {
      currentTab = tab;
      document.querySelectorAll('[id^="tab-"]').forEach(el => {
        el.classList.remove('border-[var(--accent)]', 'text-[var(--accent)]');
        el.classList.add('border-transparent', 'text-[var(--text-muted)]');
      });
      document.getElementById('tab-' + tab).classList.remove('border-transparent', 'text-[var(--text-muted)]');
      document.getElementById('tab-' + tab).classList.add('border-[var(--accent)]', 'text-[var(--accent)]');

      document.querySelectorAll('[id^="panel-"]').forEach(el => el.style.display = 'none');
      document.getElementById('panel-' + tab).style.display = 'block';

      if (tab === 'providers') loadProviders();
      if (tab === 'playground') loadPlaygroundModels();
    }

    let llmsCache = [];

    function fillProviderFilter(items) {
      const sel = document.getElementById('llms-provider');
      if (!sel) return;
      const current = sel.value;
      const providers = [...new Set(items.map((l) => l.provider).filter(Boolean))].sort();
      sel.innerHTML =
        '<option value="">All providers</option>' +
        providers.map((p) => `<option value="${p}">${p}</option>`).join('');
      if (current && providers.includes(current)) sel.value = current;
    }

    function filterLLMs(list) {
      const q = GMListFilters.readSearch('llms-search');
      const provider = GMListFilters.readSelect('llms-provider');
      const status = GMListFilters.readSelect('llms-status');
      return list.filter((l) => {
        if (provider && l.provider !== provider) return false;
        if (status === 'enabled' && !l.enabled) return false;
        if (status === 'disabled' && l.enabled) return false;
        return GMListFilters.matchesFields(l, q, ['name', 'provider', 'model_name', 'modelName']);
      });
    }

    function showLLMsLoadError(msg) {
      document.getElementById('llms-loading').style.display = 'none';
      document.getElementById('llms-table').style.display = 'none';
      document.getElementById('llms-empty').classList.add('hidden');
      const err = document.getElementById('llms-error');
      err.textContent = msg;
      err.classList.remove('hidden');
    }

    function renderLLMs(items) {
        document.getElementById('llms-loading').style.display = 'none';
        document.getElementById('llms-error').classList.add('hidden');
        const tbody = document.getElementById('llms-list');
        const empty = document.getElementById('llms-empty');
        if (!items || items.length === 0) {
          tbody.innerHTML = '';
          empty.classList.remove('hidden');
          document.getElementById('llms-table').style.display = 'none';
          return;
        }
        empty.classList.add('hidden');
        document.getElementById('llms-table').style.display = 'table';
        tbody.innerHTML = items.map(l => {
          const t = llmType(l);
          return `
          <tr class="gm-table__tr">
            <td class="gm-table__td font-medium">${l.name}</td>
            <td class="gm-table__td"><span class="badge ${t === 'embeddings' ? 'badge-warning' : 'badge-info'}">${llmTypeLabel(t)}</span></td>
            <td class="gm-table__td"><span class="badge badge-info">${l.provider}</span></td>
            <td class="gm-table__td text-xs text-[var(--text-muted)]">${llmModelName(l) || '-'}</td>
            <td class="gm-table__td">
              <button onclick="toggleLLM('${l.id}', ${!l.enabled})" class="badge ${l.enabled ? 'badge-success' : 'badge-error'}">${l.enabled ? 'Active' : 'Inactive'}</button>
            </td>
            <td class="gm-table__td text-right">
              <button type="button" onclick="testLLM('${l.id}')" class="btn-sm btn-ghost" title="Test in Playground" data-testid="llm-test" style="padding:0.25rem 0.5rem;font-size:0.75rem;" ${l.enabled && t === 'llm' ? '' : 'disabled'}>&#x25B6;</button>
              <button type="button" onclick="editLLM('${l.id}')" class="btn-sm btn-ghost ml-1" title="Edit" aria-label="Edit" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x270E;</button>
              <button type="button" onclick="duplicateLLM('${l.id}')" class="btn-sm btn-ghost ml-1" title="Duplicate" aria-label="Duplicate" data-testid="llm-duplicate" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x29C9;</button>
              <button type="button" onclick="promptDeleteLLM('${l.id}')" class="btn-sm btn-danger ml-1" title="${llmCanDelete(l) ? 'Delete' : 'Cannot delete: linked entities'}" aria-label="Delete" style="padding:0.25rem 0.5rem;font-size:0.75rem;" ${llmCanDelete(l) ? '' : 'disabled'}>&#x1F5D1;</button>
            </td>
          </tr>
        `;
        }).join('');
    }

    async function loadLLMs() {
      try {
        const res = await fetch('/api/v1/llm', { credentials: 'include' });
        if (!res.ok) {
          showLLMsLoadError('Could not load LLMs (' + res.status + ').');
          return;
        }
        llmsCache = await res.json();
        fillProviderFilter(llmsCache);
        renderLLMs(filterLLMs(llmsCache));
      } catch (e) {
        showLLMsLoadError('Connection error while loading LLMs.');
      }
    }

    GMListFilters.wire({
      searchId: 'llms-search',
      filterIds: ['llms-provider', 'llms-status'],
      onFilter: () => renderLLMs(filterLLMs(llmsCache)),
    });

    function showCreateModal() {
      editingLLMId = null;
      document.getElementById('llmForm').reset();
      document.getElementById('llm-id').value = '';
      document.getElementById('llm-type').value = 'llm';
      document.getElementById('llm-enabled').checked = true;
      resetLlmApiKeyField();
      document.getElementById('llm-usage-accordion')?.classList.add('hidden');
      document.getElementById('llm-references-accordion')?.classList.add('hidden');
      setLlmModalTitle('New LLM');
      clearLlmTestResult();
      resetLlmSaveButton();
      const mount = document.getElementById('llm-token-quota-mount');
      if (mount && window.GMTokenQuota && !mount.dataset.mounted) {
        mount.innerHTML = GMTokenQuota.fieldsetHTML('llm-tq', 'Token quota', true);
        mount.dataset.mounted = '1';
        GMTokenQuota.bind('llm-tq');
      }
      if (window.GMTokenQuota) GMTokenQuota.fill('llm-tq', null);
      const st = document.getElementById('llm-tq-status');
      if (st) st.innerHTML = '';
      GMModals['llmModal'].open();
    }

    function fillLlmFormFromRow(l, opts) {
      const duplicate = Boolean(opts && opts.duplicate);
      document.getElementById('llm-type').value = llmType(l);
      document.getElementById('llm-name').value = duplicate ? uniqueDuplicateLlmName(l.name) : l.name || '';
      document.getElementById('llm-provider').value = l.provider || '';
      document.getElementById('llm-model-name').value = llmModelName(l);
      document.getElementById('llm-base-url').value = pgText(l.baseUrl ?? l.base_url);
      document.getElementById('llm-max-input').value = l.maxInputTokens?.Int32 ?? l.max_input_tokens?.Int32 ?? '';
      document.getElementById('llm-max-output').value = l.maxOutputTokens?.Int32 ?? l.max_output_tokens?.Int32 ?? '';
      document.getElementById('llm-temp').value = l.temperature?.Float64 ?? l.temperature ?? '';
      document.getElementById('llm-enabled').checked = l.enabled !== false;
      const mount = document.getElementById('llm-token-quota-mount');
      if (mount && window.GMTokenQuota && !mount.dataset.mounted) {
        mount.innerHTML = GMTokenQuota.fieldsetHTML('llm-tq', 'Token quota', true);
        mount.dataset.mounted = '1';
        GMTokenQuota.bind('llm-tq');
      }
      if (window.GMTokenQuota) {
        GMTokenQuota.fill('llm-tq', duplicate ? null : (l.tokenQuota || l.token_quota || null));
        if (!duplicate && l.id) {
          GMTokenQuota.mountStatus('llm-tq-status', { llm_id: l.id, only: 'llm' });
        } else {
          const st = document.getElementById('llm-tq-status');
          if (st) st.innerHTML = '';
        }
      }
      const plainKey = pgText(l.apiKey ?? l.api_key);
      const hasStoredKey = l.has_api_key === true || Boolean(plainKey);
      if (duplicate) {
        resetLlmApiKeyField();
        llmApiKeyPlain = plainKey;
        llmApiKeyVisible = Boolean(plainKey);
        const input = document.getElementById('llm-api-key');
        if (input) {
          input.value = plainKey;
          input.type = llmApiKeyVisible ? 'text' : 'password';
          input.readOnly = false;
        }
        document.getElementById('llm-usage-accordion')?.classList.add('hidden');
        document.getElementById('llm-references-accordion')?.classList.add('hidden');
      } else {
        setLlmApiKeyForEdit(plainKey);
        if (!plainKey && hasStoredKey) {
          const input = document.getElementById('llm-api-key');
          if (input) input.placeholder = 'Key configured — leave empty to keep';
        }
      }
    }

    async function editLLM(id) {
      try {
        const res = await fetch('/api/v1/llm/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const l = await res.json();
        editingLLMId = id;
        document.getElementById('llm-id').value = id;
        fillLlmFormFromRow(l);
        const t = llmType(l);
        setLlmModalTitle(t === 'embeddings' ? 'Edit embedding model' : 'Edit LLM');
        clearLlmTestResult();
        resetLlmSaveButton();
        await Promise.all([loadLLMUsage(id), loadLLMReferences(id, t)]);
        GMModals['llmModal'].open();
      } catch (e) {}
    }

    async function duplicateLLM(id) {
      try {
        const res = await fetch('/api/v1/llm/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const l = await res.json();
        editingLLMId = null;
        document.getElementById('llm-id').value = '';
        fillLlmFormFromRow(l, { duplicate: true });
        setLlmModalTitle('Duplicate LLM');
        clearLlmTestResult();
        resetLlmSaveButton();
        document.getElementById('llm-references-accordion')?.classList.add('hidden');
        GMModals['llmModal'].open();
      } catch (e) {}
    }

    async function loadLLMUsage(llmId) {
      const acc = document.getElementById('llm-usage-accordion');
      const tbody = document.getElementById('llm-usage-tbody');
      if (!acc || !tbody) return;
      if (!llmId) {
        acc.classList.add('hidden');
        return;
      }
      acc.classList.remove('hidden');
      tbody.innerHTML = '<tr><td colspan="5" class="gm-table__empty">Loading…</td></tr>';
      try {
        const res = await fetch('/api/v1/llm/' + llmId + '/usage?limit=30', { credentials: 'include' });
        if (!res.ok) {
          tbody.innerHTML = '<tr><td colspan="5" class="gm-table__empty">Could not load usage</td></tr>';
          return;
        }
        const data = await res.json();
        const st = data.stats || {};
        document.getElementById('llm-usage-req').textContent = Number(st.total_requests || 0).toLocaleString();
        const tin = Number(st.tokens_in || 0);
        const tout = Number(st.tokens_out || 0);
        const tt = Number(st.tokens_total || tin + tout);
        document.getElementById('llm-usage-tokens').textContent =
          tt > 0 ? tt.toLocaleString() + ' (' + tin + '+' + tout + ')' : '0';
        document.getElementById('llm-usage-users').textContent = Number(st.unique_users || 0).toLocaleString();
        const rows = data.requests || [];
        if (!rows.length) {
          tbody.innerHTML = '<tr><td colspan="5" class="gm-table__empty">No requests logged for this LLM</td></tr>';
          return;
        }
        tbody.innerHTML = rows
          .map((r) => {
            const tin = r.tokens_in ?? r.tokensIn ?? 0;
            const tout = r.tokens_out ?? r.tokensOut ?? 0;
            const total = r.tokens_total ?? tin + tout;
            const tokCell =
              total > 0
                ? `${Number(total).toLocaleString()} <span class="text-[var(--text-muted)]">(${tin}+${tout})</span>`
                : '—';
            const badge = r.status === 'ok' ? 'badge-success' : 'badge-error';
            const ts = r.timestamp ? new Date(r.timestamp).toLocaleString() : '-';
            return (
              `<tr class="gm-table__tr"><td class="gm-table__td whitespace-nowrap">${escapeAttr(ts)}</td>` +
              `<td class="gm-table__td">${escapeAttr(r.user || '-')}</td>` +
              `<td class="gm-table__td tabular-nums">${tokCell}</td>` +
              `<td class="gm-table__td">${r.latency_ms != null ? r.latency_ms + ' ms' : '—'}</td>` +
              `<td class="gm-table__td"><span class="badge ${badge}">${escapeAttr(r.status)}</span></td></tr>`
            );
          })
          .join('');
      } catch (_e) {
        tbody.innerHTML = '<tr><td colspan="5" class="gm-table__empty">Error loading usage</td></tr>';
      }
    }

    async function loadLLMReferences(llmId, type) {
      const acc = document.getElementById('llm-references-accordion');
      const countEl = document.getElementById('llm-references-count');
      const hintEl = document.getElementById('llm-references-delete-hint');
      const agentsWrap = document.getElementById('llm-references-agents-wrap');
      const knowledgeWrap = document.getElementById('llm-references-knowledge-wrap');
      const agentsBody = document.getElementById('llm-references-agents-tbody');
      const knowledgeBody = document.getElementById('llm-references-knowledge-tbody');
      if (!acc || !agentsBody || !knowledgeBody) return;
      if (!llmId) {
        acc.classList.add('hidden');
        return;
      }
      acc.classList.remove('hidden');
      agentsBody.innerHTML = '<tr><td colspan="3" class="gm-table__empty">Loading…</td></tr>';
      knowledgeBody.innerHTML = '<tr><td colspan="1" class="gm-table__empty">Loading…</td></tr>';
      agentsWrap?.classList.add('hidden');
      knowledgeWrap?.classList.add('hidden');
      try {
        const res = await fetch('/api/v1/llm/' + llmId + '/references', { credentials: 'include' });
        if (!res.ok) {
          agentsBody.innerHTML = '<tr><td colspan="3" class="gm-table__empty">Could not load links</td></tr>';
          knowledgeBody.innerHTML = '<tr><td colspan="1" class="gm-table__empty">Could not load links</td></tr>';
          return;
        }
        const data = await res.json();
        const agents = Array.isArray(data.agents) ? data.agents : [];
        const knowledge = Array.isArray(data.knowledge) ? data.knowledge : [];
        const showAgents = type !== 'embeddings';
        const showKnowledge = type === 'embeddings';
        const totalShown = (showAgents ? agents.length : 0) + (showKnowledge ? knowledge.length : 0);
        if (countEl) countEl.textContent = totalShown ? `(${totalShown})` : '';
        if (hintEl) hintEl.classList.toggle('hidden', Boolean(data.can_delete ?? data.canDelete));

        if (showAgents) {
          agentsWrap?.classList.remove('hidden');
          if (!agents.length) {
            agentsBody.innerHTML = '<tr><td colspan="3" class="gm-table__empty">No agents linked</td></tr>';
          } else {
            agentsBody.innerHTML = agents
              .map((a) => {
                const badge = a.enabled ? 'badge-success' : 'badge-error';
                const label = a.enabled ? 'Active' : 'Inactive';
                const name = a.name || a.indicator || a.id;
                return (
                  `<tr class="gm-table__tr">` +
                  `<td class="gm-table__td"><a href="/agents" class="text-[var(--accent)] hover:underline">${escapeAttr(name)}</a></td>` +
                  `<td class="gm-table__td">${escapeAttr(a.agent_type || a.agentType || '—')}</td>` +
                  `<td class="gm-table__td"><span class="badge ${badge}">${label}</span></td>` +
                  `</tr>`
                );
              })
              .join('');
          }
        }

        if (showKnowledge) {
          knowledgeWrap?.classList.remove('hidden');
          if (!knowledge.length) {
            knowledgeBody.innerHTML = '<tr><td colspan="1" class="gm-table__empty">No knowledge collections linked</td></tr>';
          } else {
            knowledgeBody.innerHTML = knowledge
              .map((k) => {
                const name = k.name || k.id;
                return (
                  `<tr class="gm-table__tr">` +
                  `<td class="gm-table__td"><a href="/knowledge" class="text-[var(--accent)] hover:underline">${escapeAttr(name)}</a></td>` +
                  `</tr>`
                );
              })
              .join('');
          }
        }
      } catch (_e) {
        agentsBody.innerHTML = '<tr><td colspan="3" class="gm-table__empty">Error loading links</td></tr>';
        knowledgeBody.innerHTML = '<tr><td colspan="1" class="gm-table__empty">Error loading links</td></tr>';
      }
    }

    function promptDeleteLLM(id) {
      const l = llmsCache.find((x) => x.id === id);
      if (l && !llmCanDelete(l)) {
        window.sofiaConfirm?.({
          title: 'Cannot delete',
          message: llmDeleteBlockedMessage(l),
          infoOnly: true,
          danger: true,
        });
        return;
      }
      pendingDeleteLLMId = id;
      document.getElementById('confirmLLMMsg').textContent = 'Delete this LLM?';
      GMModals['confirmLLMModal'].open();
    }
    function closeConfirmLLM() {
      pendingDeleteLLMId = null;
      GMModals['confirmLLMModal'].close();
    }
    async function doDeleteLLM() {
      const id = pendingDeleteLLMId;
      closeConfirmLLM();
      if (!id) return;
      try {
        const res = await fetch('/api/v1/llm/' + id, { method: 'DELETE', credentials: 'include' });
        if (res.ok) {
          loadLLMs();
        } else if (res.status === 409) {
          const err = await res.json().catch(() => ({}));
          await window.sofiaConfirm?.({
            title: 'Cannot delete',
            message: err.error || 'Other entities are still using this LLM. Reassign or delete them first.',
            infoOnly: true,
            danger: true,
          });
        } else {
          const err = await res.json().catch(() => ({}));
          await window.sofiaConfirm?.({
            title: 'Delete failed',
            message: err.error || ('HTTP ' + res.status),
            infoOnly: true,
            danger: true,
          });
        }
      } catch (e) {}
    }

    async function toggleLLM(id, enabled) {
      try {
        await fetch('/api/v1/llm/' + id + '/enabled', {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled }),
          credentials: 'include'
        });
        loadLLMs();
      } catch (e) {}
    }

    document.getElementById('llm-test-connection-btn')?.addEventListener('click', () => {
      void runLlmTestConnection();
    });

    document.getElementById('llmForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const modelName = document.getElementById('llm-model-name').value.trim();
      if (!modelName) {
        await window.sofiaConfirm?.({
          title: 'Missing field',
          message: 'Model Name is required (provider model id, e.g. gpt-4o-mini).',
          infoOnly: true,
          danger: true,
        });
        return;
      }
      const apiKeyInput = document.getElementById('llm-api-key').value.trim();
      let apiKey = '';
      if (llmApiKeyVisible || !llmApiKeyPlain) {
        apiKey = apiKeyInput;
      } else if (apiKeyInput && apiKeyInput !== maskApiKey(llmApiKeyPlain)) {
        apiKey = apiKeyInput;
      }
      if (!editingLLMId && !apiKey) {
        await window.sofiaConfirm?.({
          title: 'Missing field',
          message: 'API Key is required (stored in Gratia DB and synced to Bifrost).',
          infoOnly: true,
          danger: true,
        });
        return;
      }
      const body = {
        name: document.getElementById('llm-name').value.trim(),
        type: document.getElementById('llm-type').value,
        provider: document.getElementById('llm-provider').value,
        model_name: modelName,
        base_url: document.getElementById('llm-base-url').value,
        enabled: document.getElementById('llm-enabled').checked,
        max_input_tokens: parseInt(document.getElementById('llm-max-input').value) || 0,
        max_output_tokens: parseInt(document.getElementById('llm-max-output').value) || 0,
        temperature: parseFloat(document.getElementById('llm-temp').value) || 0,
      };
      if (window.GMTokenQuota) body.token_quota = GMTokenQuota.read('llm-tq');
      if (apiKey) body.api_key = apiKey;
      const url = editingLLMId ? '/api/v1/llm/' + editingLLMId : '/api/v1/llm';
      const method = editingLLMId ? 'PUT' : 'POST';
      const saveBtn = document.getElementById('llm-save-btn');
      const cancelBtn = document.getElementById('llm-cancel-btn');
      const prevSaveLabel = saveBtn?.textContent;
      if (saveBtn) {
        saveBtn.disabled = true;
        saveBtn.textContent = llmSaveLoadingLabel();
        saveBtn.setAttribute('aria-busy', 'true');
      }
      if (cancelBtn) cancelBtn.disabled = true;
      try {
        const res = await fetch(url, {
          method,
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include'
        });
        if (res.ok) {
          const saved = await res.json();
          const wasCreate = !editingLLMId;
          GMModals['llmModal'].close();
          await loadLLMs();
          if (wasCreate && saved.enabled !== false && llmType(saved) === 'llm') {
            const model = saved.name || saved.id;
            pendingTestLlm = { model, name: saved.name || '' };
            document.getElementById('test-llm-msg').textContent =
              'LLM "' + (saved.name || model) + '" was created. Open the Playground to send a test message with model "' + model + '".';
            GMModals['testLlmPromptModal'].open();
          }
        } else {
          const err = await res.json().catch(() => ({}));
          const msg = err.error || ('HTTP ' + res.status);
          if (res.status === 409) {
            await window.sofiaConfirm?.({
              title: 'Duplicate name',
              message:
                msg +
                ' If you already created this model, use Edit (pencil) on the row in the table instead of creating a new one.',
              infoOnly: true,
              danger: true,
            });
          } else {
            await window.sofiaConfirm?.({
              title: editingLLMId ? 'Update failed' : 'Create failed',
              message: msg,
              infoOnly: true,
              danger: true,
            });
          }
        }
      } catch (e) {
        await window.sofiaConfirm?.({
          title: 'Connection error',
          message: String(e?.message || e || 'Network unavailable'),
          infoOnly: true,
          danger: true,
        });
      } finally {
        if (saveBtn) {
          saveBtn.disabled = false;
          saveBtn.textContent = prevSaveLabel || llmSaveDefaultLabel();
          saveBtn.removeAttribute('aria-busy');
        }
        if (cancelBtn) cancelBtn.disabled = false;
      }
    });

    function goTestCreatedLlm() {
      GMModals['testLlmPromptModal'].close();
      if (!pendingTestLlm) return;
      openPlaygroundForModel(pendingTestLlm.model);
      pendingTestLlm = null;
    }

    function testLLM(id) {
      const l = llmsCache.find((x) => x.id === id);
      if (!l || !l.enabled) return;
      openPlaygroundForModel(playgroundModelId(l));
    }

    async function openPlaygroundForModel(modelId) {
      if (!modelId) {
        await window.sofiaConfirm?.({
          title: 'Cannot test',
          message: 'No model name configured for this LLM.',
          infoOnly: true,
          danger: true,
        });
        return;
      }
      switchTab('playground');
      loadPlaygroundModels(modelId);
      pgClear();
      setTimeout(() => document.getElementById('pg-input')?.focus(), 150);
    }

    async function loadProviders() {
      try {
        const [pRes, kRes] = await Promise.all([
          fetch('/v1/providers', { credentials: 'include' }),
          fetch('/v1/providers/keys', { credentials: 'include' })
        ]);
        const pdata = pRes.ok ? await pRes.json() : [];
        const kdata = kRes.ok ? await kRes.json() : [];
        const providers = Array.isArray(pdata) ? pdata : (pdata && (pdata.providers || pdata.items)) || [];
        const keys = Array.isArray(kdata) ? kdata : (kdata && (kdata.keys || kdata.items)) || [];

        const sel = document.getElementById('bk-provider');
        sel.innerHTML = '<option value="">Select provider...</option>' +
          providers.map(p => `<option value="${p.provider || p.name}">${p.provider || p.name}</option>`).join('');

        const tbody = document.getElementById('providers-list');
        tbody.innerHTML = providers.map(p => {
          const pk = keys.filter(k => k.provider === (p.provider || p.name));
          return `
            <tr class="gm-table__tr">
              <td class="gm-table__td font-medium">${p.provider || p.name}</td>
              <td class="gm-table__td"><span class="badge badge-info">${p.kind || '-'}</span></td>
              <td class="gm-table__td text-xs text-[var(--text-muted)]">${(p.models || []).length} models &#x00B7; ${pk.length} keys</td>
              <td class="gm-table__td"><span class="badge ${p.enabled !== false ? 'badge-success' : 'badge-error'}">${p.enabled !== false ? 'Active' : 'Inactive'}</span></td>
              <td class="gm-table__td text-right">
                <button onclick="deleteProvider('${p.provider || p.name}')" class="btn-sm btn-danger" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x1F5D1;</button>
              </td>
            </tr>
          `;
        }).join('');
      } catch (e) {}
    }

    async function deleteProvider(name) {
      if (!confirm('Delete provider ' + name + '?')) return;
      try {
        await fetch('/v1/providers/' + name, { method: 'DELETE', credentials: 'include' });
        loadProviders();
      } catch (e) {}
    }

    document.getElementById('providerForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const name = document.getElementById('bp-name').value;
      try {
        const res = await fetch('/v1/providers', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ provider: name }),
          credentials: 'include'
        });
        if (res.ok) {
          GMModals['providerModal'].close();
          document.getElementById('providerForm').reset();
          loadProviders();
        }
      } catch (e) {}
    });

    document.getElementById('keyForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const provider = document.getElementById('bk-provider').value;
      const models = document.getElementById('bk-models').value.split(',').map(s => s.trim());
      const body = {
        id: crypto.randomUUID(),
        name: document.getElementById('bk-key-name').value,
        value: { value: document.getElementById('bk-key-value').value, env_var: '', from_env: false },
        models: models,
        enabled: true
      };
      try {
        const res = await fetch('/v1/providers/' + provider + '/keys', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include'
        });
        if (res.ok) {
          GMModals['keyModal'].close();
          document.getElementById('keyForm').reset();
          loadProviders();
        }
      } catch (e) {}
    });

    async function loadPlaygroundModels(preselect) {
      const sel = document.getElementById('pg-model');
      const seen = new Set();
      const opts = [];

      for (const l of llmsCache.filter((x) => x.enabled && llmType(x) === 'llm')) {
        const id = playgroundModelId(l);
        if (!id || seen.has(id)) continue;
        seen.add(id);
        const providerModel = llmModelName(l);
        opts.push({ id, label: l.name + ' (' + l.provider + '/' + providerModel + ')' });
      }

      try {
        const res = await fetch('/v1/models', { credentials: 'include' });
        if (res.ok) {
          const data = await res.json();
          for (const m of data.data || []) {
            if (m.id && !seen.has(m.id)) {
              seen.add(m.id);
              opts.push({ id: m.id, label: m.id });
            }
          }
        }
      } catch (e) {}

      opts.sort((a, b) => a.label.localeCompare(b.label));
      sel.innerHTML =
        '<option value="">Select a model...</option>' +
        opts.map((o) => `<option value="${escapeAttr(o.id)}">${escapeAttr(o.label)}</option>`).join('');
      if (preselect) {
        sel.value = preselect;
        if (sel.value !== preselect) {
          const opt = document.createElement('option');
          opt.value = preselect;
          opt.textContent = preselect + ' (new)';
          sel.appendChild(opt);
          sel.value = preselect;
        }
      }
    }

    function pgClear() {
      document.getElementById('pg-messages').innerHTML = '<div class="text-center text-[var(--text-muted)] py-8 text-sm">Chat cleared. Select a model and type your message.</div>';
    }

    function pgExtractOutputText(output) {
      let text = '';
      for (const item of output || []) {
        if (item.type !== 'message') continue;
        for (const c of item.content || []) {
          if (c.type === 'output_text' && c.text) text += c.text;
        }
      }
      return text;
    }

    function pgExtractResponsesStreamDelta(evt) {
      if (!evt || typeof evt !== 'object') return '';
      if (evt.type === 'response.output_text.delta' && evt.delta) return evt.delta;
      if (evt.type === 'response.completed' && evt.response) {
        return pgExtractOutputText(evt.response.output);
      }
      return '';
    }

    async function pgSend() {
      const input = document.getElementById('pg-input');
      const model = document.getElementById('pg-model').value;
      const text = input.value.trim();
      if (!text || !model) return;

      const system = document.getElementById('pg-system').value.trim();
      const stream = document.getElementById('pg-stream').checked;

      const area = document.getElementById('pg-messages');
      if (area.querySelector('.text-center')) area.innerHTML = '';

      area.insertAdjacentHTML('beforeend', renderPGMsg('user', text));
      area.scrollTop = area.scrollHeight;
      input.value = '';

      const payload = { model, input: text, stream };
      if (system) payload.instructions = system;

      const loadingId = 'pg-loading-' + Date.now();
      area.insertAdjacentHTML('beforeend', `<div class="flex justify-start" id="${loadingId}"><div class="px-3 py-2 rounded-lg text-sm bg-[var(--surface)] border border-[var(--border)]"><span class="animate-pulse">&#x258C;</span> Thinking...</div></div>`);
      area.scrollTop = area.scrollHeight;

      try {
        const res = await fetch('/v1/responses', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
          credentials: 'include'
        });

        document.getElementById(loadingId)?.remove();

        if (!res.ok) {
          let errText = 'Error: ' + res.status;
          try {
            const errBody = await res.json();
            const msg = errBody?.error?.message || errBody?.error;
            if (typeof msg === 'string') errText = msg;
          } catch (_e) {}
          area.insertAdjacentHTML('beforeend', renderPGMsg('assistant', errText));
          area.scrollTop = area.scrollHeight;
          return;
        }

        if (stream) {
          const reader = res.body.getReader();
          const decoder = new TextDecoder();
          let buffer = '';
          let msgDiv = null;
          let streamText = '';

          while (true) {
            const { done, value } = await reader.read();
            if (done) break;
            buffer += decoder.decode(value, { stream: true });
            const lines = buffer.split('\n');
            buffer = lines.pop();
            for (const line of lines) {
              if (!line.startsWith('data: ')) continue;
              const data = line.slice(6);
              if (data === '[DONE]') continue;
              try {
                const chunk = JSON.parse(data);
                const piece = pgExtractResponsesStreamDelta(chunk);
                if (!piece) continue;
                if (!msgDiv) {
                  area.insertAdjacentHTML('beforeend', `<div class="flex justify-start" id="pg-stream-msg"><div class="px-3 py-2 rounded-lg text-sm bg-[var(--surface)] border border-[var(--border)]" style="white-space:pre-wrap;"></div></div>`);
                  msgDiv = area.lastElementChild.querySelector('div');
                }
                if (chunk.type === 'response.completed') {
                  streamText = piece;
                  msgDiv.textContent = streamText;
                } else {
                  streamText += piece;
                  msgDiv.textContent = streamText;
                }
                area.scrollTop = area.scrollHeight;
              } catch (e) {}
            }
          }
          if (!msgDiv) {
            area.insertAdjacentHTML('beforeend', renderPGMsg('assistant', '(no response)'));
            area.scrollTop = area.scrollHeight;
          }
        } else {
          const data = await res.json();
          const content = pgExtractOutputText(data.output) || '(no response)';
          area.insertAdjacentHTML('beforeend', renderPGMsg('assistant', content));
          area.scrollTop = area.scrollHeight;
        }
      } catch (e) {
        document.getElementById(loadingId)?.remove();
        area.insertAdjacentHTML('beforeend', renderPGMsg('assistant', 'Connection error'));
        area.scrollTop = area.scrollHeight;
      }
    }

    function renderPGMsg(role, content) {
      const isUser = role === 'user';
      return `<div class="flex ${isUser ? 'justify-end' : 'justify-start'}"><div class="max-w-[80%] px-3 py-2 rounded-lg text-sm ${isUser ? 'bg-[var(--accent)] text-white' : 'bg-[var(--surface)] border border-[var(--border)]'}" style="white-space:pre-wrap;">${escapeHtml(content)}</div></div>`;
    }

    document.getElementById('pg-input').addEventListener('keydown', function(e) {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        pgSend();
      }
    });

    loadLLMs();
