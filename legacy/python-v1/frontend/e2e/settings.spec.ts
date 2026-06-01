import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { test, expect, type Page } from "@playwright/test";

const __dirname = dirname(fileURLToPath(import.meta.url));
const AUTH_STATE = join(__dirname, "../playwright/.auth/user.json");

/** Elimina por API un usuario creado por este spec (también si el test falló antes del Delete en UI). */
async function deleteUserByUsernameIfExists(page: Page, username: string): Promise<void> {
  const listRes = await page.request.get("/api/v1/users");
  if (!listRes.ok()) return;
  const users = (await listRes.json()) as Array<{ id: number; username: string }>;
  const u = users.find((x) => x.username === username);
  if (!u) return;
  await page.request.delete(`/api/v1/users/${u.id}`);
}

async function openSettingsUsersSection(page: Page) {
  for (let attempt = 0; attempt < 5; attempt++) {
    if (attempt > 0) {
      await page.waitForTimeout(1500 * attempt);
    }
    await page.goto("/settings");
    await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();

    await page.locator("#settings-users-accordion summary").click();
    await expect(page.locator("#settings-users-loading")).toBeHidden({ timeout: 30_000 });

    const errBox = page.locator("#settings-users-error");
    if (await errBox.isVisible()) {
      const msg = (await errBox.textContent())?.trim() ?? "";
      if (attempt < 4) continue;
      throw new Error(`Users section failed to load: ${msg || "(empty)"}`);
    }

    try {
      await expect(page.locator("#settings-users-table-wrap")).toBeVisible({ timeout: 30_000 });
      return;
    } catch (e) {
      if (attempt < 4) continue;
      throw e;
    }
  }

  throw new Error("openSettingsUsersSection: exhausted retries");
}

test.describe("Settings", () => {
  test.beforeAll(async ({ browser }) => {
    const context = await browser.newContext({ storageState: AUTH_STATE });
    const page = await context.newPage();
    await page.goto("/settings");
    const listRes = await page.request.get("/api/v1/users");
    if (listRes.ok()) {
      const users = (await listRes.json()) as Array<{ id: number; username: string }>;
      for (const u of users) {
        if (u.username.startsWith("e2e-set-")) {
          await page.request.delete(`/api/v1/users/${u.id}`);
        }
      }
    }
    await context.close();
  });

  test("loads Users and Application sections", async ({ page }) => {
    await openSettingsUsersSection(page);
    await expect(page.getByRole("cell", { name: "root", exact: true })).toBeVisible();

    await page.locator("#settings-app-accordion summary").click();
    await expect(page.locator("#app-session-ttl")).toBeVisible();
    await expect(page.locator("#app-settings-save")).toBeVisible();
  });

  test("Users: create and delete a non-admin user", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const username = `e2e-set-${suffix}`;
    const fullName = "E2E Settings User";
    const password = "e2e-pass-settings";

    try {
      await openSettingsUsersSection(page);

      await page.locator("#settings-users-btn-new").click();
      await expect(page.locator("#settings-users-modal-title")).toHaveText("New user");

      await page.locator("#settings-users-username").fill(username);
      await page.locator("#settings-users-full_name").fill(fullName);
      await page.locator("#settings-users-password").fill(password);
      await expect(page.locator("#settings-users-isAdmin")).not.toBeChecked();
      await expect(page.locator("#settings-users-enabled")).toBeChecked();

      await page.locator("#settings-users-form").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#settings-users-error")).toBeHidden();
      await expect(page.locator("#settings-users-modal-title")).toHaveText("Edit user", { timeout: 25_000 });

      await page.locator("#settings-users-btn-cancel").click();
      await expect(page.locator("#settings-users-modal")).toBeHidden({ timeout: 10_000 });

      const row = page.locator("#settings-users-table-wrap tr").filter({ hasText: username });
      await expect(row).toBeVisible();
      await expect(row).toContainText("false");

      await row.getByRole("button", { name: "Edit" }).click();
      await expect(page.locator("#settings-users-modal-title")).toHaveText("Edit user");
      await expect(page.locator("#settings-users-full_name")).toHaveValue(fullName);
      await page.locator("#settings-users-full_name").fill(`${fullName} updated`);
      await page.locator("#settings-users-form").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#settings-users-modal")).toBeHidden({ timeout: 15_000 });

      const rowUpdated = page.locator("#settings-users-table-wrap tr").filter({ hasText: username });
      await expect(rowUpdated).toContainText(`${fullName} updated`);

      await rowUpdated.getByRole("button", { name: "Delete" }).click();
      await expect(page.locator("#settings-users-delete-name")).toHaveText(username);
      await page.locator("#settings-users-btn-delete-confirm").click();
      await expect(page.locator("#settings-users-delete-modal")).toBeHidden({ timeout: 15_000 });

      await expect(page.locator("#settings-users-table-wrap tr").filter({ hasText: username })).toHaveCount(0);
    } finally {
      await deleteUserByUsernameIfExists(page, username);
    }
  });
});
