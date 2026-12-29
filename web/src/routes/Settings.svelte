<script lang="ts">
  import { tick, type Component } from 'svelte';
  import { session } from '../lib/api';
  import { saving } from '../lib/api/saving.svelte';
  import { focusFirst } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { settingsShut } from '../lib/pin/shut';
  import { push } from '../lib/push.svelte';
  import { Button, EmptyState, Field, Icon, Skeleton } from '../lib/ui';
  import { router } from '../router';
  import { find, SECTIONS, unsettled, type Section } from './settings';
  import { facts } from './settings/facts.svelte';

  /**
   * Settings: places on the left and one of them open, or the places alone on a phone. One field searches every setting and
   * leads to it. What belongs to the engine is not here.
   */
  const adult = $derived(!session.kid);
  const sections = $derived(SECTIONS.filter((s) => adult || !s.adult));
  let asked = $state<string | undefined>(router.match?.params.section);
  $effect.pre(() => {
    if (router.match?.name === 'settings') asked = router.match.params.section;
  });
  const phone = $derived(look.frame === 'phone');
  const open = $derived<Section | undefined>(
    sections.find((s) => s.id === asked) ?? (phone && !asked ? undefined : sections[0]),
  );
  $effect(() => {
    if (router.match?.name === 'settings') router.title = open ? open.name : 'Settings';
  });
  /** A name in one word too long for a narrow phone's line at twice the size: its page's headings stop growing (below). */
  const long = $derived(/\S{13}/.test(open?.name ?? ''));

  /**
   * Where this device asks for an adult PIN for the household's settings and none is open, a page of them is neither shown nor
   * read: whoever turned that on means the whole of it, also the pages that only list who and what is here.
   */
  // The time of a PIN runs out while a page is open: the locks are then shut here, at that second (lib/api/lockends.svelte.ts).
  const gated = $derived(open?.group === 'house' && settingsShut());
  const askPin = () =>
    void import('../lib/pin').then((m) =>
      m.askPin('Enter an adult PIN to see household settings.', 'settings', undefined, true),
    );
  /** The pad comes by itself once for each page that is opened; after that it is behind the button. */
  let askedFor: string | undefined;
  $effect(() => {
    const id = gated ? open?.id : undefined;
    if (id && id !== askedFor) askPin();
    askedFor = id;
  });

  const SCOPE = {
    profile: 'These settings follow your profile to every device.',
    device: 'These settings are for this device only.',
    household: 'These settings are for the whole household.',
  };
  let q = $state('');
  const found = $derived(find(q, facts));
  // Whether notifications can be had is asked of the browser, which This device does too.
  $effect(() => {
    if (q.trim() && adult) void push.look().catch((err: unknown) => console.warn('notifications', err));
  });
  const nameOf = (id: string) => SECTIONS.find((s) => s.id === id)?.name ?? '';
  const groups = $derived(
    (
      [
        ['you', session.profile?.name ?? 'You'],
        ['house', 'Household'],
        ['more', 'More'],
      ] as const
    ).map(([id, name]) => ({ id, name, list: sections.filter((s) => s.group === id) })),
  );

  // Pages of settings load when they are opened; the last one stays until the next is here.
  let Page = $state.raw<Component>();
  let shown = $state<string>();
  let broke = $state(false);
  $effect(() => {
    const s = open;
    if (!s || gated) return void (shown = undefined);
    broke = false;
    s.load().then(
      (m) => {
        if (open !== s) return;
        Page = m.default;
        shown = s.id;
      },
      () => (broke = true),
    );
  });
  let content = $state<HTMLElement>();
  let rail = $state<HTMLElement>();
  /**
   * The open section is always in sight in the list beside it, which scrolls on its own. Asked again whenever the list or its
   * box changes size: the text grows after the first drawing in TV mode, and when the typeface arrives.
   */
  $effect(() => {
    void open?.id;
    const box = rail;
    if (!box) return;
    const reveal = () => {
      const here = box.querySelector('[aria-current]');
      if (!here) return;
      const at = here.getBoundingClientRect();
      const seen = box.getBoundingClientRect();
      // With room for the focus ring, which the edge of the box would cut.
      if (at.top < seen.top + 12) box.scrollTop -= seen.top + 12 - at.top;
      else if (at.bottom > seen.bottom - 12) box.scrollTop += at.bottom - seen.bottom + 12;
    };
    const watch = new ResizeObserver(reveal);
    watch.observe(box);
    void tick().then(() => {
      const list = box.querySelector('nav');
      if (list) watch.observe(list);
      reveal();
    });
    return () => watch.disconnect();
  });
  function go(e: MouseEvent, href: string) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    // Side by side the places are tabs of one page: Back leaves Settings. On a phone they are pages.
    router.go(href, { replace: !phone });
    // A hit of the search says where the focus goes itself (landing.ts).
    if (look.remote && !new URL(href, document.baseURI).searchParams.has('at'))
      void tick().then(() => setTimeout(() => content && focusFirst(content), 60));
  }
</script>

{#snippet places()}
  <div class="find">
    <Field bind:value={q} label="Find a setting" quiet icon="search" placeholder="Find a setting" clear />
  </div>
  {#if q.trim()}
    <ul data-nav="list" class="found" aria-busy={unsettled(q, facts)}>
      {#each found as e (e.id)}
        {@render hit(e.name, nameOf(e.section), router.href('settings', { section: e.section }, { at: e.id }))}
      {:else}
        <li>
          {#if unsettled(q, facts)}<Skeleton w="60%" />
          {:else}<EmptyState
              small
              title="No matching settings"
              say={adult
                ? 'Try a shorter word, such as theme, subtitles or PIN.'
                : 'Try a shorter word, such as theme or subtitles.'}
            />{/if}
        </li>
      {/each}
    </ul>
  {:else}
    <nav aria-label="Settings" data-nav="list" data-enter="current">
      {#each groups as g (g.id)}
        {#if g.list.length}
          <h2 class="t-small ink-2">{g.name}</h2>
          {#each g.list as s (s.id)}
            <a
              class="t-label place"
              href={router.href('settings', { section: s.id })}
              aria-current={s.id === open?.id ? 'page' : undefined}
              data-autofocus={s.id === open?.id ? '' : undefined}
              onclick={(e) => go(e, e.currentTarget.href)}
            >
              <Icon name={s.icon} size={1.375} />
              <span class="words">
                <span class="cut-2">{s.name}</span>{#if phone}<span class="t-small ink-2 cut-2">
                    {typeof s.about === 'string' ? s.about : s.about(facts)}
                  </span>{/if}
              </span>
              {#if phone}<span class="ink-3"><Icon name="right" size={1.125} /></span>{/if}
            </a>
          {/each}
        {/if}
      {/each}
    </nav>
  {/if}
{/snippet}

{#snippet hit(name: string, where: string, href: string)}
  <li>
    <a
      class="hit"
      {href}
      onclick={(e) => {
        go(e, href);
        if (phone) q = '';
      }}
    >
      <span class="t-label">{name}</span><span class="t-small ink-2">{where}</span>
    </a>
  </li>
{/snippet}

{#if phone && !open}
  <h1 class="t-title">Settings</h1>
  <div class="alone">{@render places()}</div>
{:else}
  <div class={['split', { phone, long }]}>
    <!-- One column for the arrows: Up from the first section finds the search field, also while it is scrolled out of sight. -->
    {#if !phone}<aside data-fixed data-nav={look.tv ? 'column' : undefined} bind:this={rail}>
        <h1 class="t-title">Settings</h1>
        {@render places()}
      </aside>{/if}
    <div class="page" bind:this={content} data-nav={look.tv ? 'column' : undefined} data-enter="first">
      {#if open}
        <header>
          <div class="named">
            <h2 class="t-title">{open.name}</h2>
            <span class="t-small ink-2" role="status">{saving.words}</span>
          </div>
          {#if open.scope}<p class="t-body ink-2">{SCOPE[open.scope]}</p>{/if}
        </header>
        {#if gated}
          <EmptyState
            small
            icon="lock"
            title="Adult PIN needed"
            say="This device asks for it before household settings open."
          >
            <Button kind="primary" data-autofocus onclick={askPin}>Enter PIN</Button>
          </EmptyState>
        {:else if broke}
          <EmptyState small title="Couldn't load settings" say="Check your connection and try again.">
            <Button kind="primary" onclick={() => location.reload()}>Reload</Button>
          </EmptyState>
        {:else if Page && shown === open.id}
          {#key shown}<Page />{/key}
        {:else}
          <Skeleton w="60%" /><Skeleton w="40%" />
        {/if}
      {/if}
    </div>
  </div>
{/if}

<style>
  /* Centered, about 1080 px: the sections beside a column of settings no wider than it reads well. */
  .split {
    display: grid;
    grid-template-columns: 15.5rem minmax(0, 44rem);
    justify-content: center;
    gap: var(--s48);
  }
  .split.phone {
    grid-template-columns: minmax(0, 1fr);
  }
  /* Read from the sofa the names are larger, and each still has its line. */
  :global([data-tv]) .split {
    grid-template-columns: 19rem minmax(0, 44rem);
  }
  aside {
    position: sticky;
    top: calc(var(--bar) + var(--s12));
    align-self: start;
    max-height: calc(100vh - var(--bar) - var(--s32));
    margin: -0.5rem;
    /* Room for the focus ring, so that the edge does not cut it; a bar that shows there is more below. */
    padding: 0.5rem;
    overflow: auto;
    scrollbar-width: thin;
  }
  aside h1 {
    margin-bottom: var(--s12);
  }
  .find {
    margin-bottom: var(--s8);
  }
  .alone {
    max-width: 44rem;
    margin-top: var(--s16);
  }
  nav h2 {
    padding: var(--s16) var(--s12) var(--s4);
  }
  /* With a mouse all sixteen places are in sight on a laptop's screen. */
  :global(:root:not([data-tv])[data-density='compact']) .place {
    min-height: 2.25rem;
  }
  :global(:root:not([data-tv])[data-density='compact']) nav h2 {
    padding-top: var(--s12);
  }
  .place {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: var(--control);
    padding: var(--s4) var(--s12);
    border-radius: var(--round);
    color: var(--ink-2);
  }
  .place[aria-current] {
    background: var(--glass-2);
    color: var(--ink-1);
  }
  .alone .place {
    min-height: 3.5rem;
    color: var(--ink-1);
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  .found {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
  .hit {
    display: grid;
    gap: 0.125rem;
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
    overflow-wrap: break-word;
  }
  /* Large text on a phone: the drawing and the arrow would leave the list of places a few letters of each name. */
  @media (max-width: 18rem) {
    .alone .place > :global(svg),
    .alone .place > .ink-3 {
      display: none;
    }
    .alone .words {
      overflow-wrap: anywhere;
    }
    /* "Recommendations" is one word: the list of places reaches into the page's margins, */
    .alone .place,
    .alone nav h2 {
      margin-inline: calc(-1 * var(--s12));
      padding-inline: var(--s4);
    }
    /* a page's name, and a heading on it ("Troubleshooting"), has the margin at its right, */
    .named h2,
    .page :global(section > h2) {
      margin-right: calc(-1 * var(--s12));
    }
    /* and on the page of that one the headings are a role that fits it, */
    .long header h2,
    .long :global(section > h2) {
      font-size: var(--t-head);
      line-height: var(--t-head-l);
      font-stretch: var(--t-head-w);
    }
  }
  /* on the narrowest a smaller one still. */
  @media (max-width: 11rem) {
    .long header h2,
    .long :global(section > h2) {
      font-size: var(--t-label);
      line-height: var(--t-label-l);
      font-stretch: var(--t-label-w);
    }
  }
  /* Every column may be narrower than what is in it, so that large text wraps and nothing leaves the page. */
  .page {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--s32);
    min-width: 0;
    /* An address, a file's name or a variable is one long word, and wider than a phone with large text. */
    overflow-wrap: break-word;
  }
  header {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    margin-bottom: calc(-1 * var(--s8));
  }
  .named {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--s4) var(--s16);
  }
  .page :global(section) {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  /* What a hit of the search brings to the top stands under the bar, not behind it. */
  .page :global([data-found]) {
    scroll-margin-top: var(--s16);
  }
  /* The bar's own height is the page's scroll padding (base.css); on a narrow phone its name stands under it. */
  @media (max-width: 18rem) {
    .page :global([data-found]) {
      scroll-margin-top: calc(var(--s16) + 3rem);
    }
  }
  /* A button on its own keeps its own width. */
  .page :global(section > .button) {
    justify-self: start;
  }
  /* A hairline between one setting and the next. */
  .page :global(.setting) {
    border-bottom: 1px solid var(--line-1);
    border-radius: 0;
  }
  .page :global(section > h2) {
    margin-bottom: var(--s4);
  }
  @media (hover: hover) {
    .place:hover,
    .hit:hover {
      background: var(--glass-1);
      color: var(--ink-1);
    }
    .place[aria-current]:hover {
      background: var(--glass-2);
    }
  }
</style>
