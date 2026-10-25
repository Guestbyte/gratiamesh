(function (root) {
  const controlChars = /[\u0000-\u001f\u007f]/;
  const schemePrefix = /^([a-z][a-z0-9+.-]*):/i;

  function decodeForSchemeCheck(value) {
    let decoded = String(value || '');
    for (let i = 0; i < 3; i++) {
      let next = decoded
        .replace(/&amp;/gi, '&')
        .replace(/&colon;?/gi, ':')
        .replace(/&#(x[0-9a-f]{1,6}|[0-9]{1,7});?/gi, (_match, code) => {
          const hex = code[0].toLowerCase() === 'x';
          const point = Number.parseInt(hex ? code.slice(1) : code, hex ? 16 : 10);
          return point > 0 && point <= 0x10ffff ? String.fromCodePoint(point) : '';
        });
      try {
        next = decodeURIComponent(next);
      } catch (_err) {
        // A malformed percent escape is not decoded; the URL parser will treat it as data.
      }
      if (next === decoded) break;
      decoded = next;
    }
    return decoded;
  }

  function isSafeMarkdownHref(value) {
    const decoded = decodeForSchemeCheck(value);
    if (controlChars.test(decoded)) return false;
    const candidate = decoded.replace(/ +/g, '');
    if (!candidate || candidate.includes('\\') || candidate.startsWith('//')) return false;

    const match = schemePrefix.exec(candidate);
    if (!match) return true; // Relative path or fragment; same-origin when not protocol-relative.
    const scheme = match[1].toLowerCase();
    return scheme === 'http' || scheme === 'https' || scheme === 'mailto';
  }

  const api = Object.freeze({ isSafeMarkdownHref });
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GratiaMarkdownSafety = api;
})(typeof window !== 'undefined' ? window : globalThis);
