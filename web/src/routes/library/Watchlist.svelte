<script lang="ts">
  import { cardMenu } from '../../lib/menus';
  import { marks, notices, type Card } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { STALE } from '../../lib/api/stores.svelte';
  import { takeBack, tell } from '../../lib/api/turns';
  import type { SavedProgram, WatchlistRemoved } from '../../lib/api/types';
  import { clock } from '../../lib/clock.svelte';
  import { dayName } from '../../lib/format/time';
  import { onAt } from './onat';
  import { calledOf, many } from '../../lib/format/words';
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
    const name = p.card.lock === 'shut' ? `Something on ${p.card.sub}` : calledOf(p.card, session.prefs.clock24);
    // One that nothing can play any more can't be saved again, so it gets no Undo.
    if (p.state === 'gone') await marks.set('listed', listKey(p), false, () => later.removeProgram(p.key), ['library']);
    else await saveProgram(p.channel, p.start, name, false);
  }

  const items = (p: SavedProgram): MenuItems => [
    ...(p.card.kind === 'recording' ? cardMenu(p.card) : []),
    { label: 'Remove from watchlist', icon: 'close', run: () => void take(p) },
  ];

  /** At once, with a way back: what was counted goes, by name, and Undo brings back that and nothing else. */
  async function empty(what: string, titles: Card[], saved: SavedProgram[]): Promise<void> {
    const keys = [...saved.map(listKey), ...titles.map((c) => c.key)];
    let got: WatchlistRemoved | undefined;
    const ok = await marks.set(
      'listed',
      keys,
      false,
      () => later.takeOff({ titles: titles.map((c) => c.key), programs: saved.map((p) => p.key) }),
      STALE['watchlist']!,
      (answer) => (got = answer as WatchlistRemoved),
    );
    if (!ok || !got) return;
    const press = got.undo;
    if (!press) return void notices.say('There was nothing to remove.');
    const back = keys.map((key) => ({ mark: 'listed' as const, key, back: true }));
    tell(
      `Removed ${what} from your watchlist.`,
      () => void takeBack(press, back, STALE['watchlist']!),
      keys.map((key) => `listed/${key}`),
    );
  }
  const holds = () => [...shown.map(listKey), ...listed.map((c) => c.key)].join();
  /**
   * Each line takes what it counted, by key: this page may not have heard yet of what was saved since. Once it has, the
   * counts are not of the watchlist anymore.
   */
  function emptying(e: MouseEvent) {
    const had = holds();
    const moved = () => (holds() === had ? undefined : 'Your watchlist was changed meanwhile.');
    // What each line counts is taken now: what is put on meanwhile, also where this page has not heard of it, stays.
    const [saved, movies, series] = [
      [...shown],
      ...['film', 'show'].map((k) => listed.filter((c) => c.kind === k)),
    ] as [SavedProgram[], Card[], Card[]];
    const all = [...listed];
    const lines: MenuItems = [
      saved.length > 0 && {
        label: many(saved.length, 'program'),
        icon: 'clock',
        run: () => void empty('the programs', [], saved),
      },
      movies.length > 0 && {
        label: many(movies.length, 'movie'),
        icon: 'movies',
        run: () => void empty('the movies', movies, []),
      },
      series.length > 0 && {
        label: many(series.length, 'show'),
        icon: 'shows',
        run: () => void empty('the shows', series, []),
      },
      { label: 'All items', icon: 'trash', run: () => void empty('all items', all, saved) },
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
