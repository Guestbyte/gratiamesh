/* g2AgentEditTryPart — Foundry-style Try drawer (saved agent via playground session) */
(function () {
  window.g2AgentEditTryPart = function () {
    return {
      tryOpen: false,
      trySessionId: '',
      tryMessages: [],
      tryDraft: '',
      tryBusy: false,
      tryStreaming: false,
      tryError: '',
      tryLoading: false,

      toggleTry() {
        if (!this.editing || !this.editingId) return;
        this.tryOpen = !this.tryOpen;
        if (this.tryOpen) {
          this.tryError = '';
          if (this.dirty && window.gmToast) {
            window.gmToast({
              message: this.t(
                'agentEdit.tryUnsavedHint',
                'Unsaved edits are not in this try — Save first to test the latest config.',
              ),
              type: 'warning',
              duration: 4500,
            });
          }
          if (!this.trySessionId) this.ensureTrySession();
          else this.scrollTryToEnd();
        }
      },

      closeTry() {
        this.tryOpen = false;
      },

      openFullPlayground() {
        if (!this.editingId) return;
        window.location.href =
          '/admin/build/playground?agent=' + encodeURIComponent(this.editingId);
      },

      async ensureTrySession() {
        if (!this.editingId || this.tryBusy) return;
        this.tryBusy = true;
        this.tryLoading = true;
        this.tryError = '';
        try {
          const res = await fetch('/api/v1/playground/sessions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({
              agent_id: this.editingId,
              title: (this.form && this.form.name) || 'Try',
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
        this.trySessionId = '';
        this.tryMessages = [];
        this.tryDraft = '';
        this.tryError = '';
        await this.ensureTrySession();
      },

      tryOnEnter(e) {
        if (e.ctrlKey || e.metaKey) return;
        e.preventDefault();
        this.trySend();
      },

      scrollTryToEnd() {
        this.$nextTick(() => {
          const el =
            this.$el && this.$el.querySelector
              ? this.$el.querySelector('[data-testid="v2-agent-edit-try-thread"]')
              : null;
          if (el) el.scrollTop = el.scrollHeight;
        });
      },

      async trySend() {
        const text = (this.tryDraft || '').trim();
        if (!text || this.tryBusy || !this.editingId) return;
        if (!this.trySessionId) {
          await this.ensureTrySession();
          if (!this.trySessionId) return;
        }
        if (this.dirty && window.gmToast) {
          window.gmToast({
            message: this.t(
              'agentEdit.tryUnsavedHint',
              'Unsaved edits are not in this try — Save first to test the latest config.',
            ),
            type: 'warning',
            duration: 3500,
          });
        }
        this.tryBusy = true;
        this.tryError = '';
        this.tryDraft = '';
        const optimistic = { role: 'user', content: text, _optimistic: true };
        this.tryMessages.push(optimistic);
        this.scrollTryToEnd();
        try {
          const res = await fetch('/api/v1/agents/' + this.editingId + '/run?stream=1', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({
              session_id: this.trySessionId,
              stream: true,
              message: text,
            }),
          });
          if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            this.tryError = data.error || this.t('playground.runFailed', 'The run failed.');
            this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
            this.tryDraft = text;
            return;
          }
          const ct = res.headers.get('content-type') || '';
          if (ct.includes('text/event-stream') && res.body && window.gmAgentRunSSE) {
            this.tryStreaming = true;
            this.tryMessages.push({ role: 'assistant', content: '' });
            const ai = this.tryMessages.length - 1;
            const sse = window.gmAgentRunSSE;
            let acc = '';
            try {
              acc = await sse.consumeAgentRunSSE(res, {
                onDelta: (piece) => {
                  this.tryMessages[ai].content = (this.tryMessages[ai].content || '') + piece;
                  this.scrollTryToEnd();
                },
                onStep: (payload) => {
                  this.tryMessages[ai] = sse.applyActivityStep(this.tryMessages[ai], payload);
                  this.scrollTryToEnd();
                },
              });
            } catch (err) {
              this.tryMessages.pop();
              this.tryError = (err && err.message) || this.t('playground.runFailed', 'The run failed.');
              this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
              this.tryDraft = text;
              return;
            } finally {
              this.tryStreaming = false;
            }
            if (!acc.trim() && !(sse.activitySteps(this.tryMessages[ai]) || []).length) {
              this.tryMessages.pop();
              this.tryError = this.t('playground.emptyReply', 'The assistant returned an empty reply.');
              this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
              this.tryDraft = text;
              return;
            }
          } else {
            const data = await res.json().catch(() => ({}));
            if (data.response) {
              this.tryMessages.push({ role: 'assistant', content: data.response });
            }
          }
          await this.reloadTryMessages();
        } catch (_e) {
          this.tryError = this.t('playground.sendConnectionError', 'Connection error while sending.');
          this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
          this.tryDraft = text;
        } finally {
          this.tryStreaming = false;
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
          /* keep streamed buffer */
        }
      },
    };
  };
})();
