/* g2AgentEditChannelsPart — API + web_embed channels on agent editor */
(function () {
  window.g2AgentEditChannelsPart = function () {
    return {
      channels: [],
      channelsLoading: false,
      channelBusy: false,
      revealedKey: '',
      embedDraftOpen: false,
      embedDraft: { name: '', origins: '', welcome: '' },

      get apiEndpoint() {
        return window.location.origin + '/v1/responses';
      },

      get apiCurlSnippet() {
        const model = this.editingAgentIndicator || '<agent-indicator>';
        const key = this.revealedKey || 'ch_YOUR_KEY';
        return `curl -sS ${this.apiEndpoint} \\\n  -H "Authorization: Bearer ${key}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${model}","input":"Hello"}'`;
      },

      // ponytail: IM = external bot → ch_*; no native Telegram/Slack kind yet
      get imBridgeSnippet() {
        const model = this.editingAgentIndicator || '<agent-indicator>';
        const key = this.revealedKey || 'ch_YOUR_KEY';
        return [
          '# External IM bot (Telegram/Slack/…) — keep the bot token outside Gratia',
          '# 1) Create an API channel below and paste the ch_* key here',
          '# 2) On each IM message, call Gratia then reply via the IM API',
          `curl -sS ${this.apiEndpoint} \\`,
          `  -H "Authorization: Bearer ${key}" \\`,
          `  -H "Content-Type: application/json" \\`,
          `  -d '{"model":"${model}","input":"<user message from IM>"}'`,
        ].join('\n');
      },

      async loadChannels() {
        if (!this.editingId) {
          this.channels = [];
          return;
        }
        this.channelsLoading = true;
        try {
          const res = await fetch('/api/v1/agents/' + this.editingId + '/channels', { credentials: 'include' });
          if (!res.ok) {
            this.channels = [];
            return;
          }
          const data = await res.json();
          this.channels = data.channels || [];
        } catch (_e) {
          this.channels = [];
        } finally {
          this.channelsLoading = false;
        }
      },

      openEmbedCreate() {
        this.embedDraftOpen = true;
        this.embedDraft = { name: 'Web embed', origins: '', welcome: '' };
      },

      async createChannel(kind) {
        if (!this.editingId) return;
        this.channelBusy = true;
        try {
          const body = { kind };
          if (kind === 'web_embed') {
            body.name = (this.embedDraft.name || 'Web embed').trim();
            body.welcome_message = (this.embedDraft.welcome || '').trim();
            body.allowed_origins = String(this.embedDraft.origins || '')
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean);
          } else {
            body.name = 'API';
          }
          const res = await fetch('/api/v1/agents/' + this.editingId + '/channels', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            window.gmToast && window.gmToast({ message: data.error || 'Could not create channel', type: 'error' });
            return;
          }
          if (data.api_key) this.revealedKey = data.api_key;
          this.embedDraftOpen = false;
          await this.loadChannels();
          window.gmToast && window.gmToast({
            message: kind === 'api'
              ? this.t('agentChannels.apiCreated', 'API channel created')
              : this.t('agentChannels.embedCreated', 'Embed channel created'),
            type: 'success',
          });
        } finally {
          this.channelBusy = false;
        }
      },

      async toggleChannel(ch) {
        if (!ch || !this.editingId) return;
        const res = await fetch('/api/v1/agents/' + this.editingId + '/channels/' + ch.id, {
          method: 'PATCH',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled: !ch.enabled }),
        });
        if (!res.ok) {
          window.gmToast && window.gmToast({ message: 'Update failed', type: 'error' });
          return;
        }
        await this.loadChannels();
      },

      async rotateChannelKey(ch) {
        if (!ch || !this.editingId) return;
        const ok = window.gmConfirm
          ? await window.gmConfirm({
              title: this.t('agentChannels.rotateTitle', 'Rotate API key?'),
              message: this.t('agentChannels.rotateMsg', 'The previous key stops working immediately.'),
              confirmText: this.t('agentChannels.rotate', 'Rotate key'),
              danger: true,
            })
          : true;
        if (!ok) return;
        const res = await fetch('/api/v1/agents/' + this.editingId + '/channels/' + ch.id + '/rotate-key', {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          window.gmToast && window.gmToast({ message: data.error || 'Rotate failed', type: 'error' });
          return;
        }
        if (data.api_key) this.revealedKey = data.api_key;
        await this.loadChannels();
      },

      async deleteChannel(ch) {
        if (!ch || !this.editingId) return;
        const ok = window.gmConfirm
          ? await window.gmConfirm({
              title: this.t('agentChannels.deleteTitle', 'Delete channel?'),
              message: this.t('agentChannels.deleteMsg', 'Integrations using this channel will stop working.'),
              confirmText: this.t('common.delete', 'Delete'),
              danger: true,
            })
          : true;
        if (!ok) return;
        const res = await fetch('/api/v1/agents/' + this.editingId + '/channels/' + ch.id, {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          window.gmToast && window.gmToast({ message: 'Delete failed', type: 'error' });
          return;
        }
        await this.loadChannels();
      },

      async copyText(text) {
        try {
          await navigator.clipboard.writeText(text || '');
          window.gmToast && window.gmToast({ message: this.t('common.copied', 'Copied'), type: 'success' });
        } catch (_e) { /* ignore */ }
      },
    };
  };
})();
