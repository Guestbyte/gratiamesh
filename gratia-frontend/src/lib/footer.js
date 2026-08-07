/** Global app footer: version, health, 5m usage metrics. */
(function initAppFooter() {
  const root = document.getElementById('app-footer');
  if (!root) return;

  const minimal = root.getAttribute('data-footer-minimal') === 'true';
  const versionEl = document.getElementById('footer-version');

  function fmtNum(n) {
    if (n == null || Number.isNaN(Number(n))) return '—';
    return Number(n).toLocaleString();
  }

  function setVersion(v) {
    if (versionEl && v) versionEl.textContent = 'v' + v;
  }

  function healthLabel(key) {
    const labels = {
      postgres: 'PostgreSQL',
      bifrost: 'Bifrost gateway',
      seaweedfs: 'SeaweedFS (S3)',
      storage: 'SeaweedFS (S3)',
      worker: 'Worker',
      app: 'Gratia API',
      langfuse: 'Langfuse',
    };
    return labels[key] || key;
  }

  function renderHealth(components, overall) {
    const dot = document.getElementById('footer-health-dot');
    const label = document.getElementById('footer-status-label');
    const list = document.getElementById('footer-health-list');
    if (!dot || !list) return;

    const status = overall === 'ok' ? 'ok' : overall === 'degraded' ? 'warn' : 'error';
    dot.setAttribute('data-status', status);
    if (label) {
      label.textContent = overall === 'ok' ? 'All systems operational' : 'System degraded';
    }

    const entries = Object.entries(components || {});
    if (!entries.length) {
      list.innerHTML = '<li class="text-xs text-[var(--text-muted)]">No data</li>';
      return;
    }
    list.innerHTML = entries
      .map(([key, comp]) => {
        const ok = comp.status === 'ok';
        const detail = comp.detail ? ' — ' + comp.detail : '';
        const lat = comp.latency_ms != null ? ' (' + comp.latency_ms + ' ms)' : '';
        return (
          '<li class="gm-app-footer__health-item">' +
          '<span class="gm-app-footer__health-dot" data-status="' +
          (ok ? 'ok' : 'error') +
          '" aria-hidden="true"></span>' +
          '<span>' +
          healthLabel(key) +
          ': <strong>' +
          (ok ? 'OK' : 'Error') +
          '</strong>' +
          lat +
          detail +
          '</span></li>'
        );
      })
      .join('');
  }

  function renderMetrics(data) {
    const req = document.getElementById('footer-req-5m');
    const tok = document.getElementById('footer-tokens-5m');
    const sess = document.getElementById('footer-sessions-5m');
    const upd = document.getElementById('footer-updated');
    if (req) req.textContent = fmtNum(data.chat_requests_5m);
    if (tok) tok.textContent = fmtNum(data.chat_tokens_5m);
    if (sess) sess.textContent = fmtNum(data.chat_sessions_active_5m);
    if (upd && data.checked_at) {
      upd.textContent = 'Updated ' + new Date(data.checked_at).toLocaleTimeString();
    }
  }

  async function loadFullStatus() {
    try {
      const res = await fetch('/api/v1/footer/status', { credentials: 'include' });
      if (!res.ok) return;
      const data = await res.json();
      if (data.version) setVersion(data.version);
      renderHealth(data.health_components, data.health_status);
      renderMetrics(data);
    } catch (_e) {
      const dot = document.getElementById('footer-health-dot');
      if (dot) dot.setAttribute('data-status', 'error');
    }
  }

  async function loadMinimal() {
    try {
      const vr = await fetch('/api/v1/version', { credentials: 'omit' });
      if (vr.ok) {
        const d = await vr.json();
        setVersion(d.version);
      }
    } catch (_e) {}
  }

  if (minimal) {
    loadMinimal();
  } else {
    loadFullStatus();
    setInterval(loadFullStatus, 30000);
  }
})();
