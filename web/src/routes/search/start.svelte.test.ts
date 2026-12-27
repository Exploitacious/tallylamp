import { flushSync, mount, unmount } from 'svelte';
import { describe, expect, it } from 'vitest';
import { data } from '../../lib/api';
import Start from './Start.svelte';

describe('before a word is typed', () => {
  it('offers a game that is in the row for them, not only one among the others', () => {
    const game = (key: string, title: string) => ({ key, kind: 'event', title });
    data.home().put({
      rows: [
        {
          id: 'on-for-you',
          title: 'On',
          shape: 'event',
          cards: [{ key: 'c:us:beacon', kind: 'program', title: 'Quiz Night' }, game('e:1', 'Comets at Pilots')],
        },
        { id: 'tonight', title: 'Games tonight', shape: 'event', cards: [game('e:2', 'Owls at Gulls')] },
      ],
    });
    const target = document.body;
    const page = mount(Start, { target, props: { ondone: () => undefined } });
    flushSync();
    expect(target.textContent).toContain('A team shows its upcoming games');
    expect(target.textContent).toContain('Comets');
    void unmount(page);
  });
});
