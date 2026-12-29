// @vitest-environment happy-dom
/** What the Recordings page says of each: by the server's fields, and as one sentence reads. */
import { flushSync, mount, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Recording } from '../../lib/api';
import { clearCache } from '../../lib/api/cache.svelte';
import Coming from './Coming.svelte';
import Recordings from './Recordings.svelte';

const recording = (id: number, more: Partial<Recording>): Recording => ({
  id,
  card: { key: `r:${id}`, kind: 'recording', title: `Quiz Night ${id}` },
  channel: 'c:us:beacon',
  channelName: 'Beacon',
  start: 2_000_000_000,
  stop: 2_000_001_800,
  state: 'scheduled',
  ...more,
});

/** Nobody named it: it is called after its channel. */
const unnamed = (more: Partial<Recording>): Recording => {
  const r = recording(1, more);
  return { ...r, card: { ...r.card, title: 'Beacon', sub: 'Beacon', starts: r.start } };
};

let close: () => void;
beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(() => {
  close();
  vi.unstubAllGlobals();
});
function open(page: Component<never>, props: object) {
  const up = mount(page as Component<object>, { target: document.querySelector('main')!, props });
  close = () => void unmount(up);
  flushSync();
  return document.body.textContent!.replace(/\s+/g, ' ');
}

describe('Upcoming recordings', () => {
  it('says the plan of one that is saved later, and not that of one that has the hour', () => {
    const list = [
      recording(1, { later: true, plan: 'Saved from catch-up after the other one.' }),
      recording(2, { plan: 'If something else is streaming then, viewers are asked first.' }),
    ];
    const said = open(Coming, { list });
    expect(said).toContain('Saved from catch-up after the other one.');
    expect(said).not.toContain('viewers are asked first');
  });

  it('says the channel of one that is called after it once', () => {
    expect(open(Coming, { list: [unnamed({})] }).match(/Beacon/g)).toHaveLength(1);
  });

  it('says the day of each that waits, also at the same hour', () => {
    const note = 'Waiting for the TV to finish';
    const list = [
      recording(1, { state: 'waiting', note }),
      recording(2, { state: 'waiting', note, start: 2_000_086_400, stop: 2_000_088_200 }),
    ];
    open(Coming, { list });
    const [one, other] = [...document.querySelectorAll('.time')].map((t) => t.textContent!.replace(/\s+/g, ' '));
    expect(one).not.toBe(other);
  });
});

describe('Recording now', () => {
  /** Booked for half an hour with five minutes after it, and begun a minute early. */
  const running = (more: Partial<Recording>) => ({
    state: 'recording' as const,
    since: more.start! - 60,
    until: more.stop! + 300,
    ...more,
  });

  it('has the booked hour, when it ends, the channel once and that it keeps a part', () => {
    const start = new Date().setHours(5, 23, 0, 0) / 1000;
    const hours = { start, stop: start + 840 };
    const said = open(Recordings, {
      recordings: [unnamed(running({ ...hours, part: 'Station and Bargain' }))],
    });
    expect(said).toContain('5:23 AM');
    expect(said).toContain('until 5:42 AM');
    expect(said).toContain('Part of Station and Bargain');
    expect(said).not.toContain('5:22');
    expect(document.querySelector('.state')!.textContent!.trim()).toBe('Recording');
  });

  it('says on which channel one records that goes by another name', () => {
    open(Recordings, { recordings: [recording(1, running({ start: 1_700_000_000, stop: 1_700_001_800 }))] });
    expect(document.querySelector('.state')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('Recording on Beacon');
  });
});

describe('Recorded', () => {
  it('goes on in small letters after the size', () => {
    const said = open(Recordings, {
      recordings: [
        recording(1, { state: 'done', bytes: 2e9, keep: true }),
        recording(2, { state: 'done', bytes: 2e9, goes: 'Deletes on January 9' }),
      ],
    });
    expect(said).toContain('GB, protected');
    expect(said).toContain('GB, deletes on January 9');
  });

  it('says the channel of one that is called after it once, and when it was', () => {
    const done = { start: 1_700_000_000, stop: 1_700_001_800, bytes: 2e9 };
    const said = open(Recordings, {
      recordings: [unnamed({ id: 1, state: 'done', ...done }), unnamed({ id: 2, state: 'missed', ...done })],
    });
    expect(said).toMatch(/Beacon \w{3} Nov 1\d 2023 [\d:]+ \wM, 30 minutes/);
    expect(said).toMatch(/Missed Beacon \w{3} Nov 1\d/);
    expect(said).not.toContain('Beacon, ');
  });
});

describe('A weekly schedule', () => {
  it('says its hour once, in its name, and only the day of the next one', async () => {
    const next = recording(1, { start: new Date().setHours(23, 0, 0, 0) / 1000 });
    const rule = { channel: 'c:us:beacon', title: 'Beacon', at: '23:00', minutes: 60 };
    const weekly = { id: 3, title: 'Beacon', channelName: 'Beacon', card: next.card, rule, coming: [], next };
    vi.stubGlobal('fetch', async (url: unknown) =>
      String(url).includes('series') ? new Response(JSON.stringify([weekly])) : new Promise(() => undefined),
    );
    clearCache(); // an earlier page still waits for its schedules
    open(Recordings, { recordings: [] });
    await vi.waitFor(() => expect(document.body.textContent).toContain('Beacon at 11:00 PM'), { timeout: 20_000 });
    const said = document.body.textContent!.replace(/\s+/g, ' ');
    expect(said).toContain('Next today');
    expect(said.match(/11:00 PM/g)).toHaveLength(1);
  });
});
