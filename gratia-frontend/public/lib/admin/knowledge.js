document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2Knowledge', () =>
    window.g2MixinMerge(
      window.g2KnowledgeHelpPart(),
      window.g2KnowledgeMainPart(),
      window.g2KnowledgeDiscoveryPart(),
      window.g2KnowledgeIngestPart(),
      window.g2KnowledgeGraphPart(),
    ),
  );
});
