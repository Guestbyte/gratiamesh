    (function () {
      'use strict';

      // ========== State ==========
      const state = {
        sessionId: null,
        sessions: [],
        agents: [],
        llms: [],
        selectedTarget: null,
        sessionTarget: null,
        pendingAttachments: [],
        messages: [],
        quotaStatuses: [],
        sending: false,
      };

      // ========== DOM Cache ==========
      const DOM = {};

      function cacheDOM() {
        DOM.targetSearch    = document.getElementById('target-search');
        DOM.targetDropdown  = document.getElementById('target-dropdown');
        DOM.startBtn        = document.getElementById('start-btn');
        DOM.newSessionTop   = document.getElementById('new-session-top');
        DOM.newSessionBtn   = document.getElementById('new-session-btn');
        DOM.sessionsLoading = document.getElementById('sessions-loading');
        DOM.sessionsList    = document.getElementById('sessions-list');
        DOM.sessionsEmpty   = document.getElementById('sessions-empty');
        DOM.sessionSearch   = document.getElementById('session-search');
        DOM.messagesArea    = document.getElementById('messages-area');
        DOM.messageForm     = document.getElementById('message-form');
        DOM.messageInput    = document.getElementById('message-input');
        DOM.sendBtn         = document.getElementById('send-btn');
        DOM.attachBtn       = document.getElementById('attach-btn');
        DOM.fileInput       = document.getElementById('file-input');
        DOM.pendingAtts     = document.getElementById('pending-attachments');
        DOM.composerAlert   = document.getElementById('composer-alert');
        DOM.threadTitle     = document.getElementById('thread-title');
        DOM.threadActions   = document.getElementById('thread-actions');
        DOM.editTargetBtn   = document.getElementById('edit-target-btn');
        DOM.deleteBtn       = document.getElementById('delete-btn');
      }

      // ========== API ==========
      class ApiError extends Error {
        constructor(status, body, rawText) {
          const msg = (body && (body.message || body.error)) || rawText || ('HTTP ' + status);
          super(msg);
          this.name = 'ApiError';
          this.status = status;
          this.body = body || null;
          this.rawText = rawText || '';
        }
      }

      async function api(method, path, body) {
        const opts = {
          method,
          credentials: 'include',
          headers: {}
        };
        if (body) {
          opts.body = JSON.stringify(body);
          opts.headers['Content-Type'] = 'application/json';
        }
        const res = await fetch(path, opts);
        const text = await res.text();
        let json = null;
        if (text) {
          try { json = JSON.parse(text); } catch (_e) { /* non-JSON */ }
        }
        if (!res.ok) {
          throw new ApiError(res.status, json, text);
        }
        if (res.status === 204) return null;
        return json;
      }

      function clearComposerAlert() {
        if (!DOM.composerAlert) return;
        DOM.composerAlert.classList.add('hidden');
        DOM.composerAlert.textContent = '';
      }

      function showComposerAlert(html) {
        if (!DOM.composerAlert) return;
        DOM.composerAlert.innerHTML = html;
        DOM.composerAlert.classList.remove('hidden');
      }

      function formatQuotaExceeded(body) {
        const subject = body?.subject || 'quota';
        const used = body?.used;
        const limit = body?.limit;
        const period = body?.period || '';
        const resets = body?.resets_at || body?.resetsAt;
        const subjectLabel = subject === 'agent' ? 'este agente'
          : subject === 'llm' ? 'este modelo'
          : subject === 'user' ? 'tu usuario'
          : subject;
        let msg = body?.message || `Cuota de tokens superada para ${subjectLabel}.`;
        const bits = [];
        if (used != null && limit != null) bits.push(`${Number(used).toLocaleString()} / ${Number(limit).toLocaleString()} tokens`);
        if (period) bits.push(`periodo: ${period}`);
        if (resets) {
          try {
            bits.push('resetea ' + new Date(resets).toLocaleString());
          } catch (_e) {
            bits.push('resetea ' + resets);
          }
        }
        const detail = bits.length ? `<div class="mt-1 text-xs opacity-90">${escapeHtml(bits.join(' · '))}</div>` : '';
        return `<strong>Cuota de tokens agotada</strong> (${escapeHtml(subjectLabel)}). ${escapeHtml(msg)}${detail}`;
      }

      function formatSendError(err) {
        if (err instanceof ApiError && err.body && err.body.error === 'token_quota_exceeded') {
          return formatQuotaExceeded(err.body);
        }
        if (err instanceof ApiError && err.body && err.body.message) {
          return escapeHtml(err.body.message);
        }
        return escapeHtml(err?.message || 'No se pudo enviar el mensaje.');
      }

      // ========== Helpers ==========
      /** Normalize list payloads: raw array, or {items|llms|agents|data}. */
      function asList(payload) {
        if (Array.isArray(payload)) return payload;
        if (!payload || typeof payload !== 'object') return [];
        if (Array.isArray(payload.items)) return payload.items;
        if (Array.isArray(payload.llms)) return payload.llms;
        if (Array.isArray(payload.agents)) return payload.agents;
        if (Array.isArray(payload.data)) return payload.data;
        return [];
      }
      function escapeHtml(s) {
        if (!s) return '';
        const d = document.createElement('div');
        d.textContent = s;
        return d.innerHTML;
      }
      function timeAgo(d) {
        if (!d) return '';
        const diff = Date.now() - new Date(d).getTime();
        if (diff < 6e4) return 'Just now';
        if (diff < 36e5) return Math.floor(diff / 6e4) + 'm ago';
        if (diff < 864e5) return Math.floor(diff / 36e5) + 'h ago';
        return new Date(d).toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
      }
      function formatLatency(ms) {
        const n = Number(ms) || 0;
        if (n < 1000) return `${Math.round(n)} ms`;
        const s = n / 1000;
        return s < 10 ? `${s.toFixed(1)} s` : `${Math.round(s)} s`;
      }
      function formatTokenCount(n) {
        const v = Number(n) || 0;
        if (v >= 10000) return `${Math.round(v / 1000)}k`;
        if (v >= 1000) return `${(v / 1000).toFixed(1).replace(/\.0$/, '')}k`;
        return String(v);
      }
      function formatTokenPair(tokIn, tokOut) {
        const a = Number(tokIn) || 0;
        const b = Number(tokOut) || 0;
        if (!a && !b) return '';
        if (a && b) return `${formatTokenCount(a)} in · ${formatTokenCount(b)} out`;
        if (a) return `${formatTokenCount(a)} in`;
        return `${formatTokenCount(b)} out`;
      }
      function sessionTargetLabel(s) {
        if (!s) return '';
        const name = s.target_name || s.targetName || '';
        if (s.agentId || s.agent_id) return name ? `Agent · ${name}` : 'Agent';
        if (s.llmId || s.llm_id) return name ? `LLM · ${name}` : 'LLM';
        return name || '';
      }
      function sumSessionTokens(messages) {
        let tin = 0, tout = 0;
        for (const m of messages || []) {
          tin += Number(m.tokens?.input ?? m.input_tokens ?? 0) || 0;
          tout += Number(m.tokens?.output ?? m.output_tokens ?? 0) || 0;
        }
        return { tin, tout };
      }
      function quotaBadgesHTML() {
        const list = state.quotaStatuses || [];
        if (!list.length) return '';
        return list.map(st => {
          const label = window.GMTokenQuota
            ? GMTokenQuota.formatStatusLabel(st)
            : ((st.subject || '') + ' ' + (st.percent != null ? st.percent + '%' : ''));
          const cls = st.exceeded || Number(st.percent) >= 90
            ? 'message__meta-item message__meta-item--danger'
            : Number(st.percent) >= 70
              ? 'message__meta-item message__meta-item--warn'
              : 'message__meta-item';
          const title = `${Number(st.used||0).toLocaleString()} / ${Number(st.limit||0).toLocaleString()} · ${st.period || ''}`;
          return `<span class="${cls}" title="${escapeHtml(title)}">${escapeHtml(label)}</span>`;
        }).join('');
      }
      async function refreshQuotaStatus(session) {
        const s = session || state.sessions.find(x => x.id === state.sessionId);
        if (!window.GMTokenQuota || !window.GMTokenQuota.fetchStatus) {
          state.quotaStatuses = [];
          return;
        }
        const params = {};
        const agentId = s?.agentId || s?.agent_id;
        let llmId = s?.llmId || s?.llm_id;
        if (agentId && !llmId) {
          const agent = state.agents.find(a => String(a.id) === String(agentId));
          llmId = agent?.llmId || agent?.llm_id || null;
        }
        if (agentId) params.agent_id = agentId;
        if (llmId) params.llm_id = llmId;
        try {
          state.quotaStatuses = await GMTokenQuota.fetchStatus(params);
        } catch (_e) {
          state.quotaStatuses = [];
        }
      }
      function debounce(fn, ms) {
        let t;
        return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); };
      }

      // ========== Init ==========
      async function init() {
        cacheDOM();

        // Load data — agents/llm APIs return raw JSON arrays (not {items}/{llms}).
        try {
          const [s, a, l] = await Promise.all([
            api('GET', '/api/v1/playground/sessions').catch(() => ({ sessions: [] })),
            api('GET', '/api/v1/agents').catch(() => []),
            api('GET', '/api/v1/llm?type=llm').catch(() => []),
          ]);
          state.sessions = s.sessions || [];
          state.agents   = asList(a).filter(x => x.enabled !== false);
          state.llms     = asList(l).filter(x => x.enabled !== false);
        } catch (e) {
          console.error('[playground] init load:', e);
        }

        renderSessions();
        bindEvents();
        applyTargetFromURL();

        // URL param: open existing session
        const id = new URLSearchParams(location.search).get('session');
        if (id) loadSession(id);
      }

      /** Pre-select agent or LLM from ?agent= / ?llm= (e.g. Agents → PlayGround). */
      function applyTargetFromURL() {
        const params = new URLSearchParams(location.search);
        const agentId = params.get('agent');
        const llmId = params.get('llm');
        if (agentId) {
          const a = state.agents.find(x => String(x.id) === String(agentId));
          if (a) {
            selectTarget('agent', a.id, a.name);
            return;
          }
        }
        if (llmId) {
          const l = state.llms.find(x => String(x.id) === String(llmId));
          if (l) {
            selectTarget('llm', l.id, l.name);
          }
        }
      }

      function selectTarget(type, id, name) {
        state.selectedTarget = { type, id, name: name || '' };
        if (DOM.targetSearch) DOM.targetSearch.value = name || '';
        if (DOM.startBtn) DOM.startBtn.disabled = false;
        DOM.targetDropdown?.classList.add('hidden');
      }

      // ========== Render Sessions ==========
      function renderSessions() {
        DOM.sessionsLoading.classList.add('hidden');

        const q = (DOM.sessionSearch?.value || '').toLowerCase();
        let list = state.sessions;
        if (q) list = list.filter(s => (s.title || s.target_name || '').toLowerCase().includes(q));

        if (!list.length) {
          DOM.sessionsList.classList.add('hidden');
          DOM.sessionsEmpty.classList.remove('hidden');
          return;
        }

        DOM.sessionsEmpty.classList.add('hidden');
        DOM.sessionsList.classList.remove('hidden');

        DOM.sessionsList.innerHTML = list.map(s => {
          const active = s.id === state.sessionId;
          const icon   = (s.agentId || s.agent_id) ? '🤖' : '🧠';
          const title  = escapeHtml(s.title || s.target_name || 'Untitled');
          const when   = timeAgo(s.lastActiveAt || s.last_active_at || s.createdAt || s.created_at);
          const target = escapeHtml(sessionTargetLabel(s));
          const metaBits = [when, target].filter(Boolean);

          return (
            `<div class="session-item ${active ? 'active' : ''}" data-sid="${s.id}">
              <div class="flex items-center gap-3">
                <div class="session-item__icon">${icon}</div>
                <div class="flex-1 min-w-0">
                  <div class="font-medium text-sm truncate">${title}</div>
                  <div class="session-item__meta truncate">${metaBits.join(' · ')}</div>
                </div>
                <button type="button"
                        class="session-item__delete gm-btn gm-btn--ghost"
                        data-action="del"
                        data-sid="${s.id}"
                        title="Delete conversation"
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
                       class="text-red-500"
                  >
                    <path d="M3 6h18M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2" />
                    <path d="M10 11v6M14 11v6" />
                  </svg>
                </button>
              </div>
            </div>`
          );
        }).join('');

        DOM.sessionsList.querySelectorAll('.session-item').forEach(el => {
          el.addEventListener('click', e => {
            if (e.target.closest('[data-action="del"]')) return;
            loadSession(el.dataset.sid);
          });
        });
        DOM.sessionsList.querySelectorAll('[data-action="del"]').forEach(el => {
          el.addEventListener('click', () => delSession(el.dataset.sid));
        });
      }

      // ========== Render Messages ==========
      function pendingReplyHTML() {
        const icon = state.sessionTarget?.type === 'agent' ? '🤖' : '🧠';
        return (
          `<div class="message message--pending" aria-live="polite" aria-busy="true">
            <div class="message__row">
              <div class="message__avatar">${icon}</div>
              <div class="message__content">
                <div class="message__header">Assistant · respondiendo…</div>
                <div class="message__bubble assistant">
                  <span class="typing-dots"><span>·</span><span>·</span><span>·</span></span>
                  Esperando respuesta
                </div>
              </div>
            </div>
          </div>`
        );
      }
      function renderMessages() {
        if (!state.messages.length && !state.sending) {
          DOM.messagesArea.innerHTML = `
            <div class="empty-state">
              <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1" class="mb-3 opacity-40"
              >
                <path d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 0 1-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
              </svg>
              <p class="text-sm">No messages yet. Start the conversation!</p>
            </div>`;
          return;
        }

        const qBadges = quotaBadgesHTML();
        DOM.messagesArea.innerHTML = state.messages.map(m => {
          const isUser = m.role === 'user';
          const srcType = m.source?.type || (m.agent_id || m.agentId ? 'agent' : 'llm');
          const icon   = isUser ? '👤' : (srcType === 'agent' ? '🤖' : '🧠');
          const name   = isUser ? 'You' : (m.source?.name || m.source_name || 'Assistant');
          const when   = timeAgo(m.createdAt || m.created_at);
          const exact  = m.exactTime || m.exact_time || '';
          const reasoning = m.reasoningContent || m.reasoning_content || '';
          const knowledges = m.knowledges || [];
          const subagents = m.subagents || [];
          const tools = m.tools || [];
          const tokIn = m.tokens?.input ?? m.input_tokens ?? 0;
          const tokOut = m.tokens?.output ?? m.output_tokens ?? 0;
          const latencyMs = m.latency_ms ?? m.latencyMs ?? 0;
          const mid = m.id || ('tmp-' + Math.random().toString(36).slice(2));
          const attsList = m.attachments || [];

          // Metadata badges
          const badges = [];
          const tokLabel = formatTokenPair(tokIn, tokOut);
          if (tokLabel) {
            badges.push(`<span class="message__meta-item" title="${Number(tokIn)||0} prompt · ${Number(tokOut)||0} completion">${tokLabel}</span>`);
          }
          if (qBadges) badges.push(qBadges);
          if (latencyMs > 0) {
            badges.push(`<span class="message__meta-item" title="Latency">${formatLatency(latencyMs)}</span>`);
          }
          if (!isUser && srcType) {
            const kind = srcType === 'agent' ? 'agent' : 'llm';
            badges.push(`<span class="message__meta-item" title="Target type">${kind}</span>`);
          }
          if (attsList.length) {
            badges.push(`<span class="message__meta-item">${attsList.length} adjunto${attsList.length === 1 ? '' : 's'}</span>`);
          }
          if (tools.length) {
            badges.push(`<span class="message__meta-item toggle" data-panel="detail-tools-${mid}">🔧 Tools (${tools.length})</span>`);
          }
          const modelUsed = (!isUser && (m.modelUsed || m.model_used || '')).toString().trim();
          const effort = (!isUser && (m.reasoningEffort || m.reasoning_effort || '')).toString().trim();
          if (modelUsed) {
            badges.push(`<span class="message__meta-item" title="Model used">${escapeHtml(modelUsed)}</span>`);
          }
          if (effort) {
            badges.push(`<span class="message__meta-item" title="Reasoning effort">effort: ${escapeHtml(effort)}</span>`);
          }
          if (reasoning) {
            badges.push(`<span class="message__meta-item toggle" data-panel="detail-think-${mid}">🧠 Pensamiento</span>`);
          }
          if (knowledges.length) {
            badges.push(`<span class="message__meta-item toggle" data-panel="detail-know-${mid}">📚 Conocimientos (${knowledges.length})</span>`);
          }
          if (subagents.length) {
            badges.push(`<span class="message__meta-item toggle" data-panel="detail-sub-${mid}">🤖 Subagentes (${subagents.length})</span>`);
          }

          const atts = renderMessageAttachments(attsList);
          const thinkPanel = reasoning ? `
            <div id="detail-think-${mid}" class="message-detail hidden">
              <div class="message-detail__title">Pensamiento</div>
              <pre class="whitespace-pre-wrap font-mono">${escapeHtml(reasoning)}</pre>
            </div>` : '';
          const toolsPanel = tools.length ? `
            <div id="detail-tools-${mid}" class="message-detail hidden">
              <div class="message-detail__title">Tools invocados</div>
              <ul>${tools.map(t => {
                const label = escapeHtml(t.name || t.id || 'tool');
                const argsRaw = t.arguments || t.args || '';
                const args = typeof argsRaw === 'string' ? argsRaw : JSON.stringify(argsRaw);
                const preview = args ? ` <span class="opacity-60">${escapeHtml(String(args).slice(0, 120))}</span>` : '';
                const metaBits = [];
                if (t.backend === 'mcp' || t.tool_type === 'mcp') metaBits.push('MCP');
                if (t.mcp_server) metaBits.push(`server: ${t.mcp_server}`);
                if (t.mcp_command && t.mcp_command !== t.name) metaBits.push(`cmd: ${t.mcp_command}`);
                const result = t.result ? String(t.result).slice(0, 160) : '';
                const meta = metaBits.length ? ` <span class="opacity-60">· ${escapeHtml(metaBits.join(' · '))}</span>` : '';
                const resultLine = result ? `<div class="opacity-70 text-xs mt-0.5">→ ${escapeHtml(result)}</div>` : '';
                return `<li><code>${label}</code>${preview}${meta}${resultLine}</li>`;
              }).join('')}</ul>
            </div>` : '';
          const knowPanel = knowledges.length ? `
            <div id="detail-know-${mid}" class="message-detail hidden">
              <div class="message-detail__title">Conocimientos usados como base</div>
              <ul>${knowledges.map(k => {
                const label = escapeHtml(k.name || k.id || 'knowledge');
                const href = k.id ? `/knowledge/?id=${encodeURIComponent(k.id)}` : '';
                const via = k.via === 'tool' ? 'consulta del agente' : (k.via === 'preinject' ? 'RAG automático' : '');
                const metaBits = [];
                if (k.chunks) metaBits.push(`${k.chunks} chunk${Number(k.chunks) === 1 ? '' : 's'}`);
                if (k.best_score || k.bestScore) metaBits.push(`sim ${Number(k.best_score || k.bestScore).toFixed(2)}`);
                if (via) metaBits.push(via);
                const meta = metaBits.length ? ` <span class="opacity-60">· ${escapeHtml(metaBits.join(' · '))}</span>` : '';
                return href
                  ? `<li><a class="underline" href="${href}">${label}</a>${meta}</li>`
                  : `<li>${label}${meta}</li>`;
              }).join('')}</ul>
            </div>` : '';
          const subPanel = subagents.length ? `
            <div id="detail-sub-${mid}" class="message-detail hidden">
              <div class="message-detail__title">Subagentes usados</div>
              <ul>${subagents.map(s => {
                const label = escapeHtml(s.name || s.id || 'subagent');
                const tool = s.id && s.id !== s.name ? ` <span class="opacity-60">(${escapeHtml(s.id)})</span>` : '';
                return `<li>${label}${tool}</li>`;
              }).join('')}</ul>
            </div>` : '';

          const headerTitle = exact ? `${escapeHtml(name)} · <span title="${escapeHtml(exact)}">${when}</span>` : `${escapeHtml(name)} · ${when}`;

          return (
            `<div class="message">
              <div class="message__row ${isUser ? 'user' : ''}">
                <div class="message__avatar">${icon}</div>
                <div class="message__content">
                  <div class="message__header">${headerTitle}</div>
                  ${m.content
                    ? `<div class="message__bubble ${isUser ? 'user' : 'assistant'}">${escapeHtml(m.content)}</div>`
                    : (!isUser && tools.length
                      ? `<div class="message__bubble assistant text-[var(--text-muted)] text-sm">Tools ejecutadas; el modelo no devolvió texto. Abre <strong>Tools</strong> para ver los resultados.</div>`
                      : '')}
                  ${atts}
                  ${badges.length ? `<div class="message__meta">${badges.join('')}</div>` : ''}
                  ${thinkPanel}${toolsPanel}${knowPanel}${subPanel}
                </div>
              </div>
            </div>`
          );
        }).join('') + (state.sending ? pendingReplyHTML() : '');

        DOM.messagesArea.scrollTop = DOM.messagesArea.scrollHeight;

        DOM.messagesArea.querySelectorAll('.message__meta-item.toggle').forEach(el => {
          el.addEventListener('click', () => {
            const panel = document.getElementById(el.dataset.panel);
            if (panel) panel.classList.toggle('hidden');
          });
        });
      }

      // ========== Show Target Dropdown (agents + LLMs mixed) ==========
      function showTargets(q) {
        const term = (q || '').toLowerCase();
        const items = [];

        state.agents.forEach(a => {
          const desc = (a.description || a.agentType || 'Agent').toString();
          const hay = `${a.name || ''} ${desc}`.toLowerCase();
          if (!term || hay.includes(term)) {
            items.push({ type: 'agent', id: a.id, name: a.name, meta: desc, icon: '🤖' });
          }
        });
        state.llms.forEach(l => {
          const model = l.modelName || l.model_name || '';
          const meta = `${l.provider || ''} · ${model}`.replace(/^ · | · $/g, '') || 'LLM';
          const hay = `${l.name || ''} ${l.provider || ''} ${model}`.toLowerCase();
          if (!term || hay.includes(term)) {
            items.push({ type: 'llm', id: l.id, name: l.name, meta, icon: '🧠' });
          }
        });

        // Agents first, then LLMs — mixed list, sorted by name within each group.
        items.sort((x, y) => {
          if (x.type !== y.type) return x.type === 'agent' ? -1 : 1;
          return (x.name || '').localeCompare(y.name || '', undefined, { sensitivity: 'base' });
        });

        if (!items.length) {
          DOM.targetDropdown.innerHTML = `<div class="p-3 text-sm text-[var(--text-muted)]">No results.</div>`;
        } else {
          DOM.targetDropdown.innerHTML = items.map(it => (
            `<div class="target-option" data-type="${it.type}" data-id="${it.id}">
              <div class="target-option__avatar">${it.icon}</div>
              <div class="target-option__info">
                <div class="target-option__name">${escapeHtml(it.name)}</div>
                <div class="target-option__meta">${escapeHtml(it.meta)}</div>
              </div>
              <span class="target-option__badge">${it.type === 'agent' ? 'Agent' : 'LLM'}</span>
            </div>`
          )).join('');

          DOM.targetDropdown.querySelectorAll('.target-option').forEach(el => {
            el.addEventListener('click', () => {
              const name = el.querySelector('.target-option__name')?.textContent || '';
              selectTarget(el.dataset.type, el.dataset.id, name);
            });
          });
        }

        DOM.targetDropdown.classList.remove('hidden');
      }

      // ========== Create / Load / Delete Session ==========
      async function createSession() {
        if (!state.selectedTarget) return;
        DOM.startBtn.disabled = true;
        DOM.startBtn.textContent = 'Creating...';

        try {
          const title = (state.selectedTarget.name || DOM.targetSearch.value || '').trim();
          const body = state.selectedTarget.type === 'agent'
            ? { agent_id: state.selectedTarget.id, title }
            : { llm_id: state.selectedTarget.id, title };
          const data = await api('POST', '/api/v1/playground/sessions', body);
          const sid = data.session_id || data.id;

          // Reset selector
          DOM.targetSearch.value = '';
          state.selectedTarget = null;
          DOM.startBtn.textContent = 'Start';
          DOM.startBtn.disabled = true;

          // Reload
          const s = await api('GET', '/api/v1/playground/sessions').catch(() => ({ sessions: [] }));
          state.sessions = s.sessions || [];
          renderSessions();
          loadSession(sid);

        } catch (e) {
          console.error('[playground] create:', e);
          alert('Failed to create conversation');
          DOM.startBtn.disabled = false;
          DOM.startBtn.textContent = 'Start';
        }
      }

      async function loadSession(id) {
        state.sessionId = id;

        // URL — keep only session when chatting
        const url = new URL(location.href);
        url.pathname = '/playground/';
        url.searchParams.delete('agent');
        url.searchParams.delete('llm');
        url.searchParams.set('session', id);
        history.pushState({}, '', url);

        renderSessions(); // Update active highlight

        // Load messages
        try {
          const data = await api('GET', `/api/v1/playground/sessions/${id}/messages`);
          state.messages = data.messages || [];
        } catch (e) {
          state.messages = [];
          console.error('[playground] load messages:', e);
        }

        // UI state
        DOM.messageInput.disabled = false;
        DOM.sendBtn.disabled     = false;
        DOM.attachBtn.disabled   = false;
        DOM.threadActions.classList.remove('hidden');

        const s = state.sessions.find(x => x.id === id);
        const agentId = s?.agentId || s?.agent_id || null;
        const llmId = s?.llmId || s?.llm_id || null;
        state.sessionTarget = agentId
          ? { type: 'agent', id: agentId }
          : (llmId ? { type: 'llm', id: llmId } : null);
        await refreshQuotaStatus(s);
        renderMessages();

        if (DOM.editTargetBtn) {
          if (state.sessionTarget) {
            DOM.editTargetBtn.classList.remove('hidden');
            DOM.editTargetBtn.title = state.sessionTarget.type === 'agent' ? 'Edit agent' : 'Edit LLM';
          } else {
            DOM.editTargetBtn.classList.add('hidden');
          }
        }

        DOM.threadTitle.innerHTML = `
          <div class="font-medium text-sm">${escapeHtml(s?.title || s?.target_name || 'Conversation')}</div>
          <div class="text-xs text-[var(--text-muted)]">${(() => {
            const bits = [`${state.messages.length} messages`];
            const target = sessionTargetLabel(s);
            if (target) bits.push(target);
            const { tin, tout } = sumSessionTokens(state.messages);
            const tok = formatTokenPair(tin, tout);
            if (tok) bits.push(tok);
            return bits.join(' · ');
          })()}</div>`;
      }

      async function delSession(id) {
        const ok = window.sofiaConfirm
          ? await window.sofiaConfirm({
              title: 'Delete conversation',
              message: 'This action cannot be undone.',
              confirmText: 'Delete',
              cancelText: 'Cancel',
              danger: true,
            })
          : confirm('Delete this conversation?');

        if (!ok) return;

        try {
          await api('DELETE', `/api/v1/playground/sessions/${id}`);

          if (state.sessionId === id) {
            state.sessionId = null;
            state.messages  = [];
            history.replaceState({}, '', '/playground/');
            DOM.messagesArea.innerHTML = `
              <div class="empty-state">
                <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1" class="mb-3 opacity-40"
                >
                  <path d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 0 1-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                </svg>
                <p class="text-sm">Select a conversation to start</p>
              </div>`;
            DOM.threadTitle.innerHTML = `
              <div class="font-medium text-sm">Select a conversation</div>
              <div class="text-xs text-[var(--text-muted)]">Choose from the sidebar or start new</div>`;
            DOM.threadActions.classList.add('hidden');
            DOM.editTargetBtn?.classList.add('hidden');
            state.sessionTarget = null;
            state.pendingAttachments.forEach(a => { if (a.preview) URL.revokeObjectURL(a.preview); });
            state.pendingAttachments = [];
            renderPendingAttachments();
            DOM.messageInput.disabled = true;
            DOM.sendBtn.disabled       = true;
            DOM.attachBtn.disabled     = true;
          }

          const s = await api('GET', '/api/v1/playground/sessions').catch(() => ({ sessions: [] }));
          state.sessions = s.sessions || [];
          renderSessions();
        } catch (e) {
          console.error('[playground] delete:', e);
          alert('Failed to delete conversation');
        }
      }

      // ========== Attachments ==========
      function attachmentURL(att) {
        return att.download_url || att.url || (att.id ? `/api/v1/playground/attachments/${att.id}` : '');
      }

      function isImageAtt(att) {
        const ct = (att.content_type || att.contentType || att.type || '').toLowerCase();
        if (ct.startsWith('image/')) return true;
        const name = (att.file_name || att.fileName || att.name || '').toLowerCase();
        return /\.(png|jpe?g|gif|webp)$/.test(name);
      }

      function renderMessageAttachments(atts) {
        if (!atts || !atts.length) return '';
        const imgs = atts.map(att => {
          const url = attachmentURL(att);
          if (!url) return '';
          const name = escapeHtml(att.file_name || att.fileName || att.name || 'file');
          if (isImageAtt(att)) {
            return `<a href="${escapeHtml(url)}" target="_blank" rel="noopener"><img src="${escapeHtml(url)}" alt="${name}" loading="lazy" /></a>`;
          }
          return `<a class="text-xs underline" href="${escapeHtml(url)}" target="_blank" rel="noopener">${name}</a>`;
        }).filter(Boolean).join('');
        return imgs ? `<div class="message-atts">${imgs}</div>` : '';
      }

      function renderPendingAttachments() {
        if (!DOM.pendingAtts) return;
        if (!state.pendingAttachments.length) {
          DOM.pendingAtts.classList.add('hidden');
          DOM.pendingAtts.innerHTML = '';
          return;
        }
        DOM.pendingAtts.classList.remove('hidden');
        DOM.pendingAtts.innerHTML = state.pendingAttachments.map((att, i) => {
          const thumb = att.preview
            ? `<img src="${escapeHtml(att.preview)}" alt="" />`
            : '📎';
          return `<span class="pending-att" data-idx="${i}">
            ${thumb}
            <span class="truncate">${escapeHtml(att.name)}</span>
            <button type="button" data-rm="${i}" title="Remove">&times;</button>
          </span>`;
        }).join('');
        DOM.pendingAtts.querySelectorAll('[data-rm]').forEach(btn => {
          btn.addEventListener('click', () => {
            const i = Number(btn.dataset.rm);
            const gone = state.pendingAttachments.splice(i, 1)[0];
            if (gone?.preview) URL.revokeObjectURL(gone.preview);
            renderPendingAttachments();
          });
        });
      }

      async function uploadFiles(fileList) {
        if (!state.sessionId) return;
        const files = [...fileList];
        for (const file of files) {
          if (!file.type.startsWith('image/')) {
            alert('Only images are supported (PNG, JPEG, WebP, GIF).');
            continue;
          }
          if (file.size > 25 * 1024 * 1024) {
            alert(`File too large: ${file.name} (max 25 MB)`);
            continue;
          }
          const fd = new FormData();
          fd.append('file', file);
          try {
            const res = await fetch(`/api/v1/playground/sessions/${state.sessionId}/attachments`, {
              method: 'POST',
              body: fd,
              credentials: 'include',
            });
            if (!res.ok) {
              const err = await res.json().catch(() => ({}));
              throw new Error(err.error || res.statusText || 'upload failed');
            }
            const data = await res.json();
            state.pendingAttachments.push({
              id: data.id,
              name: data.file_name || file.name,
              type: data.content_type || file.type,
              preview: URL.createObjectURL(file),
              download_url: data.download_url,
            });
            renderPendingAttachments();
          } catch (err) {
            console.error('[playground] upload:', err);
            alert(`Failed to upload ${file.name}: ${err.message || err}`);
          }
        }
        if (DOM.fileInput) DOM.fileInput.value = '';
      }

      // ========== Send Message ==========
      // UI uses session run / agent run — NOT OpenAI /v1/chat/completions
      // (that path is the external proxy and is not mounted under /api/v1).
      async function sendMessage(e) {
        e.preventDefault();
        const text = DOM.messageInput.value.trim();
        const attIds = state.pendingAttachments.map(a => a.id).filter(Boolean);
        if ((!text && !attIds.length) || !state.sessionId || state.sending) return;

        clearComposerAlert();
        state.sending = true;
        DOM.sendBtn.disabled = true;
        DOM.messageInput.disabled = true;
        DOM.attachBtn.disabled = true;
        const orig = text;
        const pendingSnap = [...state.pendingAttachments];
        DOM.messageInput.value = '';
        DOM.messageInput.style.height = 'auto';
        state.pendingAttachments = [];
        renderPendingAttachments();

        // Optimistic
        state.messages.push({
          role: 'user',
          content: orig,
          createdAt: new Date().toISOString(),
          attachments: pendingSnap.map(a => ({
            id: a.id,
            file_name: a.name,
            content_type: a.type,
            download_url: a.download_url || a.preview,
          })),
        });
        renderMessages();

        try {
          const session = state.sessions.find(x => x.id === state.sessionId);
          const agentId = session?.agentId || session?.agent_id || null;
          const body = { message: orig || ' ', attachment_ids: attIds };

          if (agentId) {
            await api('POST', `/api/v1/agents/${agentId}/run`, {
              session_id: state.sessionId,
              ...body,
            });
          } else {
            await api('POST', `/api/v1/playground/sessions/${state.sessionId}/run`, body);
          }

          // Reload persisted transcript (user + assistant)
          const data = await api('GET', `/api/v1/playground/sessions/${state.sessionId}/messages`);
          state.messages = data.messages || [];
          await refreshQuotaStatus(session);
          pendingSnap.forEach(a => { if (a.preview) URL.revokeObjectURL(a.preview); });

          const s = await api('GET', '/api/v1/playground/sessions').catch(() => ({ sessions: [] }));
          state.sessions = s.sessions || [];
          renderSessions();
        } catch (err) {
          console.error('[playground] send:', err);
          // Rollback optimistic user bubble; restore input + pending
          state.messages = state.messages.filter(m => !(m.role === 'user' && m.content === orig && !m.id));
          DOM.messageInput.value = orig;
          state.pendingAttachments = pendingSnap;
          renderPendingAttachments();
          showComposerAlert(formatSendError(err));
        } finally {
          state.sending = false;
          DOM.sendBtn.disabled = false;
          DOM.messageInput.disabled = false;
          DOM.attachBtn.disabled = false;
          renderMessages();
        }
      }

      // ========== Events ==========
      function bindEvents() {
        // Target search
        let t;
        DOM.targetSearch.addEventListener('input', () => {
          clearTimeout(t);
          t = setTimeout(() => showTargets(DOM.targetSearch.value), 150);
        });
        DOM.targetSearch.addEventListener('focus', () => showTargets(DOM.targetSearch.value));

        // Close dropdown on click outside
        document.addEventListener('click', e => {
          if (e.target !== DOM.targetSearch && !DOM.targetDropdown.contains(e.target)) {
            DOM.targetDropdown.classList.add('hidden');
          }
        });

        // Start button
        DOM.startBtn.addEventListener('click', createSession);

        // New session buttons focus search
        DOM.newSessionTop?.addEventListener('click', () => DOM.targetSearch.focus());
        DOM.newSessionBtn?.addEventListener('click', () => DOM.targetSearch.focus());

        // Session filter
        DOM.sessionSearch?.addEventListener('input', debounce(renderSessions, 150));

        // Message form
        DOM.messageForm?.addEventListener('submit', sendMessage);
        DOM.messageInput?.addEventListener('input', () => clearComposerAlert());

        // Auto-resize textarea
        DOM.messageInput?.addEventListener('input', function () {
          this.style.height = 'auto';
          this.style.height = Math.min(this.scrollHeight, 120) + 'px';
        });

        // Attach images
        DOM.attachBtn?.addEventListener('click', () => DOM.fileInput?.click());
        DOM.fileInput?.addEventListener('change', () => {
          if (DOM.fileInput.files?.length) uploadFiles(DOM.fileInput.files);
        });

        // Delete
        DOM.deleteBtn?.addEventListener('click', () => delSession(state.sessionId));

        // Edit agent / LLM in place
        DOM.editTargetBtn?.addEventListener('click', () => {
          const t = state.sessionTarget;
          if (!t) return;
          if (t.type === 'agent') window.openPlaygroundAgentEdit?.(t.id);
          else window.openPlaygroundLLMEdit?.(t.id);
        });

        window.addEventListener('playground:target-edited', async (ev) => {
          const detail = ev.detail || {};
          try {
            const s = await api('GET', '/api/v1/playground/sessions').catch(() => ({ sessions: [] }));
            state.sessions = s.sessions || [];
            renderSessions();
            if (state.sessionId) {
              const cur = state.sessions.find(x => x.id === state.sessionId);
              if (cur && DOM.threadTitle) {
                DOM.threadTitle.innerHTML = `
                  <div class="font-medium text-sm">${escapeHtml(cur.title || cur.target_name || 'Conversation')}</div>
                  <div class="text-xs text-[var(--text-muted)]">${state.messages.length} messages</div>`;
              }
            }
            if (detail.type === 'agent') {
              const a = await api('GET', '/api/v1/agents').catch(() => []);
              state.agents = asList(a).filter(x => x.enabled !== false);
            } else if (detail.type === 'llm') {
              const l = await api('GET', '/api/v1/llm?type=llm').catch(() => []);
              state.llms = asList(l).filter(x => x.enabled !== false);
            }
          } catch (_e) {}
        });
      }

      // ========== Boot ==========
      if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', init);
      } else {
        init();
      }
    })();
