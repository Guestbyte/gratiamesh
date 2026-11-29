/* g2ModelsHelpPart — mixin for g2Models */
(function () {
  window.g2ModelsHelpPart = function () {
    return {
    helpSec: null,
    helpCatalog: {
      page: {
        titleKey: 'models.helpPageTitle', title: 'About Models',
        intros: [{ key: 'models.helpPageIntro', fallback: 'LLM and embedding models routed through Bifrost, with providers, keys and discovery.' }],
        fields: [
          { labelKey: 'models.tabModels', label: 'Models', textKey: 'models.helpModels', fallback: 'configured chat/embedding models with provider, quotas and usage.' },
          { labelKey: 'models.tabProviders', label: 'Providers', textKey: 'models.helpProviders', fallback: 'Bifrost providers and shared credentials (e.g. openrouter + API key).' },
          { labelKey: 'models.tabDiscover', label: 'Discover', textKey: 'models.helpDiscover', fallback: 'search the model catalog and register models from providers.' },
        ],
        noteKey: 'models.helpNote', noteFallback: 'Embedding models are used by knowledge indexing; chat models by agents and the playground.',
      },
      provider: {
        titleKey: 'models.helpProviderTitle', title: 'Create Provider',
        intros: [{ key: 'models.helpProviderIntro', fallback: 'Register a provider in Bifrost. Providers are the upstreams models are routed through.' }],
      },
      key: {
        titleKey: 'models.helpKeyTitle', title: 'Create Key',
        intros: [{ key: 'models.helpKeyIntro', fallback: 'Create an API key scoped to a provider. Used for Bifrost outbound calls.' }],
      },
      form: {
        titleKey: 'models.helpFormTitle', title: 'Model form',
        intros: [{ key: 'models.helpFormIntro', fallback: 'Configure a chat or embedding model: provider, model name, context limits, temperature and quotas.' }],
        fields: [
          { labelKey: 'models.type', label: 'Type', textKey: 'models.helpFormType', fallback: 'llm (chat), embeddings (indexing), or decisions (System-1 / Jev).' },
          { labelKey: 'models.baseUrl', label: 'Base URL', textKey: 'models.helpFormBaseUrl', fallback: 'custom OpenAI-compatible endpoint (optional).' },
          { labelKey: 'models.quota', label: 'Token quota', textKey: 'models.helpFormQuota', fallback: 'optional daily/monthly cap for FinOps.' },
        ],
      },
      credential: {
        titleKey: 'models.helpCredentialTitle', title: 'Provider credential',
        intros: [{ key: 'models.helpCredentialIntro', fallback: 'Shared credentials (no provider object needed) that LLM models can reuse for routing.' }],
      },
      delete: {
        titleKey: 'models.helpDeleteTitle', title: 'Delete model',
        intros: [{ key: 'models.helpDeleteIntro', fallback: 'Removes the model. Models still used by agents or knowledge cannot be deleted until reassigned.' }],
      },
    },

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
  };
})();
