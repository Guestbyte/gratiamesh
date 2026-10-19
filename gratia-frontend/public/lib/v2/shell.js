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
    authReady: false,
    permissions: [],
    roles: [],
    openMenu(id) {
      if (this.menuCloseTimer) { clearTimeout(this.menuCloseTimer); this.menuCloseTimer = null; }
      this.menuOpen = id;
    },
    scheduleCloseMenu() {
      if (this.menuCloseTimer) clearTimeout(this.menuCloseTimer);
      this.menuCloseTimer = setTimeout(() => { this.menuOpen = ''; this.menuCloseTimer = null; }, 400);
    },
    hasPerm(code) {
      if (!code) return true;
      if (Array.isArray(code)) return code.some((c) => this.permissions.includes(c));
      return this.permissions.includes(code);
    },
    /** Nav / command entries: perm = string | string[] (OR) | null (always if admin shell). */
    allCommands: [
      { section: 'Product', label: 'Overview', href: '/v2/product/overview', perm: null },
      { section: 'Product', label: 'Chat', href: '/app/', perm: null },
      { section: 'Product', label: 'My Documents', href: '/v2/product/my-documents', perm: null },
      { section: 'Discover', label: 'Overview', href: '/v2/discover/overview', perm: null },
      { section: 'Discover', label: 'Knowledge', href: '/v2/discover/knowledge', perm: 'knowledge.read' },
      { section: 'Discover', label: 'Memorias', href: '/v2/discover/memories', perm: 'knowledge.read' },
      { section: 'Discover', label: 'Datasources', href: '/v2/discover/datasources', perm: 'datasources.read' },
      { section: 'Discover', label: 'Data Retrievers', href: '/v2/discover/data-retrievers', perm: 'data_retrievers.read' },
      { section: 'Build', label: 'Overview', href: '/v2/build/overview', perm: null },
      { section: 'Build', label: 'Models', href: '/v2/build/models', perm: 'llms.read' },
      { section: 'Build', label: 'Agents', href: '/v2/build/agents', perm: 'agents.read' },
      { section: 'Build', label: 'Data Agents', href: '/v2/build/data-agents', perm: 'data_agents.read' },
      { section: 'Build', label: 'Tools', href: '/v2/build/tools', perm: 'tools.read' },
      { section: 'Build', label: 'Sandboxes', href: '/v2/build/sandboxes', perm: 'sandboxes.read' },
      { section: 'Build', label: 'Playground', href: '/v2/build/playground', perm: 'chat.execute' },
      { section: 'Operate', label: 'Overview', href: '/v2/operate/overview', perm: null },
      { section: 'Operate', label: 'Jobs', href: '/v2/operate/jobs', perm: 'jobs.read' },
      { section: 'Operate', label: 'Webhooks', href: '/v2/operate/webhooks', perm: 'webhooks.read' },
      { section: 'Operate', label: 'Autoscaling', href: '/v2/operate/autoscaling', perm: 'autoscaling.read' },
      { section: 'Operate', label: 'Metrics', href: '/v2/operate/metrics', perm: 'metrics.view' },
      { section: 'Manage', label: 'Overview', href: '/v2/manage/overview', perm: null },
      { section: 'Manage', label: 'Users', href: '/v2/manage/users', perm: 'users.read' },
      { section: 'Manage', label: 'Groups', href: '/v2/manage/groups', perm: ['users.read', 'users.manage', 'rbac.assign', 'rbac.manage'] },
      { section: 'Manage', label: 'Identity', href: '/v2/manage/identity', perm: 'settings.read' },
      { section: 'Manage', label: 'RBAC', href: '/v2/manage/rbac', perm: ['rbac.assign', 'rbac.manage'] },
      { section: 'Manage', label: 'Settings', href: '/v2/manage/settings', perm: 'settings.read' },
      { section: 'Manage', label: 'Import / Export', href: '/v2/manage/import-export', perm: 'import_export.manage' },
      { section: 'Operate', label: 'Eval datasets', href: '/v2/operate/eval-datasets', perm: 'eval.read' },
      { section: 'Operate', label: 'Eval suites', href: '/v2/operate/eval-suites', perm: 'eval.read' },
      { section: 'Operate', label: 'Eval runs', href: '/v2/operate/eval-runs', perm: 'eval.read' },
    ],

    get commands() {
      return this.allCommands.filter((c) => this.hasPerm(c.perm));
    },

    initTheme() {
      const saved = localStorage.getItem('gratia-mesh-theme');
      this.theme = saved === 'light' ? 'light' : 'dark';
      document.documentElement.setAttribute('data-theme', this.theme);
    },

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

    i18nLabel(label) {
      const k = (window.i18nKeyMap || {})[label];
      return k ? window.t(k, label) : label;
    },

    get filteredCommands() {
      const q = this.cmdQuery.trim().toLowerCase();
      const list = this.commands.map((c) => ({
        ...c,
        section: this.i18nLabel(c.section),
        label: this.i18nLabel(c.label),
      }));
      if (!q) return list;
      return list.filter((c) => `${c.section} ${c.label}`.toLowerCase().includes(q));
    },

    logout() {
      fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'include' }).finally(() => {
        window.location.href = '/v2/login';
      });
    },
  }));
});

/** Path prefix → required permission for deep-link empty state (matrix §5). */
window.gmPagePermission = function gmPagePermission(pathname) {
  const p = (pathname || '').replace(/\/$/, '') || '/';
  const rules = [
    ['/v2/discover/knowledge', 'knowledge.read'],
    ['/v2/discover/datasources', 'datasources.read'],
    ['/v2/discover/data-retrievers', 'data_retrievers.read'],
    ['/v2/build/models', 'llms.read'],
    ['/v2/build/agents', 'agents.read'],
    ['/v2/build/data-agents', 'data_agents.read'],
    ['/v2/build/tools', 'tools.read'],
    ['/v2/build/sandboxes', 'sandboxes.read'],
    ['/v2/build/playground', 'chat.execute'],
    ['/v2/operate/jobs', 'jobs.read'],
    ['/v2/operate/webhooks', 'webhooks.read'],
    ['/v2/operate/autoscaling', 'autoscaling.read'],
    ['/v2/operate/metrics', 'metrics.view'],
    ['/v2/manage/users', 'users.read'],
    ['/v2/manage/groups', ['users.read', 'users.manage', 'rbac.assign', 'rbac.manage']],
    ['/v2/manage/rbac', ['rbac.assign', 'rbac.manage']],
    ['/v2/manage/settings', 'settings.read'],
    ['/v2/manage/import-export', 'import_export.manage'],
    ['/v2/operate/eval-datasets', 'eval.read'],
    ['/v2/operate/eval-suites', 'eval.read'],
    ['/v2/operate/eval-runs', 'eval.read'],
  ];
  for (const [prefix, perm] of rules) {
    if (p === prefix || p.startsWith(prefix + '/')) return perm;
  }
  return null;
};

window.gmHasPerm = function gmHasPerm(permissions, code) {
  if (!code) return true;
  const list = permissions || [];
  if (Array.isArray(code)) return code.some((c) => list.includes(c));
  return list.includes(code);
};

/** Resolve /auth/me permissions once (shared with page components). */
window.gmEnsurePermissions = async function gmEnsurePermissions() {
  if (Array.isArray(window.__gmPermissions)) return window.__gmPermissions;
  try {
    const me = await fetch('/api/v1/auth/me', { credentials: 'include' }).then((r) => (r.ok ? r.json() : null));
    window.__gmPermissions = (me && Array.isArray(me.permissions)) ? me.permissions : [];
  } catch (_e) {
    window.__gmPermissions = [];
  }
  return window.__gmPermissions;
};

/** Tooltip / title for locked controls (matrix grill C). */
window.gmRequiresTitle = function gmRequiresTitle(code) {
  if (Array.isArray(code)) return 'Requires `' + code.join('` or `') + '`';
  return 'Requires `' + code + '`';
};

function gmApplyRailPermissions(permissions) {
  document.querySelectorAll('[data-gm-perm]').forEach((el) => {
    const raw = el.getAttribute('data-gm-perm');
    if (!raw) return;
    let need;
    try {
      need = JSON.parse(raw);
    } catch (_) {
      need = raw;
    }
    el.hidden = !window.gmHasPerm(permissions, need);
  });
  document.querySelectorAll('[data-gm-section]').forEach((el) => {
    const links = el.querySelectorAll('a.g2-flyout__item, a.g2-rail__item');
    if (!links.length) return;
    const anyVisible = Array.from(links).some((n) => !n.hidden);
    el.hidden = !anyVisible;
  });
}

function gmShowMissingPerm(code) {
  const main = document.querySelector('main.g2-main') || document.querySelector('.g2-main');
  if (!main || main.querySelector('[data-gm-missing-perm]')) return;
  const label = Array.isArray(code) ? code.join('` or `') : code;
  const box = document.createElement('div');
  box.setAttribute('data-gm-missing-perm', '1');
  box.className = 'g2-empty g2-empty--perm';
  box.innerHTML =
    '<div class="g2-empty--perm__icon" aria-hidden="true">🔒</div>' +
    '<h2>You don’t have access to this page</h2>' +
    '<p>Missing permission: <code>' +
    String(label).replace(/</g, '') +
    '</code></p>' +
    '<p class="g2-empty--perm__hint">Ask an admin to grant this permission via <a href="/v2/manage/users">Users</a> or <a href="/v2/manage/groups">Groups</a>.</p>' +
    '<p><a class="g2-btn" href="/v2/">Back to Home</a></p>';
  main.prepend(box);
  Array.from(main.children).forEach((ch) => {
    if (ch !== box) ch.hidden = true;
  });
}

// Load user info + permissions; gate /v2 on ui.admin_access.
document.addEventListener('alpine:initialized', () => {
  fetch('/api/v1/auth/me', { credentials: 'include' })
    .then((r) => (r.ok ? r.json() : null))
    .then((u) => {
      if (!u) return;
      const perms = Array.isArray(u.permissions) ? u.permissions : [];
      window.__gmPermissions = perms;
      window.__gmRoles = Array.isArray(u.roles) ? u.roles : [];

      const el = document.querySelector('[x-data="g2Shell()"]');
      if (el && window.Alpine) {
        const data = window.Alpine.$data(el);
        const name = u.name || u.email || 'user';
        data.userName = name;
        data.userRole = u.role || 'user';
        data.userInitial = name.slice(0, 1).toUpperCase();
        data.permissions = perms;
        data.roles = window.__gmRoles;
        data.authReady = true;
      }

      gmApplyRailPermissions(perms);

      const need = window.gmPagePermission(window.location.pathname);
      if (need && !window.gmHasPerm(perms, need)) {
        gmShowMissingPerm(need);
      }

      document.documentElement.classList.add('g2-auth-ready');
    })
    .catch(() => {});
});
