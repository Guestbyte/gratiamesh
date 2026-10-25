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

  function setBrandFavicon(faviconUrl) {
    if (!faviconUrl) return;
    const href = String(faviconUrl) + '?t=' + Date.now();
    let link = document.querySelector('link[data-gm-brand-favicon]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'icon';
      link.setAttribute('data-gm-brand-favicon', '1');
      document.head.appendChild(link);
    }
    link.href = href;
  }

  function setBrandTheme(theme) {
    if (!theme || typeof theme !== 'object') return;
    const root = document.documentElement;
    const hexKeys = [
      ['primary', '--app-primary'],
      ['secondary', '--app-secondary'],
      ['accent', '--app-accent'],
      ['surface', '--app-surface'],
      ['on_primary', '--app-on-primary'],
    ];
    hexKeys.forEach(([key, varName]) => {
      const v = theme[key];
      if (v && /^#[0-9a-fA-F]{6}$/.test(String(v))) {
        root.style.setProperty(varName, String(v));
        if (key === 'accent') root.style.setProperty('--accent', String(v));
      }
    });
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
    if (data.favicon_url) setBrandFavicon(data.favicon_url);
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
