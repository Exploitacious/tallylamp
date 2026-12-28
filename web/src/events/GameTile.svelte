<script lang="ts">
  import { session, type EventCard } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, when } from '../lib/format/time';
  import { isLive, isOver, leagueOf, slotOf, type Game } from '../lib/guide/board';
  import { games } from '../lib/guide/games.svelte';
  import RecordMark from '../lib/RecordMark.svelte';
  import { contextMenu, Icon, type MenuItems } from '../lib/ui';

  /** One game on the board: who plays, and only what its place on the board does not say already. */
  interface Props {
    game: Game;
    /** The start its column stands for. */
    at?: number | undefined;
    /** Its heading is the time, so the tile says the league. */
    league?: boolean;
    /** Where a remote starts. */
    first?: boolean;
    onpress: (g: Game) => void;
    items: (e: EventCard) => MenuItems;
  }
  let { game, at, league = false, first = false, onpress, items }: Props = $props();
  const e = $derived(game.e);
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const live = $derived(isLive(e, now));
  const over = $derived(isOver(e, now));
  const told = $derived(games.reminded(e));
  const planned = $derived(games.recordState(e));
  const follow = $derived(games.follows(e));
  /** A time of day does not break before its AM or PM. */
  const together = (t: string) => t.replace(/ (?=[AP]M\b)/g, '\u00a0');
  const state = $derived(
    live
      ? now - e.begins < 120
        ? 'Just started'
        : `Started ${together(clockTime(e.begins, h24))}` // the hour: "1 hour 13 minutes ago" would cut the names
      : over
        ? 'Ended'
        : !e.begins || (league && at === undefined)
          ? ''
          : at !== undefined && slotOf(e.begins) === at && e.begins === at
            ? ''
            : together(at === undefined ? when(e.begins, now, h24) : clockTime(e.begins, h24)),
  );
  const small = $derived(
    [league ? leagueOf(e) : '', game.parts ? `${game.parts.length} events at once` : (e.note ?? '')]
      .filter(Boolean)
      .join(', '),
  );
</script>

<button
  type="button"
  class={['game', { live, over }]}
  data-hue={e.hue}
  data-item
  data-fk={e.key}
  data-autofocus={first ? '' : undefined}
  onclick={() => onpress(game)}
  {@attach contextMenu(
    () => items(e),
    () => e.title,
  )}
>
  <span class="who t-label">
    {#if e.away && e.home}
      <span class="cut-2">{e.away.name}</span><span class="cut-2">{e.home.name}</span>
    {:else}<span class="cut-2">{e.title}</span>{/if}
    {#if small}<span class="t-small small cut">{small}</span>{/if}
  </span>
  <span class="side t-small num">
    {#if state}<span class="state">
        {#if live}<span class="lamp"></span>{/if}{state}
      </span>{/if}
    <span class="marks">
      {#if follow}<Icon name="starOn" size={0.875} />{/if}
      {#if told}<Icon name="bellOn" size={0.875} />{/if}
      {#if planned}<RecordMark state={planned} />{/if}
      {#if !game.parts && e.feeds.length > 1}<span class="feeds">{e.feeds.length} feeds</span>{/if}
    </span>
  </span>
</button>

<style>
  .game {
    display: flex;
    align-items: stretch;
    gap: var(--s8);
    width: 100%;
    min-height: 3.5rem;
    padding: 0.5625rem 0.75rem;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    background: var(--glass-2);
    transition: transform var(--quick) var(--ease);
    -webkit-touch-callout: none;
  }
  .live {
    background: var(--wash);
  }
  .over {
    background: var(--glass-1);
    color: var(--ink-3);
  }
  .game:focus-visible {
    transform: scale(var(--lift));
  }
  /*
   * The names keep their room: in a narrow column it is what stands beside them that gives way, down to its longest word, and
   * a long name takes a second line of its own. The time stands at the top, beside the first name, however many lines follow.
   */
  .who {
    display: grid;
    align-content: center;
    flex: 1 1 11rem;
    gap: 0.125rem;
    min-width: 0;
  }
  .small {
    color: var(--ink-2);
  }
  .side {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    justify-content: space-between;
    flex: 0 100 auto;
    max-width: 55%;
    color: var(--ink-2);
  }
  .state {
    display: inline-flex;
    align-items: center;
    gap: 0.375rem;
    text-align: right;
  }
  .lamp {
    flex: none;
    width: 0.5625rem;
    height: 0.5625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .marks {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    margin-top: auto;
    white-space: nowrap;
  }
  /* Large text in a narrow column: beside the time a team's name is a few letters, so the time goes under the names. */
  @container (max-width: 14rem) {
    .game {
      flex-direction: column;
    }
    .who {
      flex: none;
    }
    .who > .cut-2 {
      -webkit-line-clamp: 3;
      line-clamp: 3;
      overflow-wrap: anywhere;
    }
    .side {
      flex: none;
      flex-direction: row;
      flex-wrap: wrap;
      align-items: center;
      column-gap: var(--s8);
      max-width: none;
    }
    .marks {
      margin-top: 0;
    }
  }
  @media (hover: hover) {
    .game:hover {
      background: var(--glass-3);
    }
    .live:hover {
      background: var(--lit);
    }
  }
</style>
