<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { IconName } from './icons';
  import Icon from './Icon.svelte';

  interface Props {
    /** What is not here, as a plain statement. */
    title: string;
    /** The one thing to do about it. */
    say?: string | undefined;
    icon?: IconName;
    /** Inside a shelf or a sheet: less air, no drawing. */
    small?: boolean;
    children?: Snippet;
  }
  let { title, say, icon = 'tv', small = false, children }: Props = $props();
</script>

<div class={['empty', { small }]}>
  {#if !small}
    <span class="tube" aria-hidden="true"><Icon name={icon} size={2} /></span>
  {/if}
  <div class="words">
    <h2 class={small ? 't-label' : 't-title'}>{title}</h2>
    {#if say}<p class="t-body ink-2">{say}</p>{/if}
  </div>
  {#if children}<div class="do">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    display: grid;
    justify-items: start;
    gap: var(--s16);
    max-width: 30rem;
    padding-block: var(--s48);
  }
  .small {
    gap: var(--s8);
    padding-block: var(--s16);
  }
  /* A set that is switched off, with whatever is missing from it. */
  .tube {
    display: grid;
    place-items: center;
    width: 7rem;
    height: 5.25rem;
    border-radius: 1.125rem;
    corner-shape: squircle;
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-2);
    color: var(--ink-3);
  }
  .words {
    display: grid;
    gap: var(--s4);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
</style>
