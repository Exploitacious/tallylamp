<script lang="ts">
  import { data, type Card } from '../lib/api';
  import { Field, RowCard, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  /** One channel out of all, by typing. */
  interface Props {
    label: string;
    onpick: (c: Card) => void;
    /** Not this one. */
    but?: string;
  }
  let { label, onpick, but }: Props = $props();
  let words = $state('');
  let q = $state('');
  $effect(() => {
    const next = words.trim();
    const wait = setTimeout(() => (q = next), 120);
    return () => clearTimeout(wait);
  });
  const answer = $derived(q ? data.search(q, true) : undefined);
  const found = $derived(
    (answer?.data?.groups.find((g) => g.id === 'channels')?.cards ?? []).filter((c) => c.key !== but).slice(0, 8),
  );
</script>

<Field bind:value={words} {label} quiet icon="search" placeholder="Search channels" clear data-autofocus />
<div class="list" data-nav="list">
  {#each found as c (c.key)}
    <button type="button" onclick={() => onpick(c)}><RowCard card={c} href="" tabindex={-1} /></button>
  {:else}
    {#if answer?.data}
      <p class="t-small ink-2">No matching channels</p>
    {:else if answer?.error}
      <Unread title="Search failed" why={answer.error.message} busy={answer.busy} again={() => answer.refresh()} />
    {:else if answer}
      <Skeleton w="60%" />
    {/if}
  {/each}
</div>

<style>
  .list {
    display: grid;
    gap: 2px;
    min-height: 6rem;
    margin-top: var(--s8);
  }
  button {
    text-align: left;
    border-radius: var(--round);
  }
  button > :global(*) {
    pointer-events: none;
  }
</style>
