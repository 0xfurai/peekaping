import { test, expect } from '@playwright/test';
import { adminAPI, deleteCreated, randomID } from './support/api';

// Incidents of a status page (PP-420): posted, edited, resolved, reopened and deleted from the page's
// edit page, and seen by a visitor while they are open.

test('a visitor sees an incident from when it is posted until it is resolved', async ({ page, browser }) => {
  const id = randomID();
  const title = `Payments are delayed ${id}`;
  const api = await adminAPI(page);
  const created: string[] = [];

  try {
    const response = await api.post('status-pages', { data: { title: `Shop ${id}`, slug: `shop-${id}`, published: true } });
    expect(response.status(), await response.text()).toBe(201);
    const statusPageID = (await response.json()).data.id;
    created.push(`status-pages/${statusPageID}`);

    const visitor = await browser.newContext({
      baseURL: test.info().project.use.baseURL,
      storageState: { cookies: [], origins: [] },
    });
    const visitorPage = await visitor.newPage();
    const shown = visitorPage.getByTestId('status-page-incident');
    await visitorPage.goto(`/status/shop-${id}`);
    await expect(visitorPage.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(shown).toHaveCount(0);

    await page.goto(`/status-pages/${statusPageID}/edit`);
    await expect(page.getByText('No incidents yet')).toBeVisible();
    // The page's own form is not touched by what happens to its incidents
    await page.locator('input[name="footer_text"]').fill('Not saved yet');

    await page.getByRole('button', { name: 'Post incident' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('button', { name: 'Post incident' }).click();
    await expect(dialog.getByText('Enter a title')).toBeVisible();
    await dialog.getByLabel('Title').fill(title);
    await dialog.getByLabel('Message').fill('Cards are slow.\n<b>Not markup</b>');
    await dialog.getByRole('combobox', { name: 'Severity' }).click();
    await page.getByRole('option', { name: 'Warning' }).click();
    await dialog.getByRole('button', { name: 'Post incident' }).click();
    await expect(dialog).toBeHidden();
    const incident = page.getByRole('group', { name: title });
    await expect(incident).toBeVisible();
    await expect(page.getByRole('button', { name: 'Post incident' })).toBeFocused();

    await visitorPage.reload();
    await expect(shown.getByRole('heading')).toHaveText(title);
    await expect(shown).toHaveAttribute('data-severity', 'warning');
    await expect(shown.getByText('<b>Not markup</b>')).toBeVisible();

    await incident.getByRole('button', { name: 'Edit incident' }).click();
    await expect(dialog.getByLabel('Title')).toHaveValue(title);
    // What another member changes while the dialog is open stays
    const incidents = `status-pages/incidents/${statusPageID}`;
    const [{ id: incidentID }] = (await (await api.get(incidents)).json()).data;
    expect((await api.patch(`${incidents}/${incidentID}`, { data: { severity: 'critical' } })).status()).toBe(200);
    await dialog.getByLabel('Message').fill('Cards work, transfers are slow.');
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(dialog).toBeHidden();
    await visitorPage.reload();
    await expect(shown).toContainText('Cards work, transfers are slow.');
    await expect(shown).toContainText('Updated');
    await expect(shown).toHaveAttribute('data-severity', 'critical');

    // A save that ends after its dialog was left keeps the next dialog open
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route('**/status-pages/incidents/**', async (route) => {
      if (route.request().method() === 'PATCH') await held;
      await route.continue();
    });
    await incident.getByRole('button', { name: 'Edit incident' }).click();
    await dialog.getByRole('button', { name: 'Save' }).click();
    for (const field of ['Title', 'Message', 'Severity']) await expect(dialog.getByLabel(field)).toBeDisabled();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(incident.getByRole('button', { name: 'Edit incident' })).toBeFocused();
    await page.getByRole('button', { name: 'Post incident' }).click();
    await dialog.getByLabel('Title').fill('A draft');
    const listed = page.waitForResponse((r) => r.url().includes('/status-pages/incidents/') && r.request().method() === 'GET');
    release();
    await listed;
    await expect(dialog.getByLabel('Title')).toHaveValue('A draft');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await page.unroute('**/status-pages/incidents/**');

    await incident.getByRole('button', { name: 'Resolve' }).click();
    await expect(incident).toContainText('Resolved');
    await visitorPage.reload();
    await expect(visitorPage.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(shown).toHaveCount(0);

    await incident.getByRole('button', { name: 'Reopen' }).click();
    await expect(incident.getByRole('button', { name: 'Resolve' })).toBeVisible();
    await visitorPage.reload();
    await expect(shown).toHaveCount(1);

    await incident.getByRole('button', { name: 'Delete incident' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('No incidents yet')).toBeVisible();
    await visitorPage.reload();
    await expect(visitorPage.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(shown).toHaveCount(0);

    await expect(page.locator('input[name="footer_text"]')).toHaveValue('Not saved yet');
    await visitor.close();
  } finally {
    for (const path of created.reverse()) await deleteCreated(api, path);
    await api.dispose();
  }
});
