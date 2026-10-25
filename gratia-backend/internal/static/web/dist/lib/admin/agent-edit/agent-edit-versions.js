/* g2AgentEditVersionsPart — mixin for g2AgentEdit */
(function () {
  window.g2AgentEditVersionsPart = function () {
    return {
    resetVersionState() {
      this.liveVersion = 0;
      this.hasPendingDraft = false;
      this.draftSavedAt = '';
      this.versions = [];
    },

    /* ── Agent versioning (docs/PLAN_AGENT_VERSIONING.md) ───────────── */
    async refreshVersions() {
      if (!this.editingId) return;
      this.versionsLoading = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions', { credentials: 'include' });
        if (res.ok) {
          const data = await res.json();
          this.liveVersion = data.liveVersionNumber || 0;
          this.hasPendingDraft = !!data.hasPendingDraft;
          this.draftSavedAt = data.draftSavedAt || '';
          this.versions = Array.isArray(data.versions) ? data.versions : [];
        }
      } catch (_e) { /* keep previous state */ } finally {
        this.versionsLoading = false;
      }
    },
    async publishDraft() {
      if (!this.editingId || !this.hasPendingDraft) return;
      const ok = await window.gmConfirm({
        title: this.t('agents.publishTitle', 'Publish draft'),
        message: this.t('agents.publishConfirm', 'Publish the pending draft? The current live config stays in the version history as a recoverable version.'),
        confirmText: this.t('agents.publishNow', 'Publish'),
        cancelText: this.t('common.cancel', 'Cancel'),
      });
      if (!ok) return;
      this.publishing = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/publish', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({}),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          if (res.status === 409 && data.code === 'eval_hard_gate') {
            const warn = data.eval_warning || {};
            await this.showHardGateBlocked(warn);
            return;
          }
          this.error = data.error || 'Could not publish.';
          window.gmToast && window.gmToast({ message: this.error, type: 'error' });
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.publishedToast', 'Draft published as a new version'), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
        window.gmToast && window.gmToast({ message: this.error, type: 'error' });
      } finally {
        this.publishing = false;
      }
    },
    async discardDraft() {
      if (!this.editingId) return;
      const ok = await window.gmConfirm({
        title: this.t('agents.discardDraftTitle', 'Discard draft'),
        message: this.t('agents.discardDraftConfirm', 'The pending draft will be discarded. The live version is not affected.'),
        confirmText: this.t('agents.discardDraft', 'Discard draft'),
        cancelText: this.t('common.cancel', 'Cancel'),
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/draft', { method: 'DELETE', credentials: 'include' });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || 'Could not discard the draft.';
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.draftDiscardedToast', 'Draft discarded'), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      }
    },
    async restoreVersion(v) {
      if (!this.editingId || !v) return;
      const n = v.versionNumber;
      const ok = await window.gmConfirm({
        title: this.t('agents.restoreTitle', 'Restore version {n}').replace('{n}', String(n)),
        message: this.t('agents.restoreConfirm', 'Version {n} will be applied to the live agent as a new version (v{n2}). The current live config stays in the history.', { n: String(n), n2: String((this.liveVersion || 0) + 1) }),
        confirmText: this.t('agents.restoreNow', 'Restore'),
        cancelText: this.t('common.cancel', 'Cancel'),
      });
      if (!ok) return;
      this.publishing = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions/' + encodeURIComponent(n) + '/restore', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ notes: this.t('agents.restoredFromNotes', 'Restored from v{n}').replace('{n}', String(n)) }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          if (res.status === 409 && data.code === 'eval_hard_gate') {
            await this.showHardGateBlocked(data.eval_warning || {});
            return;
          }
          if (res.status === 409 && data.code === 'already_live') {
            window.gmToast && window.gmToast({ message: this.t('agents.alreadyLiveToast', 'That version is already live'), type: 'info' });
            return;
          }
          this.error = data.error || 'Could not restore the version.';
          window.gmToast && window.gmToast({ message: this.error, type: 'error' });
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.restoredToast', 'Version {n} restored').replace('{n}', String(n)), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      } finally {
        this.publishing = false;
      }
    },
    async showVersionDetail(v) {
      if (!this.editingId || !v) return;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions/' + encodeURIComponent(v.versionNumber), { credentials: 'include' });
        if (!res.ok) return;
        const data = await res.json();
        const snap = data.configSnapshot || {};
        const lines = [];
        const add = (label, val) => lines.push(label + ': ' + (val == null || val === '' ? '—' : val));
        add(this.t('common.name', 'Name'), data.configSnapshot?.name);
        add(this.t('agents.systemPrompt', 'System prompt'), data.configSnapshot?.system_prompt ? String(data.configSnapshot.system_prompt).slice(0, 400) : '—');
        add(this.t('common.tokenQuota', 'Token quota (FinOps)'), data.configSnapshot?.token_quota ? JSON.stringify(data.configSnapshot.token_quota) : '—');
        add(this.t('agents.reasoningEffort', 'Reasoning effort'), data.configSnapshot?.reasoning_effort || '—');
        const detail = lines.join('\n');
        await window.gmConfirm({
          title: this.t('agents.versionDetailTitle', 'Version {n} snapshot').replace('{n}', String(v.versionNumber)),
          message: detail,
          confirmText: this.t('common.close', 'Close'),
          cancelText: this.t('agents.restore', 'Restore'),
          infoOnly: true,
        });
      } catch (_e) { /* silent */ }
    },
    versionLabel(v) {
      const when = v.createdAt ? new Date(v.createdAt) : null;
      const date = when && !isNaN(when.getTime())
        ? when.toLocaleString(window.i18nLocale === 'es' ? 'es' : 'en', { dateStyle: 'short', timeStyle: 'short' })
        : '';
      return 'v' + v.versionNumber + ' · ' + this.t('agents.versionSource_' + (v.source || 'publish'), v.source || '') + (date ? ' · ' + date : '');
    },
    versionEvalLabel(v) {
      if (!v.evalRuns) return '';
      const pct = v.avgPassRate != null ? Math.round(v.avgPassRate * 100) + '%' : '—';
      return v.evalRuns + ' · ' + pct;
    },
    isLiveVersion(v) {
      return v.versionNumber === this.liveVersion;
    },
    get draftBadgeLabel() {
      return this.hasPendingDraft
        ? this.t('agents.draftPending', 'Draft pending')
        : this.t('agents.inSync', 'Live');
    },
    };
  };
})();
