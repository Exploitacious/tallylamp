/** A household makes the channels its own: names, numbers, groups and locks, on one screen for every other. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { news, other } from '../lib/catalog.ts';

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
  await app.page.getByRole('button', { name: 'Change this channel' }).click();
  await app.sheet.getByLabel('Name').fill(mine);
  await app.sheet.getByLabel('Number').fill(String(had.number));
  await app.sheet.getByRole('button', { name: 'Save' }).click();
  await expect(app.says(`${other.name} had number ${had.number}. It has ${was.number} now.`)).toBeVisible();
  // The other screen shows it by itself.
  await expect(tv.page.getByText(mine, { exact: true }).first()).toBeVisible();
  await app.sheet.getByRole('button', { name: 'Done' }).click();
  await app.page.waitForTimeout(500); // the sheet's step in the browser's history is on its way out

  // A group for everybody, filled by choosing several.
  await app.page.goto(`${app.url}/settings/channels?at=groups-own`);
  await app.page.getByLabel('New group').fill('Mornings');
  await app.page.getByRole('button', { name: 'Make it' }).click();
  await expect(app.says(/Mornings is there for everybody/)).toBeVisible();
  await app.page.getByRole('tab', { name: 'Channels', exact: true }).click();
  const filter = app.page.getByLabel('Filter');
  for (const [words, name] of [
    [other.name, other.name],
    ['kitchen', mine],
  ] as const) {
    await filter.fill(words);
    await app.page.getByRole('checkbox', { name: new RegExp(name) }).click();
    await app.page.getByRole('button', { name: 'Copy to' }).click();
    await app.page.getByRole('menuitem', { name: /Mornings/ }).click();
    await expect(app.says('1 channel copied to Mornings.')).toBeVisible();
  }
  const groups = await tv.api<{ id: string; name: string; count: number }[]>('GET', 'scopes');
  expect(groups.find((g) => g.name === 'Mornings')).toMatchObject({ count: 2 });

  // Locked: on the shared screen it says so and nothing else, and a grown-up's PIN opens it.
  await filter.fill('kitchen');
  await app.page.getByRole('checkbox', { name: /Kitchen/ }).click();
  await app.page.getByRole('button', { name: 'More', exact: true }).last().click();
  await app.page.getByRole('menuitem', { name: 'Lock them' }).click();
  await expect(app.says('1 channel locked.')).toBeVisible();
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
  await expect(tv.says(/That PIN isn't right/)).toBeVisible();
  await pin('2468');
  await waitForPicture(tv.page);
  await tv.close();

  // And back to how the provider has it, in one press.
  await app.page.goto(`${app.url}/settings/channels?at=changed`);
  await app.page.getByRole('button', { name: 'Original' }).click();
  await expect(app.says(`${news.name} is as the provider has it again.`)).toBeVisible();
  const after = (await lineup()).channels;
  expect(after.find((c) => c.key === was.key)).toMatchObject({ name: news.name, number: was.number });
  expect(after.find((c) => c.key === had.key)!.number).toBe(had.number);
  expect(await row(tv)).toMatchObject({ programs: true });
});
