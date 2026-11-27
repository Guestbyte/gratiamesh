    document.addEventListener('alpine:init', () => {
      Alpine.data('g2Webhooks', () => ({
        helpSec: null,
        helpCatalog: {
          page: {
            titleKey: 'webhooks.helpPageTitle', title: 'About Webhooks',
            intros: [{ key: 'webhooks.helpPageIntro', fallback: 'Webhooks let external systems push events into GratiaMesh, or receive events from it, with HMAC signing.' }],
            fields: [
              { labelKey: 'webhooks.tabInbound', label: 'Inbound', textKey: 'webhooks.helpInbound', fallback: 'Signed endpoints that run an agent or an MCP tool when called.' },
              { labelKey: 'webhooks.tabOutbound', label: 'Outbound', textKey: 'webhooks.helpOutbound', fallback: 'Subscriptions that deliver platform events to your own HTTP endpoint.' },
              { labelKey: 'webhooks.endpoint', label: 'Endpoint', textKey: 'webhooks.helpEndpoint', fallback: 'The listen path; the signing secret is shown once at creation and on rotation.' },
              { labelKey: 'webhooks.kpiDeliveries24h', label: 'Deliveries (24h)', textKey: 'webhooks.helpDeliveries', fallback: 'Inbound deliveries and outbound copy attempts in the last 24h.' },
            ],
            noteKey: 'webhooks.helpNote', noteFallback: 'Every request must include X-Gratia-Timestamp and an HMAC-SHA256 X-Gratia-Signature.',
          },
          triggerForm: {
            titleKey: 'webhooks.helpTriggerTitle', title: 'Inbound trigger form',
            intros: [{ key: 'webhooks.helpTriggerIntro', fallback: 'Define what happens when the endpoint is called.' }],
            fields: [
              { labelKey: 'webhooks.actionType', label: 'Action type', textKey: 'webhooks.helpTriggerAction', fallback: 'agent_prompt renders the template as an async agent message; tool_invoke passes the request body as MCP tool arguments.' },
              { labelKey: 'webhooks.messageTemplate', label: 'Message template', textKey: 'webhooks.helpTriggerTemplate', fallback: 'Supports {{body}}, {{body_json}} and {{header:Name}} placeholders.' },
              { labelKey: 'webhooks.advanced', label: 'Advanced', textKey: 'webhooks.helpTriggerAdvanced', fallback: 'Rate limit, max body size and an optional IP/CIDR allowlist.' },
            ],
          },
          subForm: {
            titleKey: 'webhooks.helpSubTitle', title: 'Outbound subscription form',
            intros: [{ key: 'webhooks.helpSubIntro', fallback: 'Choose which platform events your endpoint should receive and with what retry policy.' }],
            fields: [
              { labelKey: 'webhooks.events', label: 'Events', textKey: 'webhooks.helpSubEvents', fallback: 'Comma-separated event names (agent_run.*, knowledge.reindex.*, background_job.failed…).' },
              { labelKey: 'webhooks.filterAgent', label: 'Filter by agent', textKey: 'webhooks.helpSubFilterAgent', fallback: 'Only deliver events related to the selected agent (optional).' },
              { labelKey: 'webhooks.filterKnowledge', label: 'Filter by knowledge', textKey: 'webhooks.helpSubFilterKnowledge', fallback: 'Only deliver events related to the selected knowledge (optional).' },
              { labelKey: 'webhooks.maxAttempts', label: 'Max attempts', textKey: 'webhooks.helpSubAttempts', fallback: 'Delivery attempts before the subscription moves to dead state.' },
            ],
          },
        },

        activeTab: 'inbound',
        items: [],
        outboundItems: [],
        agents: [],
        tools: [],
        knowledge: [],
        summary: {},
        loading: false,
        q: '',
        outboundQ: '',
        statusFilter: '',
        outboundStatusFilter: '',
        formOpen: false,
        secretOpen: false,
        detailOpen: false,
        templateHelpOpen: false,
        deliveryDetailOpen: false,
        deliveryDetail: null,
        deliveryDetailLoading: false,
        deliveryStatusFilter: '',
        deliveryDateFrom: '',
        deliveryDateTo: '',
        deliveryRunFilter: '',
        actionMenu: '',
        outboundActionMenu: '',
        outboundFormOpen: false,
        outboundEditing: false,
        outboundEditingId: null,
        outboundSaving: false,
        outboundFormError: '',
        outboundDetailOpen: false,
        outboundDetail: null,
        outboundDeliveries: [],
        outboundDeliveryDetailOpen: false,
        outboundDeliveryDetail: null,
        outboundForm: {
          name: '', description: '', target_url: '', events: [],
          filter_agent_id: '', filter_knowledge_id: '', enabled: true, max_attempts: 8,
        },
        outboundEventOptions: [
          { id: 'agent_run.completed', label: 'agent_run.completed' },
          { id: 'agent_run.failed', label: 'agent_run.failed' },
          { id: 'agent_run.started', label: 'agent_run.started' },
          { id: 'knowledge.reindex.finished', label: 'knowledge.reindex.finished' },
          { id: 'background_job.failed', label: 'background_job.failed' },
          { id: 'schedule.tick', label: 'schedule.tick' },
          { id: 'sandbox.deploy.finished', label: 'sandbox.deploy.finished' },
          { id: 'autoscaling.scaled', label: 'autoscaling.scaled' },
          { id: 'audit.recorded', label: 'audit.recorded' },
          { id: 'usage.quota.exceeded', label: 'usage.quota.exceeded' },
          { id: 'auth.login.failed', label: 'auth.login.failed' },
          { id: 'user.api_key.rotated', label: 'user.api_key.rotated' },
          { id: 'webhook.outbound.exhausted', label: 'webhook.outbound.exhausted' },
        ],
        secretMode: 'inbound',
        editing: false,
        editingId: null,
        saving: false,
        formError: '',
        form: {
          name: '', description: '', agent_id: '', action_type: 'agent_prompt', tool_id: '',
          message_template: '{{body}}',
          system_prefix: '', enabled: true, rate_limit_per_minute: 60, max_body_bytes: 262144,
          ip_allowlist_text: '',
        },
        secretPlain: '',
        secretURL: '',
        secretCurl: '',
        detail: null,
        deliveries: [],

        t(key, fallback, vars) {
          if (!key) return fallback || '';
          const dict = (window.__i18nData && window.__i18nData[document.documentElement.lang || 'en']) || {};
          let s = key.split('.').reduce((o, k) => (o && o[k] != null ? o[k] : null), dict);
          if (s == null) s = fallback || key;
          if (vars) Object.keys(vars).forEach((k) => { s = String(s).replace('{' + k + '}', vars[k]); });
          return s;
        },
        openHelp(sec) { this.helpSec = sec; },
        closeHelp() { this.helpSec = null; },
        helpMeta(sec) {
          const id = sec || this.helpSec;
          return (id && this.helpCatalog[id]) || null;
        },
        helpTitle(sec) {
          const m = this.helpMeta(sec);
          if (!m) return this.t('common.help', 'Help');
          return this.t(m.titleKey, m.title || 'Help');
        },

        get mcpTools() {
          return (this.tools || []).filter((t) => String(t.tool_type || t.toolType || '').toLowerCase() === 'mcp' && t.enabled !== false);
        },

        get filtered() {
          const q = this.q.trim().toLowerCase();
          return this.items.filter((row) => {
            if (this.statusFilter === 'enabled' && !row.enabled) return false;
            if (this.statusFilter === 'disabled' && row.enabled) return false;
            if (!q) return true;
            const agent = this.agentName(row.agent_id).toLowerCase();
            return (row.name || '').toLowerCase().includes(q)
              || (row.description || '').toLowerCase().includes(q)
              || agent.includes(q);
          });
        },

        get disabledCount() {
          const total = Number(this.summary.triggers_total) || 0;
          const enabled = Number(this.summary.triggers_enabled) || 0;
          return Math.max(0, total - enabled);
        },

        get outboundFiltered() {
          const q = this.outboundQ.trim().toLowerCase();
          return this.outboundItems.filter((row) => {
            if (this.outboundStatusFilter === 'enabled' && !row.enabled) return false;
            if (this.outboundStatusFilter === 'disabled' && row.enabled) return false;
            if (!q) return true;
            return (row.name || '').toLowerCase().includes(q)
              || (row.target_url || '').toLowerCase().includes(q);
          });
        },

        setTab(tab) {
          this.activeTab = tab;
          if (tab === 'outbound' && !this.outboundItems.length) this.loadSubscriptions();
        },

        get filteredDeliveries() {
          const runQ = (this.deliveryRunFilter || '').trim().toLowerCase();
          return this.deliveries.filter((d) => {
            if (this.deliveryStatusFilter && d.status !== this.deliveryStatusFilter) return false;
            if (runQ && !(d.agent_run_id || '').toLowerCase().includes(runQ)) return false;
            if (this.deliveryDateFrom) {
              const from = new Date(this.deliveryDateFrom + 'T00:00:00');
              if (new Date(d.received_at) < from) return false;
            }
            if (this.deliveryDateTo) {
              const to = new Date(this.deliveryDateTo + 'T23:59:59.999');
              if (new Date(d.received_at) > to) return false;
            }
            return true;
          });
        },

        setStatusFilter(value) {
          this.statusFilter = value;
        },

        closeForm() {
          this.formOpen = false;
        },

        closeSecret() {
          this.secretOpen = false;
        },

        async ackSecret() {
          this.secretOpen = false;
          await this.refreshAll();
        },

        closeDetail() {
          this.detailOpen = false;
        },

        agentName(id) {
          const a = this.agents.find((x) => x.id === id);
          return a ? a.name : (id ? String(id).slice(0, 8) + '…' : '—');
        },

        hookURL(row) {
          if (!row) return '';
          return window.location.origin + (row.endpoint_path || ('/api/v1/hooks/' + row.id));
        },

        async load() {
          await this.refreshAll();
        },

        async refreshAll() {
          if (this.loading) return;
          this.loading = true;
          try {
            await Promise.all([this.loadSummary(), this.loadTriggers(), this.loadAgents(), this.loadTools(), this.loadKnowledge()]);
            if (this.activeTab === 'outbound') await this.loadSubscriptions();
            if (this.detail?.id) {
              const updated = this.items.find((i) => i.id === this.detail.id);
              if (updated) this.detail = updated;
            }
          } finally {
            this.loading = false;
          }
        },

        async loadKnowledge() {
          try {
            const res = await fetch('/api/v1/knowledge', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const list = Array.isArray(data) ? data : (data.items || []);
            this.knowledge = list;
          } catch (_e) { /* ignore */ }
        },

        async loadSubscriptions() {
          try {
            const res = await fetch('/api/v1/webhooks/subscriptions', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.outboundItems = (data.items || []).map((row) => ({ ...row, _toggling: false }));
          } catch (_e) { /* ignore */ }
        },

        async loadSummary() {
          try {
            const res = await fetch('/api/v1/webhooks/summary', { credentials: 'include' });
            if (res.ok) this.summary = await res.json();
          } catch (_e) { /* ignore */ }
        },

        async loadTriggers() {
          try {
            const res = await fetch('/api/v1/webhooks/triggers', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const list = Array.isArray(data) ? data : (data.items || []);
            this.items = list.map((row) => ({ ...row, _toggling: false }));
          } catch (_e) { /* ignore */ }
        },

        async loadAgents() {
          try {
            const res = await fetch('/api/v1/agents', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            const list = Array.isArray(data) ? data : (data.items || data.agents || []);
            this.agents = list.filter((a) => a.enabled !== false);
          } catch (_e) { /* ignore */ }
        },

        async loadTools() {
          try {
            const res = await fetch('/api/v1/tools', { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            this.tools = Array.isArray(data) ? data : (data.items || data.tools || []);
          } catch (_e) { /* ignore */ }
        },

        openCreate() {
          this.editing = false;
          this.editingId = null;
          this.formError = '';
          this.form = {
            name: '', description: '', agent_id: '', action_type: 'agent_prompt', tool_id: '',
            message_template: '{{body}}',
            system_prefix: '', enabled: true, rate_limit_per_minute: 60, max_body_bytes: 262144,
            ip_allowlist_text: '',
          };
          this.formOpen = true;
        },

        openEdit(row) {
          if (!row) return;
          this.editing = true;
          this.editingId = row.id;
          this.formError = '';
          const cfg = row.action_config || {};
          const cfgObj = (typeof cfg === 'string') ? (() => { try { return JSON.parse(cfg); } catch (_e) { return {}; } })() : cfg;
          this.form = {
            name: row.name || '',
            description: row.description || '',
            agent_id: row.agent_id || '',
            action_type: row.action_type || 'agent_prompt',
            tool_id: cfgObj.tool_id || '',
            message_template: row.message_template || '{{body}}',
            system_prefix: row.system_prefix || '',
            enabled: !!row.enabled,
            rate_limit_per_minute: row.rate_limit_per_minute || 60,
            max_body_bytes: row.max_body_bytes || 262144,
            ip_allowlist_text: (row.ip_allowlist || []).join('\n'),
          };
          this.formOpen = true;
        },

        allowlistFromForm() {
          return (this.form.ip_allowlist_text || '').split(/\n+/).map((s) => s.trim()).filter(Boolean);
        },

        async saveForm() {
          this.saving = true;
          this.formError = '';
          const body = {
            name: this.form.name.trim(),
            description: this.form.description,
            agent_id: this.form.agent_id,
            action_type: this.form.action_type || 'agent_prompt',
            message_template: this.form.message_template,
            system_prefix: this.form.system_prefix,
            enabled: this.form.enabled,
            rate_limit_per_minute: this.form.rate_limit_per_minute,
            max_body_bytes: this.form.max_body_bytes,
            ip_allowlist: this.allowlistFromForm(),
          };
          if (body.action_type === 'tool_invoke') {
            body.action_config = { tool_id: this.form.tool_id };
            body.message_template = body.message_template || '{{body}}';
          }
          try {
            const url = this.editing ? '/api/v1/webhooks/triggers/' + this.editingId : '/api/v1/webhooks/triggers';
            const method = this.editing ? 'PATCH' : 'POST';
            const res = await fetch(url, {
              method,
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              this.formError = data.error || ('HTTP ' + res.status);
              return;
            }
            this.formOpen = false;
            await this.refreshAll();
            if (data.secret) this.showSecret(data);
          } catch (e) {
            this.formError = String(e.message || e);
          } finally {
            this.saving = false;
          }
        },

        showSecret(row) {
          this.secretMode = 'inbound';
          this.secretPlain = row.secret || '';
          this.secretURL = this.hookURL(row);
          this.secretCurl = [
            '# Sign body with HMAC-SHA256; set TS to unix seconds (±300s)',
            'BODY=\'{"event":"test"}\'',
            'TS=$(date +%s)',
            'SIG=$(printf %s "$BODY" | openssl dgst -sha256 -hmac \'' + this.secretPlain + '\' | awk \'{print $2}\')',
            'curl -sk -X POST \'' + this.secretURL + '\' \\',
            '  -H "Content-Type: application/json" \\',
            '  -H "X-Gratia-Timestamp: $TS" \\',
            '  -H "X-Gratia-Signature: sha256=$SIG" \\',
            '  -d "$BODY"',
          ].join('\n');
          this.secretOpen = true;
        },

        async rotateSecret(row) {
          if (!row) return;
          const ok = await window.gmConfirm({
            title: this.t('webhooks.rotate', 'Rotate secret'),
            message: this.t('webhooks.confirmRotate', 'Rotate the signing secret? Emitters must be updated immediately.'),
            confirmText: this.t('webhooks.rotate', 'Rotate secret'),
            danger: true,
          });
          if (!ok) return;
          const res = await fetch('/api/v1/webhooks/triggers/' + row.id + '/rotate-secret', {
            method: 'POST', credentials: 'include',
          });
          const data = await res.json().catch(() => ({}));
          if (res.ok && data.secret) {
            await this.refreshAll();
            this.showSecret(data);
          }
        },

        async toggleEnabled(row) {
          if (!row || row._toggling) return;
          const next = !row.enabled;
          row._toggling = true;
          try {
            const res = await fetch('/api/v1/webhooks/triggers/' + row.id, {
              method: 'PATCH',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ enabled: next }),
            });
            if (!res.ok) return;
            await this.refreshAll();
          } finally {
            row._toggling = false;
          }
        },

        showOutboundSecret(row) {
          this.secretMode = 'outbound';
          this.secretPlain = row.secret || '';
          this.secretURL = row.target_url || '';
          this.secretCurl = [
            '# Verify X-Gratia-Signature on your receiver (HMAC-SHA256 of raw body)',
            '# Headers: X-Gratia-Event, X-Gratia-Delivery-Id, X-Gratia-Timestamp, X-Gratia-Signature',
          ].join('\n');
          this.secretOpen = true;
        },

        openOutboundCreate() {
          this.outboundEditing = false;
          this.outboundEditingId = null;
          this.outboundFormError = '';
          this.outboundForm = {
            name: '', description: '', target_url: '', events: ['agent_run.completed'],
            filter_agent_id: '', filter_knowledge_id: '', enabled: true, max_attempts: 8,
          };
          this.outboundFormOpen = true;
        },

        openOutboundEdit(row) {
          if (!row) return;
          this.outboundEditing = true;
          this.outboundEditingId = row.id;
          this.outboundFormError = '';
          const filters = row.filters || {};
          this.outboundForm = {
            name: row.name || '',
            description: row.description || '',
            target_url: row.target_url || '',
            events: [...(row.events || [])],
            filter_agent_id: filters.agent_id || '',
            filter_knowledge_id: filters.knowledge_id || '',
            enabled: !!row.enabled,
            max_attempts: row.max_attempts || 8,
          };
          this.outboundFormOpen = true;
        },

        closeOutboundForm() { this.outboundFormOpen = false; },

        async saveOutboundForm() {
          this.outboundSaving = true;
          this.outboundFormError = '';
          const body = {
            name: this.outboundForm.name.trim(),
            description: this.outboundForm.description,
            target_url: this.outboundForm.target_url.trim(),
            events: this.outboundForm.events,
            filter_agent_id: this.outboundForm.filter_agent_id,
            filter_knowledge_id: this.outboundForm.filter_knowledge_id,
            enabled: this.outboundForm.enabled,
            max_attempts: this.outboundForm.max_attempts,
          };
          try {
            const url = this.outboundEditing
              ? '/api/v1/webhooks/subscriptions/' + this.outboundEditingId
              : '/api/v1/webhooks/subscriptions';
            const res = await fetch(url, {
              method: this.outboundEditing ? 'PATCH' : 'POST',
              credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) { this.outboundFormError = data.error || ('HTTP ' + res.status); return; }
            this.outboundFormOpen = false;
            await this.refreshAll();
            if (data.secret) this.showOutboundSecret(data);
          } catch (e) {
            this.outboundFormError = String(e.message || e);
          } finally {
            this.outboundSaving = false;
          }
        },

        async toggleOutboundEnabled(row) {
          if (!row || row._toggling) return;
          row._toggling = true;
          const next = !row.enabled;
          try {
            const res = await fetch('/api/v1/webhooks/subscriptions/' + row.id, {
              method: 'PATCH', credentials: 'include',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ enabled: next }),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              if (window.gmToast) window.gmToast({ message: data.error || ('HTTP ' + res.status), type: 'error' });
              return;
            }
            await this.loadSubscriptions();
            if (window.gmToast) {
              window.gmToast({
                message: next
                  ? this.t('webhooks.outboundEnabled', 'Subscription enabled')
                  : this.t('webhooks.outboundDisabled', 'Subscription disabled'),
                type: 'success',
              });
            }
          } catch (e) {
            if (window.gmToast) window.gmToast({ message: String(e.message || e), type: 'error' });
          } finally { row._toggling = false; }
        },

        async rotateOutboundSecret(row) {
          const ok = await window.gmConfirm({
            title: this.t('webhooks.rotate', 'Rotate secret'),
            message: this.t('webhooks.confirmRotateOutbound', 'Rotate the signing secret? Update your receiver immediately.'),
            confirmText: this.t('webhooks.rotate', 'Rotate secret'),
            danger: true,
          });
          if (!ok) return;
          const res = await fetch('/api/v1/webhooks/subscriptions/' + row.id + '/rotate-secret', { method: 'POST', credentials: 'include' });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            if (window.gmToast) window.gmToast({ message: data.error || ('HTTP ' + res.status), type: 'error' });
            return;
          }
          if (data.secret) { await this.loadSubscriptions(); this.showOutboundSecret(data); }
          if (window.gmToast) window.gmToast({ message: this.t('webhooks.secretRotated', 'Signing secret rotated'), type: 'success' });
        },

        async deleteOutbound(row) {
          const ok = await window.gmConfirm({
            title: this.t('common.delete', 'Delete'),
            message: this.t('webhooks.confirmDeleteOutbound', 'Delete this subscription and its delivery history?'),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          const res = await fetch('/api/v1/webhooks/subscriptions/' + row.id, { method: 'DELETE', credentials: 'include' });
          if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            if (window.gmToast) window.gmToast({ message: data.error || ('HTTP ' + res.status), type: 'error' });
            return;
          }
          await this.refreshAll();
          if (window.gmToast) window.gmToast({ message: this.t('webhooks.outboundDeleted', 'Subscription deleted'), type: 'success' });
        },

        async testOutbound(row) {
          if (!row) return;
          try {
            const res = await fetch('/api/v1/webhooks/subscriptions/' + row.id + '/test', { method: 'POST', credentials: 'include' });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) {
              if (window.gmToast) window.gmToast({ message: data.error || ('HTTP ' + res.status), type: 'error' });
              return;
            }
            if (this.outboundDetailOpen) await this.loadOutboundDeliveries();
            if (window.gmToast) window.gmToast({ message: this.t('webhooks.testQueued', 'Test delivery queued'), type: 'success' });
          } catch (e) {
            if (window.gmToast) window.gmToast({ message: String(e.message || e), type: 'error' });
          }
        },

        async openOutboundDetail(row) {
          this.outboundDetail = row;
          this.outboundDetailOpen = true;
          this.outboundDeliveries = [];
          await this.loadOutboundDeliveries();
        },

        closeOutboundDetail() { this.outboundDetailOpen = false; this.outboundDetail = null; },

        async loadOutboundDeliveries() {
          if (!this.outboundDetail) return;
          const res = await fetch('/api/v1/webhooks/subscriptions/' + this.outboundDetail.id + '/deliveries?limit=100', { credentials: 'include' });
          if (res.ok) this.outboundDeliveries = (await res.json()).items || [];
        },

        async openOutboundDeliveryDetail(d) {
          this.outboundDeliveryDetail = d;
          this.outboundDeliveryDetailOpen = true;
          const res = await fetch('/api/v1/webhooks/outbound-deliveries/' + d.id, { credentials: 'include' });
          if (res.ok) this.outboundDeliveryDetail = await res.json();
        },

        closeOutboundDeliveryDetail() { this.outboundDeliveryDetailOpen = false; this.outboundDeliveryDetail = null; },

        async retryOutboundDelivery(d) {
          if (!d) return;
          await fetch('/api/v1/webhooks/outbound-deliveries/' + d.id + '/retry', { method: 'POST', credentials: 'include' });
          await this.loadOutboundDeliveries();
          const res = await fetch('/api/v1/webhooks/outbound-deliveries/' + d.id, { credentials: 'include' });
          if (res.ok) this.outboundDeliveryDetail = await res.json();
        },

        async deleteTrigger(row) {
          const ok = await window.gmConfirm({
            title: this.t('common.delete', 'Delete'),
            message: this.t('webhooks.confirmDelete', 'Delete this trigger and its delivery history?'),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          });
          if (!ok) return;
          await fetch('/api/v1/webhooks/triggers/' + row.id, { method: 'DELETE', credentials: 'include' });
          await this.refreshAll();
        },

        async openDetail(row) {
          this.actionMenu = '';
          this.detail = row;
          this.deliveries = [];
          this.deliveryStatusFilter = '';
          this.deliveryDateFrom = '';
          this.deliveryDateTo = '';
          this.deliveryRunFilter = '';
          this.detailOpen = true;
          await this.loadDeliveries();
        },

        async loadDeliveries() {
          if (!this.detail) return;
          const res = await fetch('/api/v1/webhooks/triggers/' + this.detail.id + '/deliveries?limit=100', { credentials: 'include' });
          if (!res.ok) return;
          const data = await res.json();
          this.deliveries = data.items || [];
        },

        async openDeliveryDetail(d) {
          if (!d) return;
          this.deliveryDetail = d;
          this.deliveryDetailOpen = true;
          this.deliveryDetailLoading = true;
          try {
            const res = await fetch('/api/v1/webhooks/deliveries/' + d.id, { credentials: 'include' });
            if (res.ok) this.deliveryDetail = await res.json();
          } finally {
            this.deliveryDetailLoading = false;
          }
        },

        closeDeliveryDetail() {
          this.deliveryDetailOpen = false;
          this.deliveryDetail = null;
        },

        deliveryStatusClass(status) {
          if (status === 'succeeded') return 'g2-badge--ok';
          if (status === 'failed' || status === 'rejected') return 'g2-badge--danger';
          if (status === 'running') return 'g2-badge--warn';
          return 'g2-badge--muted';
        },

        agentRunOutputText(run) {
          if (!run || run.output == null) return '';
          const out = run.output;
          if (typeof out === 'string') return out;
          try {
            if (typeof out === 'object') {
              if (typeof out.content === 'string') return out.content;
              if (Array.isArray(out.content)) {
                return out.content.map((p) => (typeof p === 'string' ? p : (p.text || p.content || JSON.stringify(p)))).join('\n');
              }
              if (typeof out.message === 'string') return out.message;
              return JSON.stringify(out, null, 2);
            }
            return String(out);
          } catch (_e) {
            return String(out);
          }
        },

        async copyText(text) {
          try { await navigator.clipboard.writeText(text || ''); } catch (_e) { /* ignore */ }
        },

        truncate(s, n) {
          if (!s) return '—';
          const t = String(s);
          return t.length > n ? t.slice(0, n) + '…' : t;
        },
        fmtFull(d) {
          if (!d) return '—';
          const dt = new Date(d);
          return isNaN(dt) ? '—' : dt.toLocaleString();
        },

        fmtDuration(start, end) {
          if (!start || !end) return '—';
          const ms = new Date(end) - new Date(start);
          if (!Number.isFinite(ms) || ms < 0) return '—';
          if (ms < 1000) return ms + ' ms';
          if (ms < 60000) return (ms / 1000).toFixed(1) + ' s';
          return Math.floor(ms / 60000) + 'm ' + Math.round((ms % 60000) / 1000) + 's';
        },
      }));
    });
