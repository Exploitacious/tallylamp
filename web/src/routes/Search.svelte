<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import SearchField from '../frame/SearchField.svelte';
  import { keys, keyboard } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { finder } from '../lib/search/finder.svelte';
  import { router } from '../router';
  import SearchPanel from './search/SearchPanel.svelte';

  /** The same search as the one over a page, with an address: to come back to, to keep, and to send to somebody. */
  let field = $state<HTMLInputElement>();
  const asked = $derived(router.match?.name === 'search' ? (router.match.query.get('q') ?? '') : undefined);
  const all = $derived(router.match?.query.get('all') === '1');

  // The address leads when the page opens or Back changes it; after that the field does.
  untrack(() => {
    if (asked !== undefined && asked !== finder.words) finder.type(asked);
    if (all) finder.everything(true);
  });
  $effect(() => {
    const [q, every] = [finder.words, finder.all];
    untrack(() => {
      if (router.match?.name === 'search' && (q !== asked || every !== all))
        router.query({ q: q || undefined, all: every || undefined });
    });
  });
  $effect(() => {
    router.title = finder.words && !finder.command ? `${finder.words} in Search` : 'Search';
  });
  onMount(() => {
    if (!asked && !look.touch && !look.tv) field?.focus();
    if (!asked && look.tv && !keyboard.seen) finder.show(); // letters to press instead of a field nobody can type in
    return keys.bind('global', {
      search: () => {
        field?.focus();
        field?.select();
      },
    });
  });
</script>

<h1 class="vh">Search</h1>
<div class="page" data-nav="free">
  <div class="field"><SearchField bind:el={field} boxed /></div>
  <SearchPanel />
</div>

<style>
  .page {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  .field {
    display: flex;
    max-width: 46rem;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .page > :global(.panel) {
      margin-inline: calc(-1 * var(--s8));
    }
    /* The row of kinds reaches to the edges of the window, and the panel is already wider than the page by that much. */
    :global(:root:not([data-tv])) .page > :global(.panel .chips) {
      margin-inline: calc(var(--s8) - var(--gutter));
      padding-inline: calc(var(--gutter) - var(--s8));
    }
  }
</style>
