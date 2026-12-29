<script lang="ts">
  import { marks, type Library, type Row } from '../../lib/api';
  import { look } from '../../lib/look.svelte';
  import { Button, CardShelf, EmptyState, Icon } from '../../lib/ui';
  import { router } from '../../router';
  import { many } from '../../lib/format/words';
  import { toldApart } from './places';
  import Coming from './Coming.svelte';
  import { PLACES } from './places';
  import { isGone } from './recordings';

  let { library: l }: { library: Library } = $props();
  const href = (tab: string) => router.href('library', { tab });
  const more = (tab: string) => `/library/${tab}`;
  const rows = $derived(
    (
      [
        { id: 'continue', title: 'Continue watching', shape: 'wide', cards: l.continue, more: more('continue') },
        {
          id: 'favorites',
          title: 'Favorites',
          shape: 'channel',
          cards: l.favorites.filter((c) => marks.fav({ key: c.key, fav: true })),
          more: more('favorites'),
        },
        { id: 'shows', title: 'Shows in progress', shape: 'poster', cards: l.shows, more: more('shows') },
        {
          id: 'recordings',
          title: 'Recordings',
          shape: 'wide',
          cards: l.recordings.filter((r) => r.card.play && !isGone(r)).map((r) => r.card),
          more: more('recordings'),
        },
        {
          id: 'watchlist',
          title: 'Watchlist',
          shape: 'poster',
          cards: l.watchlist.filter((c) => marks.listed({ key: c.key, listed: true })),
          more: more('watchlist'),
        },
        {
          id: 'programs',
          title: 'Saved programs',
          shape: 'event',
          cards: l.programs.filter((p) => p.card.play).map((p) => p.card),
          more: more('watchlist'),
        },
        {
          id: 'teams',
          title: 'Your teams play',
          shape: 'event',
          cards: l.teams.flatMap((t) => (t.next && marks.followed(t.key, true) ? [t.next] : [])),
          more: more('teams'),
        },
        {
          id: 'in-house',
          title: 'Saved on server',
          shape: 'poster',
          cards: l.inHouse.map(toldApart),
          more: more('in-house'),
        },
      ] satisfies Row[]
    ).filter((r) => r.cards.length),
  );
  /** Tonight and the next days; all of them are with the recordings. */
  const coming = $derived(
    l.recordings
      .filter((r) => (r.state === 'scheduled' || r.state === 'waiting') && !isGone(r))
      .sort((a, b) => a.start - b.start),
  );
  const FEW = 3;
  /** They stand behind what is recorded already, before what is only wished for. */
  const turn = $derived(rows.filter((r) => !['watchlist', 'programs', 'teams', 'in-house'].includes(r.id)).length);
</script>

<h1 class="vh">Library</h1>
{#if look.frame === 'phone'}
  <nav class="doors" aria-label="Library">
    {#each PLACES as p (p.id)}
      <a href={href(p.id)}>
        <Icon name={p.icon} size={1.375} />
        <span class="t-label">{p.name}</span>
        {#if p.count?.(l)}<span class="n t-small ink-2 num">{p.count(l)}</span>{/if}
      </a>
    {/each}
  </nav>
{/if}
<div class="rows">
  {#each rows.slice(0, turn) as row, i (row.id)}
    <CardShelf {row} first={i === 0} eager={i < 2} />
  {/each}
  {#if coming.length}
    <section aria-labelledby="l-coming">
      <h2 id="l-coming" class="t-head"><a href={href('recordings')}>Upcoming recordings</a></h2>
      <Coming list={coming.slice(0, FEW)} />
      {#if coming.length > FEW}<Button size="s" href={href('recordings')}>
          {many(coming.length - FEW, 'more', 'more')}
        </Button>{/if}
    </section>
  {/if}
  {#each rows.slice(turn) as row (row.id)}
    <CardShelf {row} first={!turn && !coming.length && row === rows[0]} />
  {/each}
  <!-- A program still to come and a team with no game listed have no card here, and are in the library all the same. -->
  {#if !rows.length && !coming.length && !l.programs.length && !l.teams.length}
    <EmptyState
      title="Your library is empty"
      say={look.remote
        ? 'Long press OK on a channel or a movie to save it here.'
        : 'Add a favorite channel, or add a movie or show to your watchlist.'}
      icon="library"
    />
  {/if}
</div>

<style>
  .rows {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s32);
  }
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: start;
    gap: var(--s8);
    max-width: 60rem;
  }
  section > :global(.rows) {
    width: 100%;
  }
  h2 a:hover {
    text-decoration: underline;
  }
  .doors {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr));
    gap: var(--s8);
    margin-bottom: var(--s24);
  }
  .doors a {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.625rem;
    min-height: 3.5rem;
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
    background: var(--glass-1);
  }
  /* A word longer than its door breaks, rather than running into the count. */
  .doors span {
    overflow-wrap: anywhere;
  }
  .doors a > :global(svg) {
    color: var(--ink-2);
  }
  .doors a:active {
    background: var(--glass-2);
  }
  /* Large text on a phone: beside the drawing and the count a name is broken in the middle of its words. */
  @media (max-width: 18rem) {
    .doors a {
      grid-template-columns: minmax(0, 1fr);
    }
    .doors a > :global(svg) {
      display: none;
    }
  }
</style>
