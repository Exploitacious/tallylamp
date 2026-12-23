<script lang="ts">
  import type { Card } from '../api';
  import Art from './Art.svelte';
  import Plate from './Plate.svelte';
  import Progress from './Progress.svelte';
  import Sleeve from './Sleeve.svelte';

  interface Props {
    card: Pick<Card, 'kind' | 'title' | 'wide' | 'poster' | 'logo' | 'plate' | 'tone' | 'hue' | 'year' | 'progress'>;
    width?: number;
    eager?: boolean;
  }
  let { card, width = 288, eager = false }: Props = $props();
  const part = $derived(card.progress && card.progress.dur ? card.progress.pos / card.progress.dur : 0);
</script>

<span class="wide art" data-hue={card.hue} style:background-color={card.wide ? card.tone : null}>
  <Art id={card.wide} {width} tone={card.tone} {eager}>
    {#snippet instead()}
      {#if card.logo}
        <span class="logo">
          <Plate name={card.title} logo={card.logo} plate={card.plate} hue={card.hue} width={width / 16 / 2.4} />
        </span>
      {:else}
        <Sleeve
          title={card.title}
          foot={card.year ? String(card.year) : undefined}
          hue={card.hue ?? 'film'}
          shape="wide"
        />
      {/if}
    {/snippet}
  </Art>
  {#if part > 0}<span class="place"><Progress value={part} over /></span>{/if}
</span>

<style>
  .wide {
    position: relative;
    display: block;
    aspect-ratio: 16 / 9;
    border-radius: var(--tube);
    corner-shape: squircle;
    overflow: hidden;
    background: var(--glass-1);
  }
  .wide::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    corner-shape: inherit;
    box-shadow: inset 0 0 0 1px var(--line-1);
    pointer-events: none;
  }
  .logo {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: var(--wash);
  }
  .place {
    position: absolute;
    inset: auto 0.625rem 0.625rem;
    border-radius: 1px;
    overflow: hidden;
  }
</style>
