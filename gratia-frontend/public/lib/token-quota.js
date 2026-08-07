/** Shared FinOps token-quota form helpers (Settings / Users / Agents / LLMs). */
(function (global) {
  const PERIODS = [
    { value: 'hour', label: 'Hour (calendar)' },
    { value: 'day', label: 'Day (calendar)' },
    { value: 'week', label: 'Week (calendar)' },
    { value: 'month', label: 'Month (calendar)' },
    { value: 'rolling_days', label: 'Every N days (rolling)' },
  ];

  function modeFromQuota(q) {
    if (q == null) return 'inherit';
    if (!q.limit_tokens || Number(q.limit_tokens) <= 0) return 'unlimited';
    return 'custom';
  }

  function fillQuotaFields(prefix, quota, opts) {
    opts = opts || {};
    const modeEl = document.getElementById(prefix + '-mode');
    const limitEl = document.getElementById(prefix + '-limit');
    const periodEl = document.getElementById(prefix + '-period');
    const daysEl = document.getElementById(prefix + '-days');
    const tzEl = document.getElementById(prefix + '-tz');
    const custom = document.getElementById(prefix + '-custom');
    const mode = modeFromQuota(quota);
    if (modeEl) modeEl.value = opts.forceMode || mode;
    if (limitEl) limitEl.value = quota && quota.limit_tokens > 0 ? String(quota.limit_tokens) : '';
    if (periodEl) periodEl.value = (quota && quota.period) || 'day';
    if (daysEl) daysEl.value = String((quota && quota.period_days) || 7);
    if (tzEl) tzEl.value = (quota && quota.timezone) || opts.defaultTz || 'UTC';
    syncQuotaVisibility(prefix);
  }

  function syncQuotaVisibility(prefix) {
    const modeEl = document.getElementById(prefix + '-mode');
    const custom = document.getElementById(prefix + '-custom');
    const daysWrap = document.getElementById(prefix + '-days-wrap');
    const tzWrap = document.getElementById(prefix + '-tz-wrap');
    const periodEl = document.getElementById(prefix + '-period');
    const mode = modeEl ? modeEl.value : 'inherit';
    if (custom) custom.classList.toggle('hidden', mode !== 'custom');
    const rolling = periodEl && periodEl.value === 'rolling_days';
    if (daysWrap) daysWrap.classList.toggle('hidden', !rolling || mode !== 'custom');
    if (tzWrap) tzWrap.classList.toggle('hidden', rolling || mode !== 'custom');
  }

  function readQuotaFields(prefix) {
    const modeEl = document.getElementById(prefix + '-mode');
    const mode = modeEl ? modeEl.value : 'inherit';
    if (mode === 'inherit') return null;
    if (mode === 'unlimited') return { limit_tokens: 0 };
    const limitEl = document.getElementById(prefix + '-limit');
    const periodEl = document.getElementById(prefix + '-period');
    const daysEl = document.getElementById(prefix + '-days');
    const tzEl = document.getElementById(prefix + '-tz');
    let limit = limitEl ? parseInt(limitEl.value, 10) : 0;
    if (!Number.isFinite(limit) || limit < 1) limit = 1;
    const period = periodEl ? periodEl.value : 'day';
    const out = { limit_tokens: limit, period: period };
    if (period === 'rolling_days') {
      let days = daysEl ? parseInt(daysEl.value, 10) : 7;
      if (!Number.isFinite(days) || days < 1) days = 1;
      if (days > 366) days = 366;
      out.period_days = days;
    } else {
      out.timezone = (tzEl && tzEl.value.trim()) || 'UTC';
    }
    return out;
  }

  function bindQuotaFields(prefix) {
    const modeEl = document.getElementById(prefix + '-mode');
    const periodEl = document.getElementById(prefix + '-period');
    if (modeEl) modeEl.addEventListener('change', () => syncQuotaVisibility(prefix));
    if (periodEl) periodEl.addEventListener('change', () => syncQuotaVisibility(prefix));
  }

  function quotaFieldsetHTML(prefix, title, includeInherit) {
    const inheritOpt = includeInherit !== false
      ? '<option value="inherit">Inherit global default</option>'
      : '';
    return (
      '<fieldset class="space-y-3 border border-[var(--border)] rounded-lg p-3" data-token-quota="' + prefix + '">' +
      '<legend class="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] px-1">' +
      (title || 'Token quota') +
      '</legend>' +
      '<div>' +
      '<label class="block text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] mb-1" for="' + prefix + '-mode">Mode</label>' +
      '<select id="' + prefix + '-mode" class="input-field w-full max-w-xs">' +
      inheritOpt +
      '<option value="unlimited">Unlimited</option>' +
      '<option value="custom">Custom limit</option>' +
      '</select>' +
      '</div>' +
      '<div id="' + prefix + '-custom" class="hidden space-y-3">' +
      '<div>' +
      '<label class="block text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] mb-1" for="' + prefix + '-limit">Limit (tokens)</label>' +
      '<input type="number" id="' + prefix + '-limit" min="1" class="input-field w-full max-w-xs" />' +
      '</div>' +
      '<div>' +
      '<label class="block text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] mb-1" for="' + prefix + '-period">Period</label>' +
      '<select id="' + prefix + '-period" class="input-field w-full max-w-xs">' +
      PERIODS.map((p) => '<option value="' + p.value + '">' + p.label + '</option>').join('') +
      '</select>' +
      '</div>' +
      '<div id="' + prefix + '-days-wrap" class="hidden">' +
      '<label class="block text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] mb-1" for="' + prefix + '-days">N days (rolling)</label>' +
      '<input type="number" id="' + prefix + '-days" min="1" max="366" value="7" class="input-field w-full max-w-xs" />' +
      '</div>' +
      '<div id="' + prefix + '-tz-wrap">' +
      '<label class="block text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)] mb-1" for="' + prefix + '-tz">Timezone</label>' +
      '<input type="text" id="' + prefix + '-tz" class="input-field w-full max-w-xs" placeholder="Europe/Madrid" />' +
      '</div>' +
      '</div>' +
      '</fieldset>' +
      '<div id="' + prefix + '-status" class="mt-1"></div>'
    );
  }

  function formatStatusLabel(st) {
    if (!st) return '';
    const sub = st.subject === 'agent' ? 'agente' : st.subject === 'llm' ? 'modelo' : st.subject === 'user' ? 'usuario' : st.subject;
    const pct = Number(st.percent);
    const pctLabel = Number.isFinite(pct) ? (Math.round(pct * 10) / 10) + '%' : '—';
    return sub + ' ' + pctLabel;
  }

  function statusBarHTML(statuses, opts) {
    opts = opts || {};
    const list = Array.isArray(statuses) ? statuses : [];
    if (!list.length) {
      return opts.emptyHTML || '<p class="text-xs text-[var(--text-muted)] mt-2">Sin cuota efectiva (ilimitado o heredado vacío).</p>';
    }
    return (
      '<div class="space-y-2 mt-2" data-quota-status>' +
      list.map(function (st) {
        const pct = Math.max(0, Math.min(100, Number(st.percent) || 0));
        const danger = st.exceeded || pct >= 90;
        const warn = !danger && pct >= 70;
        const color = danger ? 'var(--danger,#ef4444)' : warn ? '#d97706' : 'var(--primary,#2563eb)';
        const sub = st.subject === 'agent' ? 'Agente' : st.subject === 'llm' ? 'Modelo' : st.subject === 'user' ? 'Usuario' : st.subject;
        const used = Number(st.used || 0).toLocaleString();
        const limit = Number(st.limit || 0).toLocaleString();
        const period = st.period ? ' · ' + st.period : '';
        return (
          '<div class="text-xs">' +
          '<div class="flex justify-between gap-2 mb-1">' +
          '<span class="font-medium">' + sub + period + '</span>' +
          '<span class="tabular-nums">' + pct.toFixed(pct >= 10 ? 0 : 1) + '% · ' + used + ' / ' + limit + '</span>' +
          '</div>' +
          '<div class="h-1.5 rounded-full bg-[var(--border)] overflow-hidden">' +
          '<div style="width:' + pct + '%;background:' + color + ';height:100%"></div>' +
          '</div>' +
          '</div>'
        );
      }).join('') +
      '</div>'
    );
  }

  async function fetchStatus(params) {
    const q = new URLSearchParams(params || {});
    const res = await fetch('/api/v1/token-quotas/status?' + q.toString(), { credentials: 'include' });
    if (!res.ok) return [];
    const data = await res.json().catch(function () { return {}; });
    return Array.isArray(data.statuses) ? data.statuses : [];
  }

  async function mountStatus(containerOrId, params, opts) {
    const el = typeof containerOrId === 'string' ? document.getElementById(containerOrId) : containerOrId;
    if (!el) return [];
    el.innerHTML = '<p class="text-xs text-[var(--text-muted)] mt-2">Cargando consumo…</p>';
    try {
      const statuses = await fetchStatus(params);
      el.innerHTML = statusBarHTML(statuses, opts);
      return statuses;
    } catch (_e) {
      el.innerHTML = '<p class="text-xs text-[var(--text-muted)] mt-2">No se pudo cargar el consumo.</p>';
      return [];
    }
  }

  global.GMTokenQuota = {
    fill: fillQuotaFields,
    read: readQuotaFields,
    bind: bindQuotaFields,
    sync: syncQuotaVisibility,
    fieldsetHTML: quotaFieldsetHTML,
    periods: PERIODS,
    formatStatusLabel: formatStatusLabel,
    statusBarHTML: statusBarHTML,
    fetchStatus: fetchStatus,
    mountStatus: mountStatus,
  };
})(window);
