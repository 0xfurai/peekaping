import { test, expect, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { adminAPI, createHTTPMonitor, deleteCreated, randomID } from './support/api';
import { setTargetStatus, targetURL } from './support/fake-target';
import { WORKSPACE_ROOM, openLive } from './support/monitor-list';

// Monitor groups in the list (PP-40). Every test names its own groups and monitors, and deletes
// them again. The monitors are paused unless a test is about status, so nothing checks them.

// Moves take a while in a long list, on an install that holds more than these tests' monitors
test.describe.configure({ timeout: 90_000 });

const group = (page: Page, name: string) => page.getByRole('region', { name, exact: true });
// The header button, which opens and closes the group
const toggle = (page: Page, name: string) =>
  group(page, name).getByTestId('monitor-group-header').first().locator('button[aria-expanded]:not([aria-haspopup])');
const handle = (page: Page, name: string) => page.getByRole('button', { name: `Reorder ${name}`, exact: true });
// The monitors named in the group, or in the ungrouped area, from the top
const namesIn = (area: Locator) => area.getByTestId('monitor-card').locator('h3');
const ungrouped = (page: Page) => page.getByTestId('ungrouped-monitors');

// Until this the list only shows: no handle, no menu, no new group
const editGroups = (page: Page) => page.getByRole('button', { name: 'Edit groups', exact: true }).click();

async function chooseFromMenu(page: Page, groupName: string, item: string | RegExp) {
  await page.getByRole('button', { name: `Actions for ${groupName}`, exact: true }).click();
  await page.getByRole('menuitem', { name: item }).click();
}

// Drags by mouse from a handle to an element, or to one that only shows during the drag. The list
// also holds what other tests made, so the element can be off the screen, and can move meanwhile.
// As a person would, this holds the item at the edge until the list has scrolled there, and drops
// it only once the pointer is on the element.
async function dragTo(page: Page, from: Locator, to: () => Locator, meanwhile = async () => {}) {
  await from.hover();
  await page.mouse.down();
  const start = (await from.boundingBox())!;
  await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2 + 10, { steps: 3 });
  await meanwhile();
  const { height } = page.viewportSize()!;
  const middle = async () => {
    const box = (await to().boundingBox())!;
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };
  await expect(async () => {
    const { x, y } = await middle();
    const edge = Math.min(Math.max(y, 80), height - 10);
    await page.mouse.move(x, edge, { steps: 4 });
    expect(Math.abs((await middle()).y - edge)).toBeLessThan(5);
  }).toPass({ intervals: [50], timeout: 20_000 });
  await page.mouse.up();
}

// Picks an item up with the keyboard, steps to the place the announcement names, and drops it
async function moveByKeyboard(page: Page, name: string, key: 'ArrowUp' | 'ArrowDown', expected: string) {
  await handle(page, name).focus();
  await page.keyboard.press('Space');
  await expect(page.getByText(`Picked up ${name}.`)).toBeAttached();
  // Each step announces another place, however many the list has between here and there
  const said = page.locator('[id^="DndLiveRegion"]');
  await expect(async () => {
    const before = await said.textContent();
    if (before === expected) return;
    await page.keyboard.press(key);
    await expect(said).not.toHaveText(before!, { timeout: 500 });
    await expect(said).toHaveText(expected, { timeout: 1 });
  }).toPass({ intervals: [0], timeout: 20_000 });
  await page.keyboard.press('Space');
}

// The move is saved when the server has answered it. Call it before the move, which takes a while in
// a long list.
const moved = (page: Page) =>
  page.waitForResponse((response) => response.url().endsWith('/move') && response.ok(), { timeout: 25_000 });

async function createGroup(api: APIRequestContext, name: string, parentId = ''): Promise<string> {
  const response = await api.post('monitor-groups', { data: { name, parent_id: parentId } });
  expect(response.status(), await response.text()).toBe(201);
  return (await response.json()).data.id;
}

// Deletes every group whose name holds the test's id, whatever the test did to them
async function cleanUp(api: APIRequestContext, id: string, monitors: string[]) {
  for (const monitor of monitors) await deleteCreated(api, `monitors/${monitor}`);
  const response = await api.get('monitor-groups');
  for (const found of (await response.json()).data as { id: string; name: string }[]) {
    if (found.name.includes(id)) await deleteCreated(api, `monitor-groups/${found.id}`);
  }
  await api.dispose();
}

test('a group is created, filled, reordered by keyboard and mouse, stays collapsed, and is deleted', async ({
  page,
}) => {
  const id = randomID();
  const [europe, renamed, first, second] = [`Europe ${id}`, `Europa ${id}`, `First ${id}`, `Second ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    // New monitors are listed first, so the list reads First, Second
    for (const name of [second, first]) {
      monitors.push((await createHTTPMonitor(api, name, targetURL(id), { active: false })).id);
    }
    await page.goto('/monitors');
    await expect(ungrouped(page).getByText(first)).toBeVisible();
    await expect(handle(page, first)).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'New group' })).toHaveCount(0);
    await editGroups(page);

    await page.getByRole('button', { name: 'New group' }).click();
    await page.getByRole('textbox', { name: 'Group name' }).fill(europe);
    await page.getByRole('button', { name: 'Create', exact: true }).click();
    await expect(toggle(page, europe)).toContainText('Nothing running');

    // Into the empty group by mouse, onto its header, then by keyboard
    let saved = moved(page);
    await dragTo(page, handle(page, second), () => group(page, europe).getByTestId('monitor-group-header'));
    await saved;
    await expect(namesIn(group(page, europe))).toHaveText([second]);

    saved = moved(page);
    await moveByKeyboard(page, first, 'ArrowUp', `${first} goes into ${europe}.`);
    await saved;
    await expect(namesIn(group(page, europe))).toHaveText([first, second]);

    // Reorder by keyboard
    saved = moved(page);
    await moveByKeyboard(page, first, 'ArrowDown', `${first} goes after ${second}.`);
    await saved;
    await page.reload();
    await expect(namesIn(group(page, europe))).toHaveText([second, first]);
    await editGroups(page);

    // Reorder by mouse
    saved = moved(page);
    await dragTo(page, handle(page, first), () => group(page, europe).getByTestId('monitor-card').filter({ hasText: second }));
    await saved;
    await page.reload();
    await expect(namesIn(group(page, europe))).toHaveText([first, second]);

    // Collapsed stays collapsed over a reload, and loads nothing of the group
    await toggle(page, europe).click();
    await expect(toggle(page, europe)).toHaveAttribute('aria-expanded', 'false');
    await page.reload();
    await expect(toggle(page, europe)).toHaveAttribute('aria-expanded', 'false');
    await expect(page.getByText(first)).toHaveCount(0);
    await toggle(page, europe).click();
    await expect(namesIn(group(page, europe))).toHaveText([first, second]);

    // "Done" takes the handles and the menus away again
    await expect(page.getByRole('button', { name: `Actions for ${europe}`, exact: true })).toHaveCount(0);
    await editGroups(page);
    await expect(handle(page, first)).toBeVisible();
    await page.getByRole('button', { name: 'Done', exact: true }).click();
    await expect(handle(page, first)).toHaveCount(0);
    await expect(page.getByRole('button', { name: `Actions for ${europe}`, exact: true })).toHaveCount(0);
    await editGroups(page);

    await chooseFromMenu(page, europe, 'Rename');
    await page.getByRole('textbox', { name: 'Group name' }).fill(renamed);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(toggle(page, renamed)).toBeVisible();

    // A search shows a flat list: no groups, nothing to drag
    await page.goto(`/monitors?search=${id}`);
    await expect(page.getByTestId('monitor-card')).toHaveCount(2);
    await expect(page.getByTestId('monitor-group')).toHaveCount(0);
    await expect(handle(page, first)).toHaveCount(0);
    await page.goto('/monitors');
    await editGroups(page);

    await chooseFromMenu(page, renamed, 'Delete');
    await expect(page.getByRole('alertdialog')).toContainText('Its monitors and inner groups are kept');
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(group(page, renamed)).toHaveCount(0);
    // They go to the end of the ungrouped ones, which load a page at a time
    await expect(async () => {
      await ungrouped(page).getByTestId('monitor-card').last().scrollIntoViewIfNeeded();
      await expect(ungrouped(page).getByText(first)).toBeVisible({ timeout: 500 });
      await expect(ungrouped(page).getByText(second)).toBeVisible({ timeout: 500 });
    }).toPass({ timeout: 10_000 });
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test('groups nest by menu and by drag, never into themselves, and pause and resume what is inside', async ({
  page,
}) => {
  const id = randomID();
  const [europe, berlin, racks, website] = [`Europe ${id}`, `Berlin ${id}`, `Racks ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    const europeId = await createGroup(api, europe);
    await createGroup(api, berlin);
    const monitor = await createHTTPMonitor(api, website, targetURL(id));
    monitors.push(monitor.id);
    await api.patch(`monitors/${monitor.id}`, { data: { group_id: europeId } });
    await page.goto('/monitors');
    await editGroups(page);

    // Berlin onto Europe's "move inside"
    let saved = moved(page);
    await dragTo(page, handle(page, berlin), () => group(page, europe).getByTestId('move-inside'));
    await saved;
    await expect(group(page, europe).getByRole('region', { name: berlin })).toBeVisible();

    await chooseFromMenu(page, berlin, 'New group inside');
    await page.getByRole('textbox', { name: 'Group name' }).fill(racks);
    await page.getByRole('button', { name: 'Create', exact: true }).click();
    await expect(group(page, berlin).getByRole('region', { name: racks })).toBeVisible();

    // A group can't go into itself or a group inside it: Europe's menu offers neither, and a
    // drag over them changes nothing
    await page.getByRole('button', { name: `Actions for ${europe}`, exact: true }).click();
    await page.getByRole('menuitem', { name: 'Move to' }).click();
    await expect(page.getByRole('menuitem', { name: 'Top level' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: berlin })).toHaveCount(0);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    let moves = 0;
    page.on('request', (request) => {
      if (request.url().endsWith('/move')) moves++;
    });
    // Nor does a group inside it offer "move inside"
    await handle(page, europe).hover();
    await page.mouse.down();
    await page.mouse.move(0, 0, { steps: 3 });
    await expect(page.getByTestId('drag-preview')).toBeVisible();
    await expect(group(page, europe).getByTestId('move-inside')).toHaveCount(0);
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await dragTo(page, handle(page, europe), () => group(page, racks).getByTestId('monitor-group-header'));
    await expect(group(page, europe).getByRole('region', { name: racks })).toBeVisible();
    expect(moves).toBe(0);

    await chooseFromMenu(page, europe, 'Pause all');
    await page.getByRole('alertdialog').getByRole('button', { name: 'Pause all' }).click();
    const card = page.getByTestId('monitor-card').filter({ hasText: website });
    await expect(card).toContainText('Paused');
    await expect(toggle(page, europe)).toContainText('Nothing running');

    await chooseFromMenu(page, europe, /^Resume all/);
    await expect(card).not.toContainText('Paused');
    await expect(toggle(page, europe)).not.toContainText('Nothing running');

    // Out of its parent by menu
    await page.getByRole('button', { name: `Actions for ${berlin}`, exact: true }).click();
    await page.getByRole('menuitem', { name: 'Move to' }).click();
    await page.getByRole('menuitem', { name: 'Top level' }).click();
    await expect(group(page, europe).getByRole('region', { name: berlin })).toHaveCount(0);
    await expect(group(page, berlin).getByRole('region', { name: racks })).toBeVisible();

    // And out of its parent by drag, below the list, even with no monitor there
    saved = moved(page);
    await dragTo(page, handle(page, racks), () => ungrouped(page).getByText('Drop here to take it out of its group'));
    await saved;
    await expect(group(page, berlin).getByRole('region', { name: racks })).toHaveCount(0);
    await expect(group(page, racks)).toBeVisible();
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test('a drop goes into the group under the pointer when the list shifts during the drag', async ({ page }) => {
  const id = randomID();
  const [europe, website] = [`Europe ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    await createGroup(api, europe);
    await createGroup(api, `Berlin ${id}`);
    monitors.push((await createHTTPMonitor(api, website, targetURL(id), { active: false })).id);
    await page.goto('/monitors');
    await editGroups(page);
    const saved = moved(page);
    // What the list shows above Europe grows by about a group once the drag is under way
    await dragTo(page, handle(page, website), () => group(page, europe).getByTestId('monitor-group-header'), () =>
      page
        .getByTestId('monitor-group')
        .first()
        .evaluate((first) => {
          const added = document.createElement('div');
          added.style.height = '90px';
          first.before(added);
        }),
    );
    await saved;
    await expect(namesIn(group(page, europe))).toHaveText([website]);
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test('the monitor form sets the group, an edit changes it and a clone keeps it', async ({ page }) => {
  const id = randomID();
  const [europe, berlin, website] = [`Europe ${id}`, `Berlin ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  const field = page.getByRole('combobox', { name: 'Group', exact: true });
  const choose = async (option: string) => {
    await field.click();
    await page.getByRole('option', { name: option, exact: true }).click();
    await expect(field).toHaveText(option);
  };
  const submit = async (button: 'Create' | 'Update') => {
    await page.getByRole('button', { name: button, exact: true }).click();
    await expect(page).toHaveURL(/\/monitors\/(?!new$)[0-9a-f-]+$/);
    return page.url().split('/').pop()!;
  };
  try {
    await createGroup(api, berlin, await createGroup(api, europe));
    await page.goto('/monitors/new');
    await page.locator('input[name="name"]').fill(website);
    await page.locator('input[name="url"]').fill(targetURL(id));
    await choose(`${europe} / ${berlin}`);
    monitors.push(await submit('Create'));

    await page.getByRole('button', { name: 'Clone' }).click();
    await expect(field).toHaveText(`${europe} / ${berlin}`);
    monitors.push(await submit('Create'));
    await page.goto('/monitors');
    await expect(namesIn(group(page, berlin))).toHaveText([`${website} Copy`, website]);

    await page.goto(`/monitors/${monitors[0]}/edit`);
    await expect(field).toHaveText(`${europe} / ${berlin}`);
    await choose('No group');
    await submit('Update');
    await page.goto('/monitors');
    await expect(namesIn(group(page, berlin))).toHaveText([`${website} Copy`]);
    await expect(ungrouped(page).getByRole('heading', { name: website, exact: true })).toBeVisible();
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test("a maintenance window takes a group's monitors, inner groups included", async ({ page }) => {
  const id = randomID();
  const [europe, berlin, website, rack] = [`Europe ${id}`, `Berlin ${id}`, `Website ${id}`, `Rack ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    const europeId = await createGroup(api, europe);
    const berlinId = await createGroup(api, berlin, europeId);
    for (const [name, groupId] of [[website, europeId], [rack, berlinId]]) {
      const monitor = await createHTTPMonitor(api, name, targetURL(id), { active: false });
      monitors.push(monitor.id);
      await api.patch(`monitors/${monitor.id}`, { data: { group_id: groupId } });
    }

    await page.goto('/maintenances/new');
    await expect(page.getByText(website)).toHaveCount(0);
    await page.getByRole('combobox', { name: "Add a group's monitors" }).click();
    await page.getByRole('option', { name: europe, exact: true }).click();
    await expect(page.getByText(website)).toBeVisible();
    await expect(page.getByText(rack)).toBeVisible();
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test('an answer closes only the dialog that asked, and focus goes back to the menu', async ({ page }) => {
  const id = randomID();
  const [europe, berlin] = [`Europe ${id}`, `Berlin ${id}`];
  const api = await adminAPI(page);
  try {
    const europeId = await createGroup(api, europe);
    await createGroup(api, berlin);
    await page.goto('/monitors');
    await expect(group(page, berlin)).toBeVisible();
    await editGroups(page);

    // The first rename is answered only once another dialog is open
    let answer = () => {};
    const held = new Promise<void>((resolve) => (answer = resolve));
    await page.route(`**/monitor-groups/${europeId}`, async (route) => {
      await held;
      await route.continue();
    });
    await chooseFromMenu(page, europe, 'Rename');
    const name = page.getByRole('textbox', { name: 'Group name' });
    await name.fill(`Europa ${id}`);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await page.getByRole('button', { name: 'Cancel' }).click();
    await chooseFromMenu(page, berlin, 'Rename');
    await name.fill('Half typed');
    answer();
    await expect(page.getByTestId('monitor-group-header').getByText(`Europa ${id}`)).toBeAttached();
    await expect(name).toHaveValue('Half typed');

    await page.keyboard.press('Escape');
    await expect(name).toBeHidden();
    await expect(page.getByRole('button', { name: `Actions for ${berlin}`, exact: true })).toBeFocused();
    await chooseFromMenu(page, berlin, 'Delete');
    await page.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByRole('button', { name: `Actions for ${berlin}`, exact: true })).toBeFocused();
    // Its menu button goes with the group, so the focus goes to a button that stays
    await chooseFromMenu(page, berlin, 'Delete');
    await page.getByRole('button', { name: 'Delete', exact: true }).click();
    await expect(group(page, berlin)).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'New group', exact: true })).toBeFocused();
  } finally {
    await cleanUp(api, id, []);
  }
});

test("a group whose monitors can't be read says so and offers to try again", async ({ page }) => {
  const id = randomID();
  const [europe, website] = [`Europe ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    const europeId = await createGroup(api, europe);
    const monitor = await createHTTPMonitor(api, website, targetURL(id));
    monitors.push(monitor.id);
    await api.patch(`monitors/${monitor.id}`, { data: { group_id: europeId } });
    const list = (url: URL) => url.searchParams.get('group_id') === europeId;
    await page.route(list, (route) => route.fulfill({ status: 500, json: {} }));
    await page.goto('/monitors');

    const retry = group(page, europe).getByRole('alert').getByRole('button', { name: 'Retry' });
    await expect(retry).toBeVisible();
    await expect(group(page, europe).getByText('No monitors in this group')).toBeHidden();
    await page.unroute(list);
    await retry.click();
    await expect(namesIn(group(page, europe))).toHaveText([website]);
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test("a next page of monitors that can't be read is asked for again only by the user", async ({ page }) => {
  const id = randomID();
  const europe = `Europe ${id}`;
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    const europeId = await createGroup(api, europe);
    for (let i = 0; i < 21; i++) {
      const monitor = await createHTTPMonitor(api, `Website ${i} ${id}`, targetURL(id), { active: false });
      monitors.push(monitor.id);
      await api.patch(`monitors/${monitor.id}`, { data: { group_id: europeId } });
    }
    const nextPage = (url: URL) => url.searchParams.get('group_id') === europeId && url.searchParams.get('page') === '1';
    let reads = 0;
    await page.route(nextPage, (route) => {
      reads++;
      return route.fulfill({ status: 500, json: {} });
    });
    await page.goto('/monitors');
    await expect(namesIn(group(page, europe))).toHaveCount(20);
    await namesIn(group(page, europe)).last().scrollIntoViewIfNeeded();
    const retry = group(page, europe).getByRole('alert').getByRole('button', { name: 'Retry' });
    await retry.scrollIntoViewIfNeeded();
    await expect(retry).toBeInViewport();
    await page.waitForTimeout(1000);
    expect(reads).toBe(1);

    await page.unroute(nextPage);
    await retry.click();
    await expect(namesIn(group(page, europe))).toHaveCount(21);
    await expect(retry).toBeHidden();
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test('a move that is saved after the edit form was opened keeps what was typed there', async ({ page }) => {
  const id = randomID();
  const [europe, website] = [`Europe ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    await createGroup(api, europe);
    const monitor = await createHTTPMonitor(api, website, targetURL(id), { active: false });
    monitors.push(monitor.id);
    let answer = () => {};
    const held = new Promise<void>((resolve) => (answer = resolve));
    await page.route(`**/monitors/${monitor.id}/move`, async (route) => {
      await held;
      await route.continue();
    });
    await page.goto('/monitors');
    await editGroups(page);
    await dragTo(page, handle(page, website), () => group(page, europe).getByTestId('monitor-group-header'));
    await expect(namesIn(group(page, europe))).toHaveText([website]);

    // dnd-kit swallows clicks for 50 ms after a drop
    await page.waitForTimeout(100);
    await namesIn(group(page, europe)).click();
    await page.getByRole('button', { name: 'Edit' }).click();
    const name = page.locator('input[name="name"]');
    await expect(name).toHaveValue(website);
    await name.fill('Half typed');
    answer();
    await expect(page.getByRole('combobox', { name: 'Group', exact: true })).toHaveText(europe);
    await expect(name).toHaveValue('Half typed');
  } finally {
    await cleanUp(api, id, monitors);
  }
});

test("a group's status follows live results without a reload", async ({ page, request }) => {
  test.setTimeout(120_000);
  const id = randomID();
  const [name, website] = [`Status ${id}`, `Website ${id}`];
  const api = await adminAPI(page);
  const monitors: string[] = [];
  try {
    const groupId = await createGroup(api, name);
    await setTargetStatus(request, id, 200);
    const monitor = await createHTTPMonitor(api, website, targetURL(id));
    monitors.push(monitor.id);
    await api.patch(`monitors/${monitor.id}`, { data: { group_id: groupId } });
    await openLive(page, '/monitors', WORKSPACE_ROOM);
    await expect(toggle(page, name)).toContainText('Up', { timeout: 60_000 });

    await setTargetStatus(request, id, 500);
    await expect(toggle(page, name)).toContainText('Down', { timeout: 60_000 });
  } finally {
    await cleanUp(api, id, monitors);
  }
});
