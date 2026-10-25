/** Kebab-case slug helpers (mirror gratia-backend/internal/slugutil). */
(function () {
  function slugFromName(name, fallback) {
    const fb = fallback || 'item';
    const s = String(name || '')
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
    return s || fb;
  }

  window.gratiaSlugFromName = slugFromName;
  window.gratiaNormalizeSlug = function (slug, fallback) {
    const s = String(slug || '').trim();
    if (!s) return '';
    return slugFromName(s, fallback || 'item');
  };
})();
