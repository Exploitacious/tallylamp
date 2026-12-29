<script lang="ts">
  import { cardHref, laterMenu, playCard } from '../actions';
  import { marks, session, type Card } from '../api';
  import { clock } from '../clock.svelte';
  import { calledOf, hourOf } from '../format/words';
  import Icon from './Icon.svelte';
  import IconButton from './IconButton.svelte';
  import { contextMenu, type MenuItems } from './menu.svelte';
  import Poster from './Poster.svelte';

  interface Props {
    card: Card;
    /** Shown width in CSS pixels. */
    width?: number;
    eager?: boolean;
    href?: string;
    menu?: () => MenuItems;
    tabindex?: number;
    /** A second line for the name, where one cuts names that only the rest tells apart. The wall makes room for it. */
    twoLines?: boolean;
  }
  let { card, width = 168, eager = false, href, menu, tabindex, twoLines = false }: Props = $props();
  const why = $derived(card.why ?? hourOf(card, clock.minute, session.prefs.clock24));
  const listed = $derived(marks.listed(card));
  const seen = $derived(marks.seen(card));
  /** The two buttons are made when a mouse first comes near: on a long wall most posters never need them. */
  let near = $state(false);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="card" onpointerenter={near ? undefined : (e) => (near = e.pointerType === 'mouse')}>
  <a
    class="hit"
    href={href ?? cardHref(card)}
    data-item
    data-fk={card.key}
    {tabindex}
    draggable="false"
    {@attach contextMenu(
      () => menu?.() ?? laterMenu.card(card),
      () => calledOf(card, session.prefs.clock24),
    )}
  >
    <Poster {card} {width} {eager} />
    <span class={['title t-label', twoLines ? 'cut-2' : 'cut']}>{card.title}</span>
    <span class="facts t-small num">
      <!-- A pick says why it is here. Else: the year, what is spoken when it is not theirs, and whatever fits after. -->
      {#if why}<span class="cut">{why}</span>{:else}
        {#if card.year}<span>{card.year}</span>{/if}
        {#if card.speech}<span class="said">{card.speech}</span>{/if}
        {#if card.rating}<span class="rate stars">
            <Icon name="starOn" size={0.6875} />{card.rating.toFixed(1)}
          </span>{/if}
        {#if card.badges}<span class="spec">{card.badges.filter((b) => /4K|HDR/.test(b)).join(' ')}</span>{/if}
      {/if}
      <!-- Also beside a recording's hour, which stands where a pick says why. -->
      {#if seen}<span class="rate">
          <Icon name="check" size={0.8125} /><span class={width < 150 || why ? 'vh' : ''}>Watched</span>
        </span>{/if}
    </span>
  </a>
  {#if near}
    <div class="tools">
      <IconButton
        icon="play"
        label="Play {card.title}"
        kind="over"
        size="s"
        tabindex={-1}
        onclick={() => playCard(card)}
      />
      <IconButton
        icon={listed ? 'check' : 'plus'}
        label={listed ? 'On your watchlist' : 'Add to watchlist'}
        kind="over"
        size="s"
        tabindex={-1}
        pressed={listed}
        onclick={() => marks.setListed(card.key, !listed, card.title)}
      />
    </div>
  {/if}
</div>

<style>
  .card {
    position: relative;
    min-width: 0;
  }
  .hit {
    display: grid;
    outline: none;
    -webkit-touch-callout: none;
  }
  .hit :global(.art) {
    transition: transform var(--quick) var(--ease);
  }
  .hit:focus-visible :global(.art) {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: var(--focus-gap);
    transform: scale(var(--lift));
  }
  :global([data-remote]) .hit:focus {
    outline: none;
  }
  :global([data-remote]) .hit:focus :global(.art) {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: var(--focus-gap);
    transform: scale(var(--lift));
  }
  .title {
    margin-top: 0.625rem;
  }
  /* One line: what does not fit whole goes to a second one, which is not shown. */
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 1rem 0.625rem;
    height: var(--t-small-l);
    margin-top: 0.125rem;
    color: var(--ink-2);
    white-space: nowrap;
    overflow: hidden;
  }
  /* What is spoken in it, when that is not theirs, comes before the stars, and in place of what is in the file. */
  .said {
    color: var(--ink-1);
  }
  .said ~ .stars {
    order: 1;
  }
  .said ~ .spec {
    display: none;
  }
  .rate {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  /* Inside the poster's bottom edge. The aspect ratio puts it there whatever the text under it does. */
  .tools {
    position: absolute;
    inset: 0 0 auto;
    aspect-ratio: 2 / 3;
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    padding: 0.5rem;
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--quick) linear;
  }
  @media (hover: hover) {
    :global(:root:not([data-tv])) .card:hover .tools,
    .tools:focus-within {
      opacity: 1;
    }
    :global(:root:not([data-tv])) .card:hover .tools :global(button) {
      pointer-events: auto;
    }
  }
</style>
