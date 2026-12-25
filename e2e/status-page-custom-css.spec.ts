import { test, expect } from '@playwright/test';
import { adminAPI, deleteCreated, randomID } from './support/api';

// Custom CSS of a status page (PP-419): typed in the form, applied on the public page only, and
// refused when it would make a visitor's browser load something from another address.

test('the public page wears its custom CSS, which can load nothing', async ({ page, browser }) => {
  const id = randomID();
  const api = await adminAPI(page);
  const created: string[] = [];

  try {
    await page.goto('/status-pages/new');
    await page.locator('input[name="title"]').fill(`Styled ${id}`);
    await page.locator('input[name="slug"]').fill(`styled-${id}`);
    const css = page.getByRole('textbox', { name: 'Custom CSS' });
    const styles = 'h1, .status-page-title { color: rgb(1, 2, 3); }\n.status-page { --background: rgb(4, 5, 6); --foreground: rgb(7, 8, 9); }';

    // Refused with the reason, and the form keeps what was typed
    await css.fill(`${styles}\nbody { background: url(https://example.com/a.png); }`);
    await page.getByRole('button', { name: 'Create Status Page' }).click();
    await expect(page.getByText("custom_css can't load anything from another address")).toBeVisible();
    await expect(page).toHaveURL(/\/status-pages\/new$/);

    await css.fill(styles);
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
    await visitorPage.goto(`/status/styled-${id}`);
    await expect(visitorPage.getByRole('heading', { level: 1 })).toHaveCSS('color', 'rgb(1, 2, 3)');
    await expect(visitorPage.locator('.status-page')).toHaveCSS('background-color', 'rgb(4, 5, 6)');
    await expect(visitorPage.locator('.status-page')).toHaveCSS('color', 'rgb(7, 8, 9)');

    // The dashboard doesn't wear it, and the form shows what was saved
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await expect(css).toHaveValue(styles);
    await expect(page.getByTestId('status-page-custom-css')).toHaveCount(0);

    await css.fill('');
    await page.getByRole('button', { name: 'Update Status Page' }).click();
    await expect(page).toHaveURL(/\/status-pages$/);
    await visitorPage.reload();
    await expect(visitorPage.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(visitorPage.getByTestId('status-page-custom-css')).toHaveCount(0);
    await visitor.close();
  } finally {
    for (const path of created.reverse()) await deleteCreated(api, path);
    await api.dispose();
  }
});
