import { expect, test } from '@playwright/test';

test('a saved monitor view restores all filters together and can be updated and removed', async ({ page }) => {
  const open = page.getByRole('button', { name: 'Saved views' });
  const name = page.getByRole('textbox', { name: 'View name' });
  const view = page.getByRole('button', { name: 'Storefront', exact: true });
  const filters = () => Object.fromEntries(new URL(page.url()).searchParams);
  const tags = 'd0761abb-aafb-4e4a-926c-51368ac7ad0e,b97589ab-20e2-47da-9db3-6abbf87e54e5';
  const saved = { search: 'web & api', type: 'http', tags, active: 'active', status: 'down' };

  await page.goto('/monitors?' + new URLSearchParams(saved));
  await open.click();
  await name.fill('  Storefront  ');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('button', { name: 'Clear all filters' }).click();
  await expect.poll(filters).toEqual({});
  await page.reload();
  await open.click();
  const filtered = page.waitForResponse((response) => {
    const { pathname, searchParams } = new URL(response.url());
    return pathname === '/api/v1/monitors' && searchParams.get('q') === saved.search;
  });
  await view.click();
  await expect.poll(filters).toEqual(saved);
  const response = await filtered;
  expect(response.ok()).toBe(true);
  expect(Object.fromEntries(new URL(response.url()).searchParams)).toMatchObject({
    tag_ids: tags, type: 'http', active: 'true', status: '0',
  });
  await expect(page.locator('#search-monitors')).toHaveValue(saved.search);

  await page.goto('/monitors?type=dns');
  await open.click();
  await name.fill('Storefront');
  await page.getByRole('button', { name: 'Update', exact: true }).click();
  await page.goto('/monitors?type=ping&status=up');
  await open.click();
  await view.click();
  await expect.poll(filters).toEqual({ type: 'dns' });

  await open.click();
  await page.getByRole('button', { name: 'Delete Storefront' }).click();
  await page.reload();
  await open.click();
  await expect(view).toHaveCount(0);
});
