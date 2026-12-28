<script lang="ts">
  import { cardHref, cardPress, laterMenu } from '../actions';
  import { house, marks, type Card } from '../api';
  import { clock } from '../clock.svelte';
  import { onNow } from '../format/onair';
  import { left, through } from '../format/time';
  import { look } from '../look.svelte';
  import IconButton from './IconButton.svelte';
  import { contextMenu, menu as menus, type MenuItems } from './menu.svelte';
  import Plate from './Plate.svelte';
  import Progress from './Progress.svelte';

  interface Props {
    card: Card;
    href?: string;
    menu?: () => MenuItems;
    tabindex?: number;
    /** This is what the line is on. Known without being told. */
    on?: boolean | undefined;
  }
  let { card, href, menu, tabindex, on }: Props = $props();
  const now = $derived(clock.minute);
  const program = $derived(onNow(card.on, now));
  const lit = $derived(on ?? (house.line.state === 'busy' && house.line.card?.key === card.key));
  const items = () => menu?.() ?? laterMenu.card(card);
  /** Made when a mouse first comes near, like the tools of a poster. */
  let near = $state(false);
  const fav = $derived(marks.fav(card));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="wrap" data-hue={card.hue} onpointerenter={near ? undefined : (e) => (near = e.pointerType === 'mouse')}>
  <a
    class="tile art"
    href={href ?? cardHref(card)}
    onclick={(e) => cardPress(card, e)}
    data-item
    data-fk={card.key}
    {tabindex}
    draggable="false"
    aria-label="{card.title}{program ? `, ${program.title}` : ''}{lit ? ', playing now' : ''}"
    {@attach contextMenu(items, () => card.title)}
  >
    <span class="top">
      <Plate name={card.title} logo={card.logo} plate={card.plate} hue={card.hue} width={4.5} />
      <span class="who">
        <span class="t-small cut">{card.title}</span>
      </span>
      {#if lit}<span class="lamp"></span>{/if}
    </span>
    <span class="what">
      <span class={['t-label', program && card.on?.next ? 'cut' : 'cut-2']}>
        {program?.title ?? (card.on ? 'Between programs' : card.lock === 'shut' ? 'Locked' : 'No listings')}
      </span>
      {#if program}<span class="t-small ink-2 cut">
          {program.next ? `Then ${program.next}` : program.stop ? left(program.stop - now) : 'Just started'}
        </span>{/if}
    </span>
    <span class="time">
      {#if program?.stop}<Progress
          value={through(program.start, program.stop, now)}
          hue
          label={left(program.stop - now)}
        />{/if}
    </span>
  </a>
  {#if near || look.touch}<span class={['more', { touch: look.touch }]}>
      <IconButton
        icon={fav ? 'starOn' : 'star'}
        label={fav ? `Remove ${card.title} from favorites` : `Add ${card.title} to favorites`}
        kind="bare"
        size="s"
        tabindex={-1}
        pressed={fav}
        onclick={() => marks.setFavorite(card.key, !fav, card.title)}
      />
    </span>{/if}
  {#if near}<span class="more menu">
      <IconButton
        icon="more"
        label="More for {card.title}"
        kind="bare"
        size="s"
        tabindex={-1}
        onclick={(e) => menus.open(items(), { at: e.currentTarget, title: card.title })}
      />
    </span>{/if}
</div>

<style>
  .wrap {
    position: relative;
  }
  .tile {
    position: relative;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    width: 100%;
    height: 8.25rem;
    padding: 0.75rem 0.75rem 0.875rem;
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
  :global([data-tv]) .tile {
    height: 9.5rem;
  }
  .top {
    display: flex;
    align-items: flex-start;
    gap: 0.625rem;
  }
  .who {
    display: grid;
    flex: 1;
    min-width: 0;
    padding-top: 0.125rem;
  }
  .what {
    display: grid;
    min-width: 0;
  }
  .time {
    height: 0.1875rem;
    border-radius: 1px;
    overflow: hidden;
  }
  .lamp {
    width: 0.625rem;
    height: 0.625rem;
    margin: 0.25rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .more {
    position: absolute;
    top: 0.375rem;
    right: 0.375rem;
    border-radius: var(--round);
    background: var(--lit);
    opacity: 0;
  }
  .menu {
    top: auto;
    bottom: 0.625rem;
  }
  .more:focus-within {
    opacity: 1;
  }
  /* A finger does not hover: the star is there, quiet until it says something. */
  .more.touch {
    top: 0;
    right: 0;
    background: none;
    color: var(--ink-3);
    opacity: 1;
  }
  .touch :global([aria-pressed='true']) {
    color: var(--ink-1);
  }
  @media (hover: none) {
    :global(:root:not([data-tv])) .top {
      padding-right: 1.875rem;
    }
  }
  /* Large text on a phone: beside the logo the name would be a letter or two, and the name is what it stands for. */
  @media (max-width: 18rem) {
    .top > :global(.plate) {
      display: none;
    }
  }
  /* Large text on a phone or a tablet: one line holds a few letters of a long name. */
  @media (max-width: 19rem), (min-width: 700px) and (max-width: 43rem) {
    .who > .cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      white-space: normal;
    }
  }
  @media (hover: hover) {
    .wrap:hover .tile {
      background: var(--lit);
    }
    :global(:root:not([data-tv])) .wrap:hover .more {
      opacity: 1;
    }
  }
</style>
