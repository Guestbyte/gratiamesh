/**
 * Sandboxes probe mixin (bare-metal remote MCP sandboxes).
 * Loaded BEFORE sandboxes.js: wraps Alpine.data so the g2Sandboxes component
 * gains the remote-URL probe behaviour without touching the (already large)
 * sandboxes.js file. Adds:
 *  - live probe of a remote MCP URL from the create/edit form (probeFormURL)
 *  - per-sandbox probe action that persists the result (probeSandbox)
 *  - probe badge state for the list (probeStateOf / probeBadge / probeResultText)
 */
(() => {
  let installed = false;
  const install = () => {
    if (installed) return;
    const alpine = window.Alpine;
    if (!alpine || typeof alpine.data !== 'function') return;
    installed = true;
    const origData = alpine.data.bind(alpine);

  const parseCfg = (raw) => {
    try {
      if (!raw) return {};
      if (typeof raw === 'string') return JSON.parse(raw);
      return raw;
    } catch (_e) {
      return {};
    }
  };

  alpine.data = (name, callback) => {
    if (name !== 'g2Sandboxes') return origData(name, callback);
    return origData(name, (...args) => {
      const comp = callback(...args);
      return Object.assign(comp, {
        probing: false,
        probeResult: null,
        probeRowBusy: '',
        probeRowNotice: '',

        async probeFormURL() {
          const url = (this.form.remoteUrl || '').trim();
          if (!url) {
            this.error = this.t('sandboxes.probeUrlRequired', 'Enter the remote MCP URL first.');
            return;
          }
          this.probing = true;
          this.probeResult = null;
          this.error = '';
          try {
            const r = await fetch('/api/v1/sandboxes/probe-url', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ url }),
            });
            const data = await r.json().catch(() => ({}));
            if (!r.ok) {
              this.probeResult = { reachable: false, error: data.error || ('HTTP ' + r.status) };
            } else {
              this.probeResult = data.probe || { reachable: false, error: 'no probe result' };
            }
          } catch (e) {
            this.probeResult = { reachable: false, error: String(e) };
          } finally {
            this.probing = false;
          }
        },

        async probeSandbox(s) {
          if (this.probeRowBusy) return;
          this.probeRowBusy = s.id;
          this.probeRowNotice = '';
          try {
            const r = await fetch('/api/v1/sandboxes/' + s.id + '/probe', {
              method: 'POST',
              credentials: 'include',
            });
            const data = await r.json().catch(() => ({}));
            if (r.ok && data.probe) {
              if (data.sandbox) {
                const idx = this.sandboxes.findIndex((x) => x.id === s.id);
                if (idx >= 0) this.sandboxes.splice(idx, 1, data.sandbox);
              }
              this.probeRowNotice = this.probeResultText(data.probe);
            } else {
              this.probeRowNotice = data.error || ('HTTP ' + r.status);
            }
          } catch (e) {
            this.probeRowNotice = String(e);
          } finally {
            this.probeRowBusy = '';
          }
        },

        probeStateOf(s) {
          const probe = parseCfg(s && s.config).probe;
          return probe && probe.last_checked ? probe : null;
        },

        probeResultText(probe) {
          if (!probe) return '';
          if (probe.reachable) {
            const ms = probe.latency_ms != null ? ' (' + probe.latency_ms + ' ms)' : '';
            return this.t('sandboxes.probeOk', 'Reachable') + ms;
          }
          return this.t('sandboxes.probeFail', 'Unreachable') + (probe.error ? ': ' + probe.error : '');
        },

        probeBadge(probe) {
          return probe && probe.reachable ? 'g2-badge--success' : 'g2-badge--danger';
        },

        probeBadgeLabel(probe) {
          if (!probe) return '';
          return probe.reachable
            ? this.t('sandboxes.probeOk', 'Reachable')
            : this.t('sandboxes.probeFail', 'Unreachable');
        },
      });
    });
    };
  };

  document.addEventListener('alpine:init', install, { once: true });
    install();
})();
