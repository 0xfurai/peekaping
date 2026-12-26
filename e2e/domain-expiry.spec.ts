import { test, expect } from '@playwright/test';
import { adminAPI, createWebhookChannel, deleteCreated, randomID } from './support/api';
import { receivedWebhooks, setDomainExpiry, webhookURL } from './support/fake-target';

test('A monitor with the setting on shows when its domain expires and tells its channel once', async ({ page, request }) => {
  // The server looks for new domains once a minute
  test.setTimeout(150_000);
  const id = randomID();
  const domain = `domain-${id}.test`;
  const name = `Domain ${id}`;
  const day = 24 * 60 * 60 * 1000;
  await setDomainExpiry(request, domain, new Date(Date.now() + 12.5 * day));
  const created: string[] = [];
  const api = await adminAPI(page);

  try {
    const channel = await createWebhookChannel(api, `Channel ${id}`, webhookURL(id));
    created.push(`notification-channels/${channel.id}`);

    await page.goto('/monitors/new');
    await page.locator('input[name="name"]').fill(name);
    await page.locator('input[name="url"]').fill(`https://www.${domain}/health`);
    await page.getByRole('combobox', { name: 'Add Notifier' }).click();
    await page.getByRole('option', { name: `Channel ${id}`, exact: true }).click();
    const setting = page.getByRole('checkbox', { name: 'Notify before the domain expires' });
    await expect(setting).not.toBeChecked();
    await setting.check();
    const createdResponse = page.waitForResponse(
      (response) => response.url().endsWith('/monitors') && response.request().method() === 'POST',
    );
    await page.getByRole('button', { name: 'Create', exact: true }).click();
    const response = await createdResponse;
    expect(response.status(), await response.text()).toBe(201);
    const monitorID: string = (await response.json()).data.id;
    created.unshift(`monitors/${monitorID}`);

    // The page waits for the first lookup and then shows the date
    await page.goto(`/monitors/${monitorID}`);
    const card = page.getByTestId('domain-card');
    await expect(card.getByText('13 days', { exact: true })).toBeVisible({ timeout: 90_000 });
    await expect(card.getByText(domain, { exact: true })).toBeVisible();
    await expect(card.getByText('Expiring soon')).toBeVisible();

    const aboutDomain = async () =>
      (await receivedWebhooks(request, id)).filter((webhook) => webhook.body.msg.startsWith('Domain '));
    await expect.poll(async () => (await aboutDomain()).length, { timeout: 30_000 }).toBe(1);
    const [webhook] = await aboutDomain();
    expect(webhook.body.msg).toContain(`Domain ${domain} expires in 13 days`);
    expect(webhook.body.monitor.name).toBe(name);

    // The setting is as it was saved, and turning it off takes the card away
    await page.goto(`/monitors/${monitorID}/edit`);
    await expect(setting).toBeChecked();
    await setting.uncheck();
    const saved = page.waitForResponse(
      (response) => response.url().endsWith(`/monitors/${monitorID}`) && response.request().method() === 'PUT',
    );
    await page.getByRole('button', { name: 'Update', exact: true }).click();
    expect((await saved).status()).toBe(200);
    await page.goto(`/monitors/${monitorID}`);
    await expect(page.getByRole('heading', { name })).toBeVisible();
    await expect(card).toHaveCount(0);
  } finally {
    for (const path of created) await deleteCreated(api, path);
    await api.dispose();
  }
});
