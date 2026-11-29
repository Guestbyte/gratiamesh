/* g2ModelsTryPart — Try drawer for enabled chat LLMs on the models list */
(function () {
  window.g2ModelsTryPart = function () {
    return {
      tryOpen: false,
      tryModel: null,
      trySessionId: '',
      tryMessages: [],
      tryDraft: '',
      tryBusy: false,
      tryError: '',
      tryLoading: false,
      tryPendingAttachments: [],
      _tryCache: {},

      canTryModel(m) {
        if (!m) return false;
        const kind = typeof this.type === 'function' ? this.type(m) : '';
        if (kind === 'embeddings' || kind === 'decisions') return false;
        const type = String(m.type || m.Type || kind || '').toLowerCase();
        if (type && type !== 'llm' && type !== 'chat') return false;
        return m.enabled !== false;
      },

      openTry(m) {
        if (!this.canTryModel(m)) return;
        const id = String(m.id);
        const cached = this._tryCache[id];
        this.tryModel = m;
        this.tryOpen = true;
        this.tryError = '';
        this.clearTryPending();
        if (cached && cached.sessionId) {
          this.trySessionId = cached.sessionId;
          this.tryMessages = cached.messages || [];
          this.tryDraft = cached.draft || '';
          this.scrollTryToEnd();
        } else {
          this.trySessionId = '';
          this.tryMessages = [];
          this.tryDraft = '';
          this.ensureTrySession();
        }
        if (typeof document !== 'undefined' && document.body) {
          document.body.classList.add('g2-try-open');
        }
      },

      closeTry() {
        if (this.tryModel && this.tryModel.id) {
          this._tryCache[String(this.tryModel.id)] = {
            sessionId: this.trySessionId,
            messages: this.tryMessages,
            draft: this.tryDraft,
          };
        }
        this.tryOpen = false;
        this.tryModel = null;
        this.clearTryPending();
        if (typeof document !== 'undefined' && document.body) {
          document.body.classList.remove('g2-try-open');
        }
      },

      async ensureTrySession() {
        if (!this.tryModel || this.tryBusy) return;
        this.tryBusy = true;
        this.tryLoading = true;
        this.tryError = '';
        try {
          const res = await fetch('/api/v1/playground/sessions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({
              llm_id: this.tryModel.id,
              title: this.tryModel.name || 'Try',
            }),
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            this.tryError =
              data.error || this.t('agentEdit.tryStartFailed', 'Could not start try session.');
            return;
          }
          this.trySessionId = data.session_id || data.id || '';
          this.tryMessages = [];
          if (!this.trySessionId) {
            this.tryError = this.t('agentEdit.tryStartFailed', 'Could not start try session.');
          }
        } catch (_e) {
          this.tryError = this.t('playground.connectionError', 'Connection error.');
        } finally {
          this.tryBusy = false;
          this.tryLoading = false;
        }
      },

      async resetTry() {
        if (this.tryBusy) return;
        if (this.tryModel && this.tryModel.id) delete this._tryCache[String(this.tryModel.id)];
        this.trySessionId = '';
        this.tryMessages = [];
        this.tryDraft = '';
        this.tryError = '';
        this.clearTryPending();
        await this.ensureTrySession();
      },

      clearTryPending() {
        (this.tryPendingAttachments || []).forEach((a) => {
          if (a && a.preview) URL.revokeObjectURL(a.preview);
        });
        this.tryPendingAttachments = [];
      },

      tryAttachmentURL(att) {
        return window.gmTryDrawer ? window.gmTryDrawer.attachmentURL(att) : '';
      },
      tryIsImageAtt(att) {
        return window.gmTryDrawer ? window.gmTryDrawer.isImageAtt(att) : false;
      },
      tryMsgAttachments(m) {
        return window.gmTryDrawer ? window.gmTryDrawer.messageAttachments(m) : [];
      },

      async tryPickFiles(ev) {
        const files = ev && ev.target && ev.target.files ? Array.from(ev.target.files) : [];
        if (ev && ev.target) ev.target.value = '';
        if (!files.length) return;
        if (!this.trySessionId) await this.ensureTrySession();
        if (!this.trySessionId) return;
        for (const file of files) {
          const att = await window.gmTryDrawer.uploadSessionImage(
            this.trySessionId,
            file,
            this.t.bind(this),
          );
          if (att) this.tryPendingAttachments.push(att);
        }
      },

      removeTryPending(idx) {
        const a = this.tryPendingAttachments[idx];
        if (a && a.preview) URL.revokeObjectURL(a.preview);
        this.tryPendingAttachments.splice(idx, 1);
      },

      tryOnEnter(e) {
        if (e.ctrlKey || e.metaKey) return;
        e.preventDefault();
        this.trySend();
      },

      scrollTryToEnd() {
        this.$nextTick(() => {
          const el = document.querySelector('[data-testid="v2-models-try-thread"]');
          if (el) el.scrollTop = el.scrollHeight;
        });
      },

      async trySend() {
        const text = (this.tryDraft || '').trim();
        const attIds = (this.tryPendingAttachments || []).map((a) => a.id).filter(Boolean);
        if ((!text && !attIds.length) || this.tryBusy || !this.trySessionId) return;
        this.tryBusy = true;
        this.tryError = '';
        this.tryDraft = '';
        const pendingSnap = [...this.tryPendingAttachments];
        this.tryPendingAttachments = [];
        const optimistic = {
          role: 'user',
          content: text,
          _optimistic: true,
          attachments: pendingSnap.map((a) => ({
            id: a.id,
            file_name: a.name,
            content_type: a.type,
            download_url: a.download_url || a.preview,
          })),
        };
        this.tryMessages.push(optimistic);
        this.scrollTryToEnd();
        try {
          const res = await fetch('/api/v1/playground/sessions/' + this.trySessionId + '/run', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({ message: text || ' ', attachment_ids: attIds }),
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            this.tryError = data.error || this.t('playground.runFailed', 'The run failed.');
            this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
            this.tryDraft = text;
            this.tryPendingAttachments = pendingSnap;
            return;
          }
          pendingSnap.forEach((a) => {
            if (a.preview) URL.revokeObjectURL(a.preview);
          });
          await this.reloadTryMessages();
        } catch (_e) {
          this.tryError = this.t('playground.sendConnectionError', 'Connection error while sending.');
          this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
          this.tryDraft = text;
          this.tryPendingAttachments = pendingSnap;
        } finally {
          this.tryBusy = false;
          this.scrollTryToEnd();
        }
      },

      async reloadTryMessages() {
        if (!this.trySessionId) return;
        try {
          const res = await fetch(
            '/api/v1/playground/sessions/' + this.trySessionId + '/messages',
            { credentials: 'include' },
          );
          const data = res.ok ? await res.json() : [];
          this.tryMessages = Array.isArray(data) ? data : data.messages || [];
        } catch (_e) {
          /* keep optimistic */
        }
      },

      tryStrip(m) {
        return window.gmRunTrace ? window.gmRunTrace.compactStrip(m) : '';
      },

      /* Deep-link: /admin/build/models/?try=<llmId> */
      openTryFromQuery() {
        try {
          const id = new URLSearchParams(window.location.search).get('try');
          if (!id || !this.models || !this.models.length) return;
          const m = this.models.find((x) => String(x.id) === String(id));
          if (m && this.canTryModel(m)) this.openTry(m);
        } catch (_e) {
          /* ignore */
        }
      },
    };
  };
})();
