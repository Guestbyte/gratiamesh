// Chat State Management - Vanilla JS
const ChatState = {
    // Config
    apiBase: '/api/v1',
    
    // Estado
    sessionId: null,
    sessions: [],
    sessionsCache: [],
    messages: [],
    agents: [],
    llms: [],
    currentTarget: null, // { type: 'llm'|'agent', id, name, description }
    isLoading: false,
    pendingAttachments: [],
    hasMoreSessions: true,
    sessionsPage: 0,
    sessionsPerPage: 20,
    
    // Referencias DOM
    elements: {},
    
    // Inicializar
    async init() {
        this.cacheElements();
        this.bindEvents();
        
        // Cargar URL params
        const urlParams = new URLSearchParams(window.location.search);
        const sessionFromUrl = urlParams.get('session');
        
        // Cargar datos iniciales
        await Promise.all([
            this.loadTargets(),
            this.loadSessions()
        ]);
        
        // Si hay sesión en URL, cargarla
        if (sessionFromUrl) {
            await this.loadSession(sessionFromUrl);
        } else {
            this.showPlaceholder();
        }
        
        // Inicializar tooltips
        this.initTooltips();
    },
    
    cacheElements() {
        this.elements = {
            sidebar: document.getElementById('chat-sidebar'),
            sessionList: document.getElementById('session-list'),
            sessionSearch: document.getElementById('session-search'),
            messagesArea: document.getElementById('messages-area'),
            messageInput: document.getElementById('message-input'),
            sendBtn: document.getElementById('send-btn'),
            attachBtn: document.getElementById('attach-btn'),
            fileInput: document.getElementById('chat-file-input'),
            targetSelect: document.getElementById('chat-target-select'),
            targetSearch: document.getElementById('target-search'),
            targetList: document.getElementById('target-list'),
            pendingAttachments: document.getElementById('pending-attachments'),
            chatTargetName: document.getElementById('chat-target-name'),
            chatSessionInfo: document.getElementById('chat-session-info'),
            mobileSidebarToggle: document.getElementById('mobile-sidebar-toggle'),
            placeholder: document.getElementById('chat-placeholder'),
            newSessionBtn: document.getElementById('new-session-btn'),
            targetSelectorModal: document.getElementById('targetSelectorModal'),
            docPreviewModal: document.getElementById('docPreviewModal'),
        };
    },
    
    bindEvents() {
        // Búsqueda de sesiones
        this.elements.sessionSearch?.addEventListener('input', 
            this.debounce(() => this.filterSessions(), 300));
        
        // Input de mensaje
        this.elements.messageInput?.addEventListener('keydown', (e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                this.sendMessage();
            }
        });
        
        this.elements.messageInput?.addEventListener('input', function() {
            this.style.height = 'auto';
            this.style.height = Math.min(this.scrollHeight, 200) + 'px';
        });
        
        // Adjuntos
        this.elements.attachBtn?.addEventListener('click', () => {
            this.elements.fileInput?.click();
        });
        
        this.elements.fileInput?.addEventListener('change', (e) => {
            this.handleFileSelect(e.target.files);
            e.target.value = ''; // Reset
        });
        
        // Drag & drop
        const dropZone = this.elements.messagesArea?.parentElement;
        if (dropZone) {
            dropZone.addEventListener('dragover', (e) => {
                e.preventDefault();
                dropZone.classList.add('drag-over');
            });
            
            dropZone.addEventListener('dragleave', () => {
                dropZone.classList.remove('drag-over');
            });
            
            dropZone.addEventListener('drop', (e) => {
                e.preventDefault();
                dropZone.classList.remove('drag-over');
                this.handleFileSelect(e.dataTransfer.files);
            });
        }
        
        // Botón enviar
        this.elements.sendBtn?.addEventListener('click', () => this.sendMessage());
        
        // Nueva sesión
        this.elements.newSessionBtn?.addEventListener('click', () => {
            this.showTargetSelector();
        });
        
        // Mobile sidebar toggle
        this.elements.mobileSidebarToggle?.addEventListener('click', () => {
            this.elements.sidebar?.classList.toggle('mobile-open');
        });
        
        // Búsqueda de targets
        this.elements.targetSearch?.addEventListener('input', 
            this.debounce((e) => this.filterTargets(e.target.value), 100));
        
        // Cerrar modales con Escape
        document.addEventListener('keydown', (e) => {
            if (e.key === 'Escape') {
                this.hideTargetSelector();
                this.hideDocPreview();
            }
        });
        
        // Cambio de URL (history)
        window.addEventListener('popstate', () => {
            const params = new URLSearchParams(window.location.search);
            const sessionId = params.get('session');
            if (sessionId && sessionId !== this.sessionId) {
                this.loadSession(sessionId);
            }
        });
        
        // Scroll en messagesArea para lazy loading
        this.elements.messagesArea?.addEventListener('scroll', 
            this.debounce(() => this.handleScroll(), 200));
    },
    
    // Cargar agents y LLMs
    async loadTargets() {
        try {
            const [agentsRes, llmsRes] = await Promise.all([
                fetch(`${this.apiBase}/agents`, { credentials: 'include' }),
                fetch(`${this.apiBase}/llm`, { credentials: 'include' })
            ]);
            
            if (agentsRes.ok) {
                const data = await agentsRes.json();
                this.agents = (data.items || data || []).map(a => ({
                    type: 'agent',
                    id: a.id,
                    name: a.name,
                    description: a.description,
                    indicator: a.indicator,
                    enabled: a.enabled !== false
                })).filter(a => a.enabled);
            }
            
            if (llmsRes.ok) {
                const data = await llmsRes.json();
                this.llms = (data.llms || data || []).map(l => ({
                    type: 'llm',
                    id: l.id,
                    name: l.name,
                    provider: l.provider,
                    enabled: l.enabled !== false
                })).filter(l => l.enabled);
            }
            
            this.renderTargetOptions();
        } catch (err) {
            console.error('Error loading targets:', err);
        }
    },
    
    // Cargar lista de sesiones
    async loadSessions() {
        try {
            const res = await fetch(`${this.apiBase}/playground/sessions`, { 
                credentials: 'include' 
            });
            
            if (!res.ok) throw new Error('Failed to load sessions');
            
            const data = await res.json();
            this.sessions = data.sessions || [];
            this.sessionsCache = [...this.sessions];
            this.renderSessions();
        } catch (err) {
            console.error('Error loading sessions:', err);
        }
    },
    
    // Cargar sesión específica
    async loadSession(sessionId) {
        this.sessionId = sessionId;
        
        // Actualizar URL sin recargar
        const url = new URL(window.location);
        url.searchParams.set('session', sessionId);
        window.history.pushState({}, '', url);
        
        // Actualizar UI
        this.updateSessionUI(sessionId);
        
        // Cargar mensajes
        this.isLoading = true;
        this.showLoading();
        
        try {
            const res = await fetch(
                `${this.apiBase}/playground/sessions/${sessionId}/messages`,
                { credentials: 'include' }
            );
            
            if (!res.ok) throw new Error('Failed to load messages');
            
            const data = await res.json();
            this.messages = data.messages || [];
            this.renderMessages();
            
            // Ocultar placeholder
            this.elements.placeholder?.classList.add('hidden');
            
        } catch (err) {
            console.error('Error loading messages:', err);
            this.showError('Error loading messages');
        } finally {
            this.isLoading = false;
        }
        
        // Cerrar sidebar en móvil
        this.elements.sidebar?.classList.remove('mobile-open');
    },
    
    // Crear nueva sesión
    async createSession(targetType, targetId) {
        const body = targetType === 'agent' 
            ? { agent_id: targetId } 
            : { llm_id: targetId };
        
        try {
            const res = await fetch(`${this.apiBase}/playground/sessions`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
                credentials: 'include'
            });
            
            if (!res.ok) {
                const err = await res.json().catch(() => ({ error: 'Unknown error' }));
                throw new Error(err.error || 'Failed to create session');
            }
            
            const data = await res.json();
            await this.loadSessions();
            await this.loadSession(data.session_id);
            return data;
            
        } catch (err) {
            console.error('Error creating session:', err);
            this.showError(err.message);
            throw err;
        }
    },
    
    // Eliminar sesión
    async deleteSession(sessionId) {
        const confirmed = await window.sofiaConfirm({
            title: 'Eliminar conversación',
            message: '¿Estás seguro? Esta acción no se puede deshacer.',
            confirmText: 'Eliminar',
            cancelText: 'Cancelar',
            variant: 'danger'
        });
        
        if (!confirmed) return;
        
        try {
            const res = await fetch(
                `${this.apiBase}/playground/sessions/${sessionId}`,
                { method: 'DELETE', credentials: 'include' }
            );
            
            if (!res.ok) throw new Error('Failed to delete session');
            
            // Recargar lista
            await this.loadSessions();
            
            // Si era la sesión actual, ir a /chat sin session
            if (sessionId === this.sessionId) {
                const url = new URL(window.location);
                url.searchParams.delete('session');
                window.history.pushState({}, '', url);
                this.sessionId = null;
                this.showPlaceholder();
            }
            
        } catch (err) {
            console.error('Error deleting session:', err);
            this.showError('Error al eliminar la conversación');
        }
    },
    
    // Enviar mensaje
    async sendMessage() {
        const text = this.elements.messageInput?.value.trim();
        if (!text && this.pendingAttachments.length === 0) return;
        if (!this.sessionId) {
            this.showError('Selecciona una sesión primero');
            return;
        }
        
        // Limpiar input
        this.elements.messageInput.value = '';
        this.elements.messageInput.style.height = 'auto';
        
        // Añadir mensaje del usuario optimistamente
        const userMsg = {
            id: 'temp-' + Date.now(),
            role: 'user',
            content: text,
            createdAt: new Date().toISOString(),
            humanTime: 'ahora',
            temp: true
        };
        this.messages.push(userMsg);
        this.renderMessages();
        
        // Mostrar indicador de "escribiendo"
        this.showTypingIndicator();
        
        try {
            // Subir adjuntos primero
            const attachmentIds = [...this.pendingAttachments];
            this.pendingAttachments = [];
            this.renderPendingAttachments();
            
            // Determinar endpoint
            const isAgent = this.currentTarget?.type === 'agent';
            const url = isAgent
                ? `${this.apiBase}/agents/${this.currentTarget.id}/run`
                : `${this.apiBase}/playground/sessions/${this.sessionId}/run`;
            
            const body = isAgent
                ? { session_id: this.sessionId, message: text, attachment_ids: attachmentIds }
                : { message: text, attachment_ids: attachmentIds };
            
            const res = await fetch(url, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
                credentials: 'include'
            });
            
            this.hideTypingIndicator();
            
            if (!res.ok) {
                const err = await res.json().catch(() => ({ error: 'Error' }));
                throw new Error(err.error?.message || err.error || 'Request failed');
            }
            
            const data = await res.json();
            
            // Añadir respuesta del asistente
            const assistantMsg = {
                id: data.message_id || 'resp-' + Date.now(),
                role: 'assistant',
                content: data.response || data.content || '(Sin respuesta)',
                createdAt: new Date().toISOString(),
                humanTime: 'ahora',
                // Metadata
                tokens: data.tokens,
                reasoningContent: data.reasoning_content,
                tools: data.tools || [],
                knowledges: data.knowledges || [],
                source: data.source || this.currentTarget,
                attachments: data.attachments
            };
            
            this.messages.push(assistantMsg);
            this.renderMessages();
            
            // Actualizar lista de sesiones
            this.loadSessions();
            
        } catch (err) {
            this.hideTypingIndicator();
            console.error('Error sending message:', err);
            
            // Añadir mensaje de error
            this.messages.push({
                id: 'error-' + Date.now(),
                role: 'assistant',
                content: `Error: ${err.message}`,
                error: true,
                createdAt: new Date().toISOString(),
                humanTime: 'ahora'
            });
            this.renderMessages();
        }
    },
    
    // Manejar selección de archivos
    async handleFileSelect(files) {
        if (!this.sessionId) {
            this.showError('Selecciona una sesión primero');
            return;
        }
        
        for (const file of files) {
            if (file.size > 10 * 1024 * 1024) { // 10MB limit
                this.showError(`Archivo demasiado grande: ${file.name}`);
                continue;
            }
            
            try {
                const formData = new FormData();
                formData.append('file', file);
                
                const res = await fetch(
                    `${this.apiBase}/playground/sessions/${this.sessionId}/attachments`,
                    { method: 'POST', body: formData, credentials: 'include' }
                );
                
                if (!res.ok) throw new Error('Upload failed');
                
                const data = await res.json();
                this.pendingAttachments.push({
                    id: data.id,
                    name: file.name,
                    type: file.type
                });
                this.renderPendingAttachments();
                
            } catch (err) {
                console.error('Error uploading file:', err);
                this.showError(`Error subiendo ${file.name}`);
            }
        }
    },
    
    // Renderizar sesiones en sidebar
    renderSessions() {
        if (!this.elements.sessionList) return;
        
        if (this.sessionsCache.length === 0) {
            this.elements.sessionList.innerHTML = `
                <div class="empty-state">
                    <span class="text-muted">No hay conversaciones</span>
                    <button class="btn btn-sm btn-primary mt-2" onclick="ChatState.showTargetSelector()">
                        Nueva conversación
                    </button>
                </div>
            `;
            return;
        }
        
        const html = this.sessionsCache.map(s => {
            const isActive = s.id === this.sessionId;
            const title = s.title || this.getTargetLabel(s);
            const date = this.formatHumanTime(new Date(s.last_active_at || s.created_at));
            const preview = s.last_message_preview || '';
            
            return `
                <div class="session-item ${isActive ? 'active' : ''}" data-session-id="${s.id}">
                    <button class="session-btn" onclick="ChatState.loadSession('${s.id}')">
                        <div class="session-title">${this.escapeHtml(title)}</div>
                        <div class="session-preview">${this.escapeHtml(preview)}</div>
                        <div class="session-meta">
                            <span class="session-date" title="${s.last_active_at || s.created_at}">
                                ${date}
                            </span>
                        </div>
                    </button>
                    <button class="session-delete" 
                            onclick="event.stopPropagation(); ChatState.deleteSession('${s.id}')"
                            title="Eliminar conversación">
                        <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor">
                            <path d="M5.5 5.5A.5.5 0 0 1 6 6v6a.5.5 0 0 1-1 0V6a.5.5 0 0 1 .5-.5zm2.5 0a.5.5 0 0 1 .5.5v6a.5.5 0 0 1-1 0V6a.5.5 0 0 1 .5-.5zm3 .5a.5.5 0 0 0-1 0v6a.5.5 0 0 0 1 0V6z"/>
                            <path fill-rule="evenodd" d="M14.5 3a1 1 0 0 1-1 1H13v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V4h-.5a1 1 0 0 1-1-1V2a1 1 0 0 1 1-1H6a1 1 0 0 1 1-1h2a1 1 0 0 1 1 1h3.5a1 1 0 0 1 1 1v1zM4.118 4 4 4.059V13a1 1 0 0 0 1 1h6a1 1 0 0 0 1-1V4.059L11.882 4H4.118zM2.5 3V2h11v1h-11z"/>
                        </svg>
                    </button>
                </div>
            `;
        }).join('');
        
        this.elements.sessionList.innerHTML = html;
    },
    
    // Renderizar mensajes
    renderMessages() {
        if (!this.elements.messagesArea) return;
        
        const wasAtBottom = this.isScrolledToBottom();
        
        const html = this.messages.map(m => this.renderMessage(m)).join('');
        this.elements.messagesArea.innerHTML = html;
        
        // Scroll al final si estaba abajo o es mensaje nuevo
        if (wasAtBottom) {
            this.scrollToBottom();
        }
    },
    
    // Renderizar un mensaje individual
    renderMessage(msg) {
        const isUser = msg.role === 'user';
        const isError = msg.error;
        
        let metadata = '';
        if (!isUser && !isError) {
            metadata = this.renderMessageMetadata(msg);
        }
        
        let attachments = '';
        if (msg.attachments?.length > 0) {
            attachments = this.renderAttachments(msg.attachments);
        }
        
        return `
            <div class="message ${isUser ? 'user' : 'assistant'} ${isError ? 'error' : ''}" data-message-id="${msg.id}">
                <div class="message-bubble">
                    <div class="message-header">
                        ${!isUser ? `
                            <span class="message-avatar">
                                ${msg.source?.type === 'agent' ? '🤖' : '🧠'}
                            </span>
                            <span class="message-source" title="${this.escapeHtml(msg.source?.name || '')}">
                                ${this.escapeHtml(msg.source?.name || 'Asistente')}
                            </span>
                        ` : ''}
                        <span class="message-time" title="${msg.exactTime || msg.createdAt}">
                            ${msg.humanTime || this.formatHumanTime(new Date(msg.createdAt))}
                        </span>
                    </div>
                    
                    <div class="message-content">
                        ${this.formatContent(msg.content)}
                    </div>
                    
                    ${attachments}
                    ${metadata}
                </div>
            </div>
        `;
    },
    
    // Renderizar metadata de mensaje (tokens, tools, etc.)
    renderMessageMetadata(msg) {
        const parts = [];
        
        // Tokens
        if (msg.tokens) {
            parts.push(`
                <span class="metadata-badge tokens" 
                      data-tooltip="Input: ${msg.tokens.input?.toLocaleString() || 0} tokens
Output: ${msg.tokens.output?.toLocaleString() || 0} tokens
Total: ${msg.tokens.total?.toLocaleString() || 0} tokens">
                    <svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor">
                        <path d="M3.5 3.5a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-6a1 1 0 0 1-1-1v-9z"/>
                        <path d="M5.5 0h-3a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2v-12a2 2 0 0 0-2-2h-3v2h3v12h-8v-12h3v-2h-3z"/>
                    </svg>
                    ${this.formatNumber(msg.tokens.total)}
                </span>
            `);
        }
        
        // Reasoning
        if (msg.reasoningContent) {
            parts.push(`
                <button class="metadata-badge reasoning-toggle" 
                        onclick="ChatState.toggleReasoning(this)">
                    <svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor">
                        <path d="M8 1a.5.5 0 0 1 .5.5v1.793l1.146-1.147a.5.5 0 0 1 .707.708l-2 2a.5.5 0 0 1-.707 0l-2-2a.5.5 0 1 1 .707-.708L7.5 3.293V1.5A.5.5 0 0 1 8 1zM3.5 8a.5.5 0 0 1 .5.5v1.793l1.146-1.147a.5.5 0 0 1 .707.708l-2 2a.5.5 0 0 1-.707 0l-2-2a.5.5 0 1 1 .707-.708L3 10.293V8.5a.5.5 0 0 1 .5-.5zm5 5a.5.5 0 0 1 .5.5v1.793l1.146-1.147a.5.5 0 0 1 .707.708l-2 2a.5.5 0 0 1-.707 0l-2-2a.5.5 0 1 1 .707-.708L8 15.293V13.5a.5.5 0 0 1 .5-.5z"/>
                    </svg>
                    Razonamiento
                </button>
            `);
        }
        
        // Tools
        if (msg.tools?.length > 0) {
            msg.tools.forEach(tool => {
                parts.push(`
                    <span class="metadata-badge tool"
                          data-tooltip="${this.escapeHtml(JSON.stringify(tool.args, null, 2))}">
                        🔧 ${this.escapeHtml(tool.name)}
                    </span>
                `);
            });
        }
        
        // Knowledges
        if (msg.knowledges?.length > 0) {
            const count = msg.knowledges.length;
            parts.push(`
                <span class="metadata-badge knowledge"
                      data-tooltip="${msg.knowledges.map(k => this.escapeHtml(k.name)).join('&#10;')}">
                    📚 ${count} conocimiento${count !== 1 ? 's' : ''}
                </span>
            `);
        }
        
        if (parts.length === 0) return '';
        
        return `
            <div class="message-metadata">
                ${parts.join('')}
            </div>
            ${msg.reasoningContent ? `
                <div class="reasoning-content hidden">
                    <div class="reasoning-header">Proceso de razonamiento:</div>
                    <pre>${this.escapeHtml(msg.reasoningContent)}</pre>
                </div>
            ` : ''}
        `;
    },
    
    // Renderizar adjuntos
    renderAttachments(attachments) {
        const html = attachments.map(att => {
            const isImage = att.contentType?.startsWith('image/');
            
            if (isImage) {
                return `
                    <div class="attachment image">
                        <img src="${att.url || `/api/v1/playground/attachments/${att.id}`}" 
                             alt="${this.escapeHtml(att.fileName || 'Imagen')}"
                             loading="lazy"
                             onclick="ChatState.showImagePreview('${att.url}')">
                    </div>
                `;
            }
            
            return `
                <div class="attachment document">
                    <a href="${att.url || `/api/v1/playground/attachments/${att.id}`}" 
                       target="_blank"
                       class="attachment-link"
                       onclick="event.preventDefault(); ChatState.showDocPreview('${att.id}', '${this.escapeHtml(att.fileName)}')">
                        <svg width="20" height="20" viewBox="0 0 16 16" fill="currentColor">
                            <path d="M4 0a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V6.5a.5.5 0 0 0-.146-.354l-4-4a.5.5 0 0 0-.354-.146H4z"/>
                        </svg>
                        <span class="attachment-name">${this.escapeHtml(att.fileName || 'Archivo')}</span>
                        <span class="attachment-size">${this.formatFileSize(att.fileSize)}</span>
                    </a>
                </div>
            `;
        }).join('');
        
        return `<div class="message-attachments">${html}</div>`;
    },
    
    // Mostrar selector de targets
    showTargetSelector() {
        this.renderTargetOptions();
        this.elements.targetSelectorModal?.classList.remove('hidden');
        this.elements.targetSelectorModal?.classList.add('flex');
        this.elements.targetSearch?.focus();
    },
    
    hideTargetSelector() {
        this.elements.targetSelectorModal?.classList.add('hidden');
        this.elements.targetSelectorModal?.classList.remove('flex');
        this.elements.targetSearch && (this.elements.targetSearch.value = '');
    },
    
    // Renderizar opciones de targets
    renderTargetOptions() {
        if (!this.elements.targetList) return;
        
        const allTargets = [
            { header: 'Agents', items: this.agents },
            { header: 'Modelos LLM', items: this.llms }
        ];
        
        const html = allTargets.map(group => {
            if (group.items.length === 0) return '';
            
            const items = group.items.map(t => `
                <button class="target-option" 
                        data-type="${t.type}" 
                        data-id="${t.id}"
                        title="${this.escapeHtml(t.description || '')}"
                        onclick="ChatState.selectTarget('${t.type}', '${t.id}', '${this.escapeHtml(t.name)}')">
                    <span class="target-icon">${t.type === 'agent' ? '🤖' : '🧠'}</span>
                    <span class="target-info">
                        <span class="target-name">${this.escapeHtml(t.name)}</span>
                        <span class="target-desc">${this.escapeHtml(t.description || t.provider || '')}</span>
                    </span>
                </button>
            `).join('');
            
            return `
                <div class="target-group">
                    <div class="target-header">${group.header}</div>
                    ${items}
                </div>
            `;
        }).join('');
        
        this.elements.targetList.innerHTML = html || '<div class="empty-state">No hay targets disponibles</div>';
    },
    
    // Filtrar targets
    filterTargets(query) {
        const options = this.elements.targetList?.querySelectorAll('.target-option');
        if (!options) return;
        
        const lowerQuery = query.toLowerCase();
        
        options.forEach(opt => {
            const text = opt.textContent.toLowerCase();
            opt.style.display = text.includes(lowerQuery) ? '' : 'none';
        });
        
        // Ocultar grupos vacíos
        this.elements.targetList?.querySelectorAll('.target-group').forEach(group => {
            const visible = group.querySelectorAll('.target-option:not([style*="none"])').length;
            group.style.display = visible > 0 ? '' : 'none';
        });
    },
    
    // Seleccionar target
    async selectTarget(type, id, name) {
        this.currentTarget = { type, id, name };
        
        if (this.sessionId) {
            // Cambiar target de sesión existente
            // API call para actualizar sesión si es necesario
        } else {
            // Crear nueva sesión
            await this.createSession(type, id);
        }
        
        this.hideTargetSelector();
        this.updateTargetDisplay();
    },
    
    // UI Helpers
    updateTargetDisplay() {
        if (!this.currentTarget) {
            this.elements.chatTargetName && (this.elements.chatTargetName.textContent = 'Selecciona un target');
            return;
        }
        
        const icon = this.currentTarget.type === 'agent' ? '🤖' : '🧠';
        this.elements.chatTargetName && (this.elements.chatTargetName.textContent = `${icon} ${this.currentTarget.name}`);
    },
    
    updateSessionUI(sessionId) {
        // Actualizar clase activa en sidebar
        this.elements.sessionList?.querySelectorAll('.session-item').forEach(el => {
            el.classList.toggle('active', el.dataset.sessionId === sessionId);
        });
    },
    
    showPlaceholder() {
        this.elements.placeholder?.classList.remove('hidden');
        this.elements.messagesArea && (this.elements.messagesArea.innerHTML = '');
    },
    
    showLoading() {
        this.elements.messagesArea && (this.elements.messagesArea.innerHTML = `
            <div class="loading-state">
                <div class="spinner"></div>
                <span>Cargando mensajes...</span>
            </div>
        `);
    },
    
    showTypingIndicator() {
        const indicator = document.createElement('div');
        indicator.id = 'typing-indicator';
        indicator.className = 'message assistant typing';
        indicator.innerHTML = `
            <div class="message-bubble">
                <div class="typing-dots">
                    <span></span><span></span><span></span>
                </div>
            </div>
        `;
        this.elements.messagesArea?.appendChild(indicator);
        this.scrollToBottom();
    },
    
    hideTypingIndicator() {
        document.getElementById('typing-indicator')?.remove();
    },
    
    renderPendingAttachments() {
        if (!this.elements.pendingAttachments) return;
        
        if (this.pendingAttachments.length === 0) {
            this.elements.pendingAttachments.classList.add('hidden');
            this.elements.pendingAttachments.innerHTML = '';
            return;
        }
        
        this.elements.pendingAttachments.classList.remove('hidden');
        this.elements.pendingAttachments.innerHTML = this.pendingAttachments.map((att, i) => `
            <span class="pending-file">
                📎 ${this.escapeHtml(att.name)}
                <button onclick="ChatState.removePendingAttachment(${i})">×</button>
            </span>
        `).join('');
    },
    
    removePendingAttachment(index) {
        this.pendingAttachments.splice(index, 1);
        this.renderPendingAttachments();
    },
    
    findSession(sessionId) {
        return this.sessions.find(s => s.id === sessionId);
    },
    
    getTargetLabel(session) {
        if (!session) return 'Sin nombre';
        
        if (session.agent_id) {
            const agent = this.agents.find(a => a.id === session.agent_id);
            return agent ? `🤖 ${agent.name}` : 'Agent';
        }
        
        if (session.llm_id) {
            const llm = this.llms.find(l => l.id === session.llm_id);
            return llm ? `🧠 ${llm.name}` : 'LLM';
        }
        
        return 'Conversación';
    },
    
    // Modal de previsualización de documentos
    async showDocPreview(attachmentId, fileName) {
        try {
            const res = await fetch(`${this.apiBase}/playground/attachments/${attachmentId}`, {
                credentials: 'include'
            });
            
            if (!res.ok) throw new Error('Failed to load document');
            
            const blob = await res.blob();
            const url = URL.createObjectURL(blob);
            
            // Mostrar modal
            const modal = document.getElementById('docPreviewModal');
            if (!modal) {
                this.createDocPreviewModal();
            }
            
            const modalContent = document.getElementById('docPreviewContent');
            if (modalContent) {
                modalContent.innerHTML = `
                    <div class="doc-preview-header">
                        <h3>${this.escapeHtml(fileName)}</h3>
                        <button class="btn-close" onclick="ChatState.hideDocPreview()">×</button>
                    </div>
                    <div class="doc-preview-body">
                        <iframe src="${url}" width="100%" height="600" frameborder="0"></iframe>
                    </div>
                    <div class="doc-preview-footer">
                        <a href="${url}" download="${this.escapeHtml(fileName)}" class="btn btn-primary">
                            Descargar
                        </a>
                    </div>
                `;
            }
            
            document.getElementById('docPreviewModal')?.classList.remove('hidden');
            document.getElementById('docPreviewModal')?.classList.add('flex');
            
        } catch (err) {
            console.error('Error loading document:', err);
            this.showError('Error al cargar el documento');
        }
    },
    
    showImagePreview(url) {
        const modal = document.getElementById('imagePreviewModal') || this.createImagePreviewModal();
        const img = document.getElementById('imagePreviewImg');
        if (img) img.src = url;
        modal?.classList.remove('hidden');
        modal?.classList.add('flex');
    },
    
    hideDocPreview() {
        document.getElementById('docPreviewModal')?.classList.add('hidden');
        document.getElementById('docPreviewModal')?.classList.remove('flex');
    },
    
    hideImagePreview() {
        document.getElementById('imagePreviewModal')?.classList.add('hidden');
        document.getElementById('imagePreviewModal')?.classList.remove('flex');
    },
    
    // Tooltips
    initTooltips() {
        document.addEventListener('mouseover', (e) => {
            const el = e.target.closest('[data-tooltip]');
            if (!el) return;
            
            const text = el.dataset.tooltip;
            if (!text) return;
            
            const tooltip = document.createElement('div');
            tooltip.className = 'tooltip';
            tooltip.innerHTML = text.replace(/\n/g, '<br>');
            document.body.appendChild(tooltip);
            
            const rect = el.getBoundingClientRect();
            tooltip.style.left = `${rect.left + rect.width / 2 - tooltip.offsetWidth / 2}px`;
            tooltip.style.top = `${rect.top - tooltip.offsetHeight - 8}px`;
            
            el._tooltip = tooltip;
        });
        
        document.addEventListener('mouseout', (e) => {
            const el = e.target.closest('[data-tooltip]');
            if (!el || !el._tooltip) return;
            el._tooltip.remove();
            delete el._tooltip;
        });
    },
    
    // Utilities
    formatHumanTime(date) {
        const now = new Date();
        const diff = now - date;
        
        if (diff < 60000) return 'ahora';
        if (diff < 3600000) return `hace ${Math.floor(diff / 60000)} min`;
        if (diff < 86400000) return `hace ${Math.floor(diff / 3600000)} h`;
        if (diff < 604800000) return `hace ${Math.floor(diff / 86400000)} d`;
        
        return date.toLocaleDateString('es-ES', { day: '2-digit', month: '2-digit' });
    },
    
    formatNumber(num) {
        if (!num && num !== 0) return '-';
        if (num >= 1000) return (num / 1000).toFixed(1) + 'k';
        return num.toString();
    },
    
    formatFileSize(bytes) {
        if (!bytes) return '';
        if (bytes < 1024) return bytes + ' B';
        if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
        return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    },
    
    formatContent(text) {
        if (!text) return '';
        // Escape HTML
        const escaped = this.escapeHtml(text);
        // Preservar saltos de línea
        return escaped.replace(/\n/g, '<br>');
    },
    
    escapeHtml(text) {
        if (!text) return '';
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    },
    
    debounce(fn, ms) {
        let timeout;
        return (...args) => {
            clearTimeout(timeout);
            timeout = setTimeout(() => fn.apply(this, args), ms);
        };
    },
    
    isScrolledToBottom() {
        if (!this.elements.messagesArea) return true;
        const threshold = 50;
        return this.elements.messagesArea.scrollHeight - 
               this.elements.messagesArea.scrollTop - 
               this.elements.messagesArea.clientHeight < threshold;
    },
    
    scrollToBottom() {
        if (!this.elements.messagesArea) return;
        this.elements.messagesArea.scrollTop = this.elements.messagesArea.scrollHeight;
    },
    
    handleScroll() {
        // Implementar lazy loading si es necesario
    },
    
    showError(message) {
        window.sofiaToast?.(message, 'error') || alert(message);
    },
    
    toggleReasoning(btn) {
        const reasoning = btn.closest('.message')?.querySelector('.reasoning-content');
        if (reasoning) {
            reasoning.classList.toggle('hidden');
            btn.classList.toggle('expanded');
        }
    },
    
    createDocPreviewModal() {
        const modal = document.createElement('div');
        modal.id = 'docPreviewModal';
        modal.className = 'modal hidden';
        modal.innerHTML = `
            <div class="modal-overlay" onclick="ChatState.hideDocPreview()"></div>
            <div class="modal-content modal-lg">
                <div id="docPreviewContent"></div>
            </div>
        `;
        document.body.appendChild(modal);
        return modal;
    },
    
    createImagePreviewModal() {
        const modal = document.createElement('div');
        modal.id = 'imagePreviewModal';
        modal.className = 'modal hidden';
        modal.innerHTML = `
            <div class="modal-overlay" onclick="ChatState.hideImagePreview()"></div>
            <div class="modal-content">
                <img id="imagePreviewImg" src="" alt="Preview" style="max-width: 100%; max-height: 80vh;">
            </div>
        `;
        document.body.appendChild(modal);
        return modal;
    }
};

// Inicializar cuando el DOM esté listo
if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => ChatState.init());
} else {
    ChatState.init();
}

// Exponer globalmente
window.ChatState = ChatState;
