<script lang="ts">
  import { WORDMARK, WORDMARK_WIDTH } from './wordmark';
  import type { LampState } from './Lamp.svelte';

  interface Props {
    /** The lamp stands where a full stop would. */
    lamp?: LampState;
    /** Height of the letters in rem. */
    size?: number;
  }
  let { lamp = 'free', size = 1.25 }: Props = $props();
  const width = WORDMARK_WIDTH + 34;
  const cx = WORDMARK_WIDTH + 17;
</script>

<svg
  viewBox="0 18 {width} 112"
  style:height="{size * 1.55}rem"
  style:width="{(size * 1.55 * width) / 112}rem"
  role="img"
  aria-label="Tallylamp"
>
  <path d={WORDMARK} />
  {#if lamp === 'on'}
    <circle class="on" {cx} cy="87.4" r="13" />
  {:else if lamp === 'asking'}
    <circle class="ring on-ring" {cx} cy="87.4" r="9.8" />
    <path class="on" d="M{cx} 74.4a13 13 0 0 1 0 26z" />
  {:else}
    <circle class={['ring', { gap: lamp === 'unknown' }]} {cx} cy="87.4" r="9.8" />
  {/if}
</svg>

<style>
  svg {
    flex: none;
    max-width: 100%;
    overflow: visible;
  }
  path {
    fill: currentColor;
  }
  .ring {
    fill: none;
    stroke: currentColor;
    stroke-width: 6;
  }
  .gap {
    stroke-dasharray: 7.7 7.7;
  }
  .on {
    fill: var(--lamp);
  }
  .on-ring {
    stroke: var(--lamp);
  }
</style>
