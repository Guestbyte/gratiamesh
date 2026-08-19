    let knowledgeCache = [];
    let toolsCache = [];
    let pendingDeleteId = null;

    async function loadToolsList() {
      try {
        const res = await fetch('/api/v1/tools', { credentials: 'include' });
        toolsCache = res.ok ? await res.json() : [];
        if (!Array.isArray(toolsCache)) toolsCache = [];
      } catch (_e) {
        toolsCache = [];
      }
    }

    function renderToolCheckboxes(containerId, selectedIds) {
      const box = document.getElementById(containerId);
      if (!box) return;
      const sel = new Set((selectedIds || []).map(String));
      if (!toolsCache.length) {
        box.innerHTML = '<p class="text-[var(--text-muted)] text-xs">No tools registered. Create one under Tools.</p>';
        return;
      }
      box.innerHTML = toolsCache
        .map((t) => {
          const checked = sel.has(String(t.id)) ? 'checked' : '';
          const kind = t.toolType || t.tool_type || 'custom';
          const disabled = t.enabled === false ? ' disabled' : '';
          return `<label class="flex items-center gap-2"><input type="checkbox" value="${t.id}" ${checked}${disabled} /> ${escapeHtml(t.name)} <span class="text-[var(--text-muted)] text-xs">(${escapeHtml(kind)})</span></label>`;
        })
        .join('');
    }

    function readToolIds(containerId) {
      const box = document.getElementById(containerId);
      if (!box) return [];
      return [...box.querySelectorAll('input[type=checkbox]:checked')].map((el) => el.value);
    }

    async function loadAgentToolIds(agentId) {
      try {
        const res = await fetch('/api/v1/agents/' + agentId + '/tools', { credentials: 'include' });
        if (!res.ok) return [];
        const tools = await res.json();
        return Array.isArray(tools) ? tools.map((t) => t.id) : [];
      } catch (_e) {
        return [];
      }
    }

    async function saveAgentTools(agentId, toolIds) {
      await fetch('/api/v1/agents/' + agentId + '/tools', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tool_ids: toolIds || [] }),
        credentials: 'include',
      });
    }

    async function loadKnowledgeList() {
      try {
        const res = await fetch('/api/v1/knowledge', { credentials: 'include' });
        knowledgeCache = res.ok ? await res.json() : [];
      } catch (_e) {
        knowledgeCache = [];
      }
    }

    function renderKnowledgeCheckboxes(containerId, selectedIds) {
      const box = document.getElementById(containerId);
      if (!box) return;
      const sel = new Set((selectedIds || []).map(String));
      if (!knowledgeCache.length) {
        box.innerHTML = '<p class="text-[var(--text-muted)] text-xs">No knowledge collections. Create one under Knowledge.</p>';
        return;
      }
      box.innerHTML = knowledgeCache
        .map((k) => {
          const checked = sel.has(String(k.id)) ? 'checked' : '';
          const st = k.status === 'ready' ? '' : ' (not ready)';
          return `<label class="flex items-center gap-2"><input type="checkbox" value="${k.id}" ${checked} /> ${escapeHtml(k.name)}${st}</label>`;
        })
        .join('');
    }

    function readKnowledgeIds(containerId) {
      const box = document.getElementById(containerId);
      if (!box) return [];
      return [...box.querySelectorAll('input[type=checkbox]:checked')].map((el) => el.value);
    }

    function fillRunBudgetFields(prefix, budget) {
      const b = budget || {};
      const tok = document.getElementById(prefix + '_max_tokens_per_run');
      const llm = document.getElementById(prefix + '_max_llm_calls');
      const tools = document.getElementById(prefix + '_max_tool_rounds');
      if (tok) tok.value = b.max_tokens_per_run || b.maxTokensPerRun || '';
      if (llm) llm.value = b.max_llm_calls || b.maxLlmCalls || '';
      if (tools) {
        const v = b.max_tool_rounds ?? b.maxToolRounds;
        tools.value = v == null || v === '' ? '' : String(v);
      }
    }

    function readRunBudgetFields(prefix) {
      const tok = parseInt(document.getElementById(prefix + '_max_tokens_per_run')?.value || '', 10);
      const llm = parseInt(document.getElementById(prefix + '_max_llm_calls')?.value || '', 10);
      const toolsRaw = document.getElementById(prefix + '_max_tool_rounds')?.value;
      const out = {};
      if (Number.isFinite(tok) && tok > 0) out.max_tokens_per_run = tok;
      if (Number.isFinite(llm) && llm > 0) out.max_llm_calls = llm;
      if (toolsRaw !== undefined && toolsRaw !== null && String(toolsRaw).trim() !== '') {
        const tools = parseInt(toolsRaw, 10);
        if (Number.isFinite(tools) && tools >= 0) out.max_tool_rounds = tools;
      }
      return Object.keys(out).length ? out : null;
    }

    async function loadLLMs() {
      try {
        const res = await fetch('/api/v1/llm', { credentials: 'include' });
        if (!res.ok) return;
        llmsCache = await res.json();
      } catch (e) { llmsCache = []; }
    }

    function fillLLMSelect(selId, selectedId) {
      const sel = document.getElementById(selId);
      if (!sel) return;
      sel.innerHTML = '<option value="">No LLM assigned</option>';
      for (const llm of llmsCache) {
        const opt = document.createElement('option');
        opt.value = llm.id;
        opt.textContent = `${llm.name} (${llm.provider} / ${llm.model_name})`;
        if (llm.id === selectedId) opt.selected = true;
        sel.appendChild(opt);
      }
    }

    function llmName(id) {
      const llm = llmsCache.find(l => l.id === id);
      return llm ? `${llm.name}` : '\u2014';
    }

    function agentTextField(v) {
      if (v == null) return '';
      if (typeof v === 'string') return v;
      if (v.String != null) return v.Valid === false ? '' : String(v.String);
      return '';
    }

    function agentTemperatureValue(v) {
      if (v == null) return null;
      if (typeof v === 'number') return v;
      if (v.Valid) return v.Float64;
      return null;
    }

    function agentTemperatureLabel(v) {
      const t = agentTemperatureValue(v);
      return t == null ? 'LLM' : t.toFixed(2);
    }

    function parseAgentTemperatureInput(id) {
      const raw = document.getElementById(id)?.value?.trim();
      if (!raw) return null;
      const n = parseFloat(raw);
      if (Number.isNaN(n)) return null;
      return Math.min(2, Math.max(0, n));
    }

    function truncate(s, n) {
      if (!s) return '\u2014';
      return s.length > n ? s.slice(0, n) + '\u2026' : s;
    }

    

    function setCreateAgentModalTitle(title) {
      const el = document.querySelector('#createAgentModal .gm-modal__title');
      if (el) el.textContent = title;
    }

    function normalizeAgentType(t) {
      const v = String(t || '').trim();
      if (!v || v === 'simple_chat' || v === 'rag' || v === 'agent') return 'leaf';
      return v;
    }

    function orchestrationModeNeedsPicker(mode) {
      return mode === 'supervisor' || mode === 'chain';
    }

    function parseOrchestrationConfig(raw) {
      if (!raw) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      if (typeof raw === 'string') {
        try {
          return JSON.parse(atob(raw));
        } catch {
          try {
            return JSON.parse(raw);
          } catch {
            return {};
          }
        }
      }
      return {};
    }

    function readCheckedOrchestrationIds(prefix) {
      const box = document.getElementById(`${prefix}-orchestration-agents`);
      if (!box) return [];
      return [...box.querySelectorAll('input[type=checkbox]:checked')].map((el) => el.value);
    }

    function syncOrchestrationPanels(prefix) {
      const mode = normalizeAgentType(document.getElementById(prefix === 'create' ? 'agent_type' : 'edit_agent_type')?.value);
      const wrap = document.getElementById(`${prefix}-orchestration-wrap`);
      const label = document.getElementById(`${prefix}-orchestration-label`);
      const hint = document.getElementById(`${prefix}-orchestration-hint`);
      if (!wrap) return;
      if (!orchestrationModeNeedsPicker(mode)) {
        wrap.classList.add('hidden');
        return;
      }
      wrap.classList.remove('hidden');
      if (mode === 'chain') {
        if (label) label.textContent = 'Pipeline steps (top to bottom)';
        if (hint) hint.textContent = 'Each step runs in order; later steps see prior outputs in context.';
      } else {
        if (label) label.textContent = 'Sub-agents';
        if (hint) hint.textContent = 'Supervisors delegate only to selected agents.';
      }
      const excludeId = prefix === 'edit' ? document.getElementById('edit_id')?.value : null;
      renderOrchestrationAgents(`${prefix}-orchestration-agents`, readCheckedOrchestrationIds(prefix), excludeId || null);
    }

    function renderOrchestrationAgents(containerId, selectedIds, excludeId) {
      const box = document.getElementById(containerId);
      if (!box) return;
      const sel = new Set((selectedIds || []).map(String));
      const candidates = agentsCache.filter((a) => String(a.id) !== String(excludeId));
      if (!candidates.length) {
        box.innerHTML = '<p class="text-[var(--text-muted)] text-xs">Create other agents first, then link them here.</p>';
        return;
      }
      box.innerHTML = candidates
        .map((a) => {
          const checked = sel.has(String(a.id)) ? 'checked' : '';
          return `<label class="flex items-center gap-2"><input type="checkbox" value="${a.id}" ${checked} /> ${escapeHtml(a.name)} <span class="text-[var(--text-muted)] text-xs">(${escapeHtml(a.indicator || a.id)})</span></label>`;
        })
        .join('');
    }

    function readOrchestrationConfig(prefix, mode) {
      const box = document.getElementById(`${prefix}-orchestration-agents`);
      if (!box || !orchestrationModeNeedsPicker(mode)) return undefined;
      const ids = [...box.querySelectorAll('input[type=checkbox]:checked')].map((el) => el.value);
      if (!ids.length) return { children: [], steps: [] };
      if (mode === 'chain') return { steps: ids };
      return { children: ids };
    }

    function orchestrationSelectedIds(cfg, mode) {
      if (!cfg) return [];
      if (mode === 'chain') return cfg.steps || cfg.Steps || [];
      return cfg.children || cfg.Children || [];
    }

    function uniqueDuplicateAgentName(base) {
      const raw = String(base || '').trim() || 'Agent';
      const existing = new Set(agentsCache.map((a) => String(a.name || '')));
      let candidate = `${raw} (copy)`;
      let n = 2;
      while (existing.has(candidate)) {
        candidate = `${raw} (copy ${n})`;
        n += 1;
      }
      return candidate;
    }

    let agentsCache = [];

    function filterAgents(list) {
      const q = GMListFilters.readSearch('agents-search');
      const type = GMListFilters.readSelect('agents-type');
      const status = GMListFilters.readSelect('agents-status');
      const llm = GMListFilters.readSelect('agents-llm');
      const knowledge = GMListFilters.readSelect('agents-knowledge');
      return list.filter((a) => {
        if (type && normalizeAgentType(a.agentType) !== normalizeAgentType(type) && a.agentType !== type) return false;
        if (status === 'enabled' && !a.enabled) return false;
        if (status === 'disabled' && a.enabled) return false;
        if (llm && a.llmId !== llm) return false;
        const hasKnowledge = (a.knowledgeIds || a.knowledge_ids || []).length > 0;
        if (knowledge === 'has' && !hasKnowledge) return false;
        if (knowledge === 'none' && hasKnowledge) return false;
        return GMListFilters.matchesFields(a, q, ['name', 'agentType', 'descriptionText']);
      });
    }

    function renderAgents(agents) {
        document.getElementById('agents-loading').style.display = 'none';
        const tbody = document.getElementById('agents-list');
        const empty = document.getElementById('agents-empty');
        if (!agents || agents.length === 0) {
          tbody.innerHTML = '';
          empty.classList.remove('hidden');
          document.getElementById('agents-table').style.display = 'none';
          return;
        }
        empty.classList.add('hidden');
        document.getElementById('agents-table').style.display = 'table';
        tbody.innerHTML = agents.map(a => `
          <tr class="gm-table__tr">
            <td class="gm-table__td font-medium">${a.name}</td>
            <td class="gm-table__td text-sm text-[var(--text-muted)]" title="${escapeHtml(a.descriptionText || '')}">${escapeHtml(truncate(a.descriptionText, 48))}</td>
            <td class="gm-table__td"><span class="badge badge-info">${normalizeAgentType(a.agentType)}</span></td>
            <td class="gm-table__td">${a.llmId ? llmName(a.llmId) : '\u2014'}</td>
            <td class="gm-table__td tabular-nums text-sm">${agentTemperatureLabel(a.temperature)}</td>
            <td class="gm-table__td">
              <span class="badge ${a.enabled ? 'badge-success' : 'badge-error'}">${a.enabled ? 'Active' : 'Inactive'}</span>
            </td>
            <td class="gm-table__td text-right">
              <a href="/playground/?agent=${encodeURIComponent(a.id)}" class="btn-sm btn-primary" style="padding:0.25rem 0.5rem;font-size:0.75rem;" title="Open in PlayGround">PlayGround</a>
              <button type="button" onclick="openEdit('${a.id}')" class="btn-sm btn-ghost ml-1" title="Edit" aria-label="Edit" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x270E;</button>
              <button type="button" onclick="duplicateAgent('${a.id}')" class="btn-sm btn-ghost ml-1" title="Duplicate" aria-label="Duplicate" data-testid="agents-duplicate" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x29C9;</button>
              <button type="button" onclick="promptDelete('${a.id}')" class="btn-sm btn-danger ml-1" title="Delete" aria-label="Delete" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x1F5D1;</button>
            </td>
          </tr>
        `).join('');
    }

    async function loadAgents() {
      try {
        const res = await fetch('/api/v1/agents', { credentials: 'include' });
        if (!res.ok) return;
        const raw = await res.json();
        agentsCache = (Array.isArray(raw) ? raw : []).map((a) => ({
          ...a,
          descriptionText: agentTextField(a.description),
        }));
        renderAgents(filterAgents(agentsCache));
      } catch (e) {}
    }

    GMListFilters.wire({
      searchId: 'agents-search',
      filterIds: ['agents-type', 'agents-status', 'agents-llm', 'agents-knowledge'],
      onFilter: () => renderAgents(filterAgents(agentsCache)),
    });

    function promptDelete(id) {
      pendingDeleteId = id;
      document.getElementById('confirmAgentMsg').textContent = 'Delete this agent?';
      GMModals['confirmAgentModal'].open();
    }
    function closeConfirmAgent() {
      pendingDeleteId = null;
      GMModals['confirmAgentModal'].close();
    }
    async function doDeleteAgent() {
      const id = pendingDeleteId;
      closeConfirmAgent();
      if (!id) return;
      try {
        const res = await fetch('/api/v1/agents/' + id, { method: 'DELETE', credentials: 'include' });
        if (res.ok) loadAgents();
        else if (res.status === 409) alert('Cannot delete: agents are using this LLM');
      } catch (e) {}
    }

    async function openEdit(id) {
      await loadLLMs();
      await loadKnowledgeList();
      await loadToolsList();
      try {
        const res = await fetch('/api/v1/agents/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const a = await res.json();
        document.getElementById('edit_id').value = a.id;
        document.getElementById('edit_name').value = a.name;
        const mode = normalizeAgentType(a.agentType);
        document.getElementById('edit_agent_type').value = mode;
        fillLLMSelect('edit_llm_id', a.llmId);
        document.getElementById('edit_description').value = agentTextField(a.description);
        document.getElementById('edit_system_prompt').value = agentTextField(a.systemPrompt);
        const t = agentTemperatureValue(a.temperature);
        document.getElementById('edit_temperature').value = t == null ? '' : String(t);
        document.getElementById('edit_enabled').checked = a.enabled;
        const kid = a.knowledgeIds || a.knowledge_ids || [];
        renderKnowledgeCheckboxes('edit-knowledge-ids', kid);
        const toolIds = await loadAgentToolIds(a.id);
        renderToolCheckboxes('edit-tool-ids', toolIds);
        const orch = parseOrchestrationConfig(a.orchestrationConfig || a.orchestration_config);
        renderOrchestrationAgents('edit-orchestration-agents', orchestrationSelectedIds(orch, mode), a.id);
        syncOrchestrationPanels('edit');
        const mount = document.getElementById('edit-agent-token-quota-mount');
        if (mount && window.GMTokenQuota && !mount.dataset.mounted) {
          mount.innerHTML = GMTokenQuota.fieldsetHTML('edit-agent-tq', 'Token quota', true);
          mount.dataset.mounted = '1';
          GMTokenQuota.bind('edit-agent-tq');
        }
        if (window.GMTokenQuota) {
          GMTokenQuota.fill('edit-agent-tq', a.tokenQuota || a.token_quota || null);
          GMTokenQuota.mountStatus('edit-agent-tq-status', { agent_id: a.id, only: 'agent' });
        }
        fillRunBudgetFields('edit', a.runBudget || a.run_budget || null);
        document.getElementById('edit_require_rag_citation').checked = !!(a.requireRagCitation || a.require_rag_citation);
        GMModals['editAgentModal'].open();
      } catch (e) {}
    }

    async function openCreate() {
      await loadLLMs();
      await loadKnowledgeList();
      await loadToolsList();
      document.getElementById('createForm').reset();
      setCreateAgentModalTitle('Create Agent');
      fillLLMSelect('llm_id', '');
      renderKnowledgeCheckboxes('create-knowledge-ids', []);
      renderToolCheckboxes('create-tool-ids', []);
      renderOrchestrationAgents('create-orchestration-agents', [], null);
      syncOrchestrationPanels('create');
      const mount = document.getElementById('create-agent-token-quota-mount');
      if (mount && window.GMTokenQuota && !mount.dataset.mounted) {
        mount.innerHTML = GMTokenQuota.fieldsetHTML('create-agent-tq', 'Token quota', true);
        mount.dataset.mounted = '1';
        GMTokenQuota.bind('create-agent-tq');
      }
      if (window.GMTokenQuota) {
        GMTokenQuota.fill('create-agent-tq', null);
      }
      fillRunBudgetFields('create', null);
      document.getElementById('create_require_rag_citation').checked = false;
      GMModals['createAgentModal'].open();
    }

    async function duplicateAgent(id) {
      await loadLLMs();
      await loadKnowledgeList();
      await loadToolsList();
      try {
        const res = await fetch('/api/v1/agents/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const a = await res.json();
        document.getElementById('createForm').reset();
        setCreateAgentModalTitle('Duplicate Agent');
        document.getElementById('name').value = uniqueDuplicateAgentName(a.name);
        document.getElementById('agent_type').value = normalizeAgentType(a.agentType);
        fillLLMSelect('llm_id', a.llmId || '');
        document.getElementById('description').value = agentTextField(a.description);
        document.getElementById('system_prompt').value = agentTextField(a.systemPrompt);
        const t = agentTemperatureValue(a.temperature);
        document.getElementById('temperature').value = t == null ? '' : String(t);
        const kid = a.knowledgeIds || a.knowledge_ids || [];
        renderKnowledgeCheckboxes('create-knowledge-ids', kid);
        const toolIds = await loadAgentToolIds(a.id);
        renderToolCheckboxes('create-tool-ids', toolIds);
        const mode = normalizeAgentType(a.agentType);
        const orch = parseOrchestrationConfig(a.orchestrationConfig || a.orchestration_config);
        renderOrchestrationAgents('create-orchestration-agents', orchestrationSelectedIds(orch, mode), null);
        syncOrchestrationPanels('create');
        GMModals['createAgentModal'].open();
      } catch (e) {}
    }

    document.getElementById('createForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const llmVal = document.getElementById('llm_id').value;
      const mode = normalizeAgentType(document.getElementById('agent_type').value);
      const body = {
        name: document.getElementById('name').value.trim(),
        agent_type: mode,
        description: document.getElementById('description').value.trim(),
        system_prompt: document.getElementById('system_prompt').value,
        enabled: true,
        chat_memory_limit: 20,
      };
      const orchCfg = readOrchestrationConfig('create', mode);
      if (orchCfg) body.orchestration_config = orchCfg;
      const temp = parseAgentTemperatureInput('temperature');
      if (temp !== null) body.temperature = temp;
      if (llmVal) body.llm_id = llmVal;
      const kids = readKnowledgeIds('create-knowledge-ids');
      if (kids.length) body.knowledge_ids = kids;
      if (window.GMTokenQuota) body.token_quota = GMTokenQuota.read('create-agent-tq');
      body.run_budget = readRunBudgetFields('create');
      body.require_rag_citation = document.getElementById('create_require_rag_citation').checked;
      try {
        const res = await fetch('/api/v1/agents', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          const created = await res.json().catch(() => ({}));
          if (created.id) {
            await saveAgentTools(created.id, readToolIds('create-tool-ids'));
          }
          GMModals['createAgentModal'].close();
          document.getElementById('createForm').reset();
          setCreateAgentModalTitle('Create Agent');
          loadAgents();
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error creating agent: ' + (err.error || res.status));
        }
      } catch (e) {
        alert('Connection error');
      }
    });

    document.getElementById('editForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const id = document.getElementById('edit_id').value;
      const editLlm = document.getElementById('edit_llm_id').value;
      const editMode = normalizeAgentType(document.getElementById('edit_agent_type').value);
      const body = {
        name: document.getElementById('edit_name').value,
        agent_type: editMode,
        description: document.getElementById('edit_description').value.trim(),
        system_prompt: document.getElementById('edit_system_prompt').value,
        enabled: document.getElementById('edit_enabled').checked,
        chat_memory_limit: 20,
        temperature: parseAgentTemperatureInput('edit_temperature'),
      };
      body.orchestration_config = orchestrationModeNeedsPicker(editMode)
        ? readOrchestrationConfig('edit', editMode)
        : { children: [], steps: [] };
      if (editLlm) body.llm_id = editLlm;
      body.knowledge_ids = readKnowledgeIds('edit-knowledge-ids');
      if (window.GMTokenQuota) body.token_quota = GMTokenQuota.read('edit-agent-tq');
      body.run_budget = readRunBudgetFields('edit');
      body.require_rag_citation = document.getElementById('edit_require_rag_citation').checked;
      try {
        const res = await fetch('/api/v1/agents/' + id, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          await saveAgentTools(id, readToolIds('edit-tool-ids'));
          GMModals['editAgentModal'].close();
          loadAgents();
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error saving: ' + (err.error || res.status));
        }
      } catch (e) {}
    });

    function fillAgentLLMFilter() {
      const sel = document.getElementById('agents-llm');
      if (!sel) return;
      sel.innerHTML = '<option value="">All LLMs</option>';
      for (const llm of llmsCache) {
        const opt = document.createElement('option');
        opt.value = llm.id;
        opt.textContent = llm.name;
        sel.appendChild(opt);
      }
    }

    document.getElementById('agent_type')?.addEventListener('change', () => syncOrchestrationPanels('create'));
    document.getElementById('edit_agent_type')?.addEventListener('change', () => syncOrchestrationPanels('edit'));

    async function initAgents() {
      await loadLLMs();
      fillAgentLLMFilter();
      loadAgents();
    }

    initAgents();
