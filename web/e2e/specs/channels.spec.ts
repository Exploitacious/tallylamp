/** A household makes the channels its own: names, numbers, groups and locks, on one screen for every other. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { news, other } from '../lib/catalog.ts';
import { shaped } from '../lib/shape.ts';

const key = (name: string) => `c:us:${name.toLowerCase().replace(' ', '-')}`;
interface Rows {
  channels: { key: string; name: string; number: number; lock?: string }[];
  rows: unknown[][];
}

test('a household renames, moves, locks and unlocks a channel', async ({ app, otherScreen, panel }) => {
  const mine = 'Kitchen News 🌙';
  await app.addPerson('Theo', 'kid', 'family');
  const { screen } = await app.api<{ screen: { id: string } }>('GET', 'boot');
  await app.api('PUT', `screens/${screen.id}`, { trust: 'personal' }); // Sam's own: it asks for no PIN
  const tv = await otherScreen('Sofa', 'desktop', 'Theo');
  const lineup = () => app.api<Rows>('GET', 'guide?scope=mine&limit=100');
  const before = (await lineup()).channels;
  const was = before.find((c) => c.key === key(news.name))!;
  const had = before.find((c) => c.key === key(other.name))!;
  await tv.page.goto(`${tv.url}/guide`);
  await expect(tv.page.getByText(news.name, { exact: true }).first()).toBeVisible();

  // Another name, and a number that another channel has: that one is not left in the dark about it.
  await app.page.goto(`${app.url}/channel/${encodeURIComponent(was.key)}`);
  await app.page.getByRole('button', { name: 'Edit channel' }).click();
  await app.sheet.getByLabel('Name').fill(mine);
  await app.sheet.getByLabel('Number').fill(String(had.number));
  await app.sheet.getByLabel('Number').press('Enter');
  await expect(app.says(`${other.name} was number ${had.number}. It is now ${was.number}.`)).toBeVisible();
  // The other screen shows it by itself.
  await expect(tv.page.getByText(mine, { exact: true }).first()).toBeVisible();
  await app.sheet.getByRole('button', { name: 'Done' }).click();
  await app.page.waitForTimeout(500); // the sheet's step in the browser's history is on its way out

  // A group for everybody, filled by choosing several.
  await app.page.goto(`${app.url}/settings/channels?at=groups-own`);
  await app.page.getByLabel('New group').fill('Mornings');
  await app.page.getByRole('button', { name: 'Create group' }).click();
  await expect(app.says(/Created Mornings\./)).toBeVisible();
  await app.page.getByRole('tab', { name: 'Channels', exact: true }).click();
  const filter = app.page.getByLabel('Filter');
  for (const [words, name] of [
    [other.name, other.name],
    ['kitchen', mine],
  ] as const) {
    await filter.fill(words);
    await app.page.getByRole('checkbox', { name: new RegExp(name) }).click();
    await app.page.getByRole('button', { name: 'Add to' }).click();
    await app.page.getByRole('menuitem', { name: /Mornings/ }).click();
    await expect(app.says('Added 1 channel to Mornings.')).toBeVisible();
  }
  const groups = await tv.api<{ id: string; name: string; count: number }[]>('GET', 'scopes');
  expect(groups.find((g) => g.name === 'Mornings')).toMatchObject({ count: 2 });

  // Locked: on the shared screen it says so and nothing else, and a grown-up's PIN opens it.
  await filter.fill('kitchen');
  await app.page.getByRole('checkbox', { name: /Kitchen/ }).click();
  await app.page.getByRole('button', { name: 'More', exact: true }).last().click();
  await app.page.getByRole('menuitem', { name: 'Lock channels', exact: true }).click();
  await expect(app.says('Locked 1 channel.')).toBeVisible();
  const row = async (on: typeof app) => {
    const g = await on.api<Rows>('GET', 'guide?scope=mine&limit=100');
    const i = g.channels.findIndex((c) => c.key === was.key);
    return { lock: g.channels[i]!.lock, programs: g.rows[i]!.length > 0 };
  };
  expect(await row(tv)).toEqual({ lock: 'shut', programs: false });
  expect(await row(app)).toEqual({ lock: 'open', programs: true }); // Sam's own screen
  await tv.page.goto(tv.url);
  await tv.page.goto(`${tv.url}/watch/${encodeURIComponent(was.key)}`);
  await expect(tv.says(/This channel is locked/)).toBeVisible();
  expect(await panel.ours()).toEqual([]);
  const pin = async (digits: string) => {
    await tv.page.keyboard.type(digits);
    await tv.page.keyboard.press('Enter');
  };
  await pin('0000');
  await expect(tv.says(/Incorrect PIN/)).toBeVisible();
  await pin('2468');
  await waitForPicture(tv.page);
  await tv.close();

  // And back to how the provider has it, in one press.
  await app.page.goto(`${app.url}/settings/channels?at=changed`);
  await app.page.getByRole('button', { name: 'Restore defaults' }).click();
  await expect(app.says(`Restored the defaults of ${news.name}.`)).toBeVisible();
  // Undo gives the edit back whole, and it can be restored again.
  const named = async () => (await lineup()).channels.find((c) => c.key === was.key)!.name;
  await app.page.getByRole('button', { name: 'Undo' }).click();
  await expect.poll(named).not.toBe(news.name);
  await app.page.getByRole('button', { name: 'Restore defaults' }).click();
  await expect.poll(named).toBe(news.name);
  const after = (await lineup()).channels;
  expect(after.find((c) => c.key === was.key)).toMatchObject({ name: news.name, number: was.number });
  expect(after.find((c) => c.key === had.key)!.number).toBe(had.number);
  expect(await row(tv)).toMatchObject({ programs: true });
});

test('the list of channels says a new name, number and order at once, and keeps its place', async ({ app }) => {
  const { page } = app;
  const renamed = 'Lumen After Dark';
  await app.visit('settings/channels');
  const filter = page.getByLabel('Filter');
  await filter.fill(other.name);
  const edit = (name: string) => page.getByRole('button', { name: `Edit ${name}`, exact: true });
  const row = (name: string) => page.getByRole('checkbox', { name: new RegExp(name) });
  const list = page.getByRole('list', { name: 'Channels' });
  const inList = () => list.locator(':focus');
  // The sheet takes a moment to leave, and until then what is typed behind it is lost.
  const done = async () => {
    await app.sheet.getByRole('button', { name: 'Done' }).click();
    await expect(page.locator('dialog[open]')).toHaveCount(0);
  };
  // Its sheet begins with what is known of the channel, and a moment later with what the server says.
  const opens = async (name: string) => {
    await edit(name).click();
    await expect(app.sheet.getByLabel('Name')).toHaveValue(name);
  };
  await expect(list.getByRole('listitem')).toHaveCount(1); // the filter has answered

  await opens(other.name);
  await app.sheet.getByLabel('Name').fill(renamed);
  await done();
  await expect(row(renamed)).toBeVisible();
  await expect(edit(renamed)).toBeFocused();
  await expect(filter).toHaveValue(other.name);

  await opens(renamed);
  await app.sheet.getByLabel('Number').fill('9503');
  await done();
  await expect(row(renamed)).toContainText('9503');
  await expect(inList()).toHaveCount(1); // where it was, whichever channel stands there now

  await opens(renamed);
  await app.sheet.getByRole('button', { name: 'Reset to provider default' }).click();
  await expect(app.says(`${other.name} is back to the provider's settings.`)).toBeVisible();
  await done();
  await expect(row(renamed)).toHaveCount(0);
  await expect(row(other.name)).toBeVisible();
  await expect(row(other.name)).not.toContainText('9503');

  // Renamed out of what the filter asks for: the row goes, and the focus stays in the list, then on the filter.
  await app.api('PUT', `channels/${encodeURIComponent(key(other.name))}`, { name: 'Quillfeather One' });
  await app.api('PUT', `channels/${encodeURIComponent(key(news.name))}`, { name: 'Quillfeather Two' });
  await filter.fill('Quillfeather');
  await expect(list.getByRole('listitem')).toHaveCount(2);
  await opens('Quillfeather One');
  await app.sheet.getByLabel('Name').fill('Night Shift');
  await done();
  await expect(list.getByRole('listitem')).toHaveCount(1);
  await expect(inList()).toHaveCount(1);
  await expect(filter).toHaveValue('Quillfeather');
  await opens('Quillfeather Two');
  await app.sheet.getByLabel('Name').fill('Day Shift');
  await done();
  await expect(list.getByRole('listitem')).toHaveCount(0);
  await expect(filter).toBeFocused();

  // The first of all of them gets a number far down: another one stands first.
  await filter.fill('');
  const first = list.getByRole('listitem').first();
  const was = (await first.getByRole('checkbox').textContent())!;
  await first.getByRole('button', { name: /^Edit / }).click();
  await app.sheet.getByLabel('Number').fill('9504');
  await done();
  await expect(first.getByRole('checkbox')).not.toHaveText(was);
});

// The list over the picture keeps the pages it loaded: what somebody hid on another device leaves it too.
test('a channel hidden on another device leaves the list over the picture', async ({ app, otherScreen }) => {
  const phone = await otherScreen('Phone', 'phone');
  await app.watch(news.name);
  await app.key('g'); // docs/DESIGN.md: G channels
  const strip = app.page.getByRole('region', { name: 'Channels', exact: true });
  await strip.getByLabel('Filter channels').fill(other.name);
  await expect(strip.getByRole('listitem')).toHaveCount(1); // the filter has answered
  await phone.api('PUT', 'hidden', { keys: [key(other.name)], hidden: true });
  await expect(strip.getByText('No matching channels')).toBeVisible();
});

// A screen that asks every time opens the one thing somebody pressed, and nothing else: also a recording, which goes by a number.
test('the PIN on a shared screen lets through what was pressed', async ({ app }) => {
  await app.addPerson('Theo', 'kid', 'family');
  const now = Math.floor(Date.now() / 1000);
  const add = (title: string, hours: number) =>
    app.api('POST', 'recordings', {
      channel: key(news.name),
      start: now + hours * 3600,
      stop: now + (hours + 1) * 3600,
      title,
    });
  await add('Night Watch', 2);
  await add('Late Watch', 5);
  await app.api('POST', 'channels/edit', { keys: [key(news.name)], set: { locked: true } });
  await app.page.goto(`${app.url}/library/recordings`);
  const row = app.page.locator('button[data-fk^="r:"]'); // a press opens its menu
  await expect(row).toHaveCount(2);
  await expect(row.first()).toContainText('Locked');
  await expect(app.page.getByText(/Night Watch|Late Watch/)).toHaveCount(0);
  const press = async (which: number, what: string) => {
    await row.nth(which).click();
    await app.page.getByRole('menuitem', { name: what }).click();
  };
  const pin = async () => {
    await expect(app.says(/This channel is locked/)).toBeVisible();
    await app.page.keyboard.type('2468');
    await app.page.keyboard.press('Enter');
  };
  // Done at once: the server refuses it, says what the PIN is for, and lets it through.
  await press(0, 'Record even if someone is watching');
  await pin();
  await expect(app.says(/Stops what viewers in Tallylamp are watching/)).toBeVisible();
  await expect(app.page.getByText('Night Watch').first()).toBeVisible();
  await expect(app.page.getByText('Late Watch')).toHaveCount(0); // the PIN was for the other one
  // Done when the chance to undo has passed: the pad comes at the press, and never after it.
  await press(1, 'Cancel recording');
  await pin();
  await expect(app.says(`Something on ${news.name} won't be recorded.`)).toBeVisible();
  await expect
    .poll(
      async () =>
        (await app.api<{ card: { title: string }; must?: boolean }[]>('GET', 'recordings')).map((r) => r.must),
      { timeout: 15_000 },
    )
    .toEqual([true]);
  await expect(app.says(/This channel is locked/)).toHaveCount(0);
});

test('"Add to favorites" in an open guide menu adds, also when another device has added it since', async ({
  app,
  otherScreen,
}) => {
  const channel = key(news.name);
  const favorites = async () =>
    (await app.api<{ favorites?: { key: string }[] }>('GET', 'library')).favorites?.map((c) => c.key) ?? [];
  await app.visit(`guide?q=${encodeURIComponent(news.name)}`);
  const reader = app.page.getByRole('region', { name: 'About the program' });
  await reader.getByRole('button', { name: 'More', exact: true }).click();
  const offered = app.page.getByRole('menuitem', { name: 'Add to favorites' });
  await expect(offered).toBeVisible();

  const told = app.page.waitForResponse((r) => r.url().endsWith('/api/library'));
  const phone = await otherScreen('Phone', 'phone');
  await phone.api('PUT', `favorites/${channel}`);
  await told;
  await offered.click();
  await expect.poll(favorites).toEqual([channel]);
  await app.page.waitForTimeout(500);
  expect(await favorites()).toEqual([channel]);
});

// Under one another the buttons for a selection fill a small phone at large text: they must not stay over the list.
test('a selection leaves the list in sight at large text, and one can be taken out of all', async ({
  browser,
  app,
  mistakes,
}) => {
  const page = await shaped(browser, app, { width: 320, height: 640, text: 32, touch: true }, mistakes);
  await page.goto(`${app.url}/settings/channels`);
  await page.getByRole('button', { name: /^Select all/ }).click();
  const row = page.getByRole('checkbox', { name: new RegExp(news.name) });
  await row.scrollIntoViewIfNeeded();
  await row.click({ timeout: 5000 });
  await expect(row).not.toBeChecked();
});
