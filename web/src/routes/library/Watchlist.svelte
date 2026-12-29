<script lang="ts">
  import { cardMenu } from '../../lib/menus';
  import { data, invalidate, marks, notices, type Card } from '../../lib/api';
  import { later, type ListKind } from '../../lib/api/later';
  import { forget } from '../../lib/api/turns';
  import type { SavedProgram } from '../../lib/api/types';
  import { clock } from '../../lib/clock.svelte';
  import { dayName } from '../../lib/format/time';
  import { onAt } from './onat';
  import { many } from '../../lib/format/words';
  import { programKey, saveProgram } from '../../lib/record';
  import { session } from '../../lib/api';
  import { Button, IconButton, menu, RowCard, type MenuItems } from '../../lib/ui';
  import Posters from './Posters.svelte';

  /** The watchlist: programs saved for later above the movies and shows, and one press that empties a kind of it. */
  let { cards, programs }: { cards: Card[]; programs: SavedProgram[] } = $props();

  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const listKey = (p: SavedProgram) => programKey(p.channel, p.start);
  /** Also what was just taken off or put back here. */
  const shown = $derived(programs.filter((p) => marks.listed({ key: listKey(p), listed: true })));
  const listed = $derived(cards.filter((c) => marks.listed({ key: c.key, listed: true })));

  const says = (p: SavedProgram): string => {
    switch (p.state) {
      case 'on':
        return 'On now';
      case 'coming':
        return onAt(p.start, now, h24);
      case 'recorded':
        return 'Recorded';
      case 'archive':
        return p.until ? `Available until ${dayName(p.until, now)}` : 'Saved on server';
      default:
        return ['No longer available', p.goes].filter(Boolean).join('. ');
    }
  };

  async function take(p: SavedProgram): Promise<void> {
    const name = p.card.lock === 'shut' ? `Something on ${p.card.sub}` : p.card.title;
    // One that nothing can play any more can't be saved again, so it gets no Undo.
    if (p.state === 'gone') await marks.set('listed', listKey(p), false, () => later.removeProgram(p.key), ['library']);
    else await saveProgram(p.channel, p.start, name, false);
  }

  const items = (p: SavedProgram): MenuItems => [
    ...(p.card.kind === 'recording' ? cardMenu(p.card) : []),
    { label: 'Remove from watchlist', icon: 'close', run: () => void take(p) },
  ];

  const again = () => {
    forget('watchlist'); // what was pressed before is older than this
    invalidate('library', 'home', 'watchlist');
    void data.library().refresh();
  };
  /** At once, with a way back: the server keeps what was taken for a day. */
  async function empty(kind: ListKind, keys: string[], what: string): Promise<void> {
    try {
      const { count } = await later.emptyList(kind, keys);
      again();
      if (!count) return void notices.say('There was nothing to remove.');
      notices.say(`Removed ${what} from your watchlist.`, {
        // Gone when another device changes the watchlist: the server holds what was emptied last, whoever emptied it.
        about: ['emptied'],
        action: {
          label: 'Undo',
          run: () =>
            void later.restoreList(kind).then(
              () => again(),
              (err: unknown) => notices.fail(err),
            ),
        },
      });
    } catch (err) {
      notices.fail(err);
    }
  }
  const holds = () => [...shown.map(listKey), ...listed.map((c) => c.key)].join();
  /**
   * Each line takes what it counted, by key: this page may not have heard yet of what was saved since. Once it has, the
   * counts are not of the watchlist anymore.
   */
  function emptying(e: MouseEvent) {
    const had = holds();
    const moved = () => (holds() === had ? undefined : 'Your watchlist was changed meanwhile.');
    const programs = shown.map((p) => p.key);
    const films = listed.flatMap((c) => (c.kind === 'film' ? [c.key] : []));
    const shows = listed.flatMap((c) => (c.kind === 'show' ? [c.key] : []));
    const lines: MenuItems = [
      programs.length > 0 && {
        label: many(programs.length, 'program'),
        icon: 'clock',
        run: () => void empty('programs', programs, 'the programs'),
      },
      films.length > 0 && {
        label: many(films.length, 'movie'),
        icon: 'movies',
        run: () => void empty('films', films, 'the movies'),
      },
      shows.length > 0 && {
        label: many(shows.length, 'show'),
        icon: 'shows',
        run: () => void empty('shows', shows, 'the shows'),
      },
      {
        label: 'All items',
        icon: 'trash',
        run: () => void empty('all', [...programs, ...films, ...shows], 'all items'),
      },
    ];
    menu.open(
      lines.map((line) => line && { ...line, moved }),
      { at: e.currentTarget as Element, title: 'Remove from watchlist' },
    );
  }
</script>

<Posters
  title="Watchlist"
  name="watchlist"
  {cards}
  listed
  others={shown.length}
  other="program"
  empty={{
    title: 'Your watchlist is empty',
    say: 'Select Add to watchlist on a movie, show or program to save it here.',
    icon: 'plus',
  }}
>
  {#snippet tools()}
    {#if shown.length || listed.length}<Button size="s" onclick={emptying}>Clear watchlist</Button>{/if}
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
                  label="Remove {p.card.title} from watchlist"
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
