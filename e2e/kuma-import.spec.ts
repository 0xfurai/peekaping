import { test, expect } from '@playwright/test';
import { adminAPI, deleteCreated, randomID } from './support/api';
import { setTargetStatus, targetURL, webhookURL } from './support/fake-target';
import { writeKumaDatabase } from './support/kuma';

// An owner moves an Uptime Kuma install over: they choose its kuma.db, see what comes over and what
// doesn't while nothing changes, and import it (PP-39).

test('@critical an owner previews an Uptime Kuma database, imports it, and its monitors run', async ({
  page,
  request,
}, testInfo) => {
  test.setTimeout(120_000);
  const id = randomID();
  const [group, website, inverted, game] = [`Europe ${id}`, `Website ${id}`, `Must be down ${id}`, `Game ${id}`];
  const file = testInfo.outputPath('kuma.db');
  writeKumaDatabase(file, (insert) => {
    insert('setting', { key: 'keepDataPeriodDays', value: '180', type: 'general' });
    const parent = insert('monitor', { name: group, type: 'group', interval: 60 });
    const http = { type: 'http', url: targetURL(id), interval: 20, retry_interval: 20, timeout: 16, maxretries: 0, parent };
    const monitor = insert('monitor', { name: website, ...http, domain_expiry_notification: 1 });
    insert('monitor', { name: inverted, ...http, upside_down: 1 });
    insert('monitor', { name: game, type: 'steam', interval: 60 });
    for (const [name, config] of [
      [`Hook ${id}`, { type: 'webhook', webhookURL: webhookURL(id), webhookContentType: 'json' }],
      [`Pager ${id}`, { type: 'smseagle', smseagleToken: 'a-secret' }],
    ] as const) {
      const channel = insert('notification', { name, config: JSON.stringify(config), active: 1, user_id: 1 });
      insert('monitor_notification', { monitor_id: monitor, notification_id: channel });
    }
  });
  await setTargetStatus(request, id, 200);

  const api = await adminAPI(page);
  const created = await api.post('workspaces', { data: { name: `Kuma target ${id}` } });
  expect(created.status(), await created.text()).toBe(201);
  const workspace = (await created.json()).data.id as string;
  const monitors = async () => {
    const response = await api.get('monitors', { headers: { 'X-Workspace-ID': workspace } });
    return ((await response.json()).data ?? []) as { name: string; domain_expiry_notification: boolean }[];
  };

  try {
    await page.goto(`/w/${workspace}/settings`);
    const choose = page.getByLabel('Uptime Kuma database (kuma.db)');

    // Another file is refused before it is sent
    await choose.setInputFiles({ name: 'notes.db', mimeType: 'application/octet-stream', buffer: Buffer.from('notes') });
    await expect(page.getByText('This file is not an Uptime Kuma database.')).toBeVisible();

    // The preview names what comes over and what doesn't, and closing it changes nothing
    await choose.setInputFiles(file);
    const preview = page.getByRole('dialog').filter({ hasText: 'What comes over from kuma.db' });
    await expect(preview.getByTestId('kuma-created')).toContainText('Monitors: 2');
    await expect(preview.getByTestId('kuma-created')).toContainText('Monitor groups: 1');
    await preview.getByText('Monitors: 2').click();
    await expect(preview.getByText(`${group} / ${website} (http)`)).toBeVisible();
    const leftOut = preview.getByTestId('kuma-left-out');
    await expect(leftOut).not.toContainText(inverted);
    await expect(leftOut).toContainText(game);
    await expect(leftOut.getByRole('listitem').filter({ hasText: `Pager ${id}` })).toContainText(`Monitors that lose it: ${website}`);
    await preview.getByRole('button', { name: 'Cancel' }).click();
    await expect(preview).toHaveCount(0);
    expect(await monitors()).toHaveLength(0);

    // The history period changes after the preview, so the import shows a new preview instead
    await choose.setInputFiles(file);
    await expect(preview.getByTestId('kuma-created')).toContainText('Monitors: 2');
    await expect(preview.getByText('365')).toHaveCount(0);
    const period = await api.put('settings/key/KEEP_DATA_PERIOD_DAYS', {
      headers: { 'X-Workspace-ID': workspace },
      data: { value: '365', type: 'int' },
    });
    expect(period.status(), await period.text()).toBe(200);
    await preview.getByRole('button', { name: 'Import', exact: true }).click();
    await expect(preview.getByText('have changed since the preview')).toBeVisible();
    await expect(preview.getByTestId('kuma-changed')).toContainText('180 days instead of 365');
    expect(await monitors()).toHaveLength(0);

    await preview.getByRole('button', { name: 'Import', exact: true }).click();
    const result = page.getByRole('dialog').filter({ hasText: 'Import finished' });
    await expect(result.getByTestId('kuma-created')).toContainText('Monitors: 2');
    await result.getByRole('button', { name: 'Close' }).first().click();
    const imports = await monitors();
    expect(imports.map((monitor) => monitor.name).sort()).toEqual([inverted, website]);
    expect(imports.filter((monitor) => monitor.domain_expiry_notification).map((monitor) => monitor.name)).toEqual([website]);

    // The monitors are in their group, and run: the target answers, so the upside down one is Down
    await page.goto(`/w/${workspace}/monitors`);
    const imported = page.getByTestId('monitor-group').filter({ hasText: group });
    const card = (name: string) => imported.getByTestId('monitor-card').filter({ hasText: name });
    await expect(card(inverted)).toContainText('Down', { timeout: 60_000 });
    await expect(card(website)).toContainText('Up', { timeout: 60_000 });
    await card(website).click();
    await expect(page.getByText('200 - 200 OK').first()).toBeVisible({ timeout: 60_000 });
  } finally {
    try {
      await deleteCreated(api, `admin/workspaces/${workspace}`);
    } finally {
      await api.dispose();
    }
  }
});
