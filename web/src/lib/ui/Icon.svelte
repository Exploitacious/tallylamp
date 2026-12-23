<script lang="ts">
  import { ICONS, type IconName } from './icons';

  interface Props {
    name: IconName;
    /** Size in rem; the grid is 24 px at 1.5. */
    size?: number;
    /** Seconds, written inside back10 and ahead30. */
    n?: number | undefined;
  }
  let { name, size = 1.5, n }: Props = $props();
  const drawing: { p?: string; f?: string } = $derived(ICONS[name]);
</script>

<svg viewBox="0 0 24 24" style:width="{size}rem" style:height="{size}rem" aria-hidden="true" focusable="false">
  {#if drawing.f}<path class="f" d={drawing.f} />{/if}
  {#if drawing.p}<path class="p" d={drawing.p} />{/if}
  {#if n !== undefined}<text x="12" y="15.4" text-anchor="middle">{n}</text>{/if}
</svg>

<style>
  svg {
    flex: none;
    overflow: visible;
  }
  .p {
    fill: none;
    stroke: currentColor;
    stroke-width: 1.75;
    stroke-linejoin: round;
  }
  .f {
    fill: currentColor;
  }
  text {
    fill: currentColor;
    font-size: 7.6px; /* tokens-ok: drawing units */
    font-weight: 680;
    font-stretch: 86%;
    letter-spacing: -0.02em;
  }
</style>
