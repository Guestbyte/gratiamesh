/**
 * Client-side list search/filter helpers for admin tables (inline scripts).
 */
window.GMListFilters = {
  wire({ searchId, filterIds = [], onFilter }) {
    const run = typeof onFilter === 'function' ? onFilter : () => {};
    if (searchId) {
      const search = document.getElementById(searchId);
      if (search) search.addEventListener('input', run);
    }
    filterIds.forEach((id) => {
      const el = document.getElementById(id);
      if (el) el.addEventListener('change', run);
    });
  },

  readSearch(searchId) {
    const el = searchId && document.getElementById(searchId);
    return el && el.value ? el.value.trim().toLowerCase() : '';
  },

  readSelect(selectId) {
    const el = selectId && document.getElementById(selectId);
    return el ? el.value : '';
  },

  matchesFields(item, query, fields) {
    if (!query) return true;
    return fields.some((key) =>
      String(item[key] ?? '')
        .toLowerCase()
        .includes(query)
    );
  },
};
