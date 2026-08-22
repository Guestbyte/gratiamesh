(function () {
  'use strict';

  let toolsCache = [];
  let sandboxesCache = [];
  let mcpCache = [];
  let commandsBySandbox = {};
  let editingToolId = null;

  const TOOL_EDITOR_IDS = {
    inputSchema: 'tool-input-schema',
    configJson: 'tool-config-json',
  };

  async function mountToolEditors(inputSchemaText, configText, type) {
    if (!window.GMCodeEditor) return;
    if (type === 'mcp') {
      GMCodeEditor.dispose(TOOL_EDITOR_IDS.configJson);
      await GMCodeEditor.create('tool_input_schema_editor', {
        id: TOOL_EDITOR_IDS.inputSchema,
        language: 'json',
        value: inputSchemaText,
        height: '180px',
      });
    } else {
      GMCodeEditor.dispose(TOOL_EDITOR_IDS.inputSchema);
      await GMCodeEditor.create('tool_config_json_editor', {
        id: TOOL_EDITOR_IDS.configJson,
        language: 'json',
        value: configText,
        height: '220px',
      });
    }
  }

  function toolEditorValue(id) {
    return window.GMCodeEditor ? GMCodeEditor.getValue(id) : '';
  }

  function escapeHtml(s) {
    if (!s) return '';
    const d = document.createElement('div');
    d.textContent = s;
    return d.innerHTML;
  }

  function toolType(t) {
    return t.toolType || t.tool_type || 'custom';
  }

  function parseConfig(raw) {
    if (!raw) return {};
    if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
    try {
      if (typeof raw !== 'string') return {};
      if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
      return JSON.parse(atob(raw));
    } catch {
      return {};
    }
  }

  function switchTab(tab) {
    document.querySelectorAll('[data-tools-tab]').forEach((el) => {
      el.classList.toggle('hidden', el.dataset.toolsTab !== tab);
    });
    document.querySelectorAll('[data-tools-tab-btn]').forEach((btn) => {
      btn.classList.toggle('btn-primary', btn.dataset.toolsTabBtn === tab);
      btn.classList.toggle('btn-ghost', btn.dataset.toolsTabBtn !== tab);
    });
  }

  function toolActionBtn(title, iconKey, className, dataAttr, id) {
    const iconBtn = window.GMIcons?.iconBtn;
    if (iconBtn) return iconBtn(title, iconKey, className, dataAttr, id);
    return `<button type="button" class="${className}" ${dataAttr}="${escapeHtml(id)}">${escapeHtml(title)}</button>`;
  }

  function getToolFilters() {
    const root = document.querySelector('[data-tools-filters]');
    if (!root) return { name: '', type: 'all', enabled: 'all', mcp: '' };
    return {
      name: (root.querySelector('[data-tools-filter="name"]')?.value || '').trim().toLowerCase(),
      type: root.querySelector('[data-tools-filter="type"]')?.value || 'all',
      enabled: root.querySelector('[data-tools-filter="enabled"]')?.value || 'all',
      mcp: root.querySelector('[data-tools-filter="mcp"]')?.value || '',
    };
  }

  function toolMatchesFilters(t, f) {
    if (f.name && !(t.name || '').toLowerCase().includes(f.name)) return false;
    if (f.type !== 'all' && toolType(t) !== f.type) return false;
    const enabled = t.enabled !== false;
    if (f.enabled === 'yes' && !enabled) return false;
    if (f.enabled === 'no' && enabled) return false;
    if (f.mcp) {
      const cfg = parseConfig(t.config);
      if ((cfg.mcp_server_name || '') !== f.mcp) return false;
    }
    return true;
  }

  function filteredTools() {
    return toolsCache.filter((t) => toolMatchesFilters(t, getToolFilters()));
  }

  function populateToolMcpFilter() {
    const sel = document.querySelector('[data-tools-filter="mcp"]');
    if (!sel) return;
    const prev = sel.value || '';
    const servers = [
      ...new Set(
        toolsCache
          .map((t) => parseConfig(t.config).mcp_server_name)
          .filter(Boolean)
      ),
    ].sort();
    sel.innerHTML =
      '<option value="">All servers</option>' +
      servers.map((s) => `<option value="${escapeHtml(s)}">${escapeHtml(s)}</option>`).join('');
    if (servers.includes(prev)) sel.value = prev;
  }

  function updateToolsSummary(shown, total) {
    const el = document.querySelector('[data-tools-summary]');
    if (!el) return;
    el.textContent = shown === total ? `${total} tool${total === 1 ? '' : 's'}` : `${shown} of ${total} tools`;
  }

  function wireToolFilters() {
    const root = document.querySelector('[data-tools-filters]');
    if (!root) return;
    root.querySelectorAll('[data-tools-filter]').forEach((el) => {
      el.addEventListener('input', () => renderToolsTable());
      el.addEventListener('change', () => renderToolsTable());
    });
  }

  async function loadAll() {
    const [toolsRes, sbRes, mcpRes] = await Promise.all([
      fetch('/api/v1/tools', { credentials: 'include' }),
      fetch('/api/v1/sandboxes', { credentials: 'include' }),
      fetch('/api/v1/mcp/servers', { credentials: 'include' }),
    ]);
    toolsCache = toolsRes.ok ? await toolsRes.json() : [];
    sandboxesCache = sbRes.ok ? await sbRes.json() : [];
    mcpCache = mcpRes.ok ? await mcpRes.json() : [];
    if (!Array.isArray(toolsCache)) toolsCache = [];
    if (!Array.isArray(sandboxesCache)) sandboxesCache = [];
    if (!Array.isArray(mcpCache)) mcpCache = [];
    commandsBySandbox = {};
    await Promise.all(
      sandboxesCache.map(async (sb) => {
        const res = await fetch(`/api/v1/sandboxes/${sb.id}/commands`, { credentials: 'include' });
        commandsBySandbox[sb.id] = res.ok ? await res.json() : [];
      })
    );
  }

  function renderToolsTable() {
    const tbody = document.getElementById('tools-list');
    if (!tbody) return;
    const rows = filteredTools();
    updateToolsSummary(rows.length, toolsCache.length);
    if (!rows.length) {
      tbody.innerHTML =
        '<tr><td colspan="4" class="gm-table__td text-[var(--text-muted)]">' +
        (toolsCache.length ? 'No tools match the filters.' : 'No tools yet.') +
        '</td></tr>';
      return;
    }
    tbody.innerHTML = rows
      .map((t) => {
        const cfg = parseConfig(t.config);
        const mcpHint =
          toolType(t) === 'mcp' && cfg.mcp_server_name
            ? `<span class="text-xs text-[var(--text-muted)]">${escapeHtml(cfg.mcp_server_name)} / ${escapeHtml(cfg.mcp_tool_name || t.name)}</span>`
            : '';
        return `<tr class="gm-table__tr">
          <td class="gm-table__td"><div>${escapeHtml(t.name)}</div>${mcpHint}</td>
          <td class="gm-table__td"><span class="badge badge-info">${escapeHtml(toolType(t))}</span></td>
          <td class="gm-table__td">${t.enabled ? 'yes' : 'no'}</td>
          <td class="gm-table__td text-right">
            <div class="inline-flex justify-end gap-0.5">
              ${toolActionBtn('Edit tool', 'edit', 'btn-ghost btn-sm', 'data-edit-tool', t.id)}
              ${toolActionBtn('Delete tool', 'delete', 'btn-danger btn-sm', 'data-del-tool', t.id)}
            </div>
          </td>
        </tr>`;
      })
      .join('');
    tbody.querySelectorAll('[data-edit-tool]').forEach((btn) => {
      btn.addEventListener('click', () => openToolModal(btn.dataset.editTool));
    });
    tbody.querySelectorAll('[data-del-tool]').forEach((btn) => {
      btn.addEventListener('click', () => deleteTool(btn.dataset.delTool));
    });
  }

  function fillMcpSelects() {
    const sel = document.getElementById('tool_mcp_server');
    if (!sel) return;
    sel.innerHTML = '<option value="">Select MCP server…</option>';
    for (const m of mcpCache) {
      const opt = document.createElement('option');
      opt.value = m.name;
      opt.textContent = m.name;
      sel.appendChild(opt);
    }
  }

  function fillCommandSelect(selectedName) {
    const mcpName = document.getElementById('tool_mcp_server')?.value;
    const sel = document.getElementById('tool_mcp_command');
    if (!sel) return;
    sel.innerHTML = '<option value="">Select command…</option>';
    const sb = sandboxesCache.find((s) => {
      const linked = mcpCache.find((m) => m.id === (s.mcpServerId || s.mcp_server_id));
      return linked?.name === mcpName || s.name === mcpName;
    });
    const cmds = sb ? commandsBySandbox[sb.id] || [] : [];
    for (const c of cmds) {
      const opt = document.createElement('option');
      opt.value = c.name;
      opt.textContent = c.enabled === false ? `${c.name} (disabled)` : c.name;
      if (c.name === selectedName) opt.selected = true;
      sel.appendChild(opt);
    }
  }

  function toggleToolTypeFields() {
    const type = document.getElementById('tool_type')?.value || 'mcp';
    document.getElementById('tool-mcp-fields')?.classList.toggle('hidden', type !== 'mcp');
    document.getElementById('tool-config-fields')?.classList.toggle('hidden', type === 'mcp');
  }

  async function openToolModal(id) {
    editingToolId = id || null;
    document.getElementById('toolForm').reset();
    fillMcpSelects();
    const titleEl = document.querySelector('#toolModal .gm-modal__title');
    if (titleEl) titleEl.textContent = id ? 'Edit Tool' : 'New Tool';
    let type = 'mcp';
    let inputSchemaText = JSON.stringify({ type: 'object', properties: {} }, null, 2);
    let configText = '{}';
    if (id) {
      const t = toolsCache.find((x) => x.id === id);
      if (!t) return;
      document.getElementById('tool_name').value = t.name;
      type = toolType(t);
      document.getElementById('tool_type').value = type;
      document.getElementById('tool_description').value = t.description?.String || t.description || '';
      document.getElementById('tool_enabled').checked = t.enabled !== false;
      const cfg = parseConfig(t.config);
      if (type === 'mcp') {
        document.getElementById('tool_mcp_server').value = cfg.mcp_server_name || '';
        fillCommandSelect(cfg.mcp_tool_name || t.name);
        document.getElementById('tool_mcp_command').value = cfg.mcp_tool_name || t.name;
        inputSchemaText = JSON.stringify(cfg.input_schema || { type: 'object' }, null, 2);
        const timeoutSec = Math.max(1, Math.round((cfg.timeout_ms || 60000) / 1000));
        document.getElementById('tool_timeout_sec').value = timeoutSec;
      } else {
        configText = JSON.stringify(cfg, null, 2);
      }
    } else {
      document.getElementById('tool_type').value = 'mcp';
      document.getElementById('tool_enabled').checked = true;
      document.getElementById('tool_timeout_sec').value = '60';
    }
    toggleToolTypeFields();
    window.GMModals?.toolModal?.open();
    await mountToolEditors(inputSchemaText, configText, type);
  }

  async function syncLinkedCommandTimeout(mcpServerName, commandName, timeoutSec) {
    const sb = sandboxesCache.find((s) => {
      const linked = mcpCache.find((m) => m.id === (s.mcpServerId || s.mcp_server_id));
      return linked?.name === mcpServerName || s.name === mcpServerName;
    });
    if (!sb) return;
    const cmd = (commandsBySandbox[sb.id] || []).find((c) => c.name === commandName);
    if (!cmd) return;
    const cmdId = cmd.id;
    const desc = cmd.description?.String || cmd.description || '';
    const schema = cmd.inputSchema || cmd.input_schema || { type: 'object' };
    await fetch(`/api/v1/sandboxes/${sb.id}/commands/${cmdId}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({
        name: cmd.name,
        description: desc,
        source_code: cmd.sourceCode || cmd.source_code || '',
        enabled: cmd.enabled !== false,
        input_schema: schema,
        execution_timeout_sec: timeoutSec,
      }),
    });
  }

  async function saveTool(e) {
    e.preventDefault();
    const type = document.getElementById('tool_type').value;
    let config = {};
    if (type === 'mcp') {
      let inputSchema = { type: 'object' };
      try {
        inputSchema = JSON.parse(toolEditorValue(TOOL_EDITOR_IDS.inputSchema) || '{}');
      } catch {
        alert('Invalid input_schema JSON');
        return;
      }
      config = {
        mcp_server_name: document.getElementById('tool_mcp_server').value,
        mcp_tool_name: document.getElementById('tool_mcp_command').value,
        timeout_ms: Math.max(1, parseInt(document.getElementById('tool_timeout_sec').value || '60', 10)) * 1000,
        input_schema: inputSchema,
      };
    } else {
      try {
        config = JSON.parse(toolEditorValue(TOOL_EDITOR_IDS.configJson) || '{}');
      } catch {
        alert('Invalid config JSON');
        return;
      }
    }
    const body = {
      name: document.getElementById('tool_name').value.trim(),
      tool_type: type,
      description: document.getElementById('tool_description').value.trim(),
      enabled: document.getElementById('tool_enabled').checked,
      config,
    };
    const url = editingToolId ? `/api/v1/tools/${editingToolId}` : '/api/v1/tools';
    const method = editingToolId ? 'PUT' : 'POST';
    const res = await fetch(url, {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      credentials: 'include',
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert('Save failed: ' + (err.error || res.status));
      return;
    }
    if (type === 'mcp') {
      const timeoutSec = Math.max(1, parseInt(document.getElementById('tool_timeout_sec').value || '60', 10));
      await syncLinkedCommandTimeout(config.mcp_server_name, config.mcp_tool_name, timeoutSec);
    }
    window.GMModals?.toolModal?.close();
    await refresh();
  }

  async function deleteTool(id) {
    if (!(await window.sofiaConfirm?.({ message: 'Delete this tool?', danger: true }))) return;
    await fetch(`/api/v1/tools/${id}`, { method: 'DELETE', credentials: 'include' });
    await refresh();
  }

  async function refresh() {
    await loadAll();
    populateToolMcpFilter();
    renderToolsTable();
  }

  function wire() {
    wireToolFilters();
    document.getElementById('tool-new-btn')?.addEventListener('click', () => openToolModal(null));
    document.getElementById('toolForm')?.addEventListener('submit', saveTool);
    document.getElementById('tool_type')?.addEventListener('change', toggleToolTypeFields);
    document.getElementById('tool_mcp_server')?.addEventListener('change', () => fillCommandSelect(''));
    document.querySelectorAll('[data-tools-tab-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        switchTab(btn.dataset.toolsTabBtn);
        if (btn.dataset.toolsTabBtn === 'invocations') {
          await window.GMToolInvocations?.loadAndRender();
        }
      });
    });
  }

  document.addEventListener('DOMContentLoaded', async () => {
    wire();
    await refresh();
    switchTab('tools');
  });
})();
