<script lang="ts">
  import type { Card } from '../api';
  import Art from './Art.svelte';
  import Icon from './Icon.svelte';
  import Progress from './Progress.svelte';
  import Sleeve from './Sleeve.svelte';

  interface Props {
    card: Pick<Card, 'title' | 'poster' | 'tone' | 'hue' | 'year' | 'progress' | 'inHouse'>;
    /** Shown width in CSS pixels. */
    width?: number;
    eager?: boolean;
  }
  let { card, width = 168, eager = false }: Props = $props();
  const part = $derived(card.progress && card.progress.dur ? card.progress.pos / card.progress.dur : 0);
</script>

<span class="poster art" style:background-color={card.poster ? card.tone : null}>
  <Art id={card.poster} {width} tone={card.tone} {eager}>
    {#snippet instead()}<Sleeve
        title={card.title}
        foot={card.year ? String(card.year) : undefined}
        hue={card.hue ?? 'film'}
      />{/snippet}
  </Art>
  <!-- On a thumbnail the mark would hide the picture; the line beside it says so. -->
  {#if card.inHouse && width >= 80}<span class="here" title="Saved on server">
      <Icon name="inHouse" size={1} /><span class="vh">Saved on server</span>
    </span>{/if}
  {#if part > 0}<span class="place"><Progress value={part} over /></span>{/if}
</span>

<style>
  .poster {
    position: relative;
    display: block;
    aspect-ratio: 2 / 3;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    overflow: hidden;
    background: var(--glass-1);
  }
  /* A hairline inside the edge, so pale and dark pictures both end somewhere. */
  .poster::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    corner-shape: inherit;
    box-shadow: inset 0 0 0 1px var(--line-1);
    pointer-events: none;
  }
  .here {
    position: absolute;
    top: 0.375rem;
    right: 0.375rem;
    display: grid;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 6px;
    background: var(--over);
    color: var(--over-ink);
  }
  .place {
    position: absolute;
    inset: auto 0.5rem 0.5rem;
    border-radius: 1px;
    overflow: hidden;
  }
</style>
