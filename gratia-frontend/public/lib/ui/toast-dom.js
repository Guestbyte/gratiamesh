(function (root) {
  const icons = Object.freeze({ success: '✓', error: '✕', warning: '⚠', info: 'ℹ' });

  function createToast(doc, requestedType, message) {
    const type = Object.prototype.hasOwnProperty.call(icons, requestedType) ? requestedType : 'info';
    const toast = doc.createElement('div');
    toast.className = 'gm-toast gm-toast--' + type;

    const icon = doc.createElement('span');
    icon.className = 'gm-toast__icon';
    icon.textContent = icons[type];

    const content = doc.createElement('span');
    content.style.flex = '1';
    content.style.minWidth = '0';
    content.textContent = String(message);

    const close = doc.createElement('button');
    close.className = 'gm-toast__close';
    close.type = 'button';
    close.setAttribute('aria-label', 'Close notification');
    close.textContent = '×';
    close.addEventListener('click', () => toast.remove());

    const progress = doc.createElement('div');
    progress.className = 'gm-toast__progress';
    progress.style.width = '100%';

    toast.appendChild(icon);
    toast.appendChild(content);
    toast.appendChild(close);
    toast.appendChild(progress);
    return { toast, progress };
  }

  const api = Object.freeze({ createToast });
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GratiaToastDOM = api;
})(typeof window !== 'undefined' ? window : globalThis);
