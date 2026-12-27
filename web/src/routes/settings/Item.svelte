<script lang="ts">
  import type { Snippet } from 'svelte';
  import { look } from '../../lib/look.svelte';
  import { landing } from './landing';

  /** One setting with its name, so search can lead to it: it is brought into sight, marked for a moment and given the focus. */
  interface Props {
    id: string;
    /** A heading, for a setting that is more than one line. */
    title?: string | undefined;
    note?: string | undefined;
    /** Nothing in it to press. A remote still needs somewhere to stand, or it could not be read to its end. */
    read?: boolean;
    /** Settings that have no row of their own just now and are looked for here, separated by spaces. */
    also?: string;
    children: Snippet;
  }
  let { id, title, note, read = false, also = '', children }: Props = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  class={['item', { titled: title }]}
  data-setting={id}
  {@attach landing(`${id} ${also}`)}
  tabindex={read && look.tv ? -1 : undefined}
  data-item={read && look.tv ? '' : undefined}
>
  {#if title}
    <div class="words">
      <h3 class="t-label">{title}</h3>
      {#if note}<p class="t-small ink-2">{note}</p>{/if}
    </div>
  {/if}
  {@render children()}
</div>

<style>
  .item {
    padding: var(--s8) var(--s12);
    margin-inline: calc(-1 * var(--s12));
    border-radius: var(--round);
    transition: background-color var(--calm) linear;
  }
  .titled {
    display: grid;
    gap: var(--s12);
    padding-block: var(--s12);
  }
  .words {
    display: grid;
    gap: 0.125rem;
  }
  /* Also what is no Item and is led to: a tab of channels, one person (landing.ts). */
  :global([data-lit]) {
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-2);
  }
</style>
