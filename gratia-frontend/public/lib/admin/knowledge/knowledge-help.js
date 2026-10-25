/* g2KnowledgeHelpPart — mixin for g2Knowledge */
(function () {
  window.g2KnowledgeHelpPart = function () {
    return {
        helpSec: null,
        helpCatalog: {
          page: {
            titleKey: 'knowledge.helpPageTitle', title: 'About Knowledge',
            intros: [{ key: 'knowledge.helpPageIntro', fallback: 'Collections used for RAG retrieval, with sync sources, chunking, embeddings and graph memory.' }],
            fields: [
              { labelKey: 'common.newKnowledge', label: 'New collection', textKey: 'knowledge.helpNew', fallback: 'creates a collection (files, sync sources or memory).' },
              { labelKey: 'common.documents', label: 'Documents', textKey: 'knowledge.helpDocuments', fallback: 'files indexed into the collection after upload/reindex.' },
              { labelKey: 'knowledge.extractionConfigTitle', label: 'Entity extraction', textKey: 'knowledge.helpExtraction', fallback: 'LLM-driven extraction of entities and relationships for graph memory.' },
            ],
            noteKey: 'knowledge.helpNote', noteFallback: 'Reindex after schema changes; search uses hybrid RRF over embeddings and keywords.',
          },
          form: {
            titleKey: 'knowledge.helpFormTitle', title: 'Collection form',
            intros: [{ key: 'knowledge.helpFormIntro', fallback: 'Name, embedding model and optional source type for the collection.' }],
          },
          detail: {
            titleKey: 'knowledge.helpDetailTitle', title: 'Collection detail',
            intros: [{ key: 'knowledge.helpDetailIntro', fallback: 'Status, sync sources and documents of the collection, with actions like reindex and settings.' }],
          },
          extraction: {
            titleKey: 'knowledge.helpExtractionTitle', title: 'Entity extraction',
            intros: [{ key: 'knowledge.helpExtractionIntro', fallback: 'Extract entities and relationships from documents into graph memory to power more grounded answers.' }],
          },
          documents: {
            titleKey: 'knowledge.helpDocumentsTitle', title: 'Documents',
            intros: [{ key: 'knowledge.helpDocumentsIntro', fallback: 'Files indexed in the collection. Upload, reindex or remove them individually.' }],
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
