import { flushSync } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from './client';
import { clearCache, invalidate, nothing, resource } from './cache.svelte';
import { persistFor } from './persist';

const settle = () => new Promise((done) => setTimeout(done, 5));

beforeEach(() => {
  clearCache();
  localStorage.clear();
  persistFor('p1');
});

describe('answers', () => {
  it('shows the last answer after a restart and refreshes it behind', async () => {
    const first = resource('home', async () => 'yesterday', { keep: 'now' });
    await first.refresh();
    clearCache();
    let done: (v: string) => void = () => undefined;
    const again = resource('home', () => new Promise<string>((ok) => (done = ok)), { keep: 'now' });
    expect(again.peek()).toBe('yesterday');
    const asked = again.warm();
    done('today');
    await asked;
    expect(again.peek()).toBe('today');
  });
  it('may say that there is nothing only of an answer the server has just given', async () => {
    await resource('home', async () => 'none', { keep: 'now' }).refresh();
    clearCache();
    let done: (v: string) => void = () => undefined;
    const r = resource('home', () => new Promise<string>((ok) => (done = ok)), { keep: 'now' });
    const asked = r.warm();
    expect([r.peek(), r.confirmed, nothing(r)]).toEqual(['none', false, 'waiting']);
    done('none');
    await asked;
    expect([r.confirmed, nothing(r)]).toEqual([true, 'none']);
    r.expire(); // something changed: what was said is old
    expect(nothing(r)).toBe('waiting');
  });
  it('says that nobody answers, where nobody does', async () => {
    const r = resource('home', async () => {
      throw new ApiError(0, 'unreachable', 'away');
    });
    await r.refresh();
    expect(nothing(r)).toBe('failed');
  });
  it("never shows one person another person's answers", async () => {
    await resource('home', async () => "Sam's", { keep: 'now' }).refresh();
    clearCache();
    persistFor('p2');
    expect(resource('home', async () => 'x', { keep: 'now' }).peek()).toBeUndefined();
  });
  it('keeps the old answer when the new one fails', async () => {
    let fail = false;
    const r = resource('lib', async () => {
      if (fail) throw new ApiError(0, 'unreachable', 'away');
      return 1;
    });
    await r.refresh();
    fail = true;
    await r.refresh();
    expect(r.peek()).toBe(1);
  });
  it('shares one request between everyone who asks at once', async () => {
    const load = vi.fn(async () => 1);
    const r = resource('x', load);
    await Promise.all([r.warm(), r.warm(), r.refresh()]);
    expect(load).toHaveBeenCalledTimes(1);
  });
  it('drops an answer that was asked for before a change', async () => {
    const waiting: ((v: string) => void)[] = [];
    const r = resource('fav', () => new Promise<string>((ok) => waiting.push(ok)));
    const stop = $effect.root(() => {
      $effect(() => void r.data);
    });
    flushSync();
    await settle();
    invalidate('fav'); // the change happened here
    waiting[1]!('after');
    waiting[0]!('before');
    await settle();
    expect(r.peek()).toBe('after');
    stop();
  });
  it('is asked for again when a change came while it was fetched ahead, before anybody looked', async () => {
    const answers: ((v: string) => void)[] = [];
    const r = resource('title/s:x', () => new Promise<string>((ok) => answers.push(ok)));
    void r.warm();
    invalidate('title/s:x'); // its details arrived sooner than the answer that says they are coming
    answers[0]!('coming');
    await settle();
    void r.warm();
    expect(answers.length).toBe(2);
    answers[1]!('here');
    await settle();
    expect(r.peek()).toBe('here');
  });
  it('arrives where it was first asked for, even when that is one effect', async () => {
    const seen: (string | undefined)[] = [];
    const stop = $effect.root(() => {
      $effect(() => void seen.push(resource('city', async () => 'Tulsa').data));
    });
    flushSync();
    await settle();
    flushSync();
    expect(seen).toEqual([undefined, 'Tulsa']);
    stop();
  });
  it('asks again as the next person for what is still on screen', async () => {
    let who = 'Sam';
    const seen: (string | undefined)[] = [];
    const stop = $effect.root(() => {
      $effect(() => void seen.push(resource('mine', async () => who).data));
    });
    flushSync();
    await settle();
    who = 'Mila';
    clearCache();
    await settle();
    flushSync();
    expect(seen.at(-1)).toBe('Mila');
    stop();
  });
});
