import { test, expect } from '@playwright/test';
import { adminAPI, deleteCreated, randomID } from './support/api';
import { setTargetStatus, targetURL } from './support/fake-target';

// A monitor is checked at once and then every 20 seconds, the form's default interval
const nextCheck = { timeout: 60_000 };

test('an upside-down monitor is Down while its target answers and Up when it fails', async ({ page, request }) => {
  test.setTimeout(240_000);
  const id = randomID();
  const created: string[] = [];
  await setTargetStatus(request, id, 200);
  const api = await adminAPI(page);
  try {
    await page.goto('/monitors/new');
    await page.locator('input[name="name"]').fill(`Upside down ${id}`);
    await page.locator('input[name="url"]').fill(targetURL(id));
    const alerts = page.getByTestId('slow-response-mode-select');
    await expect(alerts).toBeVisible();
    await page.getByRole('switch', { name: 'Upside-down mode' }).click();
    await expect(alerts, 'slow response alerts are off in this mode').toBeHidden();
    await page.getByRole('button', { name: 'Create', exact: true }).click();

    await expect(page).toHaveURL(/\/monitors\/[0-9a-f-]{36}$/);
    const monitorId = page.url().split('/').pop()!;
    created.push(`monitors/${monitorId}`);

    const status = page.locator('[data-slot="card"]').filter({ hasText: 'Current status' }).locator('.text-2xl');
    await expect(page.getByTestId('monitor-upside-down')).toBeVisible();
    await expect(status).toHaveText('Down', nextCheck);

    await setTargetStatus(request, id, 500);
    await expect(status).toHaveText('Up', nextCheck);

    // The edit form shows the setting, and turns it off
    await page.goto(`/monitors/${monitorId}/edit`);
    const toggle = page.getByRole('switch', { name: 'Upside-down mode' });
    await expect(toggle).toBeChecked();
    await toggle.click();
    await page.getByRole('button', { name: 'Update', exact: true }).click();
    await expect(page.getByTestId('monitor-upside-down')).toBeHidden();
    await expect(status).toHaveText('Down', nextCheck);
  } finally {
    for (const path of created.reverse()) await deleteCreated(api, path);
    await api.dispose();
  }
});
