<script lang="ts">
  import { shortName } from '../format/words';
  import type { model } from '../api';
  import Art from './Art.svelte';
  import { glassOf, lookAt, type Glass } from './glass';

  interface Props {
    name: string;
    logo?: string | undefined;
    /** Glass behind the logo, as the server measured it. Without that it is measured here when the logo arrives. */
    plate?: string | undefined;
    hue?: model.Hue | undefined;
    /** Width in rem; the height follows. */
    width?: number;
  }
  let { name, logo, plate, hue = 'general', width = 4 }: Props = $props();
  let found = $state.raw<{ logo: string; glass: Glass }>();
  const glass = $derived(!plate && found?.logo === logo ? found!.glass : glassOf(logo, plate));
  const short = $derived(shortName(name));
</script>

<span class={['plate', logo ? glass : 'none']} data-hue={hue} style:width="{width}rem" aria-hidden="true">
  <span class="in">
    <Art
      id={logo}
      width={width * 16}
      fit="contain"
      onarrive={plate ? undefined : (id, img) => (found = { logo: id, glass: lookAt(id, img) })}
    >
      {#snippet instead()}<span class="name" style:--n={Math.max(3, short.length)}>{short}</span>{/snippet}
    </Art>
  </span>
</span>

<style>
  .plate {
    position: relative;
    display: block;
    flex: none;
    aspect-ratio: 16 / 10;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    overflow: hidden;
    container-type: inline-size;
  }
  .plate::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
    corner-shape: inherit;
    box-shadow: inset 0 0 0 1px var(--line-1);
  }
  .in {
    position: absolute;
    inset: 12%;
    display: grid;
    place-items: center;
  }
  .light {
    background: var(--plate-light);
    color: var(--plate-light-ink);
  }
  .dark {
    background: var(--plate-dark);
    color: var(--plate-dark-ink);
  }
  .none {
    background: var(--lit);
    color: var(--ink-1);
  }
  .none .in {
    inset: 6%;
  }
  .name {
    font-size: 0.75rem; /* tokens-ok: drawn like a logo, sized to its plate */
    font-size: min(29cqw, calc(100cqw / var(--n))); /* tokens-ok */
    line-height: 1;
    font-weight: 660;
    font-stretch: 118%;
    letter-spacing: -0.02em;
    white-space: nowrap;
  }
</style>
