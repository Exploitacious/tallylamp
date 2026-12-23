<script lang="ts">
  import { tick, type Snippet } from 'svelte';
  import { focusables } from '../../lib/focus';
  import { look } from '../../lib/look.svelte';
  import { router } from '../../router';

  /** One setting with its name, so search can lead to it: it is brought into sight, marked for a moment and given the focus. */
  interface Props {
    id: string;
    /** A heading, for a setting that is more than one line. */
    title?: string | undefined;
    note?: string | undefined;
    /** Nothing in it to press. A remote still needs somewhere to stand, or it could not be read to its end. */
    read?: boolean;
    children: Snippet;
  }
  let { id, title, note, read = false, children }: Props = $props();
  let el = $state<HTMLElement>();
  let found = $state(false);
  $effect(() => {
    if (router.match?.name !== 'settings' || router.match.query.get('at') !== id || !el) return;
    const node = el;
    found = true;
    void tick().then(() => {
      node.scrollIntoView({ block: 'center', behavior: 'instant' });
      focusables(node)[0]?.focus({ preventScroll: true });
    });
    const t = setTimeout(() => (found = false), 2400);
    return () => clearTimeout(t);
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  bind:this={el}
  class={['item', { found, titled: title }]}
  data-setting={id}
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
  .found {
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-2);
  }
</style>
