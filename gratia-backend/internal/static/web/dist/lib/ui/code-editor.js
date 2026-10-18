(function (global) {
  'use strict';

  const MONACO_VERSION = '0.52.2';
  const MONACO_BASE = `https://cdn.jsdelivr.net/npm/monaco-editor@${MONACO_VERSION}/min`;
  let loaderPromise = null;
  /** @type {Map<string, { editor: import('monaco-editor').editor.IStandaloneCodeEditor, container: HTMLElement, resizeObserver?: ResizeObserver }>} */
  const instances = new Map();

  function loadMonaco() {
    if (global.monaco) return Promise.resolve(global.monaco);
    if (loaderPromise) return loaderPromise;
    loaderPromise = new Promise((resolve, reject) => {
      const script = document.createElement('script');
      script.src = `${MONACO_BASE}/vs/loader.js`;
      script.async = true;
      script.onload = () => {
        global.require.config({ paths: { vs: `${MONACO_BASE}/vs` } });
        global.require(['vs/editor/editor.main'], () => resolve(global.monaco), reject);
      };
      script.onerror = () => reject(new Error('Monaco loader failed'));
      document.head.appendChild(script);
    });
    return loaderPromise;
  }

  function readTheme() {
    return document.documentElement.dataset.theme === 'dark' ? 'vs-dark' : 'vs';
  }

  /**
   * @param {HTMLElement|string} containerEl
   * @param {{ id?: string, language?: string, value?: string, height?: string, readOnly?: boolean, fillParent?: boolean }} options
   */
  async function create(containerEl, options) {
    const container =
      typeof containerEl === 'string' ? document.getElementById(containerEl) : containerEl;
    if (!container) throw new Error('code editor container not found');
    const id = options.id || container.id || `gm-editor-${instances.size + 1}`;
    dispose(id);

    await loadMonaco();
    container.innerHTML = '';
    if (options.fillParent) {
      container.style.height = '100%';
      container.style.minHeight = '0';
    } else {
      container.style.height = options.height || '280px';
      container.style.minHeight = options.height || '280px';
    }
    container.style.border = '1px solid var(--border)';
    container.style.borderRadius = 'var(--radius-md)';
    container.style.overflow = 'hidden';

    const editor = global.monaco.editor.create(container, {
      value: options.value || '',
      language: options.language || 'python',
      theme: readTheme(),
      readOnly: Boolean(options.readOnly),
      automaticLayout: true,
      minimap: { enabled: false },
      scrollBeyondLastLine: false,
      fontSize: 13,
      lineNumbers: 'on',
      tabSize: 4,
      wordWrap: 'on',
    });

    let resizeObserver;
    if (typeof ResizeObserver !== 'undefined') {
      const target = options.fillParent && container.parentElement ? container.parentElement : container;
      resizeObserver = new ResizeObserver(() => {
        try {
          editor.layout();
        } catch (_e) { /* disposed */ }
      });
      resizeObserver.observe(target);
    }

    instances.set(id, { editor, container, resizeObserver });
    return { id, editor, getValue: () => editor.getValue(), setValue: (v) => editor.setValue(v || '') };
  }

  function get(id) {
    return instances.get(id)?.editor || null;
  }

  function getValue(id) {
    const ed = get(id);
    return ed ? ed.getValue() : '';
  }

  function setValue(id, value) {
    const ed = get(id);
    if (ed) ed.setValue(value || '');
  }

  function dispose(id) {
    const row = instances.get(id);
    if (!row) return;
    if (row.resizeObserver) {
      try { row.resizeObserver.disconnect(); } catch (_e) { /* ignore */ }
    }
    row.editor.dispose();
    row.container.innerHTML = '';
    instances.delete(id);
  }

  function disposeAll() {
    [...instances.keys()].forEach(dispose);
  }

  function syncTheme() {
    if (!global.monaco) return;
    global.monaco.editor.setTheme(readTheme());
  }

  document.addEventListener('DOMContentLoaded', () => {
    const obs = new MutationObserver(syncTheme);
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  });

  global.GMCodeEditor = { create, get, getValue, setValue, dispose, disposeAll, loadMonaco };
})(window);
