// Chat Page - Unified JavaScript for GratiaMesh Chat
// This replaces the inline script with proper event handling

(function() {
  'use strict';

  // State management
  const state = {
    sessionId: null,
    sessions: [],
    messages: [],
    agents: [],
    llms: [],
    selectedTarget: null,
    currentTab: 'agents',
    isLoading: false
  };

  // DOM Cache
  const DOM = {};

  // Utility functions
  const utils = {
    escapeHtml: (text) => {
      const div = document.createElement('div');
      div.textContent = text;
      return div.innerHTML;
    },

    formatTime: (dateString) => {
      const date = new Date(dateString);
      const now = new Date();
      const diff = now - date;
      
      if (diff < 60000) return 'Ahora';
      if (diff < 3600000) return `Hace ${Math.floor(diff/60000)} min`;
      if (diff < 86400000) return `Hace ${Math.floor(diff/3600000)}h`;
      if (diff < 604800000) return `Hace ${Math.floor(diff/86400000)}d`;
      return date.toLocaleDateString('es-ES', { day: '2-digit', month: '2-digit' });
    },

    debounce: (fn, delay) => {
      let timeout;
      return (...args) => {
        clearTimeout(timeout);
        timeout = setTimeout(() => fn(...args), delay);
      };
    },

    showError: (message) => {
      console.error('[Chat]', message);
      // Use toast if available
      if (window.showToast) {
        window.showToast({ message, type: 'error' });
      }
    },

    showSuccess: (message) => {
      if (window.showToast) {
        window.showToast({ message, type: 'success' });
      }
    }
  };

  // API calls
  const api = {
    async fetchSessions() {
      const res = await fetch('/api/v1/playground/sessions', { credentials: 'include' });
      if (!res.ok) throw new Error('Failed to load sessions');
      return await res.json();
    },

    async fetchSessionMessages(sessionId) {
      const res = await fetch(`/api/v1/playground/sessions/${sessionId}/messages`, { 
        credentials: 'include' 
      });
      if (!res.ok) throw new Error('Failed to load messages');
      return await res.json();
    },

    async createSession(type, id) {
      const body = type === 'agent' ? { agent_id: id } : { llm_id: id };
      const res = await fetch('/api/v1/playground/sessions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
        credentials: 'include'
      });
      if (!res.ok) throw new Error('Failed to create session');
      return await res.json();
    },

    async deleteSession(sessionId) {
      const res = await fetch(`/api/v1/playground/sessions/${sessionId}`, {
        method: 'DELETE',
        credentials: 'include'
      });
      if (!res.ok) throw new Error('Failed to delete session');
      return true;
    },

    async sendMessage(sessionId, content) {
      const res = await fetch('/api/v1/chat/completions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ session_id: sessionId, message: content }),
        credentials: 'include'
      });
      if (!res.ok) throw new Error('Failed to send message');
      return await res.json();
    },

    async loadAgents() {
      const res = await fetch('/api/v1/agents', { credentials: 'include' });
      if (!res.ok) throw new Error('Failed to load agents');
      const data = await res.json();
      const list = Array.isArray(data) ? data : (data.items || []);
      return list.filter(a => a.enabled !== false);
    },

    async loadLLMs() {
      const res = await fetch('/api/v1/llm?type=llm', { credentials: 'include' });
      if (!res.ok) throw new Error('Failed to load LLMs');
      const data = await res.json();
      const list = Array.isArray(data) ? data : (data.llms || []);
      return list.filter(l => l.enabled !== false);
    }
  };

  // UI Rendering
  const render = {
    sessions() {
      const container = DOM.sessionList;
      if (!container) return;

      if (state.sessions.length === 0) {
        container.innerHTML = `
          <div class="text-center py-8 text-sm text-[var(--text-muted)]">
            No hay conversaciones.<br>
            Crea una nueva para empezar.
          </div>
        `;
        return;
      }

      // Apply search filter
      const filterText = DOM.searchInput?.value?.toLowerCase() || '';
      const filtered = state.sessions.filter(s => 
        (s.title || '').toLowerCase().includes(filterText) ||
        (s.target_name || '').toLowerCase().includes(filterText)
      );

      container.innerHTML = filtered.map(session => {
        const isActive = session.id === state.sessionId;
        const icon = session.agent_id ? '🤖' : '🧠';
        const title = session.title || session.target_name || 'Sin título';
        const preview = session.last_message_preview ? 
          utils.escapeHtml(session.last_message_preview.substring(0, 50)) : 
          'Sin mensajes';
        const time = utils.formatTime(session.last_active_at || session.created_at);
        
        return `
          <div class="session-item ${isActive ? 'active' : ''}" data-session-id="${session.id}">
            <div class="session-info">
              <div class="session-title-row">
                <span class="session-icon">${icon}</span>
                <span class="session-title">${utils.escapeHtml(title)}</span>
                ${isActive ? '<span class="session-active-indicator"></span>' : ''}
              </div>
              <div class="session-preview">${preview}</div>
              <div class="session-meta">
                <span class="session-time">${time}</span>
                ${session.unread_count ? `<span class="session-badge">${session.unread_count}</span>` : ''}
              </div>
            </div>
            <button class="session-delete-btn" data-session-id="${session.id}" title="Eliminar conversación">
              <svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor">
                <path d="M5.5 5.5A.5.5 0 0 1 6 6v6a.5.5 0 0 1-1 0V6a.5.5 0 0 1 .5-.5zm2.5 0a.5.5 0 0 1 .5.5v6a.5.5 0 0 1-1 0V6a.5.5 0 0 1 .5-.5zm3 .5a.5.5 0 0 0-1 0v6a.5.5 0 0 0 1 0V6z"/>
                <path fill-rule="evenodd" d="M14.5 3a1 1 0 0 1-1 1H13v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V4h-.5a1 1 0 0 1-1-1V2a1 1 0 0 1 1-1H6a1 1 0 0 1 1-1h2a1 1 0 0 1 1 1h3.5a1 1 0 0 1 1 1v1zM6.118 4L6 4.059V11a1 1 0 0 0 1 1h2a1 1 0 0 0 1-1V4.059L9.882 4H6.118zM4.5 3V2h7v1h-7z"/>
              </svg>
            </button>
          </div>
        `;
      }).join('');

      // Attach event listeners
      container.querySelectorAll('.session-item').forEach(item => {
        item.addEventListener('click', (e) => {
          // Don't trigger if delete button was clicked
          if (e.target.closest('.session-delete-btn')) return;
          handlers.selectSession(item.dataset.sessionId);
        });
      });

      container.querySelectorAll('.session-delete-btn').forEach(btn => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          handlers.deleteSession(btn.dataset.sessionId);
        });
      });
    },

    messages() {
      const container = DOM.messagesArea;
      if (!container) return;

      if (!state.sessionId || state.messages.length === 0) {
        container.innerHTML = `
          <div class="empty-state">
            <div class="empty-icon">💬</div>
            <h3>${state.sessionId ? 'Sin mensajes' : 'Selecciona una conversación'}</h3>
            <p>${state.sessionId ? 'Envía un mensaje para empezar' : 'Elige una sesión del panel lateral'}</p>
          </div>
        `;
        return;
      }

      container.innerHTML = state.messages.map(msg => {
        const isUser = msg.role === 'user';
        const isSystem = msg.role === 'system';
        const icon = isUser ? '👤' : (msg.agent_id ? '🤖' : '🧠');
        const name = isUser ? 'Tú' : (msg.source_name || 'Asistente');
        const time = utils.formatTime(msg.created_at);
        
        // Metadata badges
        const badges = [];
        if (msg.input_tokens || msg.output_tokens || msg.total_tokens) {
          badges.push(`<span class="msg-badge tokens" title="Input: ${msg.input_tokens || 0}, Output: ${msg.output_tokens || 0}">${msg.total_tokens || 0} tokens</span>`);
        }
        if (msg.reasoning_content) {
          badges.push(`<span class="msg-badge reasoning-toggle" data-msg-id="${msg.id}">🧠 Razonamiento</span>`);
        }
        if (msg.tool_calls && msg.tool_calls.length > 0) {
          badges.push(`<span class="msg-badge tools" title="${msg.tool_calls.map(t => t.name).join(', ')}">🔧 ${msg.tool_calls.length} tools</span>`);
        }
        if (msg.knowledge_refs && msg.knowledge_refs.length > 0) {
          badges.push(`<span class="msg-badge knowledge" title="${msg.knowledge_refs.join(', ')}">📚 ${msg.knowledge_refs.length} docs</span>`);
        }

        const attachments = (msg.attachments || []).map(att => {
          if (att.type === 'image') {
            return `<div class="msg-attachment image">
              <img src="${att.url}" alt="${att.name}" loading="lazy" class="attachment-thumb">
              <div class="attachment-overlay">
                <button class="preview-btn" data-url="${att.url}" data-type="image">👁️</button>
              </div>
            </div>`;
          } else {
            return `<div class="msg-attachment document">
              <span class="doc-icon">📄</span>
              <div class="doc-info">
                <div class="doc-name">${utils.escapeHtml(att.name)}</div>
                <div class="doc-size">${utils.formatSize(att.size)}</div>
              </div>
              <a href="${att.url}" download class="download-btn" title="Descargar">⬇️</a>
              <button class="preview-btn" data-url="${att.url}" data-type="document" data-name="${utils.escapeHtml(att.name)}">👁️</button>
            </div>`;
          }
        }).join('');

        const reasoningSection = msg.reasoning_content ? `
          <div class="reasoning-content hidden" id="reasoning-${msg.id}">
            <div class="reasoning-header">
              <span>🧠 Proceso de razonamiento</span>
              <button class="copy-reasoning-btn" data-content="${utils.escapeHtml(msg.reasoning_content)}">📋 Copiar</button>
            </div>
            <pre class="reasoning-text">${utils.escapeHtml(msg.reasoning_content)}</pre>
          </div>
        ` : '';

        return `
          <div class="message ${msg.role}">
            <div class="message-avatar">${icon}</div>
            <div class="message-content-wrapper">
              <div class="message-header">
                <span class="message-author">${name}</span>
                <span class="message-time">${time}</span>
              </div>
              <div class="message-bubble">
                ${utils.escapeHtml(msg.content)}
                ${attachments ? `<div class="message-attachments">${attachments}</div>` : ''}
              </div>
              ${badges.length > 0 ? `<div class="message-badges">${badges.join('')}</div>` : ''}
              ${reasoningSection}
            </div>
          </div>
        `;
      }).join('');

      // Scroll to bottom
      container.scrollTop = container.scrollHeight;

      // Attach event listeners for interactive elements
      container.querySelectorAll('.reasoning-toggle').forEach(toggle => {
        toggle.addEventListener('click', () => {
          const reasoning = document.getElementById(`reasoning-${toggle.dataset.msgId}`);
          if (reasoning) reasoning.classList.toggle('hidden');
        });
      });

      container.querySelectorAll('.preview-btn').forEach(btn => {
        btn.addEventListener('click', () => handlers.previewAttachment(btn.dataset));
      });
    },

    targetSelector() {
      const container = DOM.targetList;
      if (!container) return;

      let items = [];
      if (state.currentTab === 'agents') {
        items = state.agents.map(a => ({
          id: a.id,
          type: 'agent',
          name: a.name,
          description: a.description || 'Agente',
          avatar: '🤖',
          badge: a.type === 'supervisor' ? 'Supervisor' : (a.type === 'chain' ? 'Chain' : 'Agente')
        }));
      } else {
        items = state.llms.map(l => ({
          id: l.id,
          type: 'llm',
          name: l.name,
          description: `${l.provider} · ${l.model_name}`,
          avatar: '🧠',
          badge: l.provider
        }));
      }

      // Apply search filter
      const filterText = DOM.targetSearch?.value?.toLowerCase() || '';
      if (filterText) {
        items = items.filter(i => 
          i.name.toLowerCase().includes(filterText) ||
          i.description.toLowerCase().includes(filterText)
        );
      }

      if (items.length === 0) {
        container.innerHTML = `
          <div class="empty-state small">
            <p>No se encontraron ${state.currentTab === 'agents' ? 'agentes' : 'modelos'}</p>
          </div>
        `;
        return;
      }

      container.innerHTML = items.map(item => `
        <button class="target-item" data-id="${item.id}" data-type="${item.type}">
          <span class="target-avatar">${item.avatar}</span>
          <div class="target-info">
            <div class="target-name">${utils.escapeHtml(item.name)}</div>
            <div class="target-description">${utils.escapeHtml(item.description)}</div>
          </div>
          <span class="target-badge">${item.badge}</span>
        </button>
      `).join('');

      // Attach event listeners
      container.querySelectorAll('.target-item').forEach(item => {
        item.addEventListener('click', () => handlers.selectTarget(item.dataset.type, item.dataset.id));
      });
    }
  };

  // Event Handlers
  const handlers = {
    async init() {
      // Cache DOM elements
      DOM.container = document.querySelector('.chat-container');
      DOM.sidebar = document.getElementById('chat-sidebar');
      DOM.sessionList = document.getElementById('session-list');
      DOM.messagesArea = document.getElementById('messages-area');
      DOM.messageInput = document.getElementById('message-input');
      DOM.sendBtn = document.getElementById('send-btn');
      DOM.attachBtn = document.getElementById('attach-btn');
      DOM.fileInput = document.getElementById('file-input');
      DOM.searchInput = document.getElementById('session-search');
      DOM.mobileMenuBtn = document.getElementById('mobile-menu-btn');
      DOM.newSessionBtn = document.getElementById('new-session-btn');
      DOM.newSessionBtn2 = document.getElementById('new-session-btn-2');
      
      // Target selector modal
      DOM.targetModal = document.getElementById('target-modal');
      DOM.targetList = document.getElementById('target-list');
      DOM.targetSearch = document.getElementById('target-search');
      DOM.agentTab = document.getElementById('agent-tab');
      DOM.llmTab = document.getElementById('llm-tab');

      // Get session ID from URL
      const urlParams = new URLSearchParams(window.location.search);
      state.sessionId = urlParams.get('session');

      // Attach event listeners
      this.attachGlobalListeners();

      // Load initial data
      await this.loadData();

      // Load current session if exists
      if (state.sessionId) {
        await this.loadSession(state.sessionId);
      }

      console.log('[Chat] Initialized');
    },

    attachGlobalListeners() {
      // Mobile menu toggle
      DOM.mobileMenuBtn?.addEventListener('click', () => {
        DOM.sidebar?.classList.toggle('mobile-open');
      });

      // New session buttons
      DOM.newSessionBtn?.addEventListener('click', () => this.openTargetSelector());
      DOM.newSessionBtn2?.addEventListener('click', () => this.openTargetSelector());

      // Search with debounce
      DOM.searchInput?.addEventListener('input', utils.debounce(() => {
        render.sessions();
      }, 150));

      // Target selector modal
      DOM.agentTab?.addEventListener('click', () => {
        state.currentTab = 'agents';
        DOM.agentTab.classList.add('active');
        DOM.llmTab.classList.remove('active');
        render.targetSelector();
      });

      DOM.llmTab?.addEventListener('click', () => {
        state.currentTab = 'llms';
        DOM.llmTab.classList.add('active');
        DOM.agentTab.classList.remove('active');
        render.targetSelector();
      });

      DOM.targetSearch?.addEventListener('input', utils.debounce(() => {
        render.targetSelector();
      }, 150));

      // Message input
      DOM.messageInput?.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.shiftKey) {
          e.preventDefault();
          this.sendMessage();
        }
      });

      DOM.sendBtn?.addEventListener('click', () => this.sendMessage());

      // File attachments
      DOM.attachBtn?.addEventListener('click', () => DOM.fileInput?.click());
      DOM.fileInput?.addEventListener('change', (e) => this.handleFileSelect(e));

      // Close modal on backdrop click
      DOM.targetModal?.addEventListener('click', (e) => {
        if (e.target === DOM.targetModal) {
          this.closeTargetSelector();
        }
      });

      // Keyboard shortcuts
      document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') {
          if (DOM.targetModal?.open) this.closeTargetSelector();
        }
      });
    },

    async loadData() {
      try {
        const [sessionsData, agentsData, llmsData] = await Promise.all([
          api.fetchSessions().catch(() => ({ sessions: [] })),
          api.loadAgents().catch(() => []),
          api.loadLLMs().catch(() => [])
        ]);

        state.sessions = sessionsData.sessions || [];
        state.agents = agentsData;
        state.llms = llmsData;

        render.sessions();
      } catch (err) {
        utils.showError('Error al cargar datos iniciales');
        console.error('[Chat] Load data error:', err);
      }
    },

    async loadSession(sessionId) {
      if (!sessionId) return;

      state.isLoading = true;
      try {
        // Update URL
        const url = new URL(window.location);
        url.searchParams.set('session', sessionId);
        window.history.pushState({ sessionId }, '', url);
        state.sessionId = sessionId;

        // Update UI
        document.querySelectorAll('.session-item').forEach(item => {
          item.classList.toggle('active', item.dataset.sessionId === sessionId);
        });

        // Load messages
        const data = await api.fetchSessionMessages(sessionId);
        state.messages = data.messages || [];
        render.messages();

        // Enable input
        if (DOM.messageInput) {
          DOM.messageInput.disabled = false;
          DOM.messageInput.placeholder = 'Escribe tu mensaje...';
          DOM.messageInput.focus();
        }
        if (DOM.sendBtn) DOM.sendBtn.disabled = false;
        if (DOM.attachBtn) DOM.attachBtn.disabled = false;

      } catch (err) {
        utils.showError('Error al cargar la conversación');
        console.error('[Chat] Load session error:', err);
      } finally {
        state.isLoading = false;
      }
    },

    async selectSession(sessionId) {
      await this.loadSession(sessionId);
      // Close mobile sidebar
      DOM.sidebar?.classList.remove('mobile-open');
    },

    openTargetSelector() {
      if (!DOM.targetModal) return;
      
      // Load fresh data
      this.loadData().then(() => {
        render.targetSelector();
        DOM.targetModal.showModal();
      });
    },

    closeTargetSelector() {
      DOM.targetModal?.close();
    },

    async selectTarget(type, id) {
      if (state.isLoading) return;
      state.isLoading = true;

      try {
        const data = await api.createSession(type, id);
        const sessionId = data.session_id || data.id;
        
        // Close modal
        this.closeTargetSelector();
        
        // Reload sessions and select new one
        await this.loadData();
        await this.selectSession(sessionId);
        
        utils.showSuccess('Conversación creada');
      } catch (err) {
        utils.showError('Error al crear la conversación');
        console.error('[Chat] Create session error:', err);
      } finally {
        state.isLoading = false;
      }
    },

    async deleteSession(sessionId) {
      // Use sofiaConfirm if available
      const confirmDelete = () => {
        if (window.sofiaConfirm) {
          return new Promise(resolve => {
            window.sofiaConfirm({
              title: 'Eliminar conversación',
              message: '¿Estás seguro de que quieres eliminar esta conversación? Esta acción no se puede deshacer.',
              confirmText: 'Eliminar',
              cancelText: 'Cancelar',
              variant: 'danger',
              onConfirm: () => resolve(true),
              onCancel: () => resolve(false)
            });
          });
        }
        return Promise.resolve(confirm('¿Eliminar esta conversación?'));
      };

      const confirmed = await confirmDelete();
      if (!confirmed) return;

      try {
        await api.deleteSession(sessionId);
        
        // Clear current session if it was deleted
        if (state.sessionId === sessionId) {
          state.sessionId = null;
          state.messages = [];
          render.messages();
          
          // Update URL
          const url = new URL(window.location);
          url.searchParams.delete('session');
          window.history.pushState({}, '', url);
          
          // Disable inputs
          if (DOM.messageInput) {
            DOM.messageInput.disabled = true;
            DOM.messageInput.placeholder = 'Selecciona una conversación...';
          }
          if (DOM.sendBtn) DOM.sendBtn.disabled = true;
          if (DOM.attachBtn) DOM.attachBtn.disabled = true;
        }
        
        // Reload sessions
        await this.loadData();
        utils.showSuccess('Conversación eliminada');
      } catch (err) {
        utils.showError('Error al eliminar la conversación');
        console.error('[Chat] Delete session error:', err);
      }
    },

    async sendMessage() {
      const content = DOM.messageInput?.value?.trim();
      if (!content || !state.sessionId || state.isLoading) return;

      state.isLoading = true;
      const originalContent = content;
      
      // Clear input and optimistic update
      if (DOM.messageInput) {
        DOM.messageInput.value = '';
        DOM.messageInput.style.height = 'auto';
      }

      // Add optimistic message
      const tempMsg = {
        id: 'temp-' + Date.now(),
        role: 'user',
        content: originalContent,
        created_at: new Date().toISOString()
      };
      state.messages.push(tempMsg);
      render.messages();

      try {
        const data = await api.sendMessage(state.sessionId, originalContent);
        
        // Replace with actual messages
        state.messages = data.messages || [...state.messages.filter(m => m.id !== tempMsg.id), data];
        render.messages();
        
        // Refresh sessions to update preview
        await this.loadData();
      } catch (err) {
        // Remove optimistic message on error
        state.messages = state.messages.filter(m => m.id !== tempMsg.id);
        render.messages();
        utils.showError('Error al enviar el mensaje');
        console.error('[Chat] Send message error:', err);
        
        // Restore input
        if (DOM.messageInput) DOM.messageInput.value = originalContent;
      } finally {
        state.isLoading = false;
      }
    },

    handleFileSelect(e) {
      const files = Array.from(e.target.files || []);
      if (files.length === 0) return;

      // TODO: Upload attachments
      console.log('[Chat] Selected files:', files);
      utils.showSuccess(`${files.length} archivo(s) seleccionado(s)`);
      
      // Clear input
      e.target.value = '';
    },

    previewAttachment(dataset) {
      const { url, type, name } = dataset;
      
      if (type === 'image') {
        // Open image in new tab or modal
        const img = document.createElement('img');
        img.src = url;
        img.style.maxWidth = '90vw';
        img.style.maxHeight = '90vh';
        
        const modal = document.createElement('dialog');
        modal.className = 'image-preview-modal';
        modal.innerHTML = `
          <div class="preview-content">
            <button class="close-preview">×</button>
          </div>
        `;
        modal.querySelector('.preview-content').appendChild(img);
        modal.querySelector('.close-preview').addEventListener('click', () => modal.close());
        
        document.body.appendChild(modal);
        modal.showModal();
        
        modal.addEventListener('close', () => modal.remove());
      } else {
        // Download document
        window.open(url, '_blank');
      }
    }
  };

  // Initialize when DOM is ready
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => handlers.init());
  } else {
    handlers.init();
  }

  // Expose to window for debugging (optional)
  window.ChatApp = { state, handlers, utils };

})();