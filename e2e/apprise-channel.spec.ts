import { test, expect, type Page } from '@playwright/test';
import { adminAPI, createHTTPMonitor, deleteCreated, randomID } from './support/api';
import { appriseURL, receivedWebhooks, setTargetStatus, targetURL } from './support/fake-target';

type AppriseBody = { urls?: string; tag?: string; title: string; body: string; type: string; format: string };

test('An Apprise channel made in the form notifies each URL when a monitor goes down', async ({ page, request }) => {
  test.setTimeout(90_000);
  const id = randomID();
  const urls = [`tgram://token-${id}/42`, `ntfy://topic-${id}`];
  const created: string[] = [];
  const api = await adminAPI(page);

  try {
    await openAppriseForm(page, `Apprise ${id}`, appriseURL(id));

    // Nothing to send to: the form says so and saves nothing
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('At least one Apprise URL is required')).toBeVisible();

    await page.locator('textarea[name="apprise_urls"]').fill(urls.join('\n'));
    await page.locator('input[name="title"]').fill('{{ monitor.name }} is {{ status }}');
    const channelID = await save(page);
    created.push(`notification-channels/${channelID}`);

    // The URLs hold credentials, so the edit form doesn't show them
    await page.goto(`/notification-channels/${channelID}/edit`);
    await expect(page.getByText('Saved — type to replace')).toBeVisible();
    await expect(page.locator('textarea[name="apprise_urls"]')).toHaveValue('');
    expect(await page.content()).not.toContain(`token-${id}`);

    await setTargetStatus(request, id, 500);
    const monitor = await createHTTPMonitor(api, `Down ${id}`, targetURL(id), { notificationIds: [channelID] });
    created.unshift(`monitors/${monitor.id}`);

    await expect.poll(async () => (await receivedWebhooks(request, id)).length, { timeout: 45_000 }).toBe(2);
    const received = await receivedWebhooks(request, id);
    const bodies = received.map((r) => r.body as unknown as AppriseBody);
    expect(bodies.map((b) => b.urls).sort()).toEqual([...urls].sort());
    for (const body of bodies) {
      expect(body).toMatchObject({ title: `Down ${id} is DOWN`, type: 'failure', format: 'text' });
    }
    expect(received[0].path).toBe(`/apprise/${id}/notify`);
  } finally {
    for (const path of created) await deleteCreated(api, path);
    await api.dispose();
  }
});

test('An Apprise channel tests a saved configuration by its key and tags', async ({ page, request }) => {
  const id = randomID();
  await openAppriseForm(page, `Apprise ${id}`, appriseURL(id));
  await page.getByRole('combobox', { name: 'Send to' }).click();
  await page.getByRole('option', { name: 'A configuration saved on the server' }).click();
  await expect(page.locator('textarea[name="apprise_urls"]')).toHaveCount(0);
  await page.locator('input[name="config_key"]').fill(`key-${id}`);
  await page.locator('input[name="tags"]').fill('ops, family');

  await page.getByRole('button', { name: 'Test', exact: true }).click();
  await expect(page.getByText('Test notification sent successfully')).toBeVisible();

  const [sent] = await receivedWebhooks(request, id);
  expect(sent.path).toBe(`/apprise/${id}/notify/key-${id}`);
  expect(sent.body).toMatchObject({ tag: 'ops, family', type: 'failure' });
});

test('Testing an Apprise channel says which URL Apprise refused', async ({ page }) => {
  const id = randomID();
  await openAppriseForm(page, `Apprise ${id}`, appriseURL(id));
  await page.locator('textarea[name="apprise_urls"]').fill(`ntfy://topic-${id}\nnope://topic-${id}`);

  await page.getByRole('button', { name: 'Test', exact: true }).click();
  await expect(page.getByText(/Apprise URL 2: .*no valid URLs/)).toBeVisible();
});

// Opens the new channel page with the Apprise type picked, and fills the name and server
async function openAppriseForm(page: Page, name: string, serverURL: string) {
  await page.goto('/notification-channels/new');
  await page.getByRole('combobox', { name: 'Notifier Type' }).click();
  await page.getByRole('option', { name: 'Apprise', exact: true }).click();
  await page.locator('input[name="name"]').fill(name);
  await page.locator('input[name="server_url"]').fill(serverURL);
}

// Saves the new channel and returns its ID
async function save(page: Page): Promise<string> {
  const created = page.waitForResponse(
    (response) => response.url().endsWith('/notification-channels') && response.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  const response = await created;
  expect(response.status(), await response.text()).toBe(201);
  return (await response.json()).data.id;
}
