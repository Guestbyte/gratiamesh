import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 shell and navigation', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/');
    await ensureLocaleEn(page);
  });

  test('home banner has no Alpine ReferenceErrors', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));
    await page.goto('/admin/');
    await expect(page.getByTestId('v2-home-health')).toBeVisible();
    await expect(page.getByTestId('v2-brand-home')).toBeVisible();
    await expect(page.locator('.g2-project')).toHaveCount(0);
    await expect(page.getByTestId('v2-cmdk-open')).toBeVisible();
    await expect(page.getByTestId('v2-footer-github')).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('data-theme', /light|dark/);
    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('home loads platform stats and health', async ({ page }) => {
    await expect(page.getByTestId('v2-home-health')).toBeVisible();
    await expect(page.getByTestId('v2-home-quick')).toBeVisible();
    // El healthcheck viene de /api/v1/dashboard/health con la cookie compartida.
    await expect(page.getByText('Overall', { exact: true })).toBeVisible();
  });

  test('locale toggle switches home chrome to Spanish', async ({ page }) => {
    await expect(page.locator('h1.g2-page__title')).toContainText(/Home|Inicio/i);
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
    await expect(page.locator('h1.g2-page__title')).toContainText(/Inicio/i);
    const nav = page.locator('nav[aria-label="Sections"]');
    await expect(nav.getByRole('button', { name: /Descubrir/i })).toBeVisible();
    await expect(page.getByTestId('v2-home-quick').locator('.g2-quick__title').first()).toBeVisible();
    // Restore EN for subsequent specs in this file.
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
  });

  test('banner sections open flyouts with their submenu items', async ({ page }) => {
    const nav = page.locator('nav[aria-label="Sections"]');
    // Brand mark is Home; no separate Home tab in the sections nav.
    await expect(nav.getByRole('link', { name: 'Home' })).toHaveCount(0);
    await expect(page.getByTestId('v2-brand-home')).toHaveAttribute('href', '/admin/');
    // Discover/Build/Operate/Manage son botones que abren flyout.
    const manage = nav.getByRole('button', { name: 'Manage' });
    await expect(manage).toBeVisible();
    // Prefer hover: click navigates to overview; flyout opens on hover.
    await manage.hover();
    // El botón de sección con flyout muestra la flecha/caret indicativa de menú.
    await expect(manage.locator('svg.g2-banner__caret')).toBeVisible();
    // Manage: Overview + Users + Settings (LLM Providers ya no existe por separado).
    const flyout = nav.locator('.g2-flyout', { hasText: 'Settings' });
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Users', exact: true })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Settings' })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: /LLM Providers/ })).toHaveCount(0);
    // Se cierra al salir (mouseleave del .g2-section) y vuelve a abrir con hover (no solo click).
    await page.mouse.move(0, 0);
    await expect(flyout).toBeHidden();
    await nav.getByRole('button', { name: 'Build' }).hover();
    await expect(nav.locator('.g2-flyout', { hasText: 'Models' }).getByRole('menuitem', { name: 'Models', exact: true })).toBeVisible();
    // Docs se movió al footer (ya no está en el banner).
    await expect(nav.getByRole('link', { name: 'Docs' })).toHaveCount(0);
    await expect(page.getByTestId('v2-footer').getByRole('link', { name: 'API Docs' })).toBeVisible();
    // Home no tiene left pane (firma Foundry); el submenú viene del banner.
    await expect(page.locator('.g2-rail')).toHaveCount(0);
  });

  test('left rail collapses and expands', async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    const rail = page.locator('.g2-rail');
    await expect(rail).toBeVisible();
    await expect(rail).not.toHaveClass(/g2-rail--collapsed/);
    await page.getByTestId('v2-rail-collapse').click();
    await expect(rail).toHaveClass(/g2-rail--collapsed/);
    await page.getByTestId('v2-rail-collapse').click();
    await expect(rail).not.toHaveClass(/g2-rail--collapsed/);
  });

  test('flyout Models navs to /admin/build/models and Data Agents is available', async ({ page }) => {
    const nav = page.locator('nav[aria-label="Sections"]');
    await nav.getByRole('button', { name: 'Build' }).hover();
    const flyout = nav.locator('.g2-flyout', { hasText: 'Models' });
    await expect(flyout.getByRole('menuitem', { name: 'Models', exact: true })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Agents', exact: true })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Data Agents', exact: true })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: /Data Agents soon/i })).toHaveCount(0);

    await flyout.getByRole('menuitem', { name: 'Data Agents', exact: true }).click();
    await page.waitForURL('/admin/build/data-agents/');
    await expect(page.getByTestId('v2-data-agents-new')).toBeVisible();

    await nav.getByRole('button', { name: 'Build' }).hover();
    await nav.locator('.g2-flyout', { hasText: 'Agents' }).getByRole('menuitem', { name: 'Agents', exact: true }).click();
    await page.waitForURL('/admin/build/agents/');
    await expect(page.getByTestId('v2-agents-new')).toBeVisible();
  });

  test('left rail navigates to Users and Settings', async ({ page }) => {
    // Users es la única sección Build/Manage con rail; entra directo para tenerlo.
    await page.goto('/admin/manage/users');
    // Settings también aparece en el footer v2; scope the grid next to scope it.
    await page.locator('.g2-rail').getByRole('link', { name: 'Settings' }).click();
    await page.waitForURL('/admin/manage/settings/');
    await expect(page.getByTestId('v2-settings-save')).toBeVisible();

    await page.getByRole('link', { name: 'Users', exact: true }).click();
    await page.waitForURL('/admin/manage/users/');
    await expect(page.getByTestId('v2-users-new')).toBeVisible();
  });

  test('build rail includes Data Agents and navigates to the page', async ({ page }) => {
    await page.goto('/admin/build/models');
    const rail = page.locator('.g2-rail');
    await expect(rail.getByRole('link', { name: 'Models', exact: true })).toHaveClass(/g2-rail__item--active/);
    await expect(rail.getByRole('link', { name: 'Agents', exact: true })).toBeVisible();
    await expect(rail.getByRole('link', { name: 'Data Agents', exact: true })).toBeVisible();
    await expect(rail.getByRole('link', { name: /Data Agents soon/i })).toHaveCount(0);
    await rail.getByRole('link', { name: 'Data Agents', exact: true }).click();
    await page.waitForURL('/admin/build/data-agents/');
    await expect(page.getByTestId('v2-data-agents-new')).toBeVisible();
  });

  test('command palette filters and navigates', async ({ page }) => {
    await page.getByTestId('v2-cmdk-open').click();
    await expect(page.getByTestId('v2-cmdk-input')).toBeVisible();

    await page.getByTestId('v2-cmdk-input').fill('user');
    await expect(page.getByText('Manage: Users', { exact: false })).toBeVisible();

    // Se cierra al navegar.
    await page.getByRole('link', { name: 'Manage: Users' }).click();
    await page.waitForURL('/admin/manage/users/');
    await expect(page.getByTestId('v2-users-new')).toBeVisible();
  });

  test('theme toggle switches between dark and light', async ({ page }) => {
    const html = page.locator('html');
    const initial = (await html.getAttribute('data-theme')) ?? 'dark';

    await page.getByTestId('v2-theme-toggle').click();
    await expect(html).toHaveAttribute('data-theme', initial === 'dark' ? 'light' : 'dark');
  });

  test('logout returns to the v2 login', async ({ page }) => {
    await page.click('.g2-profile__menu');
    await page.getByRole('button', { name: 'Log out' }).click();

    await page.waitForURL('/admin/login/');
    await expect(page.getByTestId('v2-login-card')).toBeVisible();
  });
});

test.describe('v2 footer', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/');
  });

  test('renders brand, version badge and status pill', async ({ page }) => {
    const footer = page.getByTestId('v2-footer');
    await expect(footer).toBeVisible();
    await expect(footer.getByText('GratiaMesh')).toBeVisible();
    await expect(footer.getByText('v2', { exact: true })).toBeVisible();
    await expect(page.getByTestId('v2-footer-health')).toBeVisible();
    // El status pill debe reflejar salud: operativo, degradado o desconocido.
    await expect(page.getByTestId('v2-footer-health')).toContainText(/All systems operational|System degraded|System status/);
  });

  test('opens the health panel with metrics', async ({ page }) => {
    await page.getByTestId('v2-footer-health').click();
    const panel = page.getByTestId('v2-footer-panel');
    await expect(panel).toBeVisible();
    await expect(panel.getByText('Usage (last 5m)')).toBeVisible();
    await expect(panel.getByText('Requests', { exact: true })).toBeVisible();
    await expect(panel.getByText('Tokens', { exact: true })).toBeVisible();
    await expect(panel.getByText('Active chats')).toBeVisible();
    // La health pill refleja el estado (operativo/degradado/desconocido).
    await expect(page.getByTestId('v2-footer-health')).toContainText(/All systems operational|System degraded|System status/);
  });

  test('footer links reachable sections', async ({ page }) => {
    const footer = page.getByTestId('v2-footer');
    await expect(footer.getByRole('link', { name: 'Metrics' })).toBeVisible();
    await expect(footer.getByRole('link', { name: 'Jobs' })).toBeVisible();
    await expect(footer.getByRole('link', { name: 'OpenAPI' })).toBeVisible();
  });
  test('narrow viewport uses menu control without horizontal page scroll', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-mobile-nav')).toBeVisible();
    await expect(page.locator('nav[aria-label="Sections"]')).toBeHidden();
    await expect(page.locator('.g2-rail')).toBeVisible();
    const hasOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    );
    expect(hasOverflow).toBe(false);
    await page.getByTestId('v2-mobile-nav').click();
    await expect(page.getByTestId('v2-cmdk-open')).toBeVisible();
    await expect(page.locator('.g2-cmdk__input')).toBeVisible();
  });

  test('manage settings form stacks on narrow viewport', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/admin/manage/settings');
    await ensureLocaleEn(page);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    );
    expect(overflow).toBe(false);
    await expect(page.locator('.g2-page__title, h1').first()).toBeVisible();
  });
});
