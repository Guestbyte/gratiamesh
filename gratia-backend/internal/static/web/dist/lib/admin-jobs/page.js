    const BULK_IDS_CHUNK = 200;
    const JOBS_PAGE_SIZE = 25;
    let jobsCache = [];
    let jobsTotal = 0;
    let jobsOffset = 0;
    let jobsRefreshTimer = null;
    let selectedJob = null;
    const selectedJobIds = new Set();


    function clearJobSelection() {
      selectedJobIds.clear();
      updateBulkBar();
      syncSelectAllCheckbox();
      document.querySelectorAll('.jobs-row-checkbox').forEach((el) => {
        el.checked = false;
      });
    }

    function toggleJobSelection(id, checked) {
      if (checked) selectedJobIds.add(id);
      else selectedJobIds.delete(id);
      updateBulkBar();
      syncSelectAllCheckbox();
    }

    function toggleSelectAllJobs(checked) {
      jobsCache.forEach((job) => {
        if (checked) selectedJobIds.add(job.id);
        else selectedJobIds.delete(job.id);
      });
      document.querySelectorAll('.jobs-row-checkbox').forEach((el) => {
        el.checked = checked;
      });
      updateBulkBar();
    }

    function syncSelectAllCheckbox() {
      const all = document.getElementById('jobs-select-all');
      if (!all || jobsCache.length === 0) {
        if (all) {
          all.checked = false;
          all.indeterminate = false;
        }
        return;
      }
      const onPage = jobsCache.filter((j) => selectedJobIds.has(j.id)).length;
      all.checked = onPage === jobsCache.length;
      all.indeterminate = onPage > 0 && onPage < jobsCache.length;
    }

    function updateBulkBar() {
      const bar = document.getElementById('jobs-bulk-bar');
      const countEl = document.getElementById('jobs-bulk-count');
      const requeueBtn = document.querySelector('[data-testid="jobs-bulk-requeue"]');
      const cancelBtn = document.querySelector('[data-testid="jobs-bulk-cancel"]');
      const deleteBtn = document.querySelector('[data-testid="jobs-bulk-delete"]');
      const n = selectedJobIds.size;
      if (!bar) return;
      if (n === 0) {
        bar.classList.add('hidden');
        return;
      }
      bar.classList.remove('hidden');
      countEl.textContent = n === 1 ? '1 job selected' : `${n} jobs selected`;
      if (requeueBtn) {
        requeueBtn.disabled = false;
        requeueBtn.textContent = 'Requeue selected';
      }
      if (cancelBtn) {
        cancelBtn.disabled = false;
        cancelBtn.textContent = 'Cancel selected';
      }
      if (deleteBtn) {
        deleteBtn.disabled = false;
        deleteBtn.textContent = 'Delete selected';
      }
    }

    async function bulkRequeueJobs() {
      const ids = [...selectedJobIds];
      if (!ids.length) return;
      const ok = await window.sofiaConfirm({
        title: 'Requeue jobs',
        message: `Requeue ${ids.length} selected job(s)? Only failed, completed, or running jobs are updated; others are skipped.`,
        confirmText: 'Requeue',
      });
      if (!ok) return;
      await runBulkJobAction('/api/v1/admin/background-jobs/bulk/retry', ids, 'requeued');
    }

    async function bulkCancelJobs() {
      const ids = [...selectedJobIds];
      if (!ids.length) return;
      const ok = await window.sofiaConfirm({
        title: 'Cancel jobs',
        message: `Cancel ${ids.length} selected job(s)? Only pending or running jobs are updated; others are skipped.`,
        confirmText: 'Cancel jobs',
        danger: true,
      });
      if (!ok) return;
      await runBulkJobAction('/api/v1/admin/background-jobs/bulk/cancel', ids, 'cancelled');
    }

    async function bulkDeleteJobs() {
      const ids = [...selectedJobIds];
      if (!ids.length) return;
      const ok = await window.sofiaConfirm({
        title: 'Delete jobs',
        message: `Permanently delete ${ids.length} selected job(s)? Only failed or completed rows are removed; others are skipped.`,
        confirmText: 'Delete',
        danger: true,
      });
      if (!ok) return;
      await runBulkJobAction('/api/v1/admin/background-jobs/bulk/delete', ids, 'deleted');
    }

    async function bulkDeleteFiltered() {
      const status = GMListFilters.readSelect('jobs-status') || '';
      const kind = GMListFilters.readSelect('jobs-kind') || '';
      const q = GMListFilters.readSearch('jobs-search') || '';
      if (status !== 'failed' && status !== 'completed' && status !== '') {
        await window.sofiaConfirm({
          title: 'Cannot delete',
          message: 'Set status filter to Failed or Completed (or clear it to delete both). Pending/running cannot be deleted.',
          confirmText: 'OK',
          infoOnly: true,
        });
        return;
      }
      const stLabel = status || 'failed and completed';
      const ok = await window.sofiaConfirm({
        title: 'Delete all matching jobs',
        message: `Permanently delete every failed/completed job matching the current filters (status: ${stLabel})? This cannot be undone.`,
        confirmText: 'Delete all',
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch('/api/v1/admin/background-jobs/bulk/delete-filter', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ status, kind, q }),
        });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) {
          await window.sofiaConfirm({
            title: 'Delete failed',
            message: body.error || `Request failed (${res.status})`,
            confirmText: 'OK',
            infoOnly: true,
          });
          return;
        }
        clearJobSelection();
        await loadJobs();
        await window.sofiaConfirm({
          title: 'Jobs deleted',
          message: `Deleted ${body.deleted ?? 0} job(s).`,
          confirmText: 'OK',
          infoOnly: true,
        });
      } catch (e) {
        await window.sofiaConfirm({
          title: 'Delete failed',
          message: String(e?.message || e),
          confirmText: 'OK',
          infoOnly: true,
        });
      }
    }

    async function bulkCancelFiltered() {
      const status = GMListFilters.readSelect('jobs-status') || '';
      const kind = GMListFilters.readSelect('jobs-kind') || '';
      const q = GMListFilters.readSearch('jobs-search') || '';
      const stLabel = status || 'pending and running';
      const ok = await window.sofiaConfirm({
        title: 'Cancel all matching jobs',
        message: `Cancel every pending/running job matching the current filters (status: ${stLabel})? This affects all pages, not only the visible rows.`,
        confirmText: 'Cancel all',
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch('/api/v1/admin/background-jobs/bulk/cancel-filter', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ status, kind, q }),
        });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) {
          await window.sofiaConfirm({
            title: 'Cancel failed',
            message: body.error || `Request failed (${res.status})`,
            confirmText: 'OK',
            infoOnly: true,
          });
          return;
        }
        clearJobSelection();
        await loadJobs();
        await window.sofiaConfirm({
          title: 'Jobs cancelled',
          message: `Cancelled ${body.updated ?? 0} job(s).`,
          confirmText: 'OK',
          infoOnly: true,
        });
      } catch (e) {
        await window.sofiaConfirm({
          title: 'Cancel failed',
          message: String(e?.message || e),
          confirmText: 'OK',
          infoOnly: true,
        });
      }
    }

    async function runBulkJobAction(url, ids, verb) {
      const actionVerb = verb || 'updated';
      const numericIds = ids.map((id) => Number(id)).filter((id) => Number.isFinite(id) && id > 0);
      if (!numericIds.length) {
        await window.sofiaConfirm({
          title: 'Nothing to do',
          message: 'No valid job IDs selected.',
          confirmText: 'OK',
          infoOnly: true,
        });
        return;
      }
      let totalUpdated = 0;
      let totalSkipped = 0;
      let totalRequested = 0;
      let lastError = '';
      try {
        for (let i = 0; i < numericIds.length; i += BULK_IDS_CHUNK) {
          const chunk = numericIds.slice(i, i + BULK_IDS_CHUNK);
          const res = await fetch(url, {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ids: chunk }),
          });
          const body = await res.json().catch(() => ({}));
          if (!res.ok) {
            lastError = body.error || `Request failed (${res.status})`;
            break;
          }
          totalUpdated += body.updated ?? 0;
          totalSkipped += body.skipped ?? 0;
          totalRequested += body.requested ?? chunk.length;
        }
        clearJobSelection();
        await loadJobs();
        if (lastError) {
          await window.sofiaConfirm({
            title: 'Bulk action failed',
            message: `${lastError}${totalUpdated ? ` (${totalUpdated} updated before failure)` : ''}`,
            confirmText: 'OK',
            infoOnly: true,
          });
          return;
        }
        await window.sofiaConfirm({
          title: 'Bulk action done',
          message: `${actionVerb.charAt(0).toUpperCase() + actionVerb.slice(1)} ${totalUpdated} of ${totalRequested} job(s).${totalSkipped ? ` ${totalSkipped} skipped (wrong status).` : ''}`,
          confirmText: 'OK',
          infoOnly: true,
        });
      } catch (e) {
        await window.sofiaConfirm({
          title: 'Bulk action failed',
          message: String(e?.message || e),
          confirmText: 'OK',
          infoOnly: true,
        });
      }
    }

    function statusBadge(status) {
      const map = {
        pending: 'badge-info',
        running: 'badge-warning',
        failed: 'badge-error',
        completed: 'badge-success',
      };
      return `<span class="badge ${map[status] || ''}">${status}</span>`;
    }

    function fmtTs(v) {
      if (!v) return '—';
      const d = v.Time ? new Date(v.Time) : new Date(v);
      return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString();
    }

    function textField(v) {
      if (v == null) return '';
      if (typeof v === 'object' && 'String' in v) return v.Valid ? v.String : '';
      return String(v);
    }

    function parseArgs(raw) {
      if (raw == null) return {};
      if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
      if (typeof raw !== 'string') return raw;
      try {
        return JSON.parse(raw);
      } catch (_e) {
        try {
          const decoded = atob(raw);
          return JSON.parse(decoded);
        } catch (_e2) {
          return raw;
        }
      }
    }

    function argsPreview(args) {
      try {
        const raw = JSON.stringify(parseArgs(args));
        return raw.length > 48 ? raw.slice(0, 48) + '…' : raw;
      } catch (_e) {
        return '—';
      }
    }

    function argsPretty(args) {
      try {
        return JSON.stringify(parseArgs(args), null, 2);
      } catch (_e) {
        return String(args || '{}');
      }
    }

    function buildQuery() {
      const status = GMListFilters.readSelect('jobs-status') || '';
      const kind = GMListFilters.readSelect('jobs-kind') || '';
      const q = GMListFilters.readSearch('jobs-search') || '';
      const params = new URLSearchParams();
      params.set('limit', String(JOBS_PAGE_SIZE));
      params.set('offset', String(jobsOffset));
      if (status) params.set('status', status);
      if (kind) params.set('kind', kind);
      if (q) params.set('q', q);
      return params.toString();
    }

    async function loadSummary() {
      try {
        const res = await fetch('/api/v1/admin/background-jobs/summary', { credentials: 'include' });
        if (!res.ok) return;
        const s = await res.json();
        document.getElementById('jobs-kpi-pending').textContent = s.pending ?? 0;
        document.getElementById('jobs-kpi-running').textContent = s.running ?? 0;
        document.getElementById('jobs-kpi-failed').textContent = s.failed ?? 0;
        document.getElementById('jobs-kpi-completed').textContent = s.completed ?? 0;
      } catch (_e) {}
    }

    function updateJobsPager() {
      const from = jobsTotal === 0 ? 0 : jobsOffset + 1;
      const to = Math.min(jobsOffset + jobsCache.length, jobsTotal);
      document.getElementById('jobs-range').textContent =
        jobsTotal === 0 ? '0 jobs' : `${from}–${to} of ${jobsTotal}`;
      document.getElementById('jobs-prev').disabled = jobsOffset <= 0;
      document.getElementById('jobs-next').disabled = jobsOffset + JOBS_PAGE_SIZE >= jobsTotal;
    }

    function renderJobs(items) {
      const tbody = document.getElementById('jobs-list');
      const empty = document.getElementById('jobs-empty');
      if (!items.length) {
        tbody.innerHTML = '';
        empty.classList.remove('hidden');
        return;
      }
      empty.classList.add('hidden');
      tbody.innerHTML = items.map((job) => {
        const err = textField(job.lastError);
        const checked = selectedJobIds.has(job.id) ? ' checked' : '';
        return `
          <tr class="gm-table__tr cursor-pointer" onclick="openJobDetail(${job.id})">
            <td class="gm-table__td w-10" onclick="event.stopPropagation()">
              <input
                type="checkbox"
                  class="jobs-row-checkbox form-input-checkbox"
                data-job-id="${job.id}"
                aria-label="Select job ${job.id}"
                ${checked}
                onchange="toggleJobSelection(${job.id}, this.checked)"
              />
            </td>
            <td class="gm-table__td font-mono text-xs">${job.id}</td>
            <td class="gm-table__td font-medium text-xs">${job.kind}</td>
            <td class="gm-table__td">${statusBadge(job.status)}</td>
            <td class="gm-table__td text-xs">${job.attempts}/${job.maxAttempts}</td>
            <td class="gm-table__td text-xs">${job.priority ?? 0}</td>
            <td class="gm-table__td max-w-truncate text-xs" title="${err.replace(/"/g, '&quot;')}">${err || '—'}</td>
            <td class="gm-table__td text-xs text-[var(--text-muted)]">${fmtTs(job.createdAt)}</td>
            <td class="gm-table__td text-right" onclick="event.stopPropagation()">
              <button type="button" class="btn-ghost btn-sm" title="Details" onclick="openJobDetail(${job.id})">⋯</button>
            </td>
          </tr>`;
      }).join('');
    }

    async function loadJobs() {
      try {
        const res = await fetch(`/api/v1/admin/background-jobs?${buildQuery()}`, { credentials: 'include' });
        if (!res.ok) {
          console.error('[admin-jobs] list failed', res.status);
          return;
        }
        const data = await res.json();
        jobsCache = data.items || [];
        jobsTotal = data.total || 0;
        renderJobs(jobsCache);
        updateBulkBar();
        syncSelectAllCheckbox();
        updateJobsPager();
        loadSummary();
        if (selectedJob) {
          const fresh = jobsCache.find((j) => j.id === selectedJob.id);
          if (fresh) openJobDetail(fresh.id, fresh);
        }
      } catch (e) {
        console.error('[admin-jobs] loadJobs', e);
      }
    }

    function setStatusFilter(status) {
      const el = document.getElementById('jobs-status');
      if (el) el.value = status;
      jobsOffset = 0;
      clearJobSelection();
      loadJobs();
    }

    function changeJobsPage(delta) {
      const next = jobsOffset + delta * JOBS_PAGE_SIZE;
      if (next < 0 || next >= jobsTotal) return;
      jobsOffset = next;
      clearJobSelection();
      loadJobs();
    }

    function closeJobDetail() {
      document.getElementById('jobDetailModal').classList.remove('gm-overlay-modal--open');
      selectedJob = null;
    }

    function detailActions(job) {
      const actions = [];
      if (['failed', 'completed', 'running'].includes(job.status)) {
        actions.push(`<button type="button" class="btn-primary btn-sm" onclick="retryJob(${job.id})">Requeue</button>`);
      }
      if (['pending', 'running'].includes(job.status)) {
        actions.push(`<button type="button" class="btn-secondary btn-sm" onclick="cancelJob(${job.id})">Cancel</button>`);
      }
      if (['failed', 'completed'].includes(job.status)) {
        actions.push(`<button type="button" class="btn-danger btn-sm" onclick="deleteJob(${job.id})">Delete</button>`);
      }
      return actions.join(' ');
    }

    async function openJobDetail(id, cached) {
      let job = cached || jobsCache.find((j) => j.id === id);
      if (!job) {
        try {
          const res = await fetch(`/api/v1/admin/background-jobs/${id}`, { credentials: 'include' });
          if (!res.ok) return;
          job = await res.json();
        } catch (_e) {
          return;
        }
      }
      selectedJob = job;
      document.getElementById('job-detail-title').textContent = `#${job.id} · ${job.kind}`;
      document.getElementById('job-detail-meta').textContent =
        `Worker: ${textField(job.workerId) || '—'} · Scheduled: ${fmtTs(job.scheduledAt)}`;
      document.getElementById('job-detail-badges').innerHTML =
        `${statusBadge(job.status)} <span class="badge text-xs">priority ${job.priority ?? 0}</span>`;
      document.getElementById('job-detail-fields').innerHTML = `
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-4 gap-y-2">
          <div><dt class="text-[var(--text-muted)]">Attempts</dt><dd>${job.attempts}/${job.maxAttempts}</dd></div>
          <div><dt class="text-[var(--text-muted)]">Created</dt><dd>${fmtTs(job.createdAt)}</dd></div>
          <div><dt class="text-[var(--text-muted)]">Started</dt><dd>${fmtTs(job.startedAt)}</dd></div>
          <div><dt class="text-[var(--text-muted)]">Completed</dt><dd>${fmtTs(job.completedAt)}</dd></div>
          <div><dt class="text-[var(--text-muted)]">Heartbeat</dt><dd>${fmtTs(job.heartbeatAt)}</dd></div>
        </div>`;
      document.getElementById('job-detail-args').textContent = argsPretty(job.args);
      document.getElementById('job-detail-error').textContent = textField(job.lastError) || '(none)';
      document.getElementById('job-detail-actions').innerHTML = detailActions(job);
      document.getElementById('jobDetailModal').classList.add('gm-overlay-modal--open');
    }

    async function retryJob(id) {
      const ok = await window.sofiaConfirm({
        title: 'Requeue job',
        message: 'Reset this job to pending and run it again?',
        confirmText: 'Requeue',
      });
      if (!ok) return;
      try {
        await fetch(`/api/v1/admin/background-jobs/${id}/retry`, { method: 'POST', credentials: 'include' });
        await loadJobs();
        if (selectedJob && selectedJob.id === id) await openJobDetail(id);
      } catch (_e) {}
    }

    async function cancelJob(id) {
      const ok = await window.sofiaConfirm({
        title: 'Cancel job',
        message: 'Mark this job as failed and stop processing?',
        confirmText: 'Cancel job',
        danger: true,
      });
      if (!ok) return;
      try {
        await fetch(`/api/v1/admin/background-jobs/${id}/cancel`, { method: 'POST', credentials: 'include' });
        await loadJobs();
        if (selectedJob && selectedJob.id === id) await openJobDetail(id);
      } catch (_e) {}
    }

    async function deleteJob(id) {
      const ok = await window.sofiaConfirm({
        title: 'Delete job',
        message: 'Permanently delete this job record?',
        confirmText: 'Delete',
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch(`/api/v1/admin/background-jobs/${id}`, { method: 'DELETE', credentials: 'include' });
        if (!res.ok) {
          const body = await res.json().catch(() => ({}));
          await window.sofiaConfirm({
            title: 'Delete failed',
            message: body.error || `Request failed (${res.status}). Only failed or completed jobs can be deleted.`,
            confirmText: 'OK',
            infoOnly: true,
          });
          return;
        }
        closeJobDetail();
        await loadJobs();
      } catch (e) {
        await window.sofiaConfirm({
          title: 'Delete failed',
          message: String(e?.message || e),
          confirmText: 'OK',
          infoOnly: true,
        });
      }
    }

    function kindLabel(kind) {
      const labels = {
        ReconcileBifrostJob: 'Reconcile Bifrost',
        SyncKnowledgeWebJob: 'Sync Web',
        SyncKnowledgeS3Job: 'Sync S3',
        IngestKnowledgeDocumentJob: 'Ingest document',
      };
      return labels[kind] || kind;
    }

    async function setKindPaused(kind, paused) {
      const action = paused ? 'pause' : 'resume';
      const ok = await window.sofiaConfirm({
        title: paused ? 'Pause job kind' : 'Resume job kind',
        message: paused
          ? `Pause ${kindLabel(kind)}? Running jobs of this kind finish; no new ones are claimed or enqueued.`
          : `Resume ${kindLabel(kind)}? Pending jobs and schedulers can run again.`,
        confirmText: paused ? 'Pause' : 'Resume',
        danger: paused,
      });
      if (!ok) return;
      try {
        const res = await fetch(`/api/v1/admin/background-jobs/kinds/${encodeURIComponent(kind)}`, {
          method: 'PATCH',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ paused }),
        });
        if (!res.ok) {
          const body = await res.json().catch(() => ({}));
          await window.sofiaConfirm({
            title: 'Update failed',
            message: body.error || `Request failed (${res.status})`,
            confirmText: 'OK',
            infoOnly: true,
          });
          return;
        }
        await loadJobKinds();
        await loadJobs();
      } catch (e) {
        await window.sofiaConfirm({
          title: 'Update failed',
          message: String(e?.message || e),
          confirmText: 'OK',
          infoOnly: true,
        });
      }
    }

    function updateJobKindsMenuLabel(pausedCount) {
      const summary = document.querySelector('.gm-jobs-kinds-menu__trigger');
      if (!summary) return;
      summary.textContent =
        pausedCount > 0 ? `Job kinds (${pausedCount} paused)` : 'Job kinds';
    }

    async function loadJobKinds() {
      const body = document.getElementById('jobs-kind-policies-body');
      if (!body) return;
      try {
        const res = await fetch('/api/v1/admin/background-jobs/kinds', { credentials: 'include' });
        if (!res.ok) {
          body.textContent = `Could not load kinds (${res.status}).`;
          return;
        }
        const data = await res.json();
        const items = Array.isArray(data.items) ? data.items : [];
        updateJobKindsMenuLabel(items.filter((r) => r.paused).length);
        if (!items.length) {
          body.textContent = 'No job kinds configured.';
          return;
        }
        body.innerHTML =
          '<div class="overflow-x-auto">' +
          '<table class="gm-table w-full text-xs"><thead><tr class="gm-table__tr">' +
          '<th class="gm-table__th text-left">Kind</th>' +
          '<th class="gm-table__th text-left">Description</th>' +
          '<th class="gm-table__th text-left">Queue</th>' +
          '<th class="gm-table__th text-left">Paused</th>' +
          '</tr></thead><tbody>' +
          items
            .map((row) => {
              const q = `${row.pending || 0}p · ${row.running || 0}r · ${row.failed || 0}f`;
              const paused = !!row.paused;
              return `<tr class="gm-table__tr">
                <td class="gm-table__td font-mono whitespace-nowrap">${escapeHtml(row.kind)}</td>
                <td class="gm-table__td max-w-md">${escapeHtml(row.description || '')}</td>
                <td class="gm-table__td whitespace-nowrap text-[var(--text-muted)]">${escapeHtml(q)}</td>
                <td class="gm-table__td">
                  <button type="button" class="${paused ? 'btn-primary' : 'btn-secondary'} btn-sm"
                    data-kind="${escapeHtml(row.kind)}"
                    data-paused="${paused ? '1' : '0'}"
                    data-testid="kind-pause-${escapeHtml(row.kind)}"
                    onclick="setKindPaused(this.dataset.kind, this.dataset.paused === '1' ? false : true)">
                    ${paused ? 'Resume' : 'Pause'}
                  </button>
                </td>
              </tr>`;
            })
            .join('') +
          '</tbody></table></div>';
      } catch (e) {
        body.textContent = String(e?.message || e);
      }
    }

    GMListFilters.wire({
      searchId: 'jobs-search',
      filterIds: ['jobs-status', 'jobs-kind'],
      onFilter: () => {
        jobsOffset = 0;
        clearJobSelection();
        loadJobs();
      },
    });

    document.getElementById('jobs-kinds-menu')?.addEventListener('toggle', function () {
      if (this.open) loadJobKinds();
    });

    loadJobKinds();
    loadJobs();
    jobsRefreshTimer = setInterval(loadJobs, 15000);
    window.addEventListener('beforeunload', () => clearInterval(jobsRefreshTimer));

    // Expose handlers used by inline onclick attributes in jobs.astro.
    Object.assign(window, {
      loadJobs,
      loadJobKinds,
      setStatusFilter,
      changeJobsPage,
      clearJobSelection,
      toggleJobSelection,
      toggleSelectAllJobs,
      bulkRequeueJobs,
      bulkCancelJobs,
      bulkDeleteJobs,
      bulkCancelFiltered,
      bulkDeleteFiltered,
      openJobDetail,
      closeJobDetail,
      setKindPaused,
      retryJob,
      cancelJob,
      deleteJob,
    });
