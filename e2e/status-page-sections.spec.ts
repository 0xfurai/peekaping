import { test, expect, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { adminAPI, createHTTPMonitor, deleteCreated, randomID } from './support/api';
import { targetURL } from './support/fake-target';

// Status page sections (PP-40). The test names its own groups, monitors and page, and deletes them
// again. The monitors are paused, so nothing checks them.

const section = (page: Page, name: string) => page.getByRole('group', { name, exact: true });
const rowsIn = (area: Locator) => area.getByTestId('page-monitor-name');
const handle = (page: Page, name: string) => page.getByRole('button', { name: `Reorder ${name}`, exact: true });

async function createGroup(api: APIRequestContext, name: string, parentId = ''): Promise<string> {
  const response = await api.post('monitor-groups', { data: { name, parent_id: parentId } });
  expect(response.status(), await response.text()).toBe(201);
  return (await response.json()).data.id;
}

// Picks a monitor up with the keyboard, steps to the place the announcement names, and drops it
async function moveByKeyboard(page: Page, name: string, key: 'ArrowUp' | 'ArrowDown', expected: string) {
  await handle(page, name).focus();
  await page.keyboard.press('Space');
  await expect(page.getByText(`Picked up ${name}.`)).toBeAttached();
  const announced = page.getByText(expected, { exact: true });
  await expect(async () => {
    await page.keyboard.press(key);
    await expect(announced).toBeAttached({ timeout: 500 });
  }).toPass({ timeout: 10_000 });
  await page.keyboard.press('Space');
}

// Drags a monitor by mouse from its handle onto the upper half of another's row
async function dragOnto(page: Page, name: string, target: Locator) {
  // Both ends away from the window's edges, where a drag scrolls the page under the pointer
  await target.evaluate((row) => row.scrollIntoView({ block: 'center' }));
  await handle(page, name).hover();
  await page.mouse.down();
  const start = (await handle(page, name).boundingBox())!;
  await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2 + 10, { steps: 3 });
  const box = (await target.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 4, { steps: 10 });
  await page.mouse.up();
}

async function save(page: Page, button: 'Create Status Page' | 'Update Status Page') {
  const saved = page.waitForResponse(
    (response) => /\/status-pages(\/[0-9a-f-]+)?$/.test(response.url()) && ['POST', 'PATCH'].includes(response.request().method()),
  );
  await page.getByRole('button', { name: button }).click();
  const response = await saved;
  expect(response.ok(), await response.text()).toBeTruthy();
  await expect(page).toHaveURL(/\/status-pages$/);
  return (await response.json()).data.id as string;
}

// Tall enough that a drag between two sections doesn't have to scroll
test.use({ viewport: { width: 1280, height: 1200 } });

test('a status page gets sections, one from a group, in an order the public page and the editor keep', async ({
  page,
  browser,
}) => {
  const id = randomID();
  const [europe, berlin, web] = [`Europe ${id}`, `Berlin ${id}`, `Web ${id}`];
  const [website, rack, blog, shop] = [`Website ${id}`, `Rack ${id}`, `Blog ${id}`, `Shop ${id}`];
  const api = await adminAPI(page);
  const created: string[] = [];

  try {
    const europeID = await createGroup(api, europe);
    created.push(`monitor-groups/${europeID}`);
    const berlinID = await createGroup(api, berlin, europeID);
    created.push(`monitor-groups/${berlinID}`);
    for (const [name, groupID] of [[website, europeID], [rack, berlinID], [blog, ''], [shop, '']]) {
      const monitor = await createHTTPMonitor(api, name, targetURL(id), { active: false });
      created.push(`monitors/${monitor.id}`);
      if (groupID) await api.patch(`monitors/${monitor.id}`, { data: { group_id: groupID } });
    }

    await page.goto('/status-pages/new');
    await page.locator('input[name="title"]').fill(`Sections ${id}`);
    await page.locator('input[name="slug"]').fill(`sections-${id}`);

    // A new section starts empty, with its name focused
    await page.getByRole('button', { name: 'Add section' }).click();
    await expect(page.getByRole('textbox', { name: 'Section name' })).toBeFocused();
    await page.keyboard.type(web);
    for (const name of [blog, shop]) {
      // The picker searches the server, which on Postgres matches only a lowercase term (PP-72).
      await section(page, web).getByPlaceholder('Select monitors...').fill(name.toLowerCase());
      await page.getByRole('option', { name, exact: true }).click();
    }
    await page.keyboard.press('Tab');
    await expect(rowsIn(section(page, web))).toHaveText([blog, shop]);

    // A group becomes a section named after it, with the monitors of its inner groups too
    await page.getByRole('combobox', { name: 'Add group as a section' }).click();
    await page.getByRole('option', { name: europe, exact: true }).click();
    await expect(rowsIn(section(page, europe))).toHaveText([website, rack]);

    await moveByKeyboard(page, shop, 'ArrowUp', `${shop} goes before ${blog}.`);
    await expect(rowsIn(section(page, web))).toHaveText([shop, blog]);
    const statusPageID = await save(page, 'Create Status Page');
    created.push(`status-pages/${statusPageID}`);

    const visitor = await browser.newContext({
      baseURL: test.info().project.use.baseURL,
      storageState: { cookies: [], origins: [] },
    });
    const visitorPage = await visitor.newPage();
    const headings = visitorPage.getByRole('heading', { level: 2 });
    const cards = visitorPage.getByRole('heading', { level: 3 });
    await visitorPage.goto(`/status/sections-${id}`);
    await expect(headings).toHaveText([web, europe]);
    await expect(cards).toHaveText([shop, blog, website, rack]);

    // Reopened, the editor shows what was saved
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await expect(page.getByRole('textbox', { name: 'Section name' })).toHaveCount(2);
    await expect(rowsIn(section(page, web))).toHaveText([shop, blog]);
    await expect(rowsIn(section(page, europe))).toHaveText([website, rack]);

    // A monitor picked into another section moves there
    await section(page, europe).getByPlaceholder('Select monitors...').fill(blog.toLowerCase());
    await page.getByRole('option', { name: blog, exact: true }).click();
    await page.keyboard.press('Tab');
    await expect(rowsIn(section(page, web))).toHaveText([shop]);
    await expect(rowsIn(section(page, europe))).toHaveText([website, rack, blog]);

    // Between sections by mouse, then by keyboard
    await dragOnto(page, blog, section(page, web).getByTestId('page-monitor').filter({ hasText: shop }));
    await expect(rowsIn(section(page, web))).toHaveText([blog, shop]);
    await moveByKeyboard(page, rack, 'ArrowUp', `${rack} goes before ${blog}.`);
    await expect(rowsIn(section(page, web))).toHaveText([rack, blog, shop]);

    // The section order changes with its buttons, which keep the focus
    await page.getByRole('button', { name: `Move section ${europe} up` }).click();
    await expect(page.getByRole('button', { name: `Move section ${europe} down` })).toBeFocused();
    await save(page, 'Update Status Page');
    await visitorPage.reload();
    await expect(headings).toHaveText([europe, web]);
    await expect(cards).toHaveText([website, rack, blog, shop]);

    // A removed section leaves its monitors on the page, above the sections
    await page.goto(`/status-pages/${statusPageID}/edit`);
    await page.getByRole('button', { name: `Remove section ${web}` }).click();
    await expect(rowsIn(page.getByTestId('page-monitors-outside'))).toHaveText([rack, blog, shop]);
    await save(page, 'Update Status Page');
    await visitorPage.reload();
    await expect(headings).toHaveText([europe]);
    await expect(cards).toHaveText([rack, blog, shop, website]);

    await visitor.close();
  } finally {
    for (const path of created.reverse()) await deleteCreated(api, path);
    await api.dispose();
  }
});
