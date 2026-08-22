(function (global) {
  'use strict';

  const TIME_MS = { '1h': 3600000, '24h': 86400000, '7d': 604800000 };

  let cache = [];
  let root = null;

  function escapeHtml(s) {
    if (!s) return '';
    const d = document.createElement('div');
    d.textContent = s;
    return d.innerHTML;
  }

  function previewText(value, maxLen) {
    if (value == null || value === '') return '—';
    let text = value;
    if (typeof value === 'object') {
      try {
        text = JSON.stringify(value);
      } catch {
        text = String(value);
      }
    } else {
      text = String(value);
    }
    text = text.replace(/\s+/g, ' ').trim();
    if (!text) return '—';
    if (text.length <= maxLen) return text;
    return text.slice(0, maxLen) + '…';
  }

  function prettyJSON(value) {
    if (value == null || value === '') return '—';
    if (typeof value === 'object') {
      try {
        return JSON.stringify(value, null, 2);
      } catch {
        return String(value);
      }
    }
    const text = String(value).trim();
    if (!text) return '—';
    try {
      return JSON.stringify(JSON.parse(text), null, 2);
    } catch {
      return text;
    }
  }

  function rowAgentName(row) {
    return row.agentName ?? row.agent_name ?? '';
  }

  function rowToolName(row) {
    return row.toolName ?? row.tool_name ?? '';
  }

  function rowLatency(row) {
    return Number(row.latencyMs ?? row.latency_ms ?? 0);
  }

  function rowCreatedAt(row) {
    const raw = row.createdAt ?? row.created_at;
    if (!raw) return NaN;
    return new Date(raw).getTime();
  }

  function rowMCPServer(row) {
    return row.mcpServer ?? row.mcp_server ?? '';
  }

  function getFilters() {
    if (!root) return {};
    const val = (name) => root.querySelector(`[data-inv-filter="${name}"]`)?.value ?? '';
    return {
      time: val('time') || 'all',
      agent: val('agent'),
      tool: val('tool'),
      sandbox: val('sandbox'),
      latency: val('latency') || 'any',
      status: val('status') || 'all',
    };
  }

  function matchesFilters(row, f) {
    const ts = rowCreatedAt(row);
    if (f.time !== 'all' && TIME_MS[f.time]) {
      if (!Number.isFinite(ts) || ts < Date.now() - TIME_MS[f.time]) return false;
    }
    if (f.agent && rowAgentName(row) !== f.agent) return false;
    if (f.tool && rowToolName(row) !== f.tool) return false;
    if (f.sandbox && rowMCPServer(row) !== f.sandbox) return false;
    const ms = rowLatency(row);
    if (f.latency === 'fast' && ms >= 1000) return false;
    if (f.latency === 'medium' && (ms < 1000 || ms > 5000)) return false;
    if (f.latency === 'slow' && ms < 5000) return false;
    if (f.status === 'ok' && !row.ok) return false;
    if (f.status === 'error' && row.ok) return false;
    return true;
  }

  function filteredRows() {
    const f = getFilters();
    return cache.filter((row) => matchesFilters(row, f));
  }

  function formatInvocationArgs(row) {
    const raw = row.argsJson ?? row.args_json;
    if (raw == null || raw === '') return '—';
    return previewText(raw, 80);
  }

  function formatInvocationResult(row) {
    const raw = row.resultText ?? row.result_text;
    if (!row.ok) {
      const err = row.errorMessage ?? row.error_message;
      if (err) return previewText(err, 80);
    }
    return previewText(raw, 80);
  }

  function formatAgentCell(row) {
    const name = rowAgentName(row);
    const indicator = row.agentIndicator ?? row.agent_indicator;
    if (!name && !indicator) return '<span class="text-[var(--text-muted)]">—</span>';
    const badge = indicator
      ? `<span class="badge badge-info ml-1">${escapeHtml(String(indicator))}</span>`
      : '';
    return `<div class="font-medium">${escapeHtml(name || 'Unknown agent')}</div>${badge}`;
  }

  function formatLatencyCell(ms) {
    if (ms == null || ms === '') return '—';
    const n = Number(ms);
    if (!Number.isFinite(n)) return escapeHtml(String(ms));
    let cls = 'text-[var(--text-muted)]';
    if (n >= 5000) cls = 'text-red-600 font-medium';
    else if (n >= 1000) cls = 'text-amber-600 font-medium';
    return `<span class="${cls}">${n} ms</span>`;
  }

  function formatStatusCell(row) {
    if (row.ok) return '<span class="badge badge-success">OK</span>';
    const code = row.errorCode ?? row.error_code;
    const label = code ? escapeHtml(String(code)) : 'Error';
    return `<span class="badge badge-danger" title="${escapeHtml(row.errorMessage ?? row.error_message ?? '')}">${label}</span>`;
  }

  function showInvocationDetail(row) {
    if (!row) return;
    const meta = document.getElementById('invocation-meta');
    const inputEl = document.getElementById('invocation-input');
    const outputEl = document.getElementById('invocation-output');
    const errWrap = document.getElementById('invocation-error-wrap');
    const errEl = document.getElementById('invocation-error');
    const ts = row.createdAt || row.created_at || '';
    const agent = rowAgentName(row) || '—';
    const tool = rowToolName(row) || '—';
    const mcp = [row.mcpServer ?? row.mcp_server, row.mcpTool ?? row.mcp_tool].filter(Boolean).join(' / ');
    const latency = row.latencyMs ?? row.latency_ms ?? '—';
    const runId = row.runId ?? row.run_id;
    const requestId = row.requestId ?? row.request_id;
    if (meta) {
      meta.innerHTML = `
        <div><strong>Time:</strong> ${escapeHtml(String(ts))}</div>
        <div><strong>Agent:</strong> ${escapeHtml(String(agent))}</div>
        <div><strong>Tool:</strong> <code>${escapeHtml(String(tool))}</code>${mcp ? ` · MCP ${escapeHtml(mcp)}` : ''}</div>
        <div><strong>Latency:</strong> ${escapeHtml(String(latency))} ms · <strong>Status:</strong> ${row.ok ? 'OK' : 'Error'}</div>
        ${requestId ? `<div><strong>Request:</strong> <code>${escapeHtml(String(requestId))}</code></div>` : ''}
        ${runId ? `<div><strong>Run:</strong> <code>${escapeHtml(String(runId))}</code></div>` : ''}
      `;
    }
    if (inputEl) inputEl.textContent = prettyJSON(row.argsJson ?? row.args_json);
    if (outputEl) outputEl.textContent = prettyJSON(row.resultText ?? row.result_text);
    const errMsg = row.errorMessage ?? row.error_message;
    if (errWrap && errEl) {
      const hasErr = !row.ok && errMsg;
      errWrap.classList.toggle('hidden', !hasErr);
      errEl.textContent = hasErr ? String(errMsg) : '';
    }
    global.GMModals?.invocationModal?.open();
  }

  function populateFilterOptions() {
    if (!root) return;
    const agentSel = root.querySelector('[data-inv-filter="agent"]');
    const toolSel = root.querySelector('[data-inv-filter="tool"]');
    const sandboxSel = root.querySelector('[data-inv-filter="sandbox"]');
    const prevAgent = agentSel?.value || '';
    const prevTool = toolSel?.value || '';
    const prevSandbox = sandboxSel?.value || '';

    const agents = [...new Set(cache.map(rowAgentName).filter(Boolean))].sort();
    const tools = [...new Set(cache.map(rowToolName).filter(Boolean))].sort();
    const sandboxes = [...new Set(cache.map(rowMCPServer).filter(Boolean))].sort();

    if (agentSel) {
      agentSel.innerHTML =
        '<option value="">All agents</option>' +
        agents.map((a) => `<option value="${escapeHtml(a)}">${escapeHtml(a)}</option>`).join('');
      if (agents.includes(prevAgent)) agentSel.value = prevAgent;
    }
    if (toolSel) {
      toolSel.innerHTML =
        '<option value="">All tools</option>' +
        tools.map((t) => `<option value="${escapeHtml(t)}">${escapeHtml(t)}</option>`).join('');
      if (tools.includes(prevTool)) toolSel.value = prevTool;
    }
    if (sandboxSel) {
      sandboxSel.innerHTML =
        '<option value="">All MCP servers</option>' +
        sandboxes.map((s) => `<option value="${escapeHtml(s)}">${escapeHtml(s)}</option>`).join('');
      if (sandboxes.includes(prevSandbox)) sandboxSel.value = prevSandbox;
    }
  }

  function updateSummary(shown, total) {
    const el = root?.querySelector('[data-inv-summary]');
    if (!el) return;
    if (total === 0) {
      el.textContent = 'No invocations loaded.';
      return;
    }
    el.textContent =
      shown === total ? `Showing ${shown} invocation${shown === 1 ? '' : 's'}` : `Showing ${shown} of ${total} invocations`;
  }

  function render() {
    const tbody = document.getElementById('invocations-list');
    if (!tbody) return;
    const rows = filteredRows();
    updateSummary(rows.length, cache.length);
    if (!rows.length) {
      tbody.innerHTML =
        '<tr><td colspan="8" class="gm-table__td text-[var(--text-muted)]">No invocations match the current filters.</td></tr>';
      return;
    }
    const iconBtn = global.GMIcons?.iconBtn;
    tbody.innerHTML = rows
      .map((row) => {
        const ts = row.createdAt || row.created_at || '';
        const tool = rowToolName(row);
        const mcp = [row.mcpServer || row.mcp_server, row.mcpTool || row.mcp_tool].filter(Boolean).join(' / ');
        const latency = row.latencyMs ?? row.latency_ms;
        const rowId = escapeHtml(row.id || '');
        const viewBtn = iconBtn
          ? iconBtn('View invocation details', 'eye', 'btn-ghost btn-sm', 'data-inv-detail-id', row.id)
          : `<button type="button" class="btn-ghost btn-sm" data-inv-detail-id="${rowId}">View</button>`;
        return `<tr class="gm-table__tr">
          <td class="gm-table__td text-xs whitespace-nowrap">${escapeHtml(String(ts).slice(0, 19))}</td>
          <td class="gm-table__td text-sm">${formatAgentCell(row)}</td>
          <td class="gm-table__td">
            <code>${escapeHtml(tool)}</code>
            ${mcp ? `<div class="text-xs text-[var(--text-muted)] mt-0.5">${escapeHtml(mcp)}</div>` : ''}
          </td>
          <td class="gm-table__td text-sm">${formatLatencyCell(latency)}</td>
          <td class="gm-table__td">${formatStatusCell(row)}</td>
          <td class="gm-table__td text-xs font-mono max-w-[12rem] truncate" title="${escapeHtml(formatInvocationArgs(row))}">${escapeHtml(formatInvocationArgs(row))}</td>
          <td class="gm-table__td text-xs font-mono max-w-[12rem] truncate" title="${escapeHtml(formatInvocationResult(row))}">${escapeHtml(formatInvocationResult(row))}</td>
          <td class="gm-table__td text-right">${viewBtn}</td>
        </tr>`;
      })
      .join('');

    tbody.querySelectorAll('[data-inv-detail-id]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const id = btn.dataset.invDetailId;
        const row = cache.find((r) => r.id === id);
        showInvocationDetail(row);
      });
    });
  }

  async function load() {
    const res = await fetch('/api/v1/tool-invocations?limit=500', { credentials: 'include' });
    cache = res.ok ? await res.json() : [];
    if (!Array.isArray(cache)) cache = [];
    populateFilterOptions();
  }

  async function loadAndRender() {
    await load();
    render();
  }

  function init() {
    root = document.querySelector('[data-tool-invocations-root]');
    if (!root) return;
    root.querySelectorAll('[data-inv-filter]').forEach((el) => {
      el.addEventListener('change', render);
    });
    root.querySelector('[data-inv-refresh]')?.addEventListener('click', loadAndRender);
  }

  global.GMToolInvocations = { init, load, render, loadAndRender, showInvocationDetail };

  document.addEventListener('DOMContentLoaded', init);
})(window);
