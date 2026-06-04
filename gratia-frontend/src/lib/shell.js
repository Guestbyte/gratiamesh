function toggleTheme() {
  const html = document.documentElement;
  const current = html.getAttribute('data-theme') || 'dark';
  const next = current === 'dark' ? 'light' : 'dark';
  html.setAttribute('data-theme', next);
  localStorage.setItem('gratia-mesh-theme', next);
  const moon = document.getElementById('theme-icon-moon');
  const sun = document.getElementById('theme-icon-sun');
  if (moon && sun) {
    moon.style.display = next === 'dark' ? '' : 'none';
    sun.style.display = next === 'light' ? '' : 'none';
  }
}

(function initTheme() {
  const saved = localStorage.getItem('gratia-mesh-theme');
  if (saved) {
    document.documentElement.setAttribute('data-theme', saved);
    const moon = document.getElementById('theme-icon-moon');
    const sun = document.getElementById('theme-icon-sun');
    if (moon && sun) {
      moon.style.display = saved === 'dark' ? '' : 'none';
      sun.style.display = saved === 'light' ? '' : 'none';
    }
  }
})();

function openOverlayModal(id) {
  const el = document.getElementById(id);
  if (el) el.classList.add('gm-overlay-modal--open');
}

function closeOverlayModal(id) {
  const el = document.getElementById(id);
  if (el) el.classList.remove('gm-overlay-modal--open');
}

/** Closes knowledge/create overlay modals so native <dialog> confirms stay visible. */
function closeAllOverlayModals() {
  document.querySelectorAll('.gm-overlay-modal--open').forEach((el) => {
    el.classList.remove('gm-overlay-modal--open');
  });
}

function toggleSidebar() {
  const sidebar = document.getElementById('sidebar');
  const overlay = document.getElementById('overlay');
  sidebar?.classList.toggle('gm-sidebar--open');
  overlay?.classList.toggle('gm-overlay--visible');
}

async function logout() {
  await fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'include' });
  window.location.href = '/login';
}

function initUserMenu() {
  const trigger = document.getElementById('user-menu-trigger');
  const dropdown = document.getElementById('user-menu-dropdown');
  if (!trigger || !dropdown) return;

  function closeMenu() {
    dropdown.classList.remove('gm-user-menu__dropdown--open');
    dropdown.hidden = true;
    trigger.setAttribute('aria-expanded', 'false');
  }

  function openMenu() {
    dropdown.hidden = false;
    dropdown.classList.add('gm-user-menu__dropdown--open');
    trigger.setAttribute('aria-expanded', 'true');
  }

  trigger.addEventListener('click', (e) => {
    e.stopPropagation();
    if (dropdown.classList.contains('gm-user-menu__dropdown--open')) {
      closeMenu();
    } else {
      openMenu();
    }
  });

  document.addEventListener('click', (e) => {
    if (!e.target.closest('#user-menu')) closeMenu();
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeMenu();
  });
}

async function loadUser() {
  try {
    const res = await fetch('/api/v1/auth/me', { credentials: 'include' });
    if (res.ok) {
      const data = await res.json();
      const name = data.name || data.email || 'User';
      const email = data.email || '';
      const initial = name.charAt(0).toUpperCase();
      const nameEl = document.getElementById('user-name');
      const avatarEl = document.getElementById('user-avatar');
      const menuName = document.getElementById('user-menu-name');
      const menuEmail = document.getElementById('user-menu-email');
      const menuAvatar = document.getElementById('user-menu-avatar');
      if (nameEl) nameEl.textContent = name;
      if (avatarEl) avatarEl.textContent = initial;
      if (menuName) menuName.textContent = name;
      if (menuEmail) menuEmail.textContent = email || name;
      if (menuAvatar) menuAvatar.textContent = initial;
    }
  } catch (_e) {
    /* ignore */
  }
}

async function updateJobsBadge() {
  try {
    const res = await fetch('/api/v1/admin/background-jobs/summary', { credentials: 'include' });
    if (!res.ok) return;
    const data = await res.json();
    const badge = document.getElementById('jobs-badge');
    if (!badge) return;
    const count = data.failed || 0;
    if (count > 0) {
      badge.textContent = count > 99 ? '99+' : String(count);
      badge.style.display = 'inline';
    } else {
      badge.style.display = 'none';
    }
  } catch (_e) {
    /* ignore */
  }
}

function applyI18n() {
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    const key = el.getAttribute('data-i18n');
    const val = window.t(key);
    if (val !== key) el.textContent = val;
  });
}

function initSidebarSections() {
  const sections = document.querySelectorAll('.gm-sidebar__section--collapsible[data-section]');
  sections.forEach((el) => {
    try {
      localStorage.removeItem(`gratia-mesh-sidebar-${el.dataset.section}`);
    } catch (_e) {
      /* ignore */
    }
    const key = `gratia-mesh-sidebar-v2-${el.dataset.section}`;
    const stored = localStorage.getItem(key);
    if (stored === 'closed') el.removeAttribute('open');
    else if (stored === 'open') el.setAttribute('open', '');
    el.addEventListener('toggle', () => {
      try {
        localStorage.setItem(key, el.open ? 'open' : 'closed');
      } catch (_e) {
        /* ignore */
      }
    });
  });
}

initSidebarSections();
initUserMenu();
loadUser();
updateJobsBadge();
setInterval(updateJobsBadge, 30000);
applyI18n();
