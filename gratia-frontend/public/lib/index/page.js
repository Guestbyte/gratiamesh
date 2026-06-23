    function fmtNum(n) {
      if (n == null) return '-';
      return Number(n).toLocaleString();
    }

    function setText(id, v) {
      const el = document.getElementById(id);
      if (el) el.textContent = v ?? '-';
    }

    function updateFailedJobsBanner(value) {
      const banner = document.getElementById('kpi-failed-jobs-banner');
      if (!banner) return;
      const n = Number(value || 0);
      banner.hidden = n <= 0;
    }

    async function loadStats() {
      try {
        const res = await fetch('/api/v1/dashboard/stats', { credentials: 'include' });
        if (!res.ok) return;
        const s = await res.json();
        setText('kpi-users', fmtNum(s.users));
        setText('kpi-agents', fmtNum(s.agents));
        setText('kpi-llms', fmtNum(s.llms));
        setText('kpi-knowledge', fmtNum(s.knowledge));
        setText('kpi-datasources', fmtNum(s.datasources));
        setText('kpi-sessions', fmtNum(s.sessions));
        setText('kpi-messages', fmtNum(s.messages));
        setText('kpi-failed-jobs', fmtNum(s.failed_jobs));
        setText('kpi-chat-requests', fmtNum(s.chat_requests_24h));
        setText('kpi-chat-tokens', fmtNum(s.chat_tokens_24h));
        updateFailedJobsBanner(s.failed_jobs);
      } catch (_e) {
        /* ignore */
      }
    }


    let activityCache = [];

    async function loadActivity() {
      const tbody = document.getElementById('activity-table-body');
      if (!tbody) return;
      try {
        const res = await fetch('/api/v1/dashboard/activity', { credentials: 'include' });
        if (!res.ok) {
          tbody.innerHTML = '<tr><td colspan="8" class="gm-table__empty text-gm-steel">No activity</td></tr>';
          return;
        }
        const data = await res.json();
        activityCache = data.items || [];
        renderActivity();
      } catch (_e) {
        tbody.innerHTML =
          '<tr><td colspan="8" class="gm-table__empty text-gm-steel">Failed to load</td></tr>';
      }
    }

    function fillActivityFilters() {
      const users = [...new Set(activityCache.map((j) => j.user).filter(Boolean))].sort();
      const models = [...new Set(activityCache.map((j) => j.model).filter(Boolean))].sort();
      const userSel = document.getElementById('activity-user');
      const modelSel = document.getElementById('activity-model');
      const curUser = userSel?.value || '';
      const curModel = modelSel?.value || '';
      if (userSel) {
        userSel.innerHTML = '<option value="">All users</option>' +
          users.map((u) => `<option value="${escapeHtml(u)}">${escapeHtml(u)}</option>`).join('');
        userSel.value = curUser;
      }
      if (modelSel) {
        modelSel.innerHTML = '<option value="">All models</option>' +
          models.map((m) => `<option value="${escapeHtml(m)}">${escapeHtml(m)}</option>`).join('');
        modelSel.value = curModel;
      }
    }

    function renderActivity() {
      const tbody = document.getElementById('activity-table-body');
      if (!tbody) return;
      const status = document.getElementById('activity-status')?.value || '';
      const user = document.getElementById('activity-user')?.value || '';
      const model = document.getElementById('activity-model')?.value || '';
      const limit = parseInt(document.getElementById('activity-limit')?.value || '10', 10);

      let items = activityCache;
      if (status) items = items.filter((j) => j.status === status);
      if (user) items = items.filter((j) => j.user === user);
      if (model) items = items.filter((j) => j.model === model);
      items = items.slice(0, limit);

      fillActivityFilters();

      if (!items.length) {
        tbody.innerHTML =
          '<tr><td colspan="8" class="gm-table__empty text-gm-steel">No activity matches filters</td></tr>';
        return;
      }
      tbody.innerHTML = items
        .map((j) => {
          const tin = j.tokens_in ?? j.tokensIn ?? 0;
          const tout = j.tokens_out ?? j.tokensOut ?? 0;
          const total = j.tokens_total ?? tin + tout;
          const tokCell =
            total > 0
              ? `<span class="font-medium tabular-nums">${Number(total).toLocaleString()}</span> <span class="text-[var(--text-muted)]">(${tin}+${tout})</span>`
              : '<span class="text-[var(--text-muted)]">—</span>';
          const lat = j.latency_ms != null ? j.latency_ms + ' ms' : '—';
          const badge = j.status === 'ok' ? 'badge-success' : 'badge-error';
          const ts = j.timestamp ? new Date(j.timestamp).toLocaleString() : '-';
          const action = j.action || j.source || 'chat';
          const idAttr = escapeHtml(j.id || '');
          return (
            `<tr class="gm-table__tr"><td class="gm-table__td text-xs whitespace-nowrap">${escapeHtml(ts)}</td>` +
            `<td class="gm-table__td text-xs">${escapeHtml(action)}</td>` +
            `<td class="gm-table__td text-xs">${escapeHtml(j.user || '-')}</td>` +
            `<td class="gm-table__td text-xs font-mono">${escapeHtml(j.model || '-')}</td>` +
            `<td class="gm-table__td text-xs tabular-nums">${tokCell}</td>` +
            `<td class="gm-table__td text-xs">${lat}</td>` +
            `<td class="gm-table__td"><span class="badge ${badge}">${escapeHtml(j.status)}</span></td>` +
            `<td class="gm-table__td" style="text-align:right;"><button type="button" class="activity-detail-btn" data-activity-id="${idAttr}" title="View detail" aria-label="View detail">` +
              `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line></svg>` +
            `</button></td></tr>`
          );
        })
        .join('');

      // Delegate clicks for any detail button (works after re-renders too).
      tbody.querySelectorAll('button.activity-detail-btn').forEach((btn) => {
        btn.addEventListener('click', () => openActivityDetail(btn.dataset.activityId));
      });
    }

    // ---- Activity detail modal ----

    const activityDetailCache = new Map();

    function openActivityDetail(id) {
      const modal = document.getElementById('activity-detail-modal');
      if (!modal || !id) return;
      const loading = document.getElementById('activity-detail-loading');
      const content = document.getElementById('activity-detail-content');
      if (loading) loading.hidden = false;
      if (content) content.hidden = true;
      if (!modal.open) modal.showModal();
      loadActivityDetail(id).catch((err) => {
        if (loading) loading.textContent = 'Failed to load: ' + (err.message || err);
      });
    }

    async function loadActivityDetail(id) {
      const data = activityDetailCache.get(id)
        ? activityDetailCache.get(id)
        : await (async () => {
            const res = await fetch(`/api/v1/dashboard/activity/${encodeURIComponent(id)}`, { credentials: 'include' });
            if (!res.ok) throw new Error(`HTTP ${res.status}`);
            const json = await res.json();
            activityDetailCache.set(id, json);
            return json;
          })();
      renderActivityDetail(data);
      // Resolve the LLM name (async, then re-render if it differs)
      const llmId = data.llm_id;
      if (llmId && !llmNameCache.has(llmId)) {
        const name = await fetchLLMName(llmId);
        if (name) {
          // re-fetch fresh data from cache and re-render so the title + assistant name show the LLM name
          const fresh = activityDetailCache.get(id);
          if (fresh) renderActivityDetail(fresh);
        }
      }
    }

    function renderActivityDetail(d) {
      const loading = document.getElementById('activity-detail-loading');
      const content = document.getElementById('activity-detail-content');
      if (loading) loading.hidden = true;
      if (content) content.hidden = false;

      const meta = d.metadata || {};

      // ---- Header (title + status badge + sub line) ----
      const status = (d.status || '').toLowerCase();
      const statusCode = d.status_code || 0;
      const isError = status === 'error' || (statusCode >= 400 && statusCode > 0);
      const llmName = resolveLLMName(d.llm_id, d.model);
      const userName = d.user_name || d.user_email || 'Anonymous';
      const userEmail = d.user_email || '';

      const titleEl = document.getElementById('activity-detail-title');
      const subEl = document.getElementById('activity-detail-sub');
      if (titleEl) titleEl.textContent = llmName || d.model || 'Activity';
      if (subEl) {
        const badgeClass = isError
          ? 'activity-status-badge activity-status-badge--err'
          : 'activity-status-badge activity-status-badge--ok';
        const statusLabel = status || (statusCode ? `${statusCode}` : 'ok');
        subEl.innerHTML =
          `<span class="${badgeClass}">${escapeHtml(statusLabel)}</span>` +
          `<span>${escapeHtml(d.operation || d.source || 'request')}</span>`;
      }

      // ---- Meta strip ----
      const metaStrip = document.getElementById('activity-meta-strip');
      if (metaStrip) {
        const ts = d.created_at ? new Date(d.created_at) : null;
        const tsStr = ts ? ts.toLocaleString() : '-';
        const tokensIn = Number(d.tokens_in || 0);
        const tokensOut = Number(d.tokens_out || 0);
        const hasTokens = tokensIn > 0 || tokensOut > 0;
        const latStr = d.latency_ms ? `${d.latency_ms} ms` : '-';
        const initial = (userName[0] || '?').toUpperCase();
        const userLine = userEmail && userEmail !== userName
          ? `<span class="activity-meta-strip__user-name" title="${escapeHtml(userEmail)}">${escapeHtml(userName)}</span>`
          : `<span class="activity-meta-strip__user-name" title="${escapeHtml(userEmail)}">${escapeHtml(userName)}</span>`;

        const items = [
          { label: 'When', value: tsStr },
          { label: 'Duration', value: latStr },
          {
            label: 'Tokens',
            value: hasTokens
              ? `<span class="tabular-nums">${tokensIn.toLocaleString()} in · ${tokensOut.toLocaleString()} out</span>`
              : '<span style="color:var(--text-muted)">—</span>',
          },
          {
            label: 'User',
            value: `<div class="activity-meta-strip__user"><span class="activity-meta-strip__avatar">${escapeHtml(initial)}</span>${userLine}</div>`,
          },
        ];
        metaStrip.innerHTML = items
          .map((it) =>
            `<div class="activity-meta-strip__item">` +
              `<div class="activity-meta-strip__label">${escapeHtml(it.label)}</div>` +
              `<div class="activity-meta-strip__value">${it.value}</div>` +
            `</div>`
          )
          .join('');
      }

      // ---- Chat thread: user + assistant bubbles ----
      const userNameEl = document.getElementById('activity-msg-user-name');
      const userTimeEl = document.getElementById('activity-msg-user-time');
      const asstNameEl = document.getElementById('activity-msg-assistant-name');
      const asstTimeEl = document.getElementById('activity-msg-assistant-time');
      const promptEl = document.getElementById('activity-detail-prompt');
      const responseEl = document.getElementById('activity-detail-response');

      const promptText = meta.user_prompt_preview;
      const responseText = meta.response_preview;

      if (userNameEl) userNameEl.textContent = userName;
      if (userTimeEl) userTimeEl.textContent = meta.request_started_at ? new Date(meta.request_started_at).toLocaleTimeString() : '';
      if (asstNameEl) asstNameEl.textContent = llmName || d.model || 'Assistant';
      if (asstTimeEl) asstTimeEl.textContent = meta.response_completed_at ? new Date(meta.response_completed_at).toLocaleTimeString() : '';

      if (promptEl) {
        if (promptText) {
          promptEl.textContent = promptText;
          promptEl.classList.remove('activity-msg__bubble--empty');
        } else {
          promptEl.textContent = '(no prompt captured)';
          promptEl.classList.add('activity-msg__bubble--empty');
        }
      }
      if (responseEl) {
        if (responseText) {
          responseEl.textContent = responseText;
          responseEl.classList.remove('activity-msg__bubble--empty');
        } else if (isError && meta.error_message) {
          responseEl.textContent = meta.error_message;
          responseEl.classList.add('activity-msg__bubble--empty');
        } else {
          responseEl.textContent = '(no response captured)';
          responseEl.classList.add('activity-msg__bubble--empty');
        }
      }

      // ---- Tool calls (chips) ----
      const toolsBox = document.getElementById('activity-detail-tools');
      if (toolsBox) {
        const tcs = Array.isArray(meta.response_tool_calls) ? meta.response_tool_calls : [];
        if (!tcs.length) {
          toolsBox.hidden = true;
          toolsBox.innerHTML = '';
        } else {
          toolsBox.hidden = false;
          const chips = tcs
            .map((tc) => {
              const name = tc.name || tc.id || 'tool';
              const idPart = tc.id ? `<span class="activity-tools__chip-id">${escapeHtml(String(tc.id))}</span>` : '';
              return `<span class="activity-tools__chip" title="${escapeHtml(name)}">` +
                       `<span class="activity-tools__chip-name">${escapeHtml(name)}</span>` +
                       idPart +
                     `</span>`;
            })
            .join('');
          toolsBox.innerHTML = `<div class="activity-tools__label">Tools called (${tcs.length})</div>${chips}`;
        }
      }

      // ---- Technical-details accordion ----
      const metaEl = document.getElementById('activity-detail-meta');
      if (metaEl) {
        const nicePairs = [
          ['Operation', d.operation || '-'],
          ['Source', d.source || '-'],
          ['Status', `${d.status || '-'} (${d.status_code || 0})`],
          ['Model requested', d.model || '-'],
          ['Bifrost model', meta.bifrost_model || '-'],
          ['LLM', llmName ? `${llmName}${d.llm_id ? `  ·  id ${d.llm_id}` : ''}` : (d.llm_id ? `id ${d.llm_id}` : '-')],
          ['Provider', d.provider_id ? `${d.provider_id}` : '-'],
          ['Agent', meta.agent_indicator ? `${meta.agent_indicator}${meta.agent_name ? ` (${meta.agent_name})` : ''}` : '-'],
          ['Called agent', meta.called_agent_name ? `${meta.called_agent_name}${meta.called_agent ? ` (${meta.called_agent})` : ''}` : (meta.called_agent || '-')],
          ['Finish reason', meta.finish_reason || '-'],
          ['Client', `${meta.client_ip || '-'} · ${formatUA(meta.user_agent) || '-'}`],
          ['Activity id', d.id || '-'],
          ['User id', d.user_id || '-'],
        ];
        const rows = nicePairs
          .filter(([, v]) => v && v !== '-')
          .map(([k, v]) =>
            `<dt>${escapeHtml(k)}</dt><dd>${escapeHtml(String(v))}</dd>`
          )
          .join('');
        const errHtml = meta.error_message
          ? `<dt style="color:var(--color-error,#dc2626)">Error</dt><dd style="color:var(--color-error,#dc2626)">${escapeHtml(meta.error_message)}</dd>`
          : '';
        metaEl.innerHTML = rows + errHtml || '<dt style="grid-column:1/-1;color:var(--text-muted)">No technical details recorded.</dt>';
      }

      // ---- Raw JSON (collapsed by default) ----
      const raw = document.getElementById('activity-detail-raw');
      if (raw) raw.textContent = JSON.stringify(meta, null, 2);

      // Reset accordion: collapsed on every open
      const acc = document.getElementById('activity-details-accordion');
      if (acc) acc.open = false;
    }

    // ---- LLM name cache (lazy, per-page) ----
    const llmNameCache = new Map();
    async function fetchLLMName(llmId) {
      if (!llmId) return null;
      if (llmNameCache.has(llmId)) return llmNameCache.get(llmId);
      try {
        const res = await fetch(`/api/v1/llm/${encodeURIComponent(llmId)}`, { credentials: 'include' });
        if (!res.ok) return null;
        const j = await res.json();
        const name = j.name || j.display_name || null;
        llmNameCache.set(llmId, name);
        return name;
      } catch (_e) {
        return null;
      }
    }
    function resolveLLMName(llmId, modelFallback) {
      // Synchronous: return cached name if present, else the model fallback
      if (llmId && llmNameCache.has(llmId)) {
        const cached = llmNameCache.get(llmId);
        if (cached) return cached;
      }
      return modelFallback || null;
    }
    function formatUA(ua) {
      if (!ua) return '';
      // Compact UA: e.g. "RooCode/1.0 (linux)"
      const m = String(ua).match(/^([^\/\s]+)\/([^\s()]+)(?:\s*\(([^)]*)\))?/);
      if (!m) return ua;
      const extra = m[3] ? ` (${m[3]})` : '';
      return `${m[1]}/${m[2]}${extra}`;
    }

    function initActivityDetailModal() {
      const modal = document.getElementById('activity-detail-modal');
      if (!modal) return;
      const closeBtn = modal.querySelector('[data-modal-close]');
      const closeOverlay = modal.dataset.closeOverlay === 'true';

      function gmClose() { if (modal.open) modal.close(); }
      if (closeBtn) closeBtn.addEventListener('click', gmClose);
      if (closeOverlay) {
        modal.addEventListener('click', (e) => { if (e.target === modal) gmClose(); });
      }
      modal.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') { e.preventDefault(); gmClose(); }
      });
    }

    initActivityDetailModal();

    ['activity-status', 'activity-user', 'activity-model', 'activity-limit'].forEach((id) => {
      document.getElementById(id)?.addEventListener('change', renderActivity);
    });

    function startDashboardPolling() {
      loadStats();
      loadActivity();
      setInterval(() => {
        loadStats();
        loadActivity();
      }, 15000);
    }

    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', startDashboardPolling);
    } else {
      startDashboardPolling();
    }

