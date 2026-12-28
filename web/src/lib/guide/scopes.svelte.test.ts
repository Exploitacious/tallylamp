import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, data, type Scope } from '../api';
import { later } from '../api/later';
import { setInList } from './scopes.svelte';

/** Two channels put on a list, one right after the other. */
afterEach(() => vi.restoreAllMocks());

describe('a channel list', () => {
  it('keeps showing the second channel when the save of the first is refused', async () => {
    let refuse!: () => void;
    vi.spyOn(later, 'saveList').mockImplementationOnce(
      () => new Promise((_, no) => (refuse = () => no(new ApiError(409, 'no', 'Not saved.')))),
    );
    vi.spyOn(later, 'saveList').mockImplementationOnce(() => new Promise(() => undefined));
    const list = { id: 'list:1', name: 'Night', keys: [] as string[] } as Scope;
    data.lists().put([list]);
    const shown = () => data.lists().peek()![0]!;
    const first = setInList(shown(), 'c:a', true);
    void setInList(shown(), 'c:b', true);
    refuse();
    expect(await first).toBe(false);
    expect(shown().keys).toEqual(['c:a', 'c:b']);
  });
});
