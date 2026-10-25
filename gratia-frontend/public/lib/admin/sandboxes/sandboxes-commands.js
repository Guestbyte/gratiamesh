/* g2SandboxesCommandsPart — mixin for g2Sandboxes */
(function () {
  window.g2SandboxesCommandsPart = function () {
    return {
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
          sourceText: cmd.sourceCode || cmd.source_code || window.g2SandboxesDefaultSources[lang],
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
          sourceText: window.g2SandboxesDefaultSources[lang] || window.g2SandboxesDefaultSources.python,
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
    };
  };
})();
