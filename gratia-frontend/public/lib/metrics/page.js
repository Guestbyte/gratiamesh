      if (n == null || Number.isNaN(Number(n))) return '—';
      return Number(n).toLocaleString();
    }
    function pct(n) {
      return (Number(n || 0) * 100).toFixed(1) + '%';
    }
    function ms(n) {
      if (n == null || n === 0) return '—';
      return Math.round(Number(n)) + ' ms';
    }

    function set(id, v) {
      const el = document.getElementById(id);
      if (el) el.textContent = v ?? '—';
    }

    function healthBadge(el, ok, detail, latency) {
      if (!el) return;
      el.textContent = ok ? 'OK' + (latency != null ? ' · ' + latency + 'ms' : '') : detail || 'Error';
      el.className = 'text-xs ' + (ok ? 'text-[var(--gm-success)]' : 'text-[var(--gm-error)]');
    }

    function renderHealth(components, overall) {
      const badge = document.getElementById('health-overall');
      if (badge) {
        const ok = overall === 'ok';
        badge.textContent = ok ? 'Healthy' : 'Degraded';
        badge.className = 'status-badge ' + (ok ? 'status-badge--success' : 'status-badge--warning');
      }
      const labels = { postgres: 'health-pg', bifrost: 'health-bifrost', app: 'health-app', seaweedfs: 'health-seaweedfs', worker: 'health-worker' };
      for (const [key, id] of Object.entries(labels)) {
        const c = (components || {})[key];
        if (!c) continue;
        healthBadge(document.getElementById(id), c.status === 'ok', c.detail, c.latency_ms);
      }
    }

    function renderWindowTable(block) {
      const w = (name, data) => ({ name, ...(data || {}) });
      const rows = [
        w('All time', block.total),
        w('Last 5 min', block.last_5m),
        w('Last 24 h', block.last_24h),
        w('Last 7 d', block.last_7d),
      ];
      return (
        '<div class="card mb-6">' +
        '<div class="card-body">' +
        '<h4 class="font-semibold text-sm mb-3">' +
        escapeHtml(block.label || block.source) +
        '</h4>' +
        '<div class="gm-table-wrap overflow-x-auto">' +
        '<table class="gm-table text-xs">' +
        '<thead><tr>' +
        '<th class="gm-table__th">Window</th>' +
        '<th class="gm-table__th">Requests</th>' +
        '<th class="gm-table__th">Tokens</th>' +
        '<th class="gm-table__th">In / Out</th>' +
        '<th class="gm-table__th">Users</th>' +
        '<th class="gm-table__th">Avg latency</th>' +
        '<th class="gm-table__th">Errors</th>' +
        '<th class="gm-table__th">Error rate</th>' +
        '</tr></thead><tbody>' +
        rows
          .map(
            (r) =>
              '<tr class="gm-table__tr">' +
              '<td class="gm-table__td font-medium">' +
              escapeHtml(r.name) +
              '</td>' +
              '<td class="gm-table__td tabular-nums">' +
              fmt(r.requests) +
              '</td>' +
              '<td class="gm-table__td tabular-nums">' +
              fmt(r.tokens_total) +
              '</td>' +
              '<td class="gm-table__td tabular-nums text-[var(--text-muted)]">' +
              fmt(r.tokens_in) +
              ' / ' +
              fmt(r.tokens_out) +
              '</td>' +
              '<td class="gm-table__td tabular-nums">' +
              fmt(r.unique_users) +
              '</td>' +
              '<td class="gm-table__td">' +
              ms(r.avg_latency_ms) +
              '</td>' +
              '<td class="gm-table__td tabular-nums">' +
              fmt(r.error_count) +
              '</td>' +
              '<td class="gm-table__td">' +
              pct(r.error_rate) +
              '</td></tr>'
          )
          .join('') +
        '</tbody></table></div></div></div>'
      );
    }


    function renderKnowledgeStatus(byStatus) {
      const el = document.getElementById('knowledge-status-chips');
      if (!el) return;
      const entries = Object.entries(byStatus || {});
      if (!entries.length) {
        el.innerHTML = '';
        return;
      }
      el.innerHTML = entries
        .map(
          ([status, count]) =>
            '<span class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs border border-[var(--border)] bg-[var(--nav-hover-bg)]">' +
            '<span class="font-medium capitalize">' +
            escapeHtml(status) +
            '</span>' +
            '<span class="tabular-nums text-[var(--text-muted)]">' +
            fmt(count) +
            '</span></span>'
        )
        .join('');
    }

    function renderTopUsers(rows) {
      const tbody = document.getElementById('top-users-tbody');
      if (!tbody) return;
      if (!rows || !rows.length) {
        tbody.innerHTML = '<tr><td colspan="4" class="gm-table__empty">No chat usage in the last 24h</td></tr>';
        return;
      }
      tbody.innerHTML = rows
        .map(
          (r) =>
            '<tr class="gm-table__tr">' +
            '<td class="gm-table__td font-medium">' +
            escapeHtml(r.user_label || r.user_email) +
            '</td>' +
            '<td class="gm-table__td text-[var(--text-muted)]">' +
            escapeHtml(r.user_email) +
            '</td>' +
            '<td class="gm-table__td tabular-nums">' +
            fmt(r.total_requests) +
            '</td>' +
            '<td class="gm-table__td tabular-nums">' +
            fmt(r.tokens_total) +
            '</td></tr>'
        )
        .join('');
    }

    function renderTopLLMs(rows) {
      const tbody = document.getElementById('top-llms-tbody');
      if (!tbody) return;
      if (!rows || !rows.length) {
        tbody.innerHTML = '<tr><td colspan="4" class="gm-table__empty">No LLM usage in the last 24h</td></tr>';
        return;
      }
      tbody.innerHTML = rows
        .map(
          (r) =>
            '<tr class="gm-table__tr">' +
            '<td class="gm-table__td font-medium">' +
            escapeHtml(r.llm_name) +
            '</td>' +
            '<td class="gm-table__td">' +
            escapeHtml(r.provider) +
            '</td>' +
            '<td class="gm-table__td tabular-nums">' +
            fmt(r.total_requests) +
            '</td>' +
            '<td class="gm-table__td tabular-nums">' +
            fmt(r.tokens_total) +
            '</td></tr>'
        )
        .join('');
    }

    async function loadOverview() {
      try {
        const res = await fetch('/api/v1/metrics/overview', { credentials: 'include' });
        if (!res.ok) return;
        const d = await res.json();

        if (d.checked_at) {
          set('metrics-updated', 'Updated ' + new Date(d.checked_at).toLocaleString() + (d.version ? ' · v' + d.version : ''));
        }

        renderHealth(d.health_components, d.health_status);

        const combined = d.chat_combined || {};
        const w5 = combined.last_5m || {};
        const w24 = combined.last_24h || {};
        set('snap-req-5m', fmt(w5.requests));
        set('snap-tok-5m', fmt(w5.tokens_total));
        set('snap-err-5m', fmt(w5.error_count));
        set('snap-req-24h', fmt(w24.requests));
        set('snap-tok-24h', fmt(w24.tokens_total));
        set('snap-users-24h', fmt(w24.unique_users));

        const p = d.platform || {};
        set('plat-users', fmt(p.users));
        set('plat-api-keys', fmt(p.api_keys));
        set('plat-agents', fmt(p.agents));
        set('plat-agents-on', fmt(p.agents_enabled));
        set('plat-llms', fmt(p.llms));
        set('plat-llms-on', fmt(p.llms_enabled));
        set('plat-knowledge', fmt(p.knowledge));
        set('plat-datasources', fmt(p.datasources));
        set('plat-retrievers', fmt(p.data_retrievers));
        set('plat-tools', fmt(p.tools));
        set('plat-mcp', fmt(p.mcp_servers));
        set('plat-sessions', fmt(p.sessions));
        set('plat-messages', fmt(p.messages));
        set('plat-jobs-pending', fmt(p.jobs_pending));
        set('plat-jobs-running', fmt(p.jobs_running));
        set('plat-failed', fmt(p.failed_jobs));
        renderKnowledgeStatus(p.knowledge_by_status);

        const s = d.sessions || {};
        set('sess-total', fmt(s.total));
        set('sess-5m', fmt(s.active_5m));
        set('sess-24h', fmt(s.active_24h));
        set('sess-messages', fmt(s.messages_total));

        const blocks = document.getElementById('chat-blocks');
        if (blocks) {
          blocks.innerHTML =
            renderWindowTable(d.chat_combined || {}) +
            renderWindowTable(d.chat_external || {}) +
            renderWindowTable(d.chat_ui || {});
        }

        renderTopLLMs(d.top_llms_24h);
        renderTopUsers(d.top_users_24h);
      } catch (_e) {
        set('metrics-updated', 'Failed to load metrics');
      }
    }

    async function loadPrometheus() {
      try {
        const res = await fetch('/metrics');
        if (!res.ok) {
          set('metric-scrape', 'Error');
          return;
        }
        const text = await res.text();
        const pre = document.getElementById('prometheus-raw');
        if (pre) pre.textContent = text;
        const uptime = text.match(/gratia_uptime_seconds (\d+)/);
        const memory = text.match(/gratia_memory_alloc_bytes (\d+)/);
        const goroutines = text.match(/gratia_goroutines (\d+)/);
        if (uptime) {
          const secs = parseInt(uptime[1], 10);
          set('metric-uptime', Math.floor(secs / 3600) + 'h ' + Math.floor((secs % 3600) / 60) + 'm');
        }
        function mbFromMatch(m) {
          return m ? (parseInt(m[1], 10) / 1024 / 1024).toFixed(1) + ' MB' : null;
        }
        const heapInuse = text.match(/gratia_heap_inuse_bytes (\d+)/);
        const heapSys = text.match(/gratia_heap_sys_bytes (\d+)/);
        const gc = text.match(/gratia_gc_cycles_total (\d+)/);
        const memMb = mbFromMatch(memory);
        if (memMb) set('metric-memory', memMb);
        const hi = mbFromMatch(heapInuse);
        if (hi) set('metric-heap-inuse', hi);
        const hs = mbFromMatch(heapSys);
        if (hs) set('metric-heap-sys', hs);
        if (goroutines) set('metric-goroutines', goroutines[1]);
        if (gc) set('metric-gc', gc[1]);
        set('metric-scrape', 'OK');
      } catch (_e) {
        set('metric-scrape', 'Unavailable');
      }
    }

    loadOverview();
    loadPrometheus();
    setInterval(() => {
      loadOverview();
      loadPrometheus();
    }, 30000);
