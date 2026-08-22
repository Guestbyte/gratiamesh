(function () {
  'use strict';

  let toolsCache = [];
  let sandboxesCache = [];
  let mcpCache = [];
  let commandsBySandbox = {};
  let activeTab = 'tools';
  let editingToolId = null;
  let editingCommandId = null;
  let editingCommandSandboxId = null;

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
      // Legacy: Go []byte is base64-encoded in JSON responses.
      return JSON.parse(atob(raw));
    } catch {
      return {};
    }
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

  function switchTab(tab) {
    activeTab = tab;
    document.querySelectorAll('[data-tools-tab]').forEach((el) => {
      el.classList.toggle('hidden', el.dataset.toolsTab !== tab);
    });
    document.querySelectorAll('[data-tools-tab-btn]').forEach((btn) => {
      btn.classList.toggle('btn-primary', btn.dataset.toolsTabBtn === tab);
      btn.classList.toggle('btn-ghost', btn.dataset.toolsTabBtn !== tab);
    });
  }

  function renderToolsTable() {
    const tbody = document.getElementById('tools-list');
    if (!tbody) return;
    if (!toolsCache.length) {
      tbody.innerHTML = '<tr><td colspan="4" class="gm-table__td text-[var(--text-muted)]">No tools yet.</td></tr>';
      return;
    }
    tbody.innerHTML = toolsCache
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
          <td class="gm-table__td text-right space-x-1">
            <button type="button" class="btn-ghost btn-sm" data-edit-tool="${t.id}">Edit</button>
            <button type="button" class="btn-danger btn-sm" data-del-tool="${t.id}">Delete</button>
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

  function renderSandboxesTable() {
    const tbody = document.getElementById('sandboxes-list');
    if (!tbody) return;
    if (!sandboxesCache.length) {
      tbody.innerHTML = '<tr><td colspan="4" class="gm-table__td text-[var(--text-muted)]">No sandboxes yet. Run seed or create one.</td></tr>';
      return;
    }
    tbody.innerHTML = sandboxesCache
      .map((sb) => {
        const cmds = commandsBySandbox[sb.id] || [];
        const pub = sb.publishedAt || sb.published_at;
        return `<tr class="gm-table__tr">
          <td class="gm-table__td">${escapeHtml(sb.name)}</td>
          <td class="gm-table__td">${escapeHtml(sb.runtimeLanguage || sb.runtime_language || 'python')}</td>
          <td class="gm-table__td">${cmds.length} command${cmds.length === 1 ? '' : 's'}${pub ? ' · published' : ''}</td>
          <td class="gm-table__td text-right space-x-1">
            <button type="button" class="btn-ghost btn-sm" data-pub-sb="${sb.id}">Publish</button>
            <button type="button" class="btn-primary btn-sm" data-add-cmd="${sb.id}">Add command</button>
          </td>
        </tr>
        ${cmds
          .map(
            (c) => `<tr class="gm-table__tr bg-[var(--surface-muted)]/40">
          <td class="gm-table__td pl-8" colspan="2"><code>${escapeHtml(c.name)}</code> <span class="text-xs text-[var(--text-muted)]">v${c.version || 1}</span></td>
          <td class="gm-table__td">${c.enabled ? 'enabled' : 'disabled'}</td>
          <td class="gm-table__td text-right">
            <button type="button" class="btn-ghost btn-sm" data-edit-cmd="${sb.id}:${c.id}">Edit code</button>
          </td>
        </tr>`
          )
          .join('')}`;
      })
      .join('');
    tbody.querySelectorAll('[data-pub-sb]').forEach((btn) => {
      btn.addEventListener('click', () => publishSandbox(btn.dataset.pubSb));
    });
    tbody.querySelectorAll('[data-add-cmd]').forEach((btn) => {
      btn.addEventListener('click', () => openCommandModal(btn.dataset.addCmd, null));
    });
    tbody.querySelectorAll('[data-edit-cmd]').forEach((btn) => {
      const [sbId, cmdId] = btn.dataset.editCmd.split(':');
      btn.addEventListener('click', () => openCommandModal(sbId, cmdId));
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
      opt.textContent = c.name;
      if (c.name === selectedName) opt.selected = true;
      sel.appendChild(opt);
    }
  }

  function toggleToolTypeFields() {
    const type = document.getElementById('tool_type')?.value || 'mcp';
    document.getElementById('tool-mcp-fields')?.classList.toggle('hidden', type !== 'mcp');
    document.getElementById('tool-config-fields')?.classList.toggle('hidden', type === 'mcp');
  }

  function openToolModal(id) {
    editingToolId = id || null;
    document.getElementById('toolForm').reset();
    fillMcpSelects();
    const titleEl = document.querySelector('#toolModal .gm-modal__title');
    if (titleEl) titleEl.textContent = id ? 'Edit Tool' : 'New Tool';
    if (id) {
      const t = toolsCache.find((x) => x.id === id);
      if (!t) return;
      document.getElementById('tool_name').value = t.name;
      document.getElementById('tool_type').value = toolType(t);
      document.getElementById('tool_description').value = t.description?.String || t.description || '';
      document.getElementById('tool_enabled').checked = t.enabled !== false;
      const cfg = parseConfig(t.config);
      if (toolType(t) === 'mcp') {
        document.getElementById('tool_mcp_server').value = cfg.mcp_server_name || '';
        fillCommandSelect(cfg.mcp_tool_name || t.name);
        document.getElementById('tool_mcp_command').value = cfg.mcp_tool_name || t.name;
        document.getElementById('tool_input_schema').value = JSON.stringify(cfg.input_schema || { type: 'object' }, null, 2);
      } else {
        document.getElementById('tool_config_json').value = JSON.stringify(cfg, null, 2);
      }
    } else {
      document.getElementById('tool_type').value = 'mcp';
      document.getElementById('tool_enabled').checked = true;
      document.getElementById('tool_input_schema').value = JSON.stringify({ type: 'object', properties: {} }, null, 2);
    }
    toggleToolTypeFields();
    window.GMModals?.toolModal?.open();
  }

  function defaultSourceCode() {
    return 'def execute(input: dict) -> dict:\n    # input matches input_schema\n    return {"ok": True, "data": input}\n';
  }

  function openCommandModal(sandboxId, commandId) {
    editingCommandSandboxId = sandboxId;
    editingCommandId = commandId;
    document.getElementById('commandForm').reset();
    const titleEl = document.querySelector('#commandModal .gm-modal__title');
    if (titleEl) titleEl.textContent = commandId ? 'Edit command' : 'New command';
    if (commandId) {
      const cmds = commandsBySandbox[sandboxId] || [];
      const c = cmds.find((x) => x.id === commandId);
      if (!c) return;
      document.getElementById('cmd_name').value = c.name;
      document.getElementById('cmd_description').value = c.description?.String || c.description || '';
      document.getElementById('cmd_enabled').checked = c.enabled !== false;
      document.getElementById('cmd_input_schema').value = JSON.stringify(parseConfig(c.inputSchema || c.input_schema), null, 2);
      document.getElementById('cmd_source_code').value = c.sourceCode || c.source_code || '';
    } else {
      document.getElementById('cmd_enabled').checked = true;
      document.getElementById('cmd_input_schema').value = JSON.stringify({ type: 'object', properties: {} }, null, 2);
      document.getElementById('cmd_source_code').value = defaultSourceCode();
    }
    window.GMModals?.commandModal?.open();
  }

  async function saveTool(e) {
    e.preventDefault();
    const type = document.getElementById('tool_type').value;
    let config = {};
    if (type === 'mcp') {
      let inputSchema = { type: 'object' };
      try {
        inputSchema = JSON.parse(document.getElementById('tool_input_schema').value || '{}');
      } catch {
        alert('Invalid input_schema JSON');
        return;
      }
      config = {
        mcp_server_name: document.getElementById('tool_mcp_server').value,
        mcp_tool_name: document.getElementById('tool_mcp_command').value,
        timeout_ms: 5000,
        input_schema: inputSchema,
      };
    } else {
      try {
        config = JSON.parse(document.getElementById('tool_config_json').value || '{}');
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
    window.GMModals?.toolModal?.close();
    await refresh();
  }

  async function saveCommand(e) {
    e.preventDefault();
    let inputSchema;
    try {
      inputSchema = JSON.parse(document.getElementById('cmd_input_schema').value || '{}');
    } catch {
      alert('Invalid input_schema JSON');
      return;
    }
    const body = {
      name: document.getElementById('cmd_name').value.trim(),
      description: document.getElementById('cmd_description').value.trim(),
      input_schema: inputSchema,
      source_code: document.getElementById('cmd_source_code').value,
      source_language: 'python',
      enabled: document.getElementById('cmd_enabled').checked,
    };
    const sbId = editingCommandSandboxId;
    const url = editingCommandId
      ? `/api/v1/sandboxes/${sbId}/commands/${editingCommandId}`
      : `/api/v1/sandboxes/${sbId}/commands`;
    const method = editingCommandId ? 'PUT' : 'POST';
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
    window.GMModals?.commandModal?.close();
    await refresh();
    const pub = await window.sofiaConfirm?.({
      title: 'Publish sandbox?',
      message: 'Publish now so the MCP pod picks up the new code (within ~30s)?',
      confirmText: 'Publish',
    });
    if (pub) await publishSandbox(sbId, false);
  }

  async function publishSandbox(id, confirmFirst = true) {
    if (confirmFirst) {
      const ok = await window.sofiaConfirm?.({
        title: 'Publish sandbox',
        message: 'Publish commands to the MCP runner snapshot?',
        confirmText: 'Publish',
      });
      if (!ok) return;
    }
    const res = await fetch(`/api/v1/sandboxes/${id}/publish`, {
      method: 'POST',
      credentials: 'include',
    });
    if (!res.ok) {
      alert('Publish failed');
      return;
    }
    await refresh();
    alert('Published. MCP pod reloads within ~30 seconds.');
  }

  async function deleteTool(id) {
    if (!(await window.sofiaConfirm?.({ message: 'Delete this tool?', danger: true }))) return;
    await fetch(`/api/v1/tools/${id}`, { method: 'DELETE', credentials: 'include' });
    await refresh();
  }

  async function refresh() {
    await loadAll();
    renderToolsTable();
    renderSandboxesTable();
  }

  function wire() {
    document.querySelectorAll('[data-tools-tab-btn]').forEach((btn) => {
      btn.addEventListener('click', () => switchTab(btn.dataset.toolsTabBtn));
    });
    document.getElementById('tool-new-btn')?.addEventListener('click', () => openToolModal(null));
    document.getElementById('toolForm')?.addEventListener('submit', saveTool);
    document.getElementById('commandForm')?.addEventListener('submit', saveCommand);
    document.getElementById('tool_type')?.addEventListener('change', toggleToolTypeFields);
    document.getElementById('tool_mcp_server')?.addEventListener('change', () => fillCommandSelect(''));
    document.getElementById('tool_edit_code_btn')?.addEventListener('click', () => {
      const mcpName = document.getElementById('tool_mcp_server')?.value;
      const cmdName = document.getElementById('tool_mcp_command')?.value;
      const sb = sandboxesCache.find((s) => s.name === mcpName || mcpCache.find((m) => m.id === (s.mcpServerId || s.mcp_server_id))?.name === mcpName);
      if (!sb) {
        alert('No sandbox linked to this MCP server.');
        return;
      }
      const cmds = commandsBySandbox[sb.id] || [];
      const cmd = cmds.find((c) => c.name === cmdName);
      if (!cmd) {
        alert('Command not found. Create it in the Sandboxes tab first.');
        return;
      }
      window.GMModals?.toolModal?.close();
      switchTab('sandboxes');
      openCommandModal(sb.id, cmd.id);
    });
  }

  document.addEventListener('DOMContentLoaded', async () => {
    wire();
    await refresh();
    switchTab('tools');
  });
})();
