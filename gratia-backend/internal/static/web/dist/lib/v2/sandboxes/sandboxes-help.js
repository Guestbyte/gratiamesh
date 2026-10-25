/* g2SandboxesHelpPart — mixin for g2Sandboxes */
(function () {
  window.g2SandboxesHelpPart = function () {
    return {
    helpSec: null,
    helpCatalog: {
      page: {
        titleKey: 'sandboxes.helpPageTitle', title: 'About Sandboxes',
        intros: [{ key: 'sandboxes.helpPageIntro', fallback: 'Deploy MCP runner pods, edit commands, and publish snapshots. Load % is CPU/RAM vs pod limits.' }],
        fields: [
          { labelKey: 'sandboxes.newSandbox', label: 'New sandbox', textKey: 'sandboxes.helpNew', fallback: 'creates a sandbox with a runtime (python/nodejs/go) and deployment limits.' },
          { labelKey: 'sandboxes.deployTitle', label: 'Deploy', textKey: 'sandboxes.helpDeploy', fallback: 'starts or updates the MCP runner pod for the sandbox.' },
          { labelKey: 'sandboxes.commandsTitle', label: 'Commands', textKey: 'sandboxes.helpCommands', fallback: 'MCP tools defined per sandbox as source code; publish to reload pods.' },
          { labelKey: 'sandboxes.logsTitle', label: 'Pod logs', textKey: 'sandboxes.helpLogs', fallback: 'runtime logs of the deployed runner pod.' },
        ],
        noteKey: 'sandboxes.helpNote', noteFallback: 'Publish after editing commands so MCP pods reload the snapshot.',
      },
      form: {
        titleKey: 'sandboxes.helpFormTitle', title: 'Sandbox form',
        intros: [{ key: 'sandboxes.helpFormIntro', fallback: 'Identity, runtime, replicas, script policy and egress for the MCP runner.' }],
        fields: [
          { labelKey: 'sandboxes.nameHint', label: 'Name', textKey: 'sandboxes.helpFormName', fallback: 'unique name that derives the Kubernetes service unless k8s_name is set.' },
          { labelKey: 'sandboxes.runtime', label: 'Runtime', textKey: 'sandboxes.helpFormRuntime', fallback: 'python (default), nodejs or go for command code.' },
          { labelKey: 'sandboxes.scriptPolicy', label: 'Script policy', textKey: 'sandboxes.helpFormScriptPolicy', fallback: 'standard isolation vs strict sandboxing of command execution.' },
        ],
      },
      deploy: {
        titleKey: 'sandboxes.helpDeployTitle', title: 'Deploy sandbox',
        intros: [{ key: 'sandboxes.helpDeployIntro', fallback: 'Deploy or update the MCP runner. Replica count applies on every deploy.' }],
      },
      logs: {
        titleKey: 'sandboxes.helpLogsTitle', title: 'Pod logs',
        intros: [{ key: 'sandboxes.helpLogsIntro', fallback: 'Recent stdout/stderr of the deployed runner pod for the selected sandbox.' }],
      },
      invocations: {
        titleKey: 'sandboxes.helpInvocationsTitle', title: 'Tool invocations',
        intros: [{ key: 'sandboxes.helpInvocationsIntro', fallback: 'Recent MCP tool calls. Filter by sandbox to debug agent tool usage.' }],
      },
      commands: {
        titleKey: 'sandboxes.helpCommandsTitle', title: 'Sandbox commands',
        intros: [{ key: 'sandboxes.helpCommandsIntro', fallback: 'Commands for the sandbox. Publish after edits so MCP pods reload the snapshot.' }],
      },
      commandForm: {
        titleKey: 'sandboxes.helpCommandFormTitle', title: 'Command form',
        intros: [{ key: 'sandboxes.helpCommandFormIntro', fallback: 'Define an MCP tool: name, description, input schema and executable source code.' }],
      },
      test: {
        titleKey: 'sandboxes.helpTestTitle', title: 'Test command',
        intros: [{ key: 'sandboxes.helpTestIntro', fallback: 'Invoke the command on the running MCP pod with sample input to validate behavior.' }],
      },
    },
    };
  };
})();
