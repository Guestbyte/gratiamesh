    document.addEventListener('alpine:init', () => {
      const JUDGE_KINDS = ['exact_match', 'contains', 'not_contains', 'similarity', 'tool_called', 'tool_not_called', 'llm_adherence', 'llm_custom'];

      window.Alpine.data('g2EvalSuites', () => ({
        helpSec: null,
        helpCatalog: {
          page: {
            titleKey: 'eval.helpSuitesTitle', title: 'About Eval suites',
            intros: [{ key: 'eval.helpSuitesIntro', fallback: 'A suite is a reusable evaluation config: a dataset (pinned or latest), a target (agent or LLM), judge kinds, thresholds and an optional schedule.' }],
            fields: [
              { labelKey: 'eval.dataset', label: 'Dataset', textKey: 'eval.helpSuitesDataset', fallback: 'pin a specific version or follow the latest published one.' },
              { labelKey: 'eval.target', label: 'Target', textKey: 'eval.helpSuitesTarget', fallback: 'agent (with system prompt) or LLM (raw completions).' },
              { labelKey: 'eval.judges', label: 'Judges', textKey: 'eval.helpSuitesJudges', fallback: 'exact_match, contains, similarity, llm_adherence, llm_custom — one primary.' },
              { labelKey: 'eval.schedule', label: 'Schedule', textKey: 'eval.helpSuitesSchedule', fallback: 'daily-to-30d cadence; runs are enqueued as background jobs.' },
            ],
            noteKey: 'eval.helpSuitesNote', noteFallback: 'Thresholds (pass_rate_min, adherence_min, regression_delta_pp) drive run comparison vs baseline.',
          },
          form: {
            titleKey: 'eval.helpSuitesFormTitle', title: 'Suite form',
            intros: [{ key: 'eval.helpSuitesFormIntro', fallback: 'Configure dataset, target, judges, thresholds, budgets and notifications.' }],
            fields: [
              { labelKey: 'eval.thresholds', label: 'Thresholds', textKey: 'eval.helpSuitesFormThresholds', fallback: 'min pass rate, min adherence score and regression delta in percentage points.' },
              { labelKey: 'eval.budgets', label: 'Budgets', textKey: 'eval.helpSuitesFormBudgets', fallback: 'concurrency, max cost per run and per-case timeout.' },
            ],
          },
          detail: {
            titleKey: 'eval.helpSuitesDetailTitle', title: 'Suite detail',
            intros: [{ key: 'eval.helpSuitesDetailIntro', fallback: 'Review the pinned dataset, target, judges, thresholds and schedule; then run or schedule from here.' }],
          },
          improve: {
            titleKey: 'eval.helpSuitesImproveTitle', title: 'Auto-improve prompt',
            intros: [{ key: 'eval.helpSuitesImproveIntro', fallback: 'Runs eval cycles that propose system prompt variants and keep the best one by pass rate.' }],
            fields: [
              { labelKey: 'eval.maxCycles', label: 'Improve cycles', textKey: 'eval.helpSuitesImproveCycles', fallback: '1–8 cycles after the baseline measurement.' },
              { labelKey: 'eval.acceptCycle', label: 'Accept', textKey: 'eval.helpSuitesImproveAccept', fallback: 'applies the proposed prompt to the target (audited against the hard gate).' },
            ],
          },
          schedule: {
            titleKey: 'eval.helpSuitesScheduleTitle', title: 'Schedule',
            intros: [{ key: 'eval.helpSuitesScheduleIntro', fallback: 'Choose daily to monthly cadence. Runs are enqueued and visible in Eval runs.' }],
            fields: [
              { labelKey: 'eval.scheduleCron', label: 'Interval', textKey: 'eval.helpSuitesScheduleCron', fallback: 'days only (1d, 2d, 3d, 7d, 14d, 30d); no hourly options.' },
            ],
          },
        },

        loading: true,
        canManage: false,
        saving: false,
        items: [],
        datasets: [],
        versions: [],
        detailVersions: [],
        agents: [],
        llms: [],
        users: [],
        runAsUserId: '',
        q: '',
        msg: '',
        formOpen: false,
        editing: false,
        editingId: null,
        formError: '',
        form: {
          name: '', description: '', dataset_id: '', pinned_dataset_version_id: '',
          use_latest_dataset_version: true, target_kind: 'agent', target_agent_id: '', target_llm_id: '', target_override_llm_id: '',
          judge_llm_id: '', schedule_enabled: false, schedule_cron: '7d',
          judgeKinds: { exact_match: true, contains: true, not_contains: false, similarity: true, tool_called: false, tool_not_called: false, llm_adherence: true, llm_custom: false },
          customJudgePrompt: '',
          toolCalledName: '',
          toolNotCalledName: '',
          notContainsText: '',
          thresholds: { pass_rate_min: 0, adherence_min: 4, regression_delta_pp: 5 },
          budgets: { concurrency: 3, max_cost_usd: 10, timeout_per_case_sec: 120 },
          notify: { enabled: false, on_threshold: true, on_regression: true, schedule_only: false, roles_str: 'admin', emails_str: '' },
        },
        detail: null,
        schedOpen: false,
        schedTarget: null,
        sched: { enabled: false, schedule_cron: '7d' },
        schedError: '',
        improveOpen: false,
        improveTarget: null,
        improve: { max_cycles: 3, researcher_llm_id: '' },
        improveError: '',
        improveStarting: false,
        improveJob: null,
        improvePollTimer: null,
        acceptHistory: [],

        emptyForm() {
          return {
            name: '', description: '', dataset_id: '', pinned_dataset_version_id: '',
            use_latest_dataset_version: true, target_kind: 'agent', target_agent_id: '', target_llm_id: '', target_override_llm_id: '',
            judge_llm_id: '', schedule_enabled: false, schedule_cron: '7d',
            judgeKinds: { exact_match: true, contains: true, not_contains: false, similarity: true, tool_called: false, tool_not_called: false, llm_adherence: true, llm_custom: false },
            customJudgePrompt: '',
            toolCalledName: '',
            toolNotCalledName: '',
            notContainsText: '',
            thresholds: { pass_rate_min: 0, adherence_min: 4, regression_delta_pp: 5 },
            budgets: { concurrency: 3, max_cost_usd: 10, timeout_per_case_sec: 120 },
            notify: { enabled: false, on_threshold: true, on_regression: true, schedule_only: false, roles_str: 'admin', emails_str: '' },
          };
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
        get filtered() {
          const q = (this.q || '').trim().toLowerCase();
          if (!q) return this.items;
          return this.items.filter((r) => (r.name || '').toLowerCase().includes(q));
        },
        fmtDate(d) {
          if (!d) return '—';
          const dt = new Date(d);
          return isNaN(dt) ? '—' : dt.toLocaleString();
        },
        normalizeSchedule(cron) {
          const c = String(cron || '').trim().toLowerCase();
          if (c === '24h') return '1d';
          if (['1d', '2d', '3d', '7d', '14d', '30d'].includes(c)) return c;
          return '7d';
        },
        scheduleLabel(cron) {
          const preset = this.normalizeSchedule(cron);
          const days = { '1d': 1, '2d': 2, '3d': 3, '7d': 7, '14d': 14, '30d': 30 }[preset] || 7;
          if (days === 1) return this.t('eval.scheduleEveryDay', 'Every day');
          return this.t('eval.scheduleEveryN', 'Every {n} days', { n: days });
        },
        parseJson(raw) {
          if (!raw) return null;
          if (typeof raw === 'object') return raw;
          try { return JSON.parse(raw); } catch { return null; }
        },
        notifyFromRow(row) {
          const n = this.parseJson(row?.notify) || {};
          return {
            enabled: !!n.enabled,
            on_threshold: n.on_threshold !== false,
            on_regression: n.on_regression !== false,
            schedule_only: !!n.schedule_only,
            roles_str: Array.isArray(n.roles) ? n.roles.join(', ') : (n.roles_str || 'admin'),
            emails_str: Array.isArray(n.emails) ? n.emails.join(', ') : '',
          };
        },
        notifyPayload() {
          const roles = String(this.form.notify?.roles_str || '')
            .split(',').map((s) => s.trim().toLowerCase()).filter(Boolean);
          const emails = String(this.form.notify?.emails_str || '')
            .split(',').map((s) => s.trim().toLowerCase()).filter(Boolean);
          return {
            enabled: !!this.form.notify?.enabled,
            on_threshold: this.form.notify?.on_threshold !== false,
            on_regression: this.form.notify?.on_regression !== false,
            schedule_only: !!this.form.notify?.schedule_only,
            roles: roles.length ? roles : ['admin'],
            emails,
          };
        },
        targetLabel(row) {
          if (!row) return '—';
          if (row.target_kind === 'llm') {
            const l = this.llms.find((x) => x.id === row.target_llm_id);
            const name = l ? (l.name || l.id) : (row.target_llm_id || 'llm');
            return this.t('eval.targetKindLlmShort', 'LLM') + ' · ' + name;
          }
          const a = this.agents.find((x) => x.id === row.target_agent_id);
          return a ? a.name : (row.target_agent_id || 'agent');
        },
        datasetName(id) {
          if (!id) return '—';
          const d = this.datasets.find((x) => x.id === id);
          return d ? d.name : id.slice(0, 8);
        },
        pinnedVersionLabel(row) {
          if (!row) return '—';
          const list = this.detailVersions.length ? this.detailVersions : this.versions;
          const v = list.find((x) => x.id === row.pinned_dataset_version_id);
          if (v) return 'v' + v.version + ' · ' + v.stage + ' · ' + v.row_count + ' rows';
          return row.pinned_dataset_version_id ? row.pinned_dataset_version_id.slice(0, 8) + '…' : '—';
        },
        parseJudgesList(raw) {
          const arr = this.parseJson(raw);
          if (!Array.isArray(arr)) return [];
          return arr.map((j) => ({ kind: j.kind || j.name || '?', primary: !!j.primary }));
        },
        thresholdsOf(row) {
          return this.parseJson(row?.thresholds) || {};
        },
        budgetsOf(row) {
          return this.parseJson(row?.budgets) || {};
        },
        fmtThreshold(row, key) {
          const v = this.thresholdsOf(row)[key];
          return v == null || v === '' ? '—' : String(v);
        },
        fmtBudget(row, key) {
          const v = this.budgetsOf(row)[key];
          return v == null || v === '' ? '—' : String(v);
        },
        judgeKindsFrom(raw) {
          const kinds = { exact_match: false, contains: false, not_contains: false, similarity: false, tool_called: false, tool_not_called: false, llm_adherence: false, llm_custom: false };
          const arr = this.parseJson(raw);
          if (Array.isArray(arr) && arr.length) {
            arr.forEach((j) => {
              const k = j.kind || j.name;
              if (k && Object.prototype.hasOwnProperty.call(kinds, k)) kinds[k] = true;
            });
            return kinds;
          }
          return { exact_match: true, contains: true, not_contains: false, similarity: true, tool_called: false, tool_not_called: false, llm_adherence: true, llm_custom: false };
        },
        judgeConfigFrom(raw, kind, key) {
          const arr = this.parseJson(raw);
          if (!Array.isArray(arr)) return '';
          const found = arr.find((j) => (j.kind || j.name) === kind);
          const cfg = found && found.config;
          return (cfg && cfg[key]) ? String(cfg[key]) : '';
        },
        customJudgePromptFrom(raw) {
          return this.judgeConfigFrom(raw, 'llm_custom', 'system_prompt');
        },
        buildJudgesPayload() {
          const selected = JUDGE_KINDS.filter((k) => this.form.judgeKinds[k]);
          const primary = selected.includes('llm_adherence')
            ? 'llm_adherence'
            : (selected.includes('llm_custom') ? 'llm_custom' : selected[0]);
          return selected.map((k) => {
            const j = { kind: k, name: k, primary: k === primary };
            if (k === 'llm_custom') {
              j.config = { system_prompt: (this.form.customJudgePrompt || '').trim() };
            } else if (k === 'tool_called') {
              const tool = (this.form.toolCalledName || '').trim();
              j.name = tool ? ('tool_called:' + tool) : k;
              j.config = { tool };
            } else if (k === 'tool_not_called') {
              const tool = (this.form.toolNotCalledName || '').trim();
              j.name = tool ? ('tool_not_called:' + tool) : k;
              j.config = { tool };
            } else if (k === 'not_contains') {
              const text = (this.form.notContainsText || '').trim();
              if (text) j.config = { text };
            }
            return j;
          });
        },

        async loadEvalPerms() {
          const perms = window.gmEnsurePermissions ? await window.gmEnsurePermissions() : [];
          this.canManage = window.gmHasPerm ? window.gmHasPerm(perms, 'eval.manage') : perms.includes('eval.manage');
        },
        async boot() {
          const params = new URLSearchParams(window.location.search);
          const preDataset = params.get('dataset_id') || '';
          await this.loadEvalPerms();
          await Promise.all([this.loadDatasets(), this.loadAgents(), this.loadLlms(), this.loadUsers(), this.load()]);
          if (preDataset && this.canManage) {
            this.openCreate();
            this.form.dataset_id = preDataset;
            await this.onDatasetChange();
          }
        },
        async load() {
          this.loading = true;
          try {
            const res = await fetch('/api/v1/eval/suites?limit=100&offset=0', { credentials: 'include' });
            if (!res.ok) throw new Error('HTTP ' + res.status);
            const data = await res.json();
            this.items = data.items || [];
          } catch (e) {
            this.items = [];
            this.msg = String(e?.message || e);
          } finally {
            this.loading = false;
          }
        },
        async loadDatasets() {
          try {
            const res = await fetch('/api/v1/eval/datasets?limit=100&offset=0', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.datasets = data.items || [];
          } catch { this.datasets = []; }
        },
        async loadAgents() {
          try {
            const res = await fetch('/api/v1/agents', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const list = Array.isArray(data) ? data : (data.items || data.agents || []);
            this.agents = list.filter((a) => a.enabled !== false);
          } catch { this.agents = []; }
        },
        async loadLlms() {
          try {
            const res = await fetch('/api/v1/llm', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const list = Array.isArray(data) ? data : (data.items || data.llms || []);
            this.llms = list.filter((l) => {
              if (l.enabled === false) return false;
              const blob = ((l.name || '') + ' ' + (l.modelName || l.model_name || '') + ' ' + (l.purpose || '')).toLowerCase();
              return !/embed|embedding/.test(blob);
            });
          } catch { this.llms = []; }
        },
        async loadVersionsFor(datasetId) {
          if (!datasetId) return [];
          try {
            const res = await fetch('/api/v1/eval/datasets/' + datasetId, { credentials: 'include' });
            if (!res.ok) return [];
            const data = await res.json();
            return data.versions || [];
          } catch { return []; }
        },
        async onDatasetChange() {
          this.form.pinned_dataset_version_id = '';
          this.versions = [];
          const id = this.form.dataset_id;
          if (!id) return;
          this.versions = await this.loadVersionsFor(id);
          if (this.versions.length) this.form.pinned_dataset_version_id = this.versions[0].id;
        },

        openCreate() {
          this.editing = false;
          this.editingId = null;
          this.formError = '';
          this.form = this.emptyForm();
          this.versions = [];
          this.formOpen = true;
        },
        async openEdit(row) {
          if (!row) return;
          this.editing = true;
          this.editingId = row.id;
          this.formError = '';
          const th = this.thresholdsOf(row);
          const bu = this.budgetsOf(row);
          this.form = {
            name: row.name || '',
            description: row.description || '',
            dataset_id: row.dataset_id || '',
            pinned_dataset_version_id: row.pinned_dataset_version_id || '',
            use_latest_dataset_version: !!row.use_latest_dataset_version,
            target_kind: row.target_kind === 'llm' ? 'llm' : 'agent',
            target_agent_id: row.target_agent_id || '',
            target_llm_id: row.target_llm_id || '',
            target_override_llm_id: (row.target_overrides && row.target_overrides.llm_id) || '',
            judge_llm_id: row.judge_llm_id || '',
            schedule_enabled: !!row.schedule_enabled,
            schedule_cron: this.normalizeSchedule(row.schedule_cron),
            judgeKinds: this.judgeKindsFrom(row.judges),
            customJudgePrompt: this.customJudgePromptFrom(row.judges),
            toolCalledName: this.judgeConfigFrom(row.judges, 'tool_called', 'tool'),
            toolNotCalledName: this.judgeConfigFrom(row.judges, 'tool_not_called', 'tool'),
            notContainsText: this.judgeConfigFrom(row.judges, 'not_contains', 'text'),
            thresholds: {
              pass_rate_min: th.pass_rate_min != null ? Number(th.pass_rate_min) : 0,
              adherence_min: th.adherence_min != null ? Number(th.adherence_min) : 4,
              regression_delta_pp: th.regression_delta_pp != null ? Number(th.regression_delta_pp) : 5,
            },
            budgets: {
              concurrency: bu.concurrency != null ? Number(bu.concurrency) : 3,
              max_cost_usd: bu.max_cost_usd != null ? Number(bu.max_cost_usd) : 10,
              timeout_per_case_sec: bu.timeout_per_case_sec != null ? Number(bu.timeout_per_case_sec) : 120,
            },
            notify: this.notifyFromRow(row),
          };
          if (this.form.dataset_id) {
            const keep = this.form.pinned_dataset_version_id;
            await this.onDatasetChange();
            if (keep) this.form.pinned_dataset_version_id = keep;
          }
          this.formOpen = true;
        },
        async openDetail(row) {
          this.detail = row;
          this.detailVersions = [];
          if (row?.dataset_id) {
            this.detailVersions = await this.loadVersionsFor(row.dataset_id);
          }
        },

        async saveSuite() {
          this.formError = '';
          if (!(this.form.name || '').trim()) {
            this.formError = this.t('eval.nameRequired', 'Name is required');
            return;
          }
          if (!this.form.dataset_id || !this.form.pinned_dataset_version_id) {
            this.formError = this.t('eval.datasetVersionRequired', 'Dataset and pinned version are required');
            return;
          }
          const kind = this.form.target_kind === 'llm' ? 'llm' : 'agent';
          if (kind === 'agent' && !this.form.target_agent_id) {
            this.formError = this.t('eval.agentRequired', 'Target agent is required');
            return;
          }
          if (kind === 'llm' && !this.form.target_llm_id) {
            this.formError = this.t('eval.llmRequired', 'Target LLM is required');
            return;
          }
          const judges = this.buildJudgesPayload();
          if (!judges.length) {
            this.formError = this.t('eval.judgesRequired', 'Select at least one judge');
            return;
          }
          if (this.form.judgeKinds.llm_custom && !(this.form.customJudgePrompt || '').trim()) {
            this.formError = this.t('eval.customJudgePromptRequired', 'Custom judge system prompt is required');
            return;
          }
          if (this.form.judgeKinds.tool_called && !(this.form.toolCalledName || '').trim()) {
            this.formError = this.t('eval.toolCalledRequired', 'Tool name is required for tool_called');
            return;
          }
          if (this.form.judgeKinds.tool_not_called && !(this.form.toolNotCalledName || '').trim()) {
            this.formError = this.t('eval.toolNotCalledRequired', 'Tool name is required for tool_not_called');
            return;
          }
          this.saving = true;
          try {
            const body = {
              name: this.form.name.trim(),
              description: (this.form.description || '').trim(),
              dataset_id: this.form.dataset_id,
              pinned_dataset_version_id: this.form.pinned_dataset_version_id,
              use_latest_dataset_version: !!this.form.use_latest_dataset_version,
              target_kind: kind,
              target_agent_id: kind === 'agent' ? this.form.target_agent_id : '',
              target_llm_id: kind === 'llm' ? this.form.target_llm_id : '',
              target_overrides: (kind === 'agent' && this.form.target_override_llm_id) ? { llm_id: this.form.target_override_llm_id } : undefined,
              judge_llm_id: this.form.judge_llm_id || '',
              judges,
              thresholds: {
                pass_rate_min: Number(this.form.thresholds.pass_rate_min) || 0,
                adherence_min: Number(this.form.thresholds.adherence_min) || 4,
                regression_delta_pp: Number(this.form.thresholds.regression_delta_pp) || 5,
              },
              budgets: {
                concurrency: Math.min(10, Math.max(1, Number(this.form.budgets.concurrency) || 3)),
                max_cost_usd: Number(this.form.budgets.max_cost_usd) || 0,
                timeout_per_case_sec: Number(this.form.budgets.timeout_per_case_sec) || 120,
              },
              schedule_enabled: !!this.form.schedule_enabled,
              schedule_cron: this.form.schedule_enabled ? (this.form.schedule_cron || '7d') : '',
              notify: this.notifyPayload(),
            };
            const url = this.editing ? '/api/v1/eval/suites/' + this.editingId : '/api/v1/eval/suites';
            const res = await fetch(url, {
              method: this.editing ? 'PATCH' : 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.formOpen = false;
            this.detail = data;
            if (data.dataset_id) this.detailVersions = await this.loadVersionsFor(data.dataset_id);
            await this.load();
          } catch (e) {
            this.formError = String(e?.message || e);
          } finally {
            this.saving = false;
          }
        },

        async loadUsers() {
          try {
            const res = await fetch('/api/v1/users', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.users = Array.isArray(data) ? data : (data.items || []);
          } catch { this.users = []; }
        },

        async runSuite(row) {
          if (!row?.id) return;
          const targetUser = this.runAsUserId ? this.users.find((u) => u.id === this.runAsUserId) : null;
          const runAsSuffix = targetUser ? (' (' + this.t('eval.runAs', 'Run as') + ': ' + (targetUser.email || targetUser.name) + ')') : '';
          const ok = await window.gmConfirm({
            title: this.t('eval.runTitle', 'Run evaluation'),
            message: this.t('eval.runMsg', 'Start an eval run for suite “{name}”? Results appear under Eval runs.', { name: row.name }) + runAsSuffix,
            confirmText: this.t('eval.runEvaluation', 'Run evaluation'),
          });
          if (!ok) return;
          try {
            const opts = { method: 'POST', credentials: 'include' };
            if (this.runAsUserId) {
              opts.headers = { 'Content-Type': 'application/json' };
              opts.body = JSON.stringify({ run_as_user_id: this.runAsUserId });
            }
            const res = await fetch('/api/v1/eval/suites/' + row.id + '/run', opts);
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            window.location.href = '/admin/operate/eval?tab=runs&suite_id=' + encodeURIComponent(row.id)
              + '&run_id=' + encodeURIComponent(data.id || '');
          } catch (e) {
            await window.gmConfirm({ title: this.t('common.error', 'Error'), message: String(e?.message || e), confirmText: 'OK', infoOnly: true });
          }
        },

        openPromptImprove(row) {
          if (!row) return;
          this.improveTarget = row;
          this.improveError = '';
          this.improveJob = null;
          this.acceptHistory = [];
          this.improve = { max_cycles: 3, researcher_llm_id: '' };
          this.improveOpen = true;
          this.stopImprovePoll();
          this.loadAcceptHistory();
        },
        async loadAcceptHistory() {
          if (!this.improveTarget?.id) return;
          try {
            const res = await fetch('/api/v1/eval/prompt-accept-history?suite_id=' + encodeURIComponent(this.improveTarget.id) + '&limit=8', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.acceptHistory = data.items || [];
          } catch { this.acceptHistory = []; }
        },
        parseImproveCycles(job) {
          const raw = job?.cycles;
          if (!raw) return [];
          if (Array.isArray(raw)) return raw;
          try { return JSON.parse(raw) || []; } catch { return []; }
        },
        formatImproveJudgeHint(cycle) {
          const jm = cycle?.judge_summary;
          if (!jm || typeof jm !== 'object') return '';
          const keys = Object.keys(jm).filter((k) => k.includes('adherence') || k.includes('relevance')).slice(0, 2);
          if (!keys.length) return '';
          const parts = keys.map((k) => {
            const e = jm[k] || {};
            const pr = e.pass_rate != null ? (Number(e.pass_rate) * 100).toFixed(0) + '%' : '—';
            return k + ' ' + pr;
          });
          return ' · ' + parts.join(', ');
        },
        improveStatusClass(status) {
          switch (status) {
            case 'completed': return 'g2-badge--success';
            case 'running':
            case 'pending': return 'g2-badge--brand';
            case 'failed': return 'g2-badge--danger';
            case 'cancelled': return 'g2-badge--warn';
            default: return 'g2-badge--neutral';
          }
        },
        stopImprovePoll() {
          if (this.improvePollTimer) {
            clearInterval(this.improvePollTimer);
            this.improvePollTimer = null;
          }
        },
        async refreshImproveJob() {
          if (!this.improveJob?.id) return;
          try {
            const res = await fetch('/api/v1/eval/prompt-improve/' + this.improveJob.id, { credentials: 'include' });
            if (!res.ok) return;
            this.improveJob = await res.json();
            if (['completed', 'failed', 'cancelled'].includes(this.improveJob.status)) {
              this.stopImprovePoll();
            }
          } catch { /* ignore */ }
        },
        async startPromptImprove() {
          if (!this.improveTarget?.id) return;
          this.improveError = '';
          const cycles = Math.min(8, Math.max(1, Number(this.improve.max_cycles) || 3));
          const ok = await window.gmConfirm({
            title: this.t('eval.promptImproveTitle', 'Auto-improve prompt — {name}', { name: this.improveTarget.name }),
            message: this.t('eval.promptImproveConfirm', 'Start {n} improve cycles? The agent will not be modified; results are advisory.', { n: cycles }),
            confirmText: this.t('eval.startImprove', 'Start improve'),
          });
          if (!ok) return;
          this.improveStarting = true;
          try {
            const body = { max_cycles: cycles };
            if (this.improve.researcher_llm_id) body.researcher_llm_id = this.improve.researcher_llm_id;
            const res = await fetch('/api/v1/eval/suites/' + this.improveTarget.id + '/prompt-improve', {
              method: 'POST', credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.improveJob = data;
            this.stopImprovePoll();
            this.improvePollTimer = setInterval(() => this.refreshImproveJob(), 3000);
          } catch (e) {
            this.improveError = String(e?.message || e);
          } finally {
            this.improveStarting = false;
          }
        },
        async cancelPromptImprove() {
          if (!this.improveJob?.id) return;
          const ok = await window.gmConfirm({
            title: this.t('eval.cancelImprove', 'Cancel job'),
            message: this.t('eval.cancelImproveMsg', 'Cancel this prompt-improve job?'),
            confirmText: this.t('eval.cancelImprove', 'Cancel job'),
            danger: true,
          });
          if (!ok) return;
          try {
            const res = await fetch('/api/v1/eval/prompt-improve/' + this.improveJob.id + '/cancel', {
              method: 'POST', credentials: 'include',
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.improveJob = data;
            this.stopImprovePoll();
          } catch (e) {
            this.improveError = String(e?.message || e);
          }
        },
        canAcceptImprove() {
          if (!this.canManage) return false;
          const j = this.improveJob;
          if (!j?.id || j.accepted) return false;
          if (j.status === 'pending' || j.status === 'running') return false;
          return !!(j.best_prompt || '').trim();
        },
        async acceptPromptImprove(cycleIndex, force) {
          if (!this.improveJob?.id) return;
          const usingCycle = cycleIndex != null && cycleIndex !== '';
          if (!force) {
            const ok = await window.gmConfirm({
              title: this.t('eval.acceptBestPrompt', 'Accept best → update agent'),
              message: usingCycle
                ? this.t('eval.acceptCycleMsg', 'Apply cycle #{n} proposed prompt to the suite target agent (or LLM overrides)? This updates the live target.', { n: cycleIndex })
                : this.t('eval.acceptBestMsg', 'Apply best_prompt to the suite target agent (or LLM overrides)? This updates the live target.'),
              confirmText: this.t('eval.acceptBestPrompt', 'Accept best → update agent'),
              danger: true,
            });
            if (!ok) return;
          }
          try {
            const body = {};
            if (usingCycle) body.cycle_index = Number(cycleIndex);
            if (force) body.force = true;
            const res = await fetch('/api/v1/eval/prompt-improve/' + this.improveJob.id + '/accept', {
              method: 'POST', credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              if (!force && res.status === 409 && (data.code === 'eval_hard_gate' || /eval hard gate/i.test(data.error || ''))) {
                const forceOk = await window.gmConfirm({
                  title: this.t('eval.acceptForceTitle', 'Force accept (hard gate override)'),
                  message: (data.error || data.eval_warning?.message || '') +
                    (data.eval_warning ? '\n\n' + [
                      typeof data.eval_warning.pass_rate === 'number' ? ('pass_rate=' + Number(data.eval_warning.pass_rate).toFixed(3)) : '',
                      data.eval_warning.regression ? 'regression' : '',
                    ].filter(Boolean).join(' · ') : '') +
                    '\n\n' + this.t('eval.acceptForceMsg', 'Hard gate would block this Accept. Force apply the prompt anyway? This is audited.'),
                  confirmText: this.t('eval.acceptForce', 'Force accept'),
                  cancelText: this.t('common.cancel', 'Cancel'),
                  danger: true,
                });
                if (forceOk) {
                  await this.acceptPromptImprove(cycleIndex, true);
                }
                return;
              }
              throw new Error(data.error || ('HTTP ' + res.status));
            }
            this.improveJob = data.job || data;
            this.stopImprovePoll();
            await this.loadAcceptHistory();
            await window.gmConfirm({
              title: this.t('eval.promptAccepted', 'Accepted and applied to target'),
              message: data.hard_gate_override
                ? this.t('eval.promptAcceptedOverride', 'System prompt updated with hard-gate override (audited).')
                : this.t('eval.promptAcceptedMsg', 'System prompt updated on the target.'),
              confirmText: 'OK',
              infoOnly: true,
            });
          } catch (e) {
            this.improveError = String(e?.message || e);
          }
        },

        openSchedule(row) {
          this.schedTarget = row;
          this.sched = {
            enabled: !!row.schedule_enabled,
            schedule_cron: this.normalizeSchedule(row.schedule_cron),
          };
          this.schedError = '';
          this.schedOpen = true;
        },
        async saveSchedule() {
          this.schedError = '';
          this.saving = true;
          try {
            const res = await fetch('/api/v1/eval/suites/' + this.schedTarget.id + '/schedule', {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                enabled: !!this.sched.enabled,
                schedule_cron: this.sched.enabled ? (this.sched.schedule_cron || '7d') : '',
              }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
            this.schedOpen = false;
            if (this.detail?.id === data.id) this.detail = data;
            await this.load();
          } catch (e) {
            this.schedError = String(e?.message || e);
          } finally {
            this.saving = false;
          }
        },

        async deleteSuite(row) {
          const ok = await window.gmConfirm({
            title: this.t('eval.deleteSuiteTitle', 'Delete suite'),
            message: this.t('eval.deleteSuiteMsg', 'Delete suite “{name}”?', { name: row.name }),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          try {
            const res = await fetch('/api/v1/eval/suites/' + row.id, { method: 'DELETE', credentials: 'include' });
            if (!res.ok && res.status !== 204) {
              const body = await res.json().catch(() => ({}));
              throw new Error(body.error || ('HTTP ' + res.status));
            }
            if (this.detail?.id === row.id) this.detail = null;
            await this.load();
          } catch (e) {
            await window.gmConfirm({ title: this.t('common.error', 'Error'), message: String(e?.message || e), confirmText: 'OK', infoOnly: true });
          }
        },
      }));
    });
