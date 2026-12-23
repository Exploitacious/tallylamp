<script lang="ts">
  interface Props {
    /** 0 to 1. */
    value: number;
    /** Lighter part under the first: what has arrived, what has been recorded. */
    more?: number | undefined;
    /** On top of a picture. */
    over?: boolean;
    /** Drawn in the bar color of what it belongs to instead of ink. */
    hue?: boolean;
    label?: string | undefined;
  }
  let { value, more, over = false, hue = false, label }: Props = $props();
  const clip = (v: number) => Math.min(1, Math.max(0, v || 0));
</script>

<div
  class={['progress', { over, hue }]}
  role={label ? 'progressbar' : undefined}
  aria-label={label}
  aria-valuenow={label ? Math.round(clip(value) * 100) : undefined}
  aria-hidden={label ? undefined : 'true'}
>
  {#if more !== undefined}<span class="more" style:transform="scaleX({clip(more)})"></span>{/if}
  <span class="have" style:transform="scaleX({clip(value)})"></span>
</div>

<style>
  .progress {
    position: relative;
    height: 0.1875rem;
    background: var(--line-2);
    overflow: hidden;
  }
  span {
    position: absolute;
    inset: 0;
    transform-origin: left;
  }
  .have {
    background: var(--ink-1);
  }
  .more {
    background: var(--ink-3);
  }
  .hue .have {
    background: var(--mark);
  }
  .over {
    background: var(--over);
  }
  .over .have {
    background: var(--over-ink);
  }
</style>
