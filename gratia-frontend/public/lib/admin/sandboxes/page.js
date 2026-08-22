(function () {
  'use strict';

  let sandboxesCache = [];
  let commandsBySandbox = {};
  let runtimeBySandbox = {};
  let refreshTimer = null;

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

  function sandboxActionBtn(title, iconKey, className, dataAttr, id) {
    const iconBtn = window.GMIcons?.iconBtn;
    if (iconBtn) return iconBtn(title, iconKey, className, dataAttr, id);
    return `<button type="button" class="${className}" ${dataAttr}="${escapeHtml(id)}">${escapeHtml(title)}</button>`;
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

  function formatCommandsCell(cmds) {
    if (!cmds || !cmds.length) {
      return '<span class="text-[var(--text-muted)]">none</span>';
    }
    return cmds
      .map((c) => {
        const off = c.enabled === false;
        const cls = off ? 'badge-ghost opacity-60' : 'badge-info';
        const title = escapeHtml(c.description?.String || c.description || c.name);
        return `<span class="badge ${cls} mr-1 mb-1" title="${title}"><code>${escapeHtml(c.name)}</code></span>`;
      })
      .join('');
  }

  function renderSandboxes() {
    const tbody = document.getElementById('sandboxes-list');
    if (!tbody) return;
    if (!sandboxesCache.length) {
      tbody.innerHTML =
        '<tr><td colspan="5" class="gm-table__td text-[var(--text-muted)]">No sandboxes. Create one or run seed.</td></tr>';
      return;
    }
    tbody.innerHTML = sandboxesCache
      .map((sb) => {
        const cmds = commandsBySandbox[sb.id] || [];
        const cfg = parseConfig(sb.config);
        const pub = sb.publishedAt || sb.published_at;
        const status = sb.status || 'draft';
        const k8s = cfg.k8s_name || cfg.k8sName || '';
        const replicas = configReplicas(cfg);
        const runtime = formatRuntimeCell(runtimeBySandbox[sb.id]);
        const commands = formatCommandsCell(cmds);
        return `<tr class="gm-table__tr">
          <td class="gm-table__td">
            <div class="font-medium">${escapeHtml(sb.name)}</div>
            <div class="text-xs text-[var(--text-muted)]">${escapeHtml(k8s || sb.internalBaseUrl || sb.internal_base_url || '')}</div>
            <div class="text-xs text-[var(--text-muted)]">${replicas} replica${replicas === 1 ? '' : 's'} configured</div>
          </td>
          <td class="gm-table__td"><span class="badge badge-info">${escapeHtml(status)}</span>${pub ? ' <span class="text-xs text-[var(--text-muted)]">published</span>' : ''}</td>
          <td class="gm-table__td text-sm">${runtime}</td>
          <td class="gm-table__td text-sm">${commands}</td>
          <td class="gm-table__td text-right">
            <div class="inline-flex flex-wrap justify-end gap-0.5">
              ${sandboxActionBtn('Deploy — create or update K8s MCP runner', 'deploy', 'btn-primary btn-sm', 'data-deploy-sb', sb.id)}
              ${sandboxActionBtn('Stop — scale pods to 0', 'stop', 'btn-ghost btn-sm', 'data-stop-sb', sb.id)}
              ${sandboxActionBtn('Restart MCP pod', 'restart', 'btn-ghost btn-sm', 'data-restart-sb', sb.id)}
              ${sandboxActionBtn('View pod logs', 'logs', 'btn-ghost btn-sm', 'data-logs-sb', sb.id)}
              ${sandboxActionBtn('Publish command snapshot (pods reload ~30s)', 'publish', 'btn-ghost btn-sm', 'data-pub-sb', sb.id)}
            </div>
          </td>
        </tr>`;
      })
      .join('');

    tbody.querySelectorAll('[data-deploy-sb]').forEach((b) => b.addEventListener('click', () => openDeployModal(b.dataset.deploySb)));
    tbody.querySelectorAll('[data-stop-sb]').forEach((b) => b.addEventListener('click', () => stopSandbox(b.dataset.stopSb)));
    tbody.querySelectorAll('[data-restart-sb]').forEach((b) => b.addEventListener('click', () => restartSandbox(b.dataset.restartSb)));
    tbody.querySelectorAll('[data-logs-sb]').forEach((b) => b.addEventListener('click', () => showLogs(b.dataset.logsSb)));
    tbody.querySelectorAll('[data-pub-sb]').forEach((b) => b.addEventListener('click', () => publishSandbox(b.dataset.pubSb)));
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

  async function publishSandbox(id) {
    const ok = await window.sofiaConfirm?.({
      title: 'Publish sandbox',
      message: 'Publish the command snapshot so MCP pods reload from the API (~30s)?',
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

  function configReplicas(cfg) {
    const n = cfg?.replicas;
    return Number.isFinite(Number(n)) ? Number(n) : 1;
  }

  function mergeDeployConfig(existing, form) {
    const merged = { ...existing };
    merged.replicas = form.replicas;
    if (form.k8sName) merged.k8s_name = form.k8sName;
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

  function sandboxPayload(sb, config) {
    const url =
      (typeof sb.internalBaseUrl === 'string' && sb.internalBaseUrl) ||
      (typeof sb.internal_base_url === 'string' && sb.internal_base_url) ||
      sb.internalBaseUrl?.String ||
      '';
    const payload = {
      name: sb.name,
      runtime_language: sb.runtimeLanguage || sb.runtime_language || 'python',
      status: sb.status || 'draft',
      config,
    };
    if (url) payload.internal_base_url = url;
    return payload;
  }

  function openDeployModal(id) {
    const sb = sandboxesCache.find((s) => s.id === id);
    if (!sb) return;
    const cfg = parseConfig(sb.config);
    const k8s = cfg.k8s_name || cfg.k8sName || '';
    const res = cfg.resources || {};
    const req = res.requests || {};
    const lim = res.limits || {};

    document.getElementById('deploy_sb_id').value = id;
    document.getElementById('deploy_sb_label').textContent = sb.name;
    document.getElementById('deploy_replicas').value = String(configReplicas(cfg));
    const k8sInput = document.getElementById('deploy_k8s_name');
    k8sInput.value = k8s;
    const locked = Boolean(k8s || sb.internalBaseUrl || sb.internal_base_url);
    k8sInput.readOnly = locked;
    k8sInput.classList.toggle('opacity-70', locked);
    document.getElementById('deploy_k8s_hint').textContent = locked
      ? 'Deployment name is fixed after first deploy.'
      : 'Optional. Defaults to gratiamesh-mcp-<sandbox-name>.';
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
      k8sName: document.getElementById('deploy_k8s_name').value.trim(),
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
    await loadSandboxes();
    renderSandboxes();
  }

  function startAutoRefresh() {
    if (refreshTimer) clearInterval(refreshTimer);
    refreshTimer = setInterval(refreshRuntimeOnly, 30000);
  }

  document.addEventListener('DOMContentLoaded', async () => {
    document.querySelectorAll('[data-sb-tab-btn]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        switchTab(btn.dataset.sbTabBtn);
        if (btn.dataset.sbTabBtn === 'invocations') {
          await window.GMToolInvocations?.loadAndRender();
        }
      });
    });
    document.getElementById('sb-new-btn')?.addEventListener('click', openSandboxModal);
    document.getElementById('sb-refresh-btn')?.addEventListener('click', refresh);
    document.getElementById('sandboxForm')?.addEventListener('submit', saveSandbox);
    document.getElementById('deployForm')?.addEventListener('submit', submitDeploy);
    await refresh();
    switchTab('sandboxes');
    startAutoRefresh();
  });
})();
