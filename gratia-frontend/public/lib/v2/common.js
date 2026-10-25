/* Shared v2 / app helpers (pg fields, help mixin). */
(function () {
  function pgText(v) {
    if (v == null) return '';
    if (typeof v === 'string') return v;
    if (typeof v === 'object' && 'String' in v) return v.Valid === false ? '' : String(v.String || '');
    if (typeof v === 'object' && 'UUID' in v) return v.Valid === false ? '' : String(v.UUID || '');
    return String(v);
  }

  function fmtAge(after) {
    if (!after) return '—';
    const d = new Date(after);
    if (Number.isNaN(d.getTime())) return String(after);
    const sec = Math.max(0, Math.floor((Date.now() - d.getTime()) / 1000));
    if (sec < 60) return `${sec}s`;
    if (sec < 3600) return `${Math.floor(sec / 60)}m`;
    if (sec < 86400) return `${Math.floor(sec / 3600)}h`;
    return `${Math.floor(sec / 86400)}d`;
  }

  function helpMixin(catalog) {
    return {
      helpSec: null,
      helpCatalog: catalog,
      t(key, fallback, params) {
        return window.t ? window.t(key, fallback, params) : (fallback || key);
      },
      openHelp(sec) { this.helpSec = sec; },
      closeHelp() { this.helpSec = null; },
      helpMeta(sec) {
        const id = sec || this.helpSec;
        return (id && this.helpCatalog[id]) || null;
      },
      helpTitle(sec) {
        const m = this.helpMeta(sec);
        if (!m) return this.t('common.help', 'Help');
        return this.t(m.titleKey, m.title || 'Help');
      },
    };
  }

  /** Merge Alpine mixin parts without invoking getters (object spread calls getters). */
  function mixinMerge() {
    const out = {};
    for (let i = 0; i < arguments.length; i++) {
      const part = arguments[i];
      if (part) Object.defineProperties(out, Object.getOwnPropertyDescriptors(part));
    }
    return out;
  }

  window.g2PgText = pgText;
  window.g2FmtAge = fmtAge;
  window.g2HelpMixin = helpMixin;
  window.g2MixinMerge = mixinMerge;
})();
