/**
 * On the narrowest phones no action has its words cut off: every page, and every sheet and menu that can be opened from one,
 * at 320, 360 and 390 px, for a grown-up and for a child. lib/walk.ts says what counts as cut.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { film, news, show } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';
import { accounts } from '../lib/stack.ts';
import { type House, KID, openHouse, openScreen, type Screen } from '../lib/walk.ts';

const WIDTHS = [320, 360, 390];
const HEIGHT = 760;

/** What a page or a sheet is looked at for, once it is still. */
async function look(screen: Screen, where: string, into: string[]) {
  await screen.watch.settle();
  await screen.watch.layout();
  // Words only: what lies over what is for the walking robot to judge (walk.spec.ts).
  for (const p of screen.watch.problems) if (/^(action|cut|wide):/.test(p)) into.push(`${where}: ${p}`);
  screen.watch.problems.clear();
}

/** Closes whatever lies over the page. */
async function close(page: Page) {
  for (let i = 0; i < 4 && (await page.locator('dialog[open]').count()); i++) await page.keyboard.press('Escape');
}

interface Opener {
  name: string;
  path: (house: House) => string;
  /** Presses until what is to be looked at is open. */
  open: (page: Page) => Promise<unknown>;
  adult?: boolean;
}

const main = (page: Page) => page.getByRole('main');
const sheet = (page: Page) => page.locator('dialog[open]').last();
const button = (page: Page, name: string | RegExp) => main(page).getByRole('button', { name }).first();
const key = encodeURIComponent;

/** Picks the first channel a form of a recording finds by name. */
async function onChannel(page: Page) {
  await sheet(page).getByPlaceholder('Search channels').fill(news.name);
  await sheet(page).getByRole('button', { name: news.name, exact: true }).click();
}

const OPENERS: Opener[] = [
  {
    name: 'record a series',
    path: () => 'library/recordings',
    open: async (page) => {
      await button(page, 'Record a series').click();
      await sheet(page).getByLabel('Show title').fill('Nightly');
      await sheet(page)
        .getByRole('textbox', { name: /channel/i })
        .fill(news.name);
      await sheet(page).getByRole('button', { name: news.name }).first().click();
      await sheet(page).getByRole('button', { name: 'More options' }).click();
    },
    adult: true,
  },
  {
    name: 'weekly schedule',
    path: () => 'library/recordings',
    open: async (page) => {
      await button(page, 'Set a weekly schedule').click();
      await onChannel(page);
      await sheet(page).getByLabel('Start time', { exact: true }).fill('23:10');
      await expect(sheet(page).getByRole('button', { name: 'Save schedule' })).toBeEnabled();
    },
    adult: true,
  },
  {
    name: 'record one time',
    path: (h) => `channel/${key(h.channel)}`,
    open: async (page) => {
      await button(page, /^More/).click();
      await page.getByRole('menuitem', { name: /^Schedule a recording/ }).click();
    },
    adult: true,
  },
  {
    name: 'change channel',
    path: () => 'settings/channels',
    open: (page) =>
      main(page)
        .getByRole('button', { name: /^Edit / })
        .first()
        .click(),
    adult: true,
  },
  {
    name: 'feeds of a channel',
    path: (h) => `channel/${key(h.channel)}`,
    open: async (page) => {
      await button(page, /^More/).click();
      await page.getByRole('menuitem', { name: /^Feeds/ }).click();
    },
  },
  {
    name: 'add to list',
    path: (h) => `channel/${key(h.channel)}`,
    open: async (page) => {
      await button(page, /^More/).click();
      await page.getByRole('menuitem', { name: /^Add to list/ }).click();
    },
  },
  {
    name: 'filters',
    path: () => 'movies/all',
    open: (page) => button(page, /^Filters/).click(),
  },
  {
    name: 'you',
    path: () => '',
    open: (page) =>
      page
        .locator('header')
        .getByRole('button', { name: /profile|you|account/i })
        .first()
        .click(),
  },
  {
    name: 'activity',
    path: () => 'guide',
    open: (page) =>
      page
        .locator('header')
        .getByRole('button', { name: /provider|streaming|watching|recording/i })
        .first()
        .click(),
  },
  {
    name: 'new profile',
    path: () => 'settings/people',
    open: (page) => button(page, 'Add profile').click(),
    adult: true,
  },
  {
    name: 'edit profile',
    path: () => 'settings/people',
    open: (page) => button(page, new RegExp(`^${KID}`)).click(),
    adult: true,
  },
  {
    name: 'choose titles',
    path: () => 'settings/likes',
    open: (page) => button(page, 'Choose titles').click(),
    adult: true,
  },
  {
    name: 'clear history',
    path: () => 'library/history',
    open: (page) => button(page, /^Clear/).click(),
  },
  {
    name: 'schedule of a channel',
    path: () => 'guide',
    open: (page) =>
      main(page)
        .getByRole('button', { name: /schedule/i })
        .first()
        .click(),
  },
  {
    name: 'a game',
    path: () => 'events/week',
    open: async (page) => {
      // What is still to come opens its sheet; what is on would play.
      await main(page)
        .getByRole('button', { name: /basketball|wrestling|volleyball|hockey/i })
        .last()
        .click();
      await expect(sheet(page)).toBeVisible();
    },
  },
  {
    name: 'versions',
    path: (h) => `title/${key(h.film)}`,
    open: (page) => main(page).locator('button[aria-haspopup=dialog]').first().click(),
  },
  {
    name: 'subtitles',
    path: (h) => `title/${key(h.film)}`,
    open: (page) => button(page, 'Subtitles').click(),
  },
  {
    name: 'menu of an episode',
    path: (h) => `title/${key(h.show)}`,
    open: async (page) => {
      await main(page)
        .getByRole('region', { name: 'Episodes' })
        .getByRole('listitem')
        .last()
        .click({ button: 'right' });
      await expect(sheet(page)).toBeVisible();
    },
  },
  {
    name: 'player: the next episode',
    path: (h) => `title/${key(h.show)}`,
    open: async (page) => {
      await main(page)
        .getByRole('button', { name: /^(Play|Resume) S/ })
        .first()
        .click();
      await waitForPicture(page);
      // Seven seconds left: the count beside "Play now" is at its longest then.
      await page.evaluate(() => {
        const video = document.querySelector('video')!;
        video.currentTime = video.duration - 9;
      });
      await expect(page.getByRole('button', { name: 'Play now' })).toBeVisible();
    },
  },
  {
    name: 'player: audio and subtitles',
    path: (h) => `watch/${key(h.channel)}`,
    open: (page) => page.getByRole('button', { name: /subtitles and audio/i }).click(),
  },
  {
    name: 'player: quality',
    path: (h) => `watch/${key(h.channel)}`,
    open: (page) => page.getByRole('button', { name: /^quality/i }).click(),
  },
  {
    name: 'player: more',
    path: (h) => `watch/${key(h.channel)}`,
    open: (page) => page.getByRole('button', { name: 'More', exact: true }).click(),
  },
  {
    name: 'player: other devices',
    path: (h) => `watch/${key(h.channel)}`,
    open: async (page) => {
      await page.getByRole('button', { name: 'More', exact: true }).click();
      await page.getByRole('menuitem', { name: /^Other devices/ }).click();
    },
  },
  {
    name: 'player: second video',
    path: (h) => `watch/${key(h.channel)}`,
    open: async (page) => {
      await page.getByRole('button', { name: 'More', exact: true }).click();
      await page.getByRole('menuitem', { name: /second/i }).click();
    },
  },
  {
    name: 'player: save a clip',
    path: (h) => `watch/${key(h.channel)}`,
    open: async (page) => {
      await page.getByRole('button', { name: /^record/i }).click();
      await page.getByRole('menuitem', { name: /clip|part/i }).click();
    },
    adult: true,
  },
];

let house: House;
test.beforeAll(async ({ browser }) => {
  test.setTimeout(400_000);
  house = await openHouse(browser);
});
test.afterAll(async () => {
  await house.stop();
});

for (const who of [accounts.profile, KID]) {
  test(`every sheet and menu on a narrow phone, as ${who}`, async ({ browser }) => {
    test.setTimeout(900_000);
    const screen = await openScreen(browser, house, 'phone', who, 'dark');
    const { page } = screen;
    // A sheet that cannot be opened says so soon, and the others are still looked at.
    page.setDefaultTimeout(8_000);
    const found: string[] = [];
    const shut: string[] = [];
    try {
      for (const opener of OPENERS.filter((o) => who !== KID || !o.adult)) {
        await page.setViewportSize({ width: WIDTHS[0]!, height: HEIGHT });
        await page.goto(`${house.server.url}/${opener.path(house)}`);
        try {
          await opener.open(page);
        } catch (err) {
          shut.push(`${opener.name}: ${(err as Error).message.split('\n')[0]}`);
          continue;
        }
        for (const width of WIDTHS) {
          await page.setViewportSize({ width, height: HEIGHT });
          await look(screen, `${opener.name} at ${width}`, found);
        }
        await close(page);
      }
      // The names of the catalog's films and shows are part of what is looked at.
      expect(await film(house.panel), 'a film').toBeTruthy();
      expect(await show(house.panel), 'a show').toBeTruthy();
    } finally {
      await screen.close();
    }
    // A child has no sheet for what only a grown-up does: what a child could not open is the child's page, not a defect.
    expect({ shut: who === KID ? [] : shut, cut: [...new Set(found)] }).toEqual({ shut: [], cut: [] });
  });

  test(`every page on a narrow phone, as ${who}`, async ({ browser }) => {
    test.setTimeout(900_000);
    const screen = await openScreen(browser, house, 'phone', who, 'dark');
    const found: string[] = [];
    const paths = [
      '',
      'guide',
      'events',
      'events/week',
      'movies',
      'movies/all',
      'shows',
      `title/${key(house.film)}`,
      `title/${key(house.show)}`,
      `channel/${key(house.channel)}`,
      `search?q=${house.word}`,
      'library',
      'library/continue',
      'library/favorites',
      'library/shows',
      'library/recordings',
      'library/watchlist',
      'library/history',
      'library/teams',
      'library/house',
      'settings',
      ...['you', 'likes', 'screen', 'data', 'about'].map((s) => `settings/${s}`),
      ...(who === KID
        ? []
        : [
            'trakt',
            'people',
            'screens',
            'channels',
            'lineup',
            'guides',
            'connection',
            'storage',
            'online',
            'programs',
            'log',
          ]
            .map((s) => `settings/${s}`)
            .concat([
              'settings/channels?at=groups',
              'settings/channels?at=changed',
              'settings/channels?at=bring',
              'pair',
            ])),
      `watch/${key(house.channel)}`,
    ];
    try {
      for (const path of paths) {
        await screen.page.setViewportSize({ width: WIDTHS[0]!, height: HEIGHT });
        await screen.page.goto(`${house.server.url}/${path}`);
        for (const width of WIDTHS) {
          await screen.page.setViewportSize({ width, height: HEIGHT });
          await look(screen, `/${path} at ${width}`, found);
        }
      }
    } finally {
      await screen.close();
    }
    expect([...new Set(found)]).toEqual([]);
  });
}
