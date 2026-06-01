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

  window.gmApplyBranding = function gmApplyBranding(data) {
    if (!data) return;
    setBrandName(data.app_display_name);
    setBrandAvatar(data.avatar_url);
  };

  fetch('/api/v1/branding', { credentials: 'omit', cache: 'no-store' })
    .then((r) => (r.ok ? r.json() : null))
    .then((d) => window.gmApplyBranding(d))
    .catch(() => {});
})();
