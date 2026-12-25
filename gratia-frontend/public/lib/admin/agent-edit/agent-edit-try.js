/* g2AgentEditTryPart — Foundry-style Try drawer (saved agent + image attachments) */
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
      tryPendingAttachments: [],
      traceDetail: null,
      sandboxes: [],
      sandboxLogsText: '',

      tryWidth: 420,

      toggleTry() {
        if (!this.editing || !this.editingId) return;
        this.tryOpen = !this.tryOpen;
        if (this.tryOpen) {
          this.initTryWidth();
          this.tryError = '';
          this._tryUnsavedHint(4500);
          if (!this.trySessionId) this.ensureTrySession();
          else this.scrollTryToEnd();
        }
      },

      closeTry() {
        this.tryOpen = false;
      },

      _tryUnsavedHint(duration) {
        if (!this.dirty || !window.gmToast) return;
        window.gmToast({
          message: this.t(
            'agentEdit.tryUnsavedHint',
            'Unsaved edits are not in this try — Save first to test the latest config.',
          ),
          type: 'warning',
          duration: duration || 3500,
        });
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
          this.clearTryPending();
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
          const el =
            this.$el && this.$el.querySelector
              ? this.$el.querySelector('[data-testid="v2-agent-edit-try-thread"]')
              : null;
          if (el) el.scrollTop = el.scrollHeight;
        });
      },

      async trySend() {
        const text = (this.tryDraft || '').trim();
        const attIds = (this.tryPendingAttachments || []).map((a) => a.id).filter(Boolean);
        if ((!text && !attIds.length) || this.tryBusy || !this.editingId) return;
        if (!this.trySessionId) {
          await this.ensureTrySession();
          if (!this.trySessionId) return;
        }
        this._tryUnsavedHint(3500);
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
          const res = await fetch('/api/v1/agents/' + this.editingId + '/run?stream=1', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'Accept-Language': 'en' },
            credentials: 'include',
            body: JSON.stringify({
              session_id: this.trySessionId,
              stream: true,
              message: text || ' ',
              attachment_ids: attIds,
            }),
          });
          if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            this.tryError = data.error || this.t('playground.runFailed', 'The run failed.');
            this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
            this.tryDraft = text;
            this.tryPendingAttachments = pendingSnap;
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
              this.tryPendingAttachments = pendingSnap;
              return;
            } finally {
              this.tryStreaming = false;
            }
            if (!acc.trim() && !(sse.activitySteps(this.tryMessages[ai]) || []).length) {
              this.tryMessages.pop();
              this.tryError = this.t('playground.emptyReply', 'The assistant returned an empty reply.');
              this.tryMessages = this.tryMessages.filter((m) => m !== optimistic);
              this.tryDraft = text;
              this.tryPendingAttachments = pendingSnap;
              return;
            }
          } else {
            const data = await res.json().catch(() => ({}));
            if (data.response) {
              this.tryMessages.push({ role: 'assistant', content: data.response });
            }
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

      tryStrip(m) {
        return window.gmRunTrace ? window.gmRunTrace.compactStrip(m) : '';
      },
      formatToolLatency(ms) {
        return window.gmRunTrace ? window.gmRunTrace.formatLatencyMs(ms) : (ms ? ms + ' ms' : '—');
      },
      tryActivitySteps(m) {
        return window.gmAgentRunSSE ? window.gmAgentRunSSE.activitySteps(m) : (m && (m.steps || m.executionSteps)) || [];
      },
      tryProgressStyle() {
        return this.form && this.form.cpProgressStyle === 'timeline' ? 'timeline' : 'chat_bubbles';
      },
      tryProgressBubbles(m) {
        return window.gmAgentRunSSE ? window.gmAgentRunSSE.progressBubbles(m, this.tryProgressStyle()) : [];
      },
      tryTimelineSteps(m) {
        return window.gmAgentRunSSE ? window.gmAgentRunSSE.timelineSteps(m, this.tryProgressStyle()) : this.tryActivitySteps(m);
      },
      tryCitations(m) {
        return window.gmRunTrace ? window.gmRunTrace.citationsOf(m) : (m && m.citations) || [];
      },
      setTryWidth(px) {
        const n = Math.max(360, Math.min(800, Number(px) || 420));
        this.tryWidth = n;
        try { localStorage.setItem('gm.tryDrawerWidth', String(n)); } catch (_e) { /* ignore */ }
        if (typeof document !== 'undefined' && document.documentElement) {
          document.documentElement.style.setProperty('--g2-try-w', n + 'px');
        }
      },
      initTryWidth() {
        let n = 420;
        try {
          const raw = localStorage.getItem('gm.tryDrawerWidth');
          if (raw) n = Number(raw) || 420;
        } catch (_e) { /* ignore */ }
        this.setTryWidth(n);
      },
      async openTryTrace(m) {
        if (!window.gmRunTrace) return;
        if (!this.sandboxes.length) {
          this.sandboxes = await window.gmRunTrace.resolveSandboxes();
        }
        this.sandboxLogsText = '';
        this.traceDetail = window.gmRunTrace.detailFromMessage(m);
      },
      closeTraceDetail() {
        this.traceDetail = null;
        this.sandboxLogsText = '';
      },
      exportTraceDetail() {
        if (!this.traceDetail) return;
        const blob = new Blob([JSON.stringify(this.traceDetail, null, 2)], { type: 'application/json' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = 'try-trace.json';
        a.click();
        URL.revokeObjectURL(url);
      },
      traceStrip(d) {
        return window.gmRunTrace ? window.gmRunTrace.compactStrip(d) : '';
      },
      isMcpTool(t) {
        return window.gmRunTrace ? window.gmRunTrace.isMcpTool(t) : false;
      },
      mcpServerOf(t) {
        return window.gmRunTrace ? window.gmRunTrace.mcpServerOf(t) : '';
      },
      sandboxForTool(t) {
        if (!window.gmRunTrace) return null;
        return window.gmRunTrace.matchSandbox(this.sandboxes, window.gmRunTrace.mcpServerOf(t));
      },
      graphToolsSummary(d) {
        if (!window.gmRunTrace) return [];
        return window.gmRunTrace.graphSummary(window.gmRunTrace.toolsOf(d));
      },
      async openSandboxLogs(sb) {
        if (!sb || !sb.id || !window.gmRunTrace) return;
        try {
          this.sandboxLogsText = await window.gmRunTrace.fetchSandboxLogs(sb.id, 200);
        } catch (err) {
          this.sandboxLogsText = err?.message || 'Could not load logs';
        }
      },
      hasDoomLoopTool(detail) {
        const tools = detail?.trace?.tools || [];
        return tools.some(
          (tool) => typeof tool?.result === 'string' && tool.result.trimStart().startsWith('[gratia:doom_loop]'),
        );
      },
    };
  };
})();
