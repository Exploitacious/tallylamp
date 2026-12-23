<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    /** One quiet fact beside the title. */
    note?: string | undefined;
    children?: Snippet;
  }
  let { title, note, children }: Props = $props();
</script>

<header>
  <h1 class="t-title cut">{title}</h1>
  {#if note}<span class="note t-small ink-2 num cut">{note}</span>{/if}
  {#if children}<div class="tools">{@render children()}</div>{/if}
</header>

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8) var(--s12);
    min-height: 2.75rem;
    margin-bottom: var(--s16);
  }
  h1 {
    flex: 0 1 auto;
    min-width: 0;
  }
  .note {
    padding-top: 0.4375rem;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
    margin-left: auto;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) header {
      margin-bottom: var(--s12);
    }
  }
</style>
