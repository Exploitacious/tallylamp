<script lang="ts">
  import type { ShelfKind } from '../../lib/api';
  import { look } from '../../lib/look.svelte';
  import { router } from '../../router';

  /** The name of the page. A phone has one tab for movies and shows, so there the two names are the switch between them. */
  interface Props {
    shelf: ShelfKind;
    all?: boolean;
  }
  let { shelf, all = false }: Props = $props();
  const places = [
    { shelf: 'films', name: 'Movies', to: 'movies', wall: 'moviesAll' },
    { shelf: 'shows', name: 'Shows', to: 'shows', wall: 'showsAll' },
  ] as const;
  const here = $derived(places.find((p) => p.shelf === shelf)!);
</script>

{#if look.frame === 'phone'}
  <h1 class="vh">{here.name}</h1>
  <nav aria-label="Movies or shows">
    {#each places as p (p.shelf)}
      <a
        class="t-title"
        href={router.href(all ? p.wall : p.to)}
        aria-current={p.shelf === shelf ? 'page' : undefined}
        onclick={(e) => {
          e.preventDefault(); // two sides of one page: Back leaves both
          router.go(e.currentTarget.href, { replace: true });
        }}
      >
        {p.name}
      </a>
    {/each}
  </nav>
{:else}
  <h1 class="t-title">{here.name}</h1>
{/if}

<style>
  nav {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--s24);
  }
  a {
    padding: var(--s4) 0;
    color: var(--ink-3);
  }
  a[aria-current] {
    color: var(--ink-1);
  }
</style>
