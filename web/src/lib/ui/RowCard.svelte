<script lang="ts">
  import type { Snippet } from 'svelte';
  import { cardHref, cardPress } from '../actions';
  import { marks, session, type Card } from '../api';
  import { clock } from '../clock.svelte';
  import { onNow } from '../format/onair';
  import { around, left, midway, through } from '../format/time';
  import { calledOf, episodeCode, facts, subOf } from '../format/words';
  import { cardMenu } from '../menus';
  import Icon from './Icon.svelte';
  import { contextMenu, type MenuItems } from './menu.svelte';
  import Plate from './Plate.svelte';
  import Poster from './Poster.svelte';
  import Progress from './Progress.svelte';
  import Wide from './Wide.svelte';

  interface Props {
    /** Any card, drawn as a line in a list: search, history, lists, phones. */
    card: Card;
    /** Replaces the second line. */
    sub?: string | undefined;
    /** Heads its menu, where the name alone would not say which one it is. */
    heading?: string;
    href?: string;
    menu?: () => MenuItems;
    tabindex?: number;
    /** Highlighted without focus: the top answer while a person types. */
    active?: boolean;
    /** The shape of its picture, for a list where everything lines up. */
    shape?: 'plate' | 'wide' | 'poster' | undefined;
    /** Mark favorites with a star. Off where everything is one. */
    star?: boolean;
    trailing?: Snippet;
  }
  let { card, sub, heading, href, menu, tabindex, active = false, shape, star = true, trailing }: Props = $props();
  const now = $derived(clock.minute);
  const on = $derived(onNow(card.on, now));
  const art = $derived(
    shape ??
      (card.kind === 'channel' || card.kind === 'program' || card.kind === 'event'
        ? 'plate'
        : card.kind === 'episode' || card.kind === 'recording'
          ? 'wide'
          : 'poster'),
  );
  const line = $derived.by(() => {
    if (sub !== undefined) return sub;
    if (card.kind === 'channel') return on ? on.title : card.lock === 'shut' ? 'Locked' : 'No listings';
    if (card.kind === 'program' || card.kind === 'event')
      return [
        card.sub,
        card.starts ? midway(around(card.starts, now, session.prefs.clock24)) : on?.stop ? left(on.stop - now) : '',
      ]
        .filter(Boolean)
        .join(', ');
    const p = card.progress;
    const rest = p && p.dur > p.pos && card.kind !== 'show' ? left(p.dur - p.pos) : '';
    if (card.kind === 'episode') return [episodeCode(card.key), rest || card.sub].filter(Boolean).join(', ');
    return [rest || facts(card), card.speech, subOf(card, now, session.prefs.clock24)].filter(Boolean).join(', ');
  });
</script>

<div class={['row', { active }]}>
  <a
    class="hit"
    href={href ?? cardHref(card)}
    onclick={(e) => cardPress(card, e)}
    data-item
    data-fk={card.key}
    {tabindex}
    draggable="false"
    {@attach contextMenu(
      () => menu?.() ?? cardMenu(card),
      () => heading ?? calledOf(card, session.prefs.clock24),
    )}
  >
    <span class="art-box {art}">
      {#if art === 'plate'}<Plate
          name={card.kind === 'channel' ? card.title : (card.sub ?? card.title)}
          logo={card.logo}
          plate={card.plate}
          hue={card.hue}
          width={4}
        />
      {:else if art === 'wide'}<Wide {card} width={96} />
      {:else}<Poster {card} width={48} />{/if}
    </span>
    <span class="words">
      <span class="t-label cut">{card.title}</span>
      <span class="t-small ink-2 num cut">{line}</span>
      {#if on?.stop && card.kind === 'channel'}<span class="time" data-hue={card.hue}>
          <Progress value={through(on.start, on.stop, now)} hue />
        </span>{/if}
    </span>
    {#if card.inHouse && art === 'poster'}<span class="ink-2" title="Saved on server">
        <Icon name="inHouse" size={1.125} /><span class="vh">Saved on server</span>
      </span>{/if}
    {#if star && card.kind === 'channel' && marks.fav(card)}<span class="ink-2">
        <Icon name="starOn" size={1} />
      </span>{/if}
    {#if card.kind === 'channel' && card.number}<span class="nr t-small num ink-3">{card.number}</span>{/if}
  </a>
  {@render trailing?.()}
</div>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: var(--s8);
    padding-right: var(--s8);
    border-radius: var(--round);
  }
  .hit {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s12);
    min-width: 0;
    min-height: 4rem;
    padding: 0.375rem var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
    -webkit-touch-callout: none;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .art-box {
    flex: none;
    width: 4rem;
  }
  /* A plate is given its width in the markup: where the column is narrower it follows, or it lies over the name. */
  .art-box > :global(*) {
    max-width: 100%;
  }
  .poster {
    width: 2.5rem;
  }
  .wide {
    width: 5.5rem;
  }
  .time {
    max-width: 9rem;
    margin-top: 0.25rem;
  }
  .nr {
    min-width: 1.75rem;
    text-align: right;
  }
  .active {
    background: var(--glass-2);
  }
  /* On a phone one line has room for a few letters of a long name: the name and what is under it take two. */
  @media (max-width: 699px) {
    .words > .cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      white-space: normal;
    }
  }
  /* And on the narrowest the picture gives up part of its width. */
  @media (max-width: 359px) {
    .art-box {
      width: 3rem;
    }
    .wide {
      width: 4rem;
    }
  }
  /* Large text on a phone: the picture would leave the name a few letters, and the name is what it stands for. */
  @media (max-width: 18rem) {
    .art-box {
      display: none;
    }
    /* Nor does the air around the words, or a button that grows as the text does. */
    .hit {
      gap: var(--s8);
      padding-inline: var(--s4);
    }
    .row > :global(.ib) {
      max-width: max(44px, 13vw);
    }
    /* A word longer than the column breaks, and the letters after it are read too. */
    .words > .cut {
      overflow-wrap: anywhere;
      -webkit-line-clamp: 3;
      line-clamp: 3;
    }
  }
  @media (hover: hover) {
    .row:hover {
      background: var(--glass-2);
    }
  }
</style>
