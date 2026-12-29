<script lang="ts">
  import { cardHref, cardPress, laterMenu, pageHref, playCard, watchHref } from '../../lib/actions';
  import { house, session, type Lead } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { firstDo, secondDo, type Do } from '../../lib/does';
  import { focus, navHost } from '../../lib/focus';
  import { onNow } from '../../lib/format/onair';
  import { around, clockTime, left, midway, through } from '../../lib/format/time';
  import { calledOf, episodeCode, subOf, teamCode } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { afterFrame } from '../../lib/quiet';
  import {
    Art,
    Button,
    contextMenu,
    Icon,
    IconButton,
    menu,
    Plate,
    Poster,
    Progress,
    rem,
    viewEvent,
  } from '../../lib/ui';
  import { router } from '../../router';

  interface Props {
    lead: Lead;
  }
  let { lead }: Props = $props();

  const card = $derived(lead.card);
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const channel = $derived(card.kind === 'channel');
  const event = $derived(card.kind === 'event' ? viewEvent(card) : undefined);
  /** A booking that is being recorded leads under its own name and with its own end: the broadcast's are not its. */
  const rec = $derived(house.line.card?.key === card.key ? house.line.recording : undefined);
  const on = $derived(rec ? undefined : onNow(card.on, now));
  const live = $derived(
    channel || (event ? event.begins > 0 && event.begins <= now && (!event.ends || event.ends > now) : !!on),
  );
  /** This screen is the one that plays it. */
  const here = $derived(!!house.line.mine && house.line.card?.key === card.key);
  const part = $derived(card.progress?.dur ? card.progress.pos / card.progress.dur : 0);
  const rest = $derived(card.progress && part > 0 ? left(card.progress.dur - card.progress.pos) : lead.left);

  const title = $derived(rec?.card.title ?? (channel ? (on?.title ?? card.title) : card.title));
  const facts = $derived.by((): string[] => {
    if (rec)
      return [
        rec.part ? `Part of ${rec.part}` : rec.card.title === card.title ? '' : card.title,
        `Until ${clockTime(rec.until!, h24)}`,
      ];
    if (channel) return [on ? card.title : '', on?.stop ? left(on.stop - now) : ''];
    if (event)
      return [
        event.league,
        event.begins ? (live ? `Started ${clockTime(event.begins, h24)}` : around(event.begins, now, h24)) : '',
      ];
    if (card.kind === 'episode') return [episodeCode(card.key), card.sub ?? ''];
    if (card.kind === 'recording') return [subOf(card, now, h24) ?? ''];
    return [card.year ? String(card.year) : ''];
  });
  /** What stands where the picture would be, for the things that come without one. */
  const scene = $derived(
    card.wide ? 'art' : channel ? 'plate' : event?.sides ? 'sides' : card.poster ? 'poster' : 'bare',
  );

  const first = $derived.by((): Do => {
    const on = card;
    if (here)
      return { label: 'Return to player', icon: 'expand', run: () => router.go(watchHref(on.play?.key ?? on.key)) };
    if (event && !live) return firstDo(on, now);
    const label = /^resume$/i.test(lead.action) && rest ? `Resume, ${rest}` : lead.action;
    return { label, icon: 'play', run: () => playCard(on) };
  });
  const second = $derived(secondDo(card, now));

  const wide = $derived(look.frame === 'phone' && innerWidth < 700 ? innerWidth : innerWidth * 0.62);
  const items = () => laterMenu.card(card);
  const name = () => calledOf(card, h24);
  /** Coming in with the arrows from anywhere: to the button that matters. */
  const toFirst = () => {
    const el = document.querySelector<HTMLElement>('[data-fk="lead"]');
    if (el) focus(el);
    return !!el;
  };
  /**
   * Ready for Enter, unless the person is already somewhere. Once the page is on screen, because taking the focus lays it out. The ring
   * shows from the first key on: somebody with a mouse did not ask for it. A finger needs neither.
   */
  const ready = (el: HTMLElement) => {
    const take = () => {
      const at = document.activeElement;
      if (look.touch || (at && at !== document.body && at.tagName !== 'MAIN')) return;
      el.toggleAttribute('data-unasked', !look.remote);
      el.focus({ preventScroll: true });
    };
    const asked = () => el.removeAttribute('data-unasked');
    const drop = afterFrame(take);
    addEventListener('keydown', asked, { capture: true, once: true });
    el.addEventListener('blur', asked);
    return () => {
      drop();
      removeEventListener('keydown', asked, { capture: true });
      el.removeEventListener('blur', asked);
    };
  };
</script>

<section
  class={['lead', scene]}
  data-hue={card.hue ?? (event ? 'sport' : 'film')}
  data-nav="free"
  data-reveal
  aria-labelledby="lead-title"
  {@attach navHost({ enter: toFirst })}
  {@attach contextMenu(items, name)}
>
  <!-- The picture is a way in for a pointer; the title and the buttons say the same to everybody else. -->
  <a
    class="scene"
    href={cardHref(card)}
    onclick={(e) => cardPress(card, e)}
    tabindex="-1"
    aria-hidden="true"
    draggable="false"
  >
    {#if scene === 'art'}
      <span class="picture"><Art id={card.wide} width={wide} tone={card.tone} eager /></span>
    {:else}
      <span class="ring"></span>
      {#if scene === 'plate'}
        <span class="stand">
          <Plate
            name={card.title}
            logo={card.logo}
            plate={card.plate}
            hue={card.hue}
            width={look.frame === 'phone' ? 9 : 15}
          />
        </span>
      {:else if scene === 'sides' && event?.sides}
        <span class="stand pair">
          <Plate name={teamCode(event.sides[0])} hue={event.hue as 'sport'} width={look.frame === 'phone' ? 7 : 11} />
          <Plate name={teamCode(event.sides[1])} hue={event.hue as 'sport'} width={look.frame === 'phone' ? 7 : 11} />
        </span>
      {:else if scene === 'poster'}
        <span class="stand tall"><Poster {card} width={rem() * 14} eager /></span>
      {/if}
    {/if}
  </a>

  <div class="words">
    <p class="reason t-label">
      {#if live}<span class="lamp"></span>{/if}<span>{lead.reason}</span>
    </p>
    <h2 class={['t-display', { two: lead.plot && !event?.sides }]} id="lead-title">
      <a href={pageHref(card)} tabindex={look.remote ? -1 : undefined}>
        {#if event?.sides}<span class="side">{event.sides[0]}</span>
          <span class="side">{event.sides[1]}</span>{:else}{title}{/if}
      </a>
    </h2>
    <p class="facts t-label num">
      {#each facts.filter(Boolean) as f, i (i)}<span class="cut" style:flex-shrink={f.length > 16 ? 1 : 0}>
          {f}
        </span>{/each}
      {#if card.rating}<span class="rate"><Icon name="starOn" size={0.8125} />{card.rating.toFixed(1)}</span>{/if}
      {#if card.badges?.includes('4K')}<span>4K</span>{/if}
      {#if card.inHouse}<span class="rate"><Icon name="inHouse" size={1} />Saved on server</span>{/if}
    </p>
    {#if on?.stop && on.stop > on.start}
      <div class="rail t-small num" data-hue={card.hue}>
        <span>{clockTime(on.start, h24)}</span>
        <Progress value={through(on.start, on.stop, now)} hue label={left(on.stop - now)} />
        <span>{clockTime(on.stop, h24)}</span>
      </div>
    {:else if part > 0}
      <div class="rail"><Progress value={part} label={rest} /></div>
    {/if}
    <!-- What the program is about goes only under its own name. -->
    {#if lead.plot && (!rec || rec.card.title === card.on?.title)}<p class="plot t-body cut-2">{lead.plot}</p>
    {:else if on?.next}<p class="plot t-body cut">{midway(`Then ${on.next}`)}</p>{/if}
    <div class="do" data-nav="row">
      <Button
        kind="primary"
        size="l"
        icon={first.icon}
        onclick={first.run}
        data-autofocus
        data-fk="lead"
        {@attach ready}
      >
        {first.label}
      </Button>
      {#if second}<Button size="l" icon={second.icon} onclick={second.run} data-fk="lead-2">{second.label}</Button>{/if}
      <IconButton
        icon="more"
        label="More for {card.title}"
        onclick={(e) => menu.open(items(), { at: e.currentTarget, title: name() })}
      />
    </div>
  </div>
</section>

<style>
  .lead {
    --stage: var(--glass-1);
    position: relative;
    display: flex;
    height: min(26.25rem, 54vh);
    min-height: 21.5rem;
    border-radius: var(--tube-l);
    corner-shape: squircle;
    background: var(--stage);
    overflow: hidden;
  }
  .lead:not(.art) {
    --stage: var(--wash);
  }
  .scene {
    position: absolute;
    inset: 0;
    overflow: hidden;
  }
  /* Solid glass under the words, clear where the picture is. */
  .picture {
    position: absolute;
    inset: 0 0 0 38%;
    -webkit-mask-image: linear-gradient(to right, transparent 4%, var(--video) 46%);
    mask-image: linear-gradient(to right, transparent 4%, var(--video) 46%);
  }
  .ring {
    position: absolute;
    top: 50%;
    left: 74%;
    width: 38rem;
    height: 38rem;
    margin: -19rem 0 0 -19rem;
    border-radius: 50%;
    border: 4.5rem solid var(--lit);
  }
  .stand {
    position: absolute;
    top: 50%;
    left: 74%;
    transform: translate(-50%, -50%);
  }
  .pair {
    display: grid;
    grid-auto-flow: column;
    gap: var(--s12);
  }
  .pair > :global(.plate) {
    background: var(--glass-0);
  }
  .tall {
    width: 13.5rem;
  }

  .words {
    position: relative;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: var(--s12);
    width: 47%;
    max-width: 38rem;
    padding: var(--s24) var(--s16) var(--s24) 2.5rem;
    pointer-events: none;
  }
  .words :global(:is(a, button)) {
    pointer-events: auto;
  }
  .reason {
    display: flex;
    align-items: center;
    gap: var(--s8);
    color: var(--ink-2);
  }
  .lamp {
    flex: none;
    width: 0.625rem;
    height: 0.625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  h2 {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    margin-top: calc(-1 * var(--s4));
    overflow: hidden;
    overflow-wrap: break-word;
  }
  .two {
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }
  /* A team's name is whole: where a line has no room for it, it takes two. */
  .side {
    display: block;
  }
  h2 a {
    /* A title of two lines is two boxes with a sliver between them, and a press there went to the picture behind. */
    padding-block: 0.08em;
    border-radius: var(--cell);
    text-decoration: underline;
    text-decoration-color: transparent;
    text-decoration-thickness: 2px;
    text-underline-offset: 0.16em;
  }
  h2 a:hover {
    text-decoration-color: var(--ink-3);
  }
  /* What does not fit beside its neighbor, the time left for one, takes the next line. */
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0 0.875rem;
    min-width: 0;
  }
  .facts > span {
    min-width: 0;
  }
  /* Large text on a narrow phone: "1 hour 26 minutes left" is longer than the card is wide. */
  @media (max-width: 19rem) {
    .facts > .cut {
      white-space: normal;
    }
  }
  .facts .rate {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 0.25rem;
  }
  .rail {
    display: flex;
    align-items: center;
    gap: 0.625rem;
    max-width: 24rem;
    color: var(--ink-2);
  }
  .rail > :global(.progress) {
    flex: 1;
  }
  .plot {
    max-width: 29rem;
    color: var(--ink-2);
  }
  .do {
    display: flex;
    align-items: center;
    gap: var(--s8);
    margin-top: var(--s8);
  }
  .do > :global(.button) {
    flex: 0 1 auto;
    min-width: 0;
  }
  /* On a colored stage a resting button is a piece of the room. */
  .lead:not(.art) .do > :global(.plain) {
    background: var(--glass-0);
  }
  /* Two plates stand further to the right than a picture begins: the names get that room. */
  .sides .words {
    width: 50%;
  }
  :global([data-tv]) .words {
    padding-left: 2.25rem;
  }
  /* A desktop with text set large: the card is as tall as what it says, and a button keeps its words and takes a line. */
  @media (min-width: 1000px) and (max-width: 60rem) {
    :global(:root:not([data-tv])) .lead {
      height: auto;
    }
    .do {
      flex-wrap: wrap;
    }
    .do > :global(.button) {
      min-width: min-content;
    }
    /* The words have half the card: a long title takes the smaller role, and a third line. */
    :global(:root:not([data-tv])) h2 {
      font-size: var(--t-title);
      line-height: var(--t-title-l);
      font-stretch: var(--t-title-w);
      -webkit-line-clamp: 3;
      line-clamp: 3;
    }
    /* Two plates, which grow with the text, stay in the card. */
    .pair > :global(.plate) {
      max-width: 17vw;
    }
  }

  /*
   * A phone: the picture first, from edge to edge, the words where it has faded. And a window that holds as little as one,
   * because its text is set large.
   */
  @media (max-width: 699px), (max-width: 999px) and (max-width: 43rem) {
    :global(:root:not([data-tv])) .lead {
      display: block;
      height: auto;
      min-height: 25.5rem;
      margin: calc(-1 * var(--s16)) calc(-1 * var(--gutter)) 0;
      border-radius: 0;
      background: none;
    }
    :global(:root:not([data-tv])) .scene {
      position: relative;
      display: block;
      inset: auto;
      height: 14.5rem;
      background: var(--stage);
      -webkit-mask-image: linear-gradient(var(--video) 50%, transparent 94%);
      mask-image: linear-gradient(var(--video) 50%, transparent 94%);
    }
    :global(:root:not([data-tv])) .picture {
      inset: 0;
      -webkit-mask-image: none;
      mask-image: none;
    }
    :global(:root:not([data-tv])) :is(.ring, .stand) {
      left: 50%;
    }
    :global(:root:not([data-tv])) .ring {
      top: 44%;
      width: 24rem;
      height: 24rem;
      margin: -12rem 0 0 -12rem;
      border-width: 3rem;
    }
    :global(:root:not([data-tv])) .stand {
      top: 44%;
    }
    :global(:root:not([data-tv])) .tall {
      width: 7.5rem;
    }
    :global(:root:not([data-tv])) .words {
      width: auto;
      max-width: none;
      margin-top: -2.25rem;
      padding: 0 var(--gutter);
      gap: var(--s8);
    }
    :global(:root:not([data-tv])) :is(.rail, .plot) {
      max-width: none;
    }
    /* One wide button for a thumb. What the second one does is in the menu beside it, which goes under at large text. */
    :global(:root:not([data-tv])) .do {
      flex-wrap: wrap;
    }
    :global(:root:not([data-tv])) .do > :global(.primary) {
      flex: 1 1 auto;
      min-width: min-content;
    }
    :global(:root:not([data-tv])) .do > :global(.plain.button) {
      display: none;
    }
    :global(:root:not([data-tv])) .do > :global(.ib) {
      width: calc(var(--control) + 0.5rem);
      height: calc(var(--control) + 0.5rem);
      background: var(--glass-2);
      color: var(--ink-1);
    }
  }
  /* Large text on a narrow phone: the title takes the smaller role, and two plates share the width. */
  @media (max-width: 19rem) {
    :global(:root:not([data-tv])) h2 {
      font-size: var(--t-title);
      line-height: var(--t-title-l);
      font-stretch: var(--t-title-w);
      -webkit-line-clamp: 4;
      line-clamp: 4;
    }
    .pair > :global(.plate) {
      max-width: 42vw;
    }
    /* Such text is often on a short phone too: the picture takes no more than leaves the name in sight. */
    :global(:root:not([data-tv])) .lead {
      min-height: 0;
    }
    :global(:root:not([data-tv])) .scene {
      height: min(14.5rem, 30vh);
    }
    :global(:root:not([data-tv])) .tall {
      width: min(7.5rem, 17vh);
    }
    /* A plate has a name at its foot, so it stands above the first of the words, which begin in the picture. */
    :global(:root:not([data-tv])) .stand:not(.tall) {
      top: calc((min(14.5rem, 30vh) - 2.25rem) / 2);
    }
    .stand > :global(.plate) {
      max-width: calc((min(14.5rem, 30vh) - 2.75rem) * 1.6);
    }
  }
</style>
