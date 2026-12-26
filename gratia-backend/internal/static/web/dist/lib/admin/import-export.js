    document.addEventListener('alpine:init', () => {
      window.Alpine.data('g2ImportExport', () => ({
        tab: 'export',
        resourceTypes: [
          'agents', 'tools', 'tool_groups', 'llms', 'mcp_servers',
          'sandboxes', 'knowledge', 'datasources', 'data_retrievers',
          'data_products', 'glossary', 'oauth_clients', 'app_settings',
        ],
        include: [],
        secretsMode: 'omit',
        exportPassphrase: '',
        includeDependencies: true,
        mirrorDatasource: '',
        mirrorPrefix: '',
        exportBusy: false,
        exportError: '',
        exportJob: null,
        _pollTimer: null,

        dryRun: true,
        importStrategy: 'merge',
        importIfUnmodifiedSince: '',
        importFile: null,
        importFileName: '',
        importPassphrase: '',
        importSecretsMode: '',
        replacements: [],
        importBusy: false,
        importError: '',
        importResult: null,
        lastDryRunOk: false,

        exports: [],
        imports: [],
        historyLoading: false,
        historyError: '',
        remirrorBusy: '',

        schedules: [],
        schedulesLoading: false,
        schedulesError: '',
        schedBusy: false,
        schedName: '',
        schedPreset: '1h',
        schedSecretsMode: 'omit',
        schedEnabled: true,
        schedInclude: [],
        schedMirrorDatasource: '',
        schedMirrorPrefix: '',

        helpSec: null,
        helpCatalog: {
          overview: {
            titleKey: 'importExport.helpOverviewTitle', title: 'About Import / Export',
            intros: [{ key: 'importExport.helpOverviewIntro', fallback: 'Portable bundles of configuration (agents, tools, LLMs, knowledge, datasources, settings…). Export to back up or migrate, import to restore or replicate on another instance.' }],
            fields: [
              { labelKey: 'importExport.tabExport', label: 'Export', textKey: 'importExport.helpOverviewExport', fallback: 'Pick which definitions go into a .tar.gz bundle; secrets can be omitted or encrypted with a passphrase.' },
              { labelKey: 'importExport.tabImport', label: 'Import', textKey: 'importExport.helpOverviewImport', fallback: 'Upload a bundle and dry-run first: you see a plan (create / update / skip) before anything touches the live instance.' },
              { labelKey: 'importExport.tabHistory', label: 'History', textKey: 'importExport.helpOverviewHistory', fallback: 'Past exports and imports, with status and download / re-mirror actions.' },
              { labelKey: 'importExport.tabSchedules', label: 'Schedules', textKey: 'importExport.helpOverviewSchedules', fallback: 'Recurring exports on a fixed interval, with optional mirror to S3/MinIO.' },
            ],
            noteKey: 'importExport.helpOverviewNote', noteFallback: 'Exports and imports are asynchronous jobs — status is shown next to each action.',
          },
          export: {
            titleKey: 'importExport.helpExportTitle', title: 'Export — resource types',
            intros: [{ key: 'importExport.helpExportIntro', fallback: 'Choose which definitions to bundle. Presets fill a typical selection for you.' }],
            fields: [
              { labelKey: 'importExport.presetFull', label: 'Full defs', textKey: 'importExport.helpExportFull', fallback: 'Everything including app_settings.' },
              { labelKey: 'importExport.presetTools', label: 'Tools pack', textKey: 'importExport.helpExportTools', fallback: 'tools, tool_groups and mcp_servers only.' },
              { labelKey: 'importExport.presetBrand', label: 'Other brand', textKey: 'importExport.helpExportBrand', fallback: 'Everything except app_settings (white-label instances).' },
              { labelKey: 'importExport.includeDeps', label: 'Include dependencies', textKey: 'importExport.helpExportDeps', fallback: 'Also bundle linked resources (e.g. the knowledge collections an agent references).' },
            ],
          },
          exportOptions: {
            titleKey: 'importExport.helpExportOptionsTitle', title: 'Export options',
            intros: [{ key: 'importExport.helpExportOptionsIntro', fallback: 'Controls what the bundle contains besides the definitions.' }],
            fields: [
              { labelKey: 'importExport.secretsMode', label: 'Secrets mode', textKey: 'importExport.helpSecretsOmit', fallback: 'omit → secrets are dropped; safe to share. encrypted_payload → secrets stay inside, encrypted with your passphrase.' },
              { labelKey: 'importExport.passphrase', label: 'Passphrase', textKey: 'importExport.helpPassphraseLess', fallback: 'Only needed (and required) for encrypted_payload. Keep it safe — you need it to import.' },
              { labelKey: 'importExport.mirrorSection', label: 'Mirror (optional)', textKey: 'importExport.helpMirror', fallback: 'Copy the finished bundle to an S3/MinIO datasource automatically.' },
            ],
          },
          import: {
            titleKey: 'importExport.helpImportTitle', title: 'Import',
            intros: [{ key: 'importExport.helpImportIntro', fallback: 'Upload a bundle and review what would change before applying. Dry run is on by default.' }],
            fields: [
              { labelKey: 'importExport.bundleFile', label: 'Bundle file', textKey: 'importExport.helpBundleFile', fallback: 'A .tar.gz (or .enc) bundle produced by an export, pasted from another instance.' },
              { labelKey: 'importExport.dryRun', label: 'Dry run', textKey: 'importExport.helpDryRun', fallback: 'Analyse the bundle and show the plan without changing anything. Uncheck to apply directly.' },
              { labelKey: 'importExport.replacements', label: 'Replacements', textKey: 'importExport.helpReplacements', fallback: 'String replacements applied to the bundle content (e.g. rename an LLM ID before importing).' },
              { labelKey: 'importExport.applyImport', label: 'Apply import', textKey: 'importExport.helpApply', fallback: 'After a successful dry run, use this to create / update resources for real.' },
              { labelKey: 'importExport.importSecretsMode', label: 'Secrets mode', textKey: 'importExport.helpImportSecrets', fallback: 'auto detects from the bundle; omit / encrypted_payload override.' },
            ],
            noteKey: 'importExport.helpImportNote', noteFallback: 'Applying is destructive: it creates and updates live resources. Check the plan and the warnings first.',
          },
          history: {
            titleKey: 'importExport.helpHistoryTitle', title: 'History',
            intros: [{ key: 'importExport.helpHistoryIntro', fallback: 'Every export and import job, newest first.' }],
            fields: [
              { labelKey: 'common.status', label: 'Status', textKey: 'importExport.helpHistoryStatus', fallback: 'completed / failed / running / pending.' },
              { labelKey: 'importExport.mirrorStatus', label: 'Mirror', textKey: 'importExport.helpHistoryMirror', fallback: 'Whether the bundle was pushed to S3/MinIO (ok, failed, pending).' },
              { labelKey: 'importExport.download', label: 'Download', textKey: 'importExport.helpHistoryDownload', fallback: 'Fetch the completed bundle.' },
              { labelKey: 'importExport.remirror', label: 'Re-mirror', textKey: 'importExport.helpHistoryRemirror', fallback: 'Re-push an existing bundle to its datasource (e.g. after fixing credentials).' },
            ],
          },
          schedules: {
            titleKey: 'importExport.helpSchedulesTitle', title: 'Export schedules',
            intros: [{ key: 'importExport.helpSchedulesIntro', fallback: 'Recurring exports on a fixed cadence — handy for nightly backups of your configuration.' }],
            fields: [
              { labelKey: 'importExport.schedulePreset', label: 'Interval', textKey: 'importExport.helpSchedInterval', fallback: '15m, 1h, 6h or 24h.' },
              { labelKey: 'importExport.scheduleEnabled', label: 'Enabled', textKey: 'importExport.helpSchedEnabled', fallback: 'Turn the schedule on or off without deleting it.' },
              { labelKey: 'importExport.mirrorSection', label: 'Mirror (optional)', textKey: 'importExport.helpSchedMirror', fallback: 'Push each export to an S3/MinIO datasource, e.g. versioned backups.' },
              { labelKey: 'importExport.lastExportId', label: 'Last export', textKey: 'importExport.helpSchedLast', fallback: 'The most recent export job produced by this schedule (see History for details).' },
            ],
            noteKey: 'importExport.helpSchedulesNote', noteFallback: 'Schedules use the same secrets mode and mirror rules as one-off exports.',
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

        init() {
          const def = this.resourceTypes.filter((t) => t !== 'app_settings');
          this.include = [...def];
          this.schedInclude = [...def];
        },

        setTab(name) {
          this.tab = name;
          if (name === 'history') this.loadHistory();
          if (name === 'schedules') this.loadSchedules();
        },

        presetFull() {
          this.include = [...this.resourceTypes];
        },
        presetTools() {
          this.include = ['tools', 'tool_groups', 'mcp_servers'];
        },
        presetOtherBrand() {
          this.include = this.resourceTypes.filter((t) => t !== 'app_settings');
        },

        statusClass(s) {
          if (s === 'completed' || s === 'dry_run') return 'g2-badge--ok';
          if (s === 'failed') return 'g2-badge--danger';
          if (s === 'running' || s === 'pending') return 'g2-badge--warn';
          return 'g2-badge--neutral';
        },

        parseMirrorMeta(row) {
          if (!row) return null;
          let m = row.mirror_meta;
          if (!m) return null;
          if (typeof m === 'string') {
            try { m = JSON.parse(m); } catch (_e) { return null; }
          }
          if (!m || typeof m !== 'object') return null;
          if (!m.status && !(m.requested && m.requested.datasource_name)) return null;
          return m;
        },

        mirrorStatus(row) {
          const m = this.parseMirrorMeta(row);
          return (m && m.status) || '';
        },

        mirrorError(row) {
          const m = this.parseMirrorMeta(row);
          return (m && m.error) || '';
        },

        mirrorStatusClass(row) {
          const s = this.mirrorStatus(row);
          if (s === 'ok') return 'g2-badge--ok';
          if (s === 'failed') return 'g2-badge--danger';
          if (s === 'pending') return 'g2-badge--warn';
          return 'g2-badge--neutral';
        },

        shortId(id) {
          if (!id) return '—';
          return String(id).slice(0, 8);
        },

        fmtDate(d) {
          if (!d) return '—';
          const dt = new Date(d);
          return isNaN(dt) ? String(d) : dt.toLocaleString();
        },

        get plan() {
          const p = this.importResult && this.importResult.plan;
          if (!p) return {};
          if (typeof p === 'string') {
            try { return JSON.parse(p); } catch (_e) { return {}; }
          }
          return p;
        },

        get planSections() {
          const p = this.plan;
          return [
            { key: 'create', title: this.t('importExport.create', 'Create'), rows: p.create || [] },
            { key: 'update', title: this.t('importExport.update', 'Update'), rows: p.update || [] },
            { key: 'skip', title: this.t('importExport.skip', 'Skip'), rows: p.skip || [] },
          ];
        },

        get planWarnings() {
          return this.plan.warnings || [];
        },

        get planDetected() {
          return this.plan.detected_values || [];
        },

        get canApply() {
          return this.lastDryRunOk && !!this.importFile && this.importResult && this.importResult.dry_run;
        },

        addReplacement() {
          this.replacements.push({ from: '', to: '' });
        },
        removeReplacement(idx) {
          this.replacements.splice(idx, 1);
        },

        onFile(ev) {
          const f = ev.target.files && ev.target.files[0];
          this.importFile = f || null;
          this.importFileName = f ? f.name : '';
          this.lastDryRunOk = false;
          this.importResult = null;
        },

        async startExport() {
          this.exportError = '';
          this.exportJob = null;
          if (this._pollTimer) {
            clearInterval(this._pollTimer);
            this._pollTimer = null;
          }
          if (this.secretsMode === 'encrypted_payload' && !String(this.exportPassphrase || '').trim()) {
            this.exportError = this.t('importExport.passphraseRequired', 'Passphrase required for encrypted_payload.');
            return;
          }
          this.exportBusy = true;
          try {
            const body = {
              scope: {
                include: this.include,
                filters: {},
                include_dependencies: !!this.includeDependencies,
              },
              secrets_mode: this.secretsMode,
            };
            if (this.secretsMode === 'encrypted_payload') {
              body.passphrase = this.exportPassphrase;
            }
            const ds = String(this.mirrorDatasource || '').trim();
            if (ds) {
              body.destinations = {
                mirror: {
                  datasource_name: ds,
                  prefix: String(this.mirrorPrefix || '').trim(),
                },
              };
            }
            const res = await fetch('/api/v1/admin/config-exports', {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            this.exportJob = data;
            if (data.status === 'completed' || data.status === 'failed') {
              return;
            }
            this.pollExport(data.id);
          } catch (e) {
            this.exportError = e.message || String(e);
          } finally {
            this.exportBusy = false;
          }
        },

        pollExport(id) {
          let tries = 0;
          this._pollTimer = setInterval(async () => {
            tries += 1;
            try {
              const res = await fetch('/api/v1/admin/config-exports/' + id, { credentials: 'include' });
              if (!res.ok) return;
              const data = await res.json();
              this.exportJob = data;
              if (data.status === 'completed' || data.status === 'failed' || tries > 60) {
                clearInterval(this._pollTimer);
                this._pollTimer = null;
              }
            } catch (_e) { /* keep polling */ }
          }, 1500);
        },

        async downloadExport(id) {
          try {
            const res = await fetch('/api/v1/admin/config-exports/' + id + '/download', {
              credentials: 'include',
            });
            if (!res.ok) {
              const data = await res.json().catch(() => ({}));
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            const blob = await res.blob();
            const cd = res.headers.get('Content-Disposition') || '';
            let name = 'gratia-export.tar.gz';
            const m = /filename="?([^";]+)"?/i.exec(cd);
            if (m) name = m[1];
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = name;
            document.body.appendChild(a);
            a.click();
            a.remove();
            URL.revokeObjectURL(url);
          } catch (e) {
            this.exportError = e.message || String(e);
            this.historyError = e.message || String(e);
          }
        },

        async remirrorExport(row) {
          if (!row || !row.id) return;
          this.historyError = '';
          this.remirrorBusy = row.id;
          try {
            const body = {};
            const meta = this.parseMirrorMeta(row);
            if (meta && meta.requested) {
              if (meta.requested.datasource_name) body.datasource_name = meta.requested.datasource_name;
              if (meta.requested.prefix) body.prefix = meta.requested.prefix;
            }
            const res = await fetch('/api/v1/admin/config-exports/' + row.id + '/remirror', {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            const idx = this.exports.findIndex((e) => e.id === row.id);
            if (idx >= 0) this.exports[idx] = data;
          } catch (e) {
            this.historyError = e.message || String(e);
          } finally {
            this.remirrorBusy = '';
          }
        },

        async runImport(forceDryRun) {
          this.importError = '';
          if (!this.importFile) {
            this.importError = this.t('importExport.fileRequired', 'Select a bundle file.');
            return;
          }
          let useDry;
          if (forceDryRun === true) useDry = true;
          else if (forceDryRun === false) useDry = false;
          else useDry = !!this.dryRun;

          if (!useDry && forceDryRun !== false) {
            const ok = await window.gmConfirm({
              title: this.t('importExport.applyTitle', 'Apply import'),
              message: this.t(
                'importExport.applyConfirm',
                'Apply this import to the live instance? This will create and update resources.'
              ),
              danger: true,
              confirmText: this.t('importExport.applyImport', 'Apply import'),
            });
            if (!ok) return;
          }

          this.importBusy = true;
          if (useDry) this.lastDryRunOk = false;
          try {
            const fd = new FormData();
            fd.append('file', this.importFile);
            fd.append('dry_run', useDry ? 'true' : 'false');
            fd.append('strategy', this.importStrategy || 'merge');
            if (this.importPassphrase) fd.append('passphrase', this.importPassphrase);
            if (this.importSecretsMode) fd.append('secrets_mode', this.importSecretsMode);
            const reps = this.replacements
              .filter((r) => String(r.from || '').trim())
              .map((r) => ({ from: r.from, to: r.to || '' }));
            fd.append('replacements', JSON.stringify(reps));
            const headers = {};
            if (String(this.importIfUnmodifiedSince || '').trim()) {
              headers['If-Unmodified-Since'] = String(this.importIfUnmodifiedSince).trim();
            }
            const res = await fetch('/api/v1/admin/config-imports', {
              method: 'POST',
              credentials: 'include',
              headers,
              body: fd,
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              const msg = data.error_message || data.error || data.message || ('HTTP ' + res.status);
              throw new Error(msg);
            }
            // 409/412 still return the import row body with error_message
            if (res.status === 409 || res.status === 412) {
              this.importResult = data;
              throw new Error(data.error_message || ('HTTP ' + res.status));
            }
            this.importResult = data;
            if (useDry && data.status === 'dry_run') {
              this.lastDryRunOk = true;
            }
            if (!useDry) this.lastDryRunOk = false;
          } catch (e) {
            this.importError = e.message || String(e);
          } finally {
            this.importBusy = false;
          }
        },

        async applyImport() {
          const ok = await window.gmConfirm({
            title: this.t('importExport.applyTitle', 'Apply import'),
            message: this.t(
              'importExport.applyConfirm',
              'Apply this import to the live instance? This will create and update resources.'
            ),
            danger: true,
            confirmText: this.t('importExport.applyImport', 'Apply import'),
          });
          if (!ok) return;
          await this.runImport(false);
        },

        async loadHistory() {
          this.historyLoading = true;
          this.historyError = '';
          try {
            const [exRes, imRes] = await Promise.all([
              fetch('/api/v1/admin/config-exports?limit=50', { credentials: 'include' }),
              fetch('/api/v1/admin/config-imports?limit=50', { credentials: 'include' }),
            ]);
            if (!exRes.ok || !imRes.ok) {
              throw new Error('Failed to load history');
            }
            const ex = await exRes.json();
            const im = await imRes.json();
            this.exports = ex.exports || [];
            this.imports = im.imports || [];
          } catch (e) {
            this.historyError = e.message || String(e);
            this.exports = [];
            this.imports = [];
          } finally {
            this.historyLoading = false;
          }
        },

        async loadSchedules() {
          this.schedulesLoading = true;
          this.schedulesError = '';
          try {
            const res = await fetch('/api/v1/admin/config-export-schedules?limit=50', {
              credentials: 'include',
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            this.schedules = data.schedules || [];
          } catch (e) {
            this.schedulesError = e.message || String(e);
            this.schedules = [];
          } finally {
            this.schedulesLoading = false;
          }
        },

        async createSchedule() {
          this.schedulesError = '';
          const name = String(this.schedName || '').trim();
          if (!name) {
            this.schedulesError = this.t('importExport.scheduleName', 'Name') + ' required';
            return;
          }
          if (!this.schedInclude.length) {
            this.schedulesError = this.t('importExport.resourceTypes', 'Resource types') + ' required';
            return;
          }
          this.schedBusy = true;
          try {
            const body = {
              name,
              enabled: !!this.schedEnabled,
              schedule_preset: this.schedPreset,
              secrets_mode: this.schedSecretsMode,
              scope: {
                include: this.schedInclude,
                filters: {},
                include_dependencies: true,
              },
            };
            const ds = String(this.schedMirrorDatasource || '').trim();
            if (ds) {
              body.mirror = {
                datasource_name: ds,
                prefix: String(this.schedMirrorPrefix || '').trim(),
              };
            }
            const res = await fetch('/api/v1/admin/config-export-schedules', {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            this.schedName = '';
            this.schedMirrorDatasource = '';
            this.schedMirrorPrefix = '';
            await this.loadSchedules();
          } catch (e) {
            this.schedulesError = e.message || String(e);
          } finally {
            this.schedBusy = false;
          }
        },

        async deleteSchedule(row) {
          if (!row || !row.id) return;
          const ok = await window.gmConfirm({
            title: this.t('importExport.deleteSchedule', 'Delete schedule'),
            message: this.t(
              'importExport.deleteScheduleConfirm',
              'Delete this export schedule?'
            ),
            danger: true,
            confirmText: this.t('common.delete', 'Delete'),
          });
          if (!ok) return;
          this.schedulesError = '';
          try {
            const res = await fetch('/api/v1/admin/config-export-schedules/' + row.id, {
              method: 'DELETE',
              credentials: 'include',
            });
            if (!res.ok && res.status !== 204) {
              const data = await res.json().catch(() => ({}));
              throw new Error(data.error || data.message || ('HTTP ' + res.status));
            }
            await this.loadSchedules();
          } catch (e) {
            this.schedulesError = e.message || String(e);
          }
        },
      }));
    });
