import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { recordingMenu } from '../../routes/library/recordings';
import { clearCache } from '../api/cache.svelte';
import { api } from '../api/client';
import { data } from '../api/resources';
import type * as T from '../api/types';
import { actsOf } from './programs.svelte';

/**
 * A recording that is set and has not begun, such as one that waits for the connection, is canceled: there is nothing to
 * delete and nothing to keep, and no button says there is.
 */
const now = 2_000_000_100;
const program = { s: 2_000_000_000, e: 2_000_003_600, t: 'Porch Hour' };
const recording = (state: T.Recording['state'], more: Partial<T.Recording> = {}) =>
  ({
    id: 7,
    channel: 'c:a',
    start: program.s,
    stop: program.e,
    state,
    card: { key: 'r:7', kind: 'recording', title: program.t },
    ...more,
  }) as T.Recording;

let booked: T.Recording[];
let off: () => void;
beforeEach(() => {
  vi.spyOn(api, 'recordings').mockImplementation(async () => booked);
  off = $effect.root(() => {
    $effect(() => void data.recordings().data);
  });
});
afterEach(() => {
  off();
  clearCache();
  vi.restoreAllMocks();
});

async function offered(r: T.Recording): Promise<{ program: string | undefined; library: string[] }> {
  booked = [r];
  data.recordings().put(booked);
  flushSync();
  return {
    program: actsOf({ key: 'c:a', name: 'Lamp' }, program, now).find((a) => a.id === 'record')?.label,
    library: recordingMenu(r, undefined).flatMap((i) => (i ? [i.label] : [])),
  };
}

describe('what takes a recording away says what it does', () => {
  it('cancels one that waits, also one that is called recording and has nothing yet', async () => {
    for (const r of [recording('waiting'), recording('recording')]) {
      const got = await offered(r);
      expect(got.program, r.state).toBe('Cancel recording');
      expect(got.library, r.state).toContain('Cancel recording');
      expect(got.library, r.state).not.toContain('Stop and delete');
      expect(got.library, r.state).not.toContain('Stop and keep');
    }
  });

  it('stops and deletes one that has begun', async () => {
    const got = await offered(recording('recording', { since: program.s + 1 }));
    expect(got.program).toBe('Stop and delete recording');
    expect(got.library).toEqual(expect.arrayContaining(['Stop and keep', 'Stop and delete']));
  });
});
