<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { commands } from '../../lib/search/commands';
  import { finder } from '../../lib/search/finder.svelte';
  import { EmptyState, Icon, KeyHint } from '../../lib/ui';

  const HINT = 'Try "sleep 45", "guide 8pm", "black" or "history".';
  const list = $derived(commands(finder.words));
  function run(i: number) {
    const c = list[i];
    if (!c) return;
    finder.type('');
    finder.hide();
    // After the sheet is gone: some commands open one of their own.
    setTimeout(c.run, 0);
  }
  onMount(() => finder.onenter(() => run(untrack(() => 0))));
</script>

<div data-nav="list" class="list">
  {#each list as c, i (c.id)}
    <button
      type="button"
      class={['item', { first: i === 0 }]}
      data-autofocus={i === 0 ? '' : undefined}
      onclick={() => run(i)}
    >
      <Icon name={c.icon} size={1.375} />
      <span class="words">
        <span class="t-label">{c.label}</span>
        {#if c.note}<span class="t-small ink-2 num">{c.note}</span>{/if}
      </span>
      {#if i === 0}<KeyHint keys="Enter" />{/if}
    </button>
  {:else}
    <div class="none">
      <EmptyState small title="No matching command" say={HINT} />
    </div>
  {/each}
</div>

<style>
  .item {
    display: flex;
    align-items: center;
    gap: var(--s16);
    width: 100%;
    min-height: 3.25rem;
    padding: 0.375rem var(--s12);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .item > :global(svg) {
    color: var(--ink-2);
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
    overflow-wrap: anywhere;
  }
  .first {
    background: var(--glass-2);
  }
  .none {
    padding: 0 var(--s12);
  }
  /* Large text on a narrow phone: the picture's room goes to the words, so that none is broken. */
  @media (max-width: 17rem) {
    .item {
      gap: 0;
    }
    .item > :global(svg) {
      display: none;
    }
  }
  @media (hover: hover) {
    .item:hover {
      background: var(--glass-2);
    }
  }
</style>
