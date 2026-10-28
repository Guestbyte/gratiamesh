document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2AssistantWidget', () => ({
    // Gate
    visible: false,
    ready: false,
    agentId: '',
    llmId: '',
    gateReason: '',

    // Panel
    open: false,
    loading: false,
    panelW: 0,
    panelH: 0,
    fullscreen: false,
    agentAvatar: '',

    // Chat
    sessionId: '',
    messages: [],
    draft: '',
    busy: false,
    streaming: false,
    chatError: '',
    pendingAttachments: [],

    suggestions: [
      { id: 'health', label: 'System status', text: 'Show the health and overall status of this instance.' },
      { id: 'agents', label: 'List agents', text: 'List all agents and their configuration.' },
      { id: 'metrics', label: 'Metrics overview', text: 'Show the metrics overview and usage KPIs.' },
    ],

    t(key, fallback, params) {
      return window.t ? window.t(key, fallback, params) : (fallback || key);
    },
    notify(message, type) {
      if (window.gmToast) { window.gmToast({ message, type: type || 'info' }); return; }
    },

    // Minimal safe Markdown renderer (tables, headings, code, emphasis, lists).
    // Input is HTML-escaped first, then transformed, so no raw HTML passes through.
    md(text) {
      if (!text) return '';
      const src = String(text);
      const esc = (s) =>
        String(s)
          .replace(/&/g, '&amp;')
          .replace(/</g, '&lt;')
          .replace(/>/g, '&gt;')
          .replace(/"/g, '&quot;');

      let html = esc(src);

      // Fenced code blocks first: keep them verbatim.
      html = html.replace(/```([^\n`]*)```/g, (m, lang) => {
        const code = m.slice(3, -3).replace(/\n?$/, '');
        const l = lang && lang.trim();
        return '<pre class="g2-aw-md__pre"><code' + (l ? ' class="lang-' + l + '"' : '') + '>' + esc(code) + '</code></pre>';
      });

      // Tables: | a | b | / |---|---| / | 1 | 2 |
      const lines = html.split('\n');
      for (let i = 0; i < lines.length; i++) {
        if (!lines[i].includes('|')) continue;
        let j = i;
        while (j < lines.length && lines[j].includes('|')) j++;
        const blockLines = lines.slice(i, j);
        if (blockLines.length < 2) continue;
        const isSep = (l) => /^\s*\|?[\s:|-]+\|[\s:|-]*$/.test(l) && l.includes('-');
        if (!isSep(blockLines[1])) continue;
        const header = blockLines[0];
        const body = blockLines.slice(2).filter((l) => !isSep(l));
        if (body.length === 0) continue;
        const cell = (c) => '<td>' + this.mdInline(c.trim().replace(/^\|/, '').replace(/\|$/, '')) + '</td>';
        const colsOf = (l) => l.split('|');
        const hcells = colsOf(header).filter((c) => c.trim() !== '' || colsOf(header).length === 2);
        const th = hcells.map((c) => '<th>' + this.mdInline(c.trim()) + '</th>').join('');
        let trs = '';
        for (const l of body) {
          const cells = colsOf(l).filter((c) => c.trim() !== '' || colsOf(header).length === 2);
          trs += '<tr>' + cells.map((x) => cell(x)).join('') + '</tr>';
        }
        const tbl = '<table class="g2-aw-md__table"><thead><tr>' + th + '</tr></thead><tbody>' + trs + '</tbody></table>';
        lines.splice(i, j - i, tbl);
        i += 0;
      }
      html = lines.join('\n');

      // Headings
      html = html.replace(/^######\s+(.*)$/gm, (m, t) => '<h6>' + this.mdInline(t) + '</h6>');
      html = html.replace(/^#####\s+(.*)$/gm, (m, t) => '<h5>' + this.mdInline(t) + '</h5>');
      html = html.replace(/^####\s+(.*)$/gm, (m, t) => '<h4>' + this.mdInline(t) + '</h4>');
      html = html.replace(/^###\s+(.*)$/gm, (m, t) => '<h3>' + this.mdInline(t) + '</h3>');
      html = html.replace(/^##\s+(.*)$/gm, (m, t) => '<h2>' + this.mdInline(t) + '</h2>');
      html = html.replace(/^#\s+(.*)$/gm, (m, t) => '<h1>' + this.mdInline(t) + '</h1>');

      // Unordered lists (lines starting with - or *)
      const lists = [];
      const ulRe = /(^|\n)((?:[ \t]*[-*][ \t]+[^\n]*\n?)+)/g;
      html = html.replace(ulRe, (m, lead, body) => {
        const items = body.split('\n').filter((l) => l.trim()).map((l) => {
          const li = l.replace(/^\s*[-*]\s+/, '');
          return '<li>' + this.mdInline(li) + '</li>';
        }).join('');
        return lead + '<ul class="g2-aw-md__ul">' + items + '</ul>';
      });

      // Ordered lists
      html = html.replace(/(^|\n)((?:[ \t]*\d+[.)][ \t]+[^\n]*\n?)+)/g, (m, lead, body) => {
        const items = body.split('\n').filter((l) => l.trim()).map((l) => {
          const li = l.replace(/^\s*\d+[.)]\s+/, '');
          return '<li>' + this.mdInline(li) + '</li>';
        }).join('');
        return lead + '<ol class="g2-aw-md__ol">' + items + '</ol>';
      });

      // Paragraphs + line breaks
      const blocks = html.split(/\n{2,}/);
      html = blocks.map((b) => {
        const t = b.replace(/\n+/g, '<br>');
        if (/^\s*<(h[1-6]|ul|ol|pre|table)/.test(t)) return t;
        return '<p class="g2-aw-md__p">' + t + '</p>';
      }).join('\n');

      return html;
    },

    mdInline(s) {
      return String(s || '')
        .replace(/`([^`]+)`/g, '<code class="g2-aw-md__code">$1</code>')
        .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
        .replace(/__([^_]+)__/g, '<strong>$1</strong>')
        .replace(/\*([^*]+)\*/g, '<em>$1</em>')
        .replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_match, label, href) => {
          const safety = window.GratiaMarkdownSafety;
          if (!safety || !safety.isSafeMarkdownHref(href)) return label;
          return '<a href="' + href + '" target="_blank" rel="noopener noreferrer nofollow">' + label + '</a>';
        });
    },

    get canSend() {
      return !!this.draft.trim() || !!this.pendingAttachments.length;
    },

    async init() {
      this.loadStored();
      this.resolveAvatar();
      const params = new URLSearchParams(window.location.search);
      const openOnStart = params.get('assistant') === 'open';
      await this.probe();
      this.resolveAvatar();
      if (openOnStart && this.visible) {
        this.open = true;
        params.delete('assistant');
        const qs = params.toString();
        const next = window.location.pathname + (qs ? '?' + qs : '') + window.location.hash;
        history.replaceState(null, '', next);
      }
      if (this.visible && this.open) this.ensureSession();
    },

    loadStored() {
      try {
        const raw = localStorage.getItem('gm.v2.assistant');
        if (raw) {
          const s = JSON.parse(raw);
          this.agentId = s.agentId || '';
          this.sessionId = s.sessionId || '';
          this.panelW = Number(s.panelW) || 0;
          this.panelH = Number(s.panelH) || 0;
          this.fullscreen = !!s.fullscreen;
        }
      } catch (_e) {}
    },
    saveStored() {
      try {
        localStorage.setItem('gm.v2.assistant', JSON.stringify({
          agentId: this.agentId,
          sessionId: this.sessionId,
          panelW: this.panelW || 0,
          panelH: this.panelH || 0,
          fullscreen: this.fullscreen || false,
        }));
      } catch (_e) {}
    },

    // Probe: platform_assistant.use + assistant ready via dedicated endpoint.
    async probe() {
      const me = await this.fetchJSON('/api/v1/auth/me');
      const perms = (me && Array.isArray(me.permissions)) ? me.permissions : [];
      if (!me || !perms.includes('platform_assistant.use')) return;

      // 2) Assistant readiness.
      const status = await this.fetchJSON('/api/v1/platform/assistant');
      if (status && typeof status.ready === 'boolean') {
        this.ready = status.ready;
        this.gateReason = status.reason || '';
        if (this.ready) { this.agentId = status.agentId || ''; this.llmId = status.llmId || ''; }
      } else {
        // Fallback: find gratia-assistant in the agents list.
        const agents = await this.fetchJSON('/api/v1/agents');
        const list = Array.isArray(agents) ? agents : (agents && agents.agents) || [];
        const asst = list.find((a) => a.indicator === 'gratia-assistant');
        if (asst && asst.enabled && asst.llmId) {
          this.ready = true;
          this.agentId = asst.id;
          this.llmId = asst.llmId;
        }
      }

      this.visible = this.ready && !!this.agentId;
    },

    async fetchJSON(url, options) {
      try {
        const res = await fetch(url, { credentials: 'include', ...options });
        if (!res.ok) return null;
        return await res.json();
      } catch (_e) { return null; }
    },

    toggle() {
      this.open = !this.open;
      if (this.open) this.ensureSession();
    },

    /* ---- Avatar ---- */
    resolveAvatar() {
      let url = '';
      if (this.agentId) url = '/api/v1/agents/' + this.agentId + '/avatar';
      if (!url) {
        const img = document.querySelector('img[data-gm-brand-avatar]');
        url = (img && img.src && !img.hidden) ? img.src : '';
      }
      this.agentAvatar = url;
      return url;
    },

    /* ---- Fullscreen ---- */
    toggleFullscreen() {
      this.fullscreen = !this.fullscreen;
      this.saveStored();
    },

    /* ---- Panel resize (top-left grip; panel anchors bottom-right) ---- */
    PANEL_MIN_W: 320,
    PANEL_MIN_H: 360,

    get awPanelStyle() {
      if (!this.panelW && !this.panelH) return '';
      return (this.panelW ? 'width:' + this.panelW + 'px;' : '') + (this.panelH ? 'height:' + this.panelH + 'px;' : '');
    },

    clampPanelSize(w, h) {
      const maxW = Math.max(this.PANEL_MIN_W, window.innerWidth - 48);
      const maxH = Math.max(this.PANEL_MIN_H, window.innerHeight - 140);
      return {
        w: Math.round(Math.min(Math.max(w, this.PANEL_MIN_W), maxW)),
        h: Math.round(Math.min(Math.max(h, this.PANEL_MIN_H), maxH)),
      };
    },

    currentPanelSize() {
      const el = this.$refs && this.$refs.panel;
      if (!el) return { w: this.panelW || 416, h: this.panelH || 600 };
      const r = el.getBoundingClientRect();
      return { w: this.panelW || r.width, h: this.panelH || r.height };
    },

    startResize(ev) {
      if (!this.open || (ev.button !== undefined && ev.button !== 0)) return;
      ev.preventDefault();
      const cur = this.currentPanelSize();
      this._rs = { x: ev.clientX, y: ev.clientY, w: cur.w, h: cur.h };
      const move = (m) => {
        const c = this.clampPanelSize(this._rs.w + (this._rs.x - m.clientX), this._rs.h + (this._rs.y - m.clientY));
        this.panelW = c.w;
        this.panelH = c.h;
      };
      const up = () => {
        document.body.classList.remove('g2-aw-resizing');
        window.removeEventListener('pointermove', move);
        this.saveStored();
      };
      document.body.classList.add('g2-aw-resizing');
      window.addEventListener('pointermove', move);
      window.addEventListener('pointerup', up, { once: true });
    },

    nudgePanelSize(dw, dh) {
      const cur = this.currentPanelSize();
      const c = this.clampPanelSize(cur.w + dw, cur.h + dh);
      this.panelW = c.w;
      this.panelH = c.h;
      this.saveStored();
    },

    resetPanelSize() {
      this.panelW = 0;
      this.panelH = 0;
      this.saveStored();
    },

    async ensureSession() {
      if (this.sessionId && this.messages.length) return;
      if (this.sessionId) {
        const state = await this.loadMessages();
        if (state !== 'missing') return;
      }
      if (!this.agentId || this.busy) return;
      this.loading = true;
      this.chatError = '';
      try {
        const res = await fetch('/api/v1/playground/sessions', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({
            agent_id: this.agentId,
            title: 'Admin assistant',
            metadata: { source: 'admin-assistant-widget' },
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.chatError = data.error || this.t('assistantWidget.startFailed', 'Could not start the conversation.');
          return;
        }
        this.sessionId = data.session_id || data.id || '';
        this.saveStored();
        await this.loadMessages();
      } catch (_e) {
        this.chatError = this.t('assistantWidget.connectionError', 'Connection error.');
      } finally {
        this.loading = false;
      }
    },

    async loadMessages() {
      if (!this.sessionId) return 'missing';
      this.loading = true;
      try {
        const res = await fetch('/api/v1/playground/sessions/' + this.sessionId + '/messages', { credentials: 'include' });
        if (res.status === 404) {
          // localStorage can outlive the row (wipe, deleted chat). Drop it so
          // the next ensureSession creates a real playground session.
          this.sessionId = '';
          this.messages = [];
          this.saveStored();
          return 'missing';
        }
        const data = res.ok ? await res.json() : [];
        this.messages = Array.isArray(data) ? data : (data.messages || []);
        return res.ok ? 'ok' : 'error';
      } catch (_e) {
        this.messages = this.messages || [];
        return 'error';
      } finally {
        this.loading = false;
        this.scrollToEnd();
      }
    },

    async newConversation() {
      if (this.busy) return;
      const wasOpen = this.open;
      if (this.sessionId) {
        try {
          await fetch('/api/v1/playground/sessions/' + this.sessionId, { method: 'DELETE', credentials: 'include' });
        } catch (_e) {}
      }
      this.sessionId = '';
      this.messages = [];
      this.draft = '';
      this.chatError = '';
      this.pendingAttachments = [];
      this.saveStored();
      if (wasOpen) await this.ensureSession();
    },

    async quickStart(text) {
      this.draft = text;
      await this.send();
    },

    msgAttachments(m) {
      return (m && (m.attachments || m.Attachments)) || [];
    },
    attachmentURL(att) {
      if (!att) return '';
      return att.download_url || att.url || (att.id ? '/api/v1/playground/attachments/' + att.id : '');
    },

    onEnter(e) {
      if (e.ctrlKey || e.metaKey) return;
      e.preventDefault();
      this.send();
    },
    onFilesSelected(ev) {
      const input = ev && ev.target;
      const files = input && input.files ? [...input.files] : [];
      if (files.length) this.uploadFiles(files);
      if (input) input.value = '';
    },
    async uploadFiles(fileList) {
      if (!this.sessionId || this.busy) return;
      for (const file of fileList) {
        if (!file.type || !file.type.startsWith('image/')) {
          this.notify(this.t('assistantWidget.imagesOnly', 'Only images are supported (PNG, JPEG, WebP, GIF).'), 'warning');
          continue;
        }
        if (file.size > 25 * 1024 * 1024) {
          this.notify(this.t('assistantWidget.fileTooLarge', 'File too large: {name} (max 25 MB)', { name: file.name }), 'warning');
          continue;
        }
        const fd = new FormData();
        fd.append('file', file);
        try {
          const res = await fetch('/api/v1/playground/sessions/' + this.sessionId + '/attachments', {
            method: 'POST', body: fd, credentials: 'include',
          });
          if (!res.ok) {
            const err = await res.json().catch(() => ({}));
            throw new Error(err.error || res.statusText || 'upload failed');
          }
          const data = await res.json();
          this.pendingAttachments.push({
            id: data.id,
            name: data.file_name || file.name,
            type: data.content_type || file.type,
            preview: data.download_url || URL.createObjectURL(file),
            download_url: data.download_url,
          });
        } catch (err) {
          this.notify(this.t('assistantWidget.uploadFailed', 'Failed to upload {name}: {error}', {
            name: file.name, error: (err && err.message) || String(err),
          }), 'error');
        }
      }
    },

    scrollToEnd() {
      this.$nextTick(() => {
        const el = this.$refs && this.$refs.body;
        if (el) el.scrollTop = el.scrollHeight;
      });
    },

    formatRunError(data, status) {
      if (!data || typeof data !== 'object') {
        return this.t('assistantWidget.runFailed', 'The assistant failed to reply.');
      }
      if (data.error === 'token_quota_exceeded') {
        const used = data.used != null ? Number(data.used).toLocaleString() : '?';
        const limit = data.limit != null ? Number(data.limit).toLocaleString() : '?';
        const period = data.period || 'day';
        const subject = data.subject || 'user';
        let msg = this.t(
          'assistantWidget.quotaExceeded',
          'Token quota exceeded ({subject}): {used} / {limit} per {period}.',
          { subject, used, limit, period },
        );
        if (data.resets_at) {
          msg += ' ' + this.t(
            'assistantWidget.quotaResets',
            'Resets at {when}.',
            { when: data.resets_at },
          );
        }
        if (data.message && String(data.message).trim()) {
          // Keep API detail as secondary line for ops.
          msg += ' ' + String(data.message).trim();
        }
        return msg;
      }
      if (data.message) return String(data.message);
      if (data.error) {
        const code = String(data.error);
        if (status === 403) {
          if (code === 'forbidden') {
            return this.t(
              'assistantWidget.sessionForbidden',
              'This chat session is not available for your account. Start a new conversation.',
            );
          }
          return this.t('assistantWidget.forbidden', 'Forbidden ({error}).', { error: code });
        }
        if (status === 503 && /provider.*disabled/i.test(code + (data.message || ''))) {
          return this.t(
            'assistantWidget.providerDisabled',
            'The LLM provider is disabled. Re-enable it under Build → Models → Providers.',
          );
        }
        return code;
      }
      return this.t('assistantWidget.runFailed', 'The assistant failed to reply.');
    },

    async send() {
      const text = this.draft.trim();
      const attIds = this.pendingAttachments.map((a) => a.id).filter(Boolean);
      if ((!text && !attIds.length) || this.busy) return;
      await this.ensureSession();
      if (!this.sessionId) return;

      this.busy = true;
      this.chatError = '';
      this.draft = '';
      const pendingSnap = [...this.pendingAttachments];
      this.pendingAttachments = [];
      const optimistic = {
        role: 'user', content: text, _optimistic: true,
        attachments: pendingSnap.map((a) => ({
          id: a.id, file_name: a.name, content_type: a.type, download_url: a.download_url || a.preview,
        })),
      };
      this.messages.push(optimistic);
      this.scrollToEnd();

      try {
        const res = await fetch('/api/v1/agents/' + this.agentId + '/run?stream=1', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ session_id: this.sessionId, message: text || ' ', attachment_ids: attIds, stream: true }),
        });
        const ct = res.headers.get('content-type') || '';
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.chatError = this.formatRunError(data, res.status);
          if (data && data.error === 'token_quota_exceeded') {
            this.notify(this.chatError, 'warning');
          }
          this.messages = this.messages.filter((m) => m !== optimistic);
          this.draft = text;
          this.pendingAttachments = pendingSnap;
          return;
        }
        if (ct.includes('text/event-stream') && res.body) {
          this.streaming = true;
          this.messages.push({ role: 'assistant', content: '' });
          const ai = this.messages.length - 1;
          const acc = await this.consumeSSE(res, (chunk) => {
            this.messages[ai].content += chunk;
            this.scrollToEnd();
          }, (payload) => {
            this.applyActivityStep(ai, payload);
            this.scrollToEnd();
          });
          this.streaming = false;
          const keptSteps = this.messages[ai] && (this.messages[ai].steps || []).length;
          if (!acc.trim() && !keptSteps) {
            this.messages.pop();
            this.chatError = this.t('assistantWidget.emptyReply', 'The assistant returned an empty reply.');
            return;
          }
        }
        pendingSnap.forEach((a) => { if (a.preview && a.preview.startsWith('blob:')) URL.revokeObjectURL(a.preview); });
        await this.loadMessages();
      } catch (_e) {
        this.chatError = this.t('assistantWidget.sendConnectionError', 'Connection error while sending.');
        this.messages = this.messages.filter((m) => m !== optimistic);
        this.draft = text;
        this.pendingAttachments = pendingSnap;
      } finally {
        this.streaming = false;
        this.busy = false;
        this.scrollToEnd();
      }
    },

    applyActivityStep(ai, payload) {
      let step;
      try { step = JSON.parse(payload); } catch (_e) { return; }
      if (!step || !step.label) return;
      const msg = this.messages[ai];
      if (!msg) return;
      const steps = (msg.steps || []).slice();
      const id = step.id || String(step.seq || steps.length);
      const idx = steps.findIndex((s) => (s.id || String(s.seq)) === id);
      if (idx >= 0) steps.splice(idx, 1, step);
      else steps.push(step);
      this.messages[ai] = Object.assign({}, msg, { steps: steps });
    },

    async consumeSSE(res, onDelta, onStep) {
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let sseBuf = '';
      let acc = '';
      let sseEvent = '';
      let done = false;
      const sseText = (payload) => {
        try {
          const v = JSON.parse(payload);
          if (typeof v === 'string') return v;
        } catch (_e) { /* raw */ }
        return payload;
      };
      while (!done) {
        const { value, done: d } = await reader.read();
        done = d;
        if (!value) continue;
        sseBuf += decoder.decode(value, { stream: !done });
        const lines = sseBuf.split('\n');
        sseBuf = lines.pop() || '';
        for (let line of lines) {
          if (line.endsWith('\r')) line = line.slice(0, -1);
          if (line.startsWith('event: ')) { sseEvent = line.slice(7).trim(); continue; }
          if (!line.startsWith('data: ')) continue;
          const payload = line.slice(6);
          if (payload === '[DONE]') { done = true; break; }
          if (sseEvent === 'error') throw new Error(sseText(payload));
          if (sseEvent === 'step') {
            if (onStep) onStep(payload);
            sseEvent = '';
            continue;
          }
          const piece = sseText(payload);
          acc += piece;
          if (onDelta) onDelta(piece);
          sseEvent = '';
        }
      }
      return acc;
    },
  }));
});
