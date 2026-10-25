/* Shared parsers for g2Models (LLM extra JSON, pg types). */
(function () {
  const FALLBACK_PROVIDERS = ['openai', 'anthropic', 'gemini', 'azure', 'groq', 'ollama', 'openrouter', 'custom'];

  function parseLlmExtra(m) {
    const raw = m && (m.extra ?? m.Extra);
    if (!raw) return {};
    if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
    if (typeof raw !== 'string') return {};
    try {
      if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
      return JSON.parse(atob(raw));
    } catch (_e) { return {}; }
  }

  function pgText(v) {
    if (v && typeof v === 'object' && 'String' in v) return v.String || '';
    return v || '';
  }
  function pgInt(v) {
    if (v && typeof v === 'object' && 'Int32' in v) return v.Int32 || 0;
    return v || 0;
  }
  function pgFloat(v) {
    if (v && typeof v === 'object' && 'Float64' in v) return v.Float64 !== undefined ? v.Float64 : 0;
    return v || 0;
  }
  function pgBool(v) {
    if (v && typeof v === 'object' && 'Bool' in v) return v.Bool;
    return Boolean(v);
  }

  window.g2ModelsFallbackProviders = FALLBACK_PROVIDERS;
  window.g2ModelsParseLlmExtra = parseLlmExtra;
  window.g2ModelsPgText = pgText;
  window.g2ModelsPgInt = pgInt;
  window.g2ModelsPgFloat = pgFloat;
  window.g2ModelsPgBool = pgBool;
})();
