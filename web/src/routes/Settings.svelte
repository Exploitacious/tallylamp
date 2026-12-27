<script lang="ts">
  import { tick, type Component } from 'svelte';
  import { session } from '../lib/api';
  import { focusFirst } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { Button, EmptyState, Field, Icon, Skeleton } from '../lib/ui';
  import { router } from '../router';
  import { find, SECTIONS, type Section } from './settings';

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

  let q = $state('');
  const found = $derived(find(q, adult, !look.touch || look.tv));
  const nameOf = (id: string) => SECTIONS.find((s) => s.id === id)?.name ?? '';
  const groups = $derived(
    (
      [
        ['you', session.profile?.name ?? 'You'],
        ['house', 'The house'],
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
    if (!s) return;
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
  function go(e: MouseEvent, href: string) {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    // Side by side the places are tabs of one page: Back leaves Settings. On a phone they are pages.
    router.go(href, { replace: !phone });
    // A hit of the search says where the focus goes itself (landing.ts).
    if (look.tv && !new URL(href, document.baseURI).searchParams.has('at'))
      void tick().then(() => setTimeout(() => content && focusFirst(content), 60));
  }
</script>

{#snippet places()}
  <div class="find">
    <Field bind:value={q} label="Find a setting" quiet icon="search" placeholder="Find a setting" clear />
  </div>
  {#if q.trim()}
    <ul data-nav="list" class="found">
      {#each found as e (e.id)}
        {@render hit(e.name, nameOf(e.section), router.href('settings', { section: e.section }, { at: e.id }))}
      {:else}
        <li><EmptyState small title="No setting for that" say="Try one plain word: theme, subtitles, PIN." /></li>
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
                <span class="cut">{s.name}</span>{#if phone}<span class="t-small ink-2 cut">{s.about}</span>{/if}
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
  <div class={['split', { phone }]}>
    {#if !phone}<aside data-fixed>
        <h1 class="t-title">Settings</h1>
        {@render places()}
      </aside>{/if}
    <div class="page" bind:this={content} data-nav={look.tv ? 'column' : undefined} data-enter="first">
      {#if open}
        <h2 class="t-title">{open.name}</h2>
        {#if broke}
          <EmptyState small title="This page didn't load" say="The connection dropped, or a new version just arrived.">
            <Button kind="primary" onclick={() => location.reload()}>Load it again</Button>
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
  .split {
    display: grid;
    grid-template-columns: 15rem minmax(0, 40rem);
    gap: var(--s72);
  }
  .split.phone {
    grid-template-columns: minmax(0, 1fr);
  }
  aside {
    position: sticky;
    top: calc(var(--bar) + var(--s12));
    align-self: start;
    max-height: calc(100vh - var(--bar) - var(--s32));
    margin: -0.25rem;
    padding: 0.25rem;
    overflow: auto;
    scrollbar-width: none;
  }
  aside h1 {
    margin-bottom: var(--s16);
  }
  .find {
    margin-bottom: var(--s8);
  }
  .alone {
    max-width: 40rem;
    margin-top: var(--s16);
  }
  nav h2 {
    padding: var(--s16) var(--s12) var(--s4);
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
    gap: 2px;
  }
  .hit {
    display: grid;
    gap: 0.125rem;
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
  }
  .page {
    display: grid;
    align-content: start;
    gap: var(--s32);
    min-width: 0;
  }
  .page > h2 {
    margin-bottom: calc(-1 * var(--s8));
  }
  .page :global(section) {
    display: grid;
    gap: var(--s4);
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
  @media (max-width: 1199px) {
    .split:not(.phone) {
      gap: var(--s48);
    }
  }
</style>
