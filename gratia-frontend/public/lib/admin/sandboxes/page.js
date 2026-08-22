(function () {
  'use strict';

  let sandboxesCache = [];
  let commandsBySandbox = {};
  let invocationsCache = [];
  let editingCommandSandboxId = null;
  let editingCommandId = null;
  let testingSandboxId = null;
  let testingCommandId = null;
  let logsSandboxId = null;

  function escapeHtml(s) {
    if (!s) return '';
    const d = document.createElement('div');
    d.textContent = s;
    return d.innerHTML;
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
    document.querySelectorAll('[data-sb-tab]').forEach((el) => {
      el.classList.toggle('hidden', el.dataset.sbTab !== tab);
    });
    document.querySelectorAll('[data-sb-tab-btn]').forEach((btn) => {
      btn.classList.toggle('btn-primary', btn.dataset.sbTabBtn === tab);
      btn.classList.toggle('btn-ghost', btn.dataset.sbTabBtn !== tab);
    });
  }

  async function loadSandboxes() {
    const res = await fetch('/api/v1/sandboxes', { credentials: 'include' });
    sandboxesCache = res.ok ? await res.json() : [];
    if (!Array.isArray(sandboxesCache)) sandboxesCache = [];
    commandsBySandbox = {};
    await Promise.all(
      sandboxesCache.map(async (sb) => {
        const r = await fetch(`/api/v1/sandboxes/${sb.id}/commands`, { credentials: 'include' });
        commandsBySandbox[sb.id] = r.ok ? await r.json() : [];
      })
    );
  }

  async function loadInvocations() {
    const res = await fetch('/api/v1/tool-invocations?limit=100', { credentials: 'include' });
    invocationsCache = res.ok ? await res.json() : [];
    if (!Array.isArray(invocationsCache)) invocationsCache = [];
  }

  function renderSandboxes() {
    const tbody = document.getElementById('sandboxes-list');
    if (!tbody) return;
    if (!sandboxesCache.length) {
      tbody.innerHTML =
        '<tr><td colspan="4" class="gm-table__td text-[var(--text-muted)]">No sandboxes. Create one or run seed.</td></tr>';
      return;
    }
    tbody.innerHTML = sandboxesCache
      .map((sb) => {
        const cmds = commandsBySandbox[sb.id] || [];
        const cfg = parseConfig(sb.config);
        const pub = sb.publishedAt || sb.published_at;
        const status = sb.status || 'draft';
        const k8s = cfg.k8s_name || cfg.k8sName || '';
        return `<tr class="gm-table__tr">
          <td class="gm-table__td">
            <div class="font-medium">${escapeHtml(sb.name)}</div>
            <div class="text-xs text-[var(--text-muted)]">${escapeHtml(k8s || sb.internalBaseUrl || sb.internal_base_url || '')}</div>
          </td>
          <td class="gm-table__td"><span class="badge badge-info">${escapeHtml(status)}</span>${pub ? ' · pub' : ''}</td>
          <td class="gm-table__td">${cmds.length}</td>
          <td class="gm-table__td text-right space-x-1 flex flex-wrap justify-end gap-1">
            <button type="button" class="btn-primary btn-sm" data-deploy-sb="${sb.id}">Deploy</button>
            <button type="button" class="btn-ghost btn-sm" data-stop-sb="${sb.id}">Stop</button>
            <button type="button" class="btn-ghost btn-sm" data-restart-sb="${sb.id}">Restart</button>
            <button type="button" class="btn-ghost btn-sm" data-logs-sb="${sb.id}">Logs</button>
            <button type="button" class="btn-ghost btn-sm" data-pub-sb="${sb.id}">Publish</button>
            <button type="button" class="btn-ghost btn-sm" data-add-cmd="${sb.id}">Add cmd</button>
          </td>
        </tr>
        ${cmds
          .map(
            (c) => `<tr class="gm-table__tr bg-[var(--surface-muted)]/40">
          <td class="gm-table__td pl-8" colspan="2"><code>${escapeHtml(c.name)}</code></td>
          <td class="gm-table__td">${c.enabled ? 'enabled' : 'off'}</td>
          <td class="gm-table__td text-right space-x-1">
            <button type="button" class="btn-ghost btn-sm" data-edit-cmd="${sb.id}:${c.id}">Edit</button>
            <button type="button" class="btn-ghost btn-sm" data-test-cmd="${sb.id}:${c.id}">Test</button>
          </td>
        </tr>`
          )
          .join('')}`;
      })
      .join('');

    tbody.querySelectorAll('[data-deploy-sb]').forEach((b) => b.addEventListener('click', () => deploySandbox(b.dataset.deploySb)));
    tbody.querySelectorAll('[data-stop-sb]').forEach((b) => b.addEventListener('click', () => stopSandbox(b.dataset.stopSb)));
    tbody.querySelectorAll('[data-restart-sb]').forEach((b) => b.addEventListener('click', () => restartSandbox(b.dataset.restartSb)));
    tbody.querySelectorAll('[data-logs-sb]').forEach((b) => b.addEventListener('click', () => showLogs(b.dataset.logsSb)));
    tbody.querySelectorAll('[data-pub-sb]').forEach((b) => b.addEventListener('click', () => publishSandbox(b.dataset.pubSb)));
    tbody.querySelectorAll('[data-add-cmd]').forEach((b) => b.addEventListener('click', () => openCommandModal(b.dataset.addCmd, null)));
    tbody.querySelectorAll('[data-edit-cmd]').forEach((b) => {
      const [sbId, cmdId] = b.dataset.editCmd.split(':');
      b.addEventListener('click', () => openCommandModal(sbId, cmdId));
    });
    tbody.querySelectorAll('[data-test-cmd]').forEach((b) => {
      const [sbId, cmdId] = b.dataset.testCmd.split(':');
      b.addEventListener('click', () => openTestModal(sbId, cmdId));
    });
  }

  function renderInvocations() {
    const tbody = document.getElementById('invocations-list');
    if (!tbody) return;
    if (!invocationsCache.length) {
      tbody.innerHTML = '<tr><td colspan="5" class="gm-table__td text-[var(--text-muted)]">No invocations yet.</td></tr>';
      return;
    }
    tbody.innerHTML = invocationsCache
      .map((row) => {
        const ts = row.createdAt || row.created_at || '';
        const mcp = [row.mcpServer || row.mcp_server, row.mcpTool || row.mcp_tool].filter(Boolean).join(' / ');
        return `<tr class="gm-table__tr">
          <td class="gm-table__td text-xs">${escapeHtml(String(ts).slice(0, 19))}</td>
          <td class="gm-table__td"><code>${escapeHtml(row.toolName || row.tool_name || '')}</code></td>
          <td class="gm-table__td text-xs">${escapeHtml(mcp)}</td>
          <td class="gm-table__td">${row.latencyMs ?? row.latency_ms ?? '—'}ms</td>
          <td class="gm-table__td">${row.ok ? '✓' : '✗'}</td>
        </tr>`;
      })
      .join('');
  }

  function defaultSourceCode() {
    return 'def execute(input: dict) -> dict:\n    return {"ok": True, "data": input}\n';
  }

  function openSandboxModal() {
    document.getElementById('sandboxForm')?.reset();
    document.getElementById('sb_replicas').value = '1';
    window.GMModals?.sandboxModal?.open();
  }

  async function saveSandbox(e) {
    e.preventDefault();
    const name = document.getElementById('sb_name').value.trim();
    const k8s = document.getElementById('sb_k8s_name').value.trim();
    const replicas = parseInt(document.getElementById('sb_replicas').value || '1', 10);
    const config = { replicas: Number.isFinite(replicas) ? replicas : 1 };
    if (k8s) config.k8s_name = k8s;
    const res = await fetch('/api/v1/sandboxes', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({ name, runtime_language: 'python', status: 'draft', config }),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert('Create failed: ' + (err.error || res.status));
      return;
    }
    window.GMModals?.sandboxModal?.close();
    await refresh();
  }

  function openCommandModal(sandboxId, commandId) {
    editingCommandSandboxId = sandboxId;
    editingCommandId = commandId;
    document.getElementById('commandForm')?.reset();
    if (commandId) {
      const c = (commandsBySandbox[sandboxId] || []).find((x) => x.id === commandId);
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
    const res = await fetch(url, {
      method: editingCommandId ? 'PUT' : 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert('Save failed: ' + (err.error || res.status));
      return;
    }
    window.GMModals?.commandModal?.close();
    await refresh();
  }

  async function publishSandbox(id) {
    const ok = await window.sofiaConfirm?.({
      title: 'Publish sandbox',
      message: 'Publish commands to the MCP runner snapshot?',
      confirmText: 'Publish',
    });
    if (!ok) return;
    const res = await fetch(`/api/v1/sandboxes/${id}/publish`, { method: 'POST', credentials: 'include' });
    if (!res.ok) {
      alert('Publish failed');
      return;
    }
    await refresh();
  }

  async function deploySandbox(id) {
    const ok = await window.sofiaConfirm?.({
      title: 'Deploy sandbox',
      message: 'Create/update K8s Deployment + Service for this MCP runner?',
      confirmText: 'Deploy',
    });
    if (!ok) return;
    const res = await fetch(`/api/v1/sandboxes/${id}/deploy`, { method: 'POST', credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      alert('Deploy failed: ' + (data.error || res.status));
      return;
    }
    await refresh();
    alert('Deployed. MCP URL: ' + (data.deploy?.internalMCPURL || data.deploy?.InternalMCPURL || 'ok'));
  }

  async function stopSandbox(id) {
    if (!(await window.sofiaConfirm?.({ message: 'Stop sandbox (scale to 0)?', danger: true }))) return;
    const res = await fetch(`/api/v1/sandboxes/${id}/stop`, { method: 'POST', credentials: 'include' });
    if (!res.ok) alert('Stop failed');
    await refresh();
  }

  async function restartSandbox(id) {
    const res = await fetch(`/api/v1/sandboxes/${id}/restart`, { method: 'POST', credentials: 'include' });
    if (!res.ok) alert('Restart failed');
    else alert('Restart triggered');
  }

  async function showLogs(id) {
    logsSandboxId = id;
    const pre = document.getElementById('logs-content');
    if (pre) pre.textContent = 'Loading…';
    window.GMModals?.logsModal?.open();
    const res = await fetch(`/api/v1/sandboxes/${id}/logs?tail=300`, { credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (pre) pre.textContent = res.ok ? data.logs || '' : 'Failed: ' + (data.error || res.status);
  }

  function openTestModal(sbId, cmdId) {
    testingSandboxId = sbId;
    testingCommandId = cmdId;
    document.getElementById('test_args').value = '{}';
    const result = document.getElementById('test-result');
    result.classList.add('hidden');
    result.textContent = '';
    window.GMModals?.testModal?.open();
  }

  async function runTest(e) {
    e.preventDefault();
    let args;
    try {
      args = JSON.parse(document.getElementById('test_args').value || '{}');
    } catch {
      alert('Invalid JSON');
      return;
    }
    const res = await fetch(
      `/api/v1/sandboxes/${testingSandboxId}/commands/${testingCommandId}/test`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ arguments: args }),
      }
    );
    const data = await res.json().catch(() => ({}));
    const result = document.getElementById('test-result');
    result.classList.remove('hidden');
    result.textContent = res.ok ? data.result || JSON.stringify(data) : 'Error: ' + (data.error || res.status);
    await loadInvocations();
    renderInvocations();
  }

  async function refresh() {
    await loadSandboxes();
    renderSandboxes();
  }

  document.addEventListener('DOMContentLoaded', async () => {
    document.querySelectorAll('[data-sb-tab-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        switchTab(btn.dataset.sbTabBtn);
        if (btn.dataset.sbTabBtn === 'invocations') {
          await loadInvocations();
          renderInvocations();
        }
      });
    });
    document.getElementById('sb-new-btn')?.addEventListener('click', openSandboxModal);
    document.getElementById('sandboxForm')?.addEventListener('submit', saveSandbox);
    document.getElementById('commandForm')?.addEventListener('submit', saveCommand);
    document.getElementById('testForm')?.addEventListener('submit', runTest);
    await refresh();
    switchTab('sandboxes');
  });
})();
