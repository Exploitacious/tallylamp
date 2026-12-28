<script lang="ts">
  import { pressPlay, watchHref } from '../../lib/actions';
  import { marks, type Card, type EpisodeLine } from '../../lib/api';
  import { setSeen } from '../../lib/api/acts';
  import { dateOf, left, span } from '../../lib/format/time';
  import { look } from '../../lib/look.svelte';
  import { Art, contextMenu, Icon, IconButton, menu, Progress, type MenuItems } from '../../lib/ui';

  interface Props {
    episode: EpisodeLine;
    card: Card;
    /** The one to watch next. */
    next: boolean;
    items: () => MenuItems;
  }
  let { episode: e, card, next, items }: Props = $props();
  const seen = $derived(marks.seen(e));
  const part = $derived(!seen && e.progress?.dur ? e.progress : undefined);
  const name = $derived(e.name || `Episode ${e.number}`);
  const aired = $derived(e.aired && /^\d{4}-\d\d-\d\d$/.test(e.aired) ? dateOf(e.aired) : '');
  const line = $derived(
    [part ? left(part.dur - part.pos) : e.runtimeMin ? span(e.runtimeMin * 60) : '', aired].filter(Boolean),
  );
</script>

<li class={['row', { next, seen }]} data-nav="row" data-episode={e.key}>
  <a
    class="hit"
    href={watchHref(e.key)}
    onclick={(ev) => pressPlay(card, ev)}
    data-item
    data-fk={e.key}
    aria-current={next ? 'true' : undefined}
    aria-label="{e.number}. {name}{next ? ', next' : ''}{seen ? ', watched' : ''}. {line.join(', ')}"
    draggable="false"
    {@attach contextMenu(items, () => name)}
  >
    <span class="still art">
      <Art id={e.stillId} width={look.frame === 'phone' ? 144 : 200}>
        {#snippet instead()}<span class="blank t-title num">{e.number}</span>{/snippet}
      </Art>
      {#if part}<span class="place"><Progress value={part.pos / part.dur} over /></span>{/if}
      <span class="go"><Icon name="play" size={1.5} /></span>
    </span>
    <span class="words">
      <span class="t-label name"><span class="num">{e.number}.</span> {name}</span>
      <span class="t-small ink-2 num facts">
        {#if next}<span class="mark">{part ? 'Continue' : 'Next'}</span>{/if}
        {#each line as x (x)}<span>{x}</span>{/each}
        {#if e.line}<span>{e.line}</span>{/if}
        {#if e.inHouse}<span class="here"><Icon name="inHouse" size={1} />Saved on server</span>{/if}
      </span>
      {#if e.plot}<span class="plot t-body ink-2 cut-2">{e.plot}</span>{/if}
    </span>
  </a>
  <span class="tools">
    <IconButton
      icon="check"
      label={seen ? 'Watched. Press to mark as unwatched.' : 'Mark as watched'}
      pressed={seen}
      class="tick"
      onclick={() => setSeen(e.key, !seen, name)}
    />
    <IconButton
      icon="more"
      label="More for {name}"
      onclick={(ev) => menu.open(items(), { at: ev.currentTarget, title: name })}
    />
  </span>
</li>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: var(--s8);
    margin-inline: calc(-1 * var(--s12));
    padding-right: var(--s12);
    border-radius: var(--tube);
    corner-shape: squircle;
    content-visibility: auto;
    contain-intrinsic-size: auto 8rem;
  }
  /* Where large text leaves the words no room beside the picture, they go under it. */
  .hit {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    gap: var(--s24);
    min-width: 0;
    padding: var(--s12);
    border-radius: var(--tube);
    corner-shape: squircle;
    outline-offset: calc(-1 * var(--focus)) !important;
    -webkit-touch-callout: none;
  }
  .still {
    position: relative;
    flex: none;
    align-self: flex-start;
    width: 11.25rem;
    max-width: 100%;
    aspect-ratio: 16 / 9;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    overflow: hidden;
    background: var(--glass-1);
  }
  .still::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    corner-shape: inherit;
    box-shadow: inset 0 0 0 1px var(--line-1);
    pointer-events: none;
  }
  .blank {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: var(--wash);
    color: var(--ink-2);
  }
  .place {
    position: absolute;
    inset: auto 0.5rem 0.5rem;
  }
  .go {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: var(--over-soft);
    color: var(--over-ink);
    opacity: 0;
    transition: opacity var(--quick) linear;
  }
  .words {
    display: grid;
    flex: 1 1 12rem;
    align-content: start;
    gap: 0.25rem;
    min-width: 0;
    padding-top: 0.125rem;
  }
  .name {
    overflow-wrap: anywhere;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s12);
  }
  .plot {
    max-width: 44rem;
    margin-top: 0.125rem;
  }
  .next {
    background: var(--glass-1);
  }
  .mark {
    color: var(--ink-1);
  }
  .here {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  .seen .still :global(img) {
    opacity: 0.55;
  }
  .seen .name {
    color: var(--ink-2);
  }
  .tools {
    display: flex;
    flex: none;
  }
  /* What is watched has a filled mark; what is not shows its hollow one only faintly, so a season reads at a glance. */
  .tools :global(.tick) {
    color: var(--ink-3);
  }
  .tools :global(.tick[aria-pressed='true']) {
    background: var(--glass-3);
    color: var(--ink-1);
  }
  @media (hover: hover) {
    .row:hover {
      background: var(--glass-1);
    }
    :global(:root:not([data-tv])) .hit:hover .go {
      opacity: 1;
    }
  }
  @media (max-width: 639px) {
    :global(:root:not([data-tv])) .row {
      flex-wrap: wrap;
      gap: 0;
      margin-inline: calc(-1 * var(--s8));
      padding-right: 0;
    }
    :global(:root:not([data-tv])) .row .hit {
      flex-basis: calc(100% - var(--control) - var(--s8));
      gap: var(--s12);
      padding: var(--s8);
    }
    :global(:root:not([data-tv])) .still {
      width: 7.5rem;
    }
    :global(:root:not([data-tv])) .words {
      flex-basis: 6rem;
    }
    :global(:root:not([data-tv])) .plot {
      display: none;
    }
    /* The menu is a long press away here; the mark is what a thumb needs. */
    :global(:root:not([data-tv])) .tools :global(.tick) {
      max-width: max(44px, 13vw);
    }
    :global(:root:not([data-tv])) .tools :global(.ib:not(.tick)) {
      display: none;
    }
  }
  /* Large text on a phone: a long word of an episode's name has the air beside it. */
  @media (max-width: 18rem) {
    :global(:root:not([data-tv])) .row .hit {
      padding-inline: var(--s4);
    }
  }
</style>
