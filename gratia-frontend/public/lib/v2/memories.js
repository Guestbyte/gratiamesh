(function () {
  async function api(path, opts) {
    const r = await fetch('/api/v1' + path, Object.assign({ credentials: 'same-origin', headers: { 'Content-Type': 'application/json' } }, opts || {}));
    if (!r.ok) throw new Error(await r.text());
    if (r.status === 204) return null;
    return r.json();
  }

  function el(id) { return document.getElementById(id); }

  async function loadHealth() {
    try {
      const h = await api('/admin/memory/health');
      el('mem-health').innerHTML = '<strong>Sidecar</strong>: ' + (h.enabled ? 'activado' : 'desactivado') +
        ' · URL MCP: <code>' + (h.backend_url || '—') + '</code>';
    } catch (e) {
      el('mem-health').textContent = 'No se pudo leer health: ' + e.message;
    }
  }

  async function loadList() {
    const data = await api('/agent-memories');
    const items = data.items || [];
    if (!items.length) {
      el('mem-list').innerHTML = '<p class="text-muted">Sin memorias. Crea una y vincula agentes en la API o desde el editor (próximo paso).</p>';
      return;
    }
    el('mem-list').innerHTML = '<table class="g2-table"><thead><tr><th>Nombre</th><th>Slug</th><th>Estado</th></tr></thead><tbody>' +
      items.map(function (m) {
        return '<tr><td>' + escapeHtml(m.name) + '</td><td><code>' + escapeHtml(m.slug) + '</code></td><td>' + escapeHtml(m.status) + '</td></tr>';
      }).join('') + '</tbody></table>';
  }

  function escapeHtml(s) {
    return String(s || '').replace(/[&<>"']/g, function (c) {
      return ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c];
    });
  }

  el('mem-new').addEventListener('click', async function () {
    const name = window.prompt('Nombre de la memoria');
    if (!name) return;
    const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 48);
    try {
      await api('/agent-memories', { method: 'POST', body: JSON.stringify({ name: name.trim(), slug: slug, description: '' }) });
      await loadList();
      if (window.gmToast) window.gmToast({ message: 'Memoria creada; provisión en background', type: 'success' });
    } catch (e) {
      if (window.gmToast) window.gmToast({ message: e.message, type: 'error' });
    }
  });

  loadHealth().then(loadList).catch(function (e) {
    el('mem-list').textContent = e.message;
  });
})();
