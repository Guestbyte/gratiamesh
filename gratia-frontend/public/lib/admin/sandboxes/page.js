(function () {
  'use strict';

  let sandboxesCache = [];
  let commandsBySandbox = {};
  let runtimeBySandbox = {};
  let mcpCache = [];
  let agentsCache = [];
  let refreshTimer = null;

  const DEFAULT_SOURCES = {
    python: `def execute(input: dict) -> dict:
    return {"ok": True, "data": input}
`,
    nodejs: `function execute(input) {
  return { ok: true, data: input };
}
`,
    go: `func Execute(input map[string]interface{}) (interface{}, error) {
	return map[string]interface{}{"ok": true, "data": input}, nil
}
`,
  };

  function normalizeLang(lang) {
    const v = String(lang || 'python').toLowerCase();
    if (v === 'node' || v === 'js' || v === 'javascript') return 'nodejs';
    if (v === 'golang') return 'go';
    if (v === 'nodejs' || v === 'go') return v;
    return 'python';
  }

  function monacoLang(lang) {
    switch (normalizeLang(lang)) {
      case 'nodejs':
        return 'javascript';
      case 'go':
        return 'go';
      default:
        return 'python';
    }
  }

  function sourceHint(lang) {
    switch (normalizeLang(lang)) {
      case 'nodejs':
        return 'Must define <code>function execute(input)</code>.';
      case 'go':
        return 'Must define <code>func Execute(input map[string]interface{}) (interface{}, error)</code>.';
      default:
        return 'Must define <code>def execute(input: dict) -&gt; dict</code>.';
    }
  }

  function defaultSource(lang) {
    return DEFAULT_SOURCES[normalizeLang(lang)] || DEFAULT_SOURCES.python;
  }

  const EDITOR_IDS = {
    cmdSchema: 'cmd-input-schema',
    cmdSource: 'cmd-source-code',
    testArgs: 'test-args-json',
  };

  async function mountCommandEditors(schemaText, sourceText, runtimeLang) {
    if (!window.GMCodeEditor) return;
    await GMCodeEditor.create('cmd_input_schema_editor', {
      id: EDITOR_IDS.cmdSchema,
      language: 'json',
      value: schemaText,
      height: '140px',
    });
    await GMCodeEditor.create('cmd_source_code_editor', {
      id: EDITOR_IDS.cmdSource,
      language: monacoLang(runtimeLang),
      value: sourceText,
      height: '320px',
    });
  }

  async function mountTestArgsEditor(value) {
    if (!window.GMCodeEditor) return;
    await GMCodeEditor.create('test_args_json_editor', {
      id: EDITOR_IDS.testArgs,
      language: 'json',
      value: value || '{}',
      height: '160px',
    });
  }

  function editorValue(id) {
    return window.GMCodeEditor ? GMCodeEditor.getValue(id) : '';
  }

  function escapeHtml(s) {
    if (!s) return '';
    const d = document.createElement('div');
    d.textContent = s;
    return d.innerHTML;
  }

  function pgText(v) {
    if (v == null) return '';
    if (typeof v === 'string') return v;
    if (v.Valid === false) return '';
    return v.String || '';
  }

  function mcpServerId(sb) {
    const id = sb?.mcpServerId ?? sb?.mcp_server_id;
    if (!id) return '';
    if (typeof id === 'string') return id;
    return id.UUID || id.uuid || '';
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

  function egressFromConfig(cfg) {
    const mode = String(cfg?.egress || cfg?.egressMode || '').toLowerCase();
    if (mode === 'internal' || mode === 'none' || mode === 'cluster') return 'internal';
    if (mode === 'web') return 'web';
    if (cfg?.egress_https === false || cfg?.egressHttps === false) return 'internal';
    return 'web';
  }

  function schemaToText(schema) {
    if (!schema) return JSON.stringify({ type: 'object', properties: {} }, null, 2);
    if (typeof schema === 'string') {
      try {
        return JSON.stringify(JSON.parse(schema), null, 2);
      } catch {
        return schema;
      }
    }
    try {
      return JSON.stringify(schema, null, 2);
    } catch {
      return '{"type":"object"}';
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

  function rowActionsMenu(menuKey, items) {
    const body = items
      .map((item) => {
        if (item.divider) return '<div class="gm-user-menu__divider" role="separator"></div>';
        const danger = item.danger ? ' gm-user-menu__item--danger' : '';
        const attrs = [
          `data-menu-action="${escapeHtml(item.action)}"`,
          `data-menu-key="${escapeHtml(menuKey)}"`,
        ];
        if (item.sandboxId) attrs.push(`data-sandbox-id="${escapeHtml(item.sandboxId)}"`);
        if (item.commandId) attrs.push(`data-command-id="${escapeHtml(item.commandId)}"`);
        return `<button type="button" class="gm-user-menu__item${danger}" role="menuitem" ${attrs.join(' ')}>${escapeHtml(item.label)}</button>`;
      })
      .join('');
    return `<div class="gm-row-actions">
      <button type="button" class="btn-ghost btn-sm gm-row-actions__trigger" aria-haspopup="menu" aria-expanded="false" data-menu-trigger="${escapeHtml(menuKey)}">
        Actions <span aria-hidden="true">▾</span>
      </button>
      <div class="gm-row-actions__dropdown gm-row-actions__panel" role="menu" hidden data-menu-dropdown="${escapeHtml(menuKey)}">${body}</div>
    </div>`;
  }

  function sandboxActionsMenu(sbId) {
    return rowActionsMenu(`sb-${sbId}`, [
      { label: 'Edit sandbox', action: 'edit-sb', sandboxId: sbId },
      { label: 'Manage commands', action: 'commands', sandboxId: sbId },
      { label: 'Deploy', action: 'deploy', sandboxId: sbId },
      { divider: true },
      { label: 'Publish snapshot', action: 'publish', sandboxId: sbId },
      { label: 'Restart pod', action: 'restart', sandboxId: sbId },
      { label: 'View logs', action: 'logs', sandboxId: sbId },
      { label: 'Stop (scale to 0)', action: 'stop', sandboxId: sbId },
      { divider: true },
      { label: 'Delete sandbox', action: 'delete-sb', sandboxId: sbId, danger: true },
    ]);
  }

  function commandActionsMenu(sandboxId, commandId) {
    return rowActionsMenu(`cmd-${sandboxId}-${commandId}`, [
      { label: 'Edit command', action: 'edit-cmd', sandboxId, commandId },
      { label: 'Test command', action: 'test-cmd', sandboxId, commandId },
      { label: 'Create MCP tool', action: 'tool-cmd', sandboxId, commandId },
      { divider: true },
      { label: 'Delete command', action: 'delete-cmd', sandboxId, commandId, danger: true },
    ]);
  }

  function resetActionMenuDropdown(dropdown) {
    if (!dropdown) return;
    dropdown.hidden = true;
    dropdown.classList.remove('gm-row-actions__dropdown--open');
    dropdown.style.top = '';
    dropdown.style.left = '';
    dropdown.style.maxHeight = '';
    dropdown.style.overflowY = '';
  }

  function positionActionMenuDropdown(trigger, dropdown) {
    dropdown.hidden = false;
    dropdown.classList.add('gm-row-actions__dropdown--open');
    const rect = trigger.getBoundingClientRect();
    const gap = 4;
    const margin = 8;
    const menuWidth = dropdown.offsetWidth || 192;
    const menuHeight = dropdown.offsetHeight || 200;
    let top = rect.bottom + gap;
    let left = rect.right - menuWidth;
    if (top + menuHeight > window.innerHeight - margin) {
      top = Math.max(margin, rect.top - menuHeight - gap);
    }
    if (left < margin) left = margin;
    if (left + menuWidth > window.innerWidth - margin) {
      left = window.innerWidth - menuWidth - margin;
    }
    dropdown.style.top = `${top}px`;
    dropdown.style.left = `${left}px`;
    const spaceBelow = window.innerHeight - top - margin;
    if (menuHeight > spaceBelow) {
      dropdown.style.maxHeight = `${Math.max(120, spaceBelow)}px`;
      dropdown.style.overflowY = 'auto';
    } else {
      dropdown.style.maxHeight = '';
      dropdown.style.overflowY = '';
    }
  }

  function closeAllActionMenus() {
    document.querySelectorAll('[data-menu-dropdown]').forEach((el) => resetActionMenuDropdown(el));
    document.querySelectorAll('[data-menu-trigger]').forEach((el) => {
      el.setAttribute('aria-expanded', 'false');
    });
  }

  function toggleActionMenu(menuKey) {
    const dropdown = document.querySelector(`[data-menu-dropdown="${menuKey}"]`);
    const trigger = document.querySelector(`[data-menu-trigger="${menuKey}"]`);
    const willOpen = dropdown?.hidden !== false;
    closeAllActionMenus();
    if (willOpen && dropdown && trigger) {
      positionActionMenuDropdown(trigger, dropdown);
      trigger.setAttribute('aria-expanded', 'true');
    }
  }

  function dispatchMenuAction(btn) {
    const action = btn.dataset.menuAction;
    const sandboxId = btn.dataset.sandboxId;
    const commandId = btn.dataset.commandId;
    switch (action) {
      case 'edit-sb':
        openSandboxModal(sandboxId);
        break;
      case 'commands':
        openCommandsModal(sandboxId);
        break;
      case 'deploy':
        openDeployModal(sandboxId);
        break;
      case 'publish':
        publishSandbox(sandboxId);
        break;
      case 'restart':
        restartSandbox(sandboxId);
        break;
      case 'logs':
        showLogs(sandboxId);
        break;
      case 'stop':
        stopSandbox(sandboxId);
        break;
      case 'delete-sb':
        deleteSandbox(sandboxId);
        break;
      case 'edit-cmd':
        openCommandFormModal(sandboxId, commandId);
        break;
      case 'test-cmd':
        openTestCommandModal(sandboxId, commandId);
        break;
      case 'tool-cmd':
        openToolWizardModal(sandboxId, commandId);
        break;
      case 'delete-cmd':
        deleteCommand(sandboxId, commandId);
        break;
      default:
        break;
    }
  }

  function wireActionMenus() {
    document.addEventListener('click', (e) => {
      const trigger = e.target.closest('[data-menu-trigger]');
      if (trigger) {
        e.stopPropagation();
        toggleActionMenu(trigger.dataset.menuTrigger);
        return;
      }
      const item = e.target.closest('[data-menu-action]');
      if (item) {
        e.stopPropagation();
        closeAllActionMenus();
        dispatchMenuAction(item);
        return;
      }
      closeAllActionMenus();
    });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') closeAllActionMenus();
    });
    window.addEventListener('scroll', closeAllActionMenus, true);
    window.addEventListener('resize', closeAllActionMenus);
  }

  function getSandboxFilters() {
    const root = document.querySelector('[data-sb-filters]');
    if (!root) return { name: '', status: 'all', published: 'all' };
    return {
      name: (root.querySelector('[data-sb-filter="name"]')?.value || '').trim().toLowerCase(),
      status: root.querySelector('[data-sb-filter="status"]')?.value || 'all',
      published: root.querySelector('[data-sb-filter="published"]')?.value || 'all',
    };
  }

  function sandboxMatchesFilters(sb, f) {
    if (f.name && !(sb.name || '').toLowerCase().includes(f.name)) return false;
    const status = sb.status || 'draft';
    if (f.status !== 'all' && status !== f.status) return false;
    const pub = sb.publishedAt || sb.published_at;
    const isPublished = Boolean(pub);
    if (f.published === 'yes' && !isPublished) return false;
    if (f.published === 'no' && isPublished) return false;
    return true;
  }

  function filteredSandboxes() {
    const f = getSandboxFilters();
    return sandboxesCache.filter((sb) => sandboxMatchesFilters(sb, f));
  }

  function updateSandboxSummary(shown, total) {
    const el = document.querySelector('[data-sb-summary]');
    if (!el) return;
    el.textContent = shown === total ? `${total} sandbox${total === 1 ? '' : 'es'}` : `${shown} of ${total} sandboxes`;
  }

  function wireSandboxFilters() {
    const root = document.querySelector('[data-sb-filters]');
    if (!root) return;
    root.querySelectorAll('[data-sb-filter]').forEach((el) => {
      el.addEventListener('input', () => renderSandboxes());
      el.addEventListener('change', () => renderSandboxes());
    });
  }

  function statusBadge(status) {
    const map = {
      running: 'badge-success',
      deploying: 'badge-warning',
      failed: 'badge-danger',
      stopped: 'badge-ghost',
      draft: 'badge-info',
    };
    const cls = map[status] || 'badge-info';
    return `<span class="badge ${cls}">${escapeHtml(status || 'draft')}</span>`;
  }

  async function loadMcpServers() {
    const res = await fetch('/api/v1/mcp/servers', { credentials: 'include' });
    mcpCache = res.ok ? await res.json() : [];
    if (!Array.isArray(mcpCache)) mcpCache = [];
  }

  async function loadAgents() {
    const res = await fetch('/api/v1/agents', { credentials: 'include' });
    agentsCache = res.ok ? await res.json() : [];
    if (!Array.isArray(agentsCache)) agentsCache = [];
  }

  function resolveMcpServerName(sb) {
    const linkedId = mcpServerId(sb);
    const linked = mcpCache.find((m) => m.id === linkedId);
    if (linked?.name) return linked.name;
    return sb?.name || '';
  }

  async function loadSandboxes() {
    const [sbRes, rtRes] = await Promise.all([
      fetch('/api/v1/sandboxes', { credentials: 'include' }),
      fetch('/api/v1/sandboxes/runtime-stats', { credentials: 'include' }),
    ]);
    sandboxesCache = sbRes.ok ? await sbRes.json() : [];
    if (!Array.isArray(sandboxesCache)) sandboxesCache = [];
    runtimeBySandbox = {};
    if (rtRes.ok) {
      const stats = await rtRes.json();
      if (Array.isArray(stats)) {
        for (const row of stats) {
          const id = row.sandboxId || row.sandbox_id;
          if (id) runtimeBySandbox[id] = row;
        }
      }
    }
    commandsBySandbox = {};
    await Promise.all(
      sandboxesCache.map(async (sb) => {
        const r = await fetch(`/api/v1/sandboxes/${sb.id}/commands`, { credentials: 'include' });
        commandsBySandbox[sb.id] = r.ok ? await r.json() : [];
      })
    );
  }

  function formatCPU(milli) {
    if (milli == null || milli <= 0) return '—';
    if (milli >= 1000) return (milli / 1000).toFixed(2) + ' cores';
    return milli + 'm';
  }

  function formatMem(bytes) {
    if (bytes == null || bytes <= 0) return '—';
    const mib = bytes / (1024 * 1024);
    if (mib >= 1024) return (mib / 1024).toFixed(1) + ' Gi';
    if (mib < 0.1) return '<1 Mi';
    return mib.toFixed(mib < 10 ? 1 : 0) + ' Mi';
  }

  function formatPercent(value) {
    if (value == null || value === '' || !Number.isFinite(Number(value))) return '—';
    return `${Number(value).toFixed(1)}%`;
  }

  function loadLevelClass(pct) {
    const n = Number(pct);
    if (!Number.isFinite(n)) return 'text-[var(--text-muted)]';
    if (n >= 90) return 'text-red-600 font-semibold';
    if (n >= 75) return 'text-amber-600 font-medium';
    if (n >= 50) return 'text-[var(--text)] font-medium';
    return 'text-[var(--text-muted)]';
  }

  function loadBarColor(pct) {
    const n = Number(pct);
    if (!Number.isFinite(n)) return 'bg-[var(--border)]';
    if (n >= 90) return 'bg-red-500';
    if (n >= 75) return 'bg-amber-500';
    return 'bg-[var(--accent)]';
  }

  function formatRuntimeCell(stats) {
    if (!stats) {
      return '<span class="text-[var(--text-muted)]">—</span>';
    }
    const podsTotal = stats.podsTotal ?? stats.pods_total ?? 0;
    const podsReady = stats.podsReady ?? stats.pods_ready ?? 0;
    if (podsTotal === 0) {
      return '<span class="text-[var(--text-muted)]">no pods</span>';
    }
    const metricsOk = stats.metricsAvailable ?? stats.metrics_available;
    const cpuPct = stats.cpuPercent ?? stats.cpu_percent;
    const memPct = stats.memoryPercent ?? stats.memory_percent;
    const cpuUse = stats.cpuMillicores ?? stats.cpu_millicores;
    const memUse = stats.memoryBytes ?? stats.memory_bytes;
    const cpuLim = stats.cpuLimitMillicores ?? stats.cpu_limit_millicores;
    const memLim = stats.memoryLimitBytes ?? stats.memory_limit_bytes;
    const podLine = `<div class="text-xs text-[var(--text-muted)]">${podsReady}/${podsTotal} pod${podsTotal === 1 ? '' : 's'}</div>`;

    if (!metricsOk) {
      return podLine + '<div class="text-xs text-[var(--text-muted)]">metrics unavailable</div>';
    }

    const cpuPctNum = Number(cpuPct);
    const memPctNum = Number(memPct);
    const hasPct = Number.isFinite(cpuPctNum) || Number.isFinite(memPctNum);
    const overload = (Number.isFinite(cpuPctNum) && cpuPctNum >= 85) || (Number.isFinite(memPctNum) && memPctNum >= 85);
    const tip = `CPU ${formatCPU(cpuUse)} / ${formatCPU(cpuLim)} · RAM ${formatMem(memUse)} / ${formatMem(memLim)}`;

    if (!hasPct) {
      return `<div class="text-xs text-[var(--text-muted)]" title="${escapeHtml(tip)}">limits unknown</div>${podLine}`;
    }

    const cpuLabel = Number.isFinite(cpuPctNum) ? formatPercent(cpuPctNum) : '—';
    const memLabel = Number.isFinite(memPctNum) ? formatPercent(memPctNum) : '—';
    const cpuBarW = Number.isFinite(cpuPctNum) ? Math.min(cpuPctNum, 100) : 0;
    const memBarW = Number.isFinite(memPctNum) ? Math.min(memPctNum, 100) : 0;
    const badge = overload ? ' <span class="badge badge-danger ml-1">hot</span>' : '';

    return `<div class="space-y-1.5 min-w-[9rem]" title="${escapeHtml(tip)}">
      <div class="flex items-center justify-between gap-2 text-xs tabular-nums">
        <span class="text-[var(--text-muted)]">CPU</span>
        <span class="${loadLevelClass(cpuPctNum)}">${cpuLabel}${Number.isFinite(cpuPctNum) && cpuPctNum > 100 ? ' +' : ''}</span>
      </div>
      <div class="h-1.5 rounded bg-[var(--surface-muted)] overflow-hidden"><div class="h-full ${loadBarColor(cpuPctNum)}" style="width:${cpuBarW}%"></div></div>
      <div class="flex items-center justify-between gap-2 text-xs tabular-nums">
        <span class="text-[var(--text-muted)]">RAM</span>
        <span class="${loadLevelClass(memPctNum)}">${memLabel}${Number.isFinite(memPctNum) && memPctNum > 100 ? ' +' : ''}</span>
      </div>
      <div class="h-1.5 rounded bg-[var(--surface-muted)] overflow-hidden"><div class="h-full ${loadBarColor(memPctNum)}" style="width:${memBarW}%"></div></div>
      ${podLine}${badge}
    </div>`;
  }

  function formatCommandsCell(sbId, cmds) {
    if (!cmds || !cmds.length) {
      return `<button type="button" class="text-[var(--text-muted)] text-sm hover:underline" data-open-cmd-new="${escapeHtml(sbId)}">none — add</button>`;
    }
    return cmds
      .map((c) => {
        const off = c.enabled === false;
        const cls = off ? 'badge-ghost opacity-60' : 'badge-info';
        const title = escapeHtml(pgText(c.description) || c.name);
        return `<button type="button" class="badge ${cls} mr-1 mb-1 cursor-pointer hover:underline" title="${title}" data-open-cmd="${escapeHtml(sbId)}" data-cmd-id="${escapeHtml(c.id)}"><code>${escapeHtml(c.name)}</code></button>`;
      })
      .join('');
  }

  function renderSandboxes() {
    const tbody = document.getElementById('sandboxes-list');
    if (!tbody) return;
    const rows = filteredSandboxes();
    updateSandboxSummary(rows.length, sandboxesCache.length);
    if (!rows.length) {
      tbody.innerHTML =
        '<tr><td colspan="5" class="gm-table__td text-[var(--text-muted)]">' +
        (sandboxesCache.length ? 'No sandboxes match the filters.' : 'No sandboxes. Create one or run seed.') +
        '</td></tr>';
      return;
    }
    tbody.innerHTML = rows
      .map((sb) => {
        const cmds = commandsBySandbox[sb.id] || [];
        const cfg = parseConfig(sb.config);
        const pub = sb.publishedAt || sb.published_at;
        const status = sb.status || 'draft';
        const k8s = cfg.k8s_name || cfg.k8sName || '';
        const replicas = configReplicas(cfg);
        const runtime = formatRuntimeCell(runtimeBySandbox[sb.id]);
        const commands = formatCommandsCell(sb.id, cmds);
        const k8sLine = k8s
          ? `<div class="text-xs text-[var(--text-muted)] font-mono">${escapeHtml(k8s)}</div>`
          : '';
        return `<tr class="gm-table__tr">
          <td class="gm-table__td">
            <div class="font-medium">${escapeHtml(sb.name)} <span class="badge badge-ghost text-xs ml-1">${escapeHtml(normalizeLang(sb.runtimeLanguage || sb.runtime_language || 'python'))}</span></div>
            ${k8sLine}
            <div class="text-xs text-[var(--text-muted)]">${replicas} replica${replicas === 1 ? '' : 's'} configured</div>
          </td>
          <td class="gm-table__td">${statusBadge(status)}${pub ? ' <span class="text-xs text-[var(--text-muted)]">published</span>' : ''}</td>
          <td class="gm-table__td text-sm">${runtime}</td>
          <td class="gm-table__td text-sm">${commands}</td>
          <td class="gm-table__td text-right">${sandboxActionsMenu(sb.id)}</td>
        </tr>`;
      })
      .join('');
    tbody.querySelectorAll('[data-open-cmd]').forEach((b) =>
      b.addEventListener('click', () => openCommandFormModal(b.dataset.openCmd, b.dataset.cmdId))
    );
    tbody.querySelectorAll('[data-open-cmd-new]').forEach((b) =>
      b.addEventListener('click', () => openCommandFormModal(b.dataset.openCmdNew))
    );
  }

  function openSandboxModal(id) {
    document.getElementById('sandboxForm')?.reset();
    const titleEl = document.querySelector('#sandboxModal .gm-modal__title');
    const submitBtn = document.getElementById('sb_submit_btn');
    if (id) {
      const sb = sandboxesCache.find((s) => s.id === id);
      if (!sb) return;
      if (titleEl) titleEl.textContent = 'Edit sandbox';
      if (submitBtn) submitBtn.textContent = 'Save';
      document.getElementById('sb_id').value = sb.id;
      document.getElementById('sb_name').value = sb.name;
      document.getElementById('sb_runtime_language').value = normalizeLang(
        sb.runtimeLanguage || sb.runtime_language || 'python'
      );
      const cfg = parseConfig(sb.config);
      document.getElementById('sb_replicas').value = String(configReplicas(cfg));
      document.getElementById('sb_script_policy').value = cfg.script_policy || cfg.scriptPolicy || 'open';
      document.getElementById('sb_egress').value = egressFromConfig(cfg);
    } else {
      if (titleEl) titleEl.textContent = 'New sandbox';
      if (submitBtn) submitBtn.textContent = 'Create';
      document.getElementById('sb_id').value = '';
      document.getElementById('sb_runtime_language').value = 'python';
      document.getElementById('sb_replicas').value = '1';
      document.getElementById('sb_script_policy').value = 'standard';
      document.getElementById('sb_egress').value = 'internal';
    }
    window.GMModals?.sandboxModal?.open();
  }

  function sandboxPayload(sb, config, formExtras) {
    const payload = {
      name: formExtras?.name ?? sb?.name ?? '',
      runtime_language: formExtras?.runtime_language
        ?? sb?.runtimeLanguage
        ?? sb?.runtime_language
        ?? 'python',
      status: sb?.status || 'draft',
      config,
    };
    const internalUrl = pgText(sb?.internalBaseUrl) || pgText(sb?.internal_base_url);
    if (internalUrl) payload.internal_base_url = internalUrl;
    const mcpId = mcpServerId(sb);
    if (mcpId) payload.mcp_server_id = mcpId;
    return payload;
  }

  async function saveSandbox(e) {
    e.preventDefault();
    const id = document.getElementById('sb_id').value.trim();
    const name = document.getElementById('sb_name').value.trim();
    const runtimeLanguage = normalizeLang(document.getElementById('sb_runtime_language').value);
    const replicas = parseInt(document.getElementById('sb_replicas').value || '1', 10);
    const config = { replicas: Number.isFinite(replicas) ? replicas : 1 };
    if (id) {
      const sb = sandboxesCache.find((s) => s.id === id);
      const existing = parseConfig(sb?.config);
      const prevK8s = existing.k8s_name || existing.k8sName;
      if (prevK8s) config.k8s_name = prevK8s;
      if (existing.resources) config.resources = existing.resources;
      if (existing.image) config.image = existing.image;
    }
    config.script_policy = document.getElementById('sb_script_policy').value || 'standard';
    config.egress = document.getElementById('sb_egress').value === 'web' ? 'web' : 'internal';
    const body = sandboxPayload(id ? sandboxesCache.find((s) => s.id === id) : null, config, {
      name,
      runtime_language: runtimeLanguage,
    });
    const url = id ? `/api/v1/sandboxes/${id}` : '/api/v1/sandboxes';
    const method = id ? 'PUT' : 'POST';
    const res = await fetch(url, {
      method,
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert((id ? 'Save' : 'Create') + ' failed: ' + (err.error || res.status));
      return;
    }
    window.GMModals?.sandboxModal?.close();
    await refresh();
  }

  async function deleteSandbox(id) {
    const sb = (state.sandboxes || []).find((s) => String(s.id) === String(id));
    const name = sb?.name || 'this sandbox';
    const cmds = (commandsBySandbox[id] || []).length;
    const published = !!(sb?.publishedSnapshot || sb?.published_snapshot);
    if (
      !(await window.sofiaConfirm?.({
        title: 'Delete sandbox',
        message:
          `Delete “${name}”? ` +
          (cmds ? `This removes ${cmds} command(s)` + (published ? ' and the published MCP snapshot' : '') + '. ' : '') +
          'If deployed, the Kubernetes Deployment, Service and ConfigMap will also be deleted. This cannot be undone.',
        danger: true,
        confirmText: 'Delete',
      }))
    ) {
      return;
    }
    const res = await fetch(`/api/v1/sandboxes/${id}`, { method: 'DELETE', credentials: 'include' });
    if (!res.ok) alert('Delete failed');
    await refresh();
  }

  async function publishSandbox(id) {
    const cmds = commandsBySandbox[id] || [];
    const ok = await window.sofiaConfirm?.({
      title: 'Publish sandbox',
      message: `Publish ${cmds.length} command(s) so MCP pods reload from the API (~30s)?`,
      confirmText: 'Publish',
    });
    if (!ok) return;
    const res = await fetch(`/api/v1/sandboxes/${id}/publish`, { method: 'POST', credentials: 'include' });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert('Publish failed: ' + (err.error || res.status));
      return;
    }
    await refresh();
  }

  function configReplicas(cfg) {
    const n = cfg?.replicas;
    return Number.isFinite(Number(n)) ? Number(n) : 1;
  }

  function mergeDeployConfig(existing, form) {
    const merged = { ...existing };
    merged.replicas = form.replicas;
    const resources = { ...(existing.resources || {}) };
    const requests = { ...(resources.requests || {}) };
    const limits = { ...(resources.limits || {}) };
    if (form.cpuRequest) requests.cpu = form.cpuRequest;
    if (form.memRequest) requests.memory = form.memRequest;
    if (form.cpuLimit) limits.cpu = form.cpuLimit;
    if (form.memLimit) limits.memory = form.memLimit;
    if (Object.keys(requests).length) resources.requests = requests;
    if (Object.keys(limits).length) resources.limits = limits;
    if (Object.keys(resources).length) merged.resources = resources;
    return merged;
  }

  function openDeployModal(id) {
    const sb = sandboxesCache.find((s) => s.id === id);
    if (!sb) return;
    const cfg = parseConfig(sb.config);
    const res = cfg.resources || {};
    const req = res.requests || {};
    const lim = res.limits || {};

    document.getElementById('deploy_sb_id').value = id;
    document.getElementById('deploy_sb_label').textContent = sb.name;
    document.getElementById('deploy_replicas').value = String(configReplicas(cfg));
    document.getElementById('deploy_cpu_limit').value = lim.cpu || '500m';
    document.getElementById('deploy_mem_limit').value = lim.memory || '256Mi';
    document.getElementById('deploy_cpu_request').value = req.cpu || '50m';
    document.getElementById('deploy_mem_request').value = req.memory || '64Mi';
    window.GMModals?.deployModal?.open();
  }

  async function submitDeploy(e) {
    e.preventDefault();
    const id = document.getElementById('deploy_sb_id').value;
    const sb = sandboxesCache.find((s) => s.id === id);
    if (!sb) return;

    const replicas = parseInt(document.getElementById('deploy_replicas').value || '1', 10);
    if (!Number.isFinite(replicas) || replicas < 0 || replicas > 10) {
      alert('Replicas must be between 0 and 10');
      return;
    }

    const form = {
      replicas,
      cpuLimit: document.getElementById('deploy_cpu_limit').value.trim(),
      memLimit: document.getElementById('deploy_mem_limit').value.trim(),
      cpuRequest: document.getElementById('deploy_cpu_request').value.trim(),
      memRequest: document.getElementById('deploy_mem_request').value.trim(),
    };
    const config = mergeDeployConfig(parseConfig(sb.config), form);

    const submitBtn = document.getElementById('deploy_submit_btn');
    if (submitBtn) {
      submitBtn.disabled = true;
      submitBtn.textContent = 'Deploying…';
    }

    try {
      const putRes = await fetch(`/api/v1/sandboxes/${id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify(sandboxPayload(sb, config)),
      });
      if (!putRes.ok) {
        const err = await putRes.json().catch(() => ({}));
        alert('Save config failed: ' + (err.error || putRes.status));
        return;
      }

      const res = await fetch(`/api/v1/sandboxes/${id}/deploy`, { method: 'POST', credentials: 'include' });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        alert('Deploy failed: ' + (data.error || res.status));
        await refresh();
        return;
      }
      window.GMModals?.deployModal?.close();
      await refresh();
    } finally {
      if (submitBtn) {
        submitBtn.disabled = false;
        submitBtn.textContent = 'Deploy';
      }
    }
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
    else await refresh();
  }

  async function showLogs(id) {
    const pre = document.getElementById('logs-content');
    if (pre) pre.textContent = 'Loading…';
    window.GMModals?.logsModal?.open();
    const res = await fetch(`/api/v1/sandboxes/${id}/logs?tail=300`, { credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (pre) pre.textContent = res.ok ? data.logs || '' : 'Failed: ' + (data.error || res.status);
  }

  function openCommandsModal(sandboxId) {
    const sb = sandboxesCache.find((s) => s.id === sandboxId);
    if (!sb) return;
    document.getElementById('cmds_sandbox_id').value = sandboxId;
    document.getElementById('cmds_sandbox_label').textContent = sb.name;
    renderCommandsList(sandboxId);
    window.GMModals?.commandsModal?.open();
  }

  function renderCommandsList(sandboxId) {
    const tbody = document.getElementById('commands-list');
    if (!tbody) return;
    const cmds = commandsBySandbox[sandboxId] || [];
    if (!cmds.length) {
      tbody.innerHTML =
        '<tr><td colspan="3" class="gm-table__td text-[var(--text-muted)]">No commands yet.</td></tr>';
      return;
    }
    tbody.innerHTML = cmds
      .map((c) => {
        const timeout = c.executionTimeoutSec ?? c.execution_timeout_sec ?? 30;
        const off = c.enabled === false;
        const desc = pgText(c.description);
        return `<tr class="gm-table__tr">
          <td class="gm-table__td">
            <div class="font-mono font-medium">${escapeHtml(c.name)}${off ? ' <span class="badge badge-ghost text-xs">disabled</span>' : ''}</div>
            ${desc ? `<div class="text-xs text-[var(--text-muted)]">${escapeHtml(desc)}</div>` : ''}
          </td>
          <td class="gm-table__td text-sm">${timeout}s</td>
          <td class="gm-table__td text-right">${commandActionsMenu(sandboxId, c.id)}</td>
        </tr>`;
      })
      .join('');
  }

  async function openCommandFormModal(sandboxId, commandId) {
    document.getElementById('commandForm')?.reset();
    document.getElementById('cmd_sandbox_id').value = sandboxId;
    const sb = sandboxesCache.find((s) => s.id === sandboxId);
    const runtimeLang = normalizeLang(sb?.runtimeLanguage || sb?.runtime_language || 'python');
    const hint = document.getElementById('cmd_source_hint');
    if (hint) hint.innerHTML = sourceHint(runtimeLang);
    const label = document.getElementById('cmd_source_label');
    if (label) {
      const names = { python: 'Python', nodejs: 'JavaScript', go: 'Go' };
      label.textContent = `Source code (${names[runtimeLang] || runtimeLang})`;
    }
    const titleEl = document.querySelector('#commandFormModal .gm-modal__title');
    let schemaText;
    let sourceText;
    if (commandId) {
      const cmd = (commandsBySandbox[sandboxId] || []).find((c) => c.id === commandId);
      if (!cmd) return;
      if (titleEl) titleEl.textContent = 'Edit command';
      document.getElementById('cmd_id').value = cmd.id;
      document.getElementById('cmd_name').value = cmd.name;
      document.getElementById('cmd_description').value = pgText(cmd.description);
      document.getElementById('cmd_enabled').checked = cmd.enabled !== false;
      document.getElementById('cmd_timeout_sec').value = String(cmd.executionTimeoutSec ?? cmd.execution_timeout_sec ?? 30);
      schemaText = schemaToText(cmd.inputSchema ?? cmd.input_schema);
      sourceText = cmd.sourceCode || cmd.source_code || defaultSource(runtimeLang);
    } else {
      if (titleEl) titleEl.textContent = 'New command';
      document.getElementById('cmd_id').value = '';
      document.getElementById('cmd_enabled').checked = true;
      document.getElementById('cmd_timeout_sec').value = '30';
      schemaText = JSON.stringify({ type: 'object', properties: {} }, null, 2);
      sourceText = defaultSource(runtimeLang);
    }
    window.GMModals?.commandFormModal?.open();
    await mountCommandEditors(schemaText, sourceText, runtimeLang);
  }

  function setCmdFormFeedback(err, ok) {
    const errEl = document.getElementById('cmd_form_error');
    const okEl = document.getElementById('cmd_form_ok');
    if (errEl) {
      errEl.textContent = err || '';
      errEl.classList.toggle('hidden', !err);
    }
    if (okEl) {
      okEl.textContent = ok || '';
      okEl.classList.toggle('hidden', !ok);
    }
  }

  async function validateCommandSource(sandboxId, sourceCode, runtimeLang) {
    setCmdFormFeedback('', '');
    if (!sourceCode.trim()) {
      setCmdFormFeedback('Source code is required', '');
      return false;
    }
    const res = await fetch(`/api/v1/sandboxes/${sandboxId}/commands/validate`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({
        name: document.getElementById('cmd_name')?.value.trim() || 'draft',
        source_code: sourceCode,
        source_language: runtimeLang,
      }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      setCmdFormFeedback(data.error || 'Validation failed', '');
      return false;
    }
    setCmdFormFeedback('', `Code looks good for script_policy=${data.script_policy || 'open'} (${data.language || runtimeLang}).`);
    return true;
  }

  async function saveCommand(e) {
    e.preventDefault();
    const sandboxId = document.getElementById('cmd_sandbox_id').value;
    const cmdId = document.getElementById('cmd_id').value.trim();
    const name = document.getElementById('cmd_name').value.trim();
    const sb = sandboxesCache.find((s) => s.id === sandboxId);
    const runtimeLang = normalizeLang(sb?.runtimeLanguage || sb?.runtime_language || 'python');
    let inputSchema;
    const schemaRaw = editorValue(EDITOR_IDS.cmdSchema);
    const sourceCode = editorValue(EDITOR_IDS.cmdSource);
    try {
      inputSchema = JSON.parse(schemaRaw || '{}');
    } catch {
      setCmdFormFeedback('Invalid input_schema JSON', '');
      return;
    }
    const ok = await validateCommandSource(sandboxId, sourceCode, runtimeLang);
    if (!ok) return;
    const body = {
      name,
      description: document.getElementById('cmd_description').value.trim(),
      enabled: document.getElementById('cmd_enabled').checked,
      execution_timeout_sec: parseInt(document.getElementById('cmd_timeout_sec').value || '30', 10),
      input_schema: inputSchema,
      source_code: sourceCode,
      source_language: runtimeLang,
    };
    const url = cmdId
      ? `/api/v1/sandboxes/${sandboxId}/commands/${cmdId}`
      : `/api/v1/sandboxes/${sandboxId}/commands`;
    const res = await fetch(url, {
      method: cmdId ? 'PUT' : 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      setCmdFormFeedback('Save command failed: ' + (err.error || res.status), '');
      return;
    }
    const payload = await res.json().catch(() => ({}));
    const synced = payload.syncedTools ?? payload.synced_tools ?? 0;
    const syncErr = payload.syncError ?? payload.sync_error;
    window.GMModals?.commandFormModal?.close();
    await refresh();
    renderCommandsList(sandboxId);
    if (synced > 0) {
      setCmdFormFeedback('', `Command saved. Updated ${synced} linked MCP tool${synced === 1 ? '' : 's'}.`);
    }
    if (syncErr) {
      setCmdFormFeedback('Command saved, but tool sync failed: ' + syncErr, '');
    }
  }

  async function deleteCommand(sandboxId, commandId) {
    if (!(await window.sofiaConfirm?.({ message: 'Delete this command?', danger: true }))) return;
    const res = await fetch(`/api/v1/sandboxes/${sandboxId}/commands/${commandId}`, {
      method: 'DELETE',
      credentials: 'include',
    });
    if (!res.ok) {
      alert('Delete failed');
      return;
    }
    await refresh();
    renderCommandsList(sandboxId);
  }

  async function openTestCommandModal(sandboxId, commandId) {
    const cmd = (commandsBySandbox[sandboxId] || []).find((c) => c.id === commandId);
    if (!cmd) return;
    document.getElementById('test_sandbox_id').value = sandboxId;
    document.getElementById('test_command_id').value = commandId;
    document.getElementById('test_command_label').textContent = cmd.name;
    const pre = document.getElementById('test_result');
    if (pre) {
      pre.textContent = '';
      pre.classList.add('hidden');
    }
    window.GMModals?.testCommandModal?.open();
    await mountTestArgsEditor('{}');
  }

  async function runTestCommand() {
    const sandboxId = document.getElementById('test_sandbox_id').value;
    const commandId = document.getElementById('test_command_id').value;
    let args;
    try {
      args = JSON.parse(editorValue(EDITOR_IDS.testArgs) || '{}');
    } catch {
      alert('Invalid arguments JSON');
      return;
    }
    const btn = document.getElementById('test_run_btn');
    const pre = document.getElementById('test_result');
    if (btn) {
      btn.disabled = true;
      btn.textContent = 'Running…';
    }
    if (pre) {
      pre.textContent = 'Invoking MCP…';
      pre.classList.remove('hidden');
    }
    try {
      const res = await fetch(`/api/v1/sandboxes/${sandboxId}/commands/${commandId}/test`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ arguments: args }),
      });
      const data = await res.json().catch(() => ({}));
      if (pre) {
        if (res.ok) {
          const text = data.result ?? JSON.stringify(data, null, 2);
          pre.textContent = typeof text === 'string' ? text : JSON.stringify(text, null, 2);
        } else {
          pre.textContent = 'Error: ' + (data.error || res.status);
        }
      }
    } finally {
      if (btn) {
        btn.disabled = false;
        btn.textContent = 'Run test';
      }
    }
  }

  function fillAgentCheckboxes(containerId) {
    const el = document.getElementById(containerId);
    if (!el) return;
    if (!agentsCache.length) {
      el.innerHTML = '<p class="text-[var(--text-muted)]">No agents found.</p>';
      return;
    }
    el.innerHTML = agentsCache
      .map(
        (a) =>
          `<label class="flex items-center gap-2"><input type="checkbox" class="wiz-agent-cb rounded" value="${escapeHtml(a.id)}" /> ${escapeHtml(a.name)}</label>`
      )
      .join('');
  }

  function openToolWizardModal(sandboxId, commandId) {
    const sb = sandboxesCache.find((s) => s.id === sandboxId);
    const cmd = (commandsBySandbox[sandboxId] || []).find((c) => c.id === commandId);
    if (!sb || !cmd) return;
    document.getElementById('toolWizardForm')?.reset();
    document.getElementById('wiz_sandbox_id').value = sandboxId;
    document.getElementById('wiz_command_id').value = commandId;
    document.getElementById('wiz_command_label').textContent = cmd.name;
    document.getElementById('wiz_tool_name').value = cmd.name;
    document.getElementById('wiz_mcp_server').value = resolveMcpServerName(sb);
    document.getElementById('wiz_mcp_tool').value = cmd.name;
    const timeout = cmd.executionTimeoutSec ?? cmd.execution_timeout_sec ?? 30;
    document.getElementById('wiz_timeout_sec').value = String(Math.max(timeout, 30));
    fillAgentCheckboxes('wiz_agents_list');
    window.GMModals?.toolWizardModal?.open();
  }

  async function assignToolToAgent(agentId, toolId) {
    const res = await fetch(`/api/v1/agents/${agentId}/tools`, { credentials: 'include' });
    const current = res.ok ? await res.json() : [];
    const ids = (Array.isArray(current) ? current : []).map((t) => t.id);
    if (!ids.includes(toolId)) ids.push(toolId);
    await fetch(`/api/v1/agents/${agentId}/tools`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({ tool_ids: ids }),
    });
  }

  async function submitToolWizard(e) {
    e.preventDefault();
    const sandboxId = document.getElementById('wiz_sandbox_id').value;
    const commandId = document.getElementById('wiz_command_id').value;
    const cmd = (commandsBySandbox[sandboxId] || []).find((c) => c.id === commandId);
    if (!cmd) return;
    let inputSchema = { type: 'object' };
    try {
      inputSchema = JSON.parse(schemaToText(cmd.inputSchema ?? cmd.input_schema));
    } catch {
      /* keep default */
    }
    const timeoutSec = Math.max(1, parseInt(document.getElementById('wiz_timeout_sec').value || '60', 10));
    const body = {
      name: document.getElementById('wiz_tool_name').value.trim(),
      tool_type: 'mcp',
      description: pgText(cmd.description) || `MCP tool ${cmd.name}`,
      enabled: true,
      config: {
        mcp_server_name: document.getElementById('wiz_mcp_server').value.trim(),
        mcp_tool_name: document.getElementById('wiz_mcp_tool').value.trim(),
        timeout_ms: timeoutSec * 1000,
        input_schema: inputSchema,
      },
    };
    const res = await fetch('/api/v1/tools', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      alert('Create tool failed: ' + (err.error || res.status));
      return;
    }
    const tool = await res.json();
    const toolId = tool.id;
    const selectedAgents = [...document.querySelectorAll('.wiz-agent-cb:checked')].map((cb) => cb.value);
    for (const agentId of selectedAgents) {
      await assignToolToAgent(agentId, toolId);
    }
    window.GMModals?.toolWizardModal?.close();
    if (selectedAgents.length) {
      alert(`Tool "${body.name}" created and assigned to ${selectedAgents.length} agent(s).`);
    } else {
      alert(`Tool "${body.name}" created. Assign it from Agents or Tools page.`);
    }
  }

  async function refreshRuntimeOnly() {
    const rtRes = await fetch('/api/v1/sandboxes/runtime-stats', { credentials: 'include' });
    if (!rtRes.ok) return;
    const stats = await rtRes.json();
    if (!Array.isArray(stats)) return;
    runtimeBySandbox = {};
    for (const row of stats) {
      const id = row.sandboxId || row.sandbox_id;
      if (id) runtimeBySandbox[id] = row;
    }
    renderSandboxes();
  }

  async function refresh() {
    await Promise.all([loadMcpServers(), loadAgents()]);
    await loadSandboxes();
    renderSandboxes();
  }

  function startAutoRefresh() {
    if (refreshTimer) clearInterval(refreshTimer);
    refreshTimer = setInterval(refreshRuntimeOnly, 30000);
  }

  document.addEventListener('DOMContentLoaded', async () => {
    wireActionMenus();
    wireSandboxFilters();
    document.querySelectorAll('[data-sb-tab-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        switchTab(btn.dataset.sbTabBtn);
        if (btn.dataset.sbTabBtn === 'invocations') {
          await window.GMToolInvocations?.loadAndRender();
        }
      });
    });
    document.getElementById('sb-new-btn')?.addEventListener('click', () => openSandboxModal());
    document.getElementById('sb-refresh-btn')?.addEventListener('click', refresh);
    document.getElementById('sandboxForm')?.addEventListener('submit', saveSandbox);
    document.getElementById('deployForm')?.addEventListener('submit', submitDeploy);
    document.getElementById('cmds_add_btn')?.addEventListener('click', () => {
      const sandboxId = document.getElementById('cmds_sandbox_id').value;
      openCommandFormModal(sandboxId, null);
    });
    document.getElementById('commandForm')?.addEventListener('submit', saveCommand);
    document.getElementById('cmd_validate_btn')?.addEventListener('click', async () => {
      const sandboxId = document.getElementById('cmd_sandbox_id').value;
      const sb = sandboxesCache.find((s) => s.id === sandboxId);
      const runtimeLang = normalizeLang(sb?.runtimeLanguage || sb?.runtime_language || 'python');
      await validateCommandSource(sandboxId, editorValue(EDITOR_IDS.cmdSource), runtimeLang);
    });
    document.getElementById('test_run_btn')?.addEventListener('click', runTestCommand);
    document.getElementById('toolWizardForm')?.addEventListener('submit', submitToolWizard);
    await refresh();
    switchTab('sandboxes');
    startAutoRefresh();
  });
})();
