    let dsEditingId = null;
    let dsEditingConfig = null;

    function isS3Kind(kind) {
      return kind === 's3' || kind === 'minio';
    }

    function isGitKind(kind) {
      return kind === 'git';
    }

    const DS_DRIVE_SA_KEYS = [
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
    const DS_DRIVE_SA_DEFAULTS = {
      auth_provider_x509_cert_url: 'https://www.googleapis.com/oauth2/v1/certs',
      auth_uri: 'https://accounts.google.com/o/oauth2/auth',
      token_uri: 'https://oauth2.googleapis.com/token',
      type: 'service_account',
      universe_domain: 'googleapis.com',
    };

    function setDsModalTitle(title) {
      const el = document.querySelector('#createDsModal .gm-modal__title');
      if (el) el.textContent = title;
    }

    function parseDsConfig(row) {
      let cfg = row?.config;
      if (!cfg) return {};
      if (typeof cfg === 'string') {
        try {
          return JSON.parse(cfg);
        } catch (_e) {
          return {};
        }
      }
      return cfg;
    }

    function collectDsDriveSA() {
      const sa = {};
      for (const k of DS_DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-ds-drive-sa-key="${k}"]`);
        sa[k] = el ? String(el.value || '').trim() : '';
      }
      if (!sa.private_key && dsEditingConfig?.service_account_json?.private_key) {
        sa.private_key = dsEditingConfig.service_account_json.private_key;
      }
      return sa;
    }

    function fillDsDriveFromConfig(cfg) {
      const sa = cfg?.service_account_json || {};
      for (const k of DS_DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-ds-drive-sa-key="${k}"]`);
        if (el) el.value = sa[k] ? String(sa[k]) : '';
      }
      const pk = document.querySelector('[data-ds-drive-sa-key="private_key"]');
      if (pk) {
        pk.value = '';
        pk.placeholder = dsEditingId
          ? 'Private Key (leave blank to keep current)'
          : 'Private Key *';
      }
    }

    function wipeDsForm() {
      document.getElementById('createForm')?.reset();
      for (const k of DS_DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-ds-drive-sa-key="${k}"]`);
        if (el) el.value = '';
      }
      dsEditingId = null;
      dsEditingConfig = null;
    }

    function fillDsForm(row) {
      const cfg = parseDsConfig(row);
      dsEditingConfig = cfg;
      document.getElementById('name').value = row.name || '';
      const kindEl = document.getElementById('kind');
      if (kindEl) {
        kindEl.value = row.kind || 'postgres';
        kindEl.disabled = !!dsEditingId;
      }
      toggleDsFields();
      if (row.kind === 'drive') {
        fillDsDriveFromConfig(cfg);
      } else if (isGitKind(row.kind)) {
        document.getElementById('git-repo-url').value = cfg.repo_url || '';
        document.getElementById('git-user-name').value = cfg.user_name || '';
        document.getElementById('git-user-pat').value = '';
        document.getElementById('git-user-pat').placeholder = dsEditingId
          ? 'User PAT (leave blank to keep current)'
          : 'User PAT';
      } else if (isS3Kind(row.kind)) {
        document.getElementById('s3-ak').value = cfg.aws_access_key_id || cfg.awsAccessKeyId || '';
        document.getElementById('s3-sk').value = '';
        document.getElementById('s3-sk').placeholder = dsEditingId
          ? 'Secret access key (leave blank to keep current)'
          : 'Secret access key';
        document.getElementById('s3-region').value = cfg.aws_region || cfg.awsRegion || 'us-east-1';
        document.getElementById('s3-bucket').value = cfg.bucket_name || cfg.bucketName || '';
        document.getElementById('s3-endpoint').value = cfg.endpoint_url || cfg.endpointUrl || '';
        document.getElementById('s3-prefix').value = cfg.path_prefix || cfg.pathPrefix || '';
      } else {
        document.getElementById('host').value = cfg.host || '';
        document.getElementById('port').value = cfg.port != null ? String(cfg.port) : '';
        document.getElementById('database').value = cfg.database || '';
        document.getElementById('username').value = cfg.user || cfg.username || '';
        document.getElementById('dbpassword').value = '';
        document.getElementById('dbpassword').placeholder = dsEditingId
          ? 'Password (leave blank to keep current)'
          : 'Password';
      }
    }

    function openCreateDsModal() {
      wipeDsForm();
      const kindEl = document.getElementById('kind');
      if (kindEl) kindEl.disabled = false;
      setDsModalTitle('Create Datasource');
      document.getElementById('ds-submit-btn').textContent = 'Create';
      toggleDsFields();
      GMModals['createDsModal'].open();
    }

    async function openEditDsModal(id) {
      let row = dsCache.find((d) => String(d.id) === String(id));
      try {
        const res = await fetch('/api/v1/datasources/' + id, { credentials: 'include' });
        if (res.ok) row = await res.json();
      } catch (_e) {}
      if (!row) return;
      document.getElementById('createForm')?.reset();
      for (const k of DS_DRIVE_SA_KEYS) {
        const el = document.querySelector(`[data-ds-drive-sa-key="${k}"]`);
        if (el) el.value = '';
      }
      dsEditingConfig = null;
      dsEditingId = row.id;
      fillDsForm(row);
      setDsModalTitle('Edit Datasource');
      document.getElementById('ds-submit-btn').textContent = 'Update';
      GMModals['createDsModal'].open();
    }

    function applyDsDriveDefaults() {
      for (const [k, v] of Object.entries(DS_DRIVE_SA_DEFAULTS)) {
        const el = document.querySelector(`[data-ds-drive-sa-key="${k}"]`);
        if (el && !el.value) el.value = v;
      }
    }

    function toggleDsFields() {
      const kind = document.getElementById('kind')?.value || 'postgres';
      const s3 = isS3Kind(kind);
      const drive = kind === 'drive';
      const git = isGitKind(kind);
      document.getElementById('ds-fields-sql')?.classList.toggle('hidden', s3 || drive || git);
      document.getElementById('ds-fields-s3')?.classList.toggle('hidden', !s3);
      document.getElementById('ds-fields-drive')?.classList.toggle('hidden', !drive);
      document.getElementById('ds-fields-git')?.classList.toggle('hidden', !git);
      if (drive) applyDsDriveDefaults();
    }

    function filterDatasources(list) {
      const q = GMListFilters.readSearch('ds-search');
      const kind = GMListFilters.readSelect('ds-kind');
      const status = GMListFilters.readSelect('ds-status');
      return list.filter((d) => {
        if (kind && d.kind !== kind) return false;
        if (status && d.status !== status) return false;
        return GMListFilters.matchesFields(d, q, ['name', 'kind']);
      });
    }

    function renderDatasources(items) {
        const tbody = document.getElementById('ds-list');
        tbody.innerHTML = items.map(d => {
          const statusCls = d.status === 'connected' ? 'badge-success' : d.status === 'error' ? 'badge-error' : 'badge-info';
          return `
          <tr class="gm-table__tr">
            <td class="gm-table__td font-medium">${d.name}</td>
            <td class="gm-table__td"><span class="badge badge-info">${d.kind}</span></td>
            <td class="gm-table__td"><span class="badge ${statusCls}">${d.status || 'unknown'}</span></td>
            <td class="gm-table__td text-right">
              <button type="button" onclick="openEditDsModal('${d.id}')" class="btn-ghost btn-sm" data-testid="ds-edit" data-ds-id="${d.id}">Edit</button>
              <button type="button" onclick="probeDs('${d.id}')" class="btn-ghost btn-sm" data-testid="ds-probe" data-ds-id="${d.id}">Probe</button>
              <button type="button" onclick="deleteDs('${d.id}')" class="btn-danger btn-sm" style="padding:0.25rem 0.5rem;font-size:0.75rem;">🗑</button>
            </td>
          </tr>`;
        }).join('');
    }

    async function loadDatasources() {
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        if (!res.ok) return;
        dsCache = await res.json();
        renderDatasources(filterDatasources(dsCache));
      } catch (e) {}
    }

    GMListFilters.wire({
      searchId: 'ds-search',
      filterIds: ['ds-kind', 'ds-status'],
      onFilter: () => renderDatasources(filterDatasources(dsCache)),
    });

    async function probeDs(id) {
      const btn = document.querySelector(`button[data-testid="ds-probe"][data-ds-id="${id}"]`);
      const prevText = btn ? btn.textContent : '';
      if (btn) {
        btn.disabled = true;
        btn.textContent = 'Probing…';
      }
      let data = null;
      let httpErr = null;
      try {
        const res = await fetch('/api/v1/datasources/' + id + '/probe', { method: 'POST', credentials: 'include' });
        data = await res.json().catch(() => null);
        if (!res.ok && !data) httpErr = 'HTTP ' + res.status;
      } catch (e) {
        httpErr = e.message || String(e);
      }
      if (btn) {
        btn.disabled = false;
        btn.textContent = prevText || 'Probe';
      }
      await loadDatasources();
      const ok = data && data.ok;
      const msg = (data && data.message) || httpErr || (ok ? 'Connection successful.' : 'Connection failed.');
      if (window.sofiaConfirm) {
        await window.sofiaConfirm({
          title: ok ? 'Probe succeeded' : 'Probe failed',
          message: msg,
          infoOnly: true,
          danger: !ok,
        });
      }
    }

    async function deleteDs(id) {
      if (!(await window.sofiaConfirm?.({ message: 'Delete this datasource?', danger: true }))) return;
      try {
        await fetch('/api/v1/datasources/' + id, { method: 'DELETE', credentials: 'include' });
        loadDatasources();
      } catch (e) {}
    }

    function buildDsConfig(kind) {
      if (kind === 'drive') {
        return { service_account_json: collectDsDriveSA() };
      }
      if (isGitKind(kind)) {
        let pat = String(document.getElementById('git-user-pat').value || '');
        if (!pat && dsEditingConfig) pat = dsEditingConfig.user_pat || '';
        return {
          repo_url: String(document.getElementById('git-repo-url').value || '').trim(),
          user_name: String(document.getElementById('git-user-name').value || '').trim(),
          user_pat: pat,
        };
      }
      if (isS3Kind(kind)) {
        let secret = String(document.getElementById('s3-sk').value || '');
        if (!secret && dsEditingConfig) {
          secret =
            dsEditingConfig.aws_secret_access_key || dsEditingConfig.awsSecretAccessKey || '';
        }
        const cfg = {
          aws_access_key_id: String(document.getElementById('s3-ak').value || '').trim(),
          aws_secret_access_key: secret,
          aws_region: String(document.getElementById('s3-region').value || '').trim() || 'us-east-1',
          bucket_name: String(document.getElementById('s3-bucket').value || '').trim(),
        };
        const ep = String(document.getElementById('s3-endpoint').value || '').trim();
        if (ep) cfg.endpoint_url = ep;
        const pp = String(document.getElementById('s3-prefix').value || '').trim();
        if (pp) cfg.path_prefix = pp;
        return cfg;
      }
      const rawPort = String(document.getElementById('port').value || '').trim();
      const parsedPort = parseInt(rawPort, 10);
      let password = document.getElementById('dbpassword').value;
      if (!password && dsEditingConfig) {
        password = dsEditingConfig.password || '';
      }
      return {
        host: document.getElementById('host').value,
        port: Number.isFinite(parsedPort) ? parsedPort : 0,
        database: document.getElementById('database').value,
        user: document.getElementById('username').value,
        password: password,
      };
    }

    document.getElementById('createForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const kind = document.getElementById('kind').value;
      const body = {
        name: document.getElementById('name').value,
        kind: kind,
        config: buildDsConfig(kind),
      };
      try {
        const url = dsEditingId ? '/api/v1/datasources/' + dsEditingId : '/api/v1/datasources';
        const res = await fetch(url, {
          method: dsEditingId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          GMModals['createDsModal'].close();
          wipeDsForm();
          toggleDsFields();
          loadDatasources();
          window.sofiaToast?.(dsEditingId ? 'Datasource updated' : 'Datasource created', 'success');
        } else {
          const err = await res.json().catch(() => ({}));
          window.sofiaToast?.(err.error || (dsEditingId ? 'Update failed' : 'Create failed'), 'error');
        }
      } catch (e) {}
    });

    window.openCreateDsModal = openCreateDsModal;

    toggleDsFields();
    loadDatasources();
