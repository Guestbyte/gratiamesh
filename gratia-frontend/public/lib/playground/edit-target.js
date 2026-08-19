/**
 * PlayGround in-page edit for the active session target (agent or LLM).
 * Uses the same dialog IDs/fields as Agents / LLMs list pages.
 */
(function () {
  'use strict';

  let llmsCache = [];
  let agentsCache = [];
  let knowledgeCache = [];
  let toolsCache = [];
  let editingLLMId = null;

  function escapeHtml(s) {
    if (!s) return '';
    const d = document.createElement('div');
    d.textContent = s;
    return d.innerHTML;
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

  function parseAgentTemperatureInput(id) {
    const raw = document.getElementById(id)?.value?.trim();
    if (!raw) return null;
    const n = parseFloat(raw);
    if (Number.isNaN(n)) return null;
    return Math.min(2, Math.max(0, n));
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

  function orchestrationSelectedIds(orch, mode) {
    if (mode === 'chain') return orch.steps || [];
    return orch.children || [];
  }

  function syncOrchestrationPanels(prefix) {
    const typeEl = document.getElementById(prefix === 'edit' ? 'edit_agent_type' : 'agent_type');
    const wrap = document.getElementById(prefix === 'edit' ? 'edit-orchestration-wrap' : 'create-orchestration-wrap');
    if (!typeEl || !wrap) return;
    const mode = normalizeAgentType(typeEl.value);
    wrap.classList.toggle('hidden', !orchestrationModeNeedsPicker(mode));
  }

  function renderOrchestrationAgents(containerId, selectedIds, excludeId) {
    const box = document.getElementById(containerId);
    if (!box) return;
    const sel = new Set((selectedIds || []).map(String));
    const list = (agentsCache || []).filter((a) => String(a.id) !== String(excludeId));
    if (!list.length) {
      box.innerHTML = '<p class="text-[var(--text-muted)] text-xs">No other agents available.</p>';
      return;
    }
    box.innerHTML = list
      .map((a) => {
        const checked = sel.has(String(a.id)) ? 'checked' : '';
        return `<label class="flex items-center gap-2"><input type="checkbox" value="${a.id}" ${checked} /> ${escapeHtml(a.name)}</label>`;
      })
      .join('');
  }

  function readOrchestrationConfig(prefix, mode) {
    const boxId = prefix === 'edit' ? 'edit-orchestration-agents' : 'create-orchestration-agents';
    const box = document.getElementById(boxId);
    const ids = box
      ? [...box.querySelectorAll('input[type=checkbox]:checked')].map((el) => el.value)
      : [];
    if (mode === 'chain') return { children: [], steps: ids };
    return { children: ids, steps: [] };
  }

  async function loadLLMs() {
    try {
      const res = await fetch('/api/v1/llm?type=llm', { credentials: 'include' });
      llmsCache = res.ok ? await res.json() : [];
      if (!Array.isArray(llmsCache)) llmsCache = [];
    } catch (_e) {
      llmsCache = [];
    }
  }

  async function loadAgents() {
    try {
      const res = await fetch('/api/v1/agents', { credentials: 'include' });
      const raw = res.ok ? await res.json() : [];
      agentsCache = Array.isArray(raw) ? raw : [];
    } catch (_e) {
      agentsCache = [];
    }
  }

  async function loadKnowledgeList() {
    try {
      const res = await fetch('/api/v1/knowledge', { credentials: 'include' });
      knowledgeCache = res.ok ? await res.json() : [];
      if (!Array.isArray(knowledgeCache)) knowledgeCache = [];
    } catch (_e) {
      knowledgeCache = [];
    }
  }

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
      box.innerHTML =
        '<p class="text-[var(--text-muted)] text-xs">No tools registered. Create one under Tools.</p>';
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

  function fillLLMSelect(selId, selectedId) {
    const sel = document.getElementById(selId);
    if (!sel) return;
    sel.innerHTML = '<option value="">No LLM assigned</option>';
    for (const llm of llmsCache) {
      const opt = document.createElement('option');
      opt.value = llm.id;
      const model = llm.modelName || llm.model_name || '';
      opt.textContent = `${llm.name} (${llm.provider} / ${model})`;
      if (String(llm.id) === String(selectedId)) opt.selected = true;
      sel.appendChild(opt);
    }
  }

  function renderKnowledgeCheckboxes(containerId, selectedIds) {
    const box = document.getElementById(containerId);
    if (!box) return;
    const sel = new Set((selectedIds || []).map(String));
    if (!knowledgeCache.length) {
      box.innerHTML =
        '<p class="text-[var(--text-muted)] text-xs">No knowledge collections. Create one under Knowledge.</p>';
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

  function pgText(v) {
    if (v == null) return '';
    if (typeof v === 'string') return v;
    if (typeof v === 'object' && v.String != null) return v.Valid === false ? '' : String(v.String);
    return String(v);
  }

  function setLlmModalTitle(title) {
    const el = document.querySelector('#llmModal .gm-modal__title');
    if (el) el.textContent = title;
  }

  function fillLlmFormFromRow(l) {
    document.getElementById('llm-name').value = l.name || '';
    document.getElementById('llm-type').value =
      l.extra?.sofia?.type === 'embeddings' ? 'embeddings' : 'llm';
    document.getElementById('llm-provider').value = l.provider || 'openai';
    document.getElementById('llm-model-name').value = l.modelName || l.model_name || '';
    document.getElementById('llm-base-url').value = pgText(l.baseURL ?? l.base_url);
    document.getElementById('llm-max-input').value = pgText(l.maxInputTokens ?? l.max_input_tokens) || '';
    document.getElementById('llm-max-output').value = pgText(l.maxOutputTokens ?? l.max_output_tokens) || '';
    const temp = l.temperature;
    document.getElementById('llm-temp').value =
      typeof temp === 'number' ? String(temp) : pgText(temp?.Float64) || '';
    document.getElementById('llm-enabled').checked = l.enabled !== false;
    const keyInput = document.getElementById('llm-api-key');
    if (keyInput) {
      keyInput.value = '';
      keyInput.placeholder = l.has_api_key ? 'Key configured — leave empty to keep' : 'sk-...';
    }
    document.getElementById('llm-api-key-hint')?.classList.remove('hidden');
    document.getElementById('llm-references-accordion')?.classList.add('hidden');
    document.getElementById('llm-usage-accordion')?.classList.add('hidden');
  }

  window.openPlaygroundAgentEdit = async function openPlaygroundAgentEdit(id) {
    if (!id || !window.GMModals?.editAgentModal) return;
    await Promise.all([loadLLMs(), loadKnowledgeList(), loadToolsList(), loadAgents()]);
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
      renderKnowledgeCheckboxes('edit-knowledge-ids', a.knowledgeIds || a.knowledge_ids || []);
      const toolIds = await loadAgentToolIds(a.id);
      renderToolCheckboxes('edit-tool-ids', toolIds);
      const orch = parseOrchestrationConfig(a.orchestrationConfig || a.orchestration_config);
      renderOrchestrationAgents('edit-orchestration-agents', orchestrationSelectedIds(orch, mode), a.id);
      syncOrchestrationPanels('edit');
      GMModals.editAgentModal.open();
    } catch (_e) {}
  };

  window.openPlaygroundLLMEdit = async function openPlaygroundLLMEdit(id) {
    if (!id || !window.GMModals?.llmModal) return;
    try {
      const res = await fetch('/api/v1/llm/' + id, { credentials: 'include' });
      if (!res.ok) return;
      const l = await res.json();
      editingLLMId = id;
      document.getElementById('llm-id').value = id;
      fillLlmFormFromRow(l);
      setLlmModalTitle('Edit LLM');
      GMModals.llmModal.open();
    } catch (_e) {}
  };

  function wireForms() {
    document.getElementById('edit_agent_type')?.addEventListener('change', () => syncOrchestrationPanels('edit'));

    document.getElementById('editForm')?.addEventListener('submit', async (e) => {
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
        knowledge_ids: readKnowledgeIds('edit-knowledge-ids'),
        orchestration_config: orchestrationModeNeedsPicker(editMode)
          ? readOrchestrationConfig('edit', editMode)
          : { children: [], steps: [] },
      };
      if (editLlm) body.llm_id = editLlm;
      try {
        const res = await fetch('/api/v1/agents/' + id, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          await saveAgentTools(id, readToolIds('edit-tool-ids'));
          GMModals.editAgentModal.close();
          window.dispatchEvent(new CustomEvent('playground:target-edited', { detail: { type: 'agent', id } }));
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error saving: ' + (err.error || res.status));
        }
      } catch (_e) {}
    });

    document.getElementById('llmForm')?.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (!editingLLMId) return;
      const modelName = document.getElementById('llm-model-name').value.trim();
      if (!modelName) return;
      const apiKey = document.getElementById('llm-api-key').value.trim();
      const body = {
        name: document.getElementById('llm-name').value.trim(),
        type: document.getElementById('llm-type').value,
        provider: document.getElementById('llm-provider').value,
        model_name: modelName,
        base_url: document.getElementById('llm-base-url').value,
        enabled: document.getElementById('llm-enabled').checked,
        max_input_tokens: parseInt(document.getElementById('llm-max-input').value, 10) || 0,
        max_output_tokens: parseInt(document.getElementById('llm-max-output').value, 10) || 0,
        temperature: parseFloat(document.getElementById('llm-temp').value) || 0,
      };
      if (apiKey) body.api_key = apiKey;
      try {
        const res = await fetch('/api/v1/llm/' + editingLLMId, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          GMModals.llmModal.close();
          window.dispatchEvent(
            new CustomEvent('playground:target-edited', { detail: { type: 'llm', id: editingLLMId } }),
          );
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error saving: ' + (err.error || res.status));
        }
      } catch (_e) {}
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', wireForms);
  } else {
    wireForms();
  }
})();
