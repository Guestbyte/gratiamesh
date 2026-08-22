function escapeHtml(s) {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

function escapeAttr(s) {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

/** Normalize sqlc/pgtype JSON fields (string or {String, Valid}). */
function pgField(v) {
  if (v == null) return '';
  if (typeof v === 'string') return v;
  if (v.String != null) return v.Valid === false ? '' : String(v.String);
  return '';
}

/** Format sqlc timestamptz JSON for display. */
function pgTime(v) {
  if (v == null) return '';
  if (typeof v === 'string') return new Date(v).toLocaleString();
  if (v.Time != null) {
    if (v.Valid === false) return '';
    return new Date(v.Time).toLocaleString();
  }
  return '';
}

/** Human-readable duration from seconds (index runs, sync stats). */
function formatDurationSecs(secs) {
  const n = Number(secs) || 0;
  if (n <= 0) return '';
  if (n < 60) return `${n}s`;
  if (n < 3600) {
    const m = Math.round(n / 60);
    return `${m} min`;
  }
  const h = Math.floor(n / 3600);
  const m = Math.round((n % 3600) / 60);
  return m ? `${h}h ${m}m` : `${h}h`;
}
