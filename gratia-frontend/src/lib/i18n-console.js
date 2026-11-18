// i18n runtime for Console / admin UI (prerender-static friendly).
// Layout injects dictionaries into window.__i18nData (i18n-en.json / i18n-es.json).
// Default locale is always English. Spanish only when the user toggles it
// (localStorage gm-locale=es). Never follow navigator.language / Accept-Language.

(function () {
  var DEFAULT_LOCALE = 'en';

  function getData() {
    return (window && window.__i18nData) || { en: {}, es: {} };
  }
  function resolveLocale() {
    try {
      var v = localStorage.getItem('gm-locale');
      if (v === 'es') return 'es';
      if (v !== 'en') {
        // First visit or unknown value: persist English so the default is explicit.
        localStorage.setItem('gm-locale', DEFAULT_LOCALE);
      }
      return DEFAULT_LOCALE;
    } catch (_e) {
      return DEFAULT_LOCALE;
    }
  }
  var DICT = getData();
  var active = resolveLocale();

  function lookup(d, key) {
    if (!key) return undefined;
    var val = d;
    var parts = key.split('.');
    for (var i = 0; i < parts.length; i++) {
      val = val == null ? undefined : val[parts[i]];
      if (val === undefined) return undefined;
    }
    return val;
  }
  function interpolate(str, params) {
    if (!params) return str;
    return String(str).replace(/\{(\w+)\}/g, function (m, k) {
      return params[k] !== undefined ? String(params[k]) : m;
    });
  }

  window.i18nDict = DICT;
  window.i18nLocale = active;

  function applyDocumentLang() {
    try {
      if (document.documentElement) {
        document.documentElement.lang = active === 'es' ? 'es' : 'en';
      }
    } catch (_e) {}
  }

  function applyDocumentTitle() {
    try {
      var meta = document.querySelector('meta[name="gm-i18n-title"]');
      if (!meta) return;
      var key = meta.getAttribute('content');
      if (!key) return;
      var page = window.t(key);
      if (!page || page === key) return;
      document.title = page + ' — GratiaMesh v2';
    } catch (_e) {}
  }

  applyDocumentLang();

  // Shell label → i18n key (prerendered labels are English).
  window.i18nKeyMap = {
    Home: 'common.home', Discover: 'common.discover', Build: 'common.build',
    Operate: 'common.operate', Manage: 'common.manage', Overview: 'common.overview',
    Knowledge: 'common.knowledge', Datasources: 'common.datasources',
    'Data Retrievers': 'common.dataRetrievers', Models: 'common.models',
    Agents: 'common.agents', 'Data Agents': 'common.dataAgents', Tools: 'common.tools',
    Sandboxes: 'common.sandboxes', Playground: 'common.playground', Jobs: 'common.jobs',
    'Failed jobs': 'common.failedJobs',
    Metrics: 'common.metrics', Users: 'common.users',
    Settings: 'common.settings',
    Audit: 'common.audit',
  };

  window.t = function (key, fallback, params) {
    var v = lookup(DICT[active], key);
    if (v === undefined) v = lookup(DICT.en, key);
    if (v === undefined) v = fallback !== undefined ? fallback : key;
    return params ? interpolate(v, params) : v;
  };

  window.setLocale = function (loc) {
    try {
      localStorage.setItem('gm-locale', loc === 'es' ? 'es' : 'en');
    } catch (_e) {}
    window.location.reload();
  };
  window.toggleLocale = function () {
    window.setLocale(active === 'es' ? 'en' : 'es');
  };

  // Rewrite prerendered [data-i18n*] nodes when locale is not English.
  // Also sets <html lang> on load / apply (before setLocale reload).
  window.applyI18n = function () {
    applyDocumentLang();
    applyDocumentTitle();
    if (window.i18nLocale === 'en') return;
    var nodes = document.querySelectorAll('[data-i18n], [data-i18n-title], [data-i18n-placeholder], [data-i18n-aria]');
    for (var i = 0; i < nodes.length; i++) {
      var el = nodes[i];
      var k = el.getAttribute('data-i18n');
      if (k) {
        var v = window.t(k);
        if (v !== k) el.textContent = v;
      }
      var tt = el.getAttribute('data-i18n-title');
      if (tt) {
        var tv = window.t(tt, el.getAttribute('title'));
        if (tv !== tt) el.setAttribute('title', tv);
      }
      var ph = el.getAttribute('data-i18n-placeholder');
      if (ph) el.setAttribute('placeholder', window.t(ph, el.getAttribute('placeholder')));
      var ar = el.getAttribute('data-i18n-aria');
      if (ar) el.setAttribute('aria-label', window.t(ar, el.getAttribute('aria-label')));
    }
  };
})();

(function () {
  var apply = function () { window.applyI18n && window.applyI18n(); };
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', apply);
  } else {
    apply();
  }
})();