// @vitest-environment happy-dom
/** A clock time in the middle of a sentence has its "at". */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../lib/api/cache.svelte';
import { router } from '../router';
import Events from './Events.svelte';
import Guides from './settings/Guides.svelte';

/** Tomorrow at 8:00 PM, by this device. */
const then = new Date(new Date().setHours(20, 0, 0, 0) + 86_400_000).getTime() / 1000;
const made: object[] = [];
async function open(page: Component, answers: (url: string) => unknown) {
  vi.stubGlobal('fetch', async (url: unknown) => new Response(JSON.stringify(answers(String(url)))));
  made.push(mount(page, { target: document.body }));
  for (let i = 0; i < 6; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 2));
  }
  return document.body.textContent!.replace(/\s+/g, ' ');
}
afterEach(async () => {
  await Promise.all(made.splice(0).map((m) => unmount(m)));
  document.body.innerHTML = '';
  clearCache();
  vi.unstubAllGlobals();
});

describe('a sentence with a day and a time', () => {
  it('says when the next game is', async () => {
    router.match = { name: 'events', def: {} as never, params: { when: 'now' }, query: new URLSearchParams() };
    const game = { key: 'e:1', title: 'Heron at Lumen', begins: then, state: 'later', feeds: [] };
    const said = await open(Events as Component, (url) => ({
      sports: [],
      counts: { now: 0, today: 1, week: 1, undated: 0 },
      events: url.includes('when=today') ? [game] : [],
    }));
    expect(said).toContain('Next is Heron at Lumen, tomorrow at 8:00 PM.');
  });
  it('says how far the listings go', async () => {
    const said = await open(Guides as Component, () => ({ own: then, ownChannels: 5, sources: [], offers: [] }));
    expect(said).toContain('Most channels have listings through tomorrow at 8:00 PM.');
  });
});
