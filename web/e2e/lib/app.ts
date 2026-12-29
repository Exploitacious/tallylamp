/**
 * The app as a person uses it. Locators follow the words and keys in
 * docs/DESIGN.md and docs/LINE.md and use roles, never class names; where the
 * built app names something differently, change it here only.
 */
import { expect, type Locator, type Page } from '@playwright/test';
import { accounts } from './stack.ts';
import { waitForPicture } from './picture.ts';
import { literal } from './catalog.ts';
import { frame, nav } from './words.ts';

interface Boot {
  state: string;
  profile?: { id: string; name: string };
  profiles?: { id: string; name: string }[];
}

export class App {
  readonly page: Page;
  readonly url: string;

  constructor(page: Page, url: string) {
    this.page = page;
    this.url = url;
  }

  /** One request to the server, as this browser. */
  async api<T>(method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, data?: unknown): Promise<T> {
    const res = await this.page.context().request.fetch(`${this.url}/api/${path}`, {
      method,
      headers: { Origin: this.url },
      ...(method === 'GET' ? {} : { data: data ?? {} }),
    });
    const text = await res.text();
    expect(res.ok(), `${method} ${path}: ${res.status()} ${text}`).toBe(true);
    return (text ? JSON.parse(text) : undefined) as T;
  }

  /** Sign this browser in as the household and pick somebody, then open Home. */
  async signIn(screen = 'Desk', kind = 'desktop', profile = accounts.profile) {
    let boot = await this.api<Boot>('POST', 'signin', { password: accounts.password, screen, kind });
    if (boot.profile?.name !== profile) {
      const id = boot.profiles?.find((p) => p.name === profile)?.id;
      expect(id, `nobody is called ${profile}`).toBeTruthy();
      boot = await this.api<Boot>('POST', 'profile', { id });
    }
    expect(boot.state).toBe('ready');
    await this.ready();
    await this.page.goto(this.url);
    await expect(this.page.getByRole('main')).toBeVisible();
  }

  /** Wait until the server has the catalog. */
  async ready() {
    await expect
      .poll(async () => (await this.api<{ catalog: { state: string } }>('GET', 'boot')).catalog.state, {
        message: 'the catalog never became ready',
        timeout: 60_000,
      })
      .toBe('ready');
  }

  nav(place: (typeof nav)[keyof typeof nav]): Locator {
    return this.page.getByRole('navigation').getByRole('link', { name: place, exact: true }).first();
  }

  /**
   * A menu or sheet that closed takes its entry in the history with it a moment later, and a page asked for in that
   * moment, by its address or by a reload, is cancelled by it (net::ERR_ABORTED): wait for that first.
   */
  async settled() {
    await expect
      .poll(
        () => this.page.evaluate(() => (history.state as { layer?: number } | null)?.layer ?? 0),
        'a menu or sheet is still open',
      )
      .toBe(0);
  }

  /** A page by its address. */
  async visit(path: string) {
    await this.settled();
    await this.page.goto(`${this.url}/${path}`);
  }

  /** Adds somebody to the household. Once there is a child, the grown-up here gets a PIN, as the app would ask. */
  async addPerson(name: string, kind: 'adult' | 'kid' = 'adult', sees?: 'kids' | 'family') {
    if (kind === 'kid') {
      const { profile } = await this.api<Boot>('GET', 'boot');
      await this.api('PUT', `profiles/${profile!.id}`, {
        name: profile!.name,
        kind: 'adult',
        color: 'news',
        pin: '2468',
      });
    }
    await this.api('POST', 'profiles', { name, kind, color: 'kids', ...(sees ? { sees } : {}) });
  }

  // ---- search ----

  get searchPanel(): Locator {
    return this.page.getByRole('dialog', { name: frame.search });
  }

  async search(query: string) {
    // A page that has just loaded, or loads itself anew for another person, does not listen yet: the key is pressed until the field is there.
    const box = this.searchPanel.getByRole('searchbox');
    await expect(async () => {
      if (!(await box.isVisible())) await this.page.keyboard.press('/');
      await expect(box).toBeVisible({ timeout: 2_000 });
    }).toPass();
    await box.fill(query);
  }

  /** The best answer, once it is about what was typed. */
  best(name: string): Locator {
    return this.searchPanel.getByRole('region', { name: frame.bestAnswer }).filter({ hasText: literal(name) });
  }

  /** Search and press Enter, which does what the best answer's first button says: plays, or opens a show nobody has started. */
  async enter(query: string) {
    await this.search(query);
    await expect(this.best(query)).toBeVisible();
    await this.page.keyboard.press('Enter');
  }

  /** Search and open the page of the best answer. */
  async open(query: string) {
    await this.search(query);
    await expect(this.best(query)).toBeVisible();
    await this.page.keyboard.press('Shift+Enter');
    await expect(this.page.getByRole('main').getByRole('heading', { level: 1, name: literal(query) })).toBeVisible();
  }

  /** Where the title page says somebody is in the title it shows, in seconds; undefined when they are nowhere. */
  async placeHere(): Promise<number | undefined> {
    const key = new URL(this.page.url()).pathname.split('/').pop()!;
    const page = await this.api<{ resume?: { progress?: { pos: number } } }>('GET', `titles/${key}`);
    return page.resume?.progress?.pos;
  }

  /** The bar of the player. */
  get bar(): Locator {
    return this.page.getByRole('slider', { name: frame.place });
  }

  /** Tune a channel from search and wait for the picture. */
  async watch(channel: string) {
    await this.enter(channel);
    return waitForPicture(this.page);
  }

  // ---- things on the page ----

  /** In the page, not in the bar above it. */
  button(name: string | RegExp): Locator {
    return this.page.getByRole('button', { name }).first();
  }

  /** The question of who gets the line, or another sheet. */
  get sheet(): Locator {
    return this.page.locator('dialog[open]').last();
  }

  /** Presses one of the choices in the sheet. */
  async choose(option: string | RegExp) {
    await this.sheet.getByRole('button', { name: option }).click();
  }

  /** A question put to this screen by somebody else. */
  get question(): Locator {
    return this.page.getByRole('alertdialog');
  }

  says(text: string | RegExp): Locator {
    return this.page.getByText(text).first();
  }

  /** Keys from docs/DESIGN.md: K play or pause, J back, L ahead, N next, B favorite, R record. */
  async key(k: string) {
    await this.page.keyboard.press(k);
  }

  /** Show the controls, which a pointer that moves does. */
  async wake() {
    await this.page.mouse.move(500, 300);
    await this.page.mouse.move(520, 320, { steps: 3 });
  }

  /** The picture in the corner, while the player page is closed. */
  get small(): Locator {
    return this.page.getByRole('region', { name: frame.smallPlayer });
  }

  /** Leave the player: the picture goes on in the corner, so close that too. */
  async close() {
    await this.page.keyboard.press('Escape');
    await this.small.hover();
    await this.small.getByRole('button', { name: frame.stop, exact: true }).click();
    await expect
      .poll(async () => this.page.evaluate(() => [...document.querySelectorAll('video')].some((v) => !v.paused)))
      .toBe(false);
  }
}
