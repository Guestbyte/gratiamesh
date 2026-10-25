/* Safe markdown → HTML for end-user chat (used by gAppChat). */
(function () {
  function escapeHTML(s) {
    return String(s || '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function inlineMarkup(s) {
    let h = escapeHTML(s)
      .replace(/`([^`\n]+)`/g, '<code>$1</code>')
      .replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>');
    h = h.replace(/(^|[^*\s])\*([^*\n]+)\*/g, '$1<em>$2</em>')
      .replace(/~~([^~\n]+)~~/g, '<del>$1</del>')
      .replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
    return h;
  }

  function isMdTableSep(line) {
    const cells = String(line || '').trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map((c) => c.trim());
    return cells.length > 1 && cells.every((c) => /^:?-{3,}:?$/.test(c));
  }

  function isMdTableRow(line) {
    const s = String(line || '').trim();
    return s.includes('|') && (s.match(/\|/g) || []).length >= 2 && !isMdTableSep(s);
  }

  function mdCells(line) {
    let s = String(line || '').trim();
    if (s.startsWith('|')) s = s.slice(1);
    if (s.endsWith('|')) s = s.slice(0, -1);
    return s.split('|').map((c) => c.trim());
  }

  function renderMarkdown(md) {
    if (!md) return '';
    const lines = String(md).split('\n');
    let html = '';
    let inCode = false;
    let inUl = false;
    let inOl = false;
    let codeLang = '';
    const closeLists = () => {
      if (inUl) { html += '</ul>'; inUl = false; }
      if (inOl) { html += '</ol>'; inOl = false; }
    };
    for (let i = 0; i < lines.length; i++) {
      const raw = lines[i];
      if (/^\s*```/.test(raw)) {
        closeLists();
        if (inCode) { html += '</code></pre></div>'; inCode = false; }
        else {
          codeLang = raw.replace(/^\s*```/, '').trim();
          html += '<div class="app-code"><div class="app-code__head"><span>' + escapeHTML(codeLang) + '</span><button type="button" class="app-code__copy" data-code>Copy</button></div><pre><code>';
          inCode = true;
        }
        continue;
      }
      if (inCode) { html += escapeHTML(raw) + '\n'; continue; }
      const line = raw.replace(/\s+$/, '');
      if (isMdTableRow(line) && isMdTableSep(lines[i + 1] || '')) {
        closeLists();
        const header = mdCells(line);
        const rows = [];
        i += 2;
        while (i < lines.length && isMdTableRow(lines[i])) { rows.push(mdCells(lines[i])); i++; }
        i--;
        const cell = (c) => '<td>' + inlineMarkup(c || '') + '</td>';
        html += '<div class="app-table-wrap"><table><thead><tr>' + header.map((c) => '<th>' + inlineMarkup(c) + '</th>').join('') + '</tr></thead><tbody>';
        for (const r of rows) html += '<tr>' + header.map((_, j) => cell(r[j])).join('') + '</tr>';
        html += '</tbody></table></div>';
        continue;
      }
      const h = line.match(/^(#{1,4})\s+(.*)$/);
      if (h) { closeLists(); html += '<h' + (h[1].length + 1) + '>' + inlineMarkup(h[2]) + '</h' + (h[1].length + 1) + '>'; continue; }
      if (/^(\*{3,}|-{3,}|_{3,})\s*$/.test(line.trim())) { closeLists(); html += '<hr>'; continue; }
      if (/^>\s?/.test(line)) { closeLists(); html += '<blockquote>' + inlineMarkup(line.replace(/^>\s?/, '')) + '</blockquote>'; continue; }
      if (/^\s*[-*+]\s+/.test(line)) {
        if (!inUl) { if (inOl) { html += '</ol>'; inOl = false; } html += '<ul>'; inUl = true; }
        html += '<li>' + inlineMarkup(line.replace(/^\s*[-*+]\s+/, '')) + '</li>';
        continue;
      }
      if (/^\s*\d+\.\s+/.test(line)) {
        if (!inOl) { if (inUl) { html += '</ul>'; inUl = false; } html += '<ol>'; inOl = true; }
        html += '<li>' + inlineMarkup(line.replace(/^\s*\d+\.\s+/, '')) + '</li>';
        continue;
      }
      closeLists();
      if (!line.trim()) continue;
      html += '<p>' + inlineMarkup(line) + '</p>';
    }
    if (inCode) html += '</code></pre></div>';
    if (inUl) html += '</ul>';
    if (inOl) html += '</ol>';
    return html;
  }

  window.gmAppMarkdown = {
    escapeHTML,
    inlineMarkup,
    isMdTableSep,
    isMdTableRow,
    mdCells,
    renderMarkdown,
  };
})();
