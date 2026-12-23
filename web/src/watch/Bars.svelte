<script lang="ts">
  /** The seven bars in small: how long a surfed channel has been on its way. They fill in about the time a tune takes. */
  interface Props {
    /** performance.now() of the press; nothing is lit without it. */
    since: number | undefined;
    /** The first bytes are here. */
    full?: boolean;
  }
  let { since, full = false }: Props = $props();
  const HUES = ['general', 'kids', 'docs', 'sport', 'film', 'news', 'music'];
  const STEP = 400;
  let lit = $state(0);
  $effect(() => {
    if (since === undefined) {
      lit = 0;
      return;
    }
    const from = since;
    const read = () => (lit = Math.min(7, Math.floor((performance.now() - from) / STEP) + 1));
    read();
    const t = setInterval(read, 100);
    return () => clearInterval(t);
  });
</script>

<span class="bars" aria-hidden="true">
  {#each HUES as hue, i (hue)}<i data-hue={hue}><b class={{ on: full || i < lit }}></b></i>{/each}
</span>

<style>
  .bars {
    display: flex;
    width: 10.5rem;
    height: 0.5rem;
    border-radius: 2px;
    overflow: hidden;
  }
  i {
    flex: 1;
    background: var(--wash);
  }
  b {
    display: block;
    height: 100%;
    background: var(--mark);
    opacity: 0;
    transition: opacity var(--calm) linear;
  }
  .on {
    opacity: 1;
  }
</style>
