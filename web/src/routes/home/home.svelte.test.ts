import type { Window } from 'happy-dom';
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { data, marks, type Home } from '../../lib/api';
import { watchFocus } from '../../lib/focus/engine';
import Page from '../Home.svelte';

// happy-dom really asks localhost:3000 for what the app asks its server, and whatever answers there would be part of the test.
// Nobody answers here, also after a test: what is asked again later must find the same. Anything that gets past is counted.
const nobody = async () => new Response('{}', { status: 503 });
const out: string[] = [];
(window as unknown as Window).happyDOM.settings.fetch.interceptor = {
  beforeAsyncRequest: async ({ request }) => {
    out.push(request.url);
    throw new Error('a test asks no real server');
  },
};
vi.stubGlobal('fetch', nobody);
afterAll(() => expect(out).toEqual([]));

const later = 4_000_000_000;
const card = (title: string, about?: string) => ({
  key: `c:us:${title}`,
  kind: 'program',
  title,
  starts: later,
  ...(about ? { about } : {}),
});
const answer = (id: string, ...titles: string[]): Home => ({
  rows: [{ id, title: id, shape: 'event', cards: titles.map((t) => card(t, `s:${t}`)) }],
});
const rects = HTMLElement.prototype.getClientRects;
let stop: () => void;

beforeEach(() => {
  HTMLElement.prototype.getClientRects = () => [new DOMRect()] as unknown as DOMRectList;
  document.body.innerHTML = '<main></main>';
  stop = watchFocus();
});
afterEach(() => {
  stop();
  HTMLElement.prototype.getClientRects = rects;
});

async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 30));
  }
}
const said = () => [...document.querySelectorAll('[data-item] .sides')].map((e) => e.textContent?.trim()).join(' ');

async function open(first: Home) {
  data.home().put(first);
  const page = mount(Page, { target: document.querySelector('main')! });
  await settle();
  return () => void unmount(page);
}

describe('Home', () => {
  it('takes away what somebody says no to, also where it is on TV', async () => {
    const close = await open(answer('on-for-you', 'one', 'two'));
    expect(said()).toBe('one two');
    // "Not for me", said of the show on a card of its own somewhere else.
    await marks.set('taste', 's:one', 'less', () => Promise.resolve(), []);
    await settle();
    expect(said()).toBe('two');
    close();
  });
  it('finds a place for the focus when the whole row that has it goes', async () => {
    const close = await open(answer('on-for-you', 'three'));
    document.querySelector<HTMLElement>('[data-item]')!.focus();
    data.home().put(answer('tonight', 'six'));
    await settle();
    expect(said()).toBe('six');
    expect(document.activeElement?.matches('[data-item]')).toBe(true);
    close();
  });
  it('does not leave a program standing that is over', async () => {
    const [row] = answer('on-for-you', 'seven', 'eight').rows;
    const [over, next] = row!.cards;
    const close = await open({ rows: [{ ...row!, cards: [{ ...over!, starts: 1000, ends: 2000 }, next!] }] });
    expect(said()).toBe('eight');
    close();
  });
});
