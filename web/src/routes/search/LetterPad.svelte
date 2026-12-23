<script lang="ts">
  import { onMount } from 'svelte';
  import { finder } from '../../lib/search/finder.svelte';
  import { Icon } from '../../lib/ui';

  interface Props {
    /** Use the television's own keyboard, or its microphone. */
    onsystem: () => void;
  }
  let { onsystem }: Props = $props();

  /** In the order of the alphabet: across the room it is found faster than the order of a typewriter. */
  const LETTERS = [...'abcdefghijklmnopqrstuvwxyz1234567890'];
  let pad = $state<HTMLElement>();
  onMount(() => pad?.querySelector('button')?.focus({ preventScroll: true }));
  const last = $derived(finder.q.endsWith(' ') ? `${finder.q.slice(0, -1)}\u00a0` : finder.q);
</script>

<div class="side">
  <button type="button" class="typed t-head" onclick={onsystem}>
    <Icon name="search" size={1.25} />
    {#if finder.q}<span class="text">{last}</span><span class="caret"></span>
    {:else}<span class="caret"></span><span class="ink-3">Search</span>{/if}
  </button>
  <div bind:this={pad} class="pad" data-nav="grid" data-enter="last" role="group" aria-label="Letters">
    {#each LETTERS as c (c)}
      <button type="button" class="key t-head" onclick={() => finder.type(finder.q + c)}>
        {c}
      </button>
    {/each}
    <button type="button" class="key wide t-label" onclick={() => finder.type(`${finder.q} `)}>Space</button>
    <button type="button" class="key wide t-label" onclick={() => finder.type(finder.q.slice(0, -1))}>Delete</button>
    <button type="button" class="key wide t-label" onclick={() => finder.type('')}>Clear</button>
    <button type="button" class="key wide t-label" onclick={onsystem}>Keyboard</button>
  </div>
</div>

<style>
  .side {
    display: grid;
    align-content: start;
    gap: var(--s16);
    padding: 1.8334rem 0 1.8334rem var(--gutter);
  }
  .typed {
    display: flex;
    align-items: center;
    gap: 0.125rem;
    height: 3rem;
    padding: 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
    overflow: hidden;
  }
  .typed > :global(svg) {
    margin-right: var(--s8);
    color: var(--ink-2);
  }
  /* The end of long words is the part that is being typed. */
  .text {
    display: flex;
    justify-content: flex-end;
    max-width: 100%;
    white-space: pre;
    overflow: hidden;
  }
  .caret {
    flex: none;
    width: 0.125rem;
    height: 1.375rem;
    background: var(--ink-1);
  }
  .pad {
    display: grid;
    grid-template-columns: repeat(6, 1fr);
    gap: 0.25rem;
  }
  .key {
    display: grid;
    place-items: center;
    height: 2.5rem;
    border-radius: 6px;
    background: var(--glass-1);
    text-align: center;
  }
  .wide {
    grid-column: span 3;
  }
  .key:focus {
    background: var(--ink-1);
    color: var(--on-ink);
  }
</style>
