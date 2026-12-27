import { test, expect } from '@playwright/test';
import { apiBaseURL } from './support/admin';
import { adminAPI, createHTTPMonitor, deleteCreated, randomID } from './support/api';
import { targetURL } from './support/fake-target';

// An install for one person at home, without a login page (PP-412). It needs DISABLE_AUTH=true and
// skips on any other. What the server refuses then is covered by login_off_test.go.
test.use({ storageState: { cookies: [], origins: [] } });

test.beforeEach(async ({ page }) => {
  await page.goto('/');
  const config = await page.request.get(`${await apiBaseURL(page)}/auth/config`);
  expect(config.ok(), `GET auth/config: ${await config.text()}`).toBeTruthy();
  test.skip((await config.json()).data.loginOff !== true, 'needs an install without login (DISABLE_AUTH=true)');
});

test('@login-off a new browser opens the monitors without a login page, with a warning', async ({ page }) => {
  await expect(page).toHaveURL(/\/w\/[0-9a-f-]+\/monitors$/);
  await expect(page.getByTestId('create-entity')).toBeVisible();

  const warning = page.getByRole('region', { name: 'Login is off' });
  await expect(warning).toContainText('Never expose it to the internet');
  await warning.getByRole('button', { name: 'Dismiss' }).click();
  await expect(warning).toBeHidden();
  await page.reload();
  await expect(page.getByTestId('create-entity')).toBeVisible();
  await expect(warning).toBeHidden();

  // The login page's address leads to the app too
  await page.goto('/login');
  await expect(page).toHaveURL(/\/monitors$/);
});

test('@login-off hides what is about accounts and other people', async ({ page }) => {
  await page.getByRole('button', { name: 'Login is off' }).click();
  await expect(page.getByRole('menuitem', { name: 'Log out' })).toBeHidden();
  await page.getByRole('menuitem', { name: 'Security' }).click();
  await expect(page.getByText('API Keys', { exact: true }).first()).toBeVisible();
  await expect(page.locator('input[type="password"]')).toHaveCount(0);

  await page.getByRole('button', { name: 'Login is off' }).click();
  await page.getByRole('menuitem', { name: 'Settings' }).click();
  await expect(page.getByText('Timezone', { exact: true }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open members' })).toHaveCount(0);

  await page.goto('/admin');
  await expect(page).toHaveURL(/\/admin\/workspaces$/);
  await expect(page.getByRole('link', { name: 'Users' })).toHaveCount(0);
});

test('@login-off a monitor made in one browser opens in another, at its own address', async ({ page, browser }) => {
  await expect(page.getByTestId('create-entity')).toBeVisible();
  const api = await adminAPI(page);
  const name = `Login off ${randomID()}`;
  const { id } = await createHTTPMonitor(api, name, targetURL('login-off'), { active: false });
  const other = await browser.newContext({
    baseURL: test.info().project.use.baseURL,
    storageState: { cookies: [], origins: [] },
  });
  try {
    const visitor = await other.newPage();
    const address = `${new URL(page.url()).pathname}/${id}`;
    await visitor.goto(address);
    await expect(visitor.getByText(name).first()).toBeVisible();
    await expect(visitor).toHaveURL(new RegExp(`${address}$`));
  } finally {
    await other.close();
    await deleteCreated(api, `monitors/${id}`);
    await api.dispose();
  }
});
