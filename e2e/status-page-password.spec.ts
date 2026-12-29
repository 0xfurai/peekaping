import { test, expect } from '@playwright/test';
import { adminAPI, deleteCreated, randomID } from './support/api';

// The password of a status page (PP-41): set in the form, asked of every visitor once, and asked
// again when it changes. The page's title and icon show in the visitor's tab.

const ICON = 'data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg"/%3E';

test('a visitor reads a status page with a password only after entering it', async ({ page, browser }) => {
  const id = randomID();
  const api = await adminAPI(page);
  const created: string[] = [];
  const protection = page.getByRole('switch', { name: 'Password protection' });
  const password = page.locator('input[name="password"]');

  try {
    await page.goto('/status-pages/new');
    await page.locator('input[name="title"]').fill(`Private ${id}`);
    await page.locator('input[name="slug"]').fill(`private-${id}`);
    await page.locator('input[name="icon"]').fill(ICON);
    await protection.click();

    await page.getByRole('button', { name: 'Create Status Page' }).click();
    await expect(page.getByText('Password is required')).toBeVisible();
    await password.fill('short');
    await expect(page.getByText('Password must be at least 8 characters')).toBeVisible();

    await password.fill('open sesame');
    const saved = page.waitForResponse(
      (response) => response.url().endsWith('/status-pages') && response.request().method() === 'POST',
    );
    await page.getByRole('button', { name: 'Create Status Page' }).click();
    const statusPageID = (await (await saved).json()).data.id;
    created.push(`status-pages/${statusPageID}`);
    await expect(page).toHaveURL(/\/status-pages$/);

    const visitor = await browser.newContext({
      baseURL: test.info().project.use.baseURL,
      storageState: { cookies: [], origins: [] },
    });
    const visitorPage = await visitor.newPage();
    const prompt = visitorPage.getByTestId('status-page-password');
    const entered = visitorPage.getByRole('textbox', { name: 'Password' });
    const title = visitorPage.getByRole('heading', { level: 1, name: `Private ${id}` });

    await visitorPage.goto(`/status/private-${id}`);
    await expect(prompt).toBeVisible();
    await expect(visitorPage).not.toHaveTitle(`Private ${id}`);
    await entered.fill('open barley');
    await entered.press('Enter');
    await expect(visitorPage.getByRole('alert')).toHaveText('Wrong password');
    await entered.fill('open sesame');
    await expect(visitorPage.getByRole('alert')).toBeHidden();
    await entered.press('Enter');
    await expect(title).toBeVisible();
    await expect(visitorPage).toHaveTitle(`Private ${id}`);
    await expect(visitorPage.locator('link[rel="icon"]')).toHaveAttribute('href', ICON);

    // The browser remembers it
    await visitorPage.reload();
    await expect(title).toBeVisible();

    // Saving the page without typing a password keeps it
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await expect(protection).toBeChecked();
    await expect(password).toHaveValue('');
    await page.getByRole('button', { name: 'Update Status Page' }).click();
    await expect(page).toHaveURL(/\/status-pages$/);
    await visitorPage.reload();
    await expect(title).toBeVisible();

    // A new password asks again
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await password.fill('another password');
    await page.getByRole('button', { name: 'Update Status Page' }).click();
    await expect(page).toHaveURL(/\/status-pages$/);
    await visitorPage.reload();
    await expect(prompt).toBeVisible();

    // Without protection the page is open to all
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await protection.click();
    await page.getByRole('button', { name: 'Update Status Page' }).click();
    await expect(page).toHaveURL(/\/status-pages$/);
    await visitorPage.reload();
    await expect(title).toBeVisible();
    await visitor.close();
  } finally {
    for (const path of created.reverse()) await deleteCreated(api, path);
    await api.dispose();
  }
});
