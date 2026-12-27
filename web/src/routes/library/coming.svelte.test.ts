// @vitest-environment happy-dom
/** What the Recordings page says of each: by the server's fields, and as one sentence reads. */
import { flushSync, mount, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Recording } from '../../lib/api';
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
});
