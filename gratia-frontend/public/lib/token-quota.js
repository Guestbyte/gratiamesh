/** Shared FinOps token-quota form helpers (Settings / Users / Agents / LLMs). */
(function (global) {
  const PERIODS = [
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
      '</fieldset>'
    );
  }

  global.GMTokenQuota = {
    fill: fillQuotaFields,
    read: readQuotaFields,
    bind: bindQuotaFields,
    sync: syncQuotaVisibility,
    fieldsetHTML: quotaFieldsetHTML,
    periods: PERIODS,
  };
})(window);
