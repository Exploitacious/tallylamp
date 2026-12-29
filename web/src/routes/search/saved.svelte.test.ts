// @vitest-environment happy-dom
/** The watchlist line of an answer's menu does what it said when the menu opened. */
import { describe, expect, it, vi } from 'vitest';
import { later } from '../../lib/api/later';
import { marks } from '../../lib/api/stores.svelte';
import type * as T from '../../lib/api/types';
import { answerMenu } from './saved.svelte';

describe('"Add to watchlist" of a menu', () => {
  it('adds, also when another device has added it since', async () => {
    const save = vi.spyOn(later, 'saveProgram').mockReturnValue(new Promise(() => undefined));
    const take = vi.spyOn(later, 'removeProgram').mockReturnValue(new Promise(() => undefined));
    const card: T.Card = { key: 'c:a', kind: 'program', title: 'Porch Hour', starts: 2_000_000_000 };
    const line = answerMenu(card).find((i) => i && i.label === 'Add to watchlist')!;
    // What the server says since (turns.ts, `forget`).
    marks.over.set('listed/c:a@2000000000', true);
    (line as { run: () => void }).run();
    await vi.waitFor(() => expect(save).toHaveBeenCalled());
    expect(take).not.toHaveBeenCalled();
    marks.clear();
  });
});
