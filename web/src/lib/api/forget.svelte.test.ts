import { beforeEach, describe, expect, it, vi } from 'vitest';
import { persistFor, writeNow } from './persist';
import { session } from './stores.svelte';
import type { Boot } from './types';

/** What stays in the browser when a person or a screen goes. The big answers and the pictures are looked at in e2e/specs/household.spec.ts. */
const dropped = vi.fn(async () => true);
const left = vi.fn();
vi.stubGlobal('caches', { delete: dropped });
vi.stubGlobal(
  'EventSource',
  class {
    addEventListener() {}
    close() {}
  },
);

const boot = (who?: string, more: Partial<Boot> = {}): Boot =>
  ({
    name: 'Tallylamp',
    build: 'b',
    state: who ? 'ready' : 'pick-profile',
    screen: { id: 's1', name: 'Tablet', kind: 'tablet' },
    catalog: { state: 'ready' },
    now: 1_800_000_000,
    ...(who ? { profile: { id: who, name: who, kind: 'adult', color: 'news' } } : {}),
    ...more,
  }) as unknown as Boot;
const out = boot(undefined, { state: 'signed-out', screen: undefined } as unknown as Partial<Boot>);
const kept = () => [...Object.keys(localStorage), ...Object.keys(sessionStorage)].sort();

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  dropped.mockClear();
  left.mockClear();
  vi.spyOn(location, 'assign').mockImplementation(left);
  session.boot = undefined;
  for (const k of [
    'tl:sam:home',
    'tl:sam:library',
    'tl:mila:home',
    'tl:recent:sam',
    'tl-look',
    'tl-shapes',
    'tl-tracks',
  ])
    localStorage.setItem(k, '1');
  sessionStorage.setItem('tl-left', '1');
  sessionStorage.setItem('tl:entries', '1');
});

describe('what stays in the browser', () => {
  it('drops the answers of the person before when somebody else takes the screen', () => {
    session.apply(boot('sam'));
    expect(localStorage.getItem('tl:mila:home')).toBeNull();
    expect(localStorage.getItem('tl:sam:library')).toBe('1');
    session.apply(boot('mila'));
    expect(kept().filter((k) => k.startsWith('tl:sam'))).toEqual([]);
    expect(localStorage.getItem('tl:recent:sam')).toBe('1'); // for when Sam is back
    expect(left).not.toHaveBeenCalled();
  });
  it('leaves a child nothing of the one before, and nothing in the memory of the page', async () => {
    const theo = boot('theo', {
      profile: { id: 'theo', name: 'theo', kind: 'kid', color: 'kids' },
    } as unknown as Partial<Boot>);
    session.apply(boot('sam'));
    session.apply(theo);
    await vi.waitFor(() => expect(left).toHaveBeenCalledOnce());
    expect(kept()).toEqual(['tl-look', 'tl::screen:boot']);
    expect(dropped).toHaveBeenCalledWith('images');
    // The page is loaded again and finds the child on the screen: that is no change, and no second time.
    session.apply(theo);
    await new Promise((r) => setTimeout(r));
    expect(left).toHaveBeenCalledOnce();
  });
  it('opens with nothing that was kept when the time of a PIN ran out while nobody looked', () => {
    const locks = { until: 1 };
    persistFor(undefined);
    writeNow('screen:boot', boot('sam', { locks } as unknown as Partial<Boot>));
    session.open();
    expect(session.boot).toBeUndefined();
    expect(kept().filter((k) => k.startsWith('tl:sam'))).toEqual([]);
  });
  it('drops them too when the screen has nobody on it anymore', () => {
    session.apply(boot('sam'));
    session.apply(boot());
    expect(kept().filter((k) => k.startsWith('tl:sam'))).toEqual([]);
  });
  it('keeps nothing that names a title once the screen was signed out from another one', async () => {
    session.apply(boot('sam'));
    session.apply(out);
    await vi.waitFor(() => expect(left).toHaveBeenCalled());
    expect(kept()).toEqual(['tl-look']);
    expect(dropped).toHaveBeenCalledWith('images');
  });
  it('clears what an older version left when it opens signed out, and loads the page only once', async () => {
    session.apply(out);
    await vi.waitFor(() => expect(dropped).toHaveBeenCalled());
    expect(kept()).toEqual(['tl-look', 'tl::screen:boot']);
    expect(left).not.toHaveBeenCalled();
  });
  it('does not hold a page that is left for a browser whose storage never answers', async () => {
    vi.resetModules();
    vi.stubGlobal('indexedDB', { open: () => ({}) });
    vi.useFakeTimers();
    try {
      const { forgetAll } = await import('./persist');
      const gone = vi.fn();
      void forgetAll().then(gone);
      await vi.advanceTimersByTimeAsync(1000);
      expect(gone).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1000);
      expect(gone).toHaveBeenCalledOnce();
      expect(kept()).toEqual(['tl-look']);
    } finally {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    }
  });
});
