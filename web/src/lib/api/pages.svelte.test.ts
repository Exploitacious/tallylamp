// @vitest-environment happy-dom
/**
 * A long wall keeps the pages it loaded. When they are old they are asked for again, and stay in sight meanwhile: nobody loses their
 * place.
 */
import { flushSync } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './client';
import { clearCache, invalidate, resync } from './cache.svelte';
import { wall } from './pages.svelte';

const later = () => new Promise((done) => setTimeout(done, 10));

afterEach(() => {
  clearCache();
  vi.restoreAllMocks();
});

describe('the wall of movies', () => {
  for (const [what, old] of [
    ['the walls are old', () => invalidate('browse')],
    ['everything is', resync],
  ] as const)
    it(`reads the pages in sight again when ${what}, far down too`, async () => {
      let edition = 'first';
      /** Answers to pages after a change wait here, so that what shows meanwhile can be seen. */
      const held: (() => void)[] = [];
      let hold = false;
      vi.spyOn(api, 'browse').mockImplementation(async (_shelf, q) => {
        const offset = q?.offset ?? 0;
        if (hold && offset) await new Promise<void>((go) => held.push(go));
        const cards = Array.from({ length: 60 }, (_, i) => ({
          key: `f:${offset + i}`,
          title: `${edition} ${offset + i}`,
        }));
        return { total: 180, cards } as never;
      });
      let w!: ReturnType<typeof wall>;
      const stop = $effect.root(() => {
        w = wall('films', {});
      });
      flushSync();
      w.pages.need(120, 140);
      await later();
      expect(w.pages.get(125)!.title).toBe('first 125');

      edition = 'second';
      hold = true;
      old();
      await later();
      expect(w.pages.get(125)!.title, 'still there while the new one is on its way').toBe('first 125');
      held.forEach((go) => go());
      await later();
      expect(w.pages.get(125)!.title).toBe('second 125');
      stop();
    });
});
