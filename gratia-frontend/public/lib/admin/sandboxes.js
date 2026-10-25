document.addEventListener('alpine:init', () => {
  window.g2SandboxesDefaultSources = {
    python: 'def execute(input: dict) -> dict:\n    return {"ok": True, "data": input}\n',
    nodejs: 'function execute(input) {\n  return { ok: true, data: input };\n}\n',
    go: 'func Execute(input map[string]interface{}) (interface{}, error) {\n\treturn map[string]interface{}{"ok": true, "data": input}, nil\n}\n',
  };

  window.Alpine.data('g2Sandboxes', () =>
    window.g2MixinMerge(
      window.g2SandboxesHelpPart(),
      window.g2SandboxesMainPart(),
      window.g2SandboxesCommandsPart(),
      { DEFAULT_SOURCES: window.g2SandboxesDefaultSources },
    ),
  );
});
