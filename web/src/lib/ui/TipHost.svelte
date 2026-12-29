<script lang="ts">
  import KeyHint from './KeyHint.svelte';
  import { tips } from './tip.svelte';

  let box = $state<HTMLElement>();
  let at = $state({ x: 0, y: 0 });

  $effect(() => {
    const t = tips.now;
    if (!t || !box) return;
    // Above everything, open sheets included.
    box.showPopover?.();
    const w = box.offsetWidth;
    const h = box.offsetHeight;
    const x = Math.min(innerWidth - w - 8, Math.max(8, t.rect.left + t.rect.width / 2 - w / 2));
    const below = t.rect.bottom + 8;
    at = { x, y: below + h > innerHeight - 8 ? t.rect.top - h - 8 : below };
  });
</script>

{#if tips.now}
  <div
    bind:this={box}
    class="tip t-small"
    popover="manual"
    role="tooltip"
    style:transform="translate({at.x}px, {at.y}px)"
  >
    {tips.now.text}{#if tips.now.key}<KeyHint keys={tips.now.key} />{/if}
  </div>
{/if}

<style>
  .tip {
    position: fixed;
    inset: 0 auto auto 0;
    z-index: 90;
    margin: 0;
    border: 0;
    display: flex;
    align-items: center;
    gap: var(--s8);
    /* Never wider than the window: a longer one takes a second line. */
    max-width: min(20rem, calc(100vw - 16px));
    padding: 0.375rem 0.625rem;
    border-radius: 6px;
    background: var(--glass-3);
    color: var(--ink-1);
    pointer-events: none;
    flex-wrap: wrap;
  }
</style>
