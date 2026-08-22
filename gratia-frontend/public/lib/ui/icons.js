(function (global) {
  'use strict';

  function svgIcon(paths, size) {
    const list = Array.isArray(paths) ? paths : [paths];
    const n = size || 16;
    const body = list.map((d) => `<path d="${d}"></path>`).join('');
    return `<svg xmlns="http://www.w3.org/2000/svg" width="${n}" height="${n}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
  }

  const ICONS = {
    edit: [
      'M12 20h9',
      'M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z',
    ],
    delete: [
      'M3 6h18',
      'M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6',
      'M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2',
      'M10 11v6M14 11v6',
    ],
    eye: [
      'M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z',
      'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
    ],
    deploy: [
      'M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09z',
      'M12 15l-3-3a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.35 22.35 0 0 1-4 2z',
    ],
    stop: ['M6 6h12v12H6z'],
    restart: [
      'M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8',
      'M21 3v5h-5',
      'M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16',
      'M8 16H3v5',
    ],
    logs: ['M4 17l6-6-6-6M12 19h8'],
    publish: ['M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4', 'M17 8l-5-5-5 5', 'M12 3v12'],
    test: ['M9 18l6-6-6-6'],
    tool: [
      'M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76Z',
    ],
    commands: ['M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01'],
    plus: ['M12 5v14M5 12h14'],
  };

  function iconBtn(title, iconKey, className, dataAttr, value) {
    const esc = (s) => {
      if (!s) return '';
      const d = document.createElement('div');
      d.textContent = s;
      return d.innerHTML;
    };
    const icon = ICONS[iconKey] ? svgIcon(ICONS[iconKey]) : '';
    const attr = dataAttr ? ` ${dataAttr}="${esc(value)}"` : '';
    return `<button type="button" class="${className} llm-row-icon-btn" title="${esc(title)}" aria-label="${esc(title)}"${attr}>${icon}</button>`;
  }

  global.GMIcons = { svgIcon, ICONS, iconBtn };
})(window);
