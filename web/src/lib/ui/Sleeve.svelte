<script lang="ts">
  import type { model } from '../api';

  interface Props {
    title: string;
    /** A second fact, small at the foot: the year, the episode. */
    foot?: string | undefined;
    hue?: model.Hue | undefined;
    shape?: 'poster' | 'wide';
  }
  let { title, foot, hue = 'general', shape = 'poster' }: Props = $props();

  const longest = $derived(Math.max(...title.split(/\s+/).map((w) => w.length), 4));
  /** A long word is set narrow rather than small. */
  const narrow = $derived(longest >= 9);
  // Set as large as the longest word and the whole title allow, like a printer would.
  const size = $derived.by(() => {
    const [across, down, most] = shape === 'poster' ? [80, 110, 17] : [84, 38, 12];
    const byWord = across / (longest * (narrow ? 0.48 : 0.66));
    const byArea = Math.sqrt((across * down) / (title.length * 0.74));
    return Math.max(shape === 'poster' ? 7 : 4.6, Math.min(most, byWord, byArea));
  });
</script>

<!-- A paper sleeve for something that came without a picture. -->
<span class={['sleeve', shape]} data-hue={hue}>
  <span class="ring"></span>
  <span class={['title', { narrow }]} style:--size={size}>{title}</span>
  <span class="foot">
    <span class="tape"></span>{#if foot}<span class="num">{foot}</span>{/if}
  </span>
</span>

<style>
  .sleeve {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    padding: 9%;
    overflow: hidden;
    background: var(--wash);
    color: var(--ink-1);
    container-type: inline-size;
  }
  .wide {
    padding: 6%;
  }
  .ring {
    position: absolute;
    right: -26%;
    bottom: -14%;
    width: 92%;
    aspect-ratio: 1;
    border-radius: 50%;
    border: 9cqw solid var(--lit);
  }
  .wide .ring {
    right: -10%;
    bottom: -46%;
    width: 58%;
    border-width: 6cqw;
  }
  .title {
    position: relative;
    font-size: 1rem; /* tokens-ok: drawn like a cover, sized to the sleeve */
    /* The 13 px is for a small television, where the rem is under 16. */
    font-size: max(var(--size) * 1cqw, 0.8125rem, 13px); /* tokens-ok: and never under 13 px */
    line-height: 1.04;
    font-weight: 660;
    font-stretch: 116%;
    letter-spacing: -0.02em;
    overflow-wrap: anywhere;
    hyphens: auto;
  }
  .narrow {
    font-stretch: 76%;
    letter-spacing: -0.01em;
  }
  .foot {
    position: relative;
    display: flex;
    align-items: center;
    gap: 3.5cqw;
    font-size: 0.8125rem; /* tokens-ok */
    font-size: max(7.5cqw, 0.8125rem, 13px); /* tokens-ok */
    font-weight: 560;
    line-height: 1;
  }
  .wide .foot {
    gap: 2cqw;
    font-size: max(4.4cqw, 0.8125rem, 13px); /* tokens-ok */
  }
  /* A thumbnail in a row cannot hold words that can be read, and the row says them beside it: the sleeve keeps its colors. */
  @container (width < 6rem) {
    .title,
    .foot .num {
      visibility: hidden;
    }
  }
  .tape {
    width: 9cqw;
    height: 1.1em;
    background: var(--mark);
  }
  .wide .tape {
    width: 5cqw;
  }
</style>
