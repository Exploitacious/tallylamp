<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import type { EventCard } from '../lib/api';
  import { count } from '../lib/format/words';
  import type { Bunch, Column, Game } from '../lib/guide/board';
  import type { MenuItems } from '../lib/ui';
  import GameTile from './GameTile.svelte';

  /** Columns of games, all in sight at once; below each other on a phone. */
  interface Props {
    columns: Column[];
    /** The headings inside a column are times, not leagues. */
    byTime: boolean;
    onpress: (g: Game) => void;
    items: (e: EventCard) => MenuItems;
    /** Side by side. */
    wide: boolean;
  }
  let { columns, byTime, onpress, items, wide }: Props = $props();
  /** One league with forty games does not push the rest of the night off the screen. */
  const MANY = 7;
  const open = new SvelteSet<string>();
  const shown = (c: Column, b: Bunch) =>
    b.games.length <= MANY + 1 || open.has(`${c.id}/${b.id}`) ? b.games : b.games.slice(0, MANY);
</script>

<div class={['board', { wide }]} style:--n={columns.length} data-nav="grid">
  {#each columns as c, i (c.id)}
    <section aria-labelledby="col-{i}" data-nav="list">
      <header>
        <h2 id="col-{i}" class="t-title">{c.title}</h2>
        {#if c.note}<span class="t-small ink-2 num">{c.note}</span>{/if}
        <span class="n t-small ink-3 num">{count(c.count)}</span>
      </header>
      {#each c.bunches as b, k (b.id)}
        <div class="bunch">
          {#if b.label}<h3 class="t-small num">{b.label}</h3>{/if}
          {#each shown(c, b) as game, n (game.e.key)}
            <GameTile
              {game}
              at={c.at}
              league={byTime && !c.live}
              first={i === 0 && k === 0 && n === 0}
              {onpress}
              {items}
            />
          {/each}
          {#if shown(c, b).length < b.games.length}
            <button type="button" class="more t-small" data-item onclick={() => open.add(`${c.id}/${b.id}`)}>
              {b.games.length - MANY} more in {b.label || c.title}
            </button>
          {/if}
        </div>
      {/each}
    </section>
  {/each}
</div>

<style>
  .board {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-items: start;
    gap: var(--s24);
  }
  .wide {
    grid-template-columns: repeat(var(--n), minmax(0, 24rem));
    gap: var(--s16);
  }
  /* The tiles ask how wide their column is (GameTile). */
  section {
    min-width: 0;
    container-type: inline-size;
  }
  header {
    position: sticky;
    top: calc(var(--bar) + env(safe-area-inset-top, 0px));
    z-index: 1;
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--s8);
    padding: var(--s8) 0;
    background: var(--glass-0);
  }
  /* What Tab brings back into sight stands under the sport's name, which stays at the top, not behind it. */
  section :global(button),
  section :global(a) {
    scroll-margin-top: 3rem;
  }
  .n {
    margin-left: auto;
  }
  .bunch {
    display: grid;
    gap: 0.3125rem;
    margin-bottom: var(--s16);
  }
  h3 {
    padding: var(--s4) 0 0;
    color: var(--ink-2);
  }
  .more {
    justify-self: start;
    padding: 0.5rem 0.75rem;
    border-radius: var(--round);
    color: var(--ink-2);
  }
  .more:hover {
    background: var(--glass-2);
    color: var(--ink-1);
  }
  :global([data-tv]) header {
    position: static;
  }
  /* Large text on a phone: the board takes some of the margin, or "Wednesday" is broken in two. */
  @media (max-width: 18rem) {
    .board {
      margin-inline: calc(-1 * var(--s8));
    }
  }
</style>
