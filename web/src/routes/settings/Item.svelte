<script lang="ts">
  import type { Snippet } from 'svelte';
  import { look } from '../../lib/look.svelte';
  import Row from '../../lib/ui/Row.svelte';
  import { landing } from './landing';

  /** One setting with its name, so search can lead to it: it is brought into sight, marked for a moment and given the focus. */
  interface Props {
    id: string;
    /** A heading, for a setting that is more than one control: a row whose control stands below at full width. */
    title?: string | undefined;
    /** What it changes. Under the heading, or above the control when there is none. */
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
  class="item"
  data-setting={id}
  {@attach landing(`${id} ${also}`)}
  tabindex={read && look.tv ? -1 : undefined}
  data-item={read && look.tv ? '' : undefined}
>
  {#if title}
    <Row label={title} {note} heading block>{@render children()}</Row>
  {:else}
    {#if note}<p class="t-small ink-2">{note}</p>{/if}
    {@render children()}
  {/if}
</div>

<style>
  .item {
    min-width: 0;
    padding-inline: var(--s12);
    margin-inline: calc(-1 * var(--s12));
    border-radius: var(--round);
    transition: background-color var(--calm) linear;
  }
  /* Also what is no Item and is led to: a tab of channels, one person (landing.ts). */
  :global([data-lit]) {
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-2);
  }
  /* What has no room of its own at its sides lights up around itself, so its words do not touch the line. */
  :global([data-lit]:not(.item)) {
    border-radius: var(--round);
    box-shadow:
      0 0 0 var(--s8) var(--glass-1),
      0 0 0 calc(var(--s8) + 1px) var(--line-2);
  }
</style>
