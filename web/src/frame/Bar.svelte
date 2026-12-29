<script lang="ts">
  import { flushSync, onMount } from 'svelte';
  import { house, session } from '../lib/api';
  import { look } from '../lib/look.svelte';
  import { finder } from '../lib/search/finder.svelte';
  import { Icon, IconButton, KeyHint, Wordmark, type IconName } from '../lib/ui';
  import { router } from '../router';
  import Avatar from './Avatar.svelte';
  import LampButton from './LampButton.svelte';
  import { lampOf } from './words';

  interface Props {
    onhouse: () => void;
    onperson: () => void;
  }
  let { onhouse, onperson }: Props = $props();

  const PLACES = [
    { tab: 'home', name: 'Home', icon: 'home', href: router.href('home') },
    { tab: 'guide', name: 'Guide', icon: 'guide', href: router.href('guide') },
    { tab: 'events', name: 'Events', icon: 'events', href: router.href('events') },
    { tab: 'movies', name: 'Movies', icon: 'movies', href: router.href('movies') },
    { tab: 'shows', name: 'Shows', icon: 'shows', href: router.href('shows') },
    { tab: 'library', name: 'Library', icon: 'library', href: router.href('library') },
  ] as const satisfies { tab: string; name: string; icon: IconName; href: string }[];
  const going = $derived(router.going ? (router.going as string) : undefined);
  const tab = $derived(going ? tabOf(going) : router.match?.def.tab);
  const browse = $derived(tab === 'shows' ? 'shows' : 'movies');

  function tabOf(name: string): string | undefined {
    return PLACES.find((p) => name === p.tab || name === `${p.tab}All`)?.tab ?? (name === 'channel' ? 'guide' : name);
  }

  /** A page below a place: on a phone its way back and its name take the room of ours. */
  const below = $derived(look.frame === 'phone' && !!router.match && !router.match.def.tab);

  /** In the same breath as the press: a phone only opens its keyboard for a field that takes focus during it. */
  const find = () => flushSync(() => finder.show());

  let scrolled = $state(false);
  /** A page says its own name at its top; the bar takes over once that has scrolled away. */
  let named = $state(false);
  onMount(() => {
    const read = () => {
      const y = scrollY;
      const s = y > 2;
      if (s !== scrolled) scrolled = s;
      if (y > 120 !== named) named = y > 120;
    };
    // Not read now: a new page is at its top, and asking would lay it out in the middle of being built.
    addEventListener('scroll', read, { passive: true });
    return () => removeEventListener('scroll', read);
  });
</script>

<!-- A phone's buttons stand at the far end of its bar: a line of their own for the arrows, or a way down would be nearer. -->
<header class={['bar', look.frame, { scrolled }]} data-fixed data-nav={look.remote && !look.tv ? 'row' : undefined}>
  {#if below}
    <IconButton icon="back" label="Back" kind="bare" onclick={() => router.back()} />
    <span class={['where t-head cut', { named }]}>{router.title}</span>
  {:else}
    <a class="name" href={router.href('home')} aria-label="Tallylamp, home" tabindex={look.remote ? -1 : undefined}>
      <Wordmark lamp={lampOf(house.line, house.prompts)} size={look.frame === 'phone' ? 1.125 : 1.25} />
    </a>
  {/if}

  {#if look.frame !== 'phone'}
    <nav aria-label="Main menu" data-nav="row" data-enter="current">
      {#each PLACES as p (p.tab)}
        <a class="place t-label" href={p.href} aria-current={tab === p.tab ? 'page' : undefined}>{p.name}</a>
      {/each}
    </nav>
  {/if}

  <div class="right" data-nav={look.tv ? 'row' : undefined}>
    {#if look.frame === 'desktop'}
      <button type="button" class="find-box t-label" onclick={find} aria-label="Search" aria-keyshortcuts="/ Control+K">
        <Icon name="search" size={1.25} />
        <span class="all">Search channels, games, movies</span><span class="word">Search</span>
        <KeyHint keys="/" />
      </button>
      <LampButton onpress={onhouse} />
    {:else if look.frame === 'tv'}
      <LampButton onpress={onhouse} />
      <button type="button" class="place find t-label" onclick={find} aria-label="Search">
        <Icon name="search" size={1.375} />
      </button>
    {:else}
      <LampButton onpress={onhouse} small />
      <IconButton icon="search" label="Search" kind="bare" onclick={find} />
    {/if}
    {#if session.profile}
      <button
        type="button"
        class="person"
        aria-label="{session.profile.name}: profiles, appearance and settings"
        onclick={onperson}
      >
        <Avatar profile={session.profile} size={look.frame === 'phone' ? 1.875 : 2} />
      </button>
    {/if}
  </div>
</header>

{#if look.frame === 'phone'}
  <nav class="tabs" aria-label="Main menu" data-fixed data-nav={look.remote ? 'row' : undefined} data-enter="current">
    {#each [PLACES[0], PLACES[1], PLACES[2], { ...PLACES[3], name: 'Browse', tab: browse, href: router.href(browse) }, PLACES[5]] as p (p.name)}
      <a class="t-small" href={p.href} aria-current={tab === p.tab ? 'page' : undefined}>
        <Icon name={p.icon} size={1.5} />{p.name}
      </a>
    {/each}
  </nav>
{/if}

<style>
  .bar {
    position: sticky;
    top: 0;
    z-index: 30;
    display: flex;
    align-items: center;
    gap: min(var(--s32), 2.5vw);
    height: calc(var(--bar) + env(safe-area-inset-top, 0px));
    padding: env(safe-area-inset-top, 0px) var(--gutter) 0;
    background: var(--glass-0);
  }
  /* No border until something passes under it. */
  .bar::after {
    content: '';
    position: absolute;
    inset: auto 0 0;
    height: 1px;
    background: var(--line-1);
    opacity: 0;
    transition: opacity var(--quick) linear;
  }
  .scrolled::after {
    opacity: 1;
  }
  .name {
    display: block;
    flex: none;
    border-radius: var(--cell);
  }
  nav {
    display: flex;
    align-self: stretch;
  }
  .place {
    position: relative;
    display: flex;
    align-items: center;
    padding: 0 0.875rem;
    color: var(--ink-2);
    border-radius: var(--cell);
  }
  .place:focus-visible {
    outline-offset: -0.375rem;
    border-radius: 0.875rem;
  }
  /* The place you are in is marked on the top edge, where a camera carries its lamp. */
  .place::before {
    content: '';
    position: absolute;
    inset: 0 0.875rem auto;
    height: 0.1875rem;
    background: var(--ink-1);
    opacity: 0;
    transform: scaleX(0.4);
    transition:
      opacity var(--quick) linear,
      transform var(--calm) var(--ease);
  }
  .place[aria-current] {
    color: var(--ink-1);
  }
  .place[aria-current]::before {
    opacity: 1;
    transform: none;
  }
  .right {
    display: flex;
    align-items: center;
    gap: var(--s8);
    margin-left: auto;
    min-width: 0;
  }
  /* It looks like the field it opens. */
  .find-box {
    display: flex;
    align-items: center;
    gap: var(--s8);
    width: 19.5rem;
    overflow: hidden;
    min-height: 2.25rem;
    padding: 0 0.625rem 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
    color: var(--ink-2);
    cursor: text;
  }
  .find-box > :is(.all, .word) {
    flex: 1;
    text-align: left;
    white-space: nowrap;
  }
  .find-box > .word {
    display: none;
  }
  /* What is playing is a name, and the field's words are a hint: the field gives way first, down to its magnifier. */
  .find-box {
    flex-shrink: 10000; /* one px taken from the name ends it in dots */
    container-type: inline-size;
  }
  /* Beside a long name the hint is one word, and not the beginning of a sentence. */
  @container (min-width: 9.001rem) and (max-width: 17.75rem) {
    .find-box > .all {
      display: none;
    }
    .find-box > .word {
      display: block;
    }
  }
  @container (max-width: 9rem) {
    .find-box > :global(:not(svg)) {
      display: none;
    }
  }
  .person {
    display: grid;
    place-items: center;
    width: var(--control);
    height: var(--control);
    margin-right: calc((2rem - var(--control)) / 2);
    border-radius: 0.75rem;
    corner-shape: squircle;
  }
  @media (hover: hover) {
    .place:hover {
      color: var(--ink-1);
    }
    .find-box:hover {
      background: var(--glass-3);
    }
  }

  /*
   * Text set large grows everything here in step, and the window does not. Where the field would be a few letters it is its
   * button, and the places close up; where even that is too much they scroll, and every button stays on the screen.
   */
  .desktop nav {
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  /* The right end gives way before the places do, down to its three buttons: the field narrows, then the lamp's words. */
  .desktop .right {
    flex-shrink: 10000; /* all but nothing is taken from the places first: a hundredth cut their last word */
    min-width: calc(3 * var(--control) + 2 * var(--s8));
  }
  .desktop .right > :global(button) {
    min-width: var(--control);
  }
  @media (max-width: 61rem) {
    .desktop {
      gap: var(--s8);
      padding-inline: 2.5vw;
    }
    .desktop .name > :global(svg) {
      max-width: 11vw;
    }
    .desktop .right {
      gap: 0;
      min-width: calc(3 * var(--control));
    }
    .desktop .place {
      padding-inline: 0.25rem;
    }
    .desktop .place::before {
      inset-inline: 0.25rem;
    }
    .find-box {
      justify-content: center;
      width: var(--control);
      padding: 0;
    }
    .find-box > :global(:not(svg)) {
      display: none;
    }
  }

  .phone {
    gap: var(--s8);
  }
  /* A phone with large text: the buttons stop growing and the name gives up its width, so that all of them fit. */
  .phone .name {
    flex: 0 1 auto;
    min-width: 0;
  }
  .phone .right {
    flex-shrink: 0;
  }
  .phone .right > :global(button) {
    min-width: 44px;
    max-width: max(44px, 13vw);
  }
  .phone .person {
    grid-template-columns: minmax(0, 1fr);
  }
  .phone .person > :global(.face) {
    max-width: 100%;
    height: auto;
    aspect-ratio: 1;
  }
  .phone > :global(.ib) {
    margin-left: -0.625rem;
  }
  .where {
    flex: 1;
    min-width: 0;
    opacity: 0;
    transition: opacity var(--quick) linear;
  }
  .where.named {
    opacity: 1;
  }
  /*
   * Large text on a phone: beside the buttons the name would be a letter or two, so it stands under the bar, over the page
   * that has scrolled beneath it. Its room above and below is a border: a clamp shows the next line in its own padding.
   */
  @media (max-width: 19rem) {
    .phone .where {
      position: absolute;
      inset: 100% 0 auto;
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      padding-inline: var(--s8);
      border-block: var(--s4) solid var(--glass-0);
      /* A label's size: "Recommendations" is one word, and a heading's is wider than the phone. */
      font-size: var(--t-label);
      line-height: var(--t-label-l);
      font-stretch: var(--t-label-w);
      background: var(--glass-0);
      box-shadow: 0 1px var(--line-1);
      white-space: normal;
      visibility: hidden;
      pointer-events: none;
    }
    .phone .where.named {
      visibility: visible;
    }
  }
  .phone .right {
    gap: 0;
  }
  .tv {
    padding: 0.75rem var(--gutter) 0; /* the top of the picture may be cut off */
  }
  .tv .place {
    align-self: center;
    height: 2.5rem;
    border-radius: var(--round);
  }
  .tv .place::before {
    inset: auto 0.875rem 0.125rem;
  }
  .tv .place:focus {
    outline-offset: 0;
  }
  .tabs {
    position: fixed;
    inset: auto 0 0;
    z-index: 30;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    height: var(--tabs);
    padding-bottom: env(safe-area-inset-bottom, 0px);
    background: var(--glass-0);
    box-shadow: 0 -1px var(--line-1);
  }
  .tabs a {
    position: relative;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 0.1875rem;
    color: var(--ink-2);
  }
  .tabs a::before {
    content: '';
    position: absolute;
    inset: 0 calc(50% - 1rem) auto;
    height: 0.1875rem;
    background: var(--ink-1);
    opacity: 0;
  }
  .tabs a[aria-current] {
    color: var(--ink-1);
  }
  .tabs a[aria-current]::before {
    opacity: 1;
  }
  .tabs a:active :global(svg) {
    transform: scale(0.92);
  }
  /* Five words do not stand side by side at large text: the pictures do, and the words are still each tab's name. */
  @media (max-width: 16rem) {
    .tabs a {
      overflow: hidden;
      text-indent: -200vw;
      white-space: nowrap;
    }
  }
</style>
