<script lang="ts" module>
  import type { Card, EventCard } from '../api';
  import { cardId } from '../format/onair';

  /** An event from the Events page, or the card a shelf carries: a game, or a program that is on beside the games. */
  export type EventLike = EventCard | Card;
  const full = (e: EventLike): e is EventCard => 'feeds' in e;

  export interface EventView {
    key: string;
    title: string;
    league: string;
    sides: [string, string] | null;
    begins: number;
    ends: number;
    hue: string;
    feeds: { label: string; source?: string }[];
    team: string | undefined;
    follow: boolean;
  }
  export function viewEvent(e: EventLike): EventView {
    if (full(e)) {
      return {
        key: e.key,
        title: e.title,
        league: e.league ?? e.sport ?? '',
        sides: e.home && e.away ? [e.away.name, e.home.name] : null,
        begins: e.begins,
        ends: e.ends,
        hue: e.hue,
        feeds: e.feeds,
        team: e.home?.key ?? e.away?.key,
        follow: e.follow ?? false,
      };
    }
    const [away, home] = e.kind === 'event' ? e.title.split(/ (?:at|vs\.?|v) /i, 2) : [];
    return {
      key: cardId(e),
      title: e.title,
      league: e.sub ?? '',
      sides: away && home ? [away, home] : null,
      begins: e.on?.start ?? e.starts ?? 0,
      ends: e.on?.stop ?? 0,
      hue: e.hue ?? 'sport',
      feeds: [],
      team: undefined,
      follow: e.fav ?? false,
    };
  }
</script>

<script lang="ts">
  import { cardHref, cardPress, eventHref, eventPress, laterMenu } from '../actions';
  import { marks, session } from '../api';
  import { clock } from '../clock.svelte';
  import { around, clockTime } from '../format/time';
  import Icon from './Icon.svelte';
  import IconButton from './IconButton.svelte';
  import { contextMenu, menu as menus, type MenuItems } from './menu.svelte';

  interface Props {
    event: EventLike;
    menu?: () => MenuItems;
    tabindex?: number;
    /** What happens when it is pressed; by default a live one plays and an upcoming one offers what can be done. */
    onpress?: (e: MouseEvent) => void;
    /** Buttons for more than one feed. */
    onfeed?: (feed: { label: string; source?: string }) => void;
  }
  let { event, menu, tabindex, onpress, onfeed }: Props = $props();

  const v = $derived(viewEvent(event));
  const now = $derived(clock.minute);
  const live = $derived(v.begins > 0 && v.begins <= now && (v.ends === 0 || v.ends > now));
  const over = $derived(v.ends > 0 && v.ends <= now);
  const h24 = $derived(session.prefs.clock24);
  const says = $derived.by(() => {
    if (!v.begins) return 'Time unknown';
    if (live) return `Started ${clockTime(v.begins, h24)}`;
    if (over) return 'Over';
    return around(v.begins, now, h24);
  });
  const follow = $derived(v.team ? marks.followed(v.team, v.follow) : v.follow);
  const items = () => menu?.() ?? (full(event) ? laterMenu.event(v, live) : laterMenu.card(event));
  /** Made when a mouse first comes near. */
  let near = $state(false);
  const reminded = $derived(marks.reminded(v.key, 'reminder' in event ? event.reminder : false));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class={['wrap', { over, feeds: v.feeds.length > 1 }]}
  data-hue={v.hue}
  onpointerenter={near ? undefined : (e) => (near = e.pointerType === 'mouse')}
>
  <a
    class="tile art"
    href={full(event) ? eventHref(v) : cardHref(event)}
    onclick={(e) => (onpress ? onpress(e) : full(event) ? eventPress(v, live, e) : cardPress(event, e))}
    data-item
    data-fk={v.key}
    {tabindex}
    draggable="false"
    {@attach contextMenu(items, () => v.title)}
  >
    <span class="top t-small">
      <span class="league cut">{v.league}</span>
      {#if reminded}<Icon name="bellOn" size={0.9375} />{/if}
      {#if follow}<Icon name="starOn" size={0.9375} />{/if}
      <span class="state num">
        {#if live}<span class="lamp"></span>{/if}{says}
      </span>
    </span>
    {#if v.sides}
      <span class="sides t-label"><span class="cut">{v.sides[0]}</span><span class="cut">{v.sides[1]}</span></span>
    {:else}
      <span class="sides t-label"><span class="cut-2">{v.title}</span></span>
    {/if}
    {#if 'why' in event}<span class="t-small ink-2 cut">{event.why}</span>{/if}
  </a>
  {#if v.feeds.length > 1}
    <div class="choice">
      {#each v.feeds.slice(0, 2) as f (f.source ?? f.label)}
        <button type="button" class="feed t-small" tabindex="-1" onclick={() => onfeed?.(f)}>
          <span class="cut">{f.label}</span>
        </button>
      {/each}
      {#if v.feeds.length > 2}<span class="t-small ink-2 num">{v.feeds.length - 2} more</span>{/if}
    </div>
  {/if}
  {#if near}<span class="more">
      <IconButton
        icon="more"
        label="More for {v.title}"
        kind="bare"
        size="s"
        tabindex={-1}
        onclick={(e) => menus.open(items(), { at: e.currentTarget, title: v.title })}
      />
    </span>{/if}
</div>

<style>
  .more {
    position: absolute;
    right: 0.5rem;
    bottom: 0.5rem;
    border-radius: var(--round);
    opacity: 0;
  }
  .more:focus-within {
    opacity: 1;
  }
  .wrap {
    position: relative;
    height: 8.25rem;
  }
  /* Across the room the lines are taller (CardShelf keeps the same room for it). */
  :global([data-tv]) .wrap {
    height: 9.5rem;
  }
  .tile {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 0.375rem;
    height: 100%;
    padding: 0.8125rem 0.875rem;
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--wash);
    color: var(--ink-1);
    overflow: hidden;
    transition: transform var(--quick) var(--ease);
    -webkit-touch-callout: none;
  }
  .tile:focus-visible {
    transform: scale(var(--lift));
  }
  .top {
    display: flex;
    align-items: center;
    gap: 0.4375rem;
    color: var(--ink-2);
  }
  .league {
    flex: 1;
    min-width: 0;
    color: var(--mark);
  }
  .state {
    display: inline-flex;
    align-items: center;
    gap: 0.375rem;
    white-space: nowrap;
  }
  .lamp {
    width: 0.5625rem;
    height: 0.5625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .sides {
    display: grid;
    min-width: 0;
  }
  /* On the reason why it is there, or at the bottom. */
  .sides:not(:last-child) {
    margin-top: auto;
  }
  /* The names stand on the feeds when there is a choice of them. */
  .wrap.feeds .tile {
    padding-bottom: 2.625rem;
  }
  .choice {
    position: absolute;
    inset: auto 0.75rem 0.6875rem 0.875rem;
    display: flex;
    align-items: center;
    gap: 0.375rem;
    min-width: 0;
  }
  .feed {
    position: relative;
    display: flex;
    align-items: center;
    min-width: 0;
    height: 1.5rem;
    padding: 0 0.5rem;
    border-radius: 6px;
    background: var(--lit);
  }
  /* Drawn small, pressed large: 44 px of it under a finger. */
  @media (pointer: coarse) {
    .feed::after {
      content: '';
      position: absolute;
      inset: -0.625rem 0;
    }
  }
  .over .tile {
    background: var(--glass-1);
    color: var(--ink-2);
  }
  /* Large text on a phone: the time takes a line under the league, and the names have the tile from side to side. */
  @media (max-width: 18rem) {
    .tile {
      padding-inline: 0.5rem;
    }
    .top {
      flex-wrap: wrap;
      row-gap: 0;
    }
    .league {
      flex-basis: 4rem;
    }
    /* A feed's button would be a letter or two, over the names: the game's sheet and its menu have the feeds. */
    .choice {
      display: none;
    }
    .wrap.feeds .tile {
      padding-bottom: 0.8125rem;
    }
    .state {
      flex-wrap: wrap;
      white-space: normal;
    }
  }
  @media (hover: hover) {
    .tile:hover {
      background: var(--lit);
    }
    :global(:root:not([data-tv])) .wrap:hover .more {
      opacity: 1;
    }
    .wrap:hover .feed {
      background: var(--wash);
    }
    .feed:hover {
      background: var(--ink-1) !important;
      color: var(--on-ink);
    }
  }
</style>
