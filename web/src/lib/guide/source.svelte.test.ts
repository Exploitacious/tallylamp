import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { GuideWindow } from '../api/types';
import { writeNow } from '../api/persist';
import { clock } from '../clock.svelte';
import { homeAt, HOUR } from './axis';

interface Asked {
  q: { offset: number; limit: number; from: number; hours: number };
  signal: AbortSignal;
  done?: boolean;
  answer: (w?: Partial<GuideWindow>) => Promise<void>;
  fail: () => Promise<void>;
}
const asked: Asked[] = [];
vi.mock('../api/client', async (real) => {
  const mod = await real<typeof import('../api/client')>();
  return {
    ...mod,
    api: {
      guide: (q: Asked['q'], o: { signal: AbortSignal }) =>
        new Promise<GuideWindow>((done, no) => {
          o.signal.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError')));
          const mine: Asked = {
            q,
            signal: o.signal,
            answer: async (more = {}) => {
              mine.done = true;
              done(answerTo(q, more));
              await settle();
            },
            fail: async () => {
              no(new mod.ApiError(0, 'unreachable', 'Nobody answers.'));
              await settle();
            },
          };
          asked.push(mine);
        }),
    },
  };
});
const { GuideSource, BLOCK, ROWS } = await import('./source.svelte');
/** Put to rest after its test: a guide that is watched goes on asking, also into the next one. */
const made: InstanceType<typeof GuideSource>[] = [];
const guide = () => (made.push(new GuideSource('x')), made.at(-1)!);
const settle = () => new Promise((done) => setTimeout(done));

const TOTAL = 9000;
let names = 'c';
function answerTo(q: Asked['q'], more: Partial<GuideWindow>): GuideWindow {
  const n = Math.min(q.limit, TOTAL - q.offset);
  const to = q.from + q.hours * HOUR;
  return {
    scope: 'x',
    from: q.from,
    to,
    offset: q.offset,
    total: TOTAL,
    version: 1,
    channels: Array.from({ length: n }, (_, i) => ({
      key: `${names}${q.offset + i}`,
      name: `Channel ${q.offset + i}`,
      number: q.offset + i,
      hue: 'news',
    })),
    rows: Array.from({ length: n }, () =>
      Array.from({ length: q.hours }, (_, h) => ({ s: q.from + h * HOUR, e: q.from + (h + 1) * HOUR, t: `at ${h}` })),
    ),
    ...more,
  };
}
const t0 = homeAt(clock.now());
const view = { row0: 0, row1: 14, t0, t1: t0 + 3 * HOUR, dx: 0, dy: 0 };
const open = () => asked.filter((a) => !a.signal.aborted);

afterEach(() => made.splice(0).forEach((s) => s.rest()));
beforeEach(() => {
  asked.length = 0;
  names = 'c';
  localStorage.clear();
});

describe('asking for the guide', () => {
  it('begins with one question for what is in sight', async () => {
    const s = guide();
    s.watched = true;
    s.look(view);
    expect(asked).toHaveLength(1);
    const { q } = asked[0]!;
    expect(q.offset).toBe(0);
    expect(q.from).toBeLessThanOrEqual(view.t0);
    expect(q.from + q.hours * HOUR).toBeGreaterThanOrEqual(view.t1);
    await asked[0]!.answer();
    expect(s.total).toBe(TOTAL);
    expect(s.row(3)?.channel.name).toBe('Channel 3');
    expect(s.cells(s.row(3)!).length).toBeGreaterThan(3);
  });

  it('looks ahead the way people go, never at more than three at once, and calls back what they passed', async () => {
    const s = guide();
    s.watched = true;
    s.look(view);
    await asked[0]!.answer();
    asked.length = 0;
    s.look({ ...view, row0: 300, row1: 314, dy: 1 });
    expect(asked[0]!.q.offset).toBe(300);
    expect(open().length).toBeLessThanOrEqual(3);
    s.look({ ...view, row0: 310, row1: 324, dy: 1 });
    await open()[0]!.answer(); // a place in the queue is free
    expect(asked.some((a) => a.q.offset === 330)).toBe(true);
    s.look({ ...view, row0: 6000, row1: 6014, dy: 1 });
    expect(asked.filter((a) => a.q.offset < 5900 && !a.done).every((a) => a.signal.aborted)).toBe(true);
    expect(open().some((a) => a.q.offset === 6000)).toBe(true);
  });

  it('asks nothing for what is here, and nothing while rows fly past', async () => {
    const s = guide();
    s.watched = true;
    s.look(view);
    await asked[0]!.answer();
    for (const a of [...asked].slice(1)) await a.answer();
    for (const a of [...asked].slice(1)) if (!a.signal.aborted) await a.answer();
    asked.length = 0;
    s.look({ ...view, row0: 1, row1: 15 });
    expect(asked).toHaveLength(0);
    s.look({ ...view, row0: 4000, row1: 4014, dy: 1, rushing: true });
    expect(asked).toHaveLength(0);
  });

  it('keeps what is on screen while it asks again, and takes the new list as it comes', async () => {
    const s = guide();
    s.watched = true;
    s.look(view);
    await asked[0]!.answer();
    asked.length = 0;
    s.expire();
    expect(s.row(0)?.channel.key).toBe('c0');
    expect(open()[0]!.q.offset).toBe(0);
    names = 'other';
    await open()[0]!.answer({ version: 2, total: 40 });
    expect(s.row(0)?.channel.key).toBe('other0');
    expect(s.row(0)?.programs.length).toBeGreaterThan(0);
    expect(s.total).toBe(40);
  });

  it('says why when nobody answers, and asks again only after a rest or a press', async () => {
    const clock = vi.spyOn(performance, 'now').mockReturnValue(50_000); // a busy machine is no rest
    const s = guide();
    s.watched = true;
    s.look(view);
    await asked[0]!.fail();
    expect(s.problem?.message).toBe('Nobody answers.');
    expect(asked).toHaveLength(1);
    s.retry();
    expect(asked).toHaveLength(2);
    await asked[1]!.answer();
    expect(s.problem).toBeUndefined();
    clock.mockRestore();
  });

  it('asks again about an empty list it remembers, and calls it empty only when the server does', async () => {
    const now = clock.now();
    writeNow('guide:first', {
      ...answerTo({ offset: 0, limit: ROWS, from: now - HOUR, hours: 4 }, {}),
      total: 0,
      channels: [],
      rows: [],
    });
    const s = guide();
    s.watched = true;
    s.look(view);
    expect([s.total, s.confirmed]).toEqual([0, false]);
    // How many questions depends on the hour: what is in sight, and what lies ahead of it.
    expect(asked[0]?.q.offset).toBe(0);
    for (const a of open()) await a.answer({ total: 0, channels: [], rows: [] });
    expect([s.total, s.confirmed]).toEqual([0, true]);
    // Something changed: what was said is old again until the next answer.
    s.expire();
    expect(s.confirmed).toBe(false);
  });

  it('draws a channel without listings as one box, and one that is not here yet as none', async () => {
    const s = guide();
    s.watched = true;
    s.look(view);
    await asked[0]!.answer({ rows: Array.from({ length: ROWS }, () => []) });
    expect(s.cells(s.row(0)!)).toEqual([{ s: s.extent.from, e: s.extent.to, bare: true }]);
    expect(s.row(ROWS)).toBeUndefined();
    expect(BLOCK % HOUR).toBe(0);
  });
});
