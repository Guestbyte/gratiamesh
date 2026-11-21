// agent-edit.js — composes Alpine g2AgentEdit from partials (see agent-edit/*.js)
document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2AgentEdit', () =>
    window.g2MixinMerge(
      window.g2AgentEditMainPart(),
      window.g2AgentEditVersionsPart(),
      window.g2AgentEditToolsPart(),
      window.g2AgentEditChannelsPart(),
      window.g2AgentEditTryPart(),
      window.g2AgentEditTocPart(),
    ),
  );
});
