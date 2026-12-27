document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2Models', () =>
    window.g2MixinMerge(
      window.g2ModelsHelpPart(),
      window.g2ModelsMainPart(),
      window.g2ModelsProvidersPart(),
      window.g2ModelsCatalogPart(),
      window.g2ModelsTryPart(),
      window.g2ModelsPoolPart(),
    ),
  );
});
