<script lang="ts">
  import { untrack } from 'svelte';
  import { data, nothing, session, type ShelfKind } from '../../lib/api';
  import { look } from '../../lib/look.svelte';
  import { Button, EmptyState } from '../../lib/ui';
  import { router } from '../../router';
  import BrowseSwitch from './BrowseSwitch.svelte';
  import { active, filterWord, heldWords, knownWords, readFilters, wallWords, type Filters } from './filters';
  import WallFilters from './WallFilters.svelte';
  import WallGrid from './WallGrid.svelte';

  interface Props {
    shelf: ShelfKind;
  }
  let { shelf }: Props = $props();
  const route = untrack(() => (shelf === 'films' ? 'moviesAll' : 'showsAll'));
  const PAGE = 60;

  /** What the address asks for. It is read only while the address is this page's: the next page shares the router. */
  let filters = $state.raw<Filters>(untrack(() => readFilters(router.match?.query ?? new URLSearchParams())));
  $effect.pre(() => {
    const m = router.match;
    if (m?.name === route) filters = readFilters(m.query);
  });
  const same = (a: Filters, b: Filters) => JSON.stringify(a) === JSON.stringify(b);

  /** What is on the wall: the last posters stay until the first of the next ones are here, unless that takes long. */
  let shown = $state.raw<Filters>(untrack(() => filters));
  let head = $state<HTMLElement>();
  $effect(() => {
    const next = filters;
    if (untrack(() => same(next, shown))) return;
    const page = data.browse(shelf, { ...next, limit: PAGE });
    const swap = () => {
      shown = next;
      const top = (head?.offsetTop ?? 0) - 16;
      if (scrollY > top) scrollTo(0, top);
    };
    if (page.data || page.error) return void untrack(swap);
    const late = setTimeout(swap, 300);
    return () => clearTimeout(late);
  });

  const page = $derived(data.browse(shelf, { ...filters, limit: PAGE }));
  const first = $derived(data.browse(shelf, { ...shown, limit: PAGE }));
  const names = $derived({ genre: first.data?.genres?.find((g) => g.id === shown.genre)?.name });
  const follow = $derived(session.prefs.follow);
  /** The wall by itself keeps to their languages only when nothing but speech counts. */
  const spoken = $derived(follow === 'spoken' ? session.prefs.languages : []);
  const title = $derived(wallWords(shelf, first.data?.total, shown, names, spoken));
  $effect(() => {
    if (router.match?.name === route) router.title = shelf === 'films' ? 'All movies' : 'All shows';
  });

  function change(c: Partial<Record<keyof Filters, unknown>>) {
    router.query(c as Record<string, string | undefined>);
  }
  let bar = $state<HTMLElement>();
  /** The filter bar stays in sight, except across the room, where the posters need the height. */
  const under = $derived(look.tv ? 0 : look.frame === 'phone' ? 3.25 : 3.5);
  const on = $derived(active(shown));
  const loading = $derived(session.boot?.catalog.state === 'loading');
  const what = $derived(shelf === 'films' ? 'movies' : 'shows');
  /** Nothing matches, and the server has said so just now. */
  const none = $derived(first.data?.total === 0 && nothing(first) === 'none');
  const known = $derived(knownWords(shelf, first.data, shown));
  /** What their way of following leaves out, and the way back once it is shown. */
  const held = $derived.by(() => {
    if (shown.lang === 'any' && follow !== 'all')
      return {
        say: 'Nothing is left out here.',
        act: follow === 'spoken' ? 'Only spoken in my languages' : 'Only my languages',
        lang: undefined,
      };
    const n = first.data?.held;
    return n
      ? { say: heldWords(n, follow, session.prefs.languages), act: 'Show all languages', lang: 'any' }
      : undefined;
  });
</script>

{#if look.frame === 'phone'}<BrowseSwitch {shelf} all />{/if}
<svelte:element
  this={look.frame === 'phone' ? 'p' : 'h1'}
  bind:this={head}
  class={['sentence', look.frame === 'phone' ? 't-label ink-2' : 't-title', 'num']}
  role={look.frame === 'phone' ? 'status' : undefined}
>
  {title}
</svelte:element>

{#if known}<p class="known t-small ink-2 num">{known}</p>{/if}
{#if held}<p class="held t-small ink-2 num">
    <span>{held.say}</span>
    <Button size="s" kind="quiet" onclick={() => change({ lang: held!.lang })}>{held.act}</Button>
  </p>{/if}
<div class={['filters', look.frame]} bind:this={bar}>
  <WallFilters {shelf} {filters} page={page.data} onchange={change} />
</div>

{#if none}
  <EmptyState
    title={on.length ? 'No titles match these filters' : loading ? `Loading ${what}` : `No ${what} found`}
    say={on.length
      ? 'Remove a filter to see more.'
      : loading
        ? 'Movies and shows are still loading. They appear here as they arrive.'
        : shown.lang
          ? 'Check your profile settings.'
          : 'Try showing all languages or check your profile settings.'}
    icon={shelf === 'films' ? 'movies' : 'shows'}
  >
    {#each on as k (k)}
      <Button icon="close" onclick={() => change({ [k]: undefined })}>{filterWord(k, shown, names)}</Button>
    {/each}
    {#if !shown.lang}<Button onclick={() => change({ lang: 'any' })}>Show all languages</Button>{/if}
  </EmptyState>
{:else if first.error && !first.data?.total}
  <EmptyState title="Couldn't load {what}" say={first.error.message} icon="refresh">
    <Button kind="primary" onclick={() => void first.refresh()}>Try again</Button>
  </EmptyState>
{:else}
  {#key JSON.stringify(shown)}
    <WallGrid {shelf} filters={shown} {under} {bar} />
  {/key}
{/if}

<style>
  .sentence {
    max-width: 60rem;
    margin-bottom: var(--s8);
    text-wrap: pretty;
  }
  .known {
    max-width: 46rem;
    margin-bottom: var(--s8);
  }
  .held {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--s8);
  }
  .held :global(.button) {
    text-decoration: underline;
    text-decoration-color: var(--line-2);
    text-underline-offset: 0.25em;
    color: var(--ink-1);
    min-height: var(--control);
    padding-inline: var(--s8);
  }
  .filters {
    position: sticky;
    top: var(--bar);
    z-index: 6;
    margin-inline: calc(-1 * var(--gutter));
    padding: var(--s8) var(--gutter);
    margin-bottom: var(--s16);
    background: var(--glass-0);
  }
  .filters.tv {
    position: static;
  }
  .phone {
    top: calc(var(--bar) + env(safe-area-inset-top, 0px));
    margin-bottom: var(--s8);
  }
</style>
