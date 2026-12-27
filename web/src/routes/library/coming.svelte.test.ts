// @vitest-environment happy-dom
/** An overlap that costs nothing is known by the field that says so, not by how the server's sentence begins. */
import { flushSync, mount, unmount } from 'svelte';
import { describe, expect, it } from 'vitest';
import type { Recording } from '../../lib/api';
import Coming from './Coming.svelte';

const recording = (id: number, more: Partial<Recording>): Recording => ({
  id,
  card: { key: `r:${id}`, kind: 'recording', title: 'Quiz Night' },
  channel: 'c:us:beacon',
  start: 2_000_000_000,
  stop: 2_000_001_800,
  state: 'scheduled',
  ...more,
});

describe('Upcoming recordings', () => {
  it('says the plan of one that is saved later, and not that of one that has the hour', () => {
    const list = [
      recording(1, { later: true, plan: 'Saved from catch-up after the other one.' }),
      recording(2, { plan: 'If something else is streaming then, viewers are asked first.' }),
    ];
    const page = mount(Coming, { target: document.body, props: { list } });
    flushSync();
    expect(document.body.textContent).toContain('Saved from catch-up after the other one.');
    expect(document.body.textContent).not.toContain('viewers are asked first');
    void unmount(page);
  });
});
