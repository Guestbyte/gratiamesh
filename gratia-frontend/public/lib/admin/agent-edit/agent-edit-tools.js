/* g2AgentEditToolsPart — mixin for g2AgentEdit */
(function () {
  window.g2AgentEditToolsPart = function () {
    return {
    /* ── Tool pickers ───────────────────────────────────────────────── */
    toolsInGroup(groupId) {
      const gid = this.normUUID(groupId);
      return (this.tools || []).filter((t) => this.normUUID(t.groupId) === gid);
    },
    get sortedToolGroups() {
      const rank = (g) => {
        const s = String(g.slug || '');
        if (s === 'gratia-platform-read') return 0;
        if (s === 'gratia-platform-write') return 1;
        if (s === 'ungrouped') return 90;
        return g.isSystem ? 10 : 20;
      };
      return [...(this.toolGroups || [])].sort((a, b) => {
        const d = rank(a) - rank(b);
        if (d !== 0) return d;
        return String(a.name || '').localeCompare(String(b.name || ''));
      });
    },
    get formEffectiveToolCount() {
      const ids = new Set();
      for (const gid of this.form.toolGroupIds || []) {
        for (const t of this.toolsInGroup(gid)) ids.add(this.normUUID(t.id));
      }
      for (const tid of this.form.toolIds || []) ids.add(this.normUUID(tid));
      return ids.size;
    },
    pickerQuery() {
      return String(this.toolPickerQuery || '').trim().toLowerCase();
    },
    groupMatchesPicker(g) {
      const q = this.pickerQuery();
      if (!q) return true;
      const hay = `${g.name || ''} ${g.slug || ''}`.toLowerCase();
      if (hay.includes(q)) return true;
      return this.toolsInGroup(g.id).some((t) => String(t.name || '').toLowerCase().includes(q));
    },
    filteredToolsInGroup(groupId) {
      const q = this.pickerQuery();
      const tools = this.toolsInGroup(groupId);
      if (!q) return tools;
      const g = (this.toolGroups || []).find((x) => this.normUUID(x.id) === this.normUUID(groupId));
      if (g && `${g.name || ''} ${g.slug || ''}`.toLowerCase().includes(q)) return tools;
      return tools.filter((t) => String(t.name || '').toLowerCase().includes(q));
    },
    isGroupExpanded(groupId) {
      const gid = this.normUUID(groupId);
      if (this.pickerQuery()) return true;
      if (Object.prototype.hasOwnProperty.call(this.expandedToolGroups, gid)) {
        return !!this.expandedToolGroups[gid];
      }
      // Large groups start collapsed; small ones open.
      return this.toolsInGroup(gid).length <= 8;
    },
    toggleGroupExpanded(groupId) {
      const gid = this.normUUID(groupId);
      const next = !this.isGroupExpanded(gid);
      this.expandedToolGroups = { ...this.expandedToolGroups, [gid]: next };
    },
    toolInBoundGroup(tool) {
      return (this.form.toolGroupIds || []).includes(this.normUUID(tool.groupId));
    },
    toolSelected(tool) {
      const id = this.normUUID(tool.id);
      return this.toolInBoundGroup(tool) || (this.form.toolIds || []).includes(id);
    },
    toggleFormKnowledge(id) {
      const cur = this.form.knowledgeIds || [];
      this.form.knowledgeIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    isMemoryBound(memoryId) {
      const mid = this.normUUID(memoryId);
      return (this.form.memoryBindings || []).some((b) => b.memory_id === mid);
    },
    memoryAccess(memoryId) {
      const mid = this.normUUID(memoryId);
      const b = (this.form.memoryBindings || []).find((x) => x.memory_id === mid);
      return b ? b.access : 'read';
    },
    toggleFormMemory(memoryId, checked) {
      const mid = this.normUUID(memoryId);
      let next = [...(this.form.memoryBindings || [])];
      if (!checked) {
        next = next.filter((b) => b.memory_id !== mid);
      } else if (!next.some((b) => b.memory_id === mid)) {
        next.push({ memory_id: mid, access: 'read' });
      }
      this.form.memoryBindings = next;
      this.checkDirty();
    },
    setFormMemoryAccess(memoryId, access) {
      const mid = this.normUUID(memoryId);
      this.form.memoryBindings = (this.form.memoryBindings || []).map((b) => (
        b.memory_id === mid ? { ...b, access: access === 'write' ? 'write' : 'read' } : b
      ));
      this.checkDirty();
    },
    async saveMemoryBindings(agentId) {
      const bindings = (this.form.memoryBindings || []).map((b) => ({
        memory_id: b.memory_id,
        access: b.access === 'write' ? 'write' : 'read',
      }));
      const res = await fetch('/api/v1/agents/' + encodeURIComponent(agentId) + '/memory-bindings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ bindings }),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || ('HTTP ' + res.status));
      }
    },
    toggleFormDataProduct(id) {
      const cur = this.form.dataProductIds || [];
      this.form.dataProductIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormGlossary(id) {
      const cur = this.form.glossaryIds || [];
      this.form.glossaryIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormTool(id) {
      const tool = (this.tools || []).find((t) => this.normUUID(t.id) === id);
      if (tool && this.toolInBoundGroup(tool)) return;
      const cur = this.form.toolIds || [];
      this.form.toolIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormToolGroup(id) {
      const cur = this.form.toolGroupIds || [];
      const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
      this.form.toolGroupIds = next;
      // Drop direct picks that are now covered by a bound group.
      const covered = new Set();
      for (const gid of next) {
        for (const t of this.toolsInGroup(gid)) covered.add(this.normUUID(t.id));
      }
      this.form.toolIds = (this.form.toolIds || []).filter((tid) => !covered.has(tid));
    },
    };
  };
})();
