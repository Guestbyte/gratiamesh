
    let usersCache = [];

    function escapeAttr(text) {
      const d = document.createElement('div');
      d.textContent = text == null ? '' : String(text);
      return d.innerHTML;
    }

    function usageSourceLabel(source) {
      switch (source) {
        case 'agent':
          return 'Agent';
        case 'session':
          return 'Chat UI';
        default:
          return 'API';
      }
    }

    function setCreateUserModalTitle(title) {
      const el = document.querySelector('#createUserModal .gm-modal__title');
      if (el) el.textContent = title;
    }

    function uniqueDuplicateUserEmail(baseEmail) {
      const base = String(baseEmail || '').trim().toLowerCase();
      const existing = new Set(usersCache.map((u) => String(u.email || '').toLowerCase()));
      const at = base.indexOf('@');
      if (at < 1) {
        let candidate = `${base || 'user'} (copy)`;
        let n = 2;
        while (existing.has(candidate.toLowerCase())) {
          candidate = `${base || 'user'} (copy ${n})`;
          n += 1;
        }
        return candidate;
      }
      const local = base.slice(0, at);
      const domain = base.slice(at + 1);
      let candidate = `${local}+copy@${domain}`;
      let n = 2;
      while (existing.has(candidate)) {
        candidate = `${local}+copy${n}@${domain}`;
        n += 1;
      }
      return candidate;
    }

    function uniqueDuplicateUserName(baseName) {
      const base = String(baseName || '').trim();
      if (!base) return '';
      const existing = new Set(usersCache.map((u) => String(u.name || '').trim()).filter(Boolean));
      let candidate = `${base} (copy)`;
      let n = 2;
      while (existing.has(candidate)) {
        candidate = `${base} (copy ${n})`;
        n += 1;
      }
      return candidate;
    }

    function filterUsers(list) {
      const q = GMListFilters.readSearch('users-search');
      const role = GMListFilters.readSelect('users-role');
      const status = GMListFilters.readSelect('users-status');
      return list.filter((u) => {
        if (role && u.role !== role) return false;
        if (status === 'enabled' && !u.enabled) return false;
        if (status === 'disabled' && u.enabled) return false;
        return GMListFilters.matchesFields(u, q, ['email', 'name']);
      });
    }

    function showUsersLoadError(msg) {
      document.getElementById('users-loading').style.display = 'none';
      document.getElementById('users-table').style.display = 'none';
      document.getElementById('users-empty').classList.add('hidden');
      const err = document.getElementById('users-error');
      err.textContent = msg;
      err.classList.remove('hidden');
    }

    function renderUsers(users) {
        document.getElementById('users-loading').style.display = 'none';
        document.getElementById('users-error').classList.add('hidden');
        const tbody = document.getElementById('users-list');
        const empty = document.getElementById('users-empty');
        if (!users || users.length === 0) {
          tbody.innerHTML = '';
          empty.classList.remove('hidden');
          document.getElementById('users-table').style.display = 'none';
          return;
        }
        empty.classList.add('hidden');
        document.getElementById('users-table').style.display = 'table';
        tbody.innerHTML = users.map(u => `
          <tr class="gm-table__tr">
            <td class="gm-table__td">${u.email}</td>
            <td class="gm-table__td">${u.name || '-'}</td>
            <td class="gm-table__td"><span class="badge ${u.role === 'admin' ? 'badge-info' : ''}">${u.role}</span></td>
            <td class="gm-table__td"><span class="badge ${u.enabled ? 'badge-success' : 'badge-error'}">${u.enabled ? 'Active' : 'Inactive'}</span></td>
            <td class="gm-table__td"><span class="badge ${u.has_api_key ? 'badge-success' : 'badge-error'}">${u.has_api_key ? 'Yes' : 'No'}</span></td>
            <td class="gm-table__td text-right">
              <button type="button" onclick="promptRegenerateApiKey('${u.id}')" class="btn-sm btn-ghost" title="Regenerate API key" data-testid="users-regenerate-key" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x1F511;</button>
              <button type="button" onclick="openEditUser('${u.id}')" class="btn-sm btn-ghost ml-1" title="Edit" aria-label="Edit" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x270E;</button>
              <button type="button" onclick="duplicateUser('${u.id}')" class="btn-sm btn-ghost ml-1" title="Duplicate" aria-label="Duplicate" data-testid="users-duplicate" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x29C9;</button>
              <button type="button" onclick="promptDeleteUser('${u.id}')" class="btn-sm btn-danger ml-1" title="Delete" aria-label="Delete" style="padding:0.25rem 0.5rem;font-size:0.75rem;">&#x1F5D1;</button>
            </td>
          </tr>
        `).join('');
    }

    async function loadUsers() {
      try {
        const res = await fetch('/api/v1/users', { credentials: 'include' });
        if (!res.ok) {
          showUsersLoadError('Could not load users (' + res.status + ').');
          return;
        }
        usersCache = await res.json();
        renderUsers(filterUsers(usersCache));
      } catch (e) {
        showUsersLoadError('Connection error while loading users.');
      }
    }

    GMListFilters.wire({
      searchId: 'users-search',
      filterIds: ['users-role', 'users-status'],
      onFilter: () => renderUsers(filterUsers(usersCache)),
    });

    function showApiKeyModal(plainKey) {
      document.getElementById('created-api-key').value = plainKey;
      GMModals['apiKeyModal'].open();
    }

    async function promptRegenerateApiKey(id) {
      const u = usersCache.find((x) => x.id === id);
      const label = u ? u.email : id;
      const ok = await window.sofiaConfirm?.({
        title: 'Regenerate API key',
        message: 'Regenerate the API key for ' + label + '? The current key will stop working immediately.',
        confirmText: 'Regenerate',
        cancelText: 'Cancel',
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch('/api/v1/users/' + id + '/api-key/regenerate', {
          method: 'POST',
          credentials: 'include',
        });
        if (!res.ok) {
          const err = await res.json().catch(() => ({}));
          alert('Error: ' + (err.error || res.status));
          return;
        }
        const data = await res.json();
        loadUsers();
        if (data.api_key) showApiKeyModal(data.api_key);
      } catch (e) {
        alert('Connection error');
      }
    }

    document.getElementById('api-key-copy-btn')?.addEventListener('click', async () => {
      const input = document.getElementById('created-api-key');
      try {
        await navigator.clipboard.writeText(input.value);
      } catch (e) {
        input.select();
        document.execCommand('copy');
      }
    });

    function promptDeleteUser(id) {
      pendingDeleteId = id;
      document.getElementById('confirmUserMsg').textContent = 'Delete this user?';
      GMModals['confirmUserModal'].open();
    }
    function closeConfirmDelete() {
      pendingDeleteId = null;
      GMModals['confirmUserModal'].close();
    }
    async function doDeleteUser() {
      const id = pendingDeleteId;
      closeConfirmDelete();
      if (!id) return;
      try {
        await fetch('/api/v1/users/' + id, { method: 'DELETE', credentials: 'include' });
        loadUsers();
      } catch (e) {}
    }

    async function loadUserUsage(userId) {
      const acc = document.getElementById('user-usage-accordion');
      const tbody = document.getElementById('user-usage-tbody');
      if (!acc || !tbody) return;
      if (!userId) {
        acc.classList.add('hidden');
        return;
      }
      acc.classList.remove('hidden');
      tbody.innerHTML = '<tr><td colspan="6" class="gm-table__empty">Loading…</td></tr>';
      try {
        const res = await fetch('/api/v1/users/' + userId + '/usage?limit=30', { credentials: 'include' });
        if (!res.ok) {
          tbody.innerHTML = '<tr><td colspan="6" class="gm-table__empty">Could not load activity</td></tr>';
          return;
        }
        const data = await res.json();
        const st = data.stats || {};
        document.getElementById('user-usage-req').textContent = Number(st.total_requests || 0).toLocaleString();
        const tin = Number(st.tokens_in || 0);
        const tout = Number(st.tokens_out || 0);
        const tt = Number(st.tokens_total || tin + tout);
        document.getElementById('user-usage-tokens').textContent =
          tt > 0 ? tt.toLocaleString() + ' (' + tin + '+' + tout + ')' : '0';
        document.getElementById('user-usage-models').textContent = Number(st.unique_models || 0).toLocaleString();
        const rows = data.requests || [];
        if (!rows.length) {
          tbody.innerHTML = '<tr><td colspan="6" class="gm-table__empty">No chat activity logged for this user</td></tr>';
          return;
        }
        tbody.innerHTML = rows
          .map((r) => {
            const tin = r.tokens_in ?? r.tokensIn ?? 0;
            const tout = r.tokens_out ?? r.tokensOut ?? 0;
            const total = r.tokens_total ?? tin + tout;
            const tokCell =
              total > 0
                ? `${Number(total).toLocaleString()} <span class="text-[var(--text-muted)]">(${tin}+${tout})</span>`
                : '—';
            const badge = r.status === 'ok' ? 'badge-success' : 'badge-error';
            const ts = r.timestamp ? new Date(r.timestamp).toLocaleString() : '-';
            const src = usageSourceLabel(r.source);
            return (
              `<tr class="gm-table__tr"><td class="gm-table__td whitespace-nowrap">${escapeAttr(ts)}</td>` +
              `<td class="gm-table__td">${escapeAttr(r.model || '-')}</td>` +
              `<td class="gm-table__td">${escapeAttr(src)}</td>` +
              `<td class="gm-table__td tabular-nums">${tokCell}</td>` +
              `<td class="gm-table__td">${r.latency_ms != null ? r.latency_ms + ' ms' : '—'}</td>` +
              `<td class="gm-table__td"><span class="badge ${badge}">${escapeAttr(r.status)}</span></td></tr>`
            );
          })
          .join('');
      } catch (_e) {
        tbody.innerHTML = '<tr><td colspan="6" class="gm-table__empty">Error loading activity</td></tr>';
      }
    }

    async function openEditUser(id) {
      try {
        const res = await fetch('/api/v1/users/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const u = await res.json();
        document.getElementById('edit_id').value = u.id;
        document.getElementById('edit_email').value = u.email;
        document.getElementById('edit_name').value = u.name || '';
        const roleRadio = document.querySelector(`input[name="edit_role"][value="${u.role}"]`);
        if (roleRadio) roleRadio.checked = true;
        document.getElementById('edit_enabled').checked = u.enabled;
        const mount = document.getElementById('user-token-quota-mount');
        if (mount && window.GMTokenQuota && !mount.dataset.mounted) {
          mount.innerHTML = GMTokenQuota.fieldsetHTML('user-tq', 'Token quota', true);
          mount.dataset.mounted = '1';
          GMTokenQuota.bind('user-tq');
        }
        if (window.GMTokenQuota) {
          GMTokenQuota.fill('user-tq', u.tokenQuota || u.token_quota || null);
          GMTokenQuota.mountStatus('user-tq-status', { user_id: id, only: 'user' });
        }
        await loadUserUsage(id);
        GMModals['editUserModal'].open();
      } catch (e) {}
    }

    function openCreateUser() {
      document.getElementById('createForm').reset();
      setCreateUserModalTitle('New User');
      GMModals['createUserModal'].open();
    }

    async function duplicateUser(id) {
      try {
        const res = await fetch('/api/v1/users/' + id, { credentials: 'include' });
        if (!res.ok) return;
        const u = await res.json();
        document.getElementById('createForm').reset();
        setCreateUserModalTitle('Duplicate User');
        document.getElementById('email').value = uniqueDuplicateUserEmail(u.email);
        document.getElementById('name').value = uniqueDuplicateUserName(u.name) || u.name || '';
        const roleRadio = document.querySelector(`input[name="role"][value="${u.role}"]`);
        if (roleRadio) roleRadio.checked = true;
        document.getElementById('password').value = '';
        GMModals['createUserModal'].open();
      } catch (e) {}
    }

    document.getElementById('createForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const body = {
        email: document.getElementById('email').value,
        name: document.getElementById('name').value,
        password: document.getElementById('password').value,
        role: document.querySelector('input[name="role"]:checked').value,
      };
      try {
        const res = await fetch('/api/v1/users', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          const data = await res.json();
          GMModals['createUserModal'].close();
          document.getElementById('createForm').reset();
          setCreateUserModalTitle('New User');
          loadUsers();
          if (data.api_key) showApiKeyModal(data.api_key);
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error: ' + (err.error || res.status));
        }
      } catch (e) {}
    });

    document.getElementById('editForm').addEventListener('submit', async (e) => {
      e.preventDefault();
      const id = document.getElementById('edit_id').value;
      const body = {
        name: document.getElementById('edit_name').value,
        role: document.querySelector('input[name="edit_role"]:checked').value,
        enabled: document.getElementById('edit_enabled').checked,
        token_quota: window.GMTokenQuota ? GMTokenQuota.read('user-tq') : null,
      };
      try {
        const res = await fetch('/api/v1/users/' + id, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
          credentials: 'include',
        });
        if (res.ok) {
          GMModals['editUserModal'].close();
          loadUsers();
        } else {
          const err = await res.json().catch(() => ({}));
          alert('Error saving: ' + (err.error || res.status));
        }
      } catch (e) {}
    });

    loadUsers();
