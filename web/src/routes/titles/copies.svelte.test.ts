// @vitest-environment happy-dom
/** What the Versions sheet says of a version goes by what the server says in its fields, and only of what is so. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CopyLine, TitlePage } from '../../lib/api';
import CopySheet from './CopySheet.svelte';

let close: () => void;
const copy = (more: Partial<CopyLine>): CopyLine => ({ source: 'a', label: 'English', rawName: 'Lamp', ...more });

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(async () => {
  close();
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  vi.unstubAllGlobals();
});

async function open(copies: CopyLine[]) {
  const page = { title: { key: 'm:lamp' }, card: { key: 'm:lamp', kind: 'film', title: 'Lamp' }, copies } as TitlePage;
  const sheet = mount(CopySheet, {
    target: document.querySelector('main')!,
    props: { open: true, page, onplay: () => undefined },
  });
  close = () => void unmount(sheet);
  flushSync();
  await tick();
  return document.body.textContent!.replace(/\s+/g, ' ');
}

describe('Versions', () => {
  it('says which one is taken, not that it is playing', async () => {
    const said = await open([copy({ best: true, why: 'Only version available.' })]);
    expect(said).toContain('Selected by default. Only version available.');
    expect(said).not.toContain('Playing now');
  });
  it('does not call their own choice the default', async () => {
    const said = await open([copy({ best: true, picked: true, why: 'You selected this version.' })]);
    expect(said).toContain('You selected this version.');
    expect(said).not.toContain('Selected by default');
  });
  it('marks a recording made in a theater, whatever its name says', async () => {
    const said = await open([copy({ theater: true }), copy({ source: 'b', label: 'French' })]);
    expect(said.match(/Recorded in a movie theater\./g)).toHaveLength(1);
  });
});
