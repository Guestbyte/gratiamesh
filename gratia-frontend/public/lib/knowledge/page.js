    let currentKnowledgeId = null;
    let currentKnowledge = null;
    let knowledgeCache = [];
    let docPollTimer = null;
    let lastLoadedDocs = [];
    const DOC_PAGE_SIZE = 10;
    let docListPage = 0;
    let ingestFormats = null;

    const DEFAULT_INGEST_FORMATS = {
      s3_sync: ['.txt', '.md', '.markdown', '.pdf', '.json', '.html', '.htm', '.docx', '.pptx', '.xlsx', '.png', '.jpg', '.jpeg', '.webp', '.gif'],
      file_upload: ['.txt', '.md', '.markdown', '.pdf', '.docx', '.doc', '.pptx', '.xlsx', '.html', '.htm', '.json', '.png', '.jpg', '.jpeg', '.webp', '.gif'],
      s3_note:
        'Only objects with these extensions are listed and ingested from S3 prefixes. Other files (e.g. .ipynb, images, archives) are ignored.',
      files_note: 'Plain text and Markdown are read directly; other types are extracted with Apache Tika.',
    };

    function formatSyncSchedule(v) {
      const labels = {
        '2m': 'Every 2 minutes',
        '15m': 'Every 15 minutes',
        '1h': 'Every hour',
        '6h': 'Every 6 hours',
        '24h': 'Every 24 hours',
      };
      const s = pgField(v);
      return labels[s] || s || 'manual';
    }

    const SYNC_SCHEDULE_PRESETS = [
      { value: '', label: 'Manual only', secs: 0 },
      { value: '2m', label: 'Every 2 minutes', secs: 120 },
      { value: '15m', label: 'Every 15 minutes', secs: 900 },
      { value: '1h', label: 'Every hour', secs: 3600 },
      { value: '6h', label: 'Every 6 hours', secs: 21600 },
      { value: '24h', label: 'Every 24 hours', secs: 86400 },
    ];

    function schedulePresetSecs(v) {
      const s = pgField(v);
      const preset = SYNC_SCHEDULE_PRESETS.find((p) => p.value === s);
      return preset ? preset.secs : 0;
    }

    function knowledgeIndexStartedMs(k) {
      if (!k) return 0;
      const started = k.indexStartedAt ?? k.index_started_at;
      if (!started) return 0;
      if (typeof started === 'object' && started.Valid === false) return 0;
      if (typeof started === 'string') return Date.parse(started) || 0;
      if (started.Time != null) return Date.parse(started.Time) || 0;
      return 0;
    }

    function knowledgeIndexActive(k) {
      const ms = knowledgeIndexStartedMs(k);
      if (!ms) return false;
      return Date.now() - ms < 6 * 3600 * 1000;
    }

    /** Optimistic UI while a sync HTTP reindex runs (server holds index lock). */
    function markKnowledgeProcessingOptimistic(owner) {
      if (!currentKnowledge) return;
      const now = new Date().toISOString();
      const lockOwner = owner || 'reindex';
      currentKnowledge = {
        ...currentKnowledge,
        status: 'processing',
        index_started_at: now,
        indexStartedAt: now,
        index_lock_owner: lockOwner,
        indexLockOwner: lockOwner,
      };
      updateDetailStatusBadge(currentKnowledge);
      syncKnowledgeCardFromDetail(currentKnowledge);
      const st = currentKnowledge.sourceType || currentKnowledge.source_type || 'files';
      renderDetailS3Meta(currentKnowledge);
      renderDetailDriveMeta(currentKnowledge);
      renderDetailGitMeta(currentKnowledge);
      renderDetailWebMeta(currentKnowledge);
    }

    function applyCreateScheduleMin(lastSecs) {
      const sel = document.getElementById('create-s3-schedule');
      if (!sel) return;
      SYNC_SCHEDULE_PRESETS.forEach((p) => {
        const opt = sel.querySelector(`option[value="${CSS.escape(p.value)}"]`);
        if (!opt) return;
        opt.disabled = p.secs > 0 && lastSecs > 0 && p.secs < lastSecs;
      });
    }

    function renderDetailS3Meta(k) {
      const metaEl = document.getElementById('detail-s3-meta');
      const progEl = document.getElementById('detail-sync-progress');
      const syncBtn = document.querySelector('#detail-s3-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 's3') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const mode = pgField(k.s3ConnectionMode || k.s3_connection_mode) || 'platform';
      parts.push('Connection: ' + mode);
      const prefix = pgField(k.s3Prefix || k.s3_prefix);
      if (prefix) parts.push('Prefix: ' + prefix);
      const bucket = pgField(k.s3Bucket || k.s3_bucket);
      if (bucket) parts.push('Bucket: ' + bucket);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const lastIdxSecs = Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0;
      const lastIdxAt = pgTime(k.lastIndexCompletedAt || k.last_index_completed_at);
      if (lastIdxSecs > 0) {
        let line = 'Last full index: ' + formatDurationSecs(lastIdxSecs);
        if (lastIdxAt) line += ' (' + lastIdxAt + ')';
        parts.push(line);
      }
      const schedSecs = schedulePresetSecs(sched);
      if (schedSecs > 0 && lastIdxSecs > 0 && schedSecs < lastIdxSecs) {
        parts.push(
          'Note: schedule is shorter than last index; next sync waits at least ' +
            formatDurationSecs(lastIdxSecs)
        );
      }
      const last = pgTime(k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last sync: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');

      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) {
          const owner = pgField(k.indexLockOwner || k.index_lock_owner) || 'index';
          const since = pgTime(k.indexStartedAt || k.index_started_at);
          progEl.textContent = since
            ? `Indexing in progress (${owner}, since ${since})…`
            : 'Indexing in progress…';
        } else if (!progEl.textContent?.includes('Sync in progress')) {
          progEl.textContent = '';
        }
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    let s3ProbeOk = false;
    let s3ProbeFingerprint = '';
    let driveProbeOk = false;
    let m365ProbeOk = false;
    let m365ProbeFingerprint = '';
    let driveProbeFingerprint = '';
    let gitProbeOk = false;
    let gitProbeFingerprint = '';
    let webProbeOk = false;
    let webProbeFingerprint = '';

    const DRIVE_SA_KEYS = [
      'auth_provider_x509_cert_url',
      'auth_uri',
      'client_email',
      'client_id',
      'client_x509_cert_url',
      'private_key',
      'private_key_id',
      'project_id',
      'token_uri',
      'type',
      'universe_domain',
    ];
    const DRIVE_SA_STANDARD_DEFAULTS = {
      auth_provider_x509_cert_url: 'https://www.googleapis.com/oauth2/v1/certs',
      auth_uri: 'https://accounts.google.com/o/oauth2/auth',
      token_uri: 'https://oauth2.googleapis.com/token',
      type: 'service_account',
      universe_domain: 'googleapis.com',
    };

    function updateCreateSubmitState() {
      const btn = document.getElementById('create-submit-btn');
      if (!btn) return;
      const src = document.getElementById('create-source')?.value || '';
      const name = document.getElementById('create-name')?.value?.trim() || '';
      const emb = document.getElementById('create-embedding-llm')?.value?.trim() || '';
      let ok = !!src && !!name && (src === 'graph' || !!emb);
      if (src === 's3') ok = ok && s3ProbeOk;
      if (src === 'drive') ok = ok && driveProbeOk;
      if (src === 'microsoft365') ok = ok && m365ProbeOk;
      if (src === 'git') ok = ok && gitProbeOk;
      if (src === 'web') ok = ok && webProbeOk;
      if (src === 'rss') ok = ok && rssProbeOk;
      btn.disabled = !ok;
    }

    function invalidateS3Probe() {
      s3ProbeOk = false;
      s3ProbeFingerprint = '';
      const st = document.getElementById('create-s3-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-s3-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    function buildS3ProbePayload() {
      const mode = document.getElementById('create-s3-mode')?.value || 'platform';
      const payload = { s3_connection_mode: mode };
      if (mode === 'platform') {
        payload.s3_bucket = document.getElementById('create-s3-bucket')?.value?.trim() || '';
        payload.s3_prefix = document.getElementById('create-s3-prefix')?.value?.trim() || '';
      } else if (mode === 'external_datasource') {
        payload.datasource_id = document.getElementById('create-s3-datasource-id')?.value || '';
        payload.s3_prefix = document.getElementById('create-s3-prefix-ds')?.value?.trim() || '';
      } else {
        payload.s3_inline_config = {
          aws_access_key_id: document.getElementById('create-s3-ak')?.value?.trim() || '',
          aws_secret_access_key: document.getElementById('create-s3-sk')?.value || '',
          aws_region: document.getElementById('create-s3-region')?.value?.trim() || 'us-east-1',
          endpoint_url: document.getElementById('create-s3-endpoint')?.value?.trim() || '',
          bucket_name: document.getElementById('create-s3-bucket-ext')?.value?.trim() || '',
          path_prefix: document.getElementById('create-s3-prefix-ext')?.value?.trim() || '',
        };
        payload.s3_prefix = payload.s3_inline_config.path_prefix;
      }
      return payload;
    }

    function onCreateSourceChange() {
      const st = document.getElementById('create-source').value;
      document.getElementById('create-s3-fields').classList.toggle('hidden', st !== 's3');
      document.getElementById('create-drive-fields').classList.toggle('hidden', st !== 'drive');
      document.getElementById('create-microsoft365-fields')?.classList.toggle('hidden', st !== 'microsoft365');
      document.getElementById('create-git-fields').classList.toggle('hidden', st !== 'git');
      document.getElementById('create-web-fields').classList.toggle('hidden', st !== 'web');
      document.getElementById('create-rss-fields').classList.toggle('hidden', st !== 'rss');
      document.getElementById('create-graph-fields')?.classList.toggle('hidden', st !== 'graph');
      document.getElementById('create-embedding-wrap')?.classList.toggle('hidden', st === 'graph');
      const embSel = document.getElementById('create-embedding-llm');
      if (embSel) embSel.required = st !== 'graph';
      updateCreateFormatHint();
      invalidateS3Probe();
      invalidateDriveProbe();
      invalidateM365Probe();
      invalidateGitProbe();
      invalidateWebProbe();
      invalidateRSSProbe();
      if (st === 'drive') applyDriveStdDefaultsOnly();
      if (st === 'microsoft365') loadM365Datasources();
      if (st === 'git') onGitModeChange();
      updateCreateSubmitState();
    }

    function applyDriveStdDefaultsOnly() {
      for (const [k, v] of Object.entries(DRIVE_SA_STANDARD_DEFAULTS)) {
        const el = document.querySelector(`[data-drive-sa-key="${k}"]`);
        if (el && !el.value) el.value = v;
      }
    }

    function collectDriveServiceAccount() {
      const sa = {};
      for (const k of DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-drive-sa-key="${k}"]`);
        sa[k] = el ? String(el.value || '').trim() : '';
      }
      return sa;
    }

    function onDriveModeChange() {
      const mode = document.getElementById('create-drive-mode')?.value || 'external_inline';
      document.getElementById('create-drive-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('create-drive-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');
      invalidateDriveProbe();
    }

    function invalidateDriveProbe() {
      driveProbeOk = false;
      driveProbeFingerprint = '';
      const st = document.getElementById('create-drive-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-drive-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    function buildDriveProbePayload() {
      const mode = document.getElementById('create-drive-mode')?.value || 'external_inline';
      const payload = {
        drive_connection_mode: mode,
        drive_folder_id: document.getElementById('create-drive-folder')?.value?.trim() || '',
      };
      if (mode === 'external_datasource') {
        payload.datasource_id = document.getElementById('create-drive-datasource-id')?.value || '';
      } else {
        payload.drive_inline_config = { service_account_json: collectDriveServiceAccount() };
      }
      return payload;
    }

    async function loadDriveDatasources() {
      const sel = document.getElementById('create-drive-datasource-id');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return;
        const rows = await res.json();
        const drive = (rows || []).filter((d) => d.kind === 'drive');
        sel.innerHTML =
          '<option value="">Select datasource…</option>' +
          drive.map((d) => `<option value="${d.id}">${escapeHtml(d.name)}</option>`).join('');
      } catch (_e) {}
    }

    async function probeDriveConnection() {
      const payload = buildDriveProbePayload();
      const fp = JSON.stringify(payload);
      const st = document.getElementById('create-drive-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/drive-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          driveProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        driveProbeOk = true;
        driveProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-drive-preview');
        const ul = document.getElementById('create-drive-preview-names');
        if (prev && ul && data.sample) {
          ul.innerHTML = (data.sample.file_names || [])
            .map((n) => `<li>${escapeHtml(n)}</li>`)
            .join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more files</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        driveProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    function onM365ModeChange() {
      const mode = document.getElementById('create-m365-mode')?.value || 'external_inline';
      document.getElementById('create-m365-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('create-m365-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');
      invalidateM365Probe();
    }

    function invalidateM365Probe() {
      m365ProbeOk = false;
      m365ProbeFingerprint = '';
      const st = document.getElementById('create-m365-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-m365-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    function buildM365ProbePayload() {
      const mode = document.getElementById('create-m365-mode')?.value || 'external_inline';
      const payload = {
        microsoft365_connection_mode: mode,
        microsoft365_folder_path: document.getElementById('create-m365-folder')?.value?.trim() || '',
        microsoft365_file_pattern: document.getElementById('create-m365-pattern')?.value?.trim() || '*',
        microsoft365_recursive: !!document.getElementById('create-m365-recursive')?.checked,
      };
      if (mode === 'external_datasource') {
        payload.datasource_id = document.getElementById('create-m365-datasource-id')?.value || '';
      } else {
        payload.microsoft365_inline_config = {
          tenant_id: document.getElementById('create-m365-tenant')?.value?.trim() || '',
          client_id: document.getElementById('create-m365-client-id')?.value?.trim() || '',
          client_secret: document.getElementById('create-m365-client-secret')?.value || '',
          site_hostname: document.getElementById('create-m365-site-host')?.value?.trim() || '',
          site_path: document.getElementById('create-m365-site-path')?.value?.trim() || '/',
        };
      }
      return payload;
    }

    async function loadM365Datasources() {
      const sel = document.getElementById('create-m365-datasource-id');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return;
        const rows = await res.json();
        const items = (rows || []).filter((d) => d.kind === 'microsoft365');
        sel.innerHTML =
          '<option value="">Select datasource…</option>' +
          items.map((d) => `<option value="${d.id}">${escapeHtml(d.name)}</option>`).join('');
      } catch (_e) {}
    }

    async function probeM365Connection() {
      const payload = buildM365ProbePayload();
      const fp = JSON.stringify(payload);
      const st = document.getElementById('create-m365-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/microsoft365-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          m365ProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        m365ProbeOk = true;
        m365ProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-m365-preview');
        const ul = document.getElementById('create-m365-preview-names');
        if (prev && ul && data.sample) {
          ul.innerHTML = (data.sample.file_names || [])
            .map((n) => `<li>${escapeHtml(n)}</li>`)
            .join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more files</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        m365ProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    function onGitModeChange() {
      const mode = document.getElementById('create-git-mode')?.value || 'external_inline';
      document.getElementById('create-git-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('create-git-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');
      invalidateGitProbe();
    }

    function invalidateGitProbe() {
      gitProbeOk = false;
      gitProbeFingerprint = '';
      const st = document.getElementById('create-git-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-git-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    function buildGitProbePayload() {
      const mode = document.getElementById('create-git-mode')?.value || 'external_inline';
      const payload = {
        git_connection_mode: mode,
        git_path_prefix: document.getElementById('create-git-path-prefix')?.value?.trim() || '',
        git_branch: document.getElementById('create-git-branch')?.value?.trim() || '',
      };
      if (mode === 'external_datasource') {
        payload.datasource_id = document.getElementById('create-git-datasource-id')?.value || '';
      } else {
        payload.git_inline_config = {
          repo_url: document.getElementById('create-git-repo-url')?.value?.trim() || '',
          user_name: document.getElementById('create-git-user-name')?.value?.trim() || '',
          user_pat: document.getElementById('create-git-user-pat')?.value || '',
        };
      }
      return payload;
    }

    async function loadGitDatasources() {
      const sel = document.getElementById('create-git-datasource-id');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return;
        const rows = await res.json();
        const git = (rows || []).filter((d) => d.kind === 'git');
        sel.innerHTML =
          '<option value="">Select datasource…</option>' +
          git.map((d) => `<option value="${d.id}">${escapeHtml(d.name)}</option>`).join('');
      } catch (_e) {}
    }

    async function probeGitConnection() {
      const payload = buildGitProbePayload();
      const fp = JSON.stringify(payload);
      const st = document.getElementById('create-git-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/git-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          gitProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        gitProbeOk = true;
        gitProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-git-preview');
        const ul = document.getElementById('create-git-preview-names');
        if (prev && ul && data.sample) {
          ul.innerHTML = (data.sample.file_names || [])
            .map((n) => `<li>${escapeHtml(n)}</li>`)
            .join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more files</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        gitProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    function buildWebProbePayload() {
      const seedsRaw = document.getElementById('create-web-seeds')?.value || '';
      const seed_urls = seedsRaw
        .split(/\n/)
        .map((s) => s.trim())
        .filter(Boolean);
      const domainsRaw = document.getElementById('create-web-domains')?.value?.trim() || '';
      const allowed_domains = domainsRaw
        ? domainsRaw.split(',').map((s) => s.trim()).filter(Boolean)
        : [];
      const maxDepth = parseInt(document.getElementById('create-web-max-depth')?.value || '2', 10);
      const maxPages = parseInt(document.getElementById('create-web-max-pages')?.value || '500', 10);
      const cfg = {
        seed_urls,
        sitemap_url: document.getElementById('create-web-sitemap')?.value?.trim() || '',
        max_depth: Number.isFinite(maxDepth) ? maxDepth : 2,
        max_pages: Number.isFinite(maxPages) ? maxPages : 500,
      };
      if (allowed_domains.length) cfg.allowed_domains = allowed_domains;
      return { web_inline_config: cfg };
    }

    function invalidateWebProbe() {
      webProbeOk = false;
      webProbeFingerprint = '';
      const st = document.getElementById('create-web-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-web-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    async function probeWebConnection() {
      const payload = buildWebProbePayload();
      const fp = JSON.stringify(payload);
      const st = document.getElementById('create-web-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/web-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          webProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        webProbeOk = true;
        webProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-web-preview');
        const ul = document.getElementById('create-web-preview-urls');
        if (prev && ul && data.sample) {
          const items = data.sample.sample_urls || [];
          ul.innerHTML = items.map((u) => `<li>${escapeHtml(u)}</li>`).join('');
          if (data.sample.title) {
            ul.innerHTML = `<li class="text-[var(--text)]">${escapeHtml(data.sample.title)}</li>` + ul.innerHTML;
          }
          prev.classList.remove('hidden');
        }
      } catch (e) {
        webProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    let rssProbeOk = false;
    let rssProbeFingerprint = '';

    function invalidateRSSProbe() {
      rssProbeOk = false;
      rssProbeFingerprint = '';
      const st = document.getElementById('create-rss-probe-status');
      if (st) st.textContent = '';
      document.getElementById('create-rss-preview')?.classList.add('hidden');
      updateCreateSubmitState();
    }

    async function probeRSSConnection() {
      const feedURL = document.getElementById('create-rss-feed-url')?.value?.trim() || '';
      const fp = feedURL;
      const st = document.getElementById('create-rss-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/rss-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ feed_url: feedURL }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          rssProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Feed failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        rssProbeOk = true;
        rssProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Feed valid';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-rss-preview');
        const ul = document.getElementById('create-rss-preview-entries');
        if (prev && ul && data.sample) {
          const items = data.sample.entries || [];
          ul.innerHTML = items.map((e) => `<li>${escapeHtml(e.title || e.link || '—')}</li>`).join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more entries</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        rssProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    async function syncRSS() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Sync RSS feed',
        message: 'Fetch new entries from the RSS feed and reindex?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-rss`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        if (data.requeued) {
          window.sofiaToast?.('RSS sync queued in background', 'success');
          markKnowledgeProcessingOptimistic('sync');
          const prog = document.getElementById('detail-rss-sync-progress');
          if (prog) prog.textContent = 'Sync in progress…';
        } else {
          window.sofiaToast?.(
            `Imported ${data.imported || 0}, skipped ${data.skipped || 0}, enqueued ${data.enqueued || 0}`,
            'success'
          );
        }
        await loadDocuments(currentKnowledgeId);
        loadKnowledge();
        await openDetail(currentKnowledgeId);
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Sync failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Sync failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    function renderDetailRSSMeta(k) {
      const metaEl = document.getElementById('detail-rss-meta');
      const progEl = document.getElementById('detail-rss-sync-progress');
      const syncBtn = document.querySelector('#detail-rss-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'rss') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const feedURL = k.rssFeedUrl || k.rss_feed_url;
      if (feedURL) parts.push('Feed: ' + feedURL);
      const entryCount = k.rssEntryCount ?? k.rss_entry_count;
      if (entryCount != null) parts.push('Entries indexed: ' + entryCount);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const last = pgTime(k.rssLastFeedAt || k.rss_last_feed_at || k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last sync: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');
      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) progEl.textContent = 'Sync in progress…';
        else if (!progEl.textContent?.includes('Sync in progress')) progEl.textContent = '';
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    function formatExtList(exts) {
      return (exts || []).map((e) => (e.startsWith('.') ? e : '.' + e)).join(', ');
    }

    function renderFormatHint(prefix, sourceType) {
      const formats = ingestFormats || DEFAULT_INGEST_FORMATS;
      const boxId = prefix === 'edit-drive' ? 'edit-drive-format-hint' : `${prefix}-format-hint`;
      const extsId = prefix === 'edit-drive' ? 'edit-drive-format-exts' : `${prefix}-format-exts`;
      const noteId = prefix === 'edit-drive' ? 'edit-drive-format-note' : `${prefix}-format-note`;
      const box = document.getElementById(boxId);
      const extsEl = document.getElementById(extsId);
      const noteEl = document.getElementById(noteId);
      if (!box || !extsEl || !noteEl) return;
      const isS3 = sourceType === 's3';
      const isDrive = sourceType === 'drive';
      const isGit = sourceType === 'git';
      const isWeb = sourceType === 'web';
      const isRSS = sourceType === 'rss';
      box.classList.remove('hidden');
      extsEl.textContent = formatExtList(isS3 || isDrive || isGit || isWeb || isRSS ? formats.s3_sync : formats.file_upload);
      noteEl.textContent = isS3
        ? formats.s3_note || ''
        : isDrive
          ? formats.drive_note || formats.s3_note || ''
          : isGit
            ? formats.s3_note || 'Git sync uses the same file extensions as S3.'
            : isWeb
              ? 'Web crawl stores HTML pages and extracts text via Tika (same pipeline as other sources).'
              : isRSS
                ? 'RSS feed entries are fetched as HTML and extracted via Tika (same pipeline as other sources).'
                : formats.files_note || '';
      if (prefix === 'detail' && !isS3) {
        const input = document.getElementById('detail-file');
        if (input) input.accept = (formats.file_upload || []).join(',');
      }
    }

    function updateCreateFormatHint() {
      const st = document.getElementById('create-source')?.value || '';
      const box = document.getElementById('create-format-hint');
      if (!st) {
        box?.classList.add('hidden');
        return;
      }
      renderFormatHint('create', st);
    }

    async function loadIngestFormats() {
      try {
        const res = await fetch('/api/v1/knowledge/ingest-formats', { credentials: 'include' });
        if (res.ok) ingestFormats = await res.json();
      } catch (_e) {
        /* fallback below */
      }
      if (!ingestFormats) ingestFormats = DEFAULT_INGEST_FORMATS;
      updateCreateFormatHint();
    }

    function onS3ModeChange() {
      const mode = document.getElementById('create-s3-mode')?.value || 'platform';
      document.getElementById('create-s3-platform')?.classList.toggle('hidden', mode !== 'platform');
      document.getElementById('create-s3-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('create-s3-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');
      invalidateS3Probe();
    }

    async function loadS3Datasources() {
      const sel = document.getElementById('create-s3-datasource-id');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return;
        const rows = await res.json();
        const s3 = (rows || []).filter((d) => d.kind === 's3' || d.kind === 'minio');
        sel.innerHTML =
          '<option value="">Select datasource…</option>' +
          s3.map((d) => `<option value="${d.id}">${escapeHtml(d.name)}</option>`).join('');
      } catch (_e) {}
    }

    async function probeS3Connection() {
      const payload = buildS3ProbePayload();
      const fp = JSON.stringify(payload);
      const st = document.getElementById('create-s3-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/s3-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          s3ProbeOk = false;
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          updateCreateSubmitState();
          return;
        }
        s3ProbeOk = true;
        s3ProbeFingerprint = fp;
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('create-s3-preview');
        const ul = document.getElementById('create-s3-preview-keys');
        if (prev && ul && data.sample) {
          ul.innerHTML = (data.sample.object_keys || [])
            .map((k) => `<li>${escapeHtml(k)}</li>`)
            .join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more objects</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        s3ProbeOk = false;
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
      updateCreateSubmitState();
    }

    async function loadEmbeddingLLMs() {
      const sel = document.getElementById('create-embedding-llm');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/llm?type=embeddings', { credentials: 'include' });
        if (!res.ok) throw new Error('fetch failed');
        const llms = await res.json();
        const enabled = (llms || []).filter((l) => l.enabled !== false);
        if (enabled.length === 0) {
          sel.innerHTML = '<option value="">No embedding models — add one in LLMs</option>';
          return;
        }
        sel.innerHTML =
          '<option value="">Select embedding model…</option>' +
          enabled
            .map((l) => {
              const label = `${l.name} (${l.provider}/${l.modelName || l.model_name || 'model'})`;
              return `<option value="${l.id}">${escapeHtml(label)}</option>`;
            })
            .join('');
      } catch (_e) {
        sel.innerHTML = '<option value="">Could not load embedding models</option>';
      }
      updateCreateSubmitState();
    }

    function setCreateModalTitle(title) {
      const el = document.getElementById('create-modal-title');
      if (el) el.textContent = title;
    }

    function embeddingLlmIdFromKnowledge(k) {
      const raw = k?.embeddingLlmId || k?.embedding_llm_id || '';
      if (raw && typeof raw === 'object') {
        return raw.Valid === false ? '' : String(raw.UUID || raw.uuid || '');
      }
      return String(raw || '');
    }

    function datasourceIdFromKnowledge(k) {
      const raw = k?.datasourceId ?? k?.datasource_id;
      if (!raw) return '';
      if (typeof raw === 'object') return String(raw.UUID || raw.uuid || '');
      return String(raw);
    }

    function uniqueDuplicateKnowledgeName(baseName) {
      const base = String(baseName || '').trim() || 'Collection';
      const existing = new Set(knowledgeCache.map((row) => String(row.name || '')));
      let candidate = `${base} (copy)`;
      let n = 2;
      while (existing.has(candidate)) {
        candidate = `${base} (copy ${n})`;
        n += 1;
      }
      return candidate;
    }

    function parseGitInlineConfig(k) {
      let raw = k?.gitInlineConfig ?? k?.git_inline_config;
      if (!raw) {
        return {
          repo_url: pgField(k.gitDisplayRepo || k.git_display_repo) || '',
          user_name: '',
          user_pat: '',
        };
      }
      if (typeof raw === 'string') {
        try {
          raw = JSON.parse(raw);
        } catch (_e) {
          return {};
        }
      }
      if (typeof raw !== 'object' || !raw) return {};
      return {
        repo_url: raw.repo_url ?? raw.repoUrl ?? pgField(k.gitDisplayRepo || k.git_display_repo) ?? '',
        user_name: raw.user_name ?? raw.userName ?? '',
        user_pat: raw.user_pat ?? raw.userPat ?? '',
      };
    }

    function parseWebInlineConfig(k) {
      let raw = k?.webInlineConfig ?? k?.web_inline_config;
      if (typeof raw === 'string') {
        try {
          raw = JSON.parse(raw);
        } catch (_e) {
          raw = null;
        }
      }
      if (raw && typeof raw === 'object') return raw;
      const seeds = k.webSeedUrls || k.web_seed_urls;
      const domains = k.webAllowedDomains || k.web_allowed_domains;
      return {
        seed_urls: Array.isArray(seeds) ? seeds : [],
        sitemap_url: pgField(k.webSitemapUrl || k.web_sitemap_url) || '',
        allowed_domains: Array.isArray(domains) ? domains : [],
        max_depth: k.webMaxDepth ?? k.web_max_depth ?? 2,
        max_pages: k.webMaxPages ?? k.web_max_pages ?? 500,
      };
    }

    function setProbeStatusHint(elementId, message) {
      const st = document.getElementById(elementId);
      if (!st) return;
      st.textContent = message;
      st.style.color = 'var(--text-muted)';
    }

    async function maybeAutoProbeAfterDuplicate(st, k) {
      if (st === 'files') {
        updateCreateSubmitState();
        return;
      }
      if (st === 's3') {
        const mode = document.getElementById('create-s3-mode')?.value || 'platform';
        if (mode === 'external_inline' && (k.s3_inline_has_secret || k.s3InlineHasSecret)) {
          setProbeStatusHint('create-s3-probe-status', 'Re-enter secret access key, then Test connection');
          updateCreateSubmitState();
          return;
        }
        await probeS3Connection();
        return;
      }
      if (st === 'drive') {
        const mode = document.getElementById('create-drive-mode')?.value || 'external_inline';
        if (mode === 'external_inline' && (k.drive_inline_has_secret || k.driveInlineHasSecret)) {
          setProbeStatusHint('create-drive-probe-status', 'Re-enter private key, then Test connection');
          updateCreateSubmitState();
          return;
        }
        await probeDriveConnection();
        return;
      }
      if (st === 'git') {
        const mode = document.getElementById('create-git-mode')?.value || 'external_inline';
        if (mode === 'external_inline' && (k.git_inline_has_secret || k.gitInlineHasSecret)) {
          setProbeStatusHint('create-git-probe-status', 'Re-enter user PAT, then Test connection');
          updateCreateSubmitState();
          return;
        }
        await probeGitConnection();
        return;
      }
      if (st === 'web') {
        await probeWebConnection();
        return;
      }
      if (st === 'rss') {
        await probeRSSConnection();
      }
    }

    async function fillCreateFormFromKnowledge(k, opts) {
      const duplicate = Boolean(opts?.duplicate);
      const st = k.sourceType || k.source_type || 'files';
      const sched = pgField(k.syncSchedule || k.sync_schedule) || '';

      document.getElementById('create-name').value = duplicate
        ? uniqueDuplicateKnowledgeName(k.name)
        : k.name || '';
      document.getElementById('create-desc').value = pgField(k.description) || '';
      document.getElementById('create-source').value = st;
      const createExtraction = document.getElementById('create-extraction-mode');
      if (createExtraction) {
        createExtraction.value = k.extractionMode || k.extraction_mode || 'inherit';
        updateExtractionModeHint('create');
      }
      const createOCR = document.getElementById('create-extraction-ocr-mode');
      if (createOCR) {
        createOCR.value = k.extractionOcrMode || k.extraction_ocr_mode || 'inherit';
      }

      invalidateS3Probe();
      invalidateDriveProbe();
      invalidateGitProbe();
      invalidateWebProbe();
      onCreateSourceChange();

      if (st === 's3') {
        const mode = pgField(k.s3ConnectionMode || k.s3_connection_mode) || 'platform';
        document.getElementById('create-s3-mode').value = mode;
        onS3ModeChange();
        const cfg = parseS3InlineConfig(k);
        const prefix =
          pgField(k.s3Prefix || k.s3_prefix) ||
          pgField(k.s3DisplayPrefix || k.s3_display_prefix) ||
          cfg.path_prefix ||
          '';
        const bucket =
          pgField(k.s3Bucket || k.s3_bucket) ||
          pgField(k.s3DisplayBucket || k.s3_display_bucket) ||
          cfg.bucket_name ||
          '';
        if (mode === 'platform') {
          document.getElementById('create-s3-bucket').value = bucket;
          document.getElementById('create-s3-prefix').value = prefix;
        } else if (mode === 'external_inline') {
          document.getElementById('create-s3-ak').value = cfg.aws_access_key_id || '';
          document.getElementById('create-s3-sk').value = '';
          document.getElementById('create-s3-region').value = cfg.aws_region || 'us-east-1';
          document.getElementById('create-s3-endpoint').value = cfg.endpoint_url || '';
          document.getElementById('create-s3-bucket-ext').value = cfg.bucket_name || bucket;
          document.getElementById('create-s3-prefix-ext').value = prefix;
        } else if (mode === 'external_datasource') {
          await loadS3Datasources();
          document.getElementById('create-s3-datasource-id').value = datasourceIdFromKnowledge(k);
          document.getElementById('create-s3-prefix-ds').value = prefix;
        }
        const schedEl = document.getElementById('create-s3-schedule');
        if (schedEl) schedEl.value = sched;
      }

      if (st === 'drive') {
        const mode = pgField(k.driveConnectionMode || k.drive_connection_mode) || 'external_inline';
        document.getElementById('create-drive-mode').value = mode;
        onDriveModeChange();
        document.getElementById('create-drive-folder').value =
          pgField(k.driveFolderId || k.drive_folder_id) || '';
        if (mode === 'external_inline') {
          const sa = parseDriveInlineConfig(k);
          for (const key of DRIVE_SA_KEYS) {
            const el = document.querySelector(`[data-drive-sa-key="${key}"]`);
            if (el) el.value = sa[key] ? String(sa[key]) : '';
          }
          const pk = document.querySelector('[data-drive-sa-key="private_key"]');
          if (pk) pk.value = '';
          applyDriveStdDefaultsOnly();
        } else if (mode === 'external_datasource') {
          await loadDriveDatasources();
          document.getElementById('create-drive-datasource-id').value = datasourceIdFromKnowledge(k);
        }
        const schedEl = document.getElementById('create-drive-schedule');
        if (schedEl) schedEl.value = sched;
      }

      if (st === 'git') {
        const mode = pgField(k.gitConnectionMode || k.git_connection_mode) || 'external_inline';
        document.getElementById('create-git-mode').value = mode;
        onGitModeChange();
        document.getElementById('create-git-path-prefix').value =
          pgField(k.gitPathPrefix || k.git_path_prefix) || '';
        document.getElementById('create-git-branch').value = pgField(k.gitBranch || k.git_branch) || '';
        if (mode === 'external_inline') {
          const cfg = parseGitInlineConfig(k);
          document.getElementById('create-git-repo-url').value = cfg.repo_url || '';
          document.getElementById('create-git-user-name').value = cfg.user_name || '';
          document.getElementById('create-git-user-pat').value = '';
        } else if (mode === 'external_datasource') {
          await loadGitDatasources();
          document.getElementById('create-git-datasource-id').value = datasourceIdFromKnowledge(k);
        }
        const schedEl = document.getElementById('create-git-schedule');
        if (schedEl) schedEl.value = sched;
      }

      if (st === 'web') {
        const cfg = parseWebInlineConfig(k);
        const seeds = cfg.seed_urls || cfg.seedUrls || [];
        document.getElementById('create-web-seeds').value = Array.isArray(seeds) ? seeds.join('\n') : '';
        document.getElementById('create-web-sitemap').value = cfg.sitemap_url ?? cfg.sitemapUrl ?? '';
        const domains = cfg.allowed_domains ?? cfg.allowedDomains ?? [];
        document.getElementById('create-web-domains').value = Array.isArray(domains) ? domains.join(', ') : '';
        document.getElementById('create-web-max-depth').value = String(cfg.max_depth ?? cfg.maxDepth ?? 2);
        document.getElementById('create-web-max-pages').value = String(cfg.max_pages ?? cfg.maxPages ?? 500);
        const schedEl = document.getElementById('create-web-schedule');
        if (schedEl) schedEl.value = sched;
      }

      if (st === 'rss') {
        const feedURL = k.rssFeedUrl ?? k.rss_feed_url ?? '';
        document.getElementById('create-rss-feed-url').value = feedURL;
        const schedEl = document.getElementById('create-rss-schedule');
        if (schedEl) schedEl.value = sched;
      }

      await Promise.all([
        loadEmbeddingLLMsInto('create-embedding-llm', embeddingLlmIdFromKnowledge(k)),
        loadS3Datasources(),
        loadDriveDatasources(),
        loadGitDatasources(),
      ]);

      if (st === 's3') {
        const mode = document.getElementById('create-s3-mode')?.value || 'platform';
        if (mode === 'external_datasource') {
          document.getElementById('create-s3-datasource-id').value = datasourceIdFromKnowledge(k);
        }
      }
      if (st === 'drive') {
        const mode = document.getElementById('create-drive-mode')?.value || 'external_inline';
        if (mode === 'external_datasource') {
          document.getElementById('create-drive-datasource-id').value = datasourceIdFromKnowledge(k);
        }
      }
      if (st === 'git') {
        const mode = document.getElementById('create-git-mode')?.value || 'external_inline';
        if (mode === 'external_datasource') {
          document.getElementById('create-git-datasource-id').value = datasourceIdFromKnowledge(k);
        }
      }

      updateCreateSubmitState();
      await maybeAutoProbeAfterDuplicate(st, k);
    }

    function openCreateModal() {
      setCreateModalTitle('New knowledge collection');
      document.getElementById('create-source').value = '';
      document.getElementById('create-name').value = '';
      document.getElementById('create-desc').value = '';
      const createExtraction = document.getElementById('create-extraction-mode');
      if (createExtraction) createExtraction.value = 'inherit';
      invalidateS3Probe();
      invalidateDriveProbe();
      invalidateGitProbe();
      invalidateWebProbe();
      invalidateRSSProbe();
      openOverlayModal('createModal');
      onCreateSourceChange();
      onS3ModeChange();
      onDriveModeChange();
      onGitModeChange();
      loadEmbeddingLLMs();
      loadS3Datasources();
      loadDriveDatasources();
      loadGitDatasources();
      updateCreateSubmitState();
    }

    async function duplicateKnowledgeFromEdit() {
      if (!currentKnowledge) return;
      const k = currentKnowledge;
      closeOverlayModal('editModal');
      await fillCreateFormFromKnowledge(k, { duplicate: true });
      setCreateModalTitle('Duplicate knowledge collection');
      openOverlayModal('createModal');
    }

    async function createCollection() {
      const name = document.getElementById('create-name').value.trim();
      if (!name) return;
      const sourceType = document.getElementById('create-source').value;
      if (!sourceType) {
        window.sofiaToast?.('Select a source', 'error');
        return;
      }
      const embeddingLlmId = document.getElementById('create-embedding-llm')?.value?.trim();
      if (sourceType !== 'graph' && !embeddingLlmId) {
        window.sofiaToast?.('Select an embedding model', 'error');
        return;
      }
      if (sourceType === 's3') {
        const fp = JSON.stringify(buildS3ProbePayload());
        if (!s3ProbeOk || fp !== s3ProbeFingerprint) {
          window.sofiaToast?.('Run Test connection successfully first', 'error');
          return;
        }
      }
      if (sourceType === 'drive') {
        const fp = JSON.stringify(buildDriveProbePayload());
        if (!driveProbeOk || fp !== driveProbeFingerprint) {
          window.sofiaToast?.('Run Test connection successfully first', 'error');
          return;
        }
      }
      if (sourceType === 'microsoft365') {
        const fp = JSON.stringify(buildM365ProbePayload());
        if (!m365ProbeOk || fp !== m365ProbeFingerprint) {
          window.sofiaToast?.('Run Test connection successfully first', 'error');
          return;
        }
      }
      if (sourceType === 'git') {
        const fp = JSON.stringify(buildGitProbePayload());
        if (!gitProbeOk || fp !== gitProbeFingerprint) {
          window.sofiaToast?.('Run Test connection successfully first', 'error');
          return;
        }
      }
      if (sourceType === 'web') {
        const fp = JSON.stringify(buildWebProbePayload());
        if (!webProbeOk || fp !== webProbeFingerprint) {
          window.sofiaToast?.('Run Test connection successfully first', 'error');
          return;
        }
      }
      if (sourceType === 'rss') {
        const fp = document.getElementById('create-rss-feed-url')?.value?.trim() || '';
        if (!rssProbeOk || fp !== rssProbeFingerprint) {
          window.sofiaToast?.('Run Test feed successfully first', 'error');
          return;
        }
      }
      const body = {
        name,
        description: document.getElementById('create-desc').value.trim(),
        source_type: sourceType,
      };
      if (sourceType !== 'graph') {
        body.embedding_llm_id = embeddingLlmId;
      }
      const extractionMode = document.getElementById('create-extraction-mode')?.value || 'auto';
      if (extractionMode) {
        body.extraction_mode = extractionMode;
      }
      const extractionOCRMode = document.getElementById('create-extraction-ocr-mode')?.value || 'inherit';
      if (extractionOCRMode) {
        body.extraction_ocr_mode = extractionOCRMode;
      }
      const discoveryProfile = document.getElementById('create-discovery-profile')?.value || 'off';
      if (discoveryProfile) {
        body.discovery_profile = discoveryProfile;
      }
      if (body.source_type === 's3') {
        const probe = buildS3ProbePayload();
        body.s3_connection_mode = probe.s3_connection_mode;
        body.sync_schedule = document.getElementById('create-s3-schedule')?.value || '';
        if (probe.s3_connection_mode === 'platform') {
          body.s3_prefix = document.getElementById('create-s3-prefix').value.trim();
          body.s3_bucket = document.getElementById('create-s3-bucket').value.trim();
        } else if (probe.s3_connection_mode === 'external_datasource') {
          body.datasource_id = probe.datasource_id;
          body.s3_prefix = probe.s3_prefix || '';
        } else {
          body.s3_inline_config = probe.s3_inline_config;
          body.s3_prefix = probe.s3_inline_config.path_prefix || '';
        }
      }
      if (body.source_type === 'drive') {
        const probe = buildDriveProbePayload();
        body.drive_connection_mode = probe.drive_connection_mode;
        body.drive_folder_id = probe.drive_folder_id || '';
        body.sync_schedule = document.getElementById('create-drive-schedule')?.value || '';
        if (probe.drive_connection_mode === 'external_datasource') {
          body.datasource_id = probe.datasource_id;
        } else {
          body.drive_inline_config = probe.drive_inline_config;
        }
      }
      if (body.source_type === 'microsoft365') {
        const probe = buildM365ProbePayload();
        body.microsoft365_connection_mode = probe.microsoft365_connection_mode;
        body.microsoft365_folder_path = probe.microsoft365_folder_path || '';
        body.microsoft365_file_pattern = probe.microsoft365_file_pattern || '*';
        body.microsoft365_recursive = probe.microsoft365_recursive;
        body.sync_schedule = document.getElementById('create-m365-schedule')?.value || '';
        if (probe.microsoft365_connection_mode === 'external_datasource') {
          body.datasource_id = probe.datasource_id;
        } else {
          body.microsoft365_inline_config = probe.microsoft365_inline_config;
        }
      }
      if (body.source_type === 'git') {
        const probe = buildGitProbePayload();
        body.git_connection_mode = probe.git_connection_mode;
        body.git_path_prefix = probe.git_path_prefix || '';
        body.git_branch = probe.git_branch || '';
        body.sync_schedule = document.getElementById('create-git-schedule')?.value || '';
        if (probe.git_connection_mode === 'external_datasource') {
          body.datasource_id = probe.datasource_id;
        } else {
          body.git_inline_config = probe.git_inline_config;
        }
      }
      if (body.source_type === 'web') {
        const probe = buildWebProbePayload();
        body.web_inline_config = probe.web_inline_config;
        body.sync_schedule = document.getElementById('create-web-schedule')?.value || '';
      }
      if (body.source_type === 'rss') {
        body.feed_url = document.getElementById('create-rss-feed-url')?.value?.trim() || '';
        body.sync_schedule = document.getElementById('create-rss-schedule')?.value || '';
      }
      if (body.source_type === 'graph') {
        body.graph_config = buildGraphConfigFromForm('create');
      }
      const res = await fetch('/api/v1/knowledge', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        window.sofiaToast?.(err.error || 'Create failed', 'error');
        return;
      }
      const k = await res.json();
      closeOverlayModal('createModal');
      document.getElementById('create-name').value = '';
      document.getElementById('create-desc').value = '';
      await loadKnowledge();
      if (sourceType === 's3') {
        window.sofiaToast?.('Collection created — initial S3 sync started in background', 'success');
      }
      if (sourceType === 'drive') {
        window.sofiaToast?.('Collection created — initial Drive sync started in background', 'success');
      }
      if (sourceType === 'microsoft365') {
        window.sofiaToast?.('Collection created — initial SharePoint sync started in background', 'success');
      }
      if (sourceType === 'git') {
        window.sofiaToast?.('Collection created — initial Git sync started in background', 'success');
      }
      if (sourceType === 'web') {
        window.sofiaToast?.('Collection created — initial web crawl started in background', 'success');
      }
      if (sourceType === 'rss') {
        window.sofiaToast?.('Collection created — initial RSS sync started in background', 'success');
      }
      openDetail(k.id);
    }

    function knowledgeDriveCardLine(k) {
      const mode = pgField(k.driveConnectionMode ?? k.drive_connection_mode) || 'external_inline';
      const modeLabel = mode === 'external_datasource' ? 'External (datasource)' : 'External';
      const folder = pgField(k.driveFolderId ?? k.drive_folder_id);
      const ds = pgField(k.driveDatasourceName ?? k.drive_datasource_name);
      const parts = [];
      if (ds) parts.push(ds);
      if (folder) parts.push('folder ' + folder);
      const loc = parts.length ? parts.join(' · ') : 'All accessible files';
      return `${modeLabel}: ${loc}`;
    }

    function knowledgeGitCardLine(k) {
      const repo = pgField(k.gitDisplayRepo ?? k.git_display_repo);
      const prefix = pgField(k.gitPathPrefix ?? k.git_path_prefix);
      const branch = pgField(k.gitBranch ?? k.git_branch);
      const parts = [];
      if (repo) parts.push(repo);
      if (branch) parts.push(branch);
      if (prefix) parts.push(prefix);
      return parts.length ? parts.join(' · ') : 'Git repository';
    }

    function knowledgeWebCardLine(k) {
      const seeds = k.webSeedUrls ?? k.web_seed_urls;
      if (Array.isArray(seeds) && seeds.length) {
        const first = String(seeds[0]);
        return seeds.length > 1 ? `${first} (+${seeds.length - 1} more)` : first;
      }
      return 'Website crawl';
    }

    function knowledgeCardSourceLine(k) {
      const st = k.sourceType || k.source_type || 'files';
      if (st === 's3') return knowledgeS3CardLine(k);
      if (st === 'drive') return knowledgeDriveCardLine(k);
      if (st === 'git') return knowledgeGitCardLine(k);
      if (st === 'web') return knowledgeWebCardLine(k);
      if (st === 'rss') return knowledgeRSSCardLine(k);
      if (st === 'graph') return knowledgeGraphCardLine(k);
      return 'File uploads';
    }

    function knowledgeGraphCardLine(k) {
      const nodes = k.nodeCount ?? k.node_count ?? 0;
      const edges = k.edgeCount ?? k.edge_count ?? 0;
      return `Graph · ${nodes} nodes · ${edges} edges`;
    }

    function knowledgeRSSCardLine(k) {
      const feedURL = k.rssFeedUrl ?? k.rss_feed_url;
      if (feedURL) {
        const u = String(feedURL);
        return u.length > 60 ? u.slice(0, 60) + '…' : u;
      }
      return 'RSS feed';
    }

    function knowledgeCardSourceIcon(st) {
      if (st === 's3') return '🪣';
      if (st === 'drive') return '📁';
      if (st === 'git') return '⎇';
      if (st === 'web') return '🌐';
      if (st === 'rss') return '📰';
      if (st === 'graph') return '🕸️';
      return '📚';
    }

    function knowledgeS3CardLine(k) {
      const bucket = pgField(k.s3DisplayBucket ?? k.s3_display_bucket ?? k.s3Bucket ?? k.s3_bucket);
      const prefix = pgField(k.s3DisplayPrefix ?? k.s3_display_prefix ?? k.s3Prefix ?? k.s3_prefix);
      const mode = pgField(k.s3ConnectionMode ?? k.s3_connection_mode) || 'platform';
      const modeLabel =
        mode === 'platform' ? 'Platform' : mode === 'external_datasource' ? 'External (datasource)' : 'External';
      const parts = [];
      if (bucket) parts.push(bucket);
      if (prefix) parts.push(prefix + (prefix.endsWith('/') ? '' : '/'));
      const loc = parts.length ? parts.join(' / ') : '—';
      return `${modeLabel}: ${loc}`;
    }

    function formatIndexRunTrigger(t) {
      const labels = {
        s3_sync: 'S3 sync',
        drive_sync: 'Drive sync',
        git_sync: 'Git sync',
        web_sync: 'Web crawl',
        rss_sync: 'RSS sync',
        manual_sync: 'Manual sync',
        scheduled_sync: 'Scheduled sync',
        initial_sync: 'Initial sync',
        reindex: 'Reindex',
        ingest: 'Document ingest',
        retry: 'Retry',
      };
      return labels[t] || t || '—';
    }

    function indexRunStatusBadge(status) {
      const s = (status || '').toLowerCase();
      const cls =
        s === 'completed'
          ? 'badge-success'
          : s === 'failed'
            ? 'badge-error'
            : s === 'skipped_overlap'
              ? 'badge-warning'
              : 'badge-info';
      const label =
        s === 'skipped_overlap'
          ? 'skipped (overlap)'
          : s === 'running'
            ? 'running'
            : s;
      return `<span class="badge ${cls} text-xs">${escapeHtml(label)}</span>`;
    }

    function formatIndexRunDetails(run) {
      const d = run.details && typeof run.details === 'object' ? run.details : {};
      const parts = [];
      if (d.phase) parts.push('phase: ' + d.phase);
      if (d.skipped_overlap || run.status === 'skipped_overlap') {
        parts.push('Skipped: index already in progress');
      }
      if (d.pages_fetched != null) parts.push(`${d.pages_fetched} pages`);
      if (d.frontier_size != null) parts.push(`${d.frontier_size} in queue`);
      if (d.enqueued != null) parts.push(`${d.enqueued} enqueued`);
      if (d.enqueued_total != null) parts.push(`${d.enqueued_total} total`);
      if (d.tombstoned != null) parts.push(`${d.tombstoned} removed`);
      if (d.waiting_for_ingest != null) parts.push(`waiting ${d.waiting_for_ingest} ingest`);
      if (d.reason === 'ingest_queue_full') parts.push('crawl paused (ingest backlog)');
      if (d.reason === 'index_lock_busy') {
        parts.push('waiting for index lock' + (d.lock_owner ? ' (' + d.lock_owner + ')' : ''));
      }
      if (d.reason === 'resuming_crawl') parts.push('resuming crawl');
      if (d.has_more) parts.push('more pages…');
      if (d.documents_reindexed != null) parts.push(`${d.documents_reindexed} docs`);
      if (d.chunks_created != null) parts.push(`${d.chunks_created} chunks`);
      if (d.embedding_error) parts.push('embedding error');
      if (d.embedding_warning) parts.push('embedding warning');
      if (d.document_id) parts.push('doc ' + String(d.document_id).slice(0, 8) + '…');
      if (d.reason) parts.push(String(d.reason));
      return parts.length ? parts.join(' · ') : '';
    }

    function indexRunElapsed(run) {
      const raw = run.startedAt || run.started_at;
      if (!raw) return '';
      const ms = typeof raw === 'string' ? Date.parse(raw) : raw.Time ? Date.parse(raw.Time) : 0;
      if (!ms) return '';
      const secs = Math.max(0, Math.round((Date.now() - ms) / 1000));
      return formatDurationSecs(secs);
    }

    function updateWebSyncProgressFromRuns(runs) {
      const progEl = document.getElementById('detail-web-sync-progress');
      if (!progEl || !currentKnowledge) return;
      const st = currentKnowledge.sourceType || currentKnowledge.source_type || '';
      if (st !== 'web') return;
      const running = (runs || []).find((r) => (r.status || '').toLowerCase() === 'running');
      if (!running) return;
      const detail = formatIndexRunDetails(running);
      progEl.textContent = detail ? detail : 'Crawl in progress…';
    }

    function renderIndexRuns(runs) {
      const body = document.getElementById('detail-index-runs-body');
      const countEl = document.getElementById('detail-index-runs-count');
      if (!body) return;
      updateWebSyncProgressFromRuns(runs);
      const list = Array.isArray(runs) ? runs : [];
      if (countEl) countEl.textContent = list.length ? `(${list.length})` : '';
      if (!list.length) {
        body.innerHTML = '<div class="text-xs text-[var(--text-muted)] py-2">No index runs recorded yet.</div>';
        return;
      }
      body.innerHTML =
        '<div class="overflow-x-auto max-h-52 overflow-y-auto mt-2">' +
        '<table class="gm-table w-full text-xs">' +
        '<thead><tr class="gm-table__tr">' +
        '<th class="gm-table__th text-left">Started</th>' +
        '<th class="gm-table__th text-left">Trigger</th>' +
        '<th class="gm-table__th text-left">Status</th>' +
        '<th class="gm-table__th text-left">Duration</th>' +
        '<th class="gm-table__th text-left">Details</th>' +
        '</tr></thead><tbody>' +
        list
          .map((run) => {
            const started = pgTime(run.startedAt || run.started_at);
            const dur = Number(run.durationSecs ?? run.duration_secs) || 0;
            const isRunning = (run.status || '').toLowerCase() === 'running';
            const durationCell = isRunning
              ? escapeHtml(indexRunElapsed(run) + '…')
              : dur > 0
                ? escapeHtml(formatDurationSecs(dur))
                : '—';
            const err = pgField(run.errorText || run.error_text);
            const extra = formatIndexRunDetails(run);
            let detail = extra;
            if (err && run.status !== 'skipped_overlap') {
              detail = detail ? detail + ' · ' + err : err;
            }
            return `<tr class="gm-table__tr">
              <td class="gm-table__td whitespace-nowrap">${escapeHtml(started || '—')}</td>
              <td class="gm-table__td">${escapeHtml(formatIndexRunTrigger(run.trigger))}</td>
              <td class="gm-table__td">${indexRunStatusBadge(run.status)}</td>
              <td class="gm-table__td whitespace-nowrap">${durationCell}</td>
              <td class="gm-table__td max-w-[14rem] whitespace-normal break-words text-[var(--text-muted)]">${escapeHtml(detail || '—')}</td>
            </tr>`;
          })
          .join('') +
        '</tbody></table></div>';
    }

    async function loadIndexRuns(knowledgeId, silent) {
      if (!knowledgeId) return;
      const body = document.getElementById('detail-index-runs-body');
      if (!silent && body) {
        body.innerHTML = '<div class="text-xs text-[var(--text-muted)] py-2">Loading…</div>';
      }
      try {
        const res = await fetch(`/api/v1/knowledge/${knowledgeId}/index-runs?limit=50`, {
          credentials: 'include',
        });
        if (!res.ok) {
          const msg = res.status === 404 ? 'Index runs API not available.' : `Could not load index runs (${res.status}).`;
          if (body) body.innerHTML = `<div class="text-xs text-[var(--danger)] py-2">${escapeHtml(msg)}</div>`;
          return;
        }
        const text = (await res.text()).trim();
        renderIndexRuns(text ? JSON.parse(text) : []);
      } catch (_e) {
        if (body) body.innerHTML = '<div class="text-xs text-[var(--danger)] py-2">Could not load index runs.</div>';
      }
    }

    function discoveryProfileOf(k) {
      return (k?.discoveryProfile || k?.discovery_profile || 'off').toLowerCase();
    }

    function findingStatusBadge(status) {
      const s = (status || '').toLowerCase();
      if (s === 'validated') return 'badge-success';
      if (s === 'rejected') return 'badge-error';
      if (s === 'in_review') return 'badge-warning';
      return 'badge-info';
    }

    function findingSummary(f) {
      const p = f.payload || {};
      const ev = f.evidence || {};
      const type = f.finding_type || f.findingType || '';
      if (type === 'pii') {
        return `${p.pii_type || 'pii'}${p.column_name ? ' · ' + p.column_name : ''}${p.field ? ' · ' + p.field : ''}${p.sample ? ' · ' + p.sample : ''}`;
      }
      if (type === 'glossary_term') {
        return p.term || 'term';
      }
      if (type === 'data_product_candidate') {
        return `${p.kind || 'dp'}: ${p.name || '—'}`;
      }
      return type || 'finding';
    }

    function findingEvidenceLine(f) {
      const ev = f.evidence || {};
      const parts = [];
      if (ev.file_name) parts.push(ev.file_name);
      if (ev.column_name) parts.push('col ' + ev.column_name);
      if (ev.source) parts.push(ev.source);
      return parts.join(' · ') || '—';
    }

    async function loadFindings(knowledgeId, silent) {
      if (!knowledgeId) return;
      const panel = document.getElementById('detail-findings-panel');
      const body = document.getElementById('detail-findings-body');
      const countEl = document.getElementById('detail-findings-count');
      const profile = discoveryProfileOf(currentKnowledge);
      if (panel) {
        panel.classList.toggle('hidden', profile === 'off');
      }
      if (profile === 'off') {
        if (countEl) countEl.textContent = '';
        return;
      }
      if (!silent && body) {
        body.innerHTML = '<div class="text-xs text-[var(--text-muted)] py-2">Loading…</div>';
      }
      const status = document.getElementById('detail-findings-status')?.value || '';
      const ftype = document.getElementById('detail-findings-type')?.value || '';
      const qs = new URLSearchParams({ limit: '100' });
      if (status) qs.set('status', status);
      if (ftype) qs.set('finding_type', ftype);
      try {
        const res = await fetch(`/api/v1/knowledge/${knowledgeId}/findings?${qs}`, {
          credentials: 'include',
        });
        if (!res.ok) {
          if (body) body.innerHTML = `<div class="text-xs text-[var(--danger)] py-2">Could not load findings (${res.status}).</div>`;
          return;
        }
        const data = await res.json();
        renderFindings(data);
      } catch (_e) {
        if (body) body.innerHTML = '<div class="text-xs text-[var(--danger)] py-2">Could not load findings.</div>';
      }
    }

    function renderFindings(data) {
      const body = document.getElementById('detail-findings-body');
      const countEl = document.getElementById('detail-findings-count');
      if (!body) return;
      const items = data?.items || [];
      const total = data?.total ?? items.length;
      if (countEl) countEl.textContent = `(${total})`;
      if (!items.length) {
        body.innerHTML = '<div class="text-xs text-[var(--text-muted)] py-2">No findings yet. Run a scan after documents are ready.</div>';
        return;
      }
      body.innerHTML = items
        .map((f) => {
          const id = f.id;
          const status = f.status || 'suggested';
          const type = f.finding_type || f.findingType || '';
          const conf = typeof f.confidence === 'number' ? f.confidence.toFixed(2) : '—';
          const owner = f.owner_function || f.ownerFunction || '';
          const handling = f.pii_handling || f.piiHandling || '';
          const promoted = f.promoted_to || f.promotedTo || '';
          const isPii = type === 'pii';
          const terminal = status === 'validated' || status === 'rejected';
          return `<div class="border border-[var(--border)] rounded-lg p-2 mb-2 space-y-2" data-finding-id="${escapeHtml(id)}">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2 mb-1">
                  <span class="badge ${findingStatusBadge(status)}">${escapeHtml(status)}</span>
                  <span class="badge badge-info">${escapeHtml(type)}</span>
                  <span class="text-[10px] text-[var(--text-muted)]">conf ${escapeHtml(String(conf))} · ${escapeHtml(f.detected_by || f.detectedBy || '')}</span>
                  ${promoted ? `<span class="badge badge-success" title="promoted_to">catalog ${escapeHtml(String(promoted).slice(0, 8))}…</span>` : ''}
                </div>
                <div class="text-sm font-medium text-[var(--text)]">${escapeHtml(findingSummary(f))}</div>
                <div class="text-[11px] text-[var(--text-muted)]">${escapeHtml(findingEvidenceLine(f))}</div>
              </div>
            </div>
            <div class="flex flex-wrap gap-2 items-end">
              <label class="text-[10px] text-[var(--text-muted)]">Owner
                <input class="input-field text-xs mt-0.5 w-28" data-field="owner" value="${escapeHtml(owner)}" ${terminal ? 'disabled' : ''} />
              </label>
              ${
                isPii
                  ? `<label class="text-[10px] text-[var(--text-muted)]">PII handling
                <select class="input-field text-xs mt-0.5" data-field="pii_handling" ${terminal ? 'disabled' : ''}>
                  <option value="">—</option>
                  <option value="allow" ${handling === 'allow' ? 'selected' : ''}>allow</option>
                  <option value="mask" ${handling === 'mask' ? 'selected' : ''}>mask</option>
                  <option value="redact" ${handling === 'redact' ? 'selected' : ''}>redact</option>
                  <option value="block" ${handling === 'block' ? 'selected' : ''}>block</option>
                </select>
              </label>`
                  : ''
              }
              ${
                !terminal
                  ? `<button type="button" class="btn-primary btn-sm" onclick="patchFinding('${escapeHtml(id)}','validated')">Validate</button>
              <button type="button" class="btn-ghost btn-sm" onclick="patchFinding('${escapeHtml(id)}','in_review')">Review</button>
              <button type="button" class="btn-danger btn-sm" onclick="patchFinding('${escapeHtml(id)}','rejected')">Reject</button>`
                  : `<button type="button" class="btn-ghost btn-sm" onclick="patchFinding('${escapeHtml(id)}','in_review')">Reopen</button>`
              }
            </div>
          </div>`;
        })
        .join('');
    }

    async function patchFinding(findingId, status) {
      if (!currentKnowledgeId || !findingId) return;
      const card = document.querySelector(`[data-finding-id="${findingId}"]`);
      const owner = card?.querySelector('[data-field="owner"]')?.value?.trim() || '';
      const handling = card?.querySelector('[data-field="pii_handling"]')?.value || '';
      const title =
        status === 'validated' ? 'Validate finding' : status === 'rejected' ? 'Reject finding' : 'Update finding';
      const message =
        status === 'validated'
          ? 'Validate this finding and promote it to the certified catalog (PII registry / glossary / data product)?'
          : status === 'rejected'
            ? 'Discard this finding? It will not enter the certified catalog.'
            : 'Move this finding to in review?';
      const ok = await window.sofiaConfirm?.({
        title,
        message,
        danger: status === 'rejected',
        confirmText: status === 'validated' ? 'Validate' : status === 'rejected' ? 'Reject' : 'Continue',
      });
      if (!ok) return;
      const payload = { status };
      if (owner) payload.owner_function = owner;
      if (handling) payload.pii_handling = handling;
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/findings/${findingId}`, {
          method: 'PATCH',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          window.sofiaToast?.(data.error || 'Update failed', 'error');
          return;
        }
        window.sofiaToast?.(
          status === 'validated' ? 'Finding validated' : status === 'rejected' ? 'Finding rejected' : 'Finding updated',
          'success',
        );
        await loadFindings(currentKnowledgeId);
      } catch (e) {
        window.sofiaToast?.(e.message || 'Update failed', 'error');
      }
    }

    async function runDiscoveryScan() {
      if (!currentKnowledgeId) return;
      const profile = discoveryProfileOf(currentKnowledge);
      if (profile === 'off') {
        window.sofiaToast?.('Set Data Intelligence to Light (or higher) in Edit first', 'error');
        return;
      }
      const ok = await window.sofiaConfirm?.({
        title: 'Run Data Intelligence',
        message: 'Enqueue a discovery scan for this collection?',
        confirmText: 'Run scan',
      });
      if (!ok) return;
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/discover`, {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          window.sofiaToast?.(data.error || 'Could not queue scan', 'error');
          return;
        }
        window.sofiaToast?.('Discovery scan queued', 'success');
        setTimeout(() => loadFindings(currentKnowledgeId), 1500);
      } catch (e) {
        window.sofiaToast?.(e.message || 'Could not queue scan', 'error');
      }
    }

    window.loadFindings = loadFindings;
    window.patchFinding = patchFinding;
    window.runDiscoveryScan = runDiscoveryScan;

    function knowledgeStatusLabel(status) {
      const s = (status || '').toLowerCase();
      if (s === 'scheduled') return 'scheduled';
      if (s === 'degraded') return 'degraded';
      if (s === 'processing' || s === 'embedding' || s === 'extracting' || s === 'chunking') return 'processing';
      return status || '—';
    }

    function knowledgeStatusBadgeClass(status) {
      const s = (status || '').toLowerCase();
      if (s === 'ready') return 'badge-success';
      if (s === 'degraded') return 'badge-warning';
      if (s === 'error') return 'badge-error';
      if (s === 'scheduled') return 'badge-warning';
      return 'badge-info';
    }

    function knowledgeStatusMatchesFilter(status, filter) {
      if (!filter) return true;
      const s = (status || '').toLowerCase();
      if (filter === 'processing' || filter === 'extracting') {
        return (
          s === 'processing' ||
          s === 'extracting' ||
          s === 'embedding' ||
          s === 'chunking' ||
          s === 'pending'
        );
      }
      return s === filter;
    }

    function updateDetailStatusBadge(k) {
      const badge = document.getElementById('detail-status');
      if (!badge || !k) return;
      const st = k.status || 'pending';
      badge.textContent = knowledgeStatusLabel(st);
      badge.className = `badge ${knowledgeStatusBadgeClass(st)}`;
    }

    function knowledgeDocCount(k) {
      return Number(k.documentCount ?? k.document_count ?? (k.documents || []).length) || 0;
    }

    function knowledgeHasErrors(k) {
      const docErrs = Number(k.documentErrorCount ?? k.document_error_count) || 0;
      const collErr = pgField(k.lastError || k.last_error);
      return k.status === 'error' || k.status === 'degraded' || docErrs > 0 || !!collErr;
    }

    function knowledgeErrorSummary(k) {
      const docErrs = Number(k.documentErrorCount ?? k.document_error_count) || 0;
      const collErr = pgField(k.lastError || k.last_error);
      if (docErrs > 0 && collErr) {
        return `${docErrs} file error${docErrs === 1 ? '' : 's'} · ${collErr}`;
      }
      if (docErrs > 0) {
        return `${docErrs} file${docErrs === 1 ? '' : 's'} with errors`;
      }
      if (collErr) return collErr;
      if (k.status === 'degraded') {
        return collErr || 'Embeddings missing — reindex to enable search in chat';
      }
      if (k.status === 'error') return 'Collection in error state';
      return '';
    }

    function knowledgeStorageOf(k) {
      return k.storage && typeof k.storage === 'object' ? k.storage : {};
    }

    function formatStorageBytes(bytes) {
      const n = Number(bytes) || 0;
      if (n <= 0) return '—';
      if (n < 1024) return `${n} B`;
      if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
      if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(2)} MB`;
      return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`;
    }

    function knowledgeStorageTooltip(st) {
      const extracted = st.extracted_bytes ?? st.extractedBytes ?? 0;
      const chunks = st.chunks_bytes ?? st.chunksBytes ?? 0;
      const vectors = st.embeddings_bytes ?? st.embeddingsBytes ?? 0;
      const chunkCount = st.chunk_count ?? st.chunkCount ?? 0;
      const embCount = st.embedding_count ?? st.embeddingCount ?? 0;
      return [
        `Text extracted: ${formatStorageBytes(extracted)}`,
        `Chunks (${chunkCount}): ${formatStorageBytes(chunks)}`,
        `Vectors (${embCount}): ${formatStorageBytes(vectors)}`,
      ].join('\n');
    }

    function knowledgeCardMeta(k) {
      const lines = [];
      const count = knowledgeDocCount(k);
      lines.push(`<div>${count} file${count === 1 ? '' : 's'}</div>`);
      const agents = Number(k.agentCount ?? k.agent_count) || 0;
      lines.push(`<div>${agents} linked agent${agents === 1 ? '' : 's'}</div>`);
      const stg = knowledgeStorageOf(k);
      const sourceBytes = stg.source_bytes ?? stg.sourceBytes ?? 0;
      const indexedBytes = stg.indexed_bytes ?? stg.indexedBytes ?? 0;
      if (sourceBytes > 0 || indexedBytes > 0) {
        const tip = escapeHtml(knowledgeStorageTooltip(stg));
        lines.push(
          `<div class="font-mono" title="${tip}">Source: ${escapeHtml(formatStorageBytes(sourceBytes))} · Indexed: ${escapeHtml(formatStorageBytes(indexedBytes))}</div>`
        );
      }
      const st = k.sourceType || k.source_type || 'files';
      if (st === 's3' || st === 'drive' || st === 'git' || st === 'web' || st === 'rss') {
        const sched = pgField(k.syncSchedule || k.sync_schedule);
        lines.push(`<div>Schedule: ${escapeHtml(formatSyncSchedule(sched))}</div>`);
        const lastSync = pgTime(k.lastSyncedAt || k.last_synced_at);
        if (lastSync) lines.push(`<div>Last sync: ${escapeHtml(lastSync)}</div>`);
      }
      const collErr = pgField(k.lastError || k.last_error);
      const docErrs = Number(k.documentErrorCount ?? k.document_error_count) || 0;
      if (collErr) {
        lines.push(
          `<div class="text-[var(--danger)] font-medium truncate" title="${escapeHtml(collErr)}">Last error: ${escapeHtml(collErr)}</div>`
        );
      } else if (docErrs > 0) {
        lines.push(`<div class="text-[var(--danger)] font-medium">${docErrs} file error${docErrs === 1 ? '' : 's'}</div>`);
      }
      const lastIdx = pgTime(k.lastIndexCompletedAt || k.last_index_completed_at);
      if (lastIdx) {
        const dur = Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0;
        const durTxt = dur > 0 ? ` (${formatDurationSecs(dur)})` : '';
        lines.push(`<div>Last index: ${escapeHtml(lastIdx)}${escapeHtml(durTxt)}</div>`);
      } else if (knowledgeIndexActive(k)) {
        lines.push('<div class="text-[var(--warning,#d97706)]">Indexing in progress…</div>');
      }
      return lines.join('');
    }

    function syncKnowledgeCardFromDetail(k) {
      if (!k?.id) return;
      const id = String(k.id);
      const idx = knowledgeCache.findIndex((row) => String(row.id) === id);
      const merged = idx >= 0 ? { ...knowledgeCache[idx], ...k, id: k.id } : { ...k, id: k.id };
      if (idx >= 0) knowledgeCache[idx] = merged;
      else knowledgeCache.unshift(merged);
      renderKnowledgeGrid();
    }

    function renderKnowledgeGrid() {
      const filter = GMListFilters.readSelect('knowledge-status');
      const source = GMListFilters.readSelect('knowledge-source');
      const search = GMListFilters.readSearch('knowledge-search');
      const docs = GMListFilters.readSelect('knowledge-docs');
      const embedding = GMListFilters.readSelect('knowledge-embedding');

      const filtered = knowledgeCache.filter((k) => {
        if (!knowledgeStatusMatchesFilter(k.status, filter)) return false;
        if (source && (k.sourceType || k.source_type || 'files') !== source) return false;
        const count = knowledgeDocCount(k);
        if (docs === 'has' && count === 0) return false;
        if (docs === 'empty' && count > 0) return false;
        const embId = k.embeddingLlmId || k.embedding_llm_id || '';
        if (embedding) {
          const embStr =
            embId && typeof embId === 'object'
              ? embId.Valid === false
                ? ''
                : String(embId.UUID || '')
              : String(embId || '');
          if (embStr !== embedding) return false;
        }
        return GMListFilters.matchesFields(k, search, ['name']);
      });

      const grid = document.getElementById('knowledge-grid');
      const empty = document.getElementById('knowledge-empty');
      if (!grid || !empty) return;
      if (filtered.length === 0) {
        grid.innerHTML = '';
        empty.classList.remove('hidden');
        return;
      }
      empty.classList.add('hidden');

      grid.innerHTML = filtered
        .map((k) => {
          const st = k.sourceType || k.source_type || 'files';
          const statusClass = knowledgeStatusBadgeClass(k.status);
          const statusLabel = knowledgeStatusLabel(k.status);
          return `
            <div class="card cursor-pointer hover:shadow-md transition-all" onclick="openDetail('${k.id}')">
              <div class="card-body">
                <div class="flex items-start justify-between mb-2">
                  <div class="text-2xl">${knowledgeCardSourceIcon(st)}</div>
                  <span class="badge ${statusClass}">${escapeHtml(statusLabel)}</span>
                </div>
                <div class="font-medium text-sm truncate mb-1">${escapeHtml(k.name)}</div>
                <div class="text-xs text-[var(--text-muted)] font-mono truncate" title="${escapeHtml(knowledgeCardSourceLine(k))}">${escapeHtml(knowledgeCardSourceLine(k))}</div>
                <div class="text-xs text-[var(--text-muted)] mt-2 space-y-0.5">${knowledgeCardMeta(k)}</div>
              </div>
            </div>`;
        })
        .join('');
    }

    async function loadKnowledge() {
      try {
        const res = await fetch('/api/v1/knowledge', { credentials: 'include', cache: 'no-store' });
        if (!res.ok) return;
        const items = await res.json();
        knowledgeCache = Array.isArray(items) ? items : [];
        renderKnowledgeGrid();
      } catch (_e) {}
    }

    

    function docFileName(d) {
      return d.fileName || d.file_name || d.filename || '—';
    }

    function docFileSize(d) {
      const n = d.fileSize?.Int64 ?? d.fileSize?.int64 ?? d.file_size ?? d.fileSize;
      if (n == null || n === '') return '—';
      const num = Number(n);
      return Number.isFinite(num) ? formatSize(num) : '—';
    }

    function formatSize(bytes) {
      if (bytes < 1024) return bytes + ' B';
      if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
      return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    }

    function docFolder(d) {
      const uri = pgField(d.sourceUri || d.source_uri);
      if (!uri) return '—';
      let path = uri;
      if (path.startsWith('s3:')) path = path.slice(3);
      const idx = path.lastIndexOf('/');
      if (idx <= 0) return '/';
      return path.slice(0, idx + 1);
    }

    function docLastError(d) {
      return pgField(d.lastError || d.last_error);
    }

    function docUpdatedAtMs(d) {
      const raw = d.updatedAt || d.updated_at;
      if (!raw) return 0;
      if (typeof raw === 'string') {
        const ms = Date.parse(raw);
        return Number.isFinite(ms) ? ms : 0;
      }
      if (raw.Time != null && raw.Valid !== false) {
        return new Date(raw.Time).getTime();
      }
      return 0;
    }

    function docDisplayStatus(d) {
      return (d.displayStatus || d.display_status || d.status || 'pending').toLowerCase();
    }

    function docIsInProgress(d) {
      const s = docDisplayStatus(d);
      return (
        s === 'pending' ||
        s === 'queued' ||
        s === 'processing' ||
        s === 'extracting' ||
        s === 'embedding' ||
        s === 'chunking'
      );
    }

    function isDocStale(d) {
      if (!docIsInProgress(d)) return false;
      const ms = docUpdatedAtMs(d);
      if (!ms) return false;
      return Date.now() - ms > 10 * 60 * 1000;
    }

    function formatStaleHint(d) {
      const ms = docUpdatedAtMs(d);
      if (!ms) return 'Taking longer than expected';
      const mins = Math.max(1, Math.round((Date.now() - ms) / 60000));
      return `In progress for ${mins} min — try Retry if stuck`;
    }

    function clearDocPoll() {
      if (docPollTimer) {
        clearInterval(docPollTimer);
        docPollTimer = null;
      }
    }

    function scheduleDocPoll(knowledgeId) {
      clearDocPoll();
      if (!knowledgeId) return;
      const shouldPoll = () =>
        lastLoadedDocs.some(docIsInProgress) || knowledgeIndexActive(currentKnowledge);
      if (!shouldPoll()) return;
      docPollTimer = setInterval(async () => {
        if (currentKnowledgeId !== knowledgeId) return;
        try {
          const res = await fetch(`/api/v1/knowledge/${knowledgeId}`, { credentials: 'include' });
          if (res.ok) {
            currentKnowledge = await res.json();
            renderDetailS3Meta(currentKnowledge);
            updateDetailStatusBadge(currentKnowledge);
            syncKnowledgeCardFromDetail(currentKnowledge);
          }
        } catch (_e) {
          /* ignore poll errors */
        }
        await loadDocuments(knowledgeId, true);
        if (knowledgeIndexActive(currentKnowledge)) {
          await loadIndexRuns(knowledgeId, true);
        }
        if (!shouldPoll()) clearDocPoll();
      }, 5000);
    }

    function docStatusCell(d) {
      const s = docDisplayStatus(d);
      const err = docLastError(d);
      const stale = isDocStale(d);
      let html = docStatusBadge(s);
      if (err) {
        html += `<div class="text-[var(--danger)] text-xs mt-1 max-w-[16rem] whitespace-normal break-words" title="${escapeHtml(err)}">${escapeHtml(err)}</div>`;
      } else if (stale) {
        html += `<div class="text-[var(--warning,#d97706)] text-xs mt-1 max-w-[16rem] whitespace-normal">${escapeHtml(formatStaleHint(d))}</div>`;
      }
      return html;
    }

    function docCanRetry(d) {
      const s = docDisplayStatus(d);
      return s === 'error' || s === 'skipped' || docIsInProgress(d) || isDocStale(d);
    }

    function docStatusBadge(status) {
      const s = (status || 'pending').toLowerCase();
      const cls =
        s === 'ready'
          ? 'badge-success'
          : s === 'error'
            ? 'badge-error'
            : s === 'skipped' || s === 'queued'
              ? 'badge-warning'
              : 'badge-info';
      const label =
        s === 'skipped' ? 'Omitido' : s === 'queued' ? 'queued' : s === 'processing' ? 'processing' : s;
      return `<span class="badge ${cls} text-xs">${escapeHtml(label)}</span>`;
    }

    function closeDocPreview() {
      document.getElementById('doc-preview-wrap')?.classList.add('hidden');
      const body = document.getElementById('doc-preview-body');
      if (body) body.textContent = '';
    }

    function filterDocsBySearch(docs) {
      const q = (document.getElementById('detail-doc-search')?.value || '').trim().toLowerCase();
      if (!q) return docs;
      return docs.filter((d) => docFileName(d).toLowerCase().includes(q));
    }

    function onDocSearchInput() {
      docListPage = 0;
      renderDocumentsTable(currentKnowledgeId);
    }

    function changeDocPage(delta) {
      docListPage = Math.max(0, docListPage + delta);
      renderDocumentsTable(currentKnowledgeId);
    }

    function knowledgeIsS3(k) {
      const st = k?.sourceType || k?.source_type || 'files';
      return st === 's3';
    }

    function renderDocRow(knowledgeId, d) {
      const id = d.id;
      const fn = docFileName(d);
      const fnEnc = encodeURIComponent(fn);
      const folder = docFolder(d);
      const retryBtn = docCanRetry(d)
        ? `<button type="button" class="btn-ghost btn-sm doc-retry" data-id="${id}">Retry</button>`
        : '';
      const removeBtn = knowledgeIsS3(currentKnowledge)
        ? ''
        : `<button type="button" class="btn-danger btn-sm doc-del" data-id="${id}">Remove</button>`;
      return `<tr class="gm-table__tr">
        <td class="gm-table__td max-w-[12rem] truncate" title="${escapeHtml(fn)}">${escapeHtml(fn)}</td>
        <td class="gm-table__td max-w-[10rem] truncate font-mono text-xs text-[var(--text-muted)]" title="${escapeHtml(folder)}">${escapeHtml(folder)}</td>
        <td class="gm-table__td whitespace-nowrap text-[var(--text-muted)]">${escapeHtml(docFileSize(d))}</td>
        <td class="gm-table__td align-top">${docStatusCell(d)}</td>
        <td class="gm-table__td text-right whitespace-nowrap space-x-1">
          ${retryBtn}
          <button type="button" class="btn-ghost btn-sm doc-preview" data-id="${id}">Preview</button>
          <button type="button" class="btn-ghost btn-sm doc-download" data-id="${id}" data-fn="${fnEnc}">Download</button>
          ${removeBtn}
        </td>
      </tr>`;
    }

    function wireDocumentRowActions(knowledgeId) {
      const tbody = document.getElementById('detail-docs');
      if (!tbody || !knowledgeId) return;
      tbody.querySelectorAll('.doc-retry').forEach((btn) => {
        btn.addEventListener('click', () => retryDocument(knowledgeId, btn.getAttribute('data-id')));
      });
      tbody.querySelectorAll('.doc-preview').forEach((btn) => {
        btn.addEventListener('click', () => previewDocument(knowledgeId, btn.getAttribute('data-id')));
      });
      tbody.querySelectorAll('.doc-download').forEach((btn) => {
        btn.addEventListener('click', () =>
          downloadDocument(
            knowledgeId,
            btn.getAttribute('data-id'),
            decodeURIComponent(btn.getAttribute('data-fn') || 'download')
          )
        );
      });
      tbody.querySelectorAll('.doc-del').forEach((btn) => {
        btn.addEventListener('click', () => deleteDocument(knowledgeId, btn.getAttribute('data-id')));
      });
    }

    function renderDocumentsTable(knowledgeId) {
      const tbody = document.getElementById('detail-docs');
      if (!tbody || !knowledgeId) return;
      const docs = lastLoadedDocs;
      const countEl = document.getElementById('detail-doc-count');
      if (countEl) countEl.textContent = `${docs.length} file${docs.length === 1 ? '' : 's'}`;
      if (!docs.length) {
        tbody.innerHTML = '<tr><td colspan="5" class="gm-table__empty">No documents yet</td></tr>';
        updateDocPagination(0, 0);
        if (knowledgeIndexActive(currentKnowledge)) scheduleDocPoll(knowledgeId);
        else clearDocPoll();
        return;
      }
      const filtered = filterDocsBySearch(docs);
      const total = filtered.length;
      const maxPage = Math.max(0, Math.ceil(total / DOC_PAGE_SIZE) - 1);
      if (docListPage > maxPage) docListPage = maxPage;
      const start = docListPage * DOC_PAGE_SIZE;
      const pageDocs = filtered.slice(start, start + DOC_PAGE_SIZE);
      if (!pageDocs.length) {
        tbody.innerHTML =
          '<tr><td colspan="5" class="gm-table__empty">No documents match your search</td></tr>';
      } else {
        tbody.innerHTML = pageDocs.map((d) => renderDocRow(knowledgeId, d)).join('');
        wireDocumentRowActions(knowledgeId);
      }
      updateDocPagination(total, start, pageDocs.length);
      scheduleDocPoll(knowledgeId);
    }

    function updateDocPagination(total, start, shown) {
      const rangeEl = document.getElementById('detail-doc-range');
      const prevBtn = document.getElementById('detail-doc-prev');
      const nextBtn = document.getElementById('detail-doc-next');
      if (rangeEl) {
        if (total === 0) {
          rangeEl.textContent = '';
        } else {
          rangeEl.textContent = `${start + 1}–${start + shown} of ${total}`;
        }
      }
      const maxPage = Math.max(0, Math.ceil(total / DOC_PAGE_SIZE) - 1);
      if (prevBtn) prevBtn.disabled = docListPage <= 0;
      if (nextBtn) nextBtn.disabled = docListPage >= maxPage;
    }

    async function loadDocuments(knowledgeId, silent) {
      const tbody = document.getElementById('detail-docs');
      if (!tbody || !knowledgeId) return;
      if (!silent) closeDocPreview();
      if (!silent) {
        tbody.innerHTML =
          '<tr><td colspan="5" class="gm-table__empty">Loading documents…</td></tr>';
      }
      try {
        const res = await fetch(`/api/v1/knowledge/${knowledgeId}/documents`, {
          credentials: 'include',
        });
        if (!res.ok) throw new Error('fetch failed');
        lastLoadedDocs = await res.json();
        renderDocumentsTable(knowledgeId);
      } catch (_e) {
        if (!silent) {
          tbody.innerHTML =
            '<tr><td colspan="5" class="gm-table__empty">Could not load documents</td></tr>';
        }
      }
    }

    async function retryDocument(knowledgeId, docId) {
      if (!knowledgeId || !docId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Retry ingest',
        message: 'Re-queue extraction and indexing for this file?',
      });
      if (!ok) return;
      try {
        const res = await fetch(`/api/v1/knowledge/${knowledgeId}/documents/${docId}/retry`, {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          const msg =
            res.status === 409
              ? data.error || 'Knowledge index already in progress'
              : data.error || 'Retry failed';
          window.sofiaToast?.(msg, 'error');
          return;
        }
        window.sofiaToast?.('Ingest re-queued', 'success');
        await loadDocuments(knowledgeId);
        loadKnowledge();
      } catch (e) {
        window.sofiaToast?.(e.message || 'Retry failed', 'error');
      }
    }

    async function previewDocument(knowledgeId, docId) {
      if (!knowledgeId || !docId) return;
      const wrap = document.getElementById('doc-preview-wrap');
      const body = document.getElementById('doc-preview-body');
      if (wrap) wrap.classList.remove('hidden');
      if (body) body.textContent = 'Loading…';
      try {
        const res = await fetch(
          `/api/v1/knowledge/${knowledgeId}/documents/${docId}/preview`,
          { credentials: 'include' }
        );
        const pv = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(pv.error || res.statusText);
        if (body) {
          if (pv.note) {
            body.textContent = pv.note + (pv.truncated ? ' (truncated)' : '');
          } else {
            body.textContent = (pv.text || '') + (pv.truncated ? '\n\n… (truncated)' : '');
          }
        }
      } catch (e) {
        if (body) body.textContent = String(e.message || e);
      }
    }

    async function downloadDocument(knowledgeId, docId, filename) {
      if (!knowledgeId || !docId) return;
      try {
        const res = await fetch(`/api/v1/knowledge/${knowledgeId}/documents/${docId}/file`, {
          credentials: 'include',
        });
        if (!res.ok) {
          const err = await res.json().catch(() => ({}));
          throw new Error(err.error || res.statusText);
        }
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename || 'download';
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
      } catch (e) {
        window.sofiaToast?.(String(e.message || e), 'error');
      }
    }

    async function deleteDocument(knowledgeId, docId) {
      if (!knowledgeId || !docId) return;
      if (knowledgeIsS3(currentKnowledge)) {
        window.sofiaToast?.(
          'S3 collections are managed via bucket sync. Remove files from the bucket and run sync.',
          'info'
        );
        return;
      }
      const st = currentKnowledge?.sourceType || currentKnowledge?.source_type;
      if (st === 'drive' || st === 'git' || st === 'web' || st === 'rss') {
        window.sofiaToast?.(
          'Remote collections are managed via sync. Remove files from the source and run sync again.',
          'info'
        );
        return;
      }
      const ok = await window.sofiaConfirm?.({
        title: 'Remove document',
        message: 'Remove this file from the collection and delete its vectors?',
        danger: true,
        confirmText: 'Remove',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${knowledgeId}/documents/${docId}`, {
        method: 'DELETE',
        credentials: 'include',
      });
      if (res.ok) {
        const data = await res.json().catch(() => ({}));
        if (data.reindex_queued) {
          window.sofiaToast?.('Document removed — reindex queued', 'success');
          markKnowledgeProcessingOptimistic('reindex');
        } else {
          window.sofiaToast?.('Document removed', 'success');
        }
        await loadDocuments(knowledgeId);
        loadKnowledge();
      } else {
        const err = await res.json().catch(() => ({}));
        window.sofiaToast?.(err.error || 'Delete failed', 'error');
      }
    }

    function parseGraphConfig(k) {
      const raw = k.graphConfig ?? k.graph_config;
      if (!raw) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      try {
        return JSON.parse(raw);
      } catch (_e) {
        return {};
      }
    }

    function buildGraphConfigFromForm(prefix) {
      const hint = document.getElementById(`${prefix}-graph-schema-hint`)?.value?.trim() || '';
      const relRaw = document.getElementById(`${prefix}-graph-rel-types`)?.value?.trim() || '';
      const depth = Number(document.getElementById(`${prefix}-graph-max-depth`)?.value) || 5;
      const cfg = { max_traversal_depth: Math.max(1, Math.min(20, depth)) };
      if (hint) cfg.schema_hint = hint;
      if (relRaw) {
        cfg.allowed_rel_types = relRaw.split(',').map((s) => s.trim()).filter(Boolean);
      }
      return cfg;
    }

    function populateGraphForm(prefix, k) {
      const cfg = parseGraphConfig(k);
      const hintEl = document.getElementById(`${prefix}-graph-schema-hint`);
      if (hintEl) hintEl.value = cfg.schema_hint || '';
      const relEl = document.getElementById(`${prefix}-graph-rel-types`);
      if (relEl) relEl.value = Array.isArray(cfg.allowed_rel_types) ? cfg.allowed_rel_types.join(', ') : '';
      const depthEl = document.getElementById(`${prefix}-graph-max-depth`);
      if (depthEl) depthEl.value = String(cfg.max_traversal_depth ?? 5);
      const writeEl = document.getElementById(`${prefix}-graph-write-enabled`);
      if (writeEl) writeEl.checked = !!(k.graphWriteEnabled ?? k.graph_write_enabled);
    }

    let graphNodeNameById = {};

    function switchGraphTab(tab) {
      document.querySelectorAll('.graph-tab-panel').forEach((el) => el.classList.add('hidden'));
      document.getElementById(`detail-graph-${tab}`)?.classList.remove('hidden');
      document.querySelectorAll('.graph-tab-btn').forEach((btn) => {
        btn.classList.toggle('font-semibold', btn.dataset.graphTab === tab);
      });
      if (tab === 'nodes') loadGraphNodes();
      if (tab === 'edges') loadGraphEdges();
      if (tab === 'mutations') loadGraphMutations();
      if (tab === 'graphview') loadGraphView();
      if (tab === 'settings') loadExtractionConfig();
    }

    // ============================================================
    // Fase 4 (T4.6): Graph view (Cytoscape) + extraction config (settings)
    // ============================================================

    let graphCyInstance = null;

    async function loadGraphView() {
      const statsEl = document.getElementById('detail-graph-render-stats');
      if (statsEl) statsEl.textContent = 'Loading…';
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/render?max_nodes=200`, {
          credentials: 'include',
        });
        if (!res.ok) {
          if (statsEl) statsEl.textContent = `Error ${res.status}`;
          return;
        }
        const data = await res.json();
        renderCytoscape(data.nodes || [], data.edges || []);
        if (statsEl) {
          const trunc = data.truncated ? ' (truncated)' : '';
          statsEl.textContent = `${data.nodes.length} nodes · ${data.edges.length} edges${trunc}`;
        }
      } catch (err) {
        if (statsEl) statsEl.textContent = 'Network error';
        console.error('loadGraphView', err);
      }
    }

    function refreshGraphView() {
      loadGraphView();
    }

    function renderCytoscape(nodes, edges) {
      const container = document.getElementById('detail-graph-canvas');
      if (!container || typeof cytoscape === 'undefined') return;
      if (graphCyInstance) {
        graphCyInstance.destroy();
        graphCyInstance = null;
      }
      const cyNodes = nodes.map((n) => ({
        data: { id: n.id, label: n.name, kind: n.label, props: n.properties || {} },
      }));
      const cyEdges = edges.map((e) => ({
        data: { id: e.id, source: e.source, target: e.target, label: e.rel_type },
      }));
      graphCyInstance = cytoscape({
        container,
        elements: { nodes: cyNodes, edges: cyEdges },
        layout: { name: 'cose', animate: false, fit: true, padding: 30 },
        style: [
          { selector: 'node', style: { 'background-color': '#3b82f6', 'label': 'data(label)', 'color': '#0f172a', 'font-size': 10, 'text-wrap': 'wrap', 'text-max-width': 80 } },
          { selector: 'node[kind = "Person"]', style: { 'background-color': '#10b981' } },
          { selector: 'node[kind = "Organization"]', style: { 'background-color': '#f59e0b' } },
          { selector: 'node[kind = "Location"]', style: { 'background-color': '#ef4444' } },
          { selector: 'node[kind = "Concept"]', style: { 'background-color': '#8b5cf6' } },
          { selector: 'edge', style: { 'width': 1.2, 'line-color': '#94a3b8', 'target-arrow-color': '#94a3b8', 'target-arrow-shape': 'triangle', 'curve-style': 'bezier', 'label': 'data(label)', 'font-size': 8, 'color': '#475569' } },
        ],
        minZoom: 0.2,
        maxZoom: 3,
        wheelSensitivity: 0.2,
      });
      graphCyInstance.on('tap', 'node', (evt) => {
        const n = evt.target.data();
        alert(`${n.label} (${n.kind})\n\n` + JSON.stringify(n.props || {}, null, 2));
      });
    }

    let extractionConfigCache = null;

    async function loadExtractionConfig() {
      if (!currentKnowledgeId) return;
      const promptEl = document.getElementById('extraction-prompt');
      const entityEl = document.getElementById('extraction-entity-types');
      const relEl = document.getElementById('extraction-rel-types');
      const embedEl = document.getElementById('extraction-entity-embed');
      const statusEl = document.getElementById('extraction-save-status');
      if (statusEl) statusEl.textContent = 'Loading…';
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/extraction-config`, {
          credentials: 'include',
        });
        if (!res.ok) {
          if (statusEl) statusEl.textContent = `Error ${res.status}`;
          return;
        }
        const cfg = await res.json();
        extractionConfigCache = cfg;
        if (promptEl) promptEl.value = cfg.prompt_template || '';
        if (entityEl) entityEl.value = (cfg.allowed_entity_types || []).join(', ');
        if (relEl) relEl.value = (cfg.allowed_rel_types || []).join(', ');
        if (embedEl) embedEl.checked = !!cfg.entity_embedding_enabled;
        if (statusEl) statusEl.textContent = `Loaded (default prompt: ${cfg.default_prompt_length || '?'} chars).`;
      } catch (err) {
        if (statusEl) statusEl.textContent = 'Network error';
        console.error('loadExtractionConfig', err);
      }
    }

    async function saveExtractionConfig() {
      if (!currentKnowledgeId) return;
      const promptEl = document.getElementById('extraction-prompt');
      const entityEl = document.getElementById('extraction-entity-types');
      const relEl = document.getElementById('extraction-rel-types');
      const embedEl = document.getElementById('extraction-entity-embed');
      const statusEl = document.getElementById('extraction-save-status');
      if (statusEl) statusEl.textContent = 'Saving…';
      const body = {
        prompt_template: promptEl?.value || '',
        allowed_entity_types: (entityEl?.value || '').split(',').map((s) => s.trim()).filter(Boolean),
        allowed_rel_types: (relEl?.value || '').split(',').map((s) => s.trim()).filter(Boolean),
        entity_embedding_enabled: !!embedEl?.checked,
      };
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/extraction-config`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (!res.ok) {
          const err = await res.json().catch(() => ({}));
          if (statusEl) statusEl.textContent = `Error ${res.status}: ${err.error || ''}`;
          return;
        }
        if (statusEl) statusEl.textContent = 'Saved.';
      } catch (err) {
        if (statusEl) statusEl.textContent = 'Network error';
        console.error('saveExtractionConfig', err);
      }
    }

    async function resetExtractionPrompt() {
      const promptEl = document.getElementById('extraction-prompt');
      const statusEl = document.getElementById('extraction-prompt-status');
      if (promptEl) promptEl.value = '';
      if (statusEl) statusEl.textContent = 'Reset to default. Save to apply.';
    }

    async function testExtractionPrompt() {
      const text = window.prompt('Paste a chunk of text to test the extractor on:');
      if (!text) return;
      const statusEl = document.getElementById('extraction-prompt-status');
      if (statusEl) statusEl.textContent = 'Testing…';
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/extraction-config/test`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ text }),
        });
        if (!res.ok) {
          if (statusEl) statusEl.textContent = `Error ${res.status}`;
          return;
        }
        const data = await res.json();
        const preview = data.prompt_preview || '';
        const truncated = preview.length > 500 ? preview.slice(0, 500) + '…' : preview;
        if (statusEl) statusEl.textContent = `OK. ${data.warning || ''} Preview: ${truncated}`;
      } catch (err) {
        if (statusEl) statusEl.textContent = 'Network error';
        console.error('testExtractionPrompt', err);
      }
    }

    let graphSearchDebounce = null;
    function onGraphSearchInput() {
      if (graphSearchDebounce) clearTimeout(graphSearchDebounce);
      graphSearchDebounce = setTimeout(() => {
        const q = document.getElementById('detail-graph-search')?.value?.trim() || '';
        if (!q) {
          // Empty query: reload full render.
          loadGraphView();
          return;
        }
        // Highlight matching nodes (lexical only on the client side;
        // semantic ranking would need a server round-trip; the existing
        // /render endpoint + search_graph_nodes tool cover that).
        if (graphCyInstance) {
          const lc = q.toLowerCase();
          graphCyInstance.nodes().forEach((n) => {
            const hit = (n.data('label') || '').toLowerCase().includes(lc)
              || (n.data('kind') || '').toLowerCase().includes(lc);
            n.style('background-color', hit ? '#ef4444' : '#3b82f6');
            n.style('border-width', hit ? 2 : 0);
            n.style('border-color', '#0f172a');
          });
          const statsEl = document.getElementById('detail-graph-render-stats');
          if (statsEl) {
            const matches = graphCyInstance.nodes().filter((n) => (n.data('label') || '').toLowerCase().includes(lc));
            statsEl.textContent = `${matches.length} matches in current view`;
          }
        }
      }, 200);
    }

    function renderDetailGraphMeta(k) {
      const metaEl = document.getElementById('detail-graph-meta');
      const panel = document.getElementById('detail-graph-panel');
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'graph') {
        metaEl?.classList.add('hidden');
        panel?.classList.add('hidden');
        return;
      }
      const cfg = parseGraphConfig(k);
      const parts = [];
      if (cfg.schema_hint) parts.push('Schema: ' + cfg.schema_hint);
      if (Array.isArray(cfg.allowed_rel_types) && cfg.allowed_rel_types.length) {
        parts.push('Rel types: ' + cfg.allowed_rel_types.join(', '));
      }
      parts.push('Max depth: ' + (cfg.max_traversal_depth ?? 5));
      if (metaEl) {
        metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
        metaEl.classList.remove('hidden');
      }
      panel?.classList.remove('hidden');
      const writeEl = document.getElementById('detail-graph-write-enabled');
      if (writeEl) writeEl.checked = !!(k.graphWriteEnabled ?? k.graph_write_enabled);
      const nodes = k.nodeCount ?? k.node_count ?? 0;
      const edges = k.edgeCount ?? k.edge_count ?? 0;
      const countsEl = document.getElementById('detail-graph-counts');
      if (countsEl) countsEl.textContent = `${nodes} nodes · ${edges} edges`;
      switchGraphTab('nodes');
    }

    async function toggleGraphWriteEnabled() {
      if (!currentKnowledgeId) return;
      const enabled = document.getElementById('detail-graph-write-enabled')?.checked ?? false;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({
          name: currentKnowledge?.name || '',
          graph_write_enabled: enabled,
        }),
      });
      if (res.ok) {
        const k = await res.json();
        currentKnowledge = { ...currentKnowledge, ...k, graph_write_enabled: enabled, graphWriteEnabled: enabled };
        window.sofiaToast?.('Graph write setting updated', 'success');
      } else {
        window.sofiaToast?.('Failed to update graph settings', 'error');
      }
    }

    async function loadGraphNodes() {
      if (!currentKnowledgeId) return;
      const q = document.getElementById('detail-graph-node-search')?.value?.trim() || '';
      const url = q
        ? `/api/v1/knowledge/${currentKnowledgeId}/graph/nodes?q=${encodeURIComponent(q)}`
        : `/api/v1/knowledge/${currentKnowledgeId}/graph/nodes`;
      const res = await fetch(url, { credentials: 'include' });
      const tbody = document.getElementById('detail-graph-nodes-body');
      if (!tbody) return;
      if (!res.ok) {
        tbody.innerHTML = '<tr><td colspan="3" class="p-2 text-xs text-[var(--text-muted)]">Failed to load nodes</td></tr>';
        return;
      }
      const rows = await res.json();
      graphNodeNameById = {};
      (rows || []).forEach((n) => {
        graphNodeNameById[n.id] = n.name;
      });
      if (!rows?.length) {
        tbody.innerHTML = '<tr><td colspan="3" class="p-2 text-xs text-[var(--text-muted)]">No nodes yet</td></tr>';
        return;
      }
      tbody.innerHTML = rows
        .map(
          (n) => `<tr class="gm-table__tr">
            <td class="gm-table__td font-mono text-xs">${escapeHtml(n.name)}</td>
            <td class="gm-table__td text-xs">${escapeHtml(n.label || '')}</td>
            <td class="gm-table__td text-right">
              <button type="button" class="btn-ghost btn-sm text-[var(--danger)]" onclick="deleteGraphNode('${n.id}')">Delete</button>
            </td>
          </tr>`
        )
        .join('');
    }

    async function loadGraphEdges() {
      if (!currentKnowledgeId) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/edges`, { credentials: 'include' });
      const tbody = document.getElementById('detail-graph-edges-body');
      if (!tbody) return;
      if (!res.ok) {
        tbody.innerHTML = '<tr><td colspan="4" class="p-2 text-xs text-[var(--text-muted)]">Failed to load edges</td></tr>';
        return;
      }
      const rows = await res.json();
      if (!rows?.length) {
        tbody.innerHTML = '<tr><td colspan="4" class="p-2 text-xs text-[var(--text-muted)]">No edges yet</td></tr>';
        return;
      }
      tbody.innerHTML = rows
        .map((e) => {
          const src = graphNodeNameById[e.source_node_id || e.sourceNodeId] || (e.source_node_id || e.sourceNodeId || '').slice(0, 8);
          const tgt = graphNodeNameById[e.target_node_id || e.targetNodeId] || (e.target_node_id || e.targetNodeId || '').slice(0, 8);
          return `<tr class="gm-table__tr">
            <td class="gm-table__td font-mono text-xs">${escapeHtml(e.rel_type || e.relType || '')}</td>
            <td class="gm-table__td text-xs">${escapeHtml(src)}</td>
            <td class="gm-table__td text-xs">${escapeHtml(tgt)}</td>
            <td class="gm-table__td text-right">
              <button type="button" class="btn-ghost btn-sm text-[var(--danger)]" onclick="deleteGraphEdge('${e.id}')">Delete</button>
            </td>
          </tr>`;
        })
        .join('');
    }

    async function loadGraphMutations() {
      if (!currentKnowledgeId) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/mutations`, { credentials: 'include' });
      const tbody = document.getElementById('detail-graph-mutations-body');
      if (!tbody) return;
      if (!res.ok) {
        tbody.innerHTML = '<tr><td colspan="3" class="p-2 text-xs text-[var(--text-muted)]">Failed to load mutations</td></tr>';
        return;
      }
      const rows = await res.json();
      if (!rows?.length) {
        tbody.innerHTML = '<tr><td colspan="3" class="p-2 text-xs text-[var(--text-muted)]">No mutations yet</td></tr>';
        return;
      }
      tbody.innerHTML = rows
        .map((m) => {
          const created = pgTime(m.createdAt || m.created_at) || '—';
          const retry =
            (m.status || '') === 'failed'
              ? `<button type="button" class="btn-ghost btn-sm" onclick="retryGraphMutation('${m.id}')">Retry</button>`
              : '';
          return `<tr class="gm-table__tr">
            <td class="gm-table__td text-xs">${escapeHtml(m.status || '')}</td>
            <td class="gm-table__td text-xs">${escapeHtml(created)}</td>
            <td class="gm-table__td text-right">${retry}</td>
          </tr>`;
        })
        .join('');
    }

    function showGraphAddNodeForm() {
      document.getElementById('detail-graph-add-node')?.classList.remove('hidden');
      document.getElementById('detail-graph-new-name')?.focus();
    }

    function hideGraphAddNodeForm() {
      document.getElementById('detail-graph-add-node')?.classList.add('hidden');
      const nameEl = document.getElementById('detail-graph-new-name');
      if (nameEl) nameEl.value = '';
    }

    async function submitAddGraphNode() {
      const name = document.getElementById('detail-graph-new-name')?.value?.trim();
      if (!name) {
        window.sofiaToast?.('Node name required', 'error');
        return;
      }
      const label = document.getElementById('detail-graph-new-label')?.value?.trim() || 'Entity';
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/nodes`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ name, label }),
      });
      if (res.ok) {
        hideGraphAddNodeForm();
        window.sofiaToast?.('Node created', 'success');
        await loadGraphNodes();
        loadKnowledge();
      } else {
        const err = await res.json().catch(() => ({}));
        window.sofiaToast?.(err.error || 'Create failed', 'error');
      }
    }

    function showGraphAddEdgeForm() {
      document.getElementById('detail-graph-add-edge')?.classList.remove('hidden');
      document.getElementById('detail-graph-edge-rel')?.focus();
    }

    function hideGraphAddEdgeForm() {
      document.getElementById('detail-graph-add-edge')?.classList.add('hidden');
      ['detail-graph-edge-rel', 'detail-graph-edge-src', 'detail-graph-edge-tgt'].forEach((id) => {
        const el = document.getElementById(id);
        if (el) el.value = '';
      });
    }

    async function submitAddGraphEdge() {
      const relType = document.getElementById('detail-graph-edge-rel')?.value?.trim();
      const sourceNodeId = document.getElementById('detail-graph-edge-src')?.value?.trim();
      const targetNodeId = document.getElementById('detail-graph-edge-tgt')?.value?.trim();
      if (!relType || !sourceNodeId || !targetNodeId) {
        window.sofiaToast?.('rel_type, source and target required', 'error');
        return;
      }
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/edges`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ rel_type: relType, source_node_id: sourceNodeId, target_node_id: targetNodeId }),
      });
      if (res.ok) {
        hideGraphAddEdgeForm();
        window.sofiaToast?.('Edge created', 'success');
        await loadGraphEdges();
        loadKnowledge();
      } else {
        const err = await res.json().catch(() => ({}));
        window.sofiaToast?.(err.error || 'Create failed', 'error');
      }
    }

    async function deleteGraphNode(nodeId) {
      const ok = await window.sofiaConfirm?.({ message: 'Delete this node and its edges?', danger: true });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/nodes/${nodeId}`, {
        method: 'DELETE',
        credentials: 'include',
      });
      if (res.ok || res.status === 204) {
        await loadGraphNodes();
        loadKnowledge();
      }
    }

    async function deleteGraphEdge(edgeId) {
      const ok = await window.sofiaConfirm?.({ message: 'Delete this edge?', danger: true });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/edges/${edgeId}`, {
        method: 'DELETE',
        credentials: 'include',
      });
      if (res.ok || res.status === 204) {
        await loadGraphEdges();
        loadKnowledge();
      }
    }

    async function retryGraphMutation(mutationId) {
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/graph/mutations/${mutationId}/retry`, {
        method: 'POST',
        credentials: 'include',
      });
      if (res.ok) {
        window.sofiaToast?.('Mutation re-queued', 'success');
        loadGraphMutations();
      } else {
        window.sofiaToast?.('Retry failed', 'error');
      }
    }

    async function openDetail(id) {
      currentKnowledgeId = id;
      docListPage = 0;
      const docSearch = document.getElementById('detail-doc-search');
      if (docSearch) docSearch.value = '';
      const res = await fetch(`/api/v1/knowledge/${id}`, { credentials: 'include' });
      if (!res.ok) return;
      const k = await res.json();
      currentKnowledge = k;
      syncKnowledgeCardFromDetail(k);
      const st = k.sourceType || k.source_type || 'files';
      document.getElementById('detail-name').textContent = k.name;
      document.getElementById('detail-meta').textContent = pgField(k.description) || '';
      updateDetailStatusBadge(k);
      document.getElementById('detail-source').textContent =
        st === 's3' ? 'S3 prefix' : st === 'drive' ? 'Google Drive' : st === 'microsoft365' ? 'SharePoint' : st === 'git' ? 'Git' : st === 'web' ? 'Web crawl' : st === 'rss' ? 'RSS Feed' : st === 'graph' ? 'Graph memory' : 'Files';
      const count = k.documentCount ?? k.document_count ?? (k.documents || []).length;
      const countEl = document.getElementById('detail-doc-count');
      if (countEl) {
        if (st === 'graph') {
          const nodes = k.nodeCount ?? k.node_count ?? 0;
          const edges = k.edgeCount ?? k.edge_count ?? 0;
          countEl.textContent = `${nodes} nodes · ${edges} edges`;
        } else {
          countEl.textContent = `${count} file${count === 1 ? '' : 's'}`;
        }
      }
      const agentCount = k.agentCount ?? k.agent_count ?? 0;
      const agentEl = document.getElementById('detail-agent-count');
      if (agentEl) {
        if (agentCount > 0) {
          agentEl.textContent = `${agentCount} agent${agentCount === 1 ? '' : 's'}`;
          agentEl.classList.remove('hidden');
        } else {
          agentEl.classList.add('hidden');
        }
      }
      document.getElementById('detail-s3-actions').classList.toggle('hidden', st !== 's3');
      document.getElementById('detail-drive-actions').classList.toggle('hidden', st !== 'drive');
      document.getElementById('detail-m365-actions')?.classList.toggle('hidden', st !== 'microsoft365');
      document.getElementById('detail-git-actions').classList.toggle('hidden', st !== 'git');
      document.getElementById('detail-web-actions').classList.toggle('hidden', st !== 'web');
      document.getElementById('detail-rss-actions').classList.toggle('hidden', st !== 'rss');
      document.getElementById('detail-documents-section')?.classList.toggle('hidden', st === 'graph');
      document.getElementById('detail-reindex-btn')?.classList.toggle('hidden', st === 'graph');
      document.getElementById('detail-upload-zone').classList.toggle('hidden', st === 's3' || st === 'drive' || st === 'git' || st === 'web' || st === 'rss' || st === 'graph' || st === 'microsoft365');
      renderFormatHint('detail', st);
      renderDetailS3Meta(k);
      renderDetailDriveMeta(k);
      renderDetailM365Meta(k);
      renderDetailGitMeta(k);
      renderDetailWebMeta(k);
      renderDetailRSSMeta(k);
      renderDetailGraphMeta(k);
      renderDetailStorageMeta(k);
      openOverlayModal('detailModal');
      if (st === 'graph') {
        await loadGraphNodes();
      } else {
        await loadDocuments(id);
        await loadIndexRuns(id);
      }
      await loadFindings(id);
    }

    function closeDetailModal() {
      clearDocPoll();
      closeDocPreview();
      closeOverlayModal('detailModal');
      currentKnowledgeId = null;
      currentKnowledge = null;
      loadKnowledge();
    }

    document.getElementById('detail-file')?.addEventListener('change', async (e) => {
      const file = e.target.files?.[0];
      if (!file || !currentKnowledgeId) return;

      const btn = document.getElementById('detail-upload-btn');
      const spinner = document.getElementById('detail-upload-spinner');
      if (btn) btn.disabled = true;
      if (spinner) spinner.classList.remove('hidden');

      const fd = new FormData();
      fd.append('file', file);
      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/documents/upload`, {
          method: 'POST',
          body: fd,
          credentials: 'include',
        });
        if (res.ok) {
          const data = await res.json().catch(() => ({}));
          if (data.embedding_warning) {
            await window.sofiaConfirm?.({
              title: 'Embeddings failed',
              message:
                data.embedding_warning +
                ' The file is stored and the text is searchable via trigram fallback, but vector search will not work until the embedding model is fixed.',
              infoOnly: true,
              danger: true,
            });
          } else if (data.queued) {
            window.sofiaToast?.('Document queued for ingest', 'success');
          } else {
            window.sofiaToast?.('Document ingested', 'success');
          }
          await loadDocuments(currentKnowledgeId);
          loadKnowledge();
        } else {
          const err = await res.json().catch(() => ({}));
          const msg = typeof err.error === 'string' ? err.error : err.error || 'Upload failed';
          await window.sofiaConfirm?.({
            title: 'Upload failed',
            message: msg,
            infoOnly: true,
            danger: true,
          });
        }
      } catch (err) {
        await window.sofiaConfirm?.({
          title: 'Upload failed',
          message: err.message || 'Network error',
          infoOnly: true,
          danger: true,
        });
      } finally {
        if (btn) btn.disabled = false;
        if (spinner) spinner.classList.add('hidden');
      }
      e.target.value = '';
    });

    function renderDetailGitMeta(k) {
      const metaEl = document.getElementById('detail-git-meta');
      const progEl = document.getElementById('detail-git-sync-progress');
      const syncBtn = document.querySelector('#detail-git-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'git') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const mode = pgField(k.gitConnectionMode || k.git_connection_mode) || 'external_inline';
      parts.push('Connection: ' + mode);
      const repo = pgField(k.gitDisplayRepo || k.git_display_repo);
      if (repo) parts.push('Repository: ' + repo);
      const prefix = pgField(k.gitPathPrefix || k.git_path_prefix);
      if (prefix) parts.push('Path prefix: ' + prefix);
      const branch = pgField(k.gitBranch || k.git_branch);
      if (branch) parts.push('Branch: ' + branch);
      const sha = pgField(k.gitLastCommitSha || k.git_last_commit_sha);
      if (sha) parts.push('Last commit: ' + sha.slice(0, 12));
      const ds = pgField(k.gitDatasourceName || k.git_datasource_name);
      if (ds) parts.push('Datasource: ' + ds);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const last = pgTime(k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last sync: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');
      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) progEl.textContent = 'Indexing in progress…';
        else if (!progEl.textContent?.includes('Sync in progress')) progEl.textContent = '';
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    function renderDetailStorageMeta(k) {
      const metaEl = document.getElementById('detail-storage-meta');
      if (!metaEl) return;
      const stg = knowledgeStorageOf(k);
      const sourceBytes = stg.source_bytes ?? stg.sourceBytes ?? 0;
      const indexedBytes = stg.indexed_bytes ?? stg.indexedBytes ?? 0;
      if (sourceBytes <= 0 && indexedBytes <= 0) {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        return;
      }
      const extracted = stg.extracted_bytes ?? stg.extractedBytes ?? 0;
      const chunks = stg.chunks_bytes ?? stg.chunksBytes ?? 0;
      const vectors = stg.embeddings_bytes ?? stg.embeddingsBytes ?? 0;
      const chunkCount = stg.chunk_count ?? stg.chunkCount ?? 0;
      const embCount = stg.embedding_count ?? stg.embeddingCount ?? 0;
      const parts = [
        `<div><span class="text-[var(--text)]">Source files:</span> ${escapeHtml(formatStorageBytes(sourceBytes))}</div>`,
        `<div><span class="text-[var(--text)]">Indexed total:</span> ${escapeHtml(formatStorageBytes(indexedBytes))}</div>`,
        `<div class="opacity-80">↳ text ${escapeHtml(formatStorageBytes(extracted))} · chunks ${escapeHtml(formatStorageBytes(chunks))} (${chunkCount}) · vectors ${escapeHtml(formatStorageBytes(vectors))} (${embCount})</div>`,
      ];
      metaEl.innerHTML = parts.join('');
      metaEl.classList.remove('hidden');
    }

    function renderDetailWebMeta(k) {
      const metaEl = document.getElementById('detail-web-meta');
      const progEl = document.getElementById('detail-web-sync-progress');
      const syncBtn = document.querySelector('#detail-web-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'web') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const seeds = k.webSeedUrls || k.web_seed_urls;
      if (Array.isArray(seeds) && seeds.length) {
        parts.push('Seeds: ' + seeds.slice(0, 3).join(', ') + (seeds.length > 3 ? ` (+${seeds.length - 3} more)` : ''));
      }
      const sitemap = pgField(k.webSitemapUrl || k.web_sitemap_url);
      if (sitemap) parts.push('Sitemap: ' + sitemap);
      const domains = k.webAllowedDomains || k.web_allowed_domains;
      if (Array.isArray(domains) && domains.length) parts.push('Domains: ' + domains.join(', '));
      const depth = k.webMaxDepth ?? k.web_max_depth;
      if (depth != null) parts.push('Max depth: ' + depth);
      const pages = k.webMaxPages ?? k.web_max_pages;
      if (pages != null) parts.push('Max pages: ' + pages);
      const crawled = k.webPageCount ?? k.web_page_count;
      if (crawled != null) parts.push('Pages indexed: ' + crawled);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const last = pgTime(k.webLastCrawlAt || k.web_last_crawl_at || k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last crawl: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');
      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) progEl.textContent = 'Crawl in progress…';
        else if (!progEl.textContent?.includes('Crawl in progress')) progEl.textContent = '';
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    function renderDetailDriveMeta(k) {
      const metaEl = document.getElementById('detail-drive-meta');
      const progEl = document.getElementById('detail-drive-sync-progress');
      const syncBtn = document.querySelector('#detail-drive-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'drive') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const mode = pgField(k.driveConnectionMode || k.drive_connection_mode) || 'external_inline';
      parts.push('Connection: ' + mode);
      const folder = pgField(k.driveFolderId || k.drive_folder_id);
      if (folder) parts.push('Folder ID: ' + folder);
      const ds = pgField(k.driveDatasourceName || k.drive_datasource_name);
      if (ds) parts.push('Datasource: ' + ds);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const last = pgTime(k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last sync: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');
      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) {
          progEl.textContent = 'Indexing in progress…';
        } else if (!progEl.textContent?.includes('Sync in progress')) {
          progEl.textContent = '';
        }
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    function renderDetailM365Meta(k) {
      const metaEl = document.getElementById('detail-m365-meta');
      const progEl = document.getElementById('detail-m365-sync-progress');
      const syncBtn = document.querySelector('#detail-m365-actions button');
      if (!metaEl) return;
      const st = k.sourceType || k.source_type || 'files';
      if (st !== 'microsoft365') {
        metaEl.classList.add('hidden');
        metaEl.innerHTML = '';
        if (progEl) progEl.textContent = '';
        if (syncBtn) syncBtn.disabled = false;
        return;
      }
      const parts = [];
      const mode = pgField(k.microsoft365ConnectionMode || k.microsoft365_connection_mode) || 'external_inline';
      parts.push('Connection: ' + mode);
      const host = pgField(k.microsoft365SiteHostname || k.microsoft365_site_hostname);
      if (host) parts.push('Site: ' + host);
      const sitePath = pgField(k.microsoft365SitePath || k.microsoft365_site_path);
      if (sitePath) parts.push('Site path: ' + sitePath);
      const folder = pgField(k.microsoft365FolderPath || k.microsoft365_folder_path);
      if (folder) parts.push('Folder: ' + folder);
      const pattern = pgField(k.microsoft365FilePattern || k.microsoft365_file_pattern) || '*';
      parts.push('Pattern: ' + pattern);
      const rec = k.microsoft365Recursive ?? k.microsoft365_recursive;
      parts.push('Recursive: ' + (rec ? 'yes' : 'no'));
      const ds = pgField(k.microsoft365DatasourceName || k.microsoft365_datasource_name);
      if (ds) parts.push('Datasource: ' + ds);
      const sched = pgField(k.syncSchedule || k.sync_schedule);
      parts.push('Schedule: ' + formatSyncSchedule(sched));
      const last = pgTime(k.lastSyncedAt || k.last_synced_at);
      if (last) parts.push('Last sync: ' + last);
      const err = pgField(k.lastError || k.last_error);
      if (err) parts.push('Last error: ' + err);
      metaEl.innerHTML = parts.map((p) => '<div>' + escapeHtml(p) + '</div>').join('');
      metaEl.classList.remove('hidden');
      const indexing = knowledgeIndexActive(k);
      if (progEl) {
        if (indexing) progEl.textContent = 'Indexing in progress…';
        else if (!progEl.textContent?.includes('Sync in progress')) progEl.textContent = '';
      }
      if (syncBtn) syncBtn.disabled = indexing;
    }

    async function syncMicrosoft365() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Sync SharePoint',
        message: 'Import files from SharePoint and reindex?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-microsoft365`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        if (data.requeued) {
          window.sofiaToast?.('SharePoint sync queued in background', 'success');
          const prog = document.getElementById('detail-m365-sync-progress');
          if (prog) prog.textContent = 'Sync in progress…';
        } else {
          window.sofiaToast?.('SharePoint sync started', 'success');
        }
        await loadDocuments(currentKnowledgeId);
        loadKnowledge();
        await openDetail(currentKnowledgeId);
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Sync failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Sync failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    async function syncDrive() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Sync Drive',
        message: 'Import files from Google Drive and reindex?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-drive`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        if (data.requeued) {
          window.sofiaToast?.('Drive sync queued in background', 'success');
          const prog = document.getElementById('detail-drive-sync-progress');
          if (prog) prog.textContent = 'Sync in progress…';
        } else {
          window.sofiaToast?.(
            `Imported ${data.imported || 0}, skipped ${data.skipped || 0}, enqueued ${data.enqueued || 0}`,
            'success'
          );
        }
        await loadDocuments(currentKnowledgeId);
        loadKnowledge();
        await openDetail(currentKnowledgeId);
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Sync failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Sync failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    async function syncWeb() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Crawl website',
        message: 'Fetch pages from the configured seeds and reindex?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-web`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        closeDetailModal();
        if (data.requeued) {
          window.sofiaToast?.('Web crawl queued in background', 'success');
        } else {
          window.sofiaToast?.(
            `Imported ${data.imported || 0}, skipped ${data.skipped || 0}, enqueued ${data.enqueued || 0}`,
            'success'
          );
        }
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Crawl failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Crawl failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    async function syncGit() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Sync Git',
        message: 'Clone the repository and import syncable files?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-git`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        if (data.requeued) {
          window.sofiaToast?.('Git sync queued in background', 'success');
          const prog = document.getElementById('detail-git-sync-progress');
          if (prog) prog.textContent = 'Sync in progress…';
        } else {
          window.sofiaToast?.(
            `Imported ${data.imported || 0}, skipped ${data.skipped || 0}, enqueued ${data.enqueued || 0}`,
            'success'
          );
        }
        await loadDocuments(currentKnowledgeId);
        loadKnowledge();
        await openDetail(currentKnowledgeId);
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Sync failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Sync failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    async function syncS3() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Sync S3',
        message: 'Import objects from the configured prefix and reindex?',
      });
      if (!ok) return;
      const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/sync-s3`, {
        method: 'POST',
        credentials: 'include',
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        if (data.requeued) {
          window.sofiaToast?.('S3 sync queued in background', 'success');
          const prog = document.getElementById('detail-sync-progress');
          if (prog) prog.textContent = 'Sync in progress…';
        } else {
          window.sofiaToast?.(
            `Imported ${data.imported || 0}, skipped ${data.skipped || 0}, enqueued ${data.enqueued || 0}`,
            'success'
          );
        }
        await loadDocuments(currentKnowledgeId);
        loadKnowledge();
        await openDetail(currentKnowledgeId);
      } else {
        const title = res.status === 409 ? 'Index in progress' : 'Sync failed';
        await window.sofiaConfirm?.({
          title,
          message: data.error || 'Sync failed',
          infoOnly: true,
          danger: true,
        });
      }
    }

    async function loadEmbeddingLLMsInto(selectId, currentId) {
      const sel = document.getElementById(selectId);
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/llm?type=embeddings', { credentials: 'include' });
        if (!res.ok) throw new Error('fetch failed');
        const llms = await res.json();
        const enabled = (llms || []).filter((l) => l.enabled !== false);
        if (enabled.length === 0) {
          sel.innerHTML = '<option value="">No embedding models — add one in LLMs</option>';
          return;
        }
        const cur = currentId || '';
        sel.innerHTML =
          '<option value="">Select embedding model…</option>' +
          enabled
            .map((l) => {
              const label = `${l.name} (${l.provider}/${l.modelName || l.model_name || 'model'})`;
              const isSelected = l.id === cur ? ' selected' : '';
              return `<option value="${l.id}"${isSelected}>${escapeHtml(label)}</option>`;
            })
            .join('');
      } catch (_e) {
        sel.innerHTML = '<option value="">Could not load embedding models</option>';
      }
    }

    function parseS3InlineConfig(k) {
      let raw = k?.s3InlineConfig ?? k?.s3_inline_config;
      if (!raw) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) {
        return {
          aws_access_key_id: raw.aws_access_key_id ?? raw.awsAccessKeyId ?? '',
          aws_secret_access_key: raw.aws_secret_access_key ?? raw.awsSecretAccessKey ?? '',
          aws_region: raw.aws_region ?? raw.awsRegion ?? '',
          endpoint_url: raw.endpoint_url ?? raw.endpointUrl ?? '',
          bucket_name: raw.bucket_name ?? raw.bucketName ?? '',
          path_prefix: raw.path_prefix ?? raw.pathPrefix ?? '',
        };
      }
      if (typeof raw === 'string') {
        try {
          return JSON.parse(atob(raw.replace(/\s/g, '')));
        } catch (_e1) {
          try {
            return JSON.parse(raw);
          } catch (_e2) {
            return {};
          }
        }
      }
      return {};
    }

    function s3ConnectionModeLabel(mode) {
      switch ((mode || '').toLowerCase()) {
        case 'platform':
          return 'GratiaMesh S3 (platform)';
        case 'external_datasource':
          return 'External S3 (saved datasource)';
        case 'external_inline':
          return 'External S3 (credentials)';
        default:
          return mode || '—';
      }
    }

    function driveConnectionModeLabel(mode) {
      switch ((mode || '').toLowerCase()) {
        case 'external_datasource':
          return 'External Drive (saved datasource)';
        case 'external_inline':
          return 'External Drive (service account credentials)';
        default:
          return mode || '—';
      }
    }

    function gitConnectionModeLabel(mode) {
      switch ((mode || '').toLowerCase()) {
        case 'external_datasource':
          return 'External Git (saved datasource)';
        case 'external_inline':
          return 'External Git (credentials)';
        default:
          return mode || '—';
      }
    }

    function buildWebProbePayloadFromPrefix(prefix) {
      const seedsRaw = document.getElementById(`${prefix}-web-seeds`)?.value || '';
      const seed_urls = seedsRaw
        .split(/\n/)
        .map((s) => s.trim())
        .filter(Boolean);
      const domainsRaw = document.getElementById(`${prefix}-web-domains`)?.value?.trim() || '';
      const allowed_domains = domainsRaw
        ? domainsRaw.split(',').map((s) => s.trim()).filter(Boolean)
        : [];
      const maxDepth = parseInt(document.getElementById(`${prefix}-web-max-depth`)?.value || '2', 10);
      const maxPages = parseInt(document.getElementById(`${prefix}-web-max-pages`)?.value || '500', 10);
      const cfg = {
        seed_urls,
        sitemap_url: document.getElementById(`${prefix}-web-sitemap`)?.value?.trim() || '',
        max_depth: Number.isFinite(maxDepth) ? maxDepth : 2,
        max_pages: Number.isFinite(maxPages) ? maxPages : 500,
      };
      if (allowed_domains.length) cfg.allowed_domains = allowed_domains;
      return { web_inline_config: cfg };
    }

    function applyEditScheduleMinFor(selId, hintId, lastSecs) {
      const sel = document.getElementById(selId);
      const hint = document.getElementById(hintId);
      if (!sel) return;
      SYNC_SCHEDULE_PRESETS.forEach((p) => {
        const opt = sel.querySelector(`option[value="${CSS.escape(p.value)}"]`);
        if (!opt) return;
        opt.disabled = p.secs > 0 && lastSecs > 0 && p.secs < lastSecs;
      });
      if (hint) {
        if (lastSecs > 0) {
          hint.textContent =
            'Minimum schedule based on last full index: ' + formatDurationSecs(lastSecs);
          hint.classList.remove('hidden');
        } else {
          hint.classList.add('hidden');
          hint.textContent = '';
        }
      }
    }

    function populateEditWebFields(k) {
      const st = k.sourceType || k.source_type || 'files';
      const wrap = document.getElementById('edit-web-fields');
      if (wrap) wrap.classList.toggle('hidden', st !== 'web');
      if (st !== 'web') return;

      const cfg = parseWebInlineConfig(k);
      const seeds = cfg.seed_urls ?? cfg.seedUrls ?? [];
      document.getElementById('edit-web-seeds').value = Array.isArray(seeds) ? seeds.join('\n') : '';
      document.getElementById('edit-web-sitemap').value = cfg.sitemap_url ?? cfg.sitemapUrl ?? '';
      const domains = cfg.allowed_domains ?? cfg.allowedDomains ?? [];
      document.getElementById('edit-web-domains').value = Array.isArray(domains) ? domains.join(', ') : '';
      document.getElementById('edit-web-max-depth').value = String(cfg.max_depth ?? cfg.maxDepth ?? 2);
      document.getElementById('edit-web-max-pages').value = String(cfg.max_pages ?? cfg.maxPages ?? 500);

      const schedSel = document.getElementById('edit-web-schedule');
      if (schedSel) schedSel.value = pgField(k.syncSchedule || k.sync_schedule);
      applyEditScheduleMinFor(
        'edit-web-schedule',
        'edit-web-schedule-hint',
        Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0,
      );
      const stEl = document.getElementById('edit-web-probe-status');
      if (stEl) stEl.textContent = '';
      document.getElementById('edit-web-preview')?.classList.add('hidden');
    }

    function populateEditGitFields(k) {
      const st = k.sourceType || k.source_type || 'files';
      const wrap = document.getElementById('edit-git-fields');
      if (wrap) wrap.classList.toggle('hidden', st !== 'git');
      if (st !== 'git') return;

      const mode = pgField(k.gitConnectionMode || k.git_connection_mode) || 'external_inline';
      const modeLabel = document.getElementById('edit-git-mode-label');
      if (modeLabel) modeLabel.textContent = gitConnectionModeLabel(mode);

      document.getElementById('edit-git-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('edit-git-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');

      if (mode === 'external_inline') {
        const cfg = parseGitInlineConfig(k);
        document.getElementById('edit-git-repo-url').value = cfg.repo_url || '';
        document.getElementById('edit-git-user-name').value = cfg.user_name || '';
        document.getElementById('edit-git-user-pat').value = '';
      } else if (mode === 'external_datasource') {
        resolveDatasourceName(k.datasourceId ?? k.datasource_id).then((name) => {
          const el = document.getElementById('edit-git-datasource-name');
          if (el) el.textContent = name;
        });
      }

      document.getElementById('edit-git-path-prefix').value =
        pgField(k.gitPathPrefix || k.git_path_prefix) || '';
      document.getElementById('edit-git-branch').value = pgField(k.gitBranch || k.git_branch) || '';

      const schedSel = document.getElementById('edit-git-schedule');
      if (schedSel) schedSel.value = pgField(k.syncSchedule || k.sync_schedule);
      applyEditScheduleMinFor(
        'edit-git-schedule',
        'edit-git-schedule-hint',
        Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0,
      );
      const stEl = document.getElementById('edit-git-probe-status');
      if (stEl) stEl.textContent = '';
      document.getElementById('edit-git-preview')?.classList.add('hidden');
    }

    function buildEditWebPayload() {
      const body = buildWebProbePayloadFromPrefix('edit');
      body.sync_schedule = document.getElementById('edit-web-schedule')?.value ?? '';
      return body;
    }

    function buildEditGitPayload(mode) {
      const payload = {
        git_path_prefix: document.getElementById('edit-git-path-prefix')?.value?.trim() ?? '',
        git_branch: document.getElementById('edit-git-branch')?.value?.trim() ?? '',
        sync_schedule: document.getElementById('edit-git-schedule')?.value ?? '',
      };
      if (mode === 'external_inline') {
        const pat = document.getElementById('edit-git-user-pat')?.value || '';
        const inline = {
          repo_url: document.getElementById('edit-git-repo-url')?.value?.trim() || '',
          user_name: document.getElementById('edit-git-user-name')?.value?.trim() || '',
        };
        if (pat) inline.user_pat = pat;
        const hasPatch =
          inline.repo_url || inline.user_name || inline.user_pat;
        if (hasPatch) payload.git_inline_config = inline;
      }
      return payload;
    }

    async function probeEditWebConnection() {
      const payload = buildWebProbePayloadFromPrefix('edit');
      const st = document.getElementById('edit-web-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/web-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          return;
        }
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('edit-web-preview');
        const ul = document.getElementById('edit-web-preview-urls');
        if (prev && ul && data.sample) {
          const items = data.sample.sample_urls || [];
          ul.innerHTML = items.map((u) => `<li>${escapeHtml(u)}</li>`).join('');
          if (data.sample.title) {
            ul.innerHTML = `<li class="text-[var(--text)]">${escapeHtml(data.sample.title)}</li>` + ul.innerHTML;
          }
          prev.classList.remove('hidden');
        }
      } catch (e) {
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
    }

    async function probeEditGitConnection() {
      const mode = pgField(currentKnowledge?.gitConnectionMode || currentKnowledge?.git_connection_mode) || 'external_inline';
      const payload = {
        git_connection_mode: mode,
        git_path_prefix: document.getElementById('edit-git-path-prefix')?.value?.trim() || '',
        git_branch: document.getElementById('edit-git-branch')?.value?.trim() || '',
      };
      if (mode === 'external_datasource') {
        payload.datasource_id = datasourceIdFromKnowledge(currentKnowledge);
      } else {
        const pat = document.getElementById('edit-git-user-pat')?.value || '';
        payload.git_inline_config = {
          repo_url: document.getElementById('edit-git-repo-url')?.value?.trim() || '',
          user_name: document.getElementById('edit-git-user-name')?.value?.trim() || '',
          user_pat: pat,
        };
      }
      const st = document.getElementById('edit-git-probe-status');
      if (st) {
        st.textContent = 'Testing…';
        st.style.color = 'var(--text-muted)';
      }
      try {
        const res = await fetch('/api/v1/knowledge/git-probe', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.ok) {
          if (st) {
            st.textContent = data.message || 'Connection failed';
            st.style.color = 'var(--danger)';
          }
          return;
        }
        if (st) {
          st.textContent = data.message || 'Connected';
          st.style.color = 'var(--success)';
        }
        const prev = document.getElementById('edit-git-preview');
        const ul = document.getElementById('edit-git-preview-names');
        if (prev && ul && data.sample) {
          const items = data.sample.sample_names || data.sample.sampleNames || [];
          ul.innerHTML = items.map((n) => `<li>${escapeHtml(n)}</li>`).join('');
          if (data.sample.truncated) ul.innerHTML += '<li class="text-[var(--text-muted)]">… more files</li>';
          prev.classList.remove('hidden');
        }
      } catch (e) {
        if (st) {
          st.textContent = e.message || 'Probe failed';
          st.style.color = 'var(--danger)';
        }
      }
    }

    function parseDriveInlineConfig(k) {
      let raw = k?.driveInlineConfig ?? k?.drive_inline_config;
      if (!raw) return {};
      let cfg = raw;
      if (typeof raw === 'string') {
        try {
          cfg = JSON.parse(raw);
        } catch (_e) {
          return {};
        }
      }
      const sa = cfg.service_account_json ?? cfg.serviceAccountJson ?? {};
      return typeof sa === 'object' && sa ? sa : {};
    }

    function fillEditDriveServiceAccount(sa) {
      for (const k of DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-edit-drive-sa-key="${k}"]`);
        if (el) el.value = sa[k] ? String(sa[k]) : '';
      }
    }

    function collectEditDriveServiceAccount() {
      const sa = {};
      for (const k of DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-edit-drive-sa-key="${k}"]`);
        sa[k] = el ? String(el.value || '').trim() : '';
      }
      return sa;
    }

    async function resolveDatasourceName(datasourceId) {
      if (!datasourceId) return '—';
      const id = typeof datasourceId === 'object' ? datasourceId.UUID || datasourceId.uuid : datasourceId;
      if (!id) return '—';
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return String(id);
        const rows = await res.json();
        const row = (rows || []).find((d) => String(d.id) === String(id));
        return row ? row.name : String(id);
      } catch (_e) {
        return String(id);
      }
    }

    function populateEditDriveFields(k) {
      const st = k.sourceType || k.source_type || 'files';
      const wrap = document.getElementById('edit-drive-fields');
      if (wrap) wrap.classList.toggle('hidden', st !== 'drive');
      if (st !== 'drive') return;

      const mode = pgField(k.driveConnectionMode || k.drive_connection_mode) || 'external_inline';
      const modeLabel = document.getElementById('edit-drive-mode-label');
      if (modeLabel) modeLabel.textContent = driveConnectionModeLabel(mode);

      document.getElementById('edit-drive-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('edit-drive-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');

      if (mode === 'external_inline') {
        fillEditDriveServiceAccount(parseDriveInlineConfig(k));
        const pk = document.querySelector('[data-edit-drive-sa-key="private_key"]');
        if (pk) pk.value = '';
      } else if (mode === 'external_datasource') {
        resolveDatasourceName(k.datasourceId ?? k.datasource_id).then((name) => {
          const el = document.getElementById('edit-drive-datasource-name');
          if (el) el.textContent = name;
        });
      }

      const folderEl = document.getElementById('edit-drive-folder');
      if (folderEl) folderEl.value = pgField(k.driveFolderId || k.drive_folder_id) || '';

      const schedSel = document.getElementById('edit-drive-schedule');
      const curSched = pgField(k.syncSchedule || k.sync_schedule);
      if (schedSel) schedSel.value = curSched;
      applyEditDriveScheduleMin(Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0);
      renderFormatHint('edit-drive', 'drive');
    }

    function applyEditDriveScheduleMin(lastSecs) {
      const sel = document.getElementById('edit-drive-schedule');
      const hint = document.getElementById('edit-drive-schedule-hint');
      if (!sel) return;
      SYNC_SCHEDULE_PRESETS.forEach((p) => {
        const opt = sel.querySelector(`option[value="${CSS.escape(p.value)}"]`);
        if (!opt) return;
        opt.disabled = p.secs > 0 && lastSecs > 0 && p.secs < lastSecs;
      });
      if (hint) {
        if (lastSecs > 0) {
          hint.textContent =
            'Minimum schedule based on last full index: ' + formatDurationSecs(lastSecs);
          hint.classList.remove('hidden');
        } else {
          hint.classList.add('hidden');
          hint.textContent = '';
        }
      }
    }

    function buildEditDrivePayload(mode) {
      const payload = {
        drive_folder_id: document.getElementById('edit-drive-folder')?.value?.trim() ?? '',
        sync_schedule: document.getElementById('edit-drive-schedule')?.value ?? '',
      };
      if (mode === 'external_inline') {
        const sa = collectEditDriveServiceAccount();
        const hasPatch = DRIVE_SA_KEYS.some((k) => k !== 'private_key' && sa[k]) || sa.private_key;
        if (hasPatch) {
          payload.drive_inline_config = { service_account_json: sa };
        }
      }
      return payload;
    }

    function populateEditS3Fields(k) {
      const st = k.sourceType || k.source_type || 'files';
      const wrap = document.getElementById('edit-s3-fields');
      if (wrap) wrap.classList.toggle('hidden', st !== 's3');
      if (st !== 's3') return;

      const mode = pgField(k.s3ConnectionMode || k.s3_connection_mode) || 'platform';
      const modeLabel = document.getElementById('edit-s3-mode-label');
      if (modeLabel) modeLabel.textContent = s3ConnectionModeLabel(mode);

      document.getElementById('edit-s3-platform')?.classList.toggle('hidden', mode !== 'platform');
      document.getElementById('edit-s3-inline')?.classList.toggle('hidden', mode !== 'external_inline');
      document.getElementById('edit-s3-datasource')?.classList.toggle('hidden', mode !== 'external_datasource');

      const cfg = parseS3InlineConfig(k);
      const prefix =
        pgField(k.s3Prefix || k.s3_prefix) ||
        pgField(k.s3DisplayPrefix || k.s3_display_prefix) ||
        cfg.path_prefix ||
        '';
      const bucket =
        pgField(k.s3Bucket || k.s3_bucket) ||
        pgField(k.s3DisplayBucket || k.s3_display_bucket) ||
        cfg.bucket_name ||
        '';

      if (mode === 'platform') {
        const bEl = document.getElementById('edit-s3-bucket');
        const pEl = document.getElementById('edit-s3-prefix');
        if (bEl) bEl.value = bucket;
        if (pEl) pEl.value = prefix;
      } else if (mode === 'external_inline') {
        const set = (id, val) => {
          const el = document.getElementById(id);
          if (el) el.value = val || '';
        };
        set('edit-s3-ak', cfg.aws_access_key_id);
        set('edit-s3-sk', '');
        set('edit-s3-region', cfg.aws_region || 'us-east-1');
        set('edit-s3-endpoint', cfg.endpoint_url);
        set('edit-s3-bucket-ext', cfg.bucket_name || bucket);
        set('edit-s3-prefix-ext', prefix);
      } else if (mode === 'external_datasource') {
        const pEl = document.getElementById('edit-s3-prefix-ds');
        if (pEl) pEl.value = prefix;
        const dsRaw = k.datasourceId ?? k.datasource_id;
        resolveDatasourceName(dsRaw).then((name) => {
          const el = document.getElementById('edit-s3-datasource-name');
          if (el) el.textContent = name;
        });
      }

      const schedSel = document.getElementById('edit-s3-schedule');
      const curSched = pgField(k.syncSchedule || k.sync_schedule);
      if (schedSel) schedSel.value = curSched;
      applyEditScheduleMin(Number(k.lastIndexDurationSecs ?? k.last_index_duration_secs) || 0);
      renderFormatHint('edit', 's3');
    }

    function buildEditS3Payload(mode) {
      const payload = {};
      if (mode === 'platform') {
        payload.s3_bucket = document.getElementById('edit-s3-bucket')?.value?.trim() || '';
        payload.s3_prefix = document.getElementById('edit-s3-prefix')?.value?.trim() || '';
      } else if (mode === 'external_inline') {
        const sk = document.getElementById('edit-s3-sk')?.value || '';
        const inline = {
          aws_access_key_id: document.getElementById('edit-s3-ak')?.value?.trim() || '',
          aws_region: document.getElementById('edit-s3-region')?.value?.trim() || 'us-east-1',
          endpoint_url: document.getElementById('edit-s3-endpoint')?.value?.trim() || '',
          bucket_name: document.getElementById('edit-s3-bucket-ext')?.value?.trim() || '',
          path_prefix: document.getElementById('edit-s3-prefix-ext')?.value?.trim() || '',
        };
        if (sk) inline.aws_secret_access_key = sk;
        payload.s3_inline_config = inline;
        payload.s3_prefix = inline.path_prefix;
      } else if (mode === 'external_datasource') {
        payload.s3_prefix = document.getElementById('edit-s3-prefix-ds')?.value?.trim() || '';
      }
      payload.sync_schedule = document.getElementById('edit-s3-schedule')?.value ?? '';
      return payload;
    }

    function applyEditScheduleMin(lastSecs) {
      const sel = document.getElementById('edit-s3-schedule');
      const hint = document.getElementById('edit-s3-schedule-hint');
      if (!sel) return;
      SYNC_SCHEDULE_PRESETS.forEach((p) => {
        const opt = sel.querySelector(`option[value="${CSS.escape(p.value)}"]`);
        if (!opt) return;
        opt.disabled = p.secs > 0 && lastSecs > 0 && p.secs < lastSecs;
      });
      if (hint) {
        if (lastSecs > 0) {
          hint.textContent =
            'Minimum schedule based on last full index: ' + formatDurationSecs(lastSecs);
          hint.classList.remove('hidden');
        } else {
          hint.classList.add('hidden');
          hint.textContent = '';
        }
      }
    }

    function clearEditSaveError() {
      const el = document.getElementById('edit-save-error');
      if (!el) return;
      el.textContent = '';
      el.classList.add('hidden');
    }

    function showEditSaveError(message) {
      const el = document.getElementById('edit-save-error');
      if (el) {
        el.textContent = message;
        el.classList.remove('hidden');
      }
      window.sofiaToast?.(message, 'error');
    }

    function closeEditModal() {
      clearEditSaveError();
      closeOverlayModal('editModal');
      if (currentKnowledgeId) openOverlayModal('detailModal');
    }

    async function openEditModal() {
      if (!currentKnowledge) return;
      clearEditSaveError();
      const k = currentKnowledge;
      document.getElementById('edit-name').value = k.name || '';
      document.getElementById('edit-desc').value = pgField(k.description) || '';
      populateEditS3Fields(k);
      populateEditDriveFields(k);
      populateEditGitFields(k);
      populateEditWebFields(k);
      const st = k.sourceType || k.source_type || 'files';
      document.getElementById('edit-graph-fields')?.classList.toggle('hidden', st !== 'graph');
      document.getElementById('edit-embedding-wrap')?.classList.toggle('hidden', st === 'graph');
      const embSel = document.getElementById('edit-embedding-llm');
      if (embSel) embSel.required = st !== 'graph';
      if (st === 'graph') populateGraphForm('edit', k);
      // extraction_mode (Fase 1): default to 'inherit' if the row predates the column.
      const extractionModeSel = document.getElementById('edit-extraction-mode');
      if (extractionModeSel) {
        const current = k.extractionMode || k.extraction_mode || 'inherit';
        extractionModeSel.value = current;
        updateExtractionModeHint('edit');
      }
      const extractionOCRSel = document.getElementById('edit-extraction-ocr-mode');
      if (extractionOCRSel) {
        extractionOCRSel.value = k.extractionOcrMode || k.extraction_ocr_mode || 'inherit';
      }
      const discoveryProfileSel = document.getElementById('edit-discovery-profile');
      if (discoveryProfileSel) {
        discoveryProfileSel.value = k.discoveryProfile || k.discovery_profile || 'off';
      }
      const currentLlm = k.embeddingLlmId || k.embedding_llm_id || '';
      const llmId =
        currentLlm && typeof currentLlm === 'object'
          ? currentLlm.Valid === false
            ? ''
            : String(currentLlm.UUID || '')
          : String(currentLlm || '');
      closeOverlayModal('detailModal');
      openOverlayModal('editModal');
      if (st !== 'graph') {
        await loadEmbeddingLLMsInto('edit-embedding-llm', llmId);
      }
    }

    async function saveEdit() {
      if (!currentKnowledgeId) return;
      clearEditSaveError();
      const name = document.getElementById('edit-name').value.trim();
      const desc = document.getElementById('edit-desc').value.trim();
      const embeddingLlmId = document.getElementById('edit-embedding-llm')?.value?.trim() || '';
      const st = currentKnowledge?.sourceType || currentKnowledge?.source_type || 'files';
      if (!name) {
        showEditSaveError('Name is required');
        return;
      }
      if (st !== 'graph' && !embeddingLlmId) {
        showEditSaveError('Select an embedding model');
        return;
      }
      const prevLlmRaw = currentKnowledge?.embeddingLlmId || currentKnowledge?.embedding_llm_id || '';
      const prevLlmId =
        prevLlmRaw && typeof prevLlmRaw === 'object'
          ? prevLlmRaw.Valid === false
            ? ''
            : String(prevLlmRaw.UUID || '')
          : String(prevLlmRaw || '');
      const willReindex = st !== 'graph' && embeddingLlmId !== prevLlmId;

      const btn = document.getElementById('edit-save-btn');
      const prevText = btn?.textContent;
      if (btn) {
        btn.disabled = true;
        btn.textContent = willReindex ? 'Saving & reindexing…' : 'Saving…';
      }
      if (willReindex) markKnowledgeProcessingOptimistic('reindex');

      try {
        const payload = {
          name,
          description: desc,
        };
        if (st !== 'graph') {
          payload.embedding_llm_id = embeddingLlmId;
        }
        // extraction_mode override (Fase 1). Only send when it actually
        // changes — omitting it keeps the row untouched on the server.
        const extractionSel = document.getElementById('edit-extraction-mode');
        if (extractionSel) {
          const prevMode = (currentKnowledge?.extractionMode || currentKnowledge?.extraction_mode || 'inherit');
          const newMode = extractionSel.value || 'inherit';
          if (newMode !== prevMode) {
            payload.extraction_mode = newMode;
          }
        }
        const extractionOCRSel = document.getElementById('edit-extraction-ocr-mode');
        if (extractionOCRSel) {
          const prevOCR = (currentKnowledge?.extractionOcrMode || currentKnowledge?.extraction_ocr_mode || 'inherit');
          const newOCR = extractionOCRSel.value || 'inherit';
          if (newOCR !== prevOCR) {
            payload.extraction_ocr_mode = newOCR;
          }
        }
        const discoveryProfileSel = document.getElementById('edit-discovery-profile');
        if (discoveryProfileSel) {
          const prevDisc = (currentKnowledge?.discoveryProfile || currentKnowledge?.discovery_profile || 'off');
          const newDisc = discoveryProfileSel.value || 'off';
          if (newDisc !== prevDisc) {
            payload.discovery_profile = newDisc;
          }
        }
        if (st === 'graph') {
          payload.graph_write_enabled = document.getElementById('edit-graph-write-enabled')?.checked ?? false;
          payload.graph_config = buildGraphConfigFromForm('edit');
        }
        const stEdit = st;
        if (stEdit === 's3') {
          const mode = pgField(currentKnowledge.s3ConnectionMode || currentKnowledge.s3_connection_mode) || 'platform';
          Object.assign(payload, buildEditS3Payload(mode));
        }
        if (st === 'drive') {
          const mode = pgField(currentKnowledge.driveConnectionMode || currentKnowledge.drive_connection_mode) || 'external_inline';
          Object.assign(payload, buildEditDrivePayload(mode));
        }
        if (st === 'git') {
          const mode = pgField(currentKnowledge.gitConnectionMode || currentKnowledge.git_connection_mode) || 'external_inline';
          Object.assign(payload, buildEditGitPayload(mode));
        }
        if (st === 'web') {
          Object.assign(payload, buildEditWebPayload());
        }
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(payload),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          showEditSaveError(data.error || 'Update failed');
          return;
        }
        // closeDetailModal() nulls currentKnowledgeId — capture before closing
        // so the optional re-extract POST still has a valid UUID.
        const knowledgeIdAfterSave = currentKnowledgeId;
        closeOverlayModal('editModal');
        closeDetailModal();
        if (data.embedding_warning) {
          await window.sofiaConfirm?.({
            title: 'Reindex completed with warnings',
            message: data.embedding_warning,
            infoOnly: true,
            danger: true,
          });
        } else if (data.reindex_queued) {
          window.sofiaToast?.('Updated — reindex queued on the worker', 'success');
        } else if (data.reindexed) {
          window.sofiaToast?.('Updated and reindexed with the new embedding model', 'success');
        } else if (data.reextract_required) {
          // Fase 1: extraction_mode changed to tika|internal. Ask the
          // admin whether existing documents should be re-queued.
          const ok = await window.sofiaConfirm?.({
            title: 'Re-extract existing documents?',
            message:
              'Extraction mode changed. Existing documents still hold text extracted by the previous backend. Re-queue them now? (background jobs)',
            confirmText: 'Re-extract',
            cancelText: 'Later',
            danger: false,
          });
          if (ok && knowledgeIdAfterSave) {
            try {
              const r = await fetch(`/api/v1/knowledge/${knowledgeIdAfterSave}/re-extract`, {
                method: 'POST',
                credentials: 'include',
              });
              if (r.ok) {
                const j = await r.json().catch(() => ({}));
                const n = Number(j.documents_enqueued || 0);
                window.sofiaToast?.(
                  n > 0 ? `Re-extraction enqueued for ${n} document(s).` : 'No documents to re-extract.',
                  n > 0 ? 'success' : 'info'
                );
              } else {
                window.sofiaToast?.('Re-extract request failed', 'error');
              }
            } catch (_) {
              window.sofiaToast?.('Re-extract request failed', 'error');
            }
          }
        } else {
          window.sofiaToast?.('Collection updated', 'success');
        }
      } catch (_e) {
        showEditSaveError('Network error during save');
      } finally {
        if (btn) {
          btn.disabled = false;
          if (prevText) btn.textContent = prevText;
        }
      }
    }

    async function reindexCurrent() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({ title: 'Reindex', message: 'Rebuild all chunks and embeddings?' });
      if (!ok) return;

      const btn = document.getElementById('detail-reindex-btn');
      const prevLabel = btn?.textContent;
      if (btn) {
        btn.disabled = true;
        btn.textContent = 'Reindexing…';
      }
      markKnowledgeProcessingOptimistic('reindex');

      try {
        const res = await fetch(`/api/v1/knowledge/${currentKnowledgeId}/reindex`, {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          const title = res.status === 409 ? 'Index in progress' : 'Reindex failed';
          await window.sofiaConfirm?.({
            title,
            message: data.error || 'Reindex failed',
            infoOnly: true,
            danger: true,
          });
        } else if (data.queued || res.status === 202) {
          window.sofiaToast?.('Reindex queued — running on the worker', 'success');
        } else if (data.embedding_error) {
          await window.sofiaConfirm?.({
            title: 'Reindex completed with embedding warning',
            message:
              (typeof data.embedding_error === 'string' ? data.embedding_error : 'Embeddings failed') +
              ' Chunks are stored (trigram search works). Fix the embedding LLM and run Reindex all again for vector search.',
            infoOnly: true,
            danger: true,
          });
        } else {
          window.sofiaToast?.(
            `Reindex completed: ${data.documents_reindexed || 0} documents · ${data.chunks_created || 0} chunks`,
            'success',
          );
        }
        await openDetail(currentKnowledgeId);
        await loadKnowledge();
      } catch (_e) {
        await window.sofiaConfirm?.({
          title: 'Reindex failed',
          message: 'Connection error during reindex',
          infoOnly: true,
          danger: true,
        });
        if (currentKnowledgeId) {
          await openDetail(currentKnowledgeId);
          await loadKnowledge();
        }
      } finally {
        if (btn) {
          btn.disabled = false;
          if (prevLabel) btn.textContent = prevLabel;
        }
      }
    }

    async function deleteCurrent() {
      if (!currentKnowledgeId) return;
      const ok = await window.sofiaConfirm?.({
        title: 'Delete collection',
        message: 'Delete this knowledge collection and all vectors?',
        danger: true,
        confirmText: 'Delete',
      });
      if (!ok) return;
      await fetch(`/api/v1/knowledge/${currentKnowledgeId}`, { method: 'DELETE', credentials: 'include' });
      closeDetailModal();
      loadKnowledge();
    }

    async function loadEmbeddingFilter() {
      const sel = document.getElementById('knowledge-embedding');
      if (!sel) return;
      try {
        const res = await fetch('/api/v1/llm?type=embeddings', { credentials: 'include' });
        const llms = res.ok ? await res.json() : [];
        const enabled = (llms || []).filter((l) => l.enabled !== false);
        sel.innerHTML = '<option value="">All embedding models</option>' +
          enabled.map((l) => `<option value="${l.id}">${escapeHtml(l.name)}</option>`).join('');
      } catch (_e) {
        sel.innerHTML = '<option value="">All embedding models</option>';
      }
    }

    async function initKnowledge() {
      await loadEmbeddingFilter();
      await loadIngestFormats();
      document.getElementById('create-extraction-mode')?.addEventListener('change', () => updateExtractionModeHint('create'));
      document.getElementById('edit-extraction-mode')?.addEventListener('change', () => updateExtractionModeHint('edit'));
      updateExtractionModeHint('create');
      updateExtractionModeHint('edit');
      loadKnowledge();
    }

    /** Show amber banner when extraction mode is internal or auto. */
    function updateExtractionModeHint(prefix) {
      const sel = document.getElementById(prefix + '-extraction-mode');
      const hint = document.getElementById(prefix + '-extraction-internal-hint');
      if (!sel || !hint) return;
      const v = sel.value || '';
      hint.classList.toggle('hidden', v !== 'internal' && v !== 'auto');
    }
    window.updateExtractionModeHint = updateExtractionModeHint;

    GMListFilters.wire({
      searchId: 'knowledge-search',
      filterIds: ['knowledge-status', 'knowledge-source', 'knowledge-docs', 'knowledge-embedding'],
      onFilter: loadKnowledge,
    });
    initKnowledge();
