document.addEventListener('alpine:init', () => {
  window.Alpine.data('gEmbedChat', () => ({
    channelId: '',
    token: '',
    agentId: '',
    agentName: '',
    agentAvatar: '',
    welcome: '',
    brandName: 'GratiaMesh',
    brandAvatar: '',
    showPoweredBy: true,
    booting: true,
    bootError: '',
    messages: [],
    draft: '',
    busy: false,
    streaming: false,
    error: '',
    sessionId: '',
    aborter: null,
    tNew: 'New chat',
    placeholder: 'Message…',

    channelIdFromPath() {
      const parts = (window.location.pathname || '').split('/').filter(Boolean);
      // /embed/{uuid}
      if (parts[0] === 'embed' && parts[1]) return parts[1];
      return '';
    },

    authHeaders(json) {
      const h = { Authorization: 'Bearer ' + this.token };
      if (json) h['Content-Type'] = 'application/json';
      return h;
    },

    renderMd(text) {
      if (window.gmChatMarkdown && typeof window.gmChatMarkdown.render === 'function') {
        return window.gmChatMarkdown.render(text || '');
      }
      const d = document.createElement('div');
      d.textContent = text || '';
      return d.innerHTML;
    },

    async init() {
      this.channelId = this.channelIdFromPath();
      if (!this.channelId) {
        this.booting = false;
        this.bootError = 'Missing channel id in URL.';
        return;
      }
      try {
        if (window.gmApplyBranding) await window.gmApplyBranding();
        const brand = document.querySelector('[data-gm-brand-name]');
        if (brand) this.brandName = brand.textContent || this.brandName;
        const img = document.querySelector('img[data-gm-brand-avatar]');
        if (img && img.src && !img.hidden) this.brandAvatar = img.src;
      } catch (_e) { /* branding optional */ }

      try {
        const res = await fetch('/api/v1/embed/' + encodeURIComponent(this.channelId) + '/session', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: '{}',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.bootError = data.error || 'This embed channel is unavailable.';
          this.booting = false;
          return;
        }
        this.token = data.access_token;
        this.agentId = data.agent_id;
        this.agentName = data.agent_name || 'Assistant';
        this.agentAvatar = data.agent_avatar || '';
        this.welcome = data.welcome_message || '';
        this.booting = false;
        this.$nextTick(() => {
          const el = document.querySelector('[data-testid="embed-input"]');
          if (el) el.focus();
        });
      } catch (_e) {
        this.bootError = 'Could not start embed session.';
        this.booting = false;
      }
    },

    newChat() {
      if (this.aborter) try { this.aborter.abort(); } catch (_e) {}
      this.sessionId = '';
      this.messages = [];
      this.error = '';
      this.draft = '';
      this.busy = false;
      this.streaming = false;
    },

    async send() {
      const text = (this.draft || '').trim();
      if (!text || this.busy || this.bootError) return;
      this.error = '';
      this.draft = '';
      this.busy = true;
      this.messages.push({ role: 'user', content: text });
      this.scrollBottom();

      try {
        if (!this.sessionId) {
          const createRes = await fetch('/api/v1/chat/sessions', {
            method: 'POST',
            headers: this.authHeaders(true),
            body: JSON.stringify({
              agent_id: this.agentId,
              metadata: { source: 'web-embed', channel_id: this.channelId },
            }),
          });
          if (!createRes.ok) {
            this.error = 'Could not start a conversation.';
            this.messages.pop();
            this.draft = text;
            return;
          }
          const created = await createRes.json();
          this.sessionId = created.session_id;
        }

        const runRes = await fetch('/api/v1/agents/' + this.agentId + '/run?stream=1', {
          method: 'POST',
          headers: this.authHeaders(true),
          body: JSON.stringify({
            message: text,
            session_id: this.sessionId,
            stream: true,
          }),
        });
        if (!runRes.ok) {
          const t = await runRes.text().catch(() => '');
          this.error = t || 'The assistant could not reply.';
          return;
        }
        this.streaming = true;
        this.messages.push({ role: 'assistant', content: '' });
        const ai = this.messages.length - 1;
        this.aborter = new AbortController();
        const sse = window.gmAgentRunSSE;
        try {
          await sse.consumeAgentRunSSE(runRes, {
            signal: this.aborter.signal,
            onStep: (payload) => {
              this.messages[ai] = sse.applyActivityStep(this.messages[ai], payload);
              this.scrollBottom();
            },
            onDelta: (piece) => {
              this.messages[ai].content = (this.messages[ai].content || '') + piece;
              this.scrollBottom();
            },
          });
        } catch (streamErr) {
          if (!this.messages[ai].content) this.messages.pop();
          this.error = (streamErr && streamErr.message) || 'Stream failed';
        } finally {
          this.streaming = false;
          this.aborter = null;
        }
      } catch (_e) {
        this.error = 'Something went wrong sending your message.';
      } finally {
        this.busy = false;
        this.scrollBottom();
      }
    },

    progressBubbles(m) {
      return window.gmAgentRunSSE ? window.gmAgentRunSSE.progressBubbles(m) : [];
    },
    timelineSteps(m) {
      return window.gmAgentRunSSE ? window.gmAgentRunSSE.timelineSteps(m) : [];
    },

    scrollBottom() {
      this.$nextTick(() => {
        const main = document.querySelector('[data-testid="embed-messages"]');
        if (main) main.scrollTop = main.scrollHeight;
      });
    },
  }));
});
