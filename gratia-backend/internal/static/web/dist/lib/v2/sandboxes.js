document.addEventListener('alpine:init', () => {
  const DEFAULT_SOURCES = {
    python: 'def execute(input: dict) -> dict:\n    return {"ok": True, "data": input}\n',
    nodejs: 'function execute(input) {\n  return { ok: true, data: input };\n}\n',
    go: 'func Execute(input map[string]interface{}) (interface{}, error) {\n\treturn map[string]interface{}{"ok": true, "data": input}, nil\n}\n',
  };

  window.Alpine.data('g2Sandboxes', () => ({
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

    runtimeContract: null,
    sandboxes: [],
    mcpServers: [],
    agents: [],
    tools: [],
    commandsBySandbox: {},
    runtimeBySandbox: {},
    loading: true,
    loadGen: 0,
    saving: false,
    validating: false,
    validateOk: '',
    q: '',
    statusFilter: '',
    publishedFilter: '',
    selectedIds: [],
    actionMenu: '',
    actionError: '',
    error: '',
    modalOpen: false,
    editing: false,
    editingId: '',
    form: { name: '', runtime: 'python', replicas: 1, scriptPolicy: 'standard', egress: 'internal' },
    deployOpen: false,
    deployId: '',
    deployLabel: '',
    deployForm: { replicas: 1, cpuLimit: '500m', memLimit: '256Mi', cpuRequest: '50m', memRequest: '64Mi', autoscaleEnabled: false, autoscaleMin: 1, autoscaleMax: 3, snapshotTtl: 30 },
    deployDefaultsFor(lang) {
      const runtime = this.normalizeLang(lang);
      if (runtime === 'go') {
        // go build of user commands needs headroom; python/node defaults starve cold compiles.
        return { replicas: 1, cpuLimit: '1', memLimit: '1Gi', cpuRequest: '100m', memRequest: '256Mi' };
      }
      return { replicas: 1, cpuLimit: '500m', memLimit: '256Mi', cpuRequest: '50m', memRequest: '64Mi' };
    },
    logsOpen: false,
    logsText: '',
    invOpen: false,
    invLoading: false,
    invError: '',
    invRows: [],
    invFilter: '',
    invSelected: null,
    cmdsOpen: false,
    cmdsSandboxId: '',
    cmdsLabel: '',
    cmdFormOpen: false,
    cmdEditing: false,
    cmdForm: { id: '', name: '', description: '', enabled: true, timeoutSec: 30, schemaText: '', sourceText: '' },
    cmdSourceVersions: [],
    selectedVersionIdx: '0',
    cmdTestResult: '',
    cmdTestTreeHtml: '',
    cmdTestIsJson: false,
    cmdTestHasResult: false,
    cmdTestOk: false,
    cmdTestMs: null,
    cmdTesting: false,
    cmdTestLogs: '',
    cmdTestLogsLoading: false,
    testOpen: false,
    testCmdId: '',
    testLabel: '',
    testResult: '',
    testTreeHtml: '',
    testIsJson: false,
    testHasResult: false,
    testOk: false,
    testMs: null,
    testLogs: '',
    testLogsLoading: false,
    wizOpen: false,
    wizCmd: null,
    wizForm: { name: '', mcpServer: '', mcpTool: '', timeoutSec: 60, agentIds: [] },
    _rtTimer: null,

    runtimeMode() {
      return (this.runtimeContract && this.runtimeContract.mode) || 'kubernetes';
    },
    isDockerRuntime() { return this.runtimeMode() === 'docker'; },
    isNoneRuntime() { return this.runtimeMode() === 'none'; },
    operatorEnabled() { return !!(this.runtimeContract && this.runtimeContract.enabled); },
    controlState(key) {
      const c = this.runtimeContract && this.runtimeContract.controls;
      if (!c) return 'editable';
      const v = c[key];
      if (v && typeof v === 'object' && v.state) return v.state;
      return v || 'editable';
    },
    controlHidden(key) {
      if (key === 'replicas' && this.isDockerRuntime()) return true;
      if (key === 'remoteUrl' && this.isDockerRuntime()) return true;
      return this.controlState(key) === 'hidden';
    },
    canDeploySandbox(s) {
      if (this.isNoneRuntime() || !this.operatorEnabled()) return false;
      if (this.isRemoteManagedSandbox(s)) return false;
      return this.controlState('deploy') === 'editable';
    },
    isRemoteManagedSandbox(s) {
      const url = this.pgText(s?.internalBaseUrl) || this.pgText(s?.internal_base_url) || '';
      if (!url || !this.isDockerRuntime()) return false;
      const derived = this.k8sName(s) || this.derivedContainerName(s?.name || '');
      if (!derived) return true;
      const managed = 'http://' + derived + ':8080/mcp';
      return url.trim() !== managed;
    },
    derivedContainerName(name) {
      const slug = String(name || '').trim().replace(/_/g, '-');
      return slug ? 'gratiamesh-mcp-' + slug : '';
    },
    pageSubtitle() {
      if (this.isDockerRuntime()) {
        return this.t('sandboxes.subtitleDocker', 'One MCP container per sandbox. Publish reloads command code without redeploy.');
      }
      if (this.isNoneRuntime()) {
        return this.t('sandboxes.subtitleNone', 'This environment does not deploy runners. Register a Remote MCP URL per sandbox.');
      }
      return this.t('sandboxes.subtitle', 'Deploy MCP runner pods, edit commands, and publish snapshots. Load % is CPU/RAM vs pod limits.');
    },

    async init() {
      await this.load();
      this._rtTimer = setInterval(() => this.refreshRuntime(), 30000);
    },

    pgText(v) {
      if (v == null) return '';
      if (typeof v === 'string') return v;
      if (v.Valid === false) return '';
      return v.String || '';
    },
    parseConfig(raw) {
      if (!raw) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      try {
        if (typeof raw !== 'string') return {};
        if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
        return JSON.parse(atob(raw));
      } catch (_e) { return {}; }
    },
    egressFromConfig(cfg) {
      const mode = String(cfg?.egress || cfg?.egressMode || '').toLowerCase();
      if (mode === 'internal' || mode === 'none' || mode === 'cluster') return 'internal';
      if (mode === 'web') return 'web';
      if (cfg?.egress_https === false || cfg?.egressHttps === false) return 'internal';
      return 'web';
    },
    normalizeLang(lang) {
      const v = String(lang || 'python').toLowerCase();
      if (v === 'node' || v === 'js' || v === 'javascript') return 'nodejs';
      if (v === 'golang') return 'go';
      if (v === 'nodejs' || v === 'go') return v;
      return 'python';
    },
    monacoLang(lang) {
      const v = this.normalizeLang(lang);
      if (v === 'nodejs') return 'javascript';
      if (v === 'go') return 'go';
      return 'python';
    },
    runtimeLabel(s) { return this.normalizeLang(s.runtimeLanguage || s.runtime_language); },
    k8sName(s) {
      const cfg = this.parseConfig(s.config);
      return cfg.k8s_name || cfg.k8sName || '';
    },
    replicasOf(s) {
      const n = Number(this.parseConfig(s.config).replicas);
      return Number.isFinite(n) ? n : 1;
    },
    replicasConfiguredLabel(s) {
      const n = this.replicasOf(s);
      if (n === 1) {
        return this.t('sandboxes.replicasConfigured', '{n} replica configured', { n });
      }
      return this.t('sandboxes.replicasConfiguredPlural', '{n} replicas configured', { n });
    },
    isPublished(s) { return !!(s.publishedAt || s.published_at); },
    statusLabel(s) { return String(s.status || 'draft').toLowerCase(); },
    statusClass(s) {
      const v = this.statusLabel(s);
      if (v === 'running' || v === 'published') return 'ok';
      if (v === 'deploying' || v === 'deployed') return 'warn';
      if (v === 'stopped' || v === 'draft') return 'muted';
      return 'off';
    },
    mcpServerId(s) {
      const id = s.mcpServerId ?? s.mcp_server_id;
      if (!id) return '';
      if (typeof id === 'string') return id;
      return id.UUID || id.uuid || '';
    },
    mcpName(s) {
      const linked = this.mcpServers.find((m) => m.id === this.mcpServerId(s));
      return linked?.name || s.name || '';
    },
    cmdsOf(s) { return this.commandsBySandbox[s.id] || []; },
    toolType(t) {
      return String(t?.toolType || t?.tool_type || '').toLowerCase();
    },
    toolMcpServer(t) {
      const cfg = this.parseConfig(t?.config);
      return cfg.mcp_server_name || cfg.mcpServerName || '';
    },
    toolMcpTool(t) {
      const cfg = this.parseConfig(t?.config);
      return cfg.mcp_tool_name || cfg.mcpToolName || t?.name || '';
    },
    agentEffectiveToolIds(a) {
      const ids = a?.effectiveToolIds || a?.effective_tool_ids || a?.toolIds || a?.tool_ids || [];
      return Array.isArray(ids) ? ids.map(String) : [];
    },
    /** Agents that effectively use MCP tools linked to this sandbox's commands. */
    agentsOf(s) {
      const server = this.mcpName(s);
      if (!server) return [];
      const cmdNames = new Set(this.cmdsOf(s).map((c) => c.name).filter(Boolean));
      const toolIds = new Set();
      for (const t of this.tools || []) {
        if (this.toolType(t) !== 'mcp') continue;
        if (this.toolMcpServer(t) !== server) continue;
        const toolName = this.toolMcpTool(t);
        if (cmdNames.size && toolName && !cmdNames.has(toolName)) continue;
        if (t?.id) toolIds.add(String(t.id));
      }
      if (!toolIds.size) return [];
      return (this.agents || []).filter((a) =>
        this.agentEffectiveToolIds(a).some((id) => toolIds.has(id))
      );
    },
    agentLinkTitle(a, s) {
      const cmds = this.cmdsOf(s).map((c) => c.name).filter(Boolean).join(', ');
      const base = a?.name || '';
      if (!cmds) return base;
      return this.t('sandboxes.agentUsesCommands', '{agent} · commands: {cmds}', {
        agent: base,
        cmds,
      });
    },
    parsePublishedSnapshot(sb) {
      const raw = sb?.publishedSnapshot ?? sb?.published_snapshot;
      if (!raw) return null;
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      try {
        if (typeof raw === 'string') {
          if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
          return JSON.parse(atob(raw));
        }
      } catch (_e) { /* ignore */ }
      return null;
    },
    publishedCommand(sb, name) {
      const snap = this.parsePublishedSnapshot(sb);
      const cmds = snap?.commands || [];
      const n = String(name || '').trim();
      return cmds.find((c) => c.name === n) || null;
    },
    sandboxMcpReachable(sb) {
      if (!sb) return false;
      const st = String(sb.status || '').toLowerCase();
      if (st === 'running' || st === 'deployed' || st === 'published') {
        if (this.pgText(sb.internalBaseUrl) || this.pgText(sb.internal_base_url)) return true;
      }
      const rt = this.runtimeBySandbox[sb.id];
      if (rt && Number(rt.podsReady || rt.pods_ready || 0) > 0) return true;
      return false;
    },
    defaultArgsFromSchema(schemaText) {
      try {
        const schema = typeof schemaText === 'string' ? JSON.parse(schemaText || '{}') : (schemaText || {});
        const props = schema.properties || {};
        const out = {};
        for (const [key, def] of Object.entries(props)) {
          const t = Array.isArray(def?.type) ? def.type[0] : def?.type;
          if (t === 'number' || t === 'integer') out[key] = 0;
          else if (t === 'boolean') out[key] = false;
          else if (t === 'array') out[key] = [];
          else if (t === 'object') out[key] = {};
          else out[key] = '';
        }
        return out;
      } catch (_e) {
        return {};
      }
    },
    get cmdMcpStatus() {
      if (!this.cmdEditing) {
        return { state: 'draft', title: '', detail: '', canTest: false, canPublish: false, testBlockedReason: '' };
      }
      const sb = this.sandboxes.find((x) => x.id === this.cmdsSandboxId);
      const name = (this.cmdForm.name || '').trim();
      if (!this.cmdForm.id) {
        return {
          state: 'draft',
          title: this.t('sandboxes.mcpStatusDraft', 'Not on MCP yet'),
          detail: this.t('sandboxes.mcpStatusDraftDetail', 'Save the command, then publish the sandbox snapshot.'),
          canTest: false,
          canPublish: false,
          testBlockedReason: this.t('sandboxes.testNeedSave', 'Save the command before testing.'),
        };
      }
      if (!this.cmdForm.enabled) {
        return {
          state: 'disabled',
          title: this.t('sandboxes.mcpStatusDisabled', 'Disabled'),
          detail: this.t('sandboxes.mcpStatusDisabledDetail', 'Disabled commands are excluded from the publish snapshot.'),
          canTest: false,
          canPublish: false,
          testBlockedReason: this.t('sandboxes.testNeedEnabled', 'Enable the command to test it on MCP.'),
        };
      }
      const pub = this.publishedCommand(sb, name);
      const reachable = this.sandboxMcpReachable(sb);
      if (!pub) {
        return {
          state: 'unpublished',
          title: this.t('sandboxes.mcpStatusUnpublished', 'Not published to MCP'),
          detail: this.t('sandboxes.mcpStatusUnpublishedDetail', 'This command is not in the last published snapshot. Click Publish now to Save, then publish to MCP.'),
          canTest: false,
          canPublish: true,
          testBlockedReason: this.t('sandboxes.testNeedPublish', 'Publish the sandbox so the command is available on MCP.'),
        };
      }
      const currentSource = (() => {
        try {
          return (window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-source')) || this.cmdForm.sourceText || '';
        } catch (_e) {
          return this.cmdForm.sourceText || '';
        }
      })();
      const pubSource = pub.source_code || pub.sourceCode || '';
      const stale = pubSource && currentSource && pubSource !== currentSource;
      if (!reachable) {
        return {
          state: 'offline',
          title: this.t('sandboxes.mcpStatusOffline', 'Published · MCP offline'),
          detail: this.t('sandboxes.mcpStatusOfflineDetail', 'In the last snapshot, but the MCP runner is not reachable. Deploy or wait for pods to become ready.'),
          canTest: false,
          canPublish: stale,
          testBlockedReason: this.t('sandboxes.testNeedDeploy', 'Deploy the sandbox (or wait for pods) before testing.'),
        };
      }
      if (stale) {
        return {
          state: 'stale',
          title: this.t('sandboxes.mcpStatusStale', 'Published code outdated'),
          detail: this.t(
            'sandboxes.mcpStatusStaleDetail',
            'Editor source differs from the code on MCP. Test call uses the deployed snapshot. Click Publish now to Save, then publish.',
          ),
          canTest: true,
          canPublish: true,
          testBlockedReason: '',
        };
      }
      return {
        state: 'live',
        title: this.t('sandboxes.mcpStatusLive', 'Available on MCP'),
        detail: this.t('sandboxes.mcpStatusLiveDetail', 'Published and reachable on the MCP runner. Test call runs this deployed code.'),
        canTest: true,
        canPublish: false,
        testBlockedReason: '',
      };
    },
    async saveAndPublishCurrentSandbox() {
      const sb = this.sandboxes.find((x) => x.id === this.cmdsSandboxId);
      if (!sb) return;
      const ok = await window.gmConfirm({
        title: this.t('sandboxes.saveAndPublishTitle', 'Save & publish'),
        message: this.t(
          'sandboxes.saveAndPublishConfirm',
          'Save this command, then publish the sandbox snapshot so MCP pods reload (~30s)?',
        ),
        confirmText: this.t('sandboxes.publishNow', 'Publish now'),
      });
      if (!ok) return;
      const saved = await this.saveCommand();
      if (!saved) return;
      this.saving = true;
      try {
        const res = await fetch('/api/v1/sandboxes/' + sb.id + '/publish', {
          method: 'POST',
          credentials: 'include',
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.publishFailed', 'Publish failed.');
          return;
        }
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.publishFailed', 'Publish failed.');
      } finally {
        this.saving = false;
      }
    },
    async publishCurrentSandbox() {
      return this.saveAndPublishCurrentSandbox();
    },
    rt(s) { return this.runtimeBySandbox[s.id] || null; },
    cpuPct(s) { const st = this.rt(s); return st ? st.cpuPercent ?? st.cpu_percent : null; },
    memPct(s) { const st = this.rt(s); return st ? st.memoryPercent ?? st.memory_percent : null; },
    loadKind(s) {
      const st = this.rt(s);
      if (!st) return 'empty';
      const total = st.podsTotal ?? st.pods_total ?? 0;
      if (total === 0) return 'nopods';
      if (!(st.metricsAvailable ?? st.metrics_available)) return 'nometrics';
      const c = Number(this.cpuPct(s));
      const m = Number(this.memPct(s));
      if (!Number.isFinite(c) && !Number.isFinite(m)) return 'nometrics';
      return 'bars';
    },
    podReady(s) {
      const st = this.rt(s);
      if (!st) return null;
      return st.podsReady ?? st.pods_ready ?? 0;
    },
    podTotal(s) {
      const st = this.rt(s);
      if (!st) return null;
      return st.podsTotal ?? st.pods_total ?? 0;
    },
    podLabel(s) {
      const total = this.podTotal(s);
      if (total == null) return '—';
      return `${this.podReady(s)}/${total}`;
    },
    podTip(s) {
      const total = this.podTotal(s);
      if (total == null) return '';
      const ready = this.podReady(s);
      return this.t('sandboxes.podsReadyTip', '{ready} ready of {total} pod(s)', { ready, total });
    },
    podClass(s) {
      const total = this.podTotal(s);
      if (total == null) return 'g2-pods--muted';
      if (total === 0) return 'g2-pods--muted';
      if (this.podReady(s) < total) return 'g2-pods--warn';
      return '';
    },
    formatCPU(milli) {
      if (milli == null || milli <= 0) return '—';
      if (milli >= 1000) return (milli / 1000).toFixed(2) + ' ' + this.t('sandboxes.cores', 'cores');
      return milli + 'm';
    },
    formatMem(bytes) {
      if (bytes == null || bytes <= 0) return '—';
      const mib = bytes / (1024 * 1024);
      if (mib >= 1024) return (mib / 1024).toFixed(1) + ' Gi';
      if (mib < 0.1) return '<1 Mi';
      return mib.toFixed(mib < 10 ? 1 : 0) + ' Mi';
    },
    loadTip(s) {
      const st = this.rt(s);
      if (!st) return '';
      return `CPU ${this.formatCPU(st.cpuMillicores ?? st.cpu_millicores)} / ${this.formatCPU(st.cpuLimitMillicores ?? st.cpu_limit_millicores)} · RAM ${this.formatMem(st.memoryBytes ?? st.memory_bytes)} / ${this.formatMem(st.memoryLimitBytes ?? st.memory_limit_bytes)}`;
    },
    pctLabel(v) {
      const n = Number(v);
      if (!Number.isFinite(n)) return '—';
      return n.toFixed(1) + '%' + (n > 100 ? ' +' : '');
    },
    pctClass(v) {
      const n = Number(v);
      if (!Number.isFinite(n)) return 'muted';
      if (n >= 90) return 'hot';
      if (n >= 75) return 'warn';
      return '';
    },
    barClass(v) {
      const n = Number(v);
      if (!Number.isFinite(n)) return 'off';
      if (n >= 90) return 'hot';
      if (n >= 75) return 'warn';
      return 'ok';
    },
    barW(v) {
      const n = Number(v);
      return Number.isFinite(n) ? Math.min(n, 100) : 0;
    },
    isHot(s) {
      const c = Number(this.cpuPct(s));
      const m = Number(this.memPct(s));
      return (Number.isFinite(c) && c >= 85) || (Number.isFinite(m) && m >= 85);
    },

    get countPublished() { return this.sandboxes.filter((s) => this.isPublished(s)).length; },
    get statusCounts() {
      const map = {};
      for (const s of this.sandboxes) {
        const k = this.statusLabel(s);
        map[k] = (map[k] || 0) + 1;
      }
      return Object.entries(map).map(([key, count]) => ({ key, label: key.toUpperCase(), count }));
    },
    get allSelected() {
      return this.filteredSandboxes.length > 0 && this.filteredSandboxes.every((s) => this.selectedIds.includes(s.id));
    },
    get filteredSandboxes() {
      const query = this.q.trim().toLowerCase();
      return this.sandboxes.filter((s) => {
        const st = this.statusLabel(s);
        const cmds = this.cmdsOf(s).map((c) => c.name).join(' ');
        const agents = this.agentsOf(s).map((a) => a.name).join(' ');
        const hay = `${s.name} ${this.runtimeLabel(s)} ${st} ${this.k8sName(s)} ${cmds} ${agents}`.toLowerCase();
        if (query && !hay.includes(query)) return false;
        if (this.statusFilter && st !== this.statusFilter) return false;
        if (this.publishedFilter === 'yes' && !this.isPublished(s)) return false;
        if (this.publishedFilter === 'no' && this.isPublished(s)) return false;
        return true;
      });
    },
    get activeCmds() { return this.commandsBySandbox[this.cmdsSandboxId] || []; },
    get sourceLabel() {
      const names = { python: 'Python', nodejs: 'JavaScript', go: 'Go' };
      const lang = this.currentRuntime();
      return this.t('sandboxes.sourceCodeLang', 'Source code ({lang})', { lang: names[lang] || lang });
    },
    get sourceHint() {
      const lang = this.currentRuntime();
      if (lang === 'nodejs') return this.t('sandboxes.sourceHintNode', 'Must export <code>async function execute(input)</code> or <code>module.exports = { execute }</code>.');
      if (lang === 'go') return this.t('sandboxes.sourceHintGo', 'Must define <code>func Execute(input map[string]any) (map[string]any, error)</code>.');
      return this.t('sandboxes.sourceHintPython', 'Must define <code>def execute(input: dict) -&gt; dict</code>.');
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
    parseSourceVersions(cmd) {
      const raw = cmd?.sourceVersions ?? cmd?.source_versions ?? [];
      if (typeof raw === 'string') {
        try {
          const parsed = JSON.parse(raw);
          return Array.isArray(parsed) ? parsed : [];
        } catch (_e) {
          return [];
        }
      }
      return Array.isArray(raw) ? raw : [];
    },
    versionOptionLabel(v, i) {
      // History is newest-first. Show chronological source # (oldest kept = Version 1).
      // Avoids confusing labels when legacy entries stored the row version (e.g. 6).
      const n = this.cmdSourceVersions.length - i;
      const raw = v.savedAt || v.saved_at || '';
      let date = raw || '—';
      try {
        const d = new Date(raw);
        if (!Number.isNaN(d.getTime())) {
          date = d.toLocaleString(window.i18nLocale === 'es' ? 'es' : 'en', {
            dateStyle: 'short',
            timeStyle: 'short',
          });
        }
      } catch (_e) { /* keep raw */ }
      return this.t('sandboxes.versionOption', 'Version {n} [{date}]', { n, date });
    },
    async recoverSelectedVersion() {
      const idx = parseInt(this.selectedVersionIdx, 10);
      const v = this.cmdSourceVersions[idx];
      if (!v) return;
      const code = v.sourceCode || v.source_code || '';
      const displayN = this.cmdSourceVersions.length - idx;
      const ok = await window.gmConfirm({
        title: this.t('sandboxes.recoverTitle', 'Recover version'),
        message: this.t(
          'sandboxes.recoverConfirm',
          'Load Version {n} into the editor? Unsaved changes in the editor will be replaced.',
          { n: displayN },
        ),
        confirmText: this.t('sandboxes.recover', 'Recover'),
      });
      if (!ok) return;
      this.cmdForm.sourceText = code;
      if (window.GMCodeEditor) GMCodeEditor.setValue('v2-sb-source', code);
    },
    currentRuntime() {
      const sb = this.sandboxes.find((s) => s.id === this.cmdsSandboxId);
      return this.normalizeLang(sb?.runtimeLanguage || sb?.runtime_language);
    },

    clearFilters() { this.statusFilter = ''; this.publishedFilter = ''; this.selectedIds = []; },
    setStatusFilter(v) { this.statusFilter = v; this.selectedIds = []; },
    setPublishedFilter(v) { this.publishedFilter = v; this.selectedIds = []; },
    toggleSelect(id) {
      this.selectedIds = this.selectedIds.includes(id)
        ? this.selectedIds.filter((x) => x !== id)
        : [...this.selectedIds, id];
    },
    toggleAll(checked) {
      this.selectedIds = checked ? this.filteredSandboxes.map((s) => s.id) : [];
    },

    async load() {
      const gen = ++this.loadGen;
      this.loading = true;
      this.actionError = '';
      try {
        const [rtRes, sr, mr, ar, tr, rr] = await Promise.all([
          fetch('/api/v1/sandboxes/runtime', { credentials: 'include' }),
          fetch('/api/v1/sandboxes', { credentials: 'include' }),
          fetch('/api/v1/mcp/servers', { credentials: 'include' }),
          fetch('/api/v1/agents', { credentials: 'include' }),
          fetch('/api/v1/tools', { credentials: 'include' }),
          fetch('/api/v1/sandboxes/runtime-stats', { credentials: 'include' }),
        ]);
        if (gen !== this.loadGen) return;
        this.runtimeContract = rtRes.ok ? (await rtRes.json()) : null;
        if (gen !== this.loadGen) return;
        this.sandboxes = sr.ok ? (await sr.json()) || [] : [];
        if (!Array.isArray(this.sandboxes)) this.sandboxes = [];
        this.mcpServers = mr.ok ? (await mr.json()) || [] : [];
        this.agents = ar.ok ? (await ar.json()) || [] : [];
        if (!Array.isArray(this.agents)) this.agents = [];
        this.tools = tr.ok ? (await tr.json()) || [] : [];
        if (!Array.isArray(this.tools)) this.tools = [];
        const stats = rr.ok ? await rr.json() : [];
        const rt = {};
        if (Array.isArray(stats)) {
          for (const row of stats) {
            const id = row.sandboxId || row.sandbox_id;
            if (id) rt[id] = row;
          }
        }
        this.runtimeBySandbox = rt;
        const cmds = {};
        await Promise.all(this.sandboxes.map(async (s) => {
          try {
            const r = await fetch('/api/v1/sandboxes/' + s.id + '/commands', { credentials: 'include' });
            cmds[s.id] = r.ok ? (await r.json()) || [] : [];
          } catch (_e) { cmds[s.id] = []; }
        }));
        if (gen !== this.loadGen) return;
        this.commandsBySandbox = cmds;
      } catch (_e) {
        if (gen !== this.loadGen) return;
        this.sandboxes = [];
      } finally {
        if (gen === this.loadGen) this.loading = false;
      }
    },
    async refreshRuntime() {
      try {
        const r = await fetch('/api/v1/sandboxes/runtime-stats', { credentials: 'include' });
        if (!r.ok) return;
        const stats = await r.json();
        const rt = {};
        if (Array.isArray(stats)) {
          for (const row of stats) {
            const id = row.sandboxId || row.sandbox_id;
            if (id) rt[id] = row;
          }
        }
        this.runtimeBySandbox = rt;
      } catch (_e) { /* ignore */ }
    },

    sandboxPayload(sb, config, extras) {
      const payload = {
        name: extras?.name ?? sb?.name ?? '',
        runtime_language: extras?.runtime_language ?? sb?.runtimeLanguage ?? sb?.runtime_language ?? 'python',
        status: sb?.status || 'draft',
        config,
      };
      const url = this.pgText(sb?.internalBaseUrl) || this.pgText(sb?.internal_base_url);
      if (url) payload.internal_base_url = url;
      const mcpId = this.mcpServerId(sb || {});
      if (mcpId) payload.mcp_server_id = mcpId;
      return payload;
    },

    openCreate() {
      this.editing = false;
      this.editingId = '';
      this.error = '';
      this.probeResult = null;
      this.probeRowNotice = '';
      this.form = { name: '', runtime: 'python', replicas: 1, scriptPolicy: 'standard', egress: 'internal', remoteUrl: '' };
      this.modalOpen = true;
    },
    openEdit(s) {
      this.editing = true;
      this.editingId = s.id;
      this.error = '';
      this.probeResult = null;
      this.probeRowNotice = '';
      const cfg = this.parseConfig(s.config);
      this.form = {
        name: s.name || '',
        runtime: this.normalizeLang(s.runtimeLanguage || s.runtime_language),
        replicas: Number.isFinite(Number(cfg.replicas)) ? Number(cfg.replicas) : 1,
        scriptPolicy: cfg.script_policy || cfg.scriptPolicy || 'open',
        egress: this.egressFromConfig(cfg),
        remoteUrl: this.pgText(s?.internalBaseUrl) || this.pgText(s?.internal_base_url) || '',
      };
      this.modalOpen = true;
    },
    async save() {
      if (!this.form.name.trim()) {
        this.error = this.t('sandboxes.nameRequired', 'Name is required.');
        return;
      }
      this.saving = true;
      this.error = '';
      const existing = this.editing ? this.sandboxes.find((x) => x.id === this.editingId) : null;
      const config = {};
      if (!this.isDockerRuntime()) {
        config.replicas = Number.isFinite(Number(this.form.replicas)) ? Number(this.form.replicas) : 1;
      } else {
        config.replicas = 1;
      }
      const runtime = this.normalizeLang(this.form.runtime);
      const prevRuntime = existing
        ? this.normalizeLang(existing.runtimeLanguage || existing.runtime_language)
        : '';
      if (!existing || runtime !== prevRuntime) {
        const d = this.deployDefaultsFor(runtime);
        config.resources = {
          limits: { cpu: d.cpuLimit, memory: d.memLimit },
          requests: { cpu: d.cpuRequest, memory: d.memRequest },
        };
      } else if (existing && !this.isDockerRuntime()) {
        const prev = this.parseConfig(existing.config);
        const prevK8s = prev.k8s_name || prev.k8sName;
        if (prevK8s) config.k8s_name = prevK8s;
        if (prev.resources) config.resources = prev.resources;
        if (prev.image) config.image = prev.image;
      } else if (existing) {
        const prev = this.parseConfig(existing.config);
        if (prev.resources) config.resources = prev.resources;
      }
      config.script_policy = this.form.scriptPolicy || 'standard';
      config.egress = this.form.egress === 'web' ? 'web' : 'internal';
      const body = this.sandboxPayload(existing, config, {
        name: this.form.name.trim(),
        runtime_language: this.normalizeLang(this.form.runtime),
      });
      if (!this.controlHidden('remoteUrl')) {
        const remoteUrl = (this.form.remoteUrl || '').trim();
        body.internal_base_url = remoteUrl;
      } else if (existing && this.isRemoteManagedSandbox(existing)) {
        const url = this.pgText(existing.internalBaseUrl) || this.pgText(existing.internal_base_url);
        if (url) body.internal_base_url = url;
      }
      try {
        const url = this.editing ? '/api/v1/sandboxes/' + this.editingId : '/api/v1/sandboxes';
        const res = await fetch(url, {
          method: this.editing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.saveFailed', 'Could not save the sandbox.');
          return;
        }
        this.modalOpen = false;
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.genericError', 'An error occurred. Try again.');
      } finally {
        this.saving = false;
      }
    },

    openDeploy(s) {
      const cfg = this.parseConfig(s.config);
      const res = cfg.resources || {};
      const req = res.requests || {};
      const lim = res.limits || {};
      const defaults = this.deployDefaultsFor(s.runtimeLanguage || s.runtime_language);
      this.deployId = s.id;
      this.deployLabel = s.name;
      const as = (cfg.autoscaling && typeof cfg.autoscaling === 'object') ? cfg.autoscaling : {};
      const ttl = cfg.snapshot_ttl_sec ?? cfg.snapshotTtlSec ?? 30;
      this.deployForm = {
        replicas: Number.isFinite(Number(cfg.replicas)) ? Number(cfg.replicas) : defaults.replicas,
        cpuLimit: lim.cpu || defaults.cpuLimit,
        memLimit: lim.memory || defaults.memLimit,
        cpuRequest: req.cpu || defaults.cpuRequest,
        memRequest: req.memory || defaults.memRequest,
        autoscaleEnabled: !!as.enabled,
        autoscaleMin: Number.isFinite(Number(as.min_replicas)) ? Number(as.min_replicas) : 1,
        autoscaleMax: Number.isFinite(Number(as.max_replicas)) ? Number(as.max_replicas) : 3,
        snapshotTtl: Number.isFinite(Number(ttl)) ? Number(ttl) : 30,
      };
      this.error = '';
      this.deployOpen = true;
    },
    async submitDeploy() {
      const sb = this.sandboxes.find((x) => x.id === this.deployId);
      if (!sb) return;
      const existing = this.parseConfig(sb.config);
      let merged = { ...existing };
      if (!this.isDockerRuntime()) {
        const replicas = Number(this.deployForm.replicas);
        if (!Number.isFinite(replicas) || replicas < 0 || replicas > 10) {
          this.error = this.t('sandboxes.replicasRange', 'Replicas must be between 0 and 10.');
          return;
        }
        merged.replicas = replicas;
      } else {
        merged.replicas = 1;
      }
      if (!this.isDockerRuntime() && this.deployForm.autoscaleEnabled) {
        let minR = Number(this.deployForm.autoscaleMin);
        let maxR = Number(this.deployForm.autoscaleMax);
        if (!Number.isFinite(minR) || minR < 0) minR = 1;
        if (!Number.isFinite(maxR) || maxR < 1) maxR = 3;
        if (maxR < minR) maxR = minR;
        merged.autoscaling = {
          ...((existing.autoscaling && typeof existing.autoscaling === 'object') ? existing.autoscaling : {}),
          enabled: true,
          min_replicas: minR,
          max_replicas: maxR,
        };
      } else if (!this.isDockerRuntime() && existing.autoscaling && typeof existing.autoscaling === 'object') {
        merged.autoscaling = { ...existing.autoscaling, enabled: false };
      }
      const resources = { ...(existing.resources || {}) };
      const limits = { ...(resources.limits || {}) };
      if (!this.isDockerRuntime()) {
        const requests = { ...(resources.requests || {}) };
        if (this.deployForm.cpuRequest) requests.cpu = this.deployForm.cpuRequest;
        if (this.deployForm.memRequest) requests.memory = this.deployForm.memRequest;
        if (Object.keys(requests).length) resources.requests = requests;
      } else {
        delete resources.requests;
      }
      if (this.deployForm.cpuLimit) limits.cpu = this.deployForm.cpuLimit;
      if (this.deployForm.memLimit) limits.memory = this.deployForm.memLimit;
      if (Object.keys(limits).length) resources.limits = limits;
      if (this.isDockerRuntime() && this.deployForm.snapshotTtl) {
        merged.snapshot_ttl_sec = String(this.deployForm.snapshotTtl);
      }
      if (Object.keys(resources).length) merged.resources = resources;
      this.saving = true;
      this.error = '';
      try {
        const putRes = await fetch('/api/v1/sandboxes/' + this.deployId, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(this.sandboxPayload(sb, merged)),
        });
        if (!putRes.ok) {
          const data = await putRes.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.deployConfigFailed', 'Could not save deploy config.');
          return;
        }
        const res = await fetch('/api/v1/sandboxes/' + this.deployId + '/deploy', { method: 'POST', credentials: 'include' });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.deployFailed', 'Deploy failed.');
          return;
        }
        this.deployOpen = false;
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.deployFailed', 'Deploy failed.');
      } finally {
        this.saving = false;
      }
    },

    async publish(s) {
      const n = this.cmdsOf(s).length;
      const ok = await window.gmConfirm({
        title: this.t('sandboxes.publishTitle', 'Publish sandbox'),
        message: this.t('sandboxes.publishConfirm', 'Publish {n} command(s) so MCP pods reload from the API (~30s)?', { n }),
        confirmText: this.t('sandboxes.publishConfirmBtn', 'Publish'),
      });
      if (!ok) return;
      const res = await fetch('/api/v1/sandboxes/' + s.id + '/publish', { method: 'POST', credentials: 'include' });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        this.actionError = data.error || this.t('sandboxes.publishFailed', 'Publish failed.');
      }
      await this.load();
    },
    async stop(s) {
      const ok = await window.gmConfirm({
        title: this.t('sandboxes.stopTitle', 'Stop sandbox'),
        message: this.t('sandboxes.stopConfirm', 'Scale {name} to 0 replicas?', { name: s.name }),
        confirmText: this.t('sandboxes.stopConfirmBtn', 'Stop'),
        danger: true,
      });
      if (!ok) return;
      const res = await fetch('/api/v1/sandboxes/' + s.id + '/stop', { method: 'POST', credentials: 'include' });
      if (!res.ok) this.actionError = this.t('sandboxes.stopFailed', 'Stop failed.');
      await this.load();
    },
    async restart(s) {
      const res = await fetch('/api/v1/sandboxes/' + s.id + '/restart', { method: 'POST', credentials: 'include' });
      if (!res.ok) this.actionError = this.t('sandboxes.restartFailed', 'Restart failed.');
      await this.load();
    },
    async openLogs(s) {
      this.logsText = this.t('common.loading', 'Loading…');
      this.logsOpen = true;
      const res = await fetch('/api/v1/sandboxes/' + s.id + '/logs?tail=300', { credentials: 'include' });
      const data = await res.json().catch(() => ({}));
      this.logsText = res.ok
        ? (data.logs || '')
        : this.t('sandboxes.logsFailed', 'Failed: {detail}', { detail: data.error || res.status });
    },
    invMcp(row) { return row.mcpServer ?? row.mcp_server ?? ''; },
    invTool(row) { return row.toolName ?? row.tool_name ?? ''; },
    invTime(row) {
      const raw = row.createdAt ?? row.created_at ?? '';
      return String(raw).replace('T', ' ').slice(0, 19);
    },
    invMs(row) {
      const n = Number(row.latencyMs ?? row.latency_ms ?? 0);
      return Number.isFinite(n) ? n : 0;
    },
    invOk(row) { return row.ok !== false; },
    get invSandboxOptions() {
      const seen = new Set();
      const out = [];
      for (const s of this.sandboxes) {
        const v = this.mcpName(s);
        if (!v || seen.has(v)) continue;
        seen.add(v);
        out.push({ value: v, label: s.name });
      }
      return out;
    },
    get filteredInvocations() {
      const f = this.invFilter;
      if (!f) return this.invRows;
      return this.invRows.filter((r) => this.invMcp(r) === f);
    },
    invPretty(value) {
      if (value == null || value === '') return '—';
      if (typeof value === 'object') {
        try { return JSON.stringify(value, null, 2); } catch { return String(value); }
      }
      const text = String(value);
      try { return JSON.stringify(JSON.parse(text), null, 2); } catch { return text; }
    },
    invDetailText(row) {
      if (!row) return '';
      const parts = [];
      const err = row.errorMessage ?? row.error_message;
      if (err) parts.push('Error: ' + err);
      parts.push('Args: ' + this.invPretty(row.argsJson ?? row.args_json));
      parts.push('Result: ' + this.invPretty(row.resultText ?? row.result_text));
      return parts.join('\n\n');
    },
    async openInvocations(s) {
      this.invFilter = s ? this.mcpName(s) : '';
      this.invSelected = null;
      this.invOpen = true;
      this.actionMenu = '';
      await this.loadInvocations();
    },
    async loadInvocations() {
      this.invLoading = true;
      this.invError = '';
      try {
        const res = await fetch('/api/v1/tool-invocations?limit=500', { credentials: 'include' });
        const data = res.ok ? await res.json() : [];
        this.invRows = Array.isArray(data) ? data : [];
        if (!res.ok) this.invError = this.t('sandboxes.invocationsFailed', 'Could not load invocations.');
      } catch (_e) {
        this.invRows = [];
        this.invError = this.t('sandboxes.invocationsFailed', 'Could not load invocations.');
      } finally {
        this.invLoading = false;
      }
    },

    async openDelete(s) {
      this.actionMenu = '';
      const ok = window.gmConfirm
        ? await window.gmConfirm({
            title: this.t('sandboxes.deleteConfirmTitle', 'Delete sandbox'),
            message: this.t(
              'sandboxes.deleteConfirmMsg',
              'Delete sandbox "{name}"? This removes the sandbox, its commands, published MCP snapshot, and Kubernetes deployment. This cannot be undone.',
              { name: s.name },
            ),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          })
        : false;
      if (!ok) return;
      this.saving = true;
      this.error = '';
      try {
        const res = await fetch('/api/v1/sandboxes/' + s.id, { method: 'DELETE', credentials: 'include' });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.deleteFailed', 'Could not delete the sandbox.');
          return;
        }
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.deleteFailed', 'Could not delete the sandbox.');
      } finally {
        this.saving = false;
      }
    },
    async bulkDelete() {
      if (!this.selectedIds.length) return;
      this.actionMenu = '';
      const ok = window.gmConfirm
        ? await window.gmConfirm({
            title: this.t('sandboxes.deleteConfirmTitleBulk', 'Delete sandboxes'),
            message: this.t(
              'sandboxes.bulkDeleteConfirm',
              'Delete {n} sandbox(es)? This removes each sandbox, its commands, published MCP snapshot, and Kubernetes deployment.',
              { n: this.selectedIds.length },
            ),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          })
        : false;
      if (!ok) return;
      this.saving = true;
      this.error = '';
      try {
        const results = await Promise.all(
          this.selectedIds.map((id) => fetch('/api/v1/sandboxes/' + id, { method: 'DELETE', credentials: 'include' }))
        );
        const failed = results.filter((r) => !r.ok && r.status !== 204);
        if (failed.length) {
          this.error = this.t('sandboxes.bulkDeletePartial', 'Could not delete {n} sandbox(es).', { n: failed.length });
        }
        this.selectedIds = [];
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.bulkDeleteFailed', 'Could not delete the sandboxes.');
      } finally {
        this.saving = false;
      }
    },

    openCommands(s) {
      this.cmdsSandboxId = s.id;
      this.cmdsLabel = s.name;
      this.cmdsOpen = true;
      this.actionMenu = '';
    },
    closeCommands() { this.cmdsOpen = false; },
    openCommandFromList(s, cmd) {
      this.cmdsSandboxId = s.id;
      this.cmdsLabel = s.name;
      this.actionMenu = '';
      return this.openCommandForm(cmd);
    },

    async openCommandForm(cmd) {
      const lang = this.currentRuntime();
      this.error = '';
      this.resetCmdTestUi();
      if (cmd) {
        this.cmdEditing = true;
        this.cmdSourceVersions = this.parseSourceVersions(cmd);
        this.selectedVersionIdx = '0';
        this.cmdForm = {
          id: cmd.id,
          name: cmd.name || '',
          description: this.pgText(cmd.description),
          enabled: cmd.enabled !== false,
          timeoutSec: cmd.executionTimeoutSec ?? cmd.execution_timeout_sec ?? (lang === 'go' ? 60 : 30),
          schemaText: JSON.stringify(cmd.inputSchema || cmd.input_schema || { type: 'object', properties: {} }, null, 2),
          sourceText: cmd.sourceCode || cmd.source_code || DEFAULT_SOURCES[lang],
        };
      } else {
        this.cmdEditing = false;
        this.cmdSourceVersions = [];
        this.selectedVersionIdx = '0';
        this.cmdForm = {
          id: '',
          name: '',
          description: '',
          enabled: true,
          timeoutSec: lang === 'go' ? 60 : 30,
          schemaText: JSON.stringify({ type: 'object', properties: {} }, null, 2),
          sourceText: DEFAULT_SOURCES[lang] || DEFAULT_SOURCES.python,
        };
      }
      this.cmdFormOpen = true;
      await this.$nextTick();
      if (window.applyI18n) window.applyI18n();
      await this.mountCmdEditors();
    },
    closeCommandForm() {
      this.cmdFormOpen = false;
      this.error = '';
      this.validateOk = '';
      this.cmdSourceVersions = [];
      this.resetCmdTestUi();
      if (window.GMCodeEditor) {
        GMCodeEditor.dispose('v2-sb-schema');
        GMCodeEditor.dispose('v2-sb-source');
        GMCodeEditor.dispose('v2-sb-cmd-test');
      }
    },
    resetCmdTestUi() {
      this.cmdTestResult = '';
      this.cmdTestTreeHtml = '';
      this.cmdTestIsJson = false;
      this.cmdTestHasResult = false;
      this.cmdTestOk = false;
      this.cmdTestMs = null;
      this.cmdTesting = false;
      this.cmdTestLogs = '';
      this.cmdTestLogsLoading = false;
    },
    resetModalTestUi() {
      this.testResult = '';
      this.testTreeHtml = '';
      this.testIsJson = false;
      this.testHasResult = false;
      this.testOk = false;
      this.testMs = null;
      this.testLogs = '';
      this.testLogsLoading = false;
    },
    escHtml(s) {
      return String(s)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
    },
    fmtDuration(ms) {
      if (ms == null || Number.isNaN(ms)) return '—';
      if (ms < 1000) return `${Math.round(ms)} ms`;
      return `${(ms / 1000).toFixed(2)} s`;
    },
    tryParseJson(raw) {
      if (raw == null) return { ok: false, value: null };
      if (typeof raw === 'object') return { ok: true, value: raw };
      if (typeof raw !== 'string') return { ok: false, value: null };
      const trimmed = raw.trim();
      if (!trimmed) return { ok: false, value: null };
      try {
        return { ok: true, value: JSON.parse(trimmed) };
      } catch (_e) {
        return { ok: false, value: null };
      }
    },
    buildJsonTreeHtml(value, depth = 0) {
      const openAttr = depth < 2 ? ' open' : '';
      if (value === null) return '<span class="g2-json-null">null</span>';
      if (typeof value === 'boolean') {
        return `<span class="g2-json-bool">${value ? 'true' : 'false'}</span>`;
      }
      if (typeof value === 'number') {
        return `<span class="g2-json-num">${this.escHtml(String(value))}</span>`;
      }
      if (typeof value === 'string') {
        return `<span class="g2-json-str">"${this.escHtml(value)}"</span>`;
      }
      if (Array.isArray(value)) {
        if (!value.length) return '<span class="g2-json-bracket">[]</span>';
        const rows = value.map((item, i) => (
          `<div class="g2-json-row">`
          + `<span class="g2-json-key">${i}</span><span class="g2-json-colon">:</span> `
          + `${this.buildJsonTreeHtml(item, depth + 1)}`
          + `</div>`
        )).join('');
        return `<details class="g2-json-node"${openAttr}>`
          + `<summary><span class="g2-json-bracket">[</span>`
          + `<span class="g2-json-hint">${value.length}</span></summary>`
          + `<div class="g2-json-children">${rows}</div>`
          + `<span class="g2-json-bracket">]</span></details>`;
      }
      if (typeof value === 'object') {
        const keys = Object.keys(value);
        if (!keys.length) return '<span class="g2-json-bracket">{}</span>';
        const rows = keys.map((k) => (
          `<div class="g2-json-row">`
          + `<span class="g2-json-key">"${this.escHtml(k)}"</span><span class="g2-json-colon">:</span> `
          + `${this.buildJsonTreeHtml(value[k], depth + 1)}`
          + `</div>`
        )).join('');
        return `<details class="g2-json-node"${openAttr}>`
          + `<summary><span class="g2-json-bracket">{</span>`
          + `<span class="g2-json-hint">${keys.length}</span></summary>`
          + `<div class="g2-json-children">${rows}</div>`
          + `<span class="g2-json-bracket">}</span></details>`;
      }
      return `<span class="g2-json-str">${this.escHtml(String(value))}</span>`;
    },
    applyParsedResult(target, raw, ok, ms) {
      const parsed = this.tryParseJson(raw);
      const text = typeof raw === 'string'
        ? raw
        : (raw == null ? '' : JSON.stringify(raw, null, 2));
      if (target === 'cmd') {
        this.cmdTestOk = !!ok;
        this.cmdTestMs = ms;
        this.cmdTestHasResult = true;
        if (parsed.ok) {
          this.cmdTestIsJson = true;
          this.cmdTestTreeHtml = this.buildJsonTreeHtml(parsed.value);
          this.cmdTestResult = JSON.stringify(parsed.value, null, 2);
        } else {
          this.cmdTestIsJson = false;
          this.cmdTestTreeHtml = '';
          this.cmdTestResult = text;
        }
      } else {
        this.testOk = !!ok;
        this.testMs = ms;
        this.testHasResult = true;
        if (parsed.ok) {
          this.testIsJson = true;
          this.testTreeHtml = this.buildJsonTreeHtml(parsed.value);
          this.testResult = JSON.stringify(parsed.value, null, 2);
        } else {
          this.testIsJson = false;
          this.testTreeHtml = '';
          this.testResult = text;
        }
      }
    },
    async refreshCmdTestLogs() {
      if (!this.cmdsSandboxId) return;
      this.cmdTestLogsLoading = true;
      try {
        const res = await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/logs?tail=300`, { credentials: 'include' });
        const data = await res.json().catch(() => ({}));
        this.cmdTestLogs = res.ok
          ? (data.logs || '')
          : (this.t('sandboxes.testLogsFailed', 'Failed to load logs') + ': ' + (data.error || res.status));
      } catch (_e) {
        this.cmdTestLogs = this.t('sandboxes.testLogsFailed', 'Failed to load logs') + ': network';
      } finally {
        this.cmdTestLogsLoading = false;
      }
    },
    async refreshTestLogs() {
      if (!this.cmdsSandboxId) return;
      this.testLogsLoading = true;
      try {
        const res = await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/logs?tail=300`, { credentials: 'include' });
        const data = await res.json().catch(() => ({}));
        this.testLogs = res.ok
          ? (data.logs || '')
          : (this.t('sandboxes.testLogsFailed', 'Failed to load logs') + ': ' + (data.error || res.status));
      } catch (_e) {
        this.testLogs = this.t('sandboxes.testLogsFailed', 'Failed to load logs') + ': network';
      } finally {
        this.testLogsLoading = false;
      }
    },
    async mountCmdEditors() {
      if (!window.GMCodeEditor) return;
      const lang = this.currentRuntime();
      const schemaEl = document.getElementById('v2-sb-cmd-schema');
      const sourceEl = document.getElementById('v2-sb-cmd-source');
      if (schemaEl) await GMCodeEditor.create(schemaEl, { id: 'v2-sb-schema', language: 'json', value: this.cmdForm.schemaText, height: '140px' });
      if (sourceEl) {
        await GMCodeEditor.create(sourceEl, {
          id: 'v2-sb-source',
          language: this.monacoLang(lang),
          value: this.cmdForm.sourceText,
          fillParent: true,
        });
      }
      if (this.cmdEditing && this.cmdForm.id) {
        const testEl = document.getElementById('v2-sb-cmd-test-args');
        const args = this.defaultArgsFromSchema(this.cmdForm.schemaText);
        if (testEl) {
          await GMCodeEditor.create(testEl, {
            id: 'v2-sb-cmd-test',
            language: 'json',
            value: JSON.stringify(args, null, 2),
            height: '140px',
          });
        }
      }
    },
    async runCmdFormTest() {
      if (!this.cmdForm.id) return;
      let args;
      try {
        args = JSON.parse((window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-cmd-test')) || '{}');
      } catch (_e) {
        this.applyParsedResult('cmd', this.t('sandboxes.invalidTestArgs', 'Invalid arguments JSON.'), false, null);
        return;
      }
      this.cmdTesting = true;
      this.cmdTestHasResult = true;
      this.cmdTestOk = false;
      this.cmdTestIsJson = false;
      this.cmdTestTreeHtml = '';
      this.cmdTestResult = this.t('sandboxes.invokingMcp', 'Invoking MCP…');
      this.cmdTestMs = null;
      const t0 = performance.now();
      try {
        const res = await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/commands/${this.cmdForm.id}/test`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ arguments: args }),
        });
        const ms = performance.now() - t0;
        const data = await res.json().catch(() => ({}));
        if (res.ok) {
          this.applyParsedResult('cmd', data.result ?? data, true, ms);
        } else {
          this.applyParsedResult(
            'cmd',
            this.t('sandboxes.testError', 'Error') + ': ' + (data.error || res.status),
            false,
            ms,
          );
        }
        this.refreshCmdTestLogs();
      } catch (_e) {
        this.applyParsedResult(
          'cmd',
          this.t('sandboxes.testError', 'Error') + ': network',
          false,
          performance.now() - t0,
        );
      } finally {
        this.cmdTesting = false;
      }
    },
    async validateCommand() {
      const sourceCode = (window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-source')) || this.cmdForm.sourceText || '';
      this.error = '';
      this.validateOk = '';
      if (!sourceCode.trim()) {
        this.error = this.t('sandboxes.sourceRequired', 'Source code is required.');
        return false;
      }
      this.validating = true;
      try {
        const res = await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/commands/validate`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({
            name: this.cmdForm.name.trim() || 'draft',
            source_code: sourceCode,
            source_language: this.currentRuntime(),
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.error = data.error || this.t('sandboxes.validateFailed', 'Validation failed.');
          return false;
        }
        this.validateOk = this.t(
          'sandboxes.validateOk',
          'Code looks good for script_policy={policy} ({lang}).',
          { policy: data.script_policy || 'open', lang: data.language || this.currentRuntime() },
        );
        return true;
      } catch (_e) {
        this.error = this.t('sandboxes.validateFailed', 'Validation failed.');
        return false;
      } finally {
        this.validating = false;
      }
    },
    async saveCommand() {
      const sourceCode = (window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-source')) || this.cmdForm.sourceText || '';
      if (!sourceCode.trim()) {
        this.error = this.t('sandboxes.sourceRequired', 'Source code is required.');
        return false;
      }
      let inputSchema;
      try {
        inputSchema = JSON.parse((window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-schema')) || this.cmdForm.schemaText || '{}');
      } catch (_e) {
        this.error = this.t('sandboxes.invalidSchema', 'Invalid input schema JSON.');
        return false;
      }
      // Dry-run policy first so the admin sees feedback before persist.
      const ok = await this.validateCommand();
      if (!ok) return false;
      this.saving = true;
      this.error = '';
      const body = {
        name: this.cmdForm.name.trim(),
        description: this.cmdForm.description.trim(),
        enabled: !!this.cmdForm.enabled,
        execution_timeout_sec: parseInt(this.cmdForm.timeoutSec, 10) || 30,
        input_schema: inputSchema,
        source_code: sourceCode,
        source_language: this.currentRuntime(),
      };
      const sid = this.cmdsSandboxId;
      const url = this.cmdForm.id
        ? `/api/v1/sandboxes/${sid}/commands/${this.cmdForm.id}`
        : `/api/v1/sandboxes/${sid}/commands`;
      try {
        const res = await fetch(url, {
          method: this.cmdForm.id ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.saveCommandFailed', 'Could not save the command.');
          this.validateOk = '';
          return false;
        }
        const payload = await res.json().catch(() => null);
        const saved = payload && payload.command ? payload.command : payload;
        await this.load();
        if (saved && saved.id) {
          this.cmdEditing = true;
          this.cmdForm.id = saved.id;
          this.cmdForm.name = saved.name || this.cmdForm.name;
          this.cmdForm.sourceText = sourceCode;
          this.cmdForm.schemaText = JSON.stringify(inputSchema, null, 2);
          this.cmdSourceVersions = this.parseSourceVersions(saved);
          this.cmdFormOpen = true;
          await this.$nextTick();
          await this.mountCmdEditors();
          return true;
        }
        this.closeCommandForm();
        return true;
      } catch (_e) {
        this.error = this.t('sandboxes.saveCommandFailed', 'Could not save the command.');
        return false;
      } finally {
        this.saving = false;
      }
    },
    async deleteCommand(c) {
      const ok = await window.gmConfirm({
        title: this.t('sandboxes.deleteCommandTitle', 'Delete command'),
        message: this.t('sandboxes.deleteCommandConfirm', 'Delete command {name}?', { name: c.name }),
        confirmText: this.t('common.delete', 'Delete'),
        danger: true,
      });
      if (!ok) return;
      await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/commands/${c.id}`, { method: 'DELETE', credentials: 'include' });
      await this.load();
    },

    async openTest(c) {
      this.testCmdId = c.id;
      this.testLabel = c.name;
      this.resetModalTestUi();
      this.testOpen = true;
      await this.$nextTick();
      if (window.GMCodeEditor) {
        const el = document.getElementById('v2-sb-test-args');
        if (el) await GMCodeEditor.create(el, { id: 'v2-sb-test', language: 'json', value: '{}', height: '160px' });
      }
    },
    closeTest() {
      this.testOpen = false;
      this.resetModalTestUi();
      if (window.GMCodeEditor) GMCodeEditor.dispose('v2-sb-test');
    },
    async runTest() {
      let args;
      try {
        args = JSON.parse((window.GMCodeEditor && GMCodeEditor.getValue('v2-sb-test')) || '{}');
      } catch (_e) {
        this.applyParsedResult('modal', this.t('sandboxes.invalidTestArgs', 'Invalid arguments JSON.'), false, null);
        return;
      }
      this.saving = true;
      this.testHasResult = true;
      this.testOk = false;
      this.testIsJson = false;
      this.testTreeHtml = '';
      this.testResult = this.t('sandboxes.invokingMcp', 'Invoking MCP…');
      this.testMs = null;
      const t0 = performance.now();
      try {
        const res = await fetch(`/api/v1/sandboxes/${this.cmdsSandboxId}/commands/${this.testCmdId}/test`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ arguments: args }),
        });
        const ms = performance.now() - t0;
        const data = await res.json().catch(() => ({}));
        if (res.ok) {
          this.applyParsedResult('modal', data.result ?? data, true, ms);
        } else {
          this.applyParsedResult(
            'modal',
            this.t('sandboxes.testError', 'Error') + ': ' + (data.error || res.status),
            false,
            ms,
          );
        }
        this.refreshTestLogs();
      } catch (_e) {
        this.applyParsedResult(
          'modal',
          this.t('sandboxes.testError', 'Error') + ': network',
          false,
          performance.now() - t0,
        );
      } finally {
        this.saving = false;
      }
    },

    openWizard(c) {
      const sb = this.sandboxes.find((s) => s.id === this.cmdsSandboxId);
      this.wizCmd = c;
      this.error = '';
      this.wizForm = {
        name: c.name,
        mcpServer: this.mcpName(sb || {}),
        mcpTool: c.name,
        timeoutSec: Math.max(c.executionTimeoutSec ?? c.execution_timeout_sec ?? 30, 30),
        agentIds: [],
      };
      this.wizOpen = true;
    },
    toggleWizAgent(id) {
      this.wizForm.agentIds = this.wizForm.agentIds.includes(id)
        ? this.wizForm.agentIds.filter((x) => x !== id)
        : [...this.wizForm.agentIds, id];
    },
    async submitWizard() {
      const c = this.wizCmd;
      if (!c) return;
      let inputSchema = { type: 'object' };
      try { inputSchema = c.inputSchema || c.input_schema || inputSchema; } catch (_e) { /* keep */ }
      this.saving = true;
      this.error = '';
      try {
        const res = await fetch('/api/v1/tools', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({
            name: this.wizForm.name.trim(),
            tool_type: 'mcp',
            description: this.pgText(c.description) || `MCP tool ${c.name}`,
            enabled: true,
            config: {
              mcp_server_name: this.wizForm.mcpServer.trim(),
              mcp_tool_name: this.wizForm.mcpTool.trim(),
              timeout_ms: Math.max(1, parseInt(this.wizForm.timeoutSec, 10) || 60) * 1000,
              input_schema: inputSchema,
            },
          }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || this.t('sandboxes.createToolFailed', 'Could not create the tool.');
          return;
        }
        const tool = await res.json();
        for (const agentId of this.wizForm.agentIds) {
          const tr = await fetch('/api/v1/agents/' + agentId + '/tools', { credentials: 'include' });
          const current = tr.ok ? await tr.json() : [];
          const ids = (Array.isArray(current) ? current : []).map((t) => t.id);
          if (!ids.includes(tool.id)) ids.push(tool.id);
          await fetch('/api/v1/agents/' + agentId + '/tools', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({ tool_ids: ids }),
          });
        }
        this.wizOpen = false;
        await this.load();
      } catch (_e) {
        this.error = this.t('sandboxes.createToolFailed', 'Could not create the tool.');
      } finally {
        this.saving = false;
      }
    },
  }));
});
