document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2Shell', () => ({
    theme: 'dark',
    project: 'GratiaMesh Dev',
    projectOpen: false,
    profileOpen: false,
    cmdOpen: false,
    cmdQuery: '',
    userName: '…',
    userRole: 'admin',
    userInitial: '?',
    menuOpen: '',
    menuCloseTimer: null,
    openMenu(id) {
      if (this.menuCloseTimer) { clearTimeout(this.menuCloseTimer); this.menuCloseTimer = null; }
      this.menuOpen = id;
    },
    scheduleCloseMenu() {
      if (this.menuCloseTimer) clearTimeout(this.menuCloseTimer);
      this.menuCloseTimer = setTimeout(() => { this.menuOpen = ''; this.menuCloseTimer = null; }, 400);
    },
    commands: [
      { section: 'Product', label: 'Overview', href: '/v2/product/overview' },
      { section: 'Product', label: 'Chat', href: '/app/' },
      { section: 'Product', label: 'My Documents', href: '/v2/product/my-documents' },
      { section: 'Discover', label: 'Overview', href: '/v2/discover/overview' },
      { section: 'Discover', label: 'Knowledge', href: '/v2/discover/knowledge' },
      { section: 'Discover', label: 'Datasources', href: '/v2/discover/datasources' },
      { section: 'Discover', label: 'Data Retrievers', href: '/v2/discover/data-retrievers' },
      { section: 'Build', label: 'Overview', href: '/v2/build/overview' },
      { section: 'Build', label: 'Models', href: '/v2/build/models' },
      { section: 'Build', label: 'Agents', href: '/v2/build/agents' },
      { section: 'Build', label: 'Data Agents', href: '/v2/build/data-agents' },
      { section: 'Build', label: 'Tools', href: '/v2/build/tools' },
      { section: 'Build', label: 'Sandboxes', href: '/v2/build/sandboxes' },
      { section: 'Build', label: 'Playground', href: '/v2/build/playground' },
      { section: 'Operate', label: 'Overview', href: '/v2/operate/overview' },
      { section: 'Operate', label: 'Jobs', href: '/v2/operate/jobs' },
      { section: 'Operate', label: 'Failed jobs', href: '/v2/operate/dlq' },
      { section: 'Operate', label: 'Webhooks', href: '/v2/operate/webhooks' },
      { section: 'Operate', label: 'Autoscaling', href: '/v2/operate/autoscaling' },
      { section: 'Operate', label: 'Metrics', href: '/v2/operate/metrics' },
      { section: 'Manage', label: 'Overview', href: '/v2/manage/overview' },
      { section: 'Manage', label: 'Users', href: '/v2/manage/users' },
      { section: 'Manage', label: 'Settings', href: '/v2/manage/settings' },
      { section: 'Manage', label: 'Import / Export', href: '/v2/manage/import-export' },
    ],

    initTheme() {
      const saved = localStorage.getItem('gratia-mesh-theme');
      this.theme = saved === 'light' ? 'light' : 'dark';
      document.documentElement.setAttribute('data-theme', this.theme);
    },

    // Al hacer hover o click en una sección del banner la abre; el cierre
    // lo gestionan el mouseleave de .g2-section y @click.outside del flyout.
    setActiveSection(id) {
      this.openMenu(id);
    },

    toggleTheme() {
      this.theme = this.theme === 'dark' ? 'light' : 'dark';
      localStorage.setItem('gratia-mesh-theme', this.theme);
      document.documentElement.setAttribute('data-theme', this.theme);
    },

    get i18nLocale() {
      return (window.i18nLocale || 'en');
    },
    toggleLocale() {
      if (window.toggleLocale) window.toggleLocale();
      else window.location.reload();
    },

    // Traduce section/label del command palette vía window.t (locale activo).
    i18nLabel(label) {
      const k = (window.i18nKeyMap || {})[label];
      return k ? window.t(k, label) : label;
    },

    get filteredCommands() {
      const q = this.cmdQuery.trim().toLowerCase();
      if (!q) return this.commands.map((c) => ({
        ...c,
        section: this.i18nLabel(c.section),
        label: this.i18nLabel(c.label),
      }));
      return this.commands
        .map((c) => ({ ...c, section: this.i18nLabel(c.section), label: this.i18nLabel(c.label) }))
        .filter((c) => `${c.section} ${c.label}`.toLowerCase().includes(q));
    },

    logout() {
      fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'include' }).finally(() => {
        window.location.href = '/v2/login';
      });
    },
  }));
});

// Load user info (name/initial) para el perfil.
document.addEventListener('alpine:initialized', () => {
  fetch('/api/v1/auth/me', { credentials: 'include' })
    .then((r) => (r.ok ? r.json() : { email: '…' }))
    .then((u) => {
      const el = document.querySelector('[x-data="g2Shell()"]');
      if (el && window.Alpine) {
        const name = u.name || u.email || 'user';
        window.Alpine.$data(el).userName = name;
        window.Alpine.$data(el).userRole = u.role || 'user';
        window.Alpine.$data(el).userInitial = name.slice(0, 1).toUpperCase();
      }
    })
    .catch(() => {});
});
