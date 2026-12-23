import { aborted, api, ApiError, type Card } from '../api';
import { clock } from '../clock.svelte';
import { player } from '../player';
import { cellAt, homeAt } from './axis';
import { cardOf } from './programs.svelte';
import type { GuideSource, Row } from './source.svelte';

/** Channels on each side of the one that plays. More than anybody zaps through. */
const REACH = 150;
const PAGE = 100;
let run = 0;

/**
 * Up and down in the player go through the list a channel was started from. What the guide has already is there at once; the rest of
 * a long list follows behind.
 */
export async function useLineup(source: GuideSource, index: number): Promise<void> {
  const mine = ++run;
  const now = clock.now();
  const card = (r: Row) => cardOf(r.channel, cellAt(source.cells(r), now)?.p);
  const from = Math.max(0, index - REACH);
  const to = Math.min(source.total, index + REACH);
  const got = new Map<number, Card>();
  for (let i = from; i < to; i++) {
    const r = source.row(i);
    if (r) got.set(i, card(r));
  }
  const use = () => (player.lineup = [...got].sort((a, b) => a[0] - b[0]).map(([, c]) => c));
  use();
  try {
    for (let at = from; at < to; at += PAGE) {
      const n = Math.min(PAGE, to - at);
      if (Array.from({ length: n }, (_, k) => at + k).every((i) => got.has(i))) continue;
      const w = await api.guide({
        scope: source.scope,
        q: source.q,
        offset: at,
        limit: n,
        from: homeAt(now),
        hours: 2,
      });
      if (mine !== run) return; // started from another list since
      w.channels.forEach((c, k) => {
        const p = w.rows[k]?.find((x) => x.s <= now && now < x.e);
        got.set(at + k, cardOf(c, p));
      });
      use();
    }
  } catch (err) {
    if (aborted(err)) return;
    if (!(err instanceof ApiError)) throw err;
    console.info('the rest of the list did not come; zapping goes through what is here', err.message);
  }
}
