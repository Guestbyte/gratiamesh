/** Public branding for login, sidebar and document title (no auth). */
(function applyGratiaBranding() {
  function setBrandName(name) {
    const label = name && String(name).trim() ? String(name).trim() : 'GratiaMesh';
    document.querySelectorAll('[data-gm-brand-name]').forEach((el) => {
      el.textContent = label;
    });
    const parts = document.title.split(' — ');
    if (parts.length >= 2) {
      document.title = parts[0] + ' — ' + label;
    }
  }

  function setBrandAvatar(avatarUrl) {
    const url = avatarUrl ? String(avatarUrl) + '?t=' + Date.now() : '';
    document.querySelectorAll('[data-gm-brand-avatar]').forEach((img) => {
      if (url) {
        img.src = url;
        img.hidden = false;
      } else {
        img.removeAttribute('src');
        img.hidden = true;
      }
    });
    document.querySelectorAll('[data-gm-brand-fallback]').forEach((el) => {
      el.hidden = !!url;
    });
  }

  function setBrandTheme(theme) {
    if (!theme || typeof theme !== 'object') return;
    const root = document.documentElement;
    if (theme.accent && /^#[0-9a-fA-F]{6}$/.test(String(theme.accent))) {
      root.style.setProperty('--accent', String(theme.accent));
    }
    if (theme.radius) {
      const map = { sm: '6px', md: '10px', lg: '14px' };
      if (map[theme.radius]) root.style.setProperty('--app-radius', map[theme.radius]);
    }
  }

  window.gmApplyBranding = function gmApplyBranding(data) {
    if (!data) return;
    setBrandName(data.app_display_name);
    setBrandAvatar(data.avatar_url);
    setBrandTheme(data.brand_theme);
  };

  /** Agent avatar image URL ('' when the agent has no custom avatar). */
  window.gmAgentAvatarUrl = function gmAgentAvatarUrl(agent) {
    if (!agent) return '';
    const url = agent.avatarUrl || agent.avatar_url || '';
    return url ? String(url) : '';
  };

  fetch('/api/v1/branding', { credentials: 'omit', cache: 'no-store' })
    .then((r) => (r.ok ? r.json() : null))
    .then((d) => window.gmApplyBranding(d))
    .catch(() => {});
})();
