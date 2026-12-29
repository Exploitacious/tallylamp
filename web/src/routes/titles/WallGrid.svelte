<script lang="ts">
  import { untrack } from 'svelte';
  import { notices, type ShelfKind } from '../../lib/api';
  import { wall } from '../../lib/api/pages.svelte';
  import { focusFirst, keys } from '../../lib/focus';
  import { look } from '../../lib/look.svelte';
  import { JumpRail, PosterCard, Skeleton, VirtualGrid } from '../../lib/ui';
  import type { Filters } from './filters';

  /** The posters themselves, for one set of filters. Another set is another wall. */
  interface Props {
    shelf: ShelfKind;
    filters: Filters;
    /** What sticks above the posters, in rem. */
    under: number;
    /** The filter bar, to go back to from deep down with a remote. */
    bar: HTMLElement | undefined;
  }
  let { shelf, filters, under, bar }: Props = $props();
  const { pages, first } = untrack(() => wall(shelf, { ...filters }));
  let grid = $state<{ jump: (i: number) => void }>();
  let top = $state(0);
  const jumps = $derived((first.data?.jumps?.length ?? 0) > 3 ? first.data!.jumps! : undefined);
  const name = $derived(shelf === 'films' ? 'Movies' : 'Shows');

  // Pages that fail while a person scrolls say so once and offer to go on.
  $effect(() => {
    const p = pages.problem;
    if (p && first.data) untrack(() => notices.fail(p, { label: 'Try again', run: () => pages.retry() }));
  });
  // A thousand rows down, Back on a remote goes to the filters first.
  $effect(() =>
    look.remote
      ? keys.bind('global', {
          back: () => {
            if (top < 12 || document.querySelector('[data-layer]')) return false;
            grid?.jump(0);
            scrollTo({ top: 0, behavior: 'instant' });
            if (bar) focusFirst(bar);
            return undefined;
          },
        })
      : undefined,
  );
</script>

<div
  class={['wall', { railed: jumps }]}
  style:--rail-top="calc(var(--bar) + {under}rem + 0.25rem)"
  style:--rail-rest="{look.frame === 'phone' ? 8.5 : look.tv ? 7.5 : 3.75}rem"
>
  <VirtualGrid
    bind:this={grid}
    bind:top
    total={pages.total}
    get={pages.get}
    onrange={pages.need}
    label={name}
    name="wall{JSON.stringify(filters)}"
    min={look.frame === 'phone' ? 6.25 : look.density === 'comfortable' && !look.tv ? 11.5 : 10}
    {under}
    beside={!!jumps}
  >
    {#snippet item(card, x)}
      {#if card}<PosterCard {card} width={x.width} tabindex={x.tabindex} eager={x.index < 14} />
      {:else}<Skeleton kind="tube" ratio="2 / 3" />
        <p class="t-label"><Skeleton w="70%" /></p>{/if}
    {/snippet}
  </VirtualGrid>
  {#if jumps}
    <div class="rail">
      <JumpRail
        label={filters.sort === 'year' ? 'Jump to a year' : 'Jump to a letter'}
        {jumps}
        at={top}
        onjump={(i) => grid?.jump(i)}
      />
    </div>
  {/if}
</div>

<style>
  p {
    margin-top: 0.625rem;
  }
  .wall {
    position: relative;
  }
  .rail {
    position: absolute;
    inset: 0 calc(-1 * var(--gutter)) 0 auto;
    pointer-events: none;
  }
  /* Room for the letters beside three posters. */
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .railed {
      margin-right: 0.875rem;
    }
    :global(:root:not([data-tv])) .rail {
      right: calc(-0.875rem - var(--gutter));
    }
  }
</style>
