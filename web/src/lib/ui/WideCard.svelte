<script lang="ts">
  import { cardHref, cardPress, laterMenu, pressPlay, watchHref } from '../actions';
  import { session, type Card } from '../api';
  import { clock } from '../clock.svelte';
  import { left } from '../format/time';
  import { calledOf, episodeCode, hourOf, subOf } from '../format/words';
  import Icon from './Icon.svelte';
  import IconButton from './IconButton.svelte';
  import { contextMenu, menu as menus, type MenuItems } from './menu.svelte';
  import Wide from './Wide.svelte';

  interface Props {
    card: Card;
    width?: number;
    eager?: boolean;
    href?: string;
    menu?: () => MenuItems;
    /** Takes the place of the line this would write itself. */
    sub?: string | undefined;
    tabindex?: number;
  }
  let { card, width = 288, eager = false, href, menu, sub, tabindex }: Props = $props();

  const line = $derived.by(() => {
    if (sub !== undefined) return sub;
    const p = card.progress;
    const rest = p && p.dur > p.pos ? left(p.dur - p.pos) : '';
    // Which one: the episode, or the hour of a recording that goes by its channel.
    const what = card.kind === 'episode' ? episodeCode(card.key) : hourOf(card, clock.minute, session.prefs.clock24);
    if (rest) return [what, rest].filter(Boolean).join(', ');
    return subOf(card, clock.minute, session.prefs.clock24) || [what, card.year].filter(Boolean).join(', ');
  });
  const live = $derived(card.kind === 'recording' && !!card.on && card.on.stop > clock.minute);
  /** A film somebody is in the middle of goes on where it was; one nobody started opens its page. */
  const resumes = $derived(card.kind === 'film' && !!card.progress && !!card.play);
  const items = () => menu?.() ?? laterMenu.card(card);
  /** Over its menu nothing stands beside the name: there the hour goes with it. */
  const name = () => calledOf(card, session.prefs.clock24);
</script>

<div class="card">
  <a
    class="hit"
    href={href ?? (resumes ? watchHref(card.key) : cardHref(card))}
    onclick={(e) => (resumes ? pressPlay(card, e) : cardPress(card, e))}
    data-item
    data-fk={card.key}
    {tabindex}
    draggable="false"
    {@attach contextMenu(items, name)}
  >
    <span class="picture">
      <Wide {card} {width} {eager} />
      {#if card.play && (resumes || card.kind !== 'film')}<span class="go"><Icon name="play" size={1.5} /></span>{/if}
    </span>
    <span class="title t-label cut">{card.title}</span>
    <span class="sub t-small num cut">
      {#if live}<span class="lamp"></span>{/if}{line}
    </span>
  </a>
  <span class="more">
    <IconButton
      icon="more"
      label="More for {card.title}"
      size="s"
      tabindex={-1}
      onclick={(e) => menus.open(items(), { at: e.currentTarget, title: name() })}
    />
  </span>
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
  .picture {
    position: relative;
    display: block;
    transition: transform var(--quick) var(--ease);
  }
  .hit:focus-visible .picture {
    transform: scale(var(--lift));
  }
  .hit:focus-visible .picture :global(.art) {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: var(--focus-gap);
  }
  :global([data-remote]) .hit:focus {
    outline: none;
  }
  .title {
    margin-top: 0.625rem;
    padding-right: 2rem;
  }
  .sub {
    display: block;
    margin-top: 0.125rem;
    padding-right: 2rem;
    color: var(--ink-2);
  }
  .lamp {
    display: inline-block;
    width: 0.5rem;
    height: 0.5rem;
    margin-right: 0.375rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .go {
    position: absolute;
    left: 0.625rem;
    bottom: 1.25rem;
    display: grid;
    place-items: center;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: var(--round);
    background: var(--over);
    color: var(--over-ink);
    opacity: 0;
    transition: opacity var(--quick) linear;
  }
  .more {
    position: absolute;
    right: -0.25rem;
    bottom: 0;
    opacity: 0;
  }
  .more:focus-within {
    opacity: 1;
  }
  /* Large text on a phone: the button stops growing, and stays in the room the words leave it. */
  @media (max-width: 18rem) {
    .more {
      right: 0;
    }
    .more > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
  @media (hover: hover) {
    :global(:root:not([data-tv])) .card:hover :is(.go, .more) {
      opacity: 1;
    }
  }
  @media (hover: none) {
    :global(:root:not([data-tv])) .more {
      opacity: 1;
    }
  }
</style>
