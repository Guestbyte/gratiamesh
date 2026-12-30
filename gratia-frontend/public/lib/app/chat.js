    document.addEventListener('alpine:init', () => {
      window.Alpine.data('gAppChat', () => ({
        sessionId: '',
        sessions: [],
        sessionsLoaded: false,
        sessionQuery: '',
        agents: [],
        agentsLoaded: false,
        messages: [],
        hasMore: false,
        draft: '',
        busy: false,
        streaming: false,
        error: '',
        pendingAttachments: [],
        previewAtt: null,
        profileOpen: false,
        sideOpen: false,
        itemMenu: '',
        renamingId: null,
        renameVal: {},
        editingId: null,
        editContent: {},
        thinkingVal: {},
        citationOpen: {},
        dragOver: false,
        exportOpen: false,
        sandboxOpen: false,
        sandboxData: { session: null, commands: [], artifacts: [], workspace_files: [], data_files: [], pending_approvals: [] },
        sandboxTimer: null,
        aborter: null,
        pendingApprovals: [],
        activeRunId: '',
        runPollAborter: null,
        userName: '…',
        userEmail: '',
        userInitial: '?',
        defaultAgent: null,
        showPoweredBy: true,
        locale: 'en',
        myDocs: [],
        myDocsLoaded: false,
        uploadingDoc: false,
        ase: {},
        agentMenuOpen: false,
        favoriteAgentIds: [],
        favoriteLlmIds: [],
        sessionsHasMore: false,
        sessionsOffset: 0,
        sessionsLoadingMore: false,
        showScrollFab: false,

        get filteredSessions() {
          const q = this.sessionQuery.trim().toLowerCase();
          if (!q) return this.sessions;
          return this.sessions.filter((s) => this.sessionTitle(s).toLowerCase().includes(q));
        },
        get orderedSessions() {
          const list = [...this.filteredSessions];
          list.sort((a, b) => {
            const pa = this.sessionPinned(a) ? 1 : 0;
            const pb = this.sessionPinned(b) ? 1 : 0;
            if (pa !== pb) return pb - pa;
            const ta = Date.parse(a.lastActiveAt || a.last_active_at || a.createdAt || 0) || 0;
            const tb = Date.parse(b.lastActiveAt || b.last_active_at || b.createdAt || 0) || 0;
            return tb - ta;
          });
          return list;
        },
        get agentsForPicker() {
          const fav = new Set(this.favoriteAgentIds || []);
          const list = [...(this.agents || [])];
          list.sort((a, b) => {
            const fa = fav.has(a.id) ? 1 : 0;
            const fb = fav.has(b.id) ? 1 : 0;
            if (fa !== fb) return fb - fa;
            return String(a.name || '').localeCompare(String(b.name || ''));
          });
          return list;
        },
        get activeModelLabel() {
          const a = this.defaultAgent;
          if (!a) return 'No assistant';
          return a.llmDisplayName || a.llm_display_name || (a.llmId ? 'Model linked' : 'Default model');
        },
        get assistantName() { return (this.defaultAgent && this.defaultAgent.name) || 'Assistant'; },
        get assistantAvatar() { return (this.assistantName || 'A').slice(0, 1).toUpperCase(); },
        // Image avatar of the active agent; falls back to the instance
        // branding avatar (Grati mascot by default) when unset.
        get assistantAvatarImg() {
          const direct = window.gmAgentAvatarUrl ? window.gmAgentAvatarUrl(this.defaultAgent) : '';
          if (direct) return direct;
          const img = document.querySelector('img[data-gm-brand-avatar]');
          return (img && img.src && !img.hidden) ? img.src : '';
        },

        attUrl(id) { return id ? '/api/v1/chat/attachments/' + id : ''; },
        attPreviewUrl(att) {
          if (!att) return '';
          return att.preview || (att.id ? this.attUrl(att.id) : (att.download_url || ''));
        },
        attDownloadUrl(att) {
          if (!att) return '';
          const base = att.id ? this.attUrl(att.id) : (att.download_url || att.preview || '');
          if (!base || base.startsWith('blob:') || base.startsWith('data:')) return base;
          return base + (base.includes('?') ? '&' : '?') + 'download=1';
        },
        attIsImage(att) {
          if (!att) return false;
          const ct = String(att.content_type || '').toLowerCase();
          if (ct) return ct.startsWith('image/');
          const name = String(att.file_name || att.name || '');
          return !name || /\.(png|jpe?g|webp|gif)$/i.test(name);
        },
        attIsPdf(att) {
          if (!att) return false;
          const ct = String(att.content_type || '').toLowerCase();
          return ct === 'application/pdf' || /\.pdf$/i.test(String(att.file_name || att.name || ''));
        },
        openAttPreview(att) { if (att && this.attPreviewUrl(att)) this.previewAtt = att; },
        closeAttPreview() { this.previewAtt = null; },

        normalizeMessages(list) {
          return (list || []).map((m) => {
            const out = Object.assign({}, m);
            if (Array.isArray(out.executionSteps) && out.executionSteps.length && !out.steps) {
              out.steps = out.executionSteps;
            }
            return out;
          });
        },

        sessionTitle(s) {
          if (s.title && String(s.title).trim()) return String(s.title).trim();
          const meta = this.parseSessionMeta(s);
          if (meta.preview) return String(meta.preview);
          return 'New conversation';
        },
        parseSessionMeta(s) {
          if (!s) return {};
          let m = s.metadata;
          if (!m) return {};
          if (typeof m === 'string') {
            try {
              const bin = atob(m);
              const bytes = new Uint8Array(bin.length);
              for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
              m = JSON.parse(new TextDecoder().decode(bytes));
            } catch (_e) {
              try { m = JSON.parse(m); } catch (_e2) { return {}; }
            }
          }
          return (m && typeof m === 'object') ? m : {};
        },
        sessionPinned(s) { return !!this.parseSessionMeta(s).pinned; },
        normalizeSession(s) {
          const out = Object.assign({}, s);
          out.metadata = this.parseSessionMeta(s);
          return out;
        },
        sessionGroups() {
          const now = Date.now();
          const day = 86400000;
          const g = { pinned: [], today: [], week: [], older: [] };
          for (const s of this.orderedSessions) {
            if (this.sessionPinned(s)) { g.pinned.push(s); continue; }
            const t = Date.parse(s.lastActiveAt || s.last_active_at || s.createdAt || 0) || 0;
            const age = now - t;
            if (age < day) g.today.push(s);
            else if (age < 7 * day) g.week.push(s);
            else g.older.push(s);
          }
          return g;
        },
        isFavoriteAgent(id) { return (this.favoriteAgentIds || []).includes(id); },
        async patchPreferences(partial) {
          const prefs = Object.assign({}, (window.__gmMe && window.__gmMe.preferences) || {}, partial);
          try {
            const res = await fetch('/api/v1/users/me', {
              method: 'PATCH',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ preferences: prefs }),
            });
            if (res.ok) {
              const u = await res.json();
              window.__gmMe = u;
            }
          } catch (_e) {}
        },

        // --- Markdown rendering (see /lib/app/chat-markdown.js) ---
        escapeHTML(s) { return window.gmAppMarkdown.escapeHTML(s); },
        inlineMarkup(s) { return window.gmAppMarkdown.inlineMarkup(s); },
        isMdTableSep(line) { return window.gmAppMarkdown.isMdTableSep(line); },
        isMdTableRow(line) { return window.gmAppMarkdown.isMdTableRow(line); },
        mdCells(line) { return window.gmAppMarkdown.mdCells(line); },
        renderMarkdown(md) { return window.gmAppMarkdown.renderMarkdown(md); },

        // --- drafts (multi-thread persistence, G12) ---
        draftKey() { return 'gratia.app.draft.' + (this.sessionId || 'new'); },
        persistDraft() {
          this.$nextTick(() => { try { localStorage.setItem(this.draftKey(), this.draft || ''); } catch (_e) {} });
        },
        loadDraft() {
          try { return localStorage.getItem(this.draftKey()) || ''; } catch (_e) { return ''; }
        },
        clearDraftStorage() {
          try { localStorage.removeItem(this.draftKey()); } catch (_e) {}
        },

        async init() {
          if (!window.__gmAppSideEsc) {
            window.__gmAppSideEsc = true;
            document.addEventListener('keydown', (e) => {
              if (e.key !== 'Escape') return;
              const root = document.getElementById('app-wrap');
              if (root && root.__x && root.__x.$data && root.__x.$data.sideOpen) {
                root.__x.$data.sideOpen = false;
              }
            });
          }
          await this.loadMe();
          await this.loadAgents();
          this.loadBranding();
          this.loadMyDocs();
          this.$nextTick(() => this.bindCodeCopy());
          await this.loadSessions();
          let deep = '';
          try { deep = sessionStorage.getItem('gratia.app.deeplink') || ''; if (deep) sessionStorage.removeItem('gratia.app.deeplink'); } catch (_e) {}
          const pathMatch = location.pathname.match(/^\/app\/c\/([0-9a-f-]{36})/i);
          if (pathMatch) deep = pathMatch[1];
          const qs = new URLSearchParams(location.search);
          const sid = deep || qs.get('session');
          if (sid) await this.openSession(sid);
          else this.draft = this.loadDraft();
          const tr = this.$refs && this.$refs.transcript;
          if (tr) tr.addEventListener('scroll', () => { this.showScrollFab = !this.autoScroll(); });
          this.focusInput();
        },

        bindCodeCopy() {
          const el = this.$refs && this.$refs.transcript;
          if (!el) return;
          el.addEventListener('click', (ev) => {
            const btn = ev.target && ev.target.closest('[data-code]');
            if (btn) {
              const codeEl = btn.closest('.app-code') && btn.closest('.app-code').querySelector('code');
              if (codeEl) { this.copyText(codeEl.textContent || ''); btn.textContent = 'Copied'; setTimeout(() => { btn.textContent = 'Copy'; }, 1500); }
            }
          });
        },

        /* ---- init data ---- */
        async loadMe() {
          try {
            const res = await fetch('/api/v1/auth/me', { credentials: 'include' });
            if (!res.ok) { window.location.replace('/app/login'); return; }
            const u = await res.json();
            const name = u.name || u.email || 'user';
            this.userName = name;
            this.userEmail = u.email || '';
            this.userInitial = name.slice(0, 1).toUpperCase();
            this.locale = (u.preferences && u.preferences.locale) || 'en';
            if (u.preferences) {
              if (u.preferences.default_agent_id) {
                this.defaultAgent = { id: u.preferences.default_agent_id };
              }
              this.favoriteAgentIds = Array.isArray(u.preferences.favorite_agent_ids) ? u.preferences.favorite_agent_ids : [];
              this.favoriteLlmIds = Array.isArray(u.preferences.favorite_llm_ids) ? u.preferences.favorite_llm_ids : [];
            }
            window.__gmMe = u;
          } catch (_e) { window.location.replace('/app/login'); }
        },
        async loadSessions(append) {
          const offset = append ? this.sessionsOffset : 0;
          try {
            const res = await fetch(`/api/v1/chat/sessions?limit=50&offset=${offset}`, { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const batch = (data.sessions || []).map((s) => this.normalizeSession(s)).filter((s) => s.agentId || s.agent_id);
            if (append) this.sessions = this.sessions.concat(batch);
            else this.sessions = batch;
            this.sessionsHasMore = !!data.has_more;
            this.sessionsOffset = this.sessions.length;
          } catch (_e) {}
          this.sessionsLoaded = true;
        },
        async loadMoreSessions() {
          if (!this.sessionsHasMore || this.sessionsLoadingMore) return;
          this.sessionsLoadingMore = true;
          try { await this.loadSessions(true); } finally { this.sessionsLoadingMore = false; }
        },
        async loadAgents() {
          try {
            const res = await fetch('/api/v1/agents', { credentials: 'include' });
            if (!res.ok) return;
            const list = await res.json();
            const arr = Array.isArray(list) ? list : (list.agents || []);
            this.agents = arr.filter((a) => a.enabled !== false);
            if (this.defaultAgent?.id) {
              const match = this.agents.find((a) => a.id === this.defaultAgent.id);
              this.defaultAgent = match || this.defaultAgent;
            }
            if (!this.defaultAgent?.id && this.agents.length) {
              const chat = this.agents.find((a) => a.indicator === 'chat-assistant') || this.agents[0];
              this.defaultAgent = chat;
            }
          } finally { this.agentsLoaded = true; }
        },
        async loadBranding() {
          try {
            const res = await fetch('/api/v1/branding', { credentials: 'include', cache: 'no-store' });
            if (!res.ok) return;
            const b = await res.json();
            this.showPoweredBy = b.show_powered_by !== false;
            window.gmApplyBranding && window.gmApplyBranding(b);
          } catch (_e) {}
        },

        /* ---- Mis Documentos (Q1.4) ---- */
        async loadMyDocs() {
          if (this.myDocsLoaded) return;
          try {
            const res = await fetch('/api/v1/chat/my-documents', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.myDocs = data.documents || [];
            this.myDocsLoaded = true;
          } catch (_e) {}
        },
        async uploadMyDoc(file) {
          if (!file) return;
          if (!/\.(pdf|txt|md|docx?|xlsx?|pptx?|json|csv|png|jpe?g|webp)$/i.test(file.name || '')) {
            this.error = 'Unsupported file type: ' + file.name + '.';
            return;
          }
          if (file.size > 25 * 1024 * 1024) {
            this.error = 'File too large: ' + file.name + ' (max 25 MB).';
            return;
          }
          this.uploadingDoc = true;
          try {
            const fd = new FormData();
            fd.append('file', file);
            const res = await fetch('/api/v1/chat/my-documents', { method: 'POST', body: fd, credentials: 'include' });
            if (!res.ok) {
              const txt = await res.text().catch(() => '');
              this.error = 'Upload failed: ' + txt;
              return;
            }
            this.myDocsLoaded = false;
            await this.loadMyDocs();
          } catch (_e) { this.error = 'Upload failed.'; }
          finally { this.uploadingDoc = false; }
        },
        async deleteMyDoc(doc) {
          if (!doc || !doc.id) return;
          const ok = await window.gmConfirm({
            message: 'Delete "' + (doc.name || 'document') + '"?',
            confirmText: 'Delete',
            danger: true,
          });
          if (!ok) return;
          try {
            const res = await fetch('/api/v1/chat/my-documents/' + doc.id, { method: 'DELETE', credentials: 'include' });
            if (!res.ok) { this.error = 'Could not delete document.'; return; }
            this.myDocs = this.myDocs.filter((d) => d.id !== doc.id);
          } catch (_e) { this.error = 'Could not delete document.'; }
        },
        myDocStatus(d) {
          if (d.status === 'ready' || d.status === 'indexed') return 'Ready';
          if (d.status === 'pending' || d.status === 'extracting') return 'Processing…';
          if (d.status === 'error') return 'Error';
          return d.status || '—';
        },

        setDefaultAgent(a) {
          this.defaultAgent = a;
          this.patchPreferences({ default_agent_id: a.id });
        },
        async selectAgent(a) {
          if (!a) return;
          const changing = this.defaultAgent && this.defaultAgent.id !== a.id;
          if (this.sessionId && changing) {
            const ok = await window.gmConfirm({
              title: 'Change assistant',
              message: 'Changing the assistant starts a new conversation. Continue?',
              confirmText: 'New chat',
            });
            if (!ok) return;
            await this.newChat();
          }
          this.setDefaultAgent(a);
          this.agentMenuOpen = false;
        },
        async toggleFavoriteAgent(a) {
          if (!a || !a.id) return;
          const ids = [...(this.favoriteAgentIds || [])];
          const i = ids.indexOf(a.id);
          if (i >= 0) ids.splice(i, 1);
          else ids.push(a.id);
          if (ids.length > 20) ids.splice(0, ids.length - 20);
          this.favoriteAgentIds = ids;
          await this.patchPreferences({ favorite_agent_ids: ids });
        },

        /* ---- session navigation ---- */
        async newChat() {
          this.cancelRunPoll();
          this.persistDraft();
          this.sessionId = '';
          this.messages = [];
          this.pendingApprovals = [];
          this.hasMore = false;
          this.error = '';
          this.editingId = null;
          this.clearPending();
          this.draft = this.loadDraft();
          history.replaceState({}, '', '/app/');
          this.agentMenuOpen = false;
          this.focusInput();
        },
        closeMobileSide() {
          if (window.matchMedia('(max-width: 768px)').matches) this.sideOpen = false;
        },
        async openSession(id) {
          this.cancelRunPoll();
          this.closeMobileSide();
          this.persistDraft();
          this.sessionId = id;
          history.replaceState({}, '', '/app/c/' + id);
          this.error = '';
          this.messages = [];
          this.pendingApprovals = [];
          this.hasMore = false;
          this.editingId = null;
          this.draft = this.loadDraft();
          try {
            const data = await this._loadMessages(0);
            if (!data) { this.error = 'Could not load conversation.'; return; }
            this.messages = this.normalizeMessages(data.messages || []);
            this.hasMore = !!data.hasMore;
            const s = this.sessions.find((x) => x.id === id);
            const aid = s && (s.agentId || s.agent_id);
            if (aid) {
              const ag = this.agents.find((x) => x.id === aid) || { id: aid };
              this.defaultAgent = ag;
            }
            await this.loadSessionApprovals(id);
          } catch (_e) { this.error = 'Could not load conversation.'; }
          this.$nextTick(() => this.scrollBottom());
        },
        async _loadMessages(offset) {
          const res = await fetch(`/api/v1/chat/sessions/${this.sessionId}/messages?offset=${offset}&limit=200`, { credentials: 'include' });
          if (!res.ok) return null;
          return res.json().catch(() => null);
        },
        async loadEarlier() {
          if (this.busy) return;
          const offset = this.messages.length;
          try {
            const data = await this._loadMessages(offset);
            if (!data) { this.error = 'Could not load older messages.'; return; }
            const older = this.normalizeMessages(data.messages || []);
            const el = this.$refs && this.$refs.transcript;
            const anchor = el ? el.scrollHeight : 0;
            this.messages = older.concat(this.messages);
            this.hasMore = !!data.hasMore;
            this.$nextTick(() => { if (el) el.scrollTop = el.scrollHeight - anchor; });
          } catch (_e) {}
        },

        /* ---- conversation run ---- */
        async send() {
          const text = this.draft.trim();
          const attIds = this.pendingAttachments.map((a) => a.id).filter(Boolean);
          if ((!text && !attIds.length) || this.busy) return;
          if (!this.agentsLoaded) await this.loadAgents();
          this.error = '';
          this.draft = '';
          this.clearDraftStorage();
          const pendingSnap = [...this.pendingAttachments];
          this.pendingAttachments = [];
          this.messages.push({ role: 'user', content: text || ' ', id: 'u' + Date.now(), attachments: pendingSnap });
          this.busy = true;
          this.streaming = false;
          this.scrollBottom();

          let sid = this.sessionId;
          try {
            if (!sid) {
              if (!this.defaultAgent) { this.error = 'No assistant selected. Pick one above.'; await this.rollback(text); return; }
              const agent = this.agents.find((a) => a.id === this.defaultAgent.id) || this.defaultAgent;
              sid = await this.createSession(agent);
              if (!sid) { await this.rollback(text); return; }
            }
            await this.runConversation(sid, text, attIds);
          } catch (e) {
            this.error = 'Something went wrong sending your message.';
            await this.rollback(text);
          } finally {
            this.focusInput();
          }
        },
        async runConversation(sid, text, attIds) {
          const session = this.sessions.find((x) => x.id === sid);
          const agentId = session?.agentId || this.defaultAgent?.id || null;
          const body = { message: text || ' ', attachment_ids: attIds || [] };

          let ok;
          if (agentId) {
            const runRes = await fetch(`/api/v1/agents/${agentId}/run?stream=1`, {
              method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify(Object.assign({}, body, { session_id: sid, stream: true })),
            });
            ok = await this._consume(runRes, sid);
          } else {
            const runRes = await fetch(`/api/v1/chat/sessions/${sid}/run`, {
              method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify(body),
            });
            ok = await runRes.ok;
            if (ok) {
              const data = await runRes.json().catch(() => ({}));
              if (data.response) {
                this.streaming = true;
                this.messages.push({ role: 'assistant', content: data.response });
              }
            }
          }
          if (ok) {
            await this.refreshAfterSend(sid);
          } else {
            this.busy = false;
          }
        },
        // consumes SSE or JSON; appends a streaming assistant bubble
        runErrorMessage(res, raw) {
          if (!raw) return 'The assistant could not reply. Try again.';
          try {
            const data = JSON.parse(raw);
            if (data && data.error) return String(data.error);
            if (data && data.message) return String(data.message);
          } catch (_e) { /* plain text */ }
          return raw.length > 200 ? raw.slice(0, 200) + '…' : raw;
        },

        async _consume(res, sid) {
          if (!res.ok) {
            const t = await res.text().catch(() => '');
            this.error = this.runErrorMessage(res, t);
            return false;
          }
          const ct = res.headers.get('content-type') || '';
          if (res.status === 202 || ct.includes('application/json')) {
            const data = await res.json().catch(() => ({}));
            if (data && data.run_id && (data.status === 'pending' || data.status === 'running' || data.status === 'waiting_approval')) {
              return await this.pollAsyncRun(data.run_id, sid);
            }
            if (data.response) { this.streaming = true; this.messages.push({ role: 'assistant', content: data.response }); }
            return true;
          }
          this.aborter = new AbortController();
          this.streaming = true;
          this.messages.push({ role: 'assistant', content: '' });
          const ai = this.messages.length - 1;
          const sse = window.gmAgentRunSSE;
          let acc = '';
          try {
            acc = await sse.consumeAgentRunSSE(res, {
              signal: this.aborter.signal,
              onDelta: (piece) => {
                this.messages[ai].content = (this.messages[ai].content || '') + piece;
                if (this.autoScroll()) this.scrollBottom();
              },
              onStep: (payload) => {
                this.messages[ai] = sse.applyActivityStep(this.messages[ai], payload);
                if (this.autoScroll()) this.scrollBottom();
              },
            });
          } catch (streamErr) {
            this.messages.pop();
            this.error = this.runErrorMessage(res, streamErr && streamErr.message ? streamErr.message : String(streamErr));
            return false;
          } finally {
            this.streaming = false;
            this.aborter = null;
          }
          if (!String(acc).trim() && !sse.activitySteps(this.messages[ai]).length) {
            this.messages.pop();
            this.error = 'The assistant returned an empty reply.';
            return false;
          }
          return true;
        },
        cancelRunPoll() {
          if (this.runPollAborter) { try { this.runPollAborter.abort(); } catch (_e) {} }
          this.runPollAborter = null;
          this.activeRunId = '';
        },
        _sleepAbortable(ms, signal) {
          return new Promise((resolve) => {
            if (signal && signal.aborted) { resolve(); return; }
            const t = setTimeout(resolve, ms);
            if (signal) {
              signal.addEventListener('abort', () => { clearTimeout(t); resolve(); }, { once: true });
            }
          });
        },
        async pollAsyncRun(runId, sid) {
          this.cancelRunPoll();
          const ac = new AbortController();
          this.runPollAborter = ac;
          this.activeRunId = runId;
          this.busy = true;
          this.streaming = false;
          try {
            while (!ac.signal.aborted) {
              await this._sleepAbortable(1200, ac.signal);
              if (ac.signal.aborted || this.sessionId !== sid) return false;
              const r = await fetch('/api/v1/agent-runs/' + encodeURIComponent(runId), {
                credentials: 'include', cache: 'no-store', signal: ac.signal,
              });
              if (!r.ok) {
                this.error = 'No se pudo consultar el estado de la respuesta.';
                return false;
              }
              const run = await r.json().catch(() => ({}));
              const st = run.status || '';
              if (st === 'completed') {
                this.pendingApprovals = [];
                return true;
              }
              if (st === 'waiting_approval') {
                if (Array.isArray(run.pending_approvals) && run.pending_approvals.length) {
                  this.pendingApprovals = run.pending_approvals;
                } else {
                  await this.loadSessionApprovals(sid);
                }
                const data = await this._loadMessages(0);
                if (data) {
                  this.messages = this.normalizeMessages(data.messages || []);
                  this.hasMore = !!data.hasMore;
                }
                this.busy = false;
                this.$nextTick(() => this.scrollBottom());
                return false;
              }
              if (st === 'failed' || st === 'cancelled') {
                this.error = run.error || 'La ejecución no se pudo completar.';
                const data = await this._loadMessages(0);
                if (data) {
                  this.messages = this.normalizeMessages(data.messages || []);
                  this.hasMore = !!data.hasMore;
                }
                return false;
              }
            }
          } catch (e) {
            if (!ac.signal.aborted) {
              this.error = 'Se interrumpió la espera de la respuesta.';
            }
            return false;
          } finally {
            if (this.runPollAborter === ac) {
              this.runPollAborter = null;
              this.activeRunId = '';
            }
          }
          return false;
        },
        async loadSessionApprovals(sid) {
          if (!sid) { this.pendingApprovals = []; return; }
          try {
            const r = await fetch('/api/v1/hitl-requests?session_id=' + encodeURIComponent(sid), {
              credentials: 'include', cache: 'no-store',
            });
            if (!r.ok) return;
            const data = await r.json().catch(() => ({}));
            const items = Array.isArray(data.items) ? data.items : [];
            this.pendingApprovals = items.filter((ap) => ap.canDecide !== false);
          } catch (_e) {}
        },
        approvalTitle(ap) {
          const t = String((ap && (ap.toolName || ap.tool_name)) || '').toLowerCase();
          if (t === 'create_data_product') return 'Confirmar creación de almacén';
          if (t === 'delete_data_product_column') return 'Confirmar eliminación de columna';
          if (t === 'delete_record') return 'Confirmar eliminación de registro';
          if (t === 'upsert_record') return 'Confirmar guardado de datos';
          if (t === 'extend_data_product' || t === 'alter_data_product_column') return 'Confirmar cambio en almacén';
          return 'Confirmar acción';
        },
        approvalConfirmLabel(ap) {
          const t = String((ap && (ap.toolName || ap.tool_name)) || '').toLowerCase();
          if (t === 'create_data_product') return 'Sí, crear';
          if (t === 'delete_data_product_column' || t === 'delete_record') return 'Sí, eliminar';
          if (t === 'upsert_record') return 'Sí, guardar';
          if (t === 'extend_data_product' || t === 'alter_data_product_column') return 'Sí, aplicar';
          return 'Sí';
        },
        async decideApproval(ap, decision) {
          if (!ap || !ap.id || ap._deciding) return;
          ap._deciding = true;
          this.error = '';
          const runId = ap.runId || ap.run_id || '';
          const sid = this.sessionId;
          try {
            const r = await fetch('/api/v1/hitl-requests/' + encodeURIComponent(ap.id), {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ decision }),
            });
            if (!r.ok) {
              const txt = await r.text().catch(() => '');
              this.error = this.runErrorMessage(r, txt) || 'No se pudo registrar tu respuesta.';
              ap._deciding = false;
              return;
            }
            this.pendingApprovals = this.pendingApprovals.filter((x) => x.id !== ap.id);
            const moreForRun = runId && this.pendingApprovals.some((x) => (x.runId || x.run_id) === runId);
            if (runId && !moreForRun) {
              const ok = await this.pollAsyncRun(runId, sid);
              if (ok) {
                await this.refreshAfterSend(sid);
              } else {
                this.busy = false;
              }
            }
          } catch (_e) {
            this.error = 'No se pudo enviar tu respuesta. Inténtalo de nuevo.';
            ap._deciding = false;
          }
        },
        stopGeneration() {
          if (this.aborter) { try { this.aborter.abort(); } catch (_e) {} }
          this.cancelRunPoll();
          this.busy = false;
          this.streaming = false;
          // keep partial assistant bubble; refresh server to persist what streamed
          if (this.sessionId) {
            this.loadSessions();
            this.refreshAfterSend(this.sessionId);
          }
        },

        autoScroll() {
          const el = this.$refs && this.$refs.transcript;
          if (!el) return true;
          const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
          return dist < 160;
        },
        scrollBottom() {
          const el = this.$refs && this.$refs.transcript;
          if (el) el.scrollTop = el.scrollHeight;
        },

        /* ---- edit + regenerate (G1) ---- */
        beginEdit(mi) {
          const m = this.messages[mi];
          if (!m || this.busy) return;
          this.editingId = m.id;
          this.$set(this.editContent, m.id, m.content || '');
          this.$nextTick(() => {
            const inp = document.querySelector('[data-testid="app-edit-input"]');
            if (inp) inp.focus();
          });
        },
        cancelEdit(id) {
          this.editingId = null;
          delete this.editContent[id];
        },
        async saveEdit(m) {
          const newContent = (this.editContent[m.id] || '').trim();
          if (!newContent) { this.error = 'Message cannot be empty.'; return; }
          if (this.busy) return;
          const prompt = newContent;
          try {
            const upd = await fetch(`/api/v1/chat/sessions/${this.sessionId}/messages/${m.id}`, {
              method: 'PATCH', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify({ content: prompt }),
            });
            if (!upd.ok) { this.error = 'Could not update message.'; return; }
            this.editingId = null;
            await this._truncateThenRun(this.sessionId, m, prompt, false);
          } catch (_e) { this.error = 'Could not regenerate.'; }
        },
        regenerateLast(mi) {
          if (this.busy) return;
          for (let i = mi - 1; i >= 0; i--) {
            const um = this.messages[i];
            if (um && um.role === 'user') {
              this._truncateThenRun(this.sessionId, um, um.content || ' ', true);
              return;
            }
          }
          // fallback: resend last user message
          const um = this.messages[mi - 1];
          if (um) this._truncateThenRun(this.sessionId, um, um.content || ' ', true);
        },
        async _truncateThenRun(sid, pivot, promptText, keepUnsent) {
          try {
            const tr = await fetch(`/api/v1/chat/sessions/${sid}/truncate`, {
              method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify({ message_id: pivot.id }),
            });
            if (!tr.ok) { this.error = 'Could not reset conversation.'; return; }
            // keep only the messages up to (and including) the edited prompt
            this.messages = this.messages.filter((msg) => msg.ord <= pivot.ord);
            this.busy = true;
            this.streaming = false;
            this.scrollBottom();
            await this.runConversation(sid, promptText, (pivot.attachments || []).map((a) => a.id).filter(Boolean));
          } catch (_e) { this.error = 'Could not reset conversation.'; this.busy = false; }
        },

        async refreshAfterSend(sid) {
          try {
            const res = await fetch(`/api/v1/chat/sessions/${sid}/messages`, { credentials: 'include' });
            if (res.ok) {
              const data = await res.json();
              this.messages = this.normalizeMessages(data.messages || []);
              this.hasMore = !!data.hasMore;
            }
          } catch (_e) {}
          this.busy = false;
          await this.loadSessions();
          this.$nextTick(() => this.scrollBottom());
        },

        async rollback(text) {
          this.messages = this.messages.filter((m) => !(m.role === 'user' && m.content === text && String(m.id || '').startsWith('u')));
          this.busy = false;
          this.streaming = false;
          this.draft = text;
          this.persistDraft();
          this.scrollBottom();
        },

        /* ---- composer ---- */
        onKeydown(e) {
          if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); this.send(); }
        },
        pickFiles() {
          const el = this.$refs && this.$refs.fileInput;
          if (el) el.click();
        },
        clearPending() {
          (this.pendingAttachments || []).forEach((a) => { if (a.preview) URL.revokeObjectURL(a.preview); });
          this.pendingAttachments = [];
        },
        removePending(i) {
          const gone = this.pendingAttachments.splice(i, 1)[0];
          if (gone && gone.preview) URL.revokeObjectURL(gone.preview);
        },
        async onFiles(ev) {
          const input = ev && ev.target;
          const files = input && input.files ? [...input.files] : [];
          if (files.length) await this.uploadFiles(files);
          if (input) input.value = '';
        },
        async uploadFiles(fileList) {
          let sid = this.sessionId;
          if (!sid) {
            const agent = this.defaultAgent || (this.agents.length ? this.agents[0] : null);
            if (!agent) { this.error = 'No assistant selected. Pick one above.'; return; }
            const created = await this.createSession(agent);
            if (!created) return;
            sid = created;
          }
          for (const file of fileList) {
            if (!file || !file.name) continue;
            if (!this.isAcceptedFile(file)) { this.error = 'Unsupported file type: ' + file.name + '.'; continue; }
            if (file.size > 25 * 1024 * 1024) { this.error = 'File too large: ' + file.name + ' (max 25 MB).'; continue; }
            if (this.pendingAttachments.some((p) => p.name === file.name && p.size === file.size)) continue; // dedupe
            const fd = new FormData();
            fd.append('file', file);
            try {
              const res = await fetch(`/api/v1/chat/sessions/${sid}/attachments`, { method: 'POST', body: fd, credentials: 'include' });
              if (!res.ok) { this.error = 'Could not upload ' + file.name + '.'; continue; }
              const data = await res.json();
              this.pendingAttachments.push({
                id: data.id, name: data.file_name || file.name, size: file.size,
                type: data.content_type || file.type || 'application/octet-stream',
                preview: this.isImageFile(file) ? URL.createObjectURL(file) : '',
                download_url: data.download_url,
              });
            } catch (_e) { this.error = 'Could not upload ' + file.name + '.'; }
          }
        },
        async createSession(agent) {
          try {
            const createRes = await fetch('/api/v1/chat/sessions', {
              method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify({ agent_id: agent.id, metadata: { source: 'end-user-chat' } }),
            });
            if (!createRes.ok) { this.error = 'Could not start a conversation.'; return null; }
            const created = await createRes.json();
            const sid = created.session_id;
            this.sessionId = sid;
            this.hasMore = false;
            this.editContent = {};
            history.replaceState({}, '', '/app/?session=' + sid);
            await this.loadSessions();
            return sid;
          } catch (_e) { this.error = 'Could not start a conversation.'; return null; }
        },

        focusInput() {
          this.$nextTick(() => { document.querySelector('[data-testid="app-input"]') && document.querySelector('[data-testid="app-input"]').focus(); });
        },

        /* ---- session menu: rename/delete ---- */
        toggleItemMenu(id) { this.itemMenu = this.itemMenu === id ? '' : id; },
        startRename(id) {
          this.itemMenu = '';
          const s = this.sessions.find((x) => x.id === id);
          if (!s) return;
          this.renamingId = id;
          this.$set(this.renameVal, id, this.sessionTitle(s));
          this.$nextTick(() => { const inp = document.querySelector('.app-rename .app-input'); if (inp) inp.focus(); });
        },
        async togglePin(s) {
          if (!s || !s.id) return;
          this.itemMenu = '';
          const pinned = !this.sessionPinned(s);
          try {
            const res = await fetch(`/api/v1/chat/sessions/${s.id}`, {
              method: 'PATCH',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ pinned }),
            });
            if (!res.ok) { this.error = 'Could not update conversation.'; return; }
            s.metadata = Object.assign({}, this.parseSessionMeta(s), { pinned });
            await this.loadSessions();
          } catch (_e) { this.error = 'Could not update conversation.'; }
        },
        async commitRename(id) {
          const title = (this.renameVal[id] || '').trim();
          this.renamingId = null;
          if (!title) return;
          try {
            const res = await fetch(`/api/v1/chat/sessions/${id}`, {
              method: 'PATCH', headers: { 'Content-Type': 'application/json' }, credentials: 'include',
              body: JSON.stringify({ title }),
            });
            if (!res.ok) { this.error = 'Could not rename conversation.'; return; }
            await this.loadSessions();
          } catch (_e) { this.error = 'Could not rename conversation.'; }
        },
        confirmDelete(id) {
          this.itemMenu = '';
          window.gmConfirm && window.gmConfirm({
            message: 'Delete this conversation? This cannot be undone.',
            title: 'Delete conversation',
            danger: true,
            confirmText: 'Delete',
          }).then((ok) => { if (ok) this.deleteSession(id); });
        },
        async deleteSession(id) {
          try {
            const res = await fetch('/api/v1/chat/sessions/' + id, { method: 'DELETE', credentials: 'include' });
            if (!res.ok) { this.error = 'Could not delete conversation.'; return; }
            this.sessions = this.sessions.filter((x) => x.id !== id);
            if (this.sessionId === id) await this.newChat();
          } catch (_e) { this.error = 'Could not delete conversation.'; }
        },

        /* ---- copy (G2) ---- */
        async copyMessage(m) {
          if (navigator.clipboard && navigator.clipboard.writeText) { try { await navigator.clipboard.writeText(m.content || ''); } catch (_e) {} }
        },
        async copyText(t) {
          if (navigator.clipboard && navigator.clipboard.writeText) { try { await navigator.clipboard.writeText(t); } catch (_e) {} }
        },

        activitySteps(m) {
          return window.gmAgentRunSSE
            ? window.gmAgentRunSSE.activitySteps(m)
            : (m && (m.steps || m.executionSteps)) || [];
        },
        agentProgressStyle() {
          const cp = this.defaultAgent && (this.defaultAgent.contextPolicy || this.defaultAgent.context_policy);
          const st = cp && cp.progress_narration && cp.progress_narration.style;
          return st === 'timeline' ? 'timeline' : 'chat_bubbles';
        },
        progressBubbles(m) {
          const fb = this.agentProgressStyle();
          return window.gmAgentRunSSE
            ? window.gmAgentRunSSE.progressBubbles(m, fb)
            : this.activitySteps(m).filter((s) => s && s.kind === 'progress' && (s.style || fb) === 'chat_bubbles');
        },
        timelineSteps(m) {
          const fb = this.agentProgressStyle();
          return window.gmAgentRunSSE
            ? window.gmAgentRunSSE.timelineSteps(m, fb)
            : this.activitySteps(m).filter((s) => !(s && s.kind === 'progress' && (s.style || fb) === 'chat_bubbles'));
        },
        applyActivityStep(ai, payload) {
          const msg = this.messages[ai];
          if (!msg || !window.gmAgentRunSSE) return;
          this.messages[ai] = window.gmAgentRunSSE.applyActivityStep(msg, payload);
        },

        /* ---- Q1.1 thinking / reasoning (G5) ---- */
        toggleCitation(msgId, citeKey) {
          const key = msgId + ':' + citeKey;
          this.citationOpen = { ...this.citationOpen, [key]: !this.citationOpen[key] };
        },
        citationHref(c) {
          if (!c || !c.source_uri) return '';
          const u = String(c.source_uri);
          if (/^https?:\/\//i.test(u)) return u;
          return '';
        },
        async setFeedback(m, rating) {
          if (!m || !m.id) return;
          const next = m.feedback === rating ? null : rating;
          const body = next == null ? {} : { rating: next };
          try {
            const res = await fetch('/api/v1/chat/messages/' + encodeURIComponent(m.id) + '/feedback', {
              method: 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            if (!res.ok) throw new Error('feedback failed');
            const data = await res.json().catch(() => ({}));
            m.feedback = data.rating == null ? null : data.rating;
          } catch (e) {
            if (window.gmToast) window.gmToast({ message: 'Could not save feedback', type: 'error' });
          }
        },
        toggleThinking(id) {
          const cur = !!this.thinkingVal[id];
          this.$set(this.thinkingVal, id, !cur);
        },
        reasoningLabel(m) {
          const chars = (m.reasoningContent || '').length;
          if (this.thinkingVal[m.id]) return 'Thinking';
          const approxWords = Math.round(chars / 5);
          return 'Thought for ' + Math.max(1, approxWords) + ' words';
        },

        /* ---- Q1.3 export thread / response (G9) ---- */
        mdEscape(s) { return String(s || '').replace(/\n/g, '\n').replace(/\r/g, ''); },
        buildThreadMarkdown() {
          const title = this.sessionTitle(this.sessions.find((x) => x.id === this.sessionId) || {}) || 'Conversation';
          let md = '# ' + title + '\n\n';
          md += '> ' + (this.assistantName) + ' · ' + new Date().toLocaleString() + '\n\n';
          md += '---\n\n';
          for (const m of this.messages) {
            if (m.role === 'user') {
              md += '## ' + this.userName + '\n\n' + (m.content || '') + '\n\n';
            } else {
              md += '## ' + this.assistantName + '\n\n' + (m.content || '') + '\n\n';
              if (m.reasoningContent) md += '*Thinking:*\n\n' + m.reasoningContent + '\n\n';
              if ((m.knowledges || []).length) {
                md += '*Sources:* ' + (m.knowledges || []).map((k) => k.name).join('; ') + '\n\n';
              }
            }
          }
          return md;
        },
        async exportThread(format) {
          const md = this.buildThreadMarkdown();
          if (format === 'md') {
            this.download('gratia-conversation-' + (this.sessionId ? this.sessionId.slice(0, 8) : 'new') + '.md', 'text/markdown', md);
          } else {
            // Print-friendly window for PDF via browser print-to-PDF.
            const html = '<!doctype html><html><head><meta charset="utf-8"><title>Conversation</title>' +
              '<style>body{font-family:system-ui,Segoe UI,sans-serif;max-width:720px;margin:2rem auto;padding:0 1rem;color:#1a1a1a}code{background:#f2f2f2;padding:.1em .35em;border-radius:4px;font-family:ui-monospace,monospace}pre{background:#f6f6f6;padding:.75rem;border-radius:6px;white-space:pre-wrap}blockquote{border-left:3px solid #ccc;margin:.4rem 0;padding:.2rem .8rem;color:#555}h1{font-size:1.4rem}</style></head><body>' +
              '<button onclick="window.print()" style="margin-bottom:1.5rem;padding:.5rem 1rem">Print / Save as PDF</button>' +
              '<div>' + this.renderMarkdown(md) + '</div></body></html>';
            const w = window.open('', '_blank');
            if (w) { w.document.write(html); w.document.close(); } else { this.download('gratia-conversation.md', 'text/markdown', md); }
          }
        },
        download(filename, charset, content) {
          const blob = new Blob([content], { type: charset + ';charset=utf-8' });
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url; a.download = filename; document.body.appendChild(a); a.click();
          setTimeout(() => { URL.revokeObjectURL(url); a.remove(); }, 200);
        },
        isImageFile(f) { return f && f.type && f.type.startsWith('image/'); },
        isAcceptedFile(f) {
          return this.isImageFile(f) || /\.(pdf|txt|md|docx?|xlsx?|pptx?|json|csv)$/i.test(f.name || '');
        },
        onDrop(ev) {
          ev.preventDefault();
          const files = ev.dataTransfer && ev.dataTransfer.files ? [...ev.dataTransfer.files] : [];
          if (files.length && !this.busy) this.uploadFiles(files);
        },
        onPaste(ev) {
          const items = ev.clipboardData && ev.clipboardData.items ? [...ev.clipboardData.items] : [];
          const files = items.filter((it) => it.kind === 'file').map((it) => it.getAsFile()).filter(Boolean);
          if (files.length && !this.busy) this.uploadFiles(files);
        },
        toggleExport() { this.exportOpen = !this.exportOpen; },
        toggleSandboxPanel() {
          this.sandboxOpen = !this.sandboxOpen;
          if (this.sandboxOpen) {
            this.loadSandboxState();
            if (!this.sandboxTimer) {
              this.sandboxTimer = setInterval(() => {
                if (this.sandboxOpen && this.sessionId) this.loadSandboxState();
              }, 2000);
            }
          } else if (this.sandboxTimer) {
            clearInterval(this.sandboxTimer);
            this.sandboxTimer = null;
          }
        },
        async loadSandboxState() {
          if (!this.sessionId) return;
          try {
            const r = await fetch('/api/v1/chat/sessions/' + encodeURIComponent(this.sessionId) + '/sandbox', { credentials: 'include' });
            if (r.ok) this.sandboxData = await r.json();
          } catch (_) {}
        },
        async sandboxAction(action) {
          if (!this.sessionId) return;
          const url = action === 'stop'
            ? '/api/v1/chat/sessions/' + encodeURIComponent(this.sessionId) + '/sandbox/stop'
            : '/api/v1/chat/sessions/' + encodeURIComponent(this.sessionId) + '/sandbox/reset';
          const body = action === 'close' ? JSON.stringify({ action: 'close' }) : '{}';
          await fetch(url, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body });
          await this.loadSandboxState();
        },
        async clearSandboxPersistent() {
          if (!this.sessionId) return;
          if (!confirm('¿Borrar tu espacio persistente guardado para este agente?')) return;
          await fetch('/api/v1/chat/sessions/' + encodeURIComponent(this.sessionId) + '/sandbox/persistent', { method: 'DELETE', credentials: 'include' });
          await this.loadSandboxState();
        },
        async decideSandboxApproval(hid, decision) {
          if (!this.sessionId) return;
          await fetch('/api/v1/chat/sessions/' + encodeURIComponent(this.sessionId) + '/sandbox/approvals/' + encodeURIComponent(hid), {
            method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ decision }),
          });
          await this.loadSandboxState();
        },
        doExport(format) { this.exportOpen = false; this.exportThread(format); },

        logout() {
          fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'include' }).finally(() => {
            window.location.replace('/app/login');
          });
        },
      }));
    });
