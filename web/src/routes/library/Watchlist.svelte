<script lang="ts">
  import { cardMenu } from '../../lib/menus';
  import { data, invalidate, marks, notices, type Card } from '../../lib/api';
  import { later, type ListKind } from '../../lib/api/later';
  import type { SavedProgram } from '../../lib/api/types';
  import { clock } from '../../lib/clock.svelte';
  import { dayName } from '../../lib/format/time';
  import { onAt } from './onat';
  import { many } from '../../lib/format/words';
  import { saveProgram } from '../../lib/record';
  import { session } from '../../lib/api';
  import { Button, IconButton, menu, RowCard, type MenuItems } from '../../lib/ui';
  import Posters from './Posters.svelte';

  /** My list: programs saved for later above the movies and shows, and one press that empties a kind of it. */
  let { cards, programs }: { cards: Card[]; programs: SavedProgram[] } = $props();

  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  /** Taken off here, until the next answer says the same. */
  let off = $state<string[]>([]);
  $effect(() => {
    void programs;
    off = [];
  });
  const shown = $derived(programs.filter((p) => !off.includes(p.key)));
  const listed = $derived(cards.filter((c) => marks.listed({ key: c.key, listed: true })));
  const films = $derived(listed.filter((c) => c.kind === 'film').length);
  const shows = $derived(listed.filter((c) => c.kind === 'show').length);

  const says = (p: SavedProgram): string => {
    switch (p.state) {
      case 'on':
        return 'On now';
      case 'coming':
        return onAt(p.start, now, h24);
      case 'recorded':
        return 'Recorded';
      case 'archive':
        return p.until ? `There until ${dayName(p.until, now)}` : 'Still in the house';
      default:
        return ['Not to be had anymore', p.goes].filter(Boolean).join('. ');
    }
  };

  async function take(p: SavedProgram): Promise<void> {
    off = [...off, p.key];
    const name = p.card.lock === 'shut' ? `Something on ${p.card.sub}` : p.card.title;
    // One that nothing can play any more can't be saved again, so it gets no Undo.
    if (p.state === 'gone') {
      try {
        await later.removeProgram(p.key);
        invalidate('library');
        void data.library().refresh();
      } catch (err) {
        off = off.filter((k) => k !== p.key); // it is still on the list
        notices.fail(err);
      }
    } else if (!(await saveProgram(p.channel, p.start, name, false))) off = off.filter((k) => k !== p.key);
  }

  const items = (p: SavedProgram): MenuItems => [
    ...(p.card.kind === 'recording' ? cardMenu(p.card) : []),
    { label: 'Take off the watchlist', icon: 'close', run: () => void take(p) },
  ];

  const again = () => {
    invalidate('library', 'home', 'watchlist');
    void data.library().refresh();
  };
  /** At once, with a way back: the house keeps what was taken for a day. */
  async function empty(kind: ListKind, what: string): Promise<void> {
    try {
      const { count } = await later.emptyList(kind);
      again();
      notices.say(`${what} off your watchlist.`, {
        action: {
          label: 'Undo',
          run: () =>
            void later.restoreList(kind).then(
              () => again(),
              (err: unknown) => notices.fail(err),
            ),
        },
      });
      if (!count) notices.say('There was nothing to take off.');
    } catch (err) {
      notices.fail(err);
    }
  }
  const emptying = (e: MouseEvent) =>
    menu.open(
      [
        shown.length > 0 && {
          label: many(shown.length, 'program'),
          icon: 'clock',
          run: () => void empty('programs', 'Programs are'),
        },
        films > 0 && { label: many(films, 'movie'), icon: 'movies', run: () => void empty('films', 'Movies are') },
        shows > 0 && { label: many(shows, 'show'), icon: 'shows', run: () => void empty('shows', 'Shows are') },
        { label: 'Everything', icon: 'trash', run: () => void empty('all', 'Everything is') },
      ],
      { at: e.currentTarget as Element, title: 'Take off the watchlist' },
    );
</script>

<Posters
  title="Watchlist"
  name="watchlist"
  {cards}
  listed
  others={shown.length}
  empty={{
    title: 'Your watchlist is empty',
    say: 'Press the plus on a movie, a show or a program to keep it here for an evening.',
    icon: 'plus',
  }}
>
  {#snippet tools()}
    {#if shown.length || listed.length}<Button size="s" onclick={emptying}>Empty</Button>{/if}
  {/snippet}
  {#snippet above()}
    {#if shown.length}
      <section aria-labelledby="w-programs">
        <h2 id="w-programs" class="t-head">Programs</h2>
        <div class="rows" data-nav="list">
          {#each shown as p (p.key)}
            <RowCard card={p.card} sub="{p.card.sub ?? ''}. {says(p)}" menu={() => items(p)}>
              {#snippet trailing()}
                <IconButton
                  icon="close"
                  label="Take {p.card.title} off the watchlist"
                  size="s"
                  tabindex={-1}
                  onclick={() => void take(p)}
                />
              {/snippet}
            </RowCard>
          {/each}
        </div>
      </section>
    {/if}
  {/snippet}
</Posters>

<style>
  section {
    max-width: 60rem;
    margin-bottom: var(--s24);
  }
  h2 {
    margin-bottom: var(--s4);
  }
  .rows {
    margin-inline: calc(-1 * var(--s8));
  }
</style>
