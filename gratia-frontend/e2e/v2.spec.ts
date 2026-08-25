import { test, expect } from '@playwright/test';

test.describe('Admin v2 (Foundry shell)', () => {
  test.describe('login', () => {
    test.use({ storageState: { cookies: [], origins: [] } });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/login');
    });

    test('loads the v2 login form', async ({ page }) => {
      await expect(page.getByTestId('v2-login-card')).toBeVisible();
      await expect(page.getByTestId('v2-login-email')).toBeVisible();
      await expect(page.getByTestId('v2-login-password')).toBeVisible();
      await expect(page.getByTestId('v2-login-submit')).toHaveText('Sign in');
      await expect(page.getByText('← Use the v1 admin')).toBeVisible();
    });

    test('rejects invalid credentials', async ({ page }) => {
      await page.getByTestId('v2-login-email').fill('nobody@gratia.mesh');
      await page.getByTestId('v2-login-password').fill('wrong-password');
      await page.getByTestId('v2-login-submit').click();

      const error = page.getByTestId('v2-login-error');
      await expect(error).toBeVisible();
      await expect(error).toContainText(/Invalid credentials/i);
    });

    test('redirects to /v2/ after successful login', async ({ page }) => {
      await page.getByTestId('v2-login-email').fill('root');
      await page.getByTestId('v2-login-password').fill('root');
      await page.getByTestId('v2-login-submit').click();

      await page.waitForURL('/v2/');
      await expect(page.getByTestId('v2-home-refresh')).toBeVisible();
    });
  });

  test.describe('shell and navigation', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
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
      // Home sigue siendo la sección activa en la portada y es un link.
      await expect(nav.getByRole('link', { name: 'Home' })).toHaveAttribute('class', /g2-banner__link--active/);
      // Discover/Build/Operate/Manage son botones que abren flyout.
      const manage = nav.getByRole('button', { name: 'Manage' });
      await expect(manage).toBeVisible();
      // Prefer hover: click + @click.outside on the flyout can close it in the same gesture.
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

    test('flyout Models navs to /v2/build/models and soon items go Home', async ({ page }) => {
      const nav = page.locator('nav[aria-label="Sections"]');
      await nav.getByRole('button', { name: 'Build' }).click();
      const flyout = page.locator('.g2-flyout');
      // Models es un ítem disponible; Agents ya no es "soon" (Data Agents sigue "soon").
      await expect(flyout.getByRole('menuitem', { name: 'Models', exact: true })).toBeVisible();
      await expect(flyout.getByRole('menuitem', { name: 'Agents', exact: true })).toBeVisible();
      await expect(flyout.getByRole('menuitem', { name: 'Data Agents soon', exact: true })).toHaveClass(/g2-flyout__item--soon/);
      // "soon" lleva a Home.
      await flyout.getByRole('menuitem', { name: 'Data Agents soon', exact: true }).click();
      await page.waitForURL('/v2/');
      await expect(page.getByTestId('v2-home-refresh')).toBeVisible();

      await nav.getByRole('button', { name: 'Build' }).click();
      await page.locator('.g2-flyout').getByRole('menuitem', { name: 'Agents', exact: true }).click();
      await page.waitForURL('/v2/build/agents/');
      await expect(page.getByTestId('v2-agents-new')).toBeVisible();
    });

    test('left rail navigates to Users and Settings', async ({ page }) => {
      // Users es la única sección Build/Manage con rail; entra directo para tenerlo.
      await page.goto('/v2/manage/users');
      // Settings también aparece en el footer v2; scope the grid next to scope it.
      await page.locator('.g2-rail').getByRole('link', { name: 'Settings' }).click();
      await page.waitForURL('/v2/manage/settings/');
      await expect(page.getByTestId('v2-settings-save')).toBeVisible();

      await page.getByRole('link', { name: 'Users', exact: true }).click();
      await page.waitForURL('/v2/manage/users/');
      await expect(page.getByTestId('v2-users-new')).toBeVisible();
    });

    test('build rail reflects final structure and soon items go Home', async ({ page }) => {
      await page.goto('/v2/build/models');
      const rail = page.locator('.g2-rail');
      await expect(rail.getByRole('link', { name: 'Models', exact: true })).toHaveClass(/g2-rail__item--active/);
      // Agents ya está disponible; Data Agents sigue "soon".
      await expect(rail.getByRole('link', { name: 'Agents', exact: true })).toBeVisible();
      await expect(rail.getByRole('link', { name: 'Data Agents soon', exact: true })).toHaveClass(/g2-rail__item--soon/);
      // Los ítems "soon" navegan a Home (no 404).
      await rail.getByRole('link', { name: 'Data Agents soon', exact: true }).click();
      await page.waitForURL('/v2/');
      await expect(page.getByTestId('v2-home-refresh')).toBeVisible();
    });

    test('command palette filters and navigates', async ({ page }) => {
      await page.getByTestId('v2-cmdk-open').click();
      await expect(page.getByTestId('v2-cmdk-input')).toBeVisible();

      await page.getByTestId('v2-cmdk-input').fill('user');
      await expect(page.getByText('Manage: Users', { exact: false })).toBeVisible();

      // Se cierra al navegar.
      await page.getByRole('link', { name: 'Manage: Users' }).click();
      await page.waitForURL('/v2/manage/users/');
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

      await page.waitForURL('/v2/login/');
      await expect(page.getByTestId('v2-login-card')).toBeVisible();
    });
  });

  test.describe('manage users (v2 CRUD)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/manage/users');
    });

    test('loads the users table', async ({ page }) => {
      await expect(page.getByTestId('v2-users-new')).toBeVisible();
      await expect(page.getByTestId('v2-users-table')).toBeVisible();
      await expect(page.locator('tbody tr').first()).toBeVisible();
    });

    test('filters by search and role', async ({ page }) => {
      const search = page.getByTestId('v2-users-search');
      await search.fill('root');
      await expect(page.locator('tbody tr')).toHaveCount(1);
      await expect(page.getByTestId('v2-users-table')).toContainText('root');

      await search.fill('no-such-email-xyz');
      await expect(page.getByText('No users match the current filters.')).toBeVisible();
    });

    test('creates a user and shows it in the table', async ({ page }) => {
      const email = `v2-user-${Date.now()}@gratia.mesh`;

      await page.getByTestId('v2-users-new').click();
      await page.getByTestId('v2-users-form-name').fill('V2 User');
      await page.getByTestId('v2-users-form-email').fill(email);
      await page.getByTestId('v2-users-form-password').fill('test-pass-123');
      await page.getByTestId('v2-form-role-admin').check();

      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/users') && r.request().method() === 'POST',
      );
      await page.getByRole('button', { name: 'Create' }).click();
      const createResp = await createPromise;
      // El 409 es aceptable si el email ya existe de una corrida pasada.
      expect(createResp.ok() || createResp.status() === 409).toBeTruthy();

      await expect(page.getByText(email)).toBeVisible();
    });

    test('regenerates an API key and shows it in the dialog', async ({ page }) => {
      const row = page.locator('tbody tr', { hasText: 'root' }).first();
      await row.getByTestId('v2-users-apikey').click();

      await expect(page.getByRole('dialog', { name: 'API key' })).toBeVisible();
      await expect(page.locator('.g2-code')).toContainText(/sl_/);
      const apiDialog = page.getByRole('dialog', { name: 'API key' });
      await apiDialog.locator('footer.g2-dialog__footer').getByRole('button', { name: 'Close' }).click();
      await expect(apiDialog).toBeHidden();
    });

    test('deletes a user via the confirm dialog', async ({ page }) => {
      const email = `v2-user-${Date.now()}@gratia.mesh`;
      await page.getByTestId('v2-users-new').click();
      await page.getByTestId('v2-users-form-name').fill('V2 To Delete');
      await page.getByTestId('v2-users-form-email').fill(email);
      await page.getByTestId('v2-users-form-password').fill('test-pass-123');
      await page.getByRole('button', { name: 'Create' }).click();
      await expect(page.getByText(email)).toBeVisible();

      const row = page.locator('tbody tr', { hasText: email });
      await row.getByTestId('v2-users-delete').click();
      const dialog = page.getByRole('alertdialog', { name: 'Delete user' });
      await expect(dialog).toBeVisible();
      await dialog.getByRole('button', { name: 'Delete' }).click();

      await expect(page.locator('tbody tr', { hasText: email })).toBeHidden({ timeout: 15000 });
    });
  });

  test.describe('manage settings (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/manage/settings');
    });

    test('loads settings and shows the save action disabled', async ({ page }) => {
      await expect(page.getByTestId('v2-settings-name')).toBeVisible();
      const save = page.getByTestId('v2-settings-save');
      await expect(save).toBeVisible();
      // Sin cambios: reiniciado el form con la carga, Save quedó disabled.
      await expect(save).toBeDisabled();
    });

    test('edit value flags unsaved changes and saves', async ({ page }) => {
      const name = page.getByTestId('v2-settings-name');
      const original = await name.inputValue();
      const next = original === 'GratiaMesh' ? 'GratiaMesh QA' : 'GratiaMesh';

      await name.fill(next);
      // Espera reacción reactiva de Alpine (x-model → dirty).
      await expect(page.getByTestId('v2-settings-unsaved')).toBeVisible({ timeout: 5000 });

      const savePromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
      );
      await page.getByTestId('v2-settings-save').click();
      const saveResp = await savePromise;
      expect(saveResp.ok()).toBeTruthy();

      await expect(page.getByTestId('v2-settings-unsaved')).toBeHidden();
      await expect(page.getByText('Saved', { exact: true })).toBeVisible();

      // Restaurar el valor original para no alterar el estado del entorno E2E.
      await name.fill(original);
      await page.getByTestId('v2-settings-save').click();
      await savePromise;
      await expect(page.getByTestId('v2-settings-unsaved')).toBeHidden();
    });

    test('navigation and scroll-spy highlight the active section', async ({ page }) => {
      const navItem = page
        .locator('.g2-settings__nav .g2-nav-item')
        .filter({ hasText: 'Extraction' });
      await navItem.click();

      await expect(navItem).toHaveClass(/g2-nav-item--active/);
      await expect(navItem).toBeInViewport();
    });
  });

  test.describe('build models (v2 single entity)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/build/models');
    });

    test('loads the models table', async ({ page }) => {
      await expect(page.getByTestId('v2-models-new')).toBeVisible();
      await expect(page.getByTestId('v2-models-table')).toBeVisible();
    });

    test('open modal lists providers from Bifrost or fallback', async ({ page }) => {
      await page.getByTestId('v2-models-new').click();
      await expect(page.getByRole('dialog', { name: 'Model form' })).toBeVisible();
      const provider = page.getByTestId('v2-models-form-provider');
      await expect(provider).toBeVisible();
      // Placeholder + al menos un provider (Bifrost o fallback estático).
      expect(await provider.locator('option').count()).toBeGreaterThan(1);
    });

    test('create form requires api key and posts to the LLM API', async ({ page }) => {
      test.setTimeout(60_000);
      const name = `v2-model-${Date.now()}`;
      await page.getByTestId('v2-models-new').click();
      await page.getByTestId('v2-models-form-name').fill(name);
      await page.getByTestId('v2-models-form-provider').selectOption({ index: 1 });
      await page.getByTestId('v2-models-form-model-name').fill('gpt-4o-test');

      // Sin API key, el front debe bloquear el envío.
      await page.getByTestId('v2-models-save').click();
      await expect(page.getByText('An API key is required to create a model.')).toBeVisible();

      // Assert the POST is issued; Bifrost sync may keep the response open for a long time.
      const createReq = page.waitForRequest(
        (r) => r.url().includes('/api/v1/llm') && r.method() === 'POST',
      );
      await page.getByTestId('v2-models-form-api-key').fill('sk-' + Date.now());
      await expect(page.getByTestId('v2-models-form-api-key')).not.toHaveValue('');
      await page.getByTestId('v2-models-save').click();
      expect(await createReq).toBeTruthy();
    });

    test('edit modal opens with pre-filled values', async ({ page }) => {
      const rows = page.locator('tbody tr');
      await expect(rows.first()).toBeVisible();
      const row = rows.first();
      const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
      await row.getByTestId('v2-models-edit').click();
      await expect(page.getByRole('dialog', { name: 'Model form' })).toBeVisible();
      await expect(page.getByTestId('v2-models-form-name')).toHaveValue(name);
    });
  });

  test.describe('operate jobs (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/operate/jobs');
    });

    test('loads the jobs list and summary KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-jobs-table')).toBeVisible();
      await expect(page.getByTestId('v2-jobs-kpi-all')).toBeVisible();
      await expect(page.getByTestId('v2-jobs-refresh')).toBeVisible();
    });

    test('opens the args detail panel with pretty JSON', async ({ page }) => {
      const row = page.locator('tbody tr').first();
      if (await row.count()) {
        await row.locator('[data-testid="v2-jobs-detail"]').click();
        await expect(page.locator('.g2-pre').first()).toBeVisible();
      }
    });
  });

  test.describe('operate DLQ (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test('loads the failed jobs view', async ({ page }) => {
      await page.goto('/v2/operate/dlq');
      await expect(page.getByTestId('v2-dlq-table')).toBeVisible();
    });
  });

  test.describe('operate metrics (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test('loads the metrics overview', async ({ page }) => {
      await page.goto('/v2/operate/metrics');
      await expect(page.getByTestId('v2-metrics-platform')).toBeVisible();
      await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
    });
  });

  test.describe('discover overview (v2)', () => {
    test.use({storageState: 'e2e/.auth/user.json'});

    test('loads the discover overview hub', async ({ page }) => {
      await page.goto('/v2/discover/overview');
      await expect(page.getByTestId('v2-discover-corpus')).toBeVisible();
      await expect(page.getByTestId('v2-discover-refresh')).toBeVisible();
    });

    test('navigates from the Discover flyout to the overview', async ({ page }) => {
      await page.goto('/v2/');
      const nav = page.locator('nav[aria-label="Sections"]');
      await nav.getByRole('button', { name: 'Discover' }).hover();
      const flyout = nav.locator('.g2-flyout').filter({ has: page.getByRole('menuitem', { name: 'Knowledge' }) });
      await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
      await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
      await page.waitForURL('/v2/discover/overview/');
      await expect(page.getByTestId('v2-discover-refresh')).toBeVisible();
    });
  });

  test.describe('discover knowledge (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/discover/knowledge');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the knowledge table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-knowledge-new')).toBeVisible();
      await expect(page.getByTestId('v2-knowledge-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-knowledge-search')).toBeVisible();
    });

    test('opens the new collection modal', async ({ page }) => {
      await page.getByTestId('v2-knowledge-new').click();
      await expect(page.getByTestId('v2-knowledge-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-knowledge-form-source')).toBeVisible();
    });

    test('creates a graph collection and cancels delete via sofiaConfirm', async ({ page }) => {
      const name = `e2e-kn-${Date.now()}`;
      await page.getByTestId('v2-knowledge-new').click();
      await page.getByTestId('v2-knowledge-form-name').fill(name);
      // graph skips embedding_llm (files filter misses extra.sofia.type embeddings in this env).
      await page.getByTestId('v2-knowledge-form-source').selectOption('graph');

      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-knowledge-form-save').click();
      const createResp = await createPromise;
      expect(createResp.ok()).toBeTruthy();
      // Create opens the detail overlay — delete from there (or close first).
      await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });
      await page.getByTestId('v2-knowledge-detail-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-cancel').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
      await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible();

      await page.getByTestId('v2-knowledge-detail-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      const delPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
      );
      await page.locator('#app-confirm-ok').click();
      const delResp = await delPromise;
      expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
      await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeHidden();
      await expect(page.getByTestId('v2-knowledge-name').filter({ hasText: name })).toHaveCount(0, { timeout: 15000 });
    });

    test('left rail navigate from overview to knowledge', async ({ page }) => {
      await page.goto('/v2/discover/overview');
      const rail = page.locator('.g2-rail');
      await rail.getByRole('link', { name: 'Knowledge', exact: true }).click();
      await page.waitForURL('/v2/discover/knowledge/');
      await expect(page.getByTestId('v2-knowledge-new')).toBeVisible();
    });
  });

  test.describe('discover datasources (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/discover/datasources');
    });

    test('loads the datasources table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-datasources-new')).toBeVisible();
      await expect(page.getByTestId('v2-datasources-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-datasources-search')).toBeVisible();
    });

    test('opens the new datasource modal', async ({ page }) => {
      await page.getByTestId('v2-datasources-new').click();
      await expect(page.getByTestId('v2-datasources-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-datasources-form-kind')).toBeVisible();
    });
  });

  test.describe('discover data retrievers (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/discover/data-retrievers');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the data retrievers table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-data-retrievers-new')).toBeVisible();
      await expect(page.getByTestId('v2-data-retrievers-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-data-retrievers-search')).toBeVisible();
    });

    test('opens the new retriever modal', async ({ page }) => {
      await page.getByTestId('v2-data-retrievers-new').click();
      await expect(page.getByTestId('v2-data-retrievers-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-data-retrievers-form-type')).toBeVisible();
    });

    test('locale toggle switches retrievers chrome to Spanish', async ({ page }) => {
      await expect(page.locator('h1.g2-page__title')).toContainText(/Data Retrievers|Buscadores de datos/i);
      await expect(page.getByTestId('v2-data-retrievers-new')).toContainText(/New retriever|Nuevo buscador/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
      await expect(page.locator('h1.g2-page__title')).toContainText(/Buscadores de datos/i);
      await expect(page.getByTestId('v2-data-retrievers-new')).toContainText(/Nuevo buscador/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
    });
  });

  test.describe('operate overview (v2)', () => {
    test.use({storageState: 'e2e/.auth/user.json'});

    test('loads the operate overview hub', async ({ page }) => {
      await page.goto('/v2/operate/overview');
      await expect(page.getByTestId('v2-operate-health')).toBeVisible();
      await expect(page.getByTestId('v2-operate-jobs')).toBeVisible();
      await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
    });

    test('navigates from the Operate flyout to the overview', async ({ page }) => {
      await page.goto('/v2/');
      await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Operate' }).click();
      const flyout = page.locator('.g2-flyout');
      await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
      await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
      await page.waitForURL('/v2/operate/overview/');
      await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
    });

    test('left rail navigate between operate hubs', async ({ page }) => {
      await page.goto('/v2/operate/overview');
      const rail = page.locator('.g2-rail');
      await rail.getByRole('link', { name: 'Metrics', exact: true }).click();
      await page.waitForURL('/v2/operate/metrics/');
      await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
    });
  });

  test.describe('build overview (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test('loads the build overview hub', async ({ page }) => {
      await page.goto('/v2/build/overview');
      await expect(page.getByTestId('v2-build-blocks')).toBeVisible();
      await expect(page.getByTestId('v2-build-refresh')).toBeVisible();
    });

    test('navigates from the Build flyout to the overview', async ({ page }) => {
      await page.goto('/v2/');
      await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Build' }).click();
      const flyout = page.locator('.g2-flyout');
      await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
      await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
      await page.waitForURL('/v2/build/overview/');
      await expect(page.getByTestId('v2-build-refresh')).toBeVisible();
    });

    test('left rail navigate from overview to models', async ({ page }) => {
      await page.goto('/v2/build/overview');
      const rail = page.locator('.g2-rail');
      await rail.getByRole('link', { name: 'Models', exact: true }).click();
      await page.waitForURL('/v2/build/models/');
      await expect(page.getByTestId('v2-models-new')).toBeVisible();
    });
  });

  test.describe('manage overview (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test('loads the manage overview hub', async ({ page }) => {
      await page.goto('/v2/manage/overview');
      await expect(page.getByTestId('v2-manage-access')).toBeVisible();
      await expect(page.getByTestId('v2-manage-refresh')).toBeVisible();
    });

    test('navigates from the Manage flyout to the overview', async ({ page }) => {
      await page.goto('/v2/');
      await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Manage' }).click();
      const flyout = page.locator('.g2-flyout');
      await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
      await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
      await page.waitForURL('/v2/manage/overview/');
      await expect(page.getByTestId('v2-manage-refresh')).toBeVisible();
    });
  });

  test.describe('build agents (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/build/agents');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the agents table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-agents-new')).toBeVisible();
      await expect(page.getByTestId('v2-agents-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-agents-table')).toBeVisible();
    });

    test('opens the create agent form', async ({ page }) => {
      await page.getByTestId('v2-agents-new').click();
      await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
      await expect(page.getByTestId('v2-agents-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-agents-form-llm')).toBeVisible();
    });

    test('edit modal opens with the agent name', async ({ page }) => {
      const rows = page.locator('tbody tr');
      await expect(rows.first()).toBeVisible();
      const row = rows.first();
      const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
      await row.getByTestId('v2-agents-edit').click();
      await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
      await expect(page.getByTestId('v2-agents-form-name')).toHaveValue(name);
    });

    test('creates an agent and deletes via alertdialog (cancel then confirm)', async ({ page }) => {
      const name = `e2e-ag-${Date.now()}`;
      await page.getByTestId('v2-agents-new').click();
      await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
      await page.getByTestId('v2-agents-form-name').fill(name);
      const llm = page.getByTestId('v2-agents-form-llm');
      const llmOpts = llm.locator('option:not([value=""])');
      await expect(llmOpts.first()).toBeAttached({ timeout: 15000 });
      const llmVal = await llmOpts.first().getAttribute('value');
      if (!llmVal) test.skip();
      await llm.selectOption(llmVal!);

      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-agents-save').click();
      const createResp = await createPromise;
      expect(createResp.ok()).toBeTruthy();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

      const row = page.locator('tbody tr', { hasText: name });
      await row.getByTestId('v2-agents-delete').click();
      const dialog = page.getByRole('alertdialog', { name: 'Delete agent' });
      await expect(dialog).toBeVisible();
      await dialog.getByRole('button', { name: 'Cancel' }).click();
      await expect(dialog).toBeHidden();
      await expect(row).toBeVisible();

      await row.getByTestId('v2-agents-delete').click();
      await expect(dialog).toBeVisible();
      const delPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/agents/') && r.request().method() === 'DELETE',
      );
      await dialog.getByRole('button', { name: 'Delete' }).click();
      const delResp = await delPromise;
      expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
    });

    test('locale toggle switches agents new button to Spanish', async ({ page }) => {
      await expect(page.getByTestId('v2-agents-new')).toContainText(/New agent/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
      await expect(page.getByTestId('v2-agents-new')).toContainText(/Nuevo agente/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
    });
  });

  test.describe('build tools (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/build/tools');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the tools table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-tools-new')).toBeVisible();
      await expect(page.getByTestId('v2-tools-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-tools-table')).toBeVisible();
    });

    test('opens the create tool form', async ({ page }) => {
      await page.getByTestId('v2-tools-new').click();
      await expect(page.getByRole('dialog', { name: 'Tool form' })).toBeVisible();
      await expect(page.getByTestId('v2-tools-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-tools-form-type')).toBeVisible();
      await page.getByTestId('v2-tools-form-type').selectOption('mcp');
      const server = page.getByTestId('v2-tools-form-mcp-server');
      await expect(server).toBeVisible();
      const optCount = await server.locator('option').count();
      if (optCount > 1) {
        await server.selectOption({ index: 1 });
        await expect(page.getByTestId('v2-tools-form-mcp-gate')).toBeVisible();
      }
    });

    test('creates an API tool and cancels delete via sofiaConfirm', async ({ page }) => {
      const name = `e2e-tool-${Date.now()}`;
      await page.getByTestId('v2-tools-new').click();
      await expect(page.getByRole('dialog', { name: 'Tool form' })).toBeVisible();
      await page.getByTestId('v2-tools-form-name').fill(name);
      await page.getByTestId('v2-tools-form-type').selectOption('api');
      await page.getByTestId('v2-tools-form-description').fill('e2e api tool');

      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/tools') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-tools-save').click();
      const createResp = await createPromise;
      expect(createResp.ok()).toBeTruthy();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

      const row = page.locator('tbody tr', { hasText: name });
      await row.getByTestId('v2-tools-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-cancel').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
      await expect(row).toBeVisible();

      await row.getByTestId('v2-tools-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      const delPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/tools/') && r.request().method() === 'DELETE',
      );
      await page.locator('#app-confirm-ok').click();
      const delResp = await delPromise;
      expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
    });
  });

  test.describe('build sandboxes (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/build/sandboxes');
      // Force EN without addInitScript (that would reset locale again on toggle→reload).
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the sandboxes table with KPIs', async ({ page }) => {
      await expect(page.getByTestId('v2-sandboxes-new')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-kpis')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-table')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/New sandbox/i);
    });

    test('opens the new sandbox form', async ({ page }) => {
      await page.getByTestId('v2-sandboxes-new').click();
      await expect(page.getByRole('dialog', { name: 'Sandbox form' })).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-form-name')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-form-egress')).toBeVisible();
      await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toHaveValue('standard');
      await expect(page.getByTestId('v2-sandboxes-form-egress')).toHaveValue('internal');
      await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toHaveAttribute(
        'title',
        /save a command or Publish/i,
      );
      await expect(page.getByTestId('v2-sandboxes-form-egress')).toHaveAttribute(
        'title',
        /NetworkPolicy|Deploy/i,
      );
    });

    test('creates a sandbox and cancels delete via sofiaConfirm', async ({ page }) => {
      const name = `e2e-sb-${Date.now()}`;
      await page.getByTestId('v2-sandboxes-new').click();
      const form = page.getByRole('dialog', { name: 'Sandbox form' });
      await expect(form).toBeVisible();
      await page.getByTestId('v2-sandboxes-form-name').fill(name);
      await page.getByTestId('v2-sandboxes-form-runtime').selectOption('python');
      await page.getByTestId('v2-sandboxes-form-script-policy').selectOption('standard');
      await page.getByTestId('v2-sandboxes-form-egress').selectOption('web');

      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/sandboxes') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-sandboxes-save').click();
      const createResp = await createPromise;
      expect(createResp.ok()).toBeTruthy();
      const createBody = createResp.request().postDataJSON() as {
        config?: { script_policy?: string; egress?: string };
      };
      expect(createBody.config?.script_policy).toBe('standard');
      expect(createBody.config?.egress).toBe('web');
      await expect(form).toBeHidden();
      // Refresh avoids racing an in-flight init() load() that can overwrite the post-create list.
      await page.getByTestId('v2-sandboxes-refresh').click();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

      const row = page.locator('tbody tr', { hasText: name });
      await row.getByTestId('v2-sandboxes-actions').click();
      await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-cancel').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
      await expect(row).toBeVisible();

      // Cleanup: confirm delete
      await row.getByTestId('v2-sandboxes-actions').click();
      await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      const delPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/sandboxes/') && r.request().method() === 'DELETE',
      );
      await page.locator('#app-confirm-ok').click();
      const delResp = await delPromise;
      expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
      await page.getByTestId('v2-sandboxes-refresh').click();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
    });

    test('validates command source against script_policy before save', async ({ page }) => {
      const name = `e2e-sb-val-${Date.now()}`;
      await page.getByTestId('v2-sandboxes-new').click();
      await expect(page.getByRole('dialog', { name: 'Sandbox form' })).toBeVisible();
      await page.getByTestId('v2-sandboxes-form-name').fill(name);
      await page.getByTestId('v2-sandboxes-form-runtime').selectOption('python');
      await page.getByTestId('v2-sandboxes-form-script-policy').selectOption('standard');
      const createPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/sandboxes') && r.request().method() === 'POST' && !r.url().includes('commands'),
      );
      await page.getByTestId('v2-sandboxes-save').click();
      expect((await createPromise).ok()).toBeTruthy();
      await page.getByTestId('v2-sandboxes-refresh').click();
      const row = page.locator('tbody tr', { hasText: name });
      await expect(row).toBeVisible({ timeout: 15000 });
      await row.getByTestId('v2-sandboxes-actions').click();
      await row.locator('.g2-menu__item', { hasText: /Manage commands/i }).click();
      await expect(page.getByRole('dialog', { name: /Sandbox commands/i })).toBeVisible();
      await page.getByTestId('v2-sandboxes-add-command').click();
      await expect(page.getByTestId('v2-sandboxes-cmd-validate')).toBeVisible();
      await expect
        .poll(async () =>
          page.evaluate(() => !!(window.GMCodeEditor && String(GMCodeEditor.getValue('v2-sb-source') || '').length > 0)),
        )
        .toBeTruthy();
      await page.evaluate(() => {
        window.GMCodeEditor.setValue(
          'v2-sb-source',
          'def execute(input):\n    import subprocess\n    return {}\n',
        );
      });
      await expect
        .poll(async () => page.evaluate(() => String(window.GMCodeEditor.getValue('v2-sb-source') || '')))
        .toContain('subprocess');
      const valPromise = page.waitForResponse(
        (r) => r.url().includes('/commands/validate') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-sandboxes-cmd-validate').click();
      expect((await valPromise).status()).toBe(400);
      await expect(page.getByTestId('v2-sandboxes-cmd-error')).toContainText(/subprocess/i);

      await page.getByRole('dialog', { name: 'Command form' }).getByRole('button', { name: /Cancel/i }).click();
      await page.getByRole('dialog', { name: /Sandbox commands/i }).locator('button', { hasText: /Close/i }).click();
      await row.getByTestId('v2-sandboxes-actions').click();
      await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
      await page.locator('#app-confirm-ok').click();
      await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
    });

    test('filters sandboxes by search', async ({ page }) => {
      await expect(page.getByTestId('v2-sandboxes-search')).toBeVisible();
      // load() stays busy while fetching per-sandbox commands; wait for the table first.
      await expect(page.getByTestId('v2-sandboxes-table')).toBeVisible({ timeout: 60_000 });
      await page.getByTestId('v2-sandboxes-search').fill('___no-such-sandbox___');
      await expect(page.locator('[data-testid="v2-sandboxes-table"] tbody tr')).toHaveCount(0);
      await expect(page.locator('p.g2-empty').filter({ hasText: /No sandboxes match/i })).toBeVisible();
      await page.getByTestId('v2-sandboxes-search').fill('');
    });

    test('locale toggle switches sandboxes chrome to Spanish', async ({ page }) => {
      await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/New sandbox/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
      await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/Nuevo sandbox/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
    });
  });

  test.describe('build playground (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/build/playground');
      const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
      if (loc === 'es') {
        await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
        await page.reload();
      }
    });

    test('loads the playground shell with target selector', async ({ page }) => {
      await expect(page.getByTestId('v2-playground-target')).toBeVisible();
      await expect(page.getByTestId('v2-playground-new')).toBeVisible();
      await expect(page.getByTestId('v2-playground-target')).toBeEnabled();
      await expect(page.getByTestId('v2-playground-new')).toContainText(/New conversation/i);
    });

    test('starts a conversation and cancels delete via sofiaConfirm', async ({ page }) => {
      const target = page.getByTestId('v2-playground-target');
      const options = target.locator('option:not([value=""])');
      await expect(options.first()).toBeAttached({ timeout: 15000 });
      const value = await options.first().getAttribute('value');
      if (!value) test.skip();
      await target.selectOption(value!);

      const startPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/playground/sessions') && r.request().method() === 'POST',
      );
      await page.getByTestId('v2-playground-new').click();
      const startResp = await startPromise;
      expect(startResp.ok()).toBeTruthy();

      const session = page.getByTestId('v2-playground-session').first();
      await expect(session).toBeVisible({ timeout: 15000 });
      await expect(page.getByTestId('v2-playground-input')).toBeVisible();
      await expect(page.getByTestId('v2-playground-send')).toBeVisible();

      await session.getByTestId('v2-playground-session-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-cancel').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
      await expect(session).toBeVisible();

      // Cleanup
      await session.getByTestId('v2-playground-session-delete').click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-ok').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    });

    test('locale toggle switches playground chrome to Spanish', async ({ page }) => {
      await expect(page.getByTestId('v2-playground-new')).toContainText(/New conversation/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
      await expect(page.getByTestId('v2-playground-new')).toContainText(/Nueva conversaci[oó]n/i);
      await page.getByTestId('v2-locale-toggle').click();
      await page.waitForLoadState('domcontentloaded');
      await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
    });
  });

  test.describe('footer (v2)', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test.beforeEach(async ({ page }) => {
      await page.goto('/v2/');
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
  });
});