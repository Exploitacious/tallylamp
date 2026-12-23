<script lang="ts">
  import { qrPath } from '../qr';

  interface Props {
    /** The address to open. */
    text: string;
    /** Width in rem. */
    size?: number;
    label: string;
  }
  let { text, size = 11, label }: Props = $props();
  const code = $derived(qrPath(text));
</script>

<!-- Dark on light in every theme: many phones do not read one the other way round. -->
<svg
  viewBox="-3 -3 {code.size + 6} {code.size + 6}"
  style:width="{size}rem"
  role="img"
  aria-label={label}
  shape-rendering="crispEdges"
>
  <path d={code.path} />
</svg>

<style>
  svg {
    display: block;
    flex: none;
    aspect-ratio: 1;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    background: var(--plate-light);
  }
  path {
    fill: var(--plate-light-ink);
  }
</style>
